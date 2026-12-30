package netx_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

func TestTailcatHandoffRecovery(t *testing.T) {
	for _, path := range []string{"recover", "removed", "ack-lost", "left", "offline"} {
		t.Run(path, func(t *testing.T) {
			remove := path == "removed"
			relay := testrelay.New(t)
			var lose, loseAck atomic.Bool
			a := newReplica(t, relay, func(h http.Handler) http.Handler { return h }, func(h http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/group/result" && loseAck.Load() {
						saved := httptest.NewRecorder()
						h.ServeHTTP(saved, r)
						if saved.Code == http.StatusNoContent && loseAck.Swap(false) {
							w.WriteHeader(http.StatusServiceUnavailable)
						} else {
							w.WriteHeader(saved.Code)
							w.Write(saved.Body.Bytes())
						}
						return
					}
					if r.URL.Path == "/group/redeem" && lose.Swap(false) {
						saved := httptest.NewRecorder()
						h.ServeHTTP(saved, r)
						w.WriteHeader(saved.Code)
						return
					}
					h.ServeHTTP(w, r)
				})
			})
			b, c := newReplica(t, relay), newReplica(t, relay)
			pair(t, a, b)
			inv, err := a.CreateInvitation()
			if err != nil {
				t.Fatal(err)
			}
			lose.Store(true)
			if _, err = c.JoinGroup(inv.Token); err == nil || c.groups.Status().PendingJoin == "" {
				t.Fatal("expected interrupted redemption")
			}
			verifyBetween(t, b, a)
			ga, gb := a.groups.Status(), b.groups.Status()
			if _, err = a.ChangeAdmin(ga, "start", gb.MemberID); err != nil {
				t.Fatal(err)
			}
			verifyBetween(t, a, b)
			if _, err = b.ChangeAdmin(b.groups.Status(), "accept", ga.MemberID); err != nil {
				t.Fatal(err)
			}
			verifyBetween(t, a, b)
			// No periodic engines in this fixture. A has persisted the release,
			// but the first exchange only carried B's acceptance back to A.
			if a.groups.Status().CanInvite() || a.groups.Status().CanLeave() || b.groups.Status().CanInvite() {
				t.Fatal("unsafe release gap")
			}
			verifyBetween(t, a, b)
			if !b.groups.Status().CanInvite() || !a.groups.Status().CanLeave() {
				t.Fatal("missing signed receipt")
			}
			if remove {
				if _, err = b.RemoveMember(b.groups.Status(), c.groups.Status().PendingJoin); err != nil {
					t.Fatal(err)
				}
				verifyBetween(t, a, b)
			}
			before := a.groups.Status()
			if path == "left" || path == "offline" {
				pending := c.groups.Status()
				if path == "left" {
					if _, err := a.LeaveGroup(before); err != nil {
						t.Fatal(err)
					}
				} else {
					a.net.Close()
				}
				if _, err := c.RecoverJoin(); err == nil || !reflect.DeepEqual(c.groups.Status(), pending) {
					t.Fatal("unreachable issuer resolved pending result")
				}
				admin := b.groups.Status()
				if !admin.CanRemove(pending.PendingJoin) || len(admin.Members) != 3 {
					t.Fatal("successor cannot identify outstanding registration")
				}
				if _, err := c.CancelJoin(pending); err != nil {
					t.Fatal(err)
				}
				c = restartReplicaAt(t, c, relay)
				ordinary, err := b.CreateInvitation()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := c.JoinGroup(ordinary.Token); err == nil || !reflect.DeepEqual(b.groups.Status(), admin) {
					t.Fatal("residual registration duplicated")
				}
				invite, err := b.CreateReplacement(admin, pending.PendingJoin)
				if err != nil {
					t.Fatal(err)
				}
				fresh, err := c.JoinGroup(invite.Token)
				if err != nil || fresh.MemberID == pending.PendingJoin || fresh.ID != ga.ID || fresh.Version != 5 ||
					fresh.AckPending || len(fresh.Members) != 3 || fresh.Members[2].Node != admin.Members[2].Node {
					t.Fatal("could not replace residual registration", err)
				}
				verifyBetween(t, c, b)
				return
			}
			if path == "ack-lost" {
				loseAck.Store(true)
				v, err := c.RecoverJoin()
				if err != nil || loseAck.Load() || !v.AckPending || v.State != group.Active {
					t.Fatal("lost final response changed membership", err)
				}
				verifyBetween(t, c, b)
			}
			a, c = restartReplicaAt(t, a, relay), restartReplicaAt(t, c, relay)
			v, err := c.RecoverJoin()
			if err != nil || v.AckPending || (v.State == group.Removed) != remove || a.groups.Status().Version != before.Version {
				t.Fatal("wrong recovered result", err)
			}
			if !remove {
				verifyBetween(t, c, b)
				if c.groups.Status().Version != 4 || c.groups.Status().ID != ga.ID {
					t.Fatal("did not follow successor")
				}
			}
		})
	}
}

