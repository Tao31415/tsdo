package netx_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

// S17. Interrupt the first rotation, after the departure is durable but
// before there can be a redemption. Restart with the real transport.
func TestTailcatMigrationResumeBeforeSend(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	old := c.groups.Status()
	oldAddr := a.groups.Network().Peers[1].Info
	rebuildReplica(t, b)
	gb, gc := applyMigration(t, b, c, migrationEntry(t, b))
	approveMigration(t, b, gb)
	c.groups.OnRebuild(func() error { return group.ErrSave })
	if _, err := c.ChangeMigration(gc, "confirm"); err == nil {
		t.Fatal("rotation failure ignored")
	}
	c = restartReplicaAt(t, c, relay)
	pending := c.groups.Status()
	if !pending.MigrationPending || pending.PendingJoin == "" || pending.State != group.Independent ||
		len(c.groups.Network().Peers) != 0 || b.groups.Status().Version != 1 {
		t.Fatal("incorrect state before redemption")
	}
	if _, err := c.CreateTodo("", "during interruption", "", 1, ""); err != nil {
		t.Fatal("offline edit failed")
	}
	joined, err := c.RecoverJoin()
	if err != nil || joined.MemberID != pending.PendingJoin || joined.ID != gb.ID || joined.AckPending ||
		joined.Version != 2 || len(joined.Members) != 2 || joined.MigrationPending {
		t.Fatal("could not finish the original application after restart")
	}
	fresh := b.groups.Network().Peers[0].Info
	if oldAddr.SyncAddr == fresh.SyncAddr || oldAddr.VerifyAddr == fresh.VerifyAddr || c.net.VerifyMember(t.Context(), old.Members[0].ID) {
		t.Fatal("old endpoints reused")
	}
	verifyBetween(t, c, b)
	c.engine.Start(t.Context())
	waitFor(t, "offline edit reached new group", func() bool {
		return len(b.core.Snapshot().Todos) == 1 && reflect.DeepEqual(b.core.Vector(), c.core.Vector())
	})
	if len(a.core.Snapshot().Todos) != 0 || b.groups.Status().Version != 2 {
		t.Fatal("old group received history or registration repeated")
	}
}

