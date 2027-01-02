package proc

import (
	"context"
	"errors"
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
	dir, base, bound       string
	keepData               bool
	info                   os.FileInfo
	tree                   removalTree
	loss                   SubmissionLoss
	fingerprint, ledger    string
	ledgerRoot, ledgerLock os.FileInfo
	accepted               bool
}

func PrepareUninstall(ctx context.Context, dir, base string, keepData bool) (*Uninstall, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New(i18n.T("cli.err.state"))
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if !keepData {
		original, e := os.Stat(dir)
		selected, err := os.Lstat(abs)
		if e != nil || err != nil || !selected.IsDir() || !os.SameFile(original, selected) || !localEntry(selected, selected) {
			return nil, scopeError()
		}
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
	return u.inspect(nil, nil)
}

func (u *Uninstall) inspect(marker os.FileInfo, finish func() error) error {
	dir := u.dir
	invalid := errors.New(i18n.T("cli.err.state"))
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || filepath.Dir(dir) == dir {
		return invalid
	}
	if u.info != nil && !os.SameFile(u.info, fi) {
		return errors.New(i18n.T("cli.err.replica"))
	}
	tree, err := inspectTree(dir, fi, marker)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "state.json")
	st, err := core.ReadState(path)
	if err != nil {
		return invalid
	}
	if st.Format != 2 {
		return errors.New(i18n.T("cli.err.upgradeRequired"))
	}
	journal, err := core.OpenJournal(dir, false)
	if err != nil {
		return errors.New(i18n.T("cli.err.control"))
	}
	lg, err := opstore.OpenReadOnly(filepath.Join(dir, "ops"))
	if err != nil || lg.Protected() {
		return errors.New(i18n.T("cli.err.history"))
	}
	scope, err := core.VerifySubmissions(dir, st, journal, lg)
	if err != nil {
		return errors.New(i18n.T("cli.err.control"))
	}
	if err := checkMembership(group.New(dir, st.NodeID).Status()); err != nil {
		return err
	}
	rows, err := journal.Records()
	if err != nil {
		return errors.New(i18n.T("cli.err.control"))
	}
	archived, gaps, e := core.RetiredRecords(dir, st)
	if e != nil {
		return errors.New(i18n.T("cli.err.control"))
	}
	rows = append(rows, archived...)
	if u.info == nil {
		u.info, u.tree = fi, tree
	} else if !tree.matches(u.tree) {
		return errors.New(i18n.T("cli.uninstall.changed"))
	}
	return u.withLoss(scope, rows, gaps, finish)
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
	if u.loss.NeedsConfirmation() && !u.accepted {
		return errors.New(i18n.T("cli.uninstall.required"))
	}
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
	lease, err := reserve(abs)
	if err != nil {
		return errors.New(i18n.T("cli.err.busy"))
	}
	defer lease.Close()
	if err = u.checkRemovable(); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(abs), ".tsdo-uninstall-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	dst := filepath.Join(tmp, "replica")
	// The marker closes the lease-to-rename gap on Windows. A sender
	// preparing the first action in a previously absent ledger checks it too.
	path := filepath.Join(abs, removing)
	if err = os.Mkdir(path, 0700); err != nil {
		return err
	}
	marker, err := os.Lstat(path)
	if err != nil || !marker.IsDir() {
		return scopeError()
	}
	defer func() {
		if cur, err := os.Lstat(path); err == nil && os.SameFile(cur, marker) {
			os.Remove(path)
		}
	}()
	err = u.inspect(marker, func() error {
		if err := lease.Close(); err != nil {
			return err
		}
		return os.Rename(abs, dst)
	})
	if err != nil {
		return err
	}

	// Re-open the detached directory by identity. If a concurrent change
	// slipped through, restore only to a vacant path and keep every file.
	detached := *u
	detached.dir = dst
	var verified removalTree
	err = detached.inspect(marker, func() error {
		var err error
		verified, err = inspectTree(dst, u.info, marker)
		if err != nil || !verified.matches(u.tree) {
			return scopeError()
		}
		return nil
	})
	if err != nil {
		if _, e := os.Lstat(abs); !os.IsNotExist(e) || os.Rename(dst, abs) != nil {
			return errors.New(i18n.T("cli.uninstall.retained", dst))
		}
		return err
	}
	if err := verified.erase(dst, u.info); err != nil {
		return errors.New(i18n.T("cli.uninstall.incomplete", dst))
	}
	return nil
}
