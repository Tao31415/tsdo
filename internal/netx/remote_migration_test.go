package netx_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"tailscale.com/types/key"
	"tsdo/internal/group"
	"tsdo/internal/netx"
	"tsdo/internal/testrelay"
)

// S15. A fresh tunnel may still be establishing its relay connection
// five seconds after the local request to open the window has returned.
func TestTailcatMigrationSlowRelay(t *testing.T) {
	var ready atomic.Pointer[time.Time]
	var delayed atomic.Bool
	relay := testrelay.NewWithConnectHook(t, func() {
		if at := ready.Load(); at != nil && time.Now().Before(*at) {
			delayed.Store(true)
			time.Sleep(time.Until(*at))
		}
	})
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	rebuildReplica(t, b)
	entry := migrationEntry(t, b)
	at := time.Now().Add(5500 * time.Millisecond)
	ready.Store(&at)
	gb, gc := applyMigration(t, b, c, entry)
	if !delayed.Load() || time.Now().Before(at) {
		t.Fatal("application bypassed delayed relay")
	}
	if !reflect.DeepEqual(gb.Migration, gc.Migration) || !gb.Migration.ExpiresAt.Equal(entry.ExpiresAt) ||
		gb.Migration.Approved || len(gb.Members) != 1 {
		t.Fatal("slow verification altered the window or admitted the applicant")
	}
}

// A genuine second statement from the same synthetic administrator,
// signed for exactly the same claim but naming a different pairing address.
type changedIssuer struct {
	*netx.TailcatNet
	change atomic.Bool
	other  string
	signer *replica
	t      *testing.T
}

func (n *changedIssuer) OpenMigration(ctx context.Context, v group.Status, h http.Handler, changed func()) (group.Invitation, error) {
	var claim atomic.Pointer[group.MigrationClaim]
	return n.TailcatNet.OpenMigration(ctx, v, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/migration/apply" {
			data, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(data))
			var c group.MigrationClaim
			if json.Unmarshal(data, &c) == nil {
				claim.Store(&c)
			}
		}
		if r.URL.Path != "/migration/grant" || !n.change.Load() {
			h.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		var g group.MigrationGrant
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &g) != nil || g.ID == "" {
			w.WriteHeader(rec.Code)
			w.Write(rec.Body.Bytes())
			return
		}
		g.Issuer, g.Signature = n.other, nil
		g.Signature = signFixture(n.t, n.signer, "migration-grant", struct {
			Grant group.MigrationGrant
			Claim group.MigrationClaim
		}{g, *claim.Load()})
		json.NewEncoder(w).Encode(g)
	}), changed)
}

func expectApproval(t *testing.T, b, c *replica) {
	t.Helper()
	x := b.groups.Status().Migration
	if x == nil || !x.Approved {
		t.Fatal("missing approval")
	}
	waitFor(t, "signed approval and matching deadline", func() bool {
		y, err := c.GetGroup()
		return err == nil && reflect.DeepEqual(x, y.Migration)
	})
}

// Present a second signed directory at the same version on the actual
// old-group verification service, keeping both transport commitments valid.
func conflictingDirectory(t *testing.T, a, c *replica) {
	t.Helper()
	for _, peer := range a.groups.Network().Peers {
		if peer.MemberID != c.groups.Status().MemberID {
			continue
		}
		k := key.NewNode()
		client := tunnelClient(t, peer.Info.VerifyAddr, peer.Info.Port, k)
		challenge := request(t, client, "http://verify", "POST /verify/challenge", nil, 200)
		p, err := a.groups.Present(peer.MemberID, k.Public().UntypedHexString(), key.NewNode().Public().UntypedHexString(), string(challenge))
		if err != nil {
			t.Fatal(err)
		}
		info := p.Sync[p.From]
		info.Port++
		p.Sync[p.From] = info
		raw, _ := json.Marshal(info)
		h := sha256.Sum256(append([]byte("tsdo/endpoints/v1\x00"), raw...))
		p.Roster.Members[0].Connection = hex.EncodeToString(h[:])
		p.Signature = signFixture(t, a, "roster", p.Roster)
		p.Proof = nil
		p.Proof = signFixture(t, a, "verify-membership", p)
		request(t, client, "http://verify", "POST /verify", p, 403)
		return
	}
	t.Fatal("old group peer missing")
}

