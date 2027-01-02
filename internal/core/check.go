package core

import (
	"errors"
	"os"
	"path/filepath"

	"tsdo/internal/control"
	"tsdo/internal/opstore"
)

// Presence, even of a malformed record, is a start barrier. Recovery uses
// an exclusive lease and never opens a Core writer.
func MaintenanceBlocked(dir string) bool {
	for _, name := range []string{"maintenance", "maintenance.json"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			return true
		}
	}
	return false
}

var (
	ErrMaintenance    = errors.New("maintenance")
	ErrNotInitialized = errors.New("uninitialized")
	ErrCheck          = errors.New("check_incomplete")
	ErrConversion     = errors.New("conversion_unverified")
)

type Inspection struct {
	State      State
	Log        *opstore.Log
	Journal    *control.Store
	Scope      control.Scope
	Integrity  error
	Incomplete bool
	// A verified phase describes the recorded checkpoint only. It does
	// not grant permission to resume with the current history.
	ConversionPhase string
}

func (v Inspection) Code() int {
	if v.Integrity != nil {
		return 2
	}
	if v.Incomplete {
		return 1
	}
	return 0
}

func (v Inspection) Reason() string {
	switch {
	case errors.Is(v.Integrity, ErrInvalidState):
		return "state"
	case errors.Is(v.Integrity, opstore.ErrProtected):
		return "history"
	case errors.Is(v.Integrity, ErrMaintenance):
		return "maintenance"
	case errors.Is(v.Integrity, ErrConversion):
		return "conversion"
	case v.Integrity != nil:
		return "control"
	case v.Incomplete:
		return "check"
	case v.State.Format == 1:
		return "upgradeRequired"
	}
	return ""
}

// A missing state is only consistent with a never-initialized directory if
// no persisted business data exists. Do not descend into old login material.
func HasReplica(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		switch e.Name() {
		case "server.lock", "start.lock", "logs":
			continue
		case "ops":
			if e.IsDir() {
				if files, err := os.ReadDir(filepath.Join(dir, "ops")); err == nil && len(files) == 0 {
					continue
				}
			}
		}
		return true
	}
	return false
}

// Inspect runs without initialization, repair or activation. It is also
// used under an existing writer lease for the final maintenance checks.
func Inspect(dir string) Inspection {
	var v Inspection
	st, err := ReadState(filepath.Join(dir, "state.json"))
	if err != nil {
		if os.IsPermission(err) || os.IsNotExist(err) && !HasReplica(dir) {
			v.Incomplete = true
		} else {
			v.Integrity = ErrInvalidState
		}
	} else {
		v.State = st
	}
	ops := filepath.Join(dir, "ops")
	lg, err := opstore.OpenReadOnly(ops)
	if os.IsNotExist(err) {
		lg = opstore.EmptyReadOnly(ops)
		err = nil
	}
	if err != nil {
		if errors.Is(err, opstore.ErrProtected) {
			v.Integrity = opstore.ErrProtected
		} else {
			v.Incomplete = true
		}
	} else {
		v.Log = lg
		if lg.Protected() && v.Integrity == nil {
			v.Integrity = opstore.ErrProtected
		}
	}
	if v.Integrity == nil && st.Format != 0 && lg != nil {
		v.Journal, err = OpenJournal(dir, false)
		if err == nil {
			v.Scope, err = VerifySubmissions(dir, st, v.Journal, lg)
		}
		if err != nil {
			v.Integrity = err
		}
	}
	if errors.Is(v.Integrity, ErrConversion) {
		if phase, err := FormatStatus(dir); err == nil {
			v.ConversionPhase = phase
		}
	}
	// Test permissions without appending data or creating any file. The next
	// real write still handles ENOSPC, permission changes and uncertain sync.
	paths := []string{dir, ops}
	if lg != nil && st.NodeID != "" {
		paths = append(paths, filepath.Join(ops, st.NodeID+".jsonl"))
	}
	if v.Journal != nil {
		paths = append(paths, filepath.Dir(v.Journal.Path()), v.Journal.Path())
	}
	for _, path := range paths {
		fi, e := os.Lstat(path)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || fi.Mode().Perm()&0222 == 0 {
			v.Incomplete = true
			continue
		}
		if fi.Mode().IsRegular() {
			f, e := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
			if e != nil {
				v.Incomplete = true
			} else {
				f.Close()
			}
		}
	}
	return v
}

// ReserveWrite serializes membership and transport identity publication
// with local and replicated operations. No network work runs under this
// lease. Uncertainty must latch before the next waiting writer enters.
func (c *Core) ReserveWrite() (func(bool), error) {
	c.mu.Lock()
	if err := c.writableLocked(); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	return func(uncertain bool) {
		if uncertain {
			c.stopReplication()
			c.Log.Protect()
		}
		c.mu.Unlock()
	}, nil
}
