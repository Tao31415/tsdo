package proc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/i18n"
	"tsdo/internal/persist"
)

const (
	maintenanceDir = "maintenance"
	witnessName    = "identity.json"
	markerName     = "record.json"
)

type witness struct {
	Format                                             int
	ID, Root, Directory, Node, Created, Instance, Base string
}
type marker struct {
	Witness witness
	Phase   string
}

func (w witness) matches(st core.State) bool {
	return w.Node == "" || w.Node == st.NodeID && w.Created == st.CreatedAt.UTC().Format(time.RFC3339Nano)
}
func nonce() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
func maintenanceError() error { return errors.New(i18n.T("cli.err.maintenance")) }
func changed() error          { return errors.New(i18n.T("cli.err.replica")) }

// Inspect the independent witness even when the main record is unusable.
// Only a missing or torn main record can be recovered. Never vote between
// conflicting ownership claims, or overwrite an unknown protocol.
func readMarker(dir string) (marker, string, error) {
	path := filepath.Join(dir, maintenanceDir)
	var zero marker
	if _, e := os.Lstat(filepath.Join(dir, "maintenance.json")); !os.IsNotExist(e) {
		return zero, "", maintenanceError()
	}
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return zero, "", nil
	}
	if err != nil || !fi.IsDir() {
		return zero, "", maintenanceError()
	}
	root, e := persist.Identity(dir)
	id, err := persist.Identity(path)
	if e != nil || err != nil {
		return zero, "", maintenanceError()
	}
	w, err := persist.ReadRecord[witness](filepath.Join(path, witnessName))
	if err != nil || w.Format != 1 || !control.IsHex(w.ID, 32) || w.Root != root || w.Directory != id || (w.Node == "") != (w.Created == "") {
		return zero, "", maintenanceError()
	}
	files, err := os.ReadDir(path)
	if err != nil {
		return zero, "", maintenanceError()
	}
	for _, f := range files {
		if f.Name() != markerName && f.Name() != witnessName {
			return zero, "", maintenanceError()
		}
	}
	raw, _, err := persist.ReadRegular(filepath.Join(path, markerName), 1<<16)
	if err != nil && !os.IsNotExist(err) {
		return zero, "", maintenanceError()
	}
	m, err := persist.Decode[marker](raw)
	if err != nil {
		// A valid but incompatible schema or contradictory owner isn't a torn file.
		if json.Valid(raw) {
			var envelope struct{ Data marker }
			if json.Unmarshal(raw, &envelope) != nil || envelope.Data.Witness != w {
				return zero, "", maintenanceError()
			}
		}
		return marker{w, "damaged"}, control.Sum(raw), nil
	}
	if m.Witness != w || m.Phase != "active" && m.Phase != "pending" {
		return zero, "", maintenanceError()
	}
	return m, control.Sum(raw), nil
}

func MaintenanceStatus(dir string) (string, error) {
	m, _, err := readMarker(dir)
	if err != nil || m.Phase == "damaged" {
		return "damaged", maintenanceError()
	}
	if m.Phase == "" {
		return "off", nil
	}
	return m.Phase, nil
}

func identitySnapshot(dir string) (string, error) {
	path := filepath.Join(dir, "state.json")
	raw, fi, err := persist.ReadRegular(path, 1<<20)
	if os.IsNotExist(err) {
		return "absent", nil
	}
	if err != nil {
		// A bad identity may itself be the reason for entering maintenance.
		if fi, e := os.Lstat(path); e == nil && (!fi.Mode().IsRegular() || fi.Size() > 1<<20) {
			return "invalid", nil
		}
		return "", changed()
	}
	id, e := persist.Identity(path)
	if e != nil || !fi.Mode().IsRegular() {
		return "", changed()
	}
	return control.Fingerprint([]string{id, control.Sum(raw)}), nil
}

// Selection pins the resolved directory, state file, instance and complete
// maintenance evidence before a prompt. It holds no lock while reading input.
type Selection struct {
	Dir, Base, Phase, MaintenanceID string
	root, state, instance, stamp    string
	original                        marker
}

