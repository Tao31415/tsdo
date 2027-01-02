package proc

import (
	"errors"
	"os"
	"path/filepath"

	"tsdo/internal/control"
	"tsdo/internal/i18n"
	"tsdo/internal/reminder"
)

// SubmissionLoss contains display metadata only. The comparison also binds
// the original plans, results, request digests and both local action IDs.
type SubmissionLoss struct {
	Server      []LossProgress
	Gaps        []control.Gap
	Client      []reminder.Item
	Unavailable bool
	RetryOnly   int
}

type LossProgress struct {
	ID, Generation, State string
	Version               control.Version
	Completed             uint64
	Total                 int
}

func (x SubmissionLoss) NeedsConfirmation() bool {
	return len(x.Gaps) != 0 || x.Unavailable || len(x.Server) != 0 || len(x.Client) != 0
}

func (u *Uninstall) Loss() SubmissionLoss { return u.loss }
func (u *Uninstall) ConfirmLoss()         { u.accepted = true }

func lossSummary(scope control.Scope, rows []control.Record, items []reminder.Item, unavailable bool) (SubmissionLoss, string, error) {
	loss := SubmissionLoss{Unavailable: unavailable}
	index := make(map[string]control.Record, len(rows))
	for _, r := range rows {
		if r.Replica != scope.Replica || !control.IsHex(r.Generation, 32) || !control.IsHex(r.ID, 32) || !control.IsHex(r.Digest, 64) {
			return loss, "", errors.New(i18n.T("cli.err.control"))
		}
		index[r.Generation+"/"+r.ID] = r
		switch {
		case r.Terminal():
			continue
		case r.State == control.StateNotExecuted && r.Completed() == 0 && !r.EndPending:
			loss.RetryOnly++
		default:
			loss.Server = append(loss.Server, LossProgress{r.ID, r.Generation, r.State, r.Version, r.Completed(), len(r.Plan.Steps)})
		}
	}
	var actions []reminder.Item
	for _, x := range items {
		if x.Replica != scope.Replica {
			continue
		}
		if !x.ResolvedBy(index[x.Generation+"/"+x.ID]) {
			loss.Client = append(loss.Client, x)
		}
		x.Muted = false
		actions = append(actions, x)
	}
	return loss, control.Fingerprint([]any{scope, rows, unavailable, actions}), nil
}

// A failed read of an independent ledger requires an explicit loss
// decision. A ledger inside the tree, or a tree inside the ledger, can
// never be authorized for deletion.
func (u *Uninstall) withLoss(scope control.Scope, rows []control.Record, gaps []control.Gap, finish func() error) error {
	store := reminder.ForReplica(u.dir)
	if filepath.IsAbs(store.Dir) && reminder.Overlap(u.dir, store.Dir) {
		return scopeError()
	}
	// The data file is atomically replaced on every mute. Bind the
	// directory and stable lock instead of pinning that file's inode.
	var dir, lock os.FileInfo
	if filepath.IsAbs(store.Dir) {
		dir, _ = os.Lstat(store.Dir)
		if dir != nil && dir.IsDir() {
			lock, _ = os.Lstat(filepath.Join(store.Dir, "pending.lock"))
		}
	}
	var visited bool
	compare := func(items []reminder.Item, unknown bool) error {
		visited = true
		same := func(prior os.FileInfo, path string) bool {
			if prior == nil {
				return true
			}
			now, err := os.Lstat(path)
			return err == nil && os.SameFile(prior, now)
		}
		path := filepath.Join(store.Dir, "pending.lock")
		if !same(dir, store.Dir) || !same(lock, path) || !same(u.ledgerRoot, store.Dir) || !same(u.ledgerLock, path) {
			return errors.New(i18n.T("cli.uninstall.changed"))
		}
		loss, fingerprint, err := lossSummary(scope, rows, items, unknown)
		loss.Gaps = gaps
		fingerprint = control.Fingerprint([]any{fingerprint, gaps})
		if err != nil {
			return err
		}
		if u.fingerprint == "" {
			u.loss, u.fingerprint, u.ledger = loss, fingerprint, store.Dir
			u.ledgerRoot, u.ledgerLock = dir, lock
		} else if fingerprint != u.fingerprint || store.Dir != u.ledger {
			return errors.New(i18n.T("cli.uninstall.changed"))
		}
		if finish == nil {
			return nil
		}
		if loss.NeedsConfirmation() && !u.accepted {
			return errors.New(i18n.T("cli.uninstall.required"))
		}
		return finish()
	}
	err := store.Inspect(func(items []reminder.Item) error { return compare(items, false) })
	if !visited && err != nil {
		return compare(nil, true)
	}
	return err
}