// S16. Stop the real redemption just before the issuer checks it. The
// applicant has already disconnected and cannot repair a failed move by
// resuming the old group. For applicant-first changes, hold at review.
func TestTailcatMigrationRecheck(t *testing.T) {
	for _, side := range []string{"host", "applicant"} {
		for _, change := range []string{"removal", "conflict", "target"} {
			t.Run(side+"/"+change, func(t *testing.T) {
				relay := testrelay.New(t)
				atRedeem, proceed := make(chan struct{}), make(chan struct{})
				defer func() {
					select {
					case <-proceed:
					default:
						close(proceed)
					}
				}()
				b := newReplica(t, relay, func(h http.Handler) http.Handler { return h }, func(h http.Handler) http.Handler {
					return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.URL.Path == "/migration/redeem" {
							close(atRedeem)
							select {
							case <-proceed:
							case <-r.Context().Done():
								return
							}
						}
						h.ServeHTTP(w, r)
					})
				})
				a, c, d := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
				pair(t, a, b)
				joinSuccessionGroup(t, a, d, c)
				verifyBetween(t, d, a)
				verifyBetween(t, b, a)
				rebuildReplica(t, b)
				var successor string
				if side == "host" && change == "target" {
					next := newReplica(t, relay)
					joinSuccessionGroup(t, b, next)
					successor = next.groups.Status().MemberID
				}
				var redirect *changedIssuer
				if side == "applicant" && change == "target" {
					other, err := a.net.Pairing(t.Context())
					if err != nil || other == "" {
						t.Fatal("no other issuer")
					}
					redirect = &changedIssuer{TailcatNet: b.net, other: other, signer: b, t: t}
					b.server.SetPairing(redirect)
				}
				for _, r := range []*replica{b, c} {
					if _, err := r.CreateTodo("", "private-"+r.core.NodeID(), "", 1, ""); err != nil {
						t.Fatal(err)
					}
				}
				prev, initial := c.groups.Status(), b.groups.Status()
				bs, cs := b.core.Snapshot(), c.core.Snapshot()
				entry := migrationEntry(t, b)
				gb, gc := applyMigration(t, b, c, entry)
				approveMigration(t, b, gb)
				expectApproval(t, b, c)
				result := make(chan error, 1)
				if side == "host" {
					go func() { _, err := c.ChangeMigration(gc, "confirm"); result <- err }()
					select {
					case <-atRedeem:
					case <-time.After(8 * time.Second):
						t.Fatal("cutover not observed")
					}
					if g := c.groups.Status(); g.State != group.Independent || !g.MigrationPending || len(c.groups.Network().Peers) != 0 {
						t.Fatal("old group still active")
					}
				}
				if change == "removal" {
					if _, err := a.RemoveMember(a.groups.Status(), prev.MemberID); err != nil {
						t.Fatal(err)
					}
				}
				if side == "host" {
					switch change {
					case "removal":
						verifyBetween(t, d, a)
						if _, err := d.ApplyMigration(d.groups.Status(), entry.Token); err == nil {
							t.Fatal("second application installed")
						}
					case "conflict":
						e, err := d.groups.ParseMigration(entry.Token)
						if err != nil {
							t.Fatal(err)
						}
						x, err := d.groups.StartMigration(e, d.groups.Status())
						if err != nil {
							t.Fatal(err)
						}
						claim := x.Claim()
						claim.History.Roster.Members[0].Connection = claim.Fresh
						resignClaim(t, d, a, e, &claim)
						client, stop := d.net.PairClient(e.Address)
						defer stop()
						request(t, client, "http://migration", "POST /migration/apply", claim, 409)
					case "target":
						g, err := b.ChangeAdmin(b.groups.Status(), "start", successor)
						if err != nil {
							t.Fatal(err)
						}
						if _, err = b.ChangeAdmin(g, "cancel", successor); err != nil {
							t.Fatal(err)
						}
					}
					if b.groups.Status().Migration != nil {
						t.Fatal("obsolete grant survived")
					}
					close(proceed)
					if <-result == nil {
						t.Fatal("obsolete grant redeemed")
					}
					if g := c.groups.Status(); g.State != group.Independent || !g.Left || g.PendingJoin != "" || len(c.groups.Network().Peers) != 0 {
						t.Fatal("rejection did not leave an independent replica")
					}
				} else {
					switch change {
					case "removal":
						c.net.VerifyMember(t.Context(), a.groups.Status().MemberID)
						if c.groups.Status().State != group.Removed {
							t.Fatal("removal did not reach C")
						}
					case "conflict":
						conflictingDirectory(t, a, c)
					case "target":
						redirect.change.Store(true)
					}
					if _, err := c.ChangeMigration(gc, "confirm"); err == nil {
						t.Fatal("applicant confirmed after a change")
					}
					if g := c.groups.Status(); g.ID != prev.ID || g.MemberID != prev.MemberID || g.Migration != nil {
						t.Fatal("incorrect local rejection")
					}
					waitFor(t, "withdrawal of disqualified claim", func() bool { return b.groups.Status().Migration == nil })
					select {
					case <-atRedeem:
						t.Fatal("unexpected redemption")
					default:
					}
				}
				if v := b.groups.Status(); v.Version != initial.Version || !reflect.DeepEqual(v.Members, initial.Members) || v.Migration != nil {
					t.Fatal("unexpected registration")
				}
				for r, unchanged := range map[*replica]bool{b: reflect.DeepEqual(bs.Vector, b.core.Vector()) && reflect.DeepEqual(bs.Todos, b.core.Snapshot().Todos), c: reflect.DeepEqual(cs.Vector, c.core.Vector()) && reflect.DeepEqual(cs.Todos, c.core.Snapshot().Todos)} {
					if !unchanged || len(r.core.Snapshot().Todos) != 1 {
						t.Fatal("unapproved history transfer")
					}
				}
			})
		}
	}
}