func Select(ctx context.Context, dir, base string) (Selection, error) {
	var s Selection
	abs, err := filepath.Abs(dir)
	fi, e := os.Lstat(abs)
	src, srcErr := os.Stat(dir)
	if err != nil || e != nil || srcErr != nil || !fi.IsDir() || !os.SameFile(fi, src) || !localEntry(fi, fi) || filepath.Dir(abs) == abs || !core.HasReplica(abs) {
		return s, changed()
	}
	s.Dir, s.Base = abs, base
	if s.root, err = persist.Identity(abs); err != nil {
		return s, changed()
	}
	if s.state, err = identitySnapshot(abs); err != nil {
		return s, err
	}
	if s.original, s.stamp, err = readMarker(abs); err != nil {
		return s, err
	}
	s.Phase = s.original.Phase
	s.MaintenanceID = s.original.Witness.ID
	if s.instance, err = Probe(ctx, abs, base); err != nil {
		return s, changed()
	}
	return s, s.recheck()
}
func (s Selection) recheck() error {
	root, err := persist.Identity(s.Dir)
	if err != nil || root != s.root {
		return changed()
	}
	for _, name := range []string{removing, "start.lock"} {
		if _, err := os.Lstat(filepath.Join(s.Dir, name)); !os.IsNotExist(err) {
			return changed()
		}
	}
	state, err := identitySnapshot(s.Dir)
	if err != nil || state != s.state {
		return changed()
	}
	m, stamp, err := readMarker(s.Dir)
	if err != nil || m != s.original || stamp != s.stamp {
		return maintenanceError()
	}
	return nil
}
func (s Selection) Revalidate(ctx context.Context) error {
	now, err := Select(ctx, s.Dir, s.Base)
	if err != nil || now != s {
		return changed()
	}
	return nil
}
func (s Selection) Matches(st core.State) bool { return s.original.Witness.matches(st) }
func (s Selection) Running() bool              { return s.instance != "" }

// No directory lease can protect a port, and a free port cannot prove
// absence of a writer. Both resources stay reserved through publication.
func (s Selection) exclusive(fn func() error) error {
	if err := s.recheck(); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", strings.TrimPrefix(s.Base, "http://"))
	if err != nil {
		return changed()
	}
	defer ln.Close()
	l, err := reserve(s.Dir)
	if err != nil {
		return changed()
	}
	defer l.Close()
	if err = s.recheck(); err != nil {
		return err
	}
	return fn()
}

func (s Selection) RunStopped(ctx context.Context, allowStop bool, fn func() error) error {
	if err := s.Revalidate(ctx); err != nil {
		return err
	}
	if s.instance != "" {
		if !allowStop {
			return changed()
		}
		const wait = 5 * time.Second
		ctx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		if err := stopBound(ctx, s.Dir, s.Base, s.instance, wait); err != nil {
			return err
		}
	}
	return s.exclusive(fn)
}