// Bring up persistent listeners without a periodic engine advancing the
// handoff before the test observes the exact durable phase.
func restartReplicaAt(t *testing.T, r *replica, relay string) *replica {
	t.Helper()
	r.engine.Stop()
	r.net.Close()
	next := newReplicaAt(t, r.dir, relay)
	if _, err := next.net.Peers(t.Context()); err != nil {
		t.Fatal(err)
	}
	return next
}

func TestTailcatHandoffGap(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.JoinGroup(inv.Token); err != nil {
		t.Fatal(err)
	}
	ga, gb := a.groups.Status(), b.groups.Status()
	first, err := a.ChangeAdmin(ga, "start", gb.MemberID)
	if err != nil {
		t.Fatal(err)
	}
	verifyBetween(t, a, b)
	a, b = restartReplicaAt(t, a, relay), restartReplicaAt(t, b, relay)
	if _, err := b.ChangeAdmin(b.groups.Status(), "accept", ga.MemberID); err != nil {
		t.Fatal(err)
	}
	verifyBetween(t, a, b)
	checkGap := func() {
		t.Helper()
		for r, phase := range map[*replica]string{a: "released", b: "accepted"} {
			g := r.groups.Status()
			if g.Transfer == nil || g.Transfer.ID != first.Transfer.ID || g.Transfer.Phase != phase ||
				g.CanLeave() || g.CanInvite() || g.Version != ga.Version {
				t.Fatal("lost handoff phase", phase)
			}
			if _, err := r.CreateInvitation(); err == nil {
				t.Fatal("issued before succession")
			}
			if _, err := r.RemoveMember(g, c.groups.Status().MemberID); err == nil {
				t.Fatal("removed before succession")
			}
		}
		if _, err := a.ChangeAdmin(first, "cancel", gb.MemberID); err == nil {
			t.Fatal("undid release")
		}
	}
	checkGap()
	a, b = restartReplicaAt(t, a, relay), restartReplicaAt(t, b, relay)
	checkGap()
	// Only C runs its engine. It can exchange operations with both replicas
	// but must not receive or forward the private pending request.
	for _, peer := range []*replica{a, b, c} {
		if _, err := peer.CreateTodo("", "during transfer", "", 1, ""); err != nil {
			t.Fatal(err)
		}
	}
	c.engine.Start(t.Context())
	waitFor(t, "three origins during release", func() bool {
		c.engine.SyncNow()
		s := c.core.Snapshot()
		return len(s.Vector) == 3 && len(s.Todos) == 3 && reflect.DeepEqual(a.core.Vector(), s.Vector) &&
			reflect.DeepEqual(b.core.Vector(), s.Vector) && reflect.DeepEqual(a.core.Snapshot().Todos, s.Todos) &&
			reflect.DeepEqual(b.core.Snapshot().Todos, s.Todos)
	})
	c.engine.Stop()
	if c.groups.Status().Transfer != nil {
		t.Fatal("unrelated member received pending offer")
	}
	checkGap()
	// Interrupt the real HTTP exchange after B commits, before A sees its
	// signed reply. Neither service may depend on an in-memory handoff.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b.groups.OnAdvance(cancel)
	if a.net.VerifyMember(ctx, gb.MemberID) || !b.groups.Status().CanInvite() || a.groups.Status().CanLeave() {
		t.Fatal("expected committed succession with reply lost")
	}
	a, b = restartReplicaAt(t, a, relay), restartReplicaAt(t, b, relay)
	if !b.groups.Status().CanInvite() || a.groups.Status().CanLeave() || a.groups.Status().CanInvite() {
		t.Fatal("wrong authority after lost receipt and restart")
	}
	verifyBetween(t, a, b)
	if !a.groups.Status().CanLeave() || a.groups.Status().Version != ga.Version+1 {
		t.Fatal("did not resume original succession")
	}
}
