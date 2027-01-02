package update

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"os"
	"path/filepath"
	"slices"

	"tsdo/internal/candidate"
	"tsdo/internal/persist"
	"tsdo/internal/proc"
)

// All paths of a managed installation are derived from the selected program.
// A directory move, substituted lock or copied installation is not an upgrade.
type installed struct {
	Repo, Sum string
	Program   candidate.Descriptor
}

type transition struct {
	Next      installed
	Selection proc.Replacement
	Saved     string
	Manifest  []byte
}

type installation struct {
	Destination, DirectoryID, StartID, RunID string
	Current                                  installed
	Pending                                  *transition
	Cleanup                                  string
	// Preserve the checksum of settled records written before SavedID.
	// An unfinished record without a binding cannot authorize deletion.
	SavedID string `json:",omitempty"`
}

type envelope struct {
	Record   installation
	Checksum string
}

func (r installation) dir() string             { return r.Destination + ".install" }
func (r installation) path(name string) string { return filepath.Join(r.dir(), name) }
func (r installation) lock(start, exclusive bool) (*os.File, error) {
	name, id := "run.lock", r.RunID
	if start {
		name, id = "start.lock", r.StartID
	}
	f, err := proc.LockExisting(r.path(name), id, exclusive)
	if err != nil {
		return nil, problem("locked")
	}
	return f, nil
}
func checksum(v any) string { b, _ := json.Marshal(v); return candidate.Sum(b) }
func (r installation) write(dir string, replace bool) error {
	b, err := json.Marshal(envelope{r, checksum(r)})
	if err != nil || persist.Publish(filepath.Join(dir, "record.json"), b, replace, true) != nil {
		return problem("record")
	}
	return nil
}
func validName(s string, n int) bool { _, err := hex.DecodeString(s); return err == nil && len(s) == n }
func (p installed) valid() bool {
	d, err := candidate.Decode(p.Program.Encode())
	return err == nil && d == p.Program && d.Asset == AssetName() && candidate.Repository(p.Repo) && validName(p.Sum, 64)
}
func (p installed) verify(b []byte) bool {
	if candidate.Sum(b) != p.Sum {
		return false
	}
	d, err := candidate.Verify(b, p.Program.Tag, p.Program.Asset)
	return err == nil && d == p.Program
}

func readInstallation(dest string) (installation, bool, error) {
	var e envelope
	dir := dest + ".install"
	fi, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return installation{}, false, nil
	}
	bad := func() (installation, bool, error) { return installation{}, false, problem("record") }
	if err != nil || !fi.IsDir() {
		return bad()
	}
	raw, _, err := persist.ReadRegular(filepath.Join(dir, "record.json"), 2<<20)
	if err != nil || jsonv2.Unmarshal(raw, &e, jsonv2.RejectUnknownMembers(true)) != nil || e.Checksum != checksum(e.Record) {
		return bad()
	}
	r := e.Record
	if r.Destination != dest || !r.Current.valid() || r.StartID == r.RunID || r.Cleanup != "" && !validName(r.Cleanup, 32) {
		return bad()
	}
	if (r.Pending != nil || r.Cleanup != "") != (r.SavedID != "") {
		return bad()
	}
	for path, want := range map[string]string{dir: r.DirectoryID, r.path("start.lock"): r.StartID, r.path("run.lock"): r.RunID} {
		id, err := persist.Identity(path)
		if err != nil || id != want {
			return bad()
		}
		fi, err := os.Lstat(path)
		if err != nil || path != dir && (!fi.Mode().IsRegular() || fi.Size() != 0) {
			return bad()
		}
	}
	if p := r.Pending; p != nil {
		m, err := candidate.Manifest(p.Manifest)
		if err != nil || !p.Next.valid() || !p.Next.Program.Supports(r.Current.Program.Capabilities) ||
			m[AssetName()] != p.Next.Sum || !validName(p.Saved, 32) || r.Cleanup != "" || p.Selection.Scope == "" {
			return bad()
		}
	}
	return r, true, nil
}
func (r installation) unchanged() bool {
	current, ok, err := readInstallation(r.Destination)
	return ok && err == nil && checksum(current) == checksum(r)
}

func program(path string) ([]byte, error) {
	b, _, err := persist.ReadRegular(path, 512<<20)
	if err != nil {
		return nil, problem("capability")
	}
	return b, nil
}

// HoldProgram is taken before opening any replica. Start control and the
// lifetime lease are separate, so an updater can stop its selected service
// but cannot swap out a binary still serving another replica.
func HoldProgram(dest, descriptor string) (func(), error) {
	r, managed, err := readInstallation(dest)
	if err != nil {
		return nil, err
	}
	if !managed {
		return func() {}, nil
	}
	start, err := r.lock(true, false)
	if err != nil {
		return nil, err
	}
	defer start.Close()
	if r.Pending != nil || descriptor != r.Current.Program.Encode() {
		return nil, problem("interrupted")
	}
	run, err := r.lock(false, false)
	if err != nil {
		return nil, err
	}
	data, err := program(dest)
	if err != nil || !r.Current.verify(data) || !r.unchanged() {
		run.Close()
		return nil, problem("record")
	}
	return func() { run.Close() }, nil
}

