// Package reminder holds only this user's outstanding client actions.
// The server's operation receipts are the authority for their outcomes.
package reminder

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tsdo/internal/control"
	"tsdo/internal/persist"
)

var ErrStore = errors.New("reminder storage unavailable")
var ErrChanged = errors.New("pending action changed")

type Store struct{ Dir, ReplicaDir string }
type Binding struct {
	control.Scope
	ID     string `json:"id"`
	Digest string `json:"digest"`
}
type Action struct {
	Local string          `json:"local"`
	Kind  string          `json:"kind"`
	Base  control.Version `json:"base"`
	Phase string          `json:"phase"`
}
type Item struct {
	Binding
	Attempt *Action `json:"attempt,omitempty"`
	End     *Action `json:"end,omitempty"`
	Muted   bool    `json:"muted,omitempty"`
}

func NewID() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

func ForReplica(dir string) Store {
	root, set := os.LookupEnv("TSDO_REMINDER_DIR")
	if !set {
		if base, err := os.UserConfigDir(); err == nil && filepath.IsAbs(base) {
			root = filepath.Join(base, "tsdo-reminders")
		}
	}
	return Store{Dir: root, ReplicaDir: dir}
}
func (b Binding) valid() bool {
	return control.IsHex(b.ID, 32) && control.IsHex(b.Digest, 64) && control.IsHex(b.Replica, 64) && control.IsHex(b.Generation, 32)
}
func (b Binding) key() string { return b.Replica + "/" + b.Generation + "/" + b.ID }
func (x Item) Action() Action {
	if x.End != nil {
		return *x.End
	}
	return *x.Attempt
}
func (x Item) same(y Item) bool {
	x.Muted, y.Muted = false, false
	return control.Fingerprint(x) == control.Fingerprint(y)
}
func (x Item) valid() bool {
	if !x.Binding.valid() || x.Attempt == nil && x.End == nil {
		return false
	}
	for _, a := range []*Action{x.Attempt, x.End} {
		if a == nil {
			continue
		}
		if !control.IsHex(a.Local, 32) || a.Phase != control.StatePrepared && a.Phase != control.StateMaybeSent {
			return false
		}
		switch a.Kind {
		case "end":
			if a != x.End {
				return false
			}
		case "send", "retry", "resume":
			if a != x.Attempt {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Walk up to an existing directory before resolving aliases. Do this
// before MkdirAll as well, so a rejected write cannot create a child.
func real(path string) (string, error) {
	if path == "" {
		return "", ErrStore
	}
	p, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	suffix := ""
	for {
		if _, err = os.Lstat(p); err == nil {
			break
		}
		if !os.IsNotExist(err) || filepath.Dir(p) == p {
			return "", ErrStore
		}
		suffix = filepath.Join(filepath.Base(p), suffix)
		p = filepath.Dir(p)
	}
	p, err = filepath.EvalSymlinks(p)
	return filepath.Join(p, suffix), err
}
func Overlap(a, b string) bool {
	x, err := real(a)
	if err != nil {
		return true
	}
	y, err := real(b)
	if err != nil {
		return true
	}
	contains := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		if err == nil && (rel == "." || filepath.IsLocal(rel)) {
			return true
		}
		fi, err := os.Stat(parent)
		if err != nil {
			return false
		}
		for ; ; child = filepath.Dir(child) {
			if c, err := os.Stat(child); err == nil && os.SameFile(fi, c) {
				return true
			}
			if filepath.Dir(child) == child {
				return false
			}
		}
	}
	return contains(x, y) || contains(y, x)
}

type records map[string]Item

func (s Store) transact(write bool, apply func(records) error) error {
	if !filepath.IsAbs(s.Dir) || filepath.Dir(s.Dir) == s.Dir {
		return ErrStore
	}
	if write && s.ReplicaDir != "" && Overlap(s.Dir, s.ReplicaDir) {
		return ErrStore
	}
	if write && os.MkdirAll(s.Dir, 0700) != nil {
		return ErrStore
	}
	dir, err := os.Lstat(s.Dir)
	if !write && os.IsNotExist(err) {
		return apply(records{})
	}
	if err != nil || !dir.IsDir() || !private(dir) {
		return ErrStore
	}
	path := filepath.Join(s.Dir, "pending.json")
	lock := filepath.Join(s.Dir, "pending.lock")
	if info, err := os.Lstat(lock); err == nil && (!info.Mode().IsRegular() || !private(info)) {
		return ErrStore
	}
	flag := os.O_RDWR
	if write {
		flag |= os.O_CREATE
	}
	f, err := os.OpenFile(lock, flag, 0600)
	if !write && os.IsNotExist(err) {
		if _, err = os.Lstat(path); os.IsNotExist(err) {
			return apply(records{})
		}
	}
	if err != nil {
		return ErrStore
	}
	defer f.Close()
	if exclusive(f) != nil {
		return ErrStore
	}
	opened, err := f.Stat()
	if err != nil {
		return ErrStore
	}
	valid := func() bool {
		cur, err := os.Lstat(s.Dir)
		fi, e := os.Lstat(lock)
		return err == nil && e == nil && os.SameFile(dir, cur) && os.SameFile(fi, opened) && private(fi) && (!write || s.ReplicaDir == "" || !Overlap(s.Dir, s.ReplicaDir))
	}
	if !valid() {
		return ErrStore
	}
	data, prior, err := persist.ReadRegular(path, 0)
	items := records{}
	if err == nil {
		if !private(prior) || jsonv2.Unmarshal(data, &items, jsonv2.RejectUnknownMembers(true)) != nil || items == nil {
			return ErrStore
		}
		for k, x := range items {
			if x.key() != k || !x.valid() {
				return ErrStore
			}
		}
	} else if !os.IsNotExist(err) {
		return ErrStore
	}
	if err = apply(items); err != nil || !write {
		return err
	}
	b, err := json.Marshal(items)
	if err != nil || !valid() {
		return ErrStore
	}
	if prior != nil {
		fi, err := os.Lstat(path)
		if err != nil || !persist.Unchanged(prior, fi) {
			return ErrStore
		}
	}
	if string(data) == string(b) {
		return nil
	}
	if persist.Publish(path, b, prior != nil, true) != nil {
		return ErrStore
	}
	return nil
}

func (s Store) List() ([]Item, error) {
	var result []Item
	err := s.Inspect(func(items []Item) error {
		result = items
		return nil
	})
	return result, err
}

// Inspect keeps an existing store locked for the duration of a read-only
// inspection. The callback must not access the store again. Missing stores
// are never created, including during uninstall.
func (s Store) Inspect(visit func([]Item) error) error {
	return s.transact(false, func(rows records) error {
		var result []Item
		for _, x := range rows {
			result = append(result, x)
		}
		slices.SortFunc(result, func(a, b Item) int { return strings.Compare(a.key(), b.key()) })
		return visit(result)
	})
}

// Check inside the ledger transaction. A new sender must not race the
// final uninstall review, even if this store did not exist at preflight.
func (s Store) maySend() bool {
	if s.ReplicaDir == "" {
		return true
	}
	dir, err := os.Stat(s.ReplicaDir)
	if err != nil || !dir.IsDir() {
		return false
	}
	_, err = os.Lstat(filepath.Join(s.ReplicaDir, "remove.lock"))
	return os.IsNotExist(err)
}

func (s Store) Prepare(b Binding, action string, version control.Version) (Item, error) {
	return s.prepare(b, action, version, nil)
}

// PrepareEnd requires the exact reminder used to ask the question. An
// explicit takeover from server history has a different source of authority
// and may use Prepare even when this store has no prior reminder.
func (s Store) PrepareEnd(shown Item) (Item, error) {
	return s.prepare(shown.Binding, "end", 0, &shown)
}

func (s Store) prepare(b Binding, action string, version control.Version, shown *Item) (Item, error) {
	var out Item
	err := s.transact(true, func(rows records) error {
		if !s.maySend() {
			return ErrStore
		}
		x, ok := rows[b.key()]
		if shown != nil && (!ok || !x.same(*shown)) {
			return ErrChanged
		}
		if ok && (b != x.Binding || action == "send" || x.End != nil && action != "end") {
			return ErrChanged
		}
		x.Binding = b
		a := &Action{Local: NewID(), Kind: action, Base: version, Phase: control.StatePrepared}
		if action == "end" {
			x.End = a
		} else {
			x.Attempt = a
		}
		if !x.valid() {
			return ErrStore
		}
		out = x
		rows[b.key()] = x
		return nil
	})
	return out, err
}

// A new action or a forget invalidates the sender's original permission.
// Copy the action so a caller's previous snapshot remains immutable.
func (s Store) Mark(shown Item) (Item, error) {
	var out Item
	err := s.transact(true, func(rows records) error {
		if !s.maySend() {
			return ErrStore
		}
		x, ok := rows[shown.key()]
		if !ok || !x.same(shown) || x.Action().Phase != control.StatePrepared {
			return ErrChanged
		}
		a := x.Action()
		a.Phase = control.StateMaybeSent
		if x.End != nil {
			x.End = &a
		} else {
			x.Attempt = &a
		}
		out = x
		rows[x.key()] = x
		return nil
	})
	return out, err
}
func (s Store) Forget(shown Item) error           { return s.change(shown, true, false) }
func (s Store) Mute(shown Item, muted bool) error { return s.change(shown, false, muted) }
func (s Store) change(shown Item, forget, muted bool) error {
	return s.transact(true, func(rows records) error {
		x, ok := rows[shown.key()]
		if !ok || !x.same(shown) {
			return ErrChanged
		}
		if forget {
			delete(rows, x.key())
		} else {
			x.Muted = muted
			rows[x.key()] = x
		}
		return nil
	})
}

// ResolvedBy is shared by ordinary reminder cleanup and the read-only
// uninstall preview. A refusal from the previous attempt cannot account
// for a newer retry, or for an unanswered request to end the submission.
func (x Item) ResolvedBy(r control.Record) bool {
	if x.ID != r.ID || x.Replica != r.Replica || x.Generation != r.Generation || x.Digest != r.Digest {
		return false
	}
	return r.State == control.StateRejected && r.Version == 0 ||
		(r.State == control.StateEnded || r.State == control.StateCompleted || r.State == control.StateUnchanged) && r.Version > 0 ||
		x.End == nil && x.Attempt != nil && r.State == control.StateNotExecuted && r.Completed() == 0 && r.Version > x.Attempt.Base
}

func (s Store) Observe(shown Item, r control.Record) error {
	if shown.ID != r.ID || shown.Replica != r.Replica || shown.Generation != r.Generation || shown.Digest != r.Digest {
		return ErrChanged
	}
	return s.transact(true, func(rows records) error {
		x, ok := rows[shown.key()]
		if !ok || !x.same(shown) {
			return nil
		}
		if x.ResolvedBy(r) {
			delete(rows, x.key())
		}
		return nil
	})
}
