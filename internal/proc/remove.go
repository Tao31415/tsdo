package proc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/opstore"
)

const removing = "remove.lock"

// Uninstall pins the replica and the service selected before confirmation.
// A different writer or another removable directory at the same path must
// never inherit the user's answer.
type Uninstall struct {
	dir, base, bound string
	keepData         bool
	info             os.FileInfo
	state            core.State
}

func PrepareUninstall(ctx context.Context, dir, base string, keepData bool) (*Uninstall, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	bound, err := Probe(ctx, abs, base)
	if err != nil {
		return nil, err
	}
	u := &Uninstall{dir: abs, base: base, bound: bound, keepData: keepData}
	if !keepData {
		if err := u.checkRemovable(); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// Check eligibility before shutdown and again under the exclusive lease.
// Do not call core.Open here. It can create or repair missing state.
func (u *Uninstall) checkRemovable() error {
	dir := u.dir
	invalid := errors.New(i18n.T("cli.err.state"))
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || filepath.Dir(dir) == dir {
		return invalid
	}
	if u.info != nil && !os.SameFile(u.info, fi) {
		return errors.New(i18n.T("cli.err.replica"))
	}
	dirInfo := fi
	path := filepath.Join(dir, "state.json")
	fi, err = os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 65536 {
		return invalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return invalid
	}
	var st core.State
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&st) != nil || dec.Decode(new(any)) != io.EOF || !opstore.ValidNode(st.NodeID) || st.CreatedAt.IsZero() {
		return invalid
	}
	if u.info == nil {
		u.info, u.state = dirInfo, st
	} else if st.NodeID != u.state.NodeID || !st.CreatedAt.Equal(u.state.CreatedAt) {
		return errors.New(i18n.T("cli.err.replica"))
	}
	return checkMembership(group.New(dir, st.NodeID).Status())
}

func checkMembership(status group.Status) error {
	// A release changes the displayed role before the successor has
	// acknowledged it. Never infer completion from the role alone.
	switch {
	case status.PendingJoin != "":
		return errors.New(i18n.T("api.group_join_pending"))
	case status.SuccessionConflict:
		return errors.New(i18n.T("api.group_succession_conflict"))
	case status.Transfer != nil:
		switch status.Transfer.Phase {
		case "released", "accepted":
			return errors.New(i18n.T("cli.uninstall.receipt"))
		default:
			return errors.New(i18n.T("cli.uninstall.pending"))
		}
	case status.SuccessionPending:
		return errors.New(i18n.T("api.group_succession_pending"))
	case status.State == group.Independent, status.CanLeave():
		return nil
	case status.CanEnd():
		return errors.New(i18n.T("group.endFirst"))
	case status.CanInvite():
		return errors.New(i18n.T("cli.uninstall.transfer"))
	default:
		return errors.New(i18n.T("cli.err.group"))
	}
}

// Run rechecks the selection after the prompt. No reservation is held
// during user input or while waiting for the writer to exit.
func (u *Uninstall) Run(wait time.Duration) error {
	if !u.keepData {
		if err := u.checkRemovable(); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	bound, err := Probe(ctx, u.dir, u.base)
	if err != nil {
		return err
	}
	if bound != u.bound {
		return errors.New(i18n.T("cli.err.replica"))
	}
	if bound != "" {
		if err := stopBound(ctx, u.dir, u.base, bound, wait); err != nil {
			return err
		}
	}
	if u.keepData {
		return nil
	}
	return u.removeStopped()
}

// Reserve both the port and directory again. Detach the checked directory
// before traversal so a subsequent start cannot be removed.
func (u *Uninstall) removeStopped() error {
	abs, base := u.dir, u.base
	ln, err := net.Listen("tcp", strings.TrimPrefix(base, "http://"))
	if err != nil {
		return errors.New(i18n.T("cli.err.replica"))
	}
	defer ln.Close()
	lease, err := Acquire(abs)
	if err != nil {
		return errors.New(i18n.T("cli.err.busy"))
	}
	defer lease.Close()
	if err = u.checkRemovable(); err != nil {
		return err
	}
	if _, e := os.Lstat(filepath.Join(abs, "start.lock")); !os.IsNotExist(e) {
		return errors.New(i18n.T("cli.err.busy"))
	}
	tmp, err := os.MkdirTemp(filepath.Dir(abs), ".tsdo-uninstall-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	dst := filepath.Join(tmp, "replica")
	// Windows cannot move the directory with the lock file open. Prevent a
	// new writer from starting during the close/rename interval on all OSes.
	marker := filepath.Join(abs, removing)
	if err = os.Mkdir(marker, 0700); err != nil {
		return err
	}
	if err = lease.Close(); err != nil {
		os.Remove(marker)
		return err
	}
	if err = os.Rename(abs, dst); err != nil {
		os.Remove(marker)
		return err
	}
	return os.RemoveAll(dst)
}