// Publish the two locks, record and (when adopting) verified originals in
// one rename. No running instance can be retroactively made cooperative.
func publishInstallation(dest string, current installed, p *transition, b []byte) (installation, error) {
	r := installation{Destination: dest, Current: current, Pending: p}
	if !current.valid() {
		return r, problem("capability")
	}
	dir, err := os.MkdirTemp(filepath.Dir(dest), ".tsdo-manage-*")
	if err != nil {
		return r, problem("record")
	}
	published := false
	defer func() {
		if published {
			return
		}
		for _, name := range []string{"start.lock", "run.lock", "record.json"} {
			os.Remove(filepath.Join(dir, name))
		}
		if p != nil && r.SavedID != "" {
			path := filepath.Join(dir, p.Saved)
			if id, err := persist.Identity(path); err == nil && id == r.SavedID {
				os.Remove(path)
			}
		}
		os.Remove(dir)
	}()
	if r.DirectoryID, err = persist.Identity(dir); err != nil {
		return r, problem("record")
	}
	for name, id := range map[string]*string{"start.lock": &r.StartID, "run.lock": &r.RunID} {
		path := filepath.Join(dir, name)
		if persist.Publish(path, nil, false, true) != nil {
			return r, problem("record")
		}
		if *id, err = persist.Identity(path); err != nil {
			return r, problem("record")
		}
	}
	if p != nil {
		if err := r.save(dir, p, b); err != nil {
			return r, err
		}
	}
	if r.write(dir, false) != nil || persist.SyncDir(dir) != nil {
		return r, problem("record")
	}
	if _, err := os.Lstat(r.dir()); !os.IsNotExist(err) || os.Rename(dir, r.dir()) != nil {
		return r, problem("record")
	}
	published = true
	if persist.SyncDir(filepath.Dir(dest)) != nil || !r.unchanged() {
		return r, problem("record")
	}
	return r, nil
}

// RegisterNew is called only on the final, previously absent path after
// the installer verifies its first download. Existing installations use Run.
func RegisterNew(dest, repo, descriptor, manifest string) error {
	d, err := candidate.Decode(descriptor)
	if err != nil || !candidate.Repository(repo) || d.Asset != AssetName() {
		return problem("capability")
	}
	raw, _, err := persist.ReadRegular(manifest, 1<<20)
	if err != nil {
		return problem("checksum")
	}
	m, err := candidate.Manifest(raw)
	if err != nil {
		return problem("checksum")
	}
	current := installed{repo, m[AssetName()], d}
	b, err := program(dest)
	if err != nil || !current.verify(b) {
		return problem("capability")
	}
	_, err = publishInstallation(dest, current, nil, nil)
	return err
}

func newTransition(next installed, selected proc.Replacement, manifest []byte) *transition {
	var nonce [16]byte
	rand.Read(nonce[:])
	return &transition{Next: next, Selection: selected, Manifest: manifest, Saved: hex.EncodeToString(nonce[:])}
}

func (r *installation) save(dir string, p *transition, data []byte) error {
	path := filepath.Join(dir, p.Saved)
	id, err := persist.PublishIdentified(path, data)
	if err != nil {
		return problem("record")
	}
	r.SavedID = id
	saved, _, err := persist.ReadRegular(path, 512<<20)
	if err != nil || !p.Next.verify(saved) || !r.owns(path) {
		return problem("record")
	}
	return nil
}

func (r installation) owns(path string) bool {
	id, err := persist.Identity(path)
	return err == nil && id == r.SavedID
}

func (r installation) stage(p *transition, data []byte) (installation, error) {
	if !r.unchanged() || r.Pending != nil || r.Cleanup != "" {
		return r, problem("record")
	}
	previous := r
	if err := r.save(r.dir(), p, data); err != nil || !previous.unchanged() {
		return previous, problem("record")
	}
	r.Pending = p
	if r.write(r.dir(), true) != nil || !r.unchanged() {
		return r, problem("interrupted")
	}
	return r, nil
}