func (s Selection) publishPending() error {
	w := witness{Format: 1, ID: nonce(), Root: s.root, Instance: s.instance, Base: s.Base}
	if st, err := core.ReadState(filepath.Join(s.Dir, "state.json")); err == nil {
		w.Node, w.Created = st.NodeID, st.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	return persist.PublishDir(filepath.Join(s.Dir, maintenanceDir), func(dir string) error {
		var err error
		if w.Directory, err = persist.Identity(dir); err != nil {
			return err
		}
		if err = persist.WriteRecord(filepath.Join(dir, witnessName), w, false); err != nil {
			return err
		}
		if err = persist.WriteRecord(filepath.Join(dir, markerName), marker{w, "pending"}, false); err != nil {
			return err
		}
		return s.recheck()
	})
}

func (s Selection) activate(recover bool) error {
	path := filepath.Join(s.Dir, maintenanceDir, markerName)
	if recover {
		b, _, err := persist.ReadRegular(path, 1<<16)
		if err == nil {
			if control.Sum(b) != s.stamp || persist.Publish(filepath.Join(s.Dir, "maintenance-damaged-"+nonce()), b, false, true) != nil {
				return maintenanceError()
			}
		} else if !os.IsNotExist(err) {
			return maintenanceError()
		}
	}
	if err := s.recheck(); err != nil {
		return err
	}
	if err := persist.WriteRecord(path, marker{s.original.Witness, "active"}, true); err != nil {
		return maintenanceError()
	}
	m, _, err := readMarker(s.Dir)
	if err != nil || m.Phase != "active" || m.Witness != s.original.Witness {
		return maintenanceError()
	}
	return nil
}

func (s Selection) Enter(ctx context.Context) error {
	if err := s.Revalidate(ctx); err != nil {
		return err
	}
	switch s.Phase {
	case "active":
		return s.RunStopped(ctx, false, func() error { return nil })
	case "damaged":
		return maintenanceError()
	case "":
		if s.instance == "" {
			if err := s.exclusive(s.publishPending); err != nil {
				return err
			}
		} else if err := s.publishPending(); err != nil {
			return err
		}
		now, err := Select(ctx, s.Dir, s.Base)
		if err != nil || now.root != s.root || now.state != s.state || now.Phase != "pending" || now.original.Witness.Instance != s.instance {
			return changed()
		}
		s = now
	}
	w := s.original.Witness
	if s.Base != w.Base || s.instance != "" && s.instance != w.Instance {
		return changed()
	}
	return s.RunStopped(ctx, true, func() error { return s.activate(false) })
}

func (s Selection) Recover(ctx context.Context) error {
	if s.Phase != "damaged" {
		return maintenanceError()
	}
	return s.RunStopped(ctx, false, func() error { return s.activate(true) })
}

func (s Selection) Exit(ctx context.Context) error {
	if s.Phase != "active" {
		return maintenanceError()
	}
	return s.RunStopped(ctx, false, func() error {
		v := core.Inspect(s.Dir)
		if v.Code() != 0 || !s.Matches(v.State) {
			return maintenanceError()
		}
		if err := s.recheck(); err != nil {
			return err
		}
		// The rename is the only release point. A crash during cleanup cannot
		// turn a historical record into a partially active maintenance state.
		old := filepath.Join(s.Dir, ".tsdo-exited-"+nonce())
		if os.Rename(filepath.Join(s.Dir, maintenanceDir), old) != nil || persist.SyncDir(s.Dir) != nil {
			return maintenanceError()
		}
		if id, err := persist.Identity(old); err != nil || id != s.original.Witness.Directory {
			return maintenanceError()
		}
		for _, name := range []string{markerName, witnessName} {
			if os.Remove(filepath.Join(old, name)) != nil {
				return maintenanceError()
			}
		}
		return os.Remove(old)
	})
}

// InspectStopped never creates a lock. If server.lock has never existed,
// both scans must agree and the lock must still be absent at the end.
func InspectStopped(dir string) (core.Inspection, error) {
	path := filepath.Join(dir, lockName)
	id, err := persist.Identity(path)
	absent := os.IsNotExist(err)
	if !absent {
		if err != nil {
			return core.Inspection{}, changed()
		}
		f, err := LockExisting(path, id, false)
		if err != nil {
			return core.Inspection{}, changed()
		}
		defer f.Close()
	}
	before, err := persist.Identity(dir)
	if err != nil {
		return core.Inspection{}, changed()
	}
	v := core.Inspect(dir)
	if m, _, err := readMarker(dir); err != nil || m.Phase == "damaged" || !m.Witness.matches(v.State) {
		v.Integrity = core.ErrMaintenance
	}
	if after, e := persist.Identity(dir); e != nil || before != after {
		return core.Inspection{}, changed()
	}
	if cur, e := persist.Identity(path); absent && !os.IsNotExist(e) || !absent && (e != nil || cur != id) {
		return core.Inspection{}, changed()
	}
	return v, nil
}

// BoundTo requires the original witness to identify a real replica. An
// unknown identity at entry may be repaired but cannot authorize retirement.
func (s Selection) CheckMaintenance() error {
	if s.Phase != "active" || s.Running() {
		return maintenanceError()
	}
	return s.recheck()
}

func (s Selection) BoundTo(st core.State) bool {
	w := s.original.Witness
	return w.Node != "" && w.matches(st) && s.Phase == "active" && s.Base == w.Base
}
