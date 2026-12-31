package netx_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

// S19. D was never in the old group. Retire both A and B before D
// opens its own window, and use independent listeners after restart.
func TestTailcatMigrationHandoff(t *testing.T) {
	for _, stage := range []string{"review", "approved"} {
		t.Run(stage, func(t *testing.T) {
			relay := testrelay.New(t)
			a, b, c, d := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
			pair(t, a, b)
			joinSuccessionGroup(t, a, c)
			old := c.groups.Status()
			former := append(a.groups.Network().Peers, c.groups.Network().Peers...)
			rebuildReplica(t, b)
			joinSuccessionGroup(t, b, d)
			if _, err := c.CreateTodo("", "offline", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			entry := migrationEntry(t, b)
			gb, gc := applyMigration(t, b, c, entry)
			if stage == "approved" {
				approveMigration(t, b, gb)
				expectApproval(t, b, c)
			}
			releaseTo(t, b, d)
			if b.groups.Status().Migration != nil || d.groups.Status().CanHostMigration {
				t.Fatal("review or authority survived the gap")
			}
			verifyBetween(t, b, d)
			if b.groups.Status().CanHostMigration || !d.groups.Status().CanHostMigration {
				t.Fatal("successor did not inherit verification authority")
			}
			a.net.Close()
			b.net.Close()
			d = restartReplicaAt(t, d, relay)
			peers, err := d.net.Peers(t.Context())
			if err != nil || len(peers) != 1 || peers[0].MemberID != gb.MemberID || !d.groups.Status().CanHostMigration {
				t.Fatal("unexpected peer or missing authority after restart")
			}
			data, err := os.ReadFile(filepath.Join(d.dir, "group.json"))
			if err != nil || bytes.Contains(data, []byte(entry.Token)) {
				t.Fatal("unexpected private window state")
			}
			for _, peer := range former {
				if bytes.Contains(data, []byte(peer.Info.SyncAddr)) || bytes.Contains(data, []byte(peer.Info.VerifyAddr)) {
					t.Fatal("old connection material crossed handoff")
				}
			}
			if _, err := c.ChangeMigration(gc, "confirm"); err == nil || c.groups.Status().ID != old.ID || len(d.core.Snapshot().Todos) != 0 {
				t.Fatal("previous approval applied after handoff")
			}
			if current := c.groups.Status(); current.Migration != nil {
				if _, err := c.ChangeMigration(current, "cancel"); err != nil {
					t.Fatal("cannot cancel obsolete review")
				}
			}
			gd, fresh := applyMigration(t, d, c, migrationEntry(t, d))
			if fresh.Migration.ID == gc.Migration.ID || fresh.Migration.Request == gc.Migration.Request ||
				fresh.Migration.Approved || !reflect.DeepEqual(fresh.Migration, gd.Migration) {
				t.Fatal("successor reused the previous decision")
			}
			approveMigration(t, d, gd)
			joined, err := c.ChangeMigration(fresh, "confirm")
			if err != nil || joined.ID != gb.ID || joined.MemberID == old.MemberID || joined.AckPending ||
				joined.Version != 4 || len(joined.Members) != 3 || !reflect.DeepEqual(joined.Members, d.groups.Status().Members) {
				t.Fatal("failed to admit exactly once under D")
			}
			verifyBetween(t, c, d)
			c.engine.Start(t.Context())
			waitFor(t, "offline history reached successor", func() bool {
				return len(d.core.Snapshot().Todos) == 1 && reflect.DeepEqual(c.core.Vector(), d.core.Vector())
			})
		})
	}
}

// A lost response before transfer remains a read-only delivery at B.
// D may revoke C but cannot reissue the response or extend its lifetime.
func TestTailcatMigrationHandoffDelivery(t *testing.T) {
	for _, stage := range []string{"recover", "removed", "expired"} {
		t.Run(stage, func(t *testing.T) {
			base := time.Now().UTC()
			var elapsed atomic.Int64
			now := func() time.Time { return base.Add(time.Duration(elapsed.Load())) }
			relay := testrelay.New(t)
			rep := func() *replica { return newReplicaWithClock(t, t.TempDir(), relay, now) }
			a, c, d := rep(), rep(), rep()
			var drops atomic.Int32
			b := newReplicaWithClock(t, t.TempDir(), relay, now, func(h http.Handler) http.Handler { return h }, func(h http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/migration/redeem" {
						drops.Add(1)
						rec := httptest.NewRecorder()
						h.ServeHTTP(rec, r)
						w.WriteHeader(rec.Code)
						return
					}
					h.ServeHTTP(w, r)
				})
			})
			pair(t, a, b)
			joinSuccessionGroup(t, a, c)
			rebuildReplica(t, b)
			joinSuccessionGroup(t, b, d)
			gb, gc := applyMigration(t, b, c, migrationEntry(t, b))
			approveMigration(t, b, gb)
			if _, err := c.ChangeMigration(gc, "confirm"); err == nil || !c.groups.Status().MigrationPending || drops.Load() != 1 {
				t.Fatal("response was not lost")
			}
			m := gb.Migration
			id := c.groups.Status().PendingJoin
			q := group.ResultQuery{GroupID: gb.ID, InvitationID: m.Request, MemberID: id, Action: "fetch", ClientNonce: m.ID}
			elapsed.Store(int64(2 * time.Hour))
			verifyBetween(t, d, b)
			releaseTo(t, b, d)
			verifyBetween(t, b, d)
			if v, err := d.groups.Challenge(q); err == nil && v.Available {
				t.Fatal("receipt leaked to successor")
			}
			if stage == "removed" {
				if _, err := d.RemoveMember(d.groups.Status(), id); err != nil {
					t.Fatal(err)
				}
				verifyBetween(t, b, d)
			}
			before := d.groups.Status()
			elapsed.Store(int64(group.ResultTTL - time.Nanosecond))
			if v, err := b.groups.Challenge(q); err != nil || !v.Available {
				t.Fatal("receipt retired early")
			}
			if stage == "expired" {
				elapsed.Store(int64(group.ResultTTL))
			}
			got, err := c.RecoverJoin()
			switch stage {
			case "expired":
				if err == nil || !c.groups.Status().MigrationPending || len(c.groups.Network().Peers) != 0 {
					t.Fatal("handoff renewed expired delivery")
				}
			case "removed":
				if err != nil || got.State != group.Removed || len(c.groups.Network().Peers) != 0 {
					t.Fatal("receipt restored revoked membership")
				}
			case "recover":
				if err != nil || got.MemberID != id || got.AckPending {
					t.Fatal("original receipt unavailable")
				}
				verifyBetween(t, c, d)
				if c.groups.Status().Version != before.Version || !reflect.DeepEqual(c.groups.Status().Members, before.Members) {
					t.Fatal("recipient did not verify the current roster")
				}
			}
			if drops.Load() != 1 || d.groups.Status().Version != before.Version || !reflect.DeepEqual(d.groups.Status().Members, before.Members) {
				t.Fatal("recovery registered a second member")
			}
		})
	}
}