// The pairing listener drops either the request or the successful reply.
// Restart only C. B retains the live grant until the original deadline.
func TestTailcatMigrationRecovery(t *testing.T) {
	for _, stage := range []string{"unsent", "lost", "unsigned", "cancel", "replace", "removed"} {
		t.Run(stage, func(t *testing.T) {
			base := time.Now().UTC()
			var elapsed atomic.Int64
			now := func() time.Time { return base.Add(time.Duration(elapsed.Load())) }
			relay := testrelay.New(t)
			start := func(dir string) *replica { return newReplicaWithClock(t, dir, relay, now) }
			a, c := start(t.TempDir()), start(t.TempDir())
			var requests, commits atomic.Int32
			var forged atomic.Bool
			b := newReplicaWithClock(t, t.TempDir(), relay, now, func(h http.Handler) http.Handler { return h }, func(h http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/group/result/challenge" && forged.CompareAndSwap(true, false) {
						http.Error(w, group.ErrResultGone.Error(), http.StatusConflict)
						return
					}
					if r.URL.Path != "/migration/redeem" {
						h.ServeHTTP(w, r)
						return
					}
					first := requests.Add(1) == 1
					if first && stage == "unsent" {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					rec := httptest.NewRecorder()
					h.ServeHTTP(rec, r)
					if rec.Code == 200 {
						commits.Add(1)
					}
					w.WriteHeader(rec.Code)
					if !first {
						w.Write(rec.Body.Bytes())
					}
				})
			})
			pair(t, a, b)
			joinSuccessionGroup(t, a, c)
			old := c.groups.Status()
			rebuildReplica(t, b)
			gb, gc := applyMigration(t, b, c, migrationEntry(t, b))
			approveMigration(t, b, gb)
			if _, err := c.ChangeMigration(gc, "confirm"); err == nil || requests.Load() != 1 {
				t.Fatal("missing interruption")
			}
			c.net.Close()
			c = start(c.dir)
			pending := c.groups.Status()
			id := pending.PendingJoin
			if id == "" || !pending.MigrationPending || len(c.groups.Network().Peers) != 0 || c.net.Ready() {
				t.Fatal("pending replica has active connections")
			}
			if _, err := c.CreateTodo("", "offline after restart", "", 1, ""); err != nil {
				t.Fatal("cannot edit independently")
			}
			if stage == "unsigned" {
				forged.Store(true)
				if _, err := c.RecoverJoin(); err == nil || forged.Load() || requests.Load() != 1 || !reflect.DeepEqual(c.groups.Status(), pending) {
					t.Fatal("unsigned absence triggered a send")
				}
			}
			if stage == "unsent" || stage == "lost" || stage == "unsigned" {
				expected := int32(1)
				if stage == "unsent" {
					expected = 2
					if commits.Load() != 0 || b.groups.Status().Version != 1 {
						t.Fatal("request reached issuer")
					}
				}
				v, err := c.RecoverJoin()
				if err != nil || v.MemberID != id || v.ID != gb.ID || v.AckPending || v.Version != 2 ||
					requests.Load() != expected || commits.Load() != 1 || len(b.groups.Status().Members) != 2 ||
					!reflect.DeepEqual(v.Members, b.groups.Status().Members) {
					t.Fatal("incorrect resume or duplicate redemption")
				}
				if _, err := c.RecoverJoin(); err == nil {
					t.Fatal("second recovery")
				}
			} else {
				if commits.Load() != 1 || b.groups.Status().Version != 2 {
					t.Fatal("no residual registration")
				}
				if stage == "cancel" {
					b.net.Close()
				}
				cancelled, err := c.CancelJoin(pending)
				if err != nil || !cancelled.Left || cancelled.MigrationResidual != id || !cancelled.CanMigrate || cancelled.PendingJoin != "" ||
					len(c.groups.Network().Peers) != 0 || c.net.Ready() {
					t.Fatal("offline cancellation lost ability to verify again")
				}
				c.net.Close()
				c = start(c.dir)
				if _, err := c.RecoverJoin(); err == nil || !reflect.DeepEqual(c.groups.Status(), cancelled) ||
					len(c.core.Snapshot().Todos) != 1 || c.net.VerifyMember(t.Context(), old.Members[0].ID) {
					t.Fatal("cancelled migration reconnected")
				}
				if stage == "cancel" {
					b = start(b.dir)
					if v, err := b.RemoveMember(b.groups.Status(), id); err != nil || v.Version != 3 || len(v.Members) != 1 {
						t.Fatal("administrator could not remove residual member")
					}
					return
				}
				elapsed.Store(int64(group.ResultTTL))
				inv, err := b.CreateReplacement(b.groups.Status(), id)
				if err != nil {
					t.Fatal("cannot prepare ordinary replacement")
				}
				if _, err := c.JoinGroup(inv.Token); err == nil {
					t.Fatal("ordinary replacement bypassed migration")
				}
				host, applicant := applyMigration(t, b, c, migrationEntry(t, b))
				if host.Migration.Request == gb.Migration.Request || host.Migration.Approved {
					t.Fatal("stale decision")
				}
				body := map[string]any{"id": host.Migration.ID, "request": host.Migration.Request, "confirm": true}
				request(t, b.HC, b.Base, "POST /group/migration/approve", body, 400)
				body["replace"] = gb.MemberID
				request(t, c.HC, c.Base, "POST /group/migration/confirm", body, 409)
				request(t, b.HC, b.Base, "POST /group/migration/approve", body, 409)
				approveMigration(t, b, host)
				if stage == "removed" {
					if _, err := b.RemoveMember(b.groups.Status(), id); err != nil {
						t.Fatal("removal blocked")
					}
					if _, err := c.ChangeMigration(applicant, "confirm"); err == nil || b.groups.Status().Version != 3 ||
						len(b.groups.Status().Members) != 1 || c.groups.Status().State != group.Independent ||
						len(c.groups.Network().Peers) != 0 || len(b.core.Snapshot().Todos) != 0 {
						t.Fatal("vanished target became new admission")
					}
					return
				}
				joined, err := c.ChangeMigration(applicant, "confirm")
				if err != nil || joined.MemberID == id || joined.MemberID == old.MemberID || joined.ID != gb.ID ||
					joined.Version != 3 || joined.AckPending || len(joined.Members) != 2 || b.groups.Status().LastRemoval != 3 ||
					len(b.groups.Status().Members) != 2 || commits.Load() != 2 {
					t.Fatal("residual registration was not replaced in one version")
				}
			}
			if _, err := b.CreateTodo("", "new group only", "", 1, ""); err != nil {
				t.Fatal("cannot edit new group")
			}
			verifyBetween(t, c, b)
			c.engine.Start(t.Context())
			waitFor(t, "new group histories", func() bool {
				return len(c.core.Snapshot().Todos) == 2 && reflect.DeepEqual(c.core.Vector(), b.core.Vector())
			})
			c.engine.Stop()
			if _, err := c.LeaveGroup(c.groups.Status()); err != nil {
				t.Fatal("cannot leave rebuilt group")
			}
			inv, err := a.CreateReplacement(a.groups.Status(), old.MemberID)
			if err != nil {
				t.Fatal("old administrator cannot prepare replacement")
			}
			if _, err := c.JoinGroup(inv.Token); err == nil || len(a.core.Snapshot().Todos) != 0 ||
				len(c.groups.Network().Peers) != 0 || len(c.core.Snapshot().Todos) != 2 {
				t.Fatal("new history crossed the group boundary")
			}
		})
	}
}