// S20. Only the stores' invitation and receipt clocks advance. The public
// API, pairing and verification listeners, registration and recovery are real.
func TestTailcatMigrationDeadlines(t *testing.T) {
	for _, stage := range []string{"window", "grant", "ack", "recover", "expire"} {
		t.Run(stage, func(t *testing.T) {
			base := time.Now().UTC()
			var elapsed atomic.Int64
			clock := func() time.Time { return base.Add(time.Duration(elapsed.Load())) }
			at := func(d time.Duration) { elapsed.Store(int64(d)) }
			relay := testrelay.New(t)
			var dropped atomic.Bool
			b := newReplicaWithClock(t, t.TempDir(), relay, clock, func(h http.Handler) http.Handler { return h }, func(h http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/migration/redeem" && (stage == "recover" || stage == "expire") && !dropped.Swap(true) {
						rec := httptest.NewRecorder()
						h.ServeHTTP(rec, r)
						w.WriteHeader(rec.Code)
						return
					}
					h.ServeHTTP(w, r)
				})
			})
			a := newReplicaWithClock(t, t.TempDir(), relay, clock)
			c := newReplicaWithClock(t, t.TempDir(), relay, clock)
			d := newReplicaWithClock(t, t.TempDir(), relay, clock)
			pair(t, a, b)
			joinSuccessionGroup(t, a, d, c)
			verifyBetween(t, b, a)
			verifyBetween(t, d, a)
			rebuildReplica(t, b)
			if _, err := c.CreateTodo("", "kept on C", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			entry := migrationEntry(t, b)
			if !entry.ExpiresAt.Equal(base.Add(5 * time.Minute)) {
				t.Fatal("wrong window length")
			}
			gb, gc := applyMigration(t, b, c, entry)
			if stage == "window" {
				at(5 * time.Minute)
				if _, err := b.ChangeMigration(gb, "approve"); err == nil || b.groups.Status().Migration != nil || c.groups.Status().Migration != nil {
					t.Fatal("window extended")
				}
				if _, err := d.ApplyMigration(d.groups.Status(), entry.Token); err == nil {
					t.Fatal("expired entry worked")
				}
				if _, err := c.ChangeMigration(gc, "confirm"); err == nil || c.groups.Status().ID != gc.ID {
					t.Fatal("detached without approval")
				}
				return
			}
			at(4 * time.Minute)
			approveMigration(t, b, gb)
			expectApproval(t, b, c)
			m := b.groups.Status().Migration
			if !m.ExpiresAt.Equal(base.Add(9 * time.Minute)) {
				t.Fatal("wrong grant deadline")
			}
			if _, err := d.ApplyMigration(d.groups.Status(), entry.Token); err == nil || d.groups.Status().Migration != nil || !reflect.DeepEqual(m, b.groups.Status().Migration) {
				t.Fatal("second application changed grant")
			}
			if stage == "grant" {
				at(9 * time.Minute)
				if _, err := c.ChangeMigration(gc, "confirm"); err == nil || c.groups.Status().ID != gc.ID || b.groups.Status().Version != 1 || b.groups.Status().Migration != nil || len(b.core.Snapshot().Todos) != 0 {
					t.Fatal("grant lifetime extended")
				}
				return
			}
			at(8 * time.Minute)
			joined, err := c.ChangeMigration(gc, "confirm")
			bv := b.groups.Status()
			if bv.Migration != nil || bv.Version != 2 || len(bv.Members) != 2 {
				t.Fatal("not registered exactly once")
			}
			check := func(want bool) {
				t.Helper()
				query := group.ResultQuery{GroupID: bv.ID, InvitationID: m.Request, MemberID: bv.Members[1].ID, Action: "fetch", ClientNonce: m.ID}
				resp, err := b.groups.Challenge(query)
				if err != nil || resp.Available != want {
					t.Fatal("unexpected receipt availability", err)
				}
			}
			if stage == "ack" {
				if err != nil || joined.AckPending || joined.ID != bv.ID {
					t.Fatal("missing acknowledged join", err)
				}
				check(false)
			} else {
				if err == nil || !dropped.Load() || !c.groups.Status().MigrationPending {
					t.Fatal("expected lost reply")
				}
				c.net.Close()
				b.net.Close()
				b = newReplicaWithClock(t, b.dir, relay, clock)
				c = newReplicaWithClock(t, c.dir, relay, clock)
				if _, err := b.net.Peers(t.Context()); err != nil {
					t.Fatal(err)
				}
				at(8*time.Minute + 24*time.Hour - time.Nanosecond)
				check(true)
				if stage == "expire" {
					at(8*time.Minute + 24*time.Hour)
					check(false)
					if _, err := c.RecoverJoin(); err == nil || !c.groups.Status().MigrationPending || len(c.groups.Network().Peers) != 0 || b.groups.Status().Version != 2 || len(b.core.Snapshot().Todos) != 0 || len(c.core.Snapshot().Todos) != 1 {
						t.Fatal("expired result restored access or changed history")
					}
					return
				}
				joined, err = c.RecoverJoin()
				if err != nil || joined.ID != bv.ID || joined.MemberID != bv.Members[1].ID || joined.AckPending {
					t.Fatal("result recovery failed", err)
				}
				check(false)
			}
			at(8*time.Minute + 24*time.Hour)
			if !reflect.DeepEqual(b.groups.Status(), bv) || c.groups.Status().Version != 2 {
				t.Fatal("cleanup changed membership")
			}
			b.engine.Start(t.Context())
			waitFor(t, "sync after receipt cleanup", func() bool {
				return len(b.core.Snapshot().Todos) == 1 && reflect.DeepEqual(b.core.Vector(), c.core.Vector())
			})
		})
	}
}

