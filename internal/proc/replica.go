package proc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/i18n"
	"tsdo/internal/persist"
)

// A lock lasts until the state writer has finished shutting down. The file
// stays in place: removing an active lock would allow a second writer to
// lock a different inode. A copied or stale file alone proves nothing.
const lockName = "server.lock"

type Lease struct {
	file *os.File
	ID   string
}

func (l *Lease) Close() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func openLock(dir string, create bool) (*os.File, error) {
	path := filepath.Join(dir, lockName)
	flags := os.O_RDWR
	if create {
		flags |= os.O_CREATE
	}
	if fi, err := os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
		return nil, errors.New(i18n.T("cli.err.replica"))
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Acquire reserves the directory before opening the log, even for foreground
// servers started with different ports. IDs are non-secret routing labels,
// unrelated to node IDs, invitations or group credentials.
func Acquire(dir string) (*Lease, error) {
	if core.MaintenanceBlocked(dir) {
		return nil, core.ErrMaintenance
	}
	l, err := reserve(dir)
	if err != nil {
		return nil, err
	}
	if core.MaintenanceBlocked(dir) {
		l.Close()
		return nil, core.ErrMaintenance
	}
	f := l.file
	var id [16]byte
	rand.Read(id[:])
	l.ID = hex.EncodeToString(id[:])
	if err = f.Truncate(0); err == nil {
		_, err = f.WriteString(l.ID)
	}
	if err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// Maintenance and removal need exclusion without assigning a new running
// instance or overwriting the last service ID.
func reserve(dir string) (*Lease, error) {
	f, err := openLock(dir, true)
	if err != nil {
		return nil, err
	}
	if err = tryLock(f, true); err != nil {
		f.Close()
		return nil, err
	}
	if _, e := os.Lstat(filepath.Join(dir, removing)); !os.IsNotExist(e) {
		f.Close()
		return nil, errors.New(i18n.T("cli.err.removing"))
	}
	opened, err := f.Stat()
	named, e := os.Lstat(filepath.Join(dir, lockName))
	root, re := os.Stat(dir)
	if err != nil || e != nil || re != nil || !opened.Mode().IsRegular() || !os.SameFile(opened, named) || !localEntry(root, named) {
		f.Close()
		return nil, errors.New(i18n.T("cli.err.replica"))
	}
	return &Lease{file: f}, nil
}

var errBusy = errors.New("state directory is in use")

// heldID returns an empty string only when no server holds the directory.
func heldID(dir string) (string, error) {
	f, err := openLock(dir, false)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err = tryLock(f, false); err == nil {
		return "", nil
	}
	if !errors.Is(err, errBusy) {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, 33))
	if err != nil || len(data) != 32 {
		return "", errors.New(i18n.T("cli.err.replica"))
	}
	if _, err = hex.DecodeString(string(data)); err != nil {
		return "", errors.New(i18n.T("cli.err.replica"))
	}
	return string(data), nil
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

var probeClient = &http.Client{Timeout: 500 * time.Millisecond, CheckRedirect: noRedirect}

// Probe verifies both ends of the binding. Only connection refusal with
// no active writer means stopped. A timeout, redirect or old server is
// inconclusive and must never allow shutdown, updates or deletion.
func Probe(ctx context.Context, dir, base string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/local/instance", nil)
	if err != nil {
		return "", err
	}
	resp, err := probeClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
	}
	id, readErr := heldID(dir)
	if readErr != nil {
		return "", fmt.Errorf("%s: %w", i18n.T("cli.err.replica"), readErr)
	}
	if err != nil {
		if errors.Is(err, connectionRefused) {
			if id == "" {
				return "", nil
			}
			return "", fmt.Errorf("%s: %w", i18n.T("cli.err.busy"), errBusy)
		}
		return "", fmt.Errorf("%s: %w", i18n.T("cli.err.replica"), err)
	}
	if id != "" && resp.StatusCode == http.StatusOK {
		data, e := io.ReadAll(io.LimitReader(resp.Body, 33))
		if e == nil && string(data) == id {
			return base + "/local/" + id, nil
		}
	}
	return "", errors.New(i18n.T("cli.err.replica"))
}

// Stop does not trust an HTTP acknowledgement alone. The port must stop
// accepting connections and the writer must release its directory lock.
func Stop(dir, base string, required bool, wait time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	bound, err := Probe(ctx, dir, base)
	if err != nil {
		return err
	}
	if bound == "" {
		if required {
			return errors.New(i18n.T("cli.server.notRunningAt", base))
		}
		return nil
	}
	return stopBound(ctx, dir, base, bound, wait)
}

func stopBound(ctx context.Context, dir, base, bound string, wait time.Duration) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bound+"/shutdown", nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{CheckRedirect: noRedirect}).Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return errors.New(i18n.T("cli.err.stopTimeout", wait))
		}
		return errors.New(i18n.T("cli.err.stopFailed"))
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s (HTTP %d)", i18n.T("cli.err.stopFailed"), resp.StatusCode)
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.New(i18n.T("cli.err.stopTimeout", wait))
		case <-tick.C:
			current, err := Probe(ctx, dir, base)
			if ctx.Err() != nil {
				return errors.New(i18n.T("cli.err.stopTimeout", wait))
			}
			if errors.Is(err, errBusy) {
				continue
			}
			if err != nil {
				return err
			}
			if current == "" {
				return nil
			}
			if current != bound {
				return errors.New(i18n.T("cli.err.replica"))
			}
		}
	}
}