// Never wait for an unavailable issuer to approve local cancellation.
// Even a successful remote registration must not restore a canceled lease.
func TestTailcatMigrationCancelDuringRecovery(t *testing.T) {
	relay := testrelay.New(t)
	a, c := newReplica(t, relay), newReplica(t, relay)
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	var stalled atomic.Bool
	b := newReplica(t, relay, func(h http.Handler) http.Handler { return h }, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/migration/redeem":
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				w.WriteHeader(rec.Code)
			case r.URL.Path == "/group/result/challenge" && stalled.CompareAndSwap(true, false):
				close(entered)
				select {
				case <-release:
				case <-r.Context().Done():
				}
			default:
				h.ServeHTTP(w, r)
			}
		})
	})
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	rebuildReplica(t, b)
	gb, gc := applyMigration(t, b, c, migrationEntry(t, b))
	approveMigration(t, b, gb)
	if _, err := c.ChangeMigration(gc, "confirm"); err == nil {
		t.Fatal("expected lost response")
	}
	v := c.groups.Status()
	stalled.Store(true)
	ended := make(chan error, 1)
	go func() { _, err := c.RecoverJoin(); ended <- err }()
	select {
	case <-entered:
	case <-time.After(6 * time.Second):
		t.Fatal("recovery not attempted")
	}
	next, err := c.CancelJoin(v)
	if err != nil || next.MigrationResidual != v.PendingJoin || !next.Left {
		t.Fatal("blocked cancellation")
	}
	select {
	case err := <-ended:
		if err == nil {
			t.Fatal("canceled response installed")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("request not interrupted")
	}
	if !reflect.DeepEqual(c.groups.Status(), next) || len(c.groups.Network().Peers) != 0 || len(b.groups.Status().Members) != 2 {
		t.Fatal("cancellation changed registration or resumed sync")
	}
}