// A canceled handoff at the same roster version must not reinstate a
// pending review. A restarted service has no authority to approve it either.
func TestTailcatMigrationReviewEnds(t *testing.T) {
	for _, stop := range []string{"cancel", "restart", "transfer"} {
		t.Run(stop, func(t *testing.T) {
			relay := testrelay.New(t)
			a, b, c, d := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
			pair(t, a, b)
			joinSuccessionGroup(t, a, c)
			verifyBetween(t, b, a)
			rebuildReplica(t, b)
			joinSuccessionGroup(t, b, d)
			did := d.groups.Status().MemberID
			ordinary, err := b.CreateInvitation()
			if err != nil {
				t.Fatal(err)
			}
			replace, err := b.CreateReplacement(b.groups.Status(), did)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.CreateTodo("", "offline", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			for _, inv := range []group.Invitation{ordinary, replace} {
				if _, err := c.ApplyMigration(c.groups.Status(), inv.Token); err == nil {
					t.Fatal("non-migration entry accepted")
				}
				if _, err := c.JoinGroup(inv.Token); err == nil {
					t.Fatal("old directory joined by another path")
				}
			}
			before := b.groups.Status()
			old := c.groups.Status()
			entry := migrationEntry(t, b)
			gb, gc := applyMigration(t, b, c, entry)
			switch stop {
			case "cancel":
				if _, err := b.ChangeMigration(gb, "cancel"); err != nil {
					t.Fatal(err)
				}
			case "restart":
				b = restartReplicaAt(t, b, relay)
			case "transfer":
				frozen, err := b.ChangeAdmin(gb, "start", did)
				if err != nil || b.groups.Status().Migration != nil {
					t.Fatal("transfer did not close review", err)
				}
				if _, err := b.ChangeAdmin(frozen, "cancel", did); err != nil {
					t.Fatal(err)
				}
				empty := newReplica(t, relay)
				if _, err := empty.JoinGroup(ordinary.Token); err == nil {
					t.Fatal("old ordinary invitation restored")
				}
				if _, err := d.LeaveGroup(d.groups.Status()); err != nil {
					t.Fatal(err)
				}
				if _, err := d.JoinGroup(replace.Token); err == nil {
					t.Fatal("replacement restored")
				}
			}
			if _, err := b.ChangeMigration(gb, "approve"); err == nil || !reflect.DeepEqual(before, b.groups.Status()) {
				t.Fatal("expired selection approved")
			}
			if c.groups.Status().Migration != nil {
				if _, err := c.ChangeMigration(gc, "cancel"); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := c.ChangeMigration(gc, "confirm"); err == nil || !reflect.DeepEqual(old, c.groups.Status()) {
				t.Fatal("stale confirmation or lost affiliation")
			}
			gb2, gc2 := applyMigration(t, b, c, migrationEntry(t, b))
			if gb2.Migration.ID == gb.Migration.ID || gc2.Migration.Request == gc.Migration.Request {
				t.Fatal("stale selection reused")
			}
			if _, err := b.ChangeMigration(gb, "approve"); err == nil {
				t.Fatal("old approval accepted for new request")
			}
			approveMigration(t, b, gb2)
			if _, err := c.ChangeMigration(gc, "confirm"); err == nil || c.groups.Status().ID != old.ID || b.groups.Status().Version != before.Version || len(b.core.Snapshot().Todos) != 0 || len(c.core.Snapshot().Todos) != 1 {
				t.Fatal("old confirmation changed new application")
			}
			if _, err := c.ChangeMigration(gc2, "cancel"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