// LockExisting takes a shared or exclusive non-blocking lease. The caller
// binds the lock's filesystem identity to the installation record.
func LockExisting(path, id string, exclusive bool) (*os.File, error) {
	check := func(f *os.File) bool {
		got, e := persist.Identity(path)
		now, err := os.Lstat(path)
		if e != nil || got != id || err != nil || !now.Mode().IsRegular() {
			return false
		}
		if f == nil {
			return true
		}
		fi, err := f.Stat()
		return err == nil && os.SameFile(now, fi)
	}
	if !check(nil) {
		return nil, errBusy
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errBusy
	}
	if tryLock(f, exclusive) != nil || !check(f) {
		f.Close()
		return nil, errBusy
	}
	return f, nil
}

// A selection is captured before the download. An install must not stop
// an instance started later, even if its directory and port are identical.
type Replacement struct {
	Dir, Base, Scope string
	instance         string
}

func BindReplacement(ctx context.Context, dir, base string) (Replacement, error) {
	bad := func() (Replacement, error) { return Replacement{}, errors.New(i18n.T("cli.err.replica")) }
	if dir == "" || base == "" {
		return bad()
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return bad()
	}
	bound, err := Probe(ctx, dir, base)
	if err != nil {
		return Replacement{}, err
	}
	scope := replacementScope(dir)
	if scope == "" {
		return bad()
	}
	return Replacement{dir, base, scope, bound}, nil
}

func replacementScope(dir string) string {
	root, e := persist.Identity(dir)
	state, err := identitySnapshot(dir)
	if e != nil || err != nil || !core.HasReplica(dir) {
		return ""
	}
	m, stamp, e := readMarker(dir)
	if e != nil || m.Phase == "pending" || m.Phase == "damaged" {
		return ""
	}
	phase, e := core.FormatStatus(dir)
	if e != nil {
		return ""
	}
	var conversion string
	if phase != "" && phase != "active" {
		r, e := core.ReviewFormat(dir, true)
		if e != nil {
			return ""
		}
		conversion = control.Fingerprint(r)
	} else {
		v := core.Inspect(dir)
		// A valid active maintenance witness also permits repair by upgrading
		// the program, without granting any authority to change the replica.
		if v.Code() != 0 && m.Phase != "active" {
			return ""
		}
		conversion = control.Fingerprint(v.Scope)
	}
	for _, name := range []string{removing, "start.lock"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			return ""
		}
	}
	return control.Fingerprint([]any{root, state, stamp, phase, conversion})
}

func (r Replacement) StopSelected(ctx context.Context) error {
	now, err := BindReplacement(ctx, r.Dir, r.Base)
	if err != nil || now != r {
		return errors.New(i18n.T("cli.err.replica"))
	}
	if r.instance != "" {
		const wait = 5 * time.Second
		bounded, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		if err := stopBound(bounded, r.Dir, r.Base, r.instance, wait); err != nil {
			return err
		}
	}
	return nil
}

// ReserveStopped keeps both the port and selected directory unavailable
// to other applications until the caller has finished the replacement.
func (r Replacement) ReserveStopped(ctx context.Context) (func(), error) {
	now, err := BindReplacement(ctx, r.Dir, r.Base)
	if err != nil || now.Scope != r.Scope || now.instance != "" {
		return nil, errors.New(i18n.T("cli.err.replica"))
	}
	ln, err := net.Listen("tcp", strings.TrimPrefix(r.Base, "http://"))
	if err != nil {
		return nil, errors.New(i18n.T("cli.err.busy"))
	}
	lease, err := reserve(r.Dir)
	if err != nil {
		ln.Close()
		return nil, errors.New(i18n.T("cli.err.busy"))
	}
	release := func() { lease.Close(); ln.Close() }
	if r.Scope == "" || replacementScope(r.Dir) != r.Scope {
		release()
		return nil, errors.New(i18n.T("cli.err.replica"))
	}
	return release, nil
}

func (r Replacement) Stopped() bool { return r.instance == "" }