func (r installation) finish(ctx context.Context, opt Options, selected proc.Replacement) error {
	p := r.Pending
	if p == nil || !r.unchanged() || checksum(p.Selection) != checksum(selected) {
		return problem("interrupted")
	}
	path := r.path(p.Saved)
	fi, statErr := os.Lstat(path)
	missing := os.IsNotExist(statErr)
	// Only absence or damage to our own file permits an alternate
	// original. A different owner is a conflict, even for equal bytes.
	if !missing && (statErr != nil || !fi.Mode().IsRegular() || !r.owns(path)) {
		return problem("record")
	}
	saved, err := program(path)
	original := err == nil && p.Next.verify(saved)
	if !original {
		switch {
		case opt.Original != "":
			saved, err = program(opt.Original)
		case opt.Refetch:
			// Only the recorded repository and the identical original
			// manifest are acceptable, even when the environment changed.
			target := p.Next.Program
			if _, err = getRelease(ctx, p.Next.Repo, target.Tag); err != nil {
				return err
			}
			base := assetBase(p.Next.Repo, target.Tag)
			raw, e := get(ctx, base+candidate.Checksums, 1<<20, false)
			if e != nil || !slices.Equal(raw, p.Manifest) {
				return problem("checksum")
			}
			saved, err = get(ctx, base+target.Asset, 512<<20, false)
		default:
			if missing {
				return problem("missingOriginal")
			}
			return problem("original")
		}
		if err != nil || !p.Next.verify(saved) {
			return problem("original")
		}
	}
	unchanged := func() bool {
		now, err := os.Lstat(path)
		if missing {
			return os.IsNotExist(err)
		}
		return err == nil && persist.Unchanged(fi, now) && r.owns(path)
	}
	b, err := program(r.Destination)
	if err != nil || !(r.Current.verify(b) || p.Next.verify(b)) {
		return problem("record")
	}
	if opt.BeforeSwap != nil {
		if err := opt.BeforeSwap(); err != nil {
			return err
		}
	}
	if !r.unchanged() || !opt.sameProgram(r.Destination) || !unchanged() {
		return problem("record")
	}
	if err := selected.StopSelected(ctx); err != nil {
		return err
	}
	run, err := r.lock(false, true)
	if err != nil {
		return err
	}
	defer run.Close()
	release, err := selected.ReserveStopped(ctx)
	if err != nil {
		return err
	}
	defer release()
	now, err := program(r.Destination)
	if err != nil || !slices.Equal(b, now) || !r.unchanged() || !opt.sameProgram(r.Destination) || !unchanged() {
		return problem("record")
	}
	if !p.Next.verify(now) {
		if err := r.swap(saved); err != nil {
			return err
		}
	}
	after, err := program(r.Destination)
	if err != nil || !p.Next.verify(after) || !r.unchanged() {
		return problem("interrupted")
	}
	r.Current = p.Next
	r.Pending = nil
	if original {
		r.Cleanup = p.Saved
	} else {
		r.SavedID = ""
	}
	if r.write(r.dir(), true) != nil || !r.unchanged() {
		return problem("interrupted")
	}
	if !original {
		if missing {
			return nil
		}
		return problem("retained")
	}
	return r.cleanup()
}

func (r installation) cleanup() error {
	if r.Cleanup == "" {
		return nil
	}
	installed, image, err := persist.ReadRegular(r.Destination, 512<<20)
	if err != nil || !r.Current.verify(installed) || !r.unchanged() {
		return problem("record")
	}
	path := r.path(r.Cleanup)
	b, fi, err := persist.ReadRegular(path, 512<<20)
	if err == nil {
		if !r.Current.verify(b) || !r.unchanged() || !r.owns(path) {
			return problem("retained")
		}
		now, imageErr := os.Lstat(r.Destination)
		saved, fileErr := os.Lstat(path)
		if imageErr != nil || !persist.Unchanged(image, now) || fileErr != nil || !persist.Unchanged(fi, saved) || os.Remove(path) != nil {
			return problem("retained")
		}
	} else if !os.IsNotExist(err) {
		return problem("retained")
	}
	// Also handle interruption between unlink and clearing the marker.
	if _, err := os.Lstat(path); !os.IsNotExist(err) || !r.unchanged() || persist.SyncDir(r.dir()) != nil {
		return problem("retained")
	}
	r.Cleanup, r.SavedID = "", ""
	if r.write(r.dir(), true) != nil || !r.unchanged() {
		return problem("retained")
	}
	return nil
}

func (r installation) swap(saved []byte) error {
	f, err := os.CreateTemp(filepath.Dir(r.Destination), ".tsdo-replace-*")
	if err != nil {
		return problem("interrupted")
	}
	defer os.Remove(f.Name())
	_, e := f.Write(saved)
	if e == nil {
		info, err := os.Lstat(r.Destination)
		if err != nil || !info.Mode().IsRegular() {
			f.Close()
			return problem("record")
		}
		e = f.Chmod(info.Mode().Perm() | 0100)
	}
	if e == nil {
		e = f.Sync()
	}
	closed := f.Close()
	if e != nil || closed != nil {
		return problem("interrupted")
	}
	b, err := program(f.Name())
	if err != nil || !r.Pending.Next.verify(b) || !r.unchanged() || swapBinary(r.Destination, f.Name()) != nil || persist.SyncDir(filepath.Dir(r.Destination)) != nil {
		return problem("interrupted")
	}
	return nil
}
