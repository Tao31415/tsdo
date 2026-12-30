package group

import (
	"crypto/ed25519"
	"errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func joinForReplacement(t *testing.T, a, b *Store, issuer string) {
	t.Helper()
	inv, err := a.IssueInvitation(issuer)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := b.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release(attempt)
	out, err := a.RedeemInvitation(inv.Token, attempt.Request())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.CommitJoin(attempt, out); err != nil {
		t.Fatal(err)
	}
}

func TestReplacementAdmission(t *testing.T) {
	for _, path := range []string{"remote", "nearby", "removed", "conflict", "expired"} {
		t.Run(path, func(t *testing.T) {
			now := time.Now().UTC()
			a, b, issuer, peer := pairingFixture(t, &now)
			joinForReplacement(t, a, b, issuer)
			old := b.Status()
			stale := offer(t, b, a)
			if _, err := b.Leave(old.ID, old.Version, old.MemberID, true); err != nil {
				t.Fatal(err)
			}
			before := a.Status()
			issue := func() Invitation {
				t.Helper()
				inv, err := a.IssueReplacement(issuer, before.ID, before.Version, old.MemberID, true)
				if err != nil {
					t.Fatal(err)
				}
				return inv
			}
			for _, id := range []string{"", "all", before.MemberID, old.MemberID[:8], b.node} {
				if _, err := a.IssueReplacement(issuer, before.ID, before.Version, id, true); err == nil {
					t.Fatal("ambiguous replacement")
				}
			}
			if _, err := a.IssueReplacement(issuer, before.ID, before.Version, old.MemberID, false); err != ErrConfirm || len(a.invites) != 0 {
				t.Fatal("missing confirmation")
			}
			other := issue()
			var join *JoinAttempt
			var redeem func(JoinRequest) (JoinResult, error)
			if path == "nearby" {
				id := nonce()
				if _, err := a.OpenWindow(id, issuer, before); err != nil {
					t.Fatal(err)
				}
				var err error
				join, _, err = b.StartNearby(id, peer)
				if err != nil {
					t.Fatal(err)
				}
				reply, err := a.RequestWindow(id, peer, join.Commitment())
				if err != nil || b.ShowCode(join, reply) != nil {
					t.Fatal("challenge")
				}
				check := func() *Proposal {
					t.Helper()
					p, _, err := a.CheckWindow(id, reply.Request, peer, join.Digest(), false)
					if err != nil {
						t.Fatal(err)
					}
					return p
				}
				if check() != nil {
					t.Fatal("unapproved proposal")
				}
				code := b.Status().Nearby.Code
				if err := a.ApproveReplacement(id, reply.Request, code, old.MemberID, true); err != nil {
					t.Fatal(err)
				}
				if a.ApproveWindow(id, reply.Request, code, true) == nil {
					t.Fatal("changed approval to ordinary")
				}
				proposal := check()
				if proposal == nil || proposal.Replace != old.MemberID {
					t.Fatal("missing target")
				}
				if err := b.PrepareNearby(join, *proposal); err != nil {
					t.Fatal(err)
				}
				redeem = func(req JoinRequest) (JoinResult, error) { return a.RedeemWindow(id, reply.Request, req) }
			} else {
				inv := issue()
				var err error
				join, err = b.PrepareJoin(inv.Token)
				if err != nil {
					t.Fatal(err)
				}
				redeem = func(req JoinRequest) (JoinResult, error) { return a.RedeemInvitation(inv.Token, req) }
				req := join.Request()
				for _, change := range []string{"absent", "mismatched", "another-invitation", "ordinary", "retired", "other-applicant"} {
					bad := req
					switch change {
					case "absent":
						bad.ReturnProof = nil
					case "mismatched":
						bad.ReturnProof = ed25519.Sign(ed25519.NewKeyFromSeed(join.local.proofSeed), bad.returnMessage(join.local.Roster, join.RequestID(), before.MemberID))
					case "another-invitation":
						bad.ReturnProof = ed25519.Sign(ed25519.NewKeyFromSeed(join.local.proofSeed), bad.returnMessage(join.local.Roster, nonce(), old.MemberID))
					case "ordinary":
						bad.ReturnProof = ed25519.Sign(ed25519.NewKeyFromSeed(join.local.proofSeed), bad.returnMessage(join.local.Roster, join.RequestID(), ""))
					case "retired":
						bad.MemberID = old.MemberID
					case "other-applicant":
						bad.Node, bad.Proof, bad.ReturnProof = "other", keyID(make([]byte, ed25519.SeedSize)), nil
					}
					if _, err := redeem(bad); err == nil || !reflect.DeepEqual(a.Status(), before) {
						t.Fatal("incorrect application changed roster", change)
					}
				}
			}
			if path == "removed" || path == "conflict" || path == "expired" {
				want := ErrReplaceTarget
				switch path {
				case "removed":
					if _, err := a.Remove(before.ID, before.Version, old.MemberID, true); err != nil {
						t.Fatal(err)
					}
				case "conflict":
					if err := a.NoteConflict(old.MemberID); err != nil {
						t.Fatal(err)
					}
					want = ErrSourceConflict
				case "expired":
					now = now.Add(InvitationTTL)
					want = ErrInviteExpired
				}
				unchanged := a.Status()
				if _, err := redeem(join.Request()); !errors.Is(err, want) || !reflect.DeepEqual(a.Status(), unchanged) {
					t.Fatal("stale target changed roster", err)
				}
				return
			}
			lease, release, err := a.BeginTransfer(t.Context(), old.MemberID)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			var disconnected atomic.Int32
			a.OnDisconnect(func(id string) {
				if id != old.MemberID || lease.Err() == nil || a.Status().Version != 3 {
					t.Error("out-of-order disconnection")
				}
				disconnected.Add(1)
			})
			var wg sync.WaitGroup
			var wins atomic.Int32
			for range 8 {
				wg.Go(func() {
					if _, err := redeem(join.Request()); err == nil {
						wins.Add(1)
					}
				})
			}
			wg.Wait()
			after := a.Status()
			if wins.Load() != 1 || disconnected.Load() != 1 || after.Version != 3 || len(after.Members) != 2 ||
				a.CommitTransfer(lease, func() { t.Fatal("stale transfer") }) {
				t.Fatal("non-atomic replacement")
			}
			if _, _, err := a.BeginTransfer(t.Context(), old.MemberID); err == nil {
				t.Fatal("old access survived")
			}
			if rev, err := a.Accept(stale, stale.VerifyKey, stale.Challenge); rev != "" || !isReplacementRemoval(err, old.MemberID) {
				t.Fatal("stale identity received more than its own removal", err)
			}
			if _, err := a.RedeemInvitation(other.Token, join.Request()); !errors.Is(err, ErrReplaceTarget) || !reflect.DeepEqual(after, a.Status()) {
				t.Fatal("superseded invitation retargeted", err)
			}
			// Discard every response. Restore both stores before fetching by
			// the original application, including the approved nearby target.
			b.Release(join)
			a, b = New(a.dir, a.node), New(b.dir, b.node)
			resumed, err := b.ResumeJoin()
			if err != nil {
				t.Fatal(err)
			}
			result, err := a.Deliver(prove(t, a, resumed))
			if err != nil {
				t.Fatal(err)
			}
			if g, err := b.CommitJoin(resumed, *result); err != nil || g.Version != 3 || g.MemberID != after.Members[1].ID || !reflect.DeepEqual(a.Status(), after) {
				t.Fatal("lost result duplicated or changed registration", err)
			}
		})
	}
}

func isReplacementRemoval(err error, id string) bool {
	var x *Removal
	return errors.As(err, &x) && x.Replaced && x.MemberID == id
}

func TestReplacementHistory(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c := testReplica(t, "c", &now)
	joinForReplacement(t, a, b, issuer)
	joinForReplacement(t, a, c, issuer)
	initial := readGroup(t, a).Roster
	replace := func() {
		t.Helper()
		old, admin := b.Status(), a.Status()
		if _, err := b.Leave(old.ID, old.Version, old.MemberID, true); err != nil {
			t.Fatal(err)
		}
		inv, err := a.IssueReplacement(issuer, admin.ID, admin.Version, old.MemberID, true)
		if err != nil {
			t.Fatal(err)
		}
		j, err := b.PrepareJoin(inv.Token)
		if err != nil {
			t.Fatal(err)
		}
		defer b.Release(j)
		result, err := a.RedeemInvitation(inv.Token, j.Request())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.CommitJoin(j, result); err != nil {
			t.Fatal(err)
		}
	}
	replace() // v4
	acceptOffer(t, c, offer(t, a, c))
	first := offer(t, c, a)
	replace() // v5
	replace() // v6
	v := a.Status()
	if _, err := a.Remove(v.ID, v.Version, b.Status().MemberID, true); err != nil {
		t.Fatal(err)
	}
	joinForReplacement(t, a, testReplica(t, "d", &now), issuer) // v8
	acceptOffer(t, c, offer(t, a, c))
	acceptOffer(t, a, offer(t, c, a))
	r := readGroup(t, a)
	if !r.Roster.extends(initial) || !r.validAcks(r.Roster.admissions()) || len(r.Acks) != 4 || len(first.Acks) != 1 {
		t.Fatal("lost replacement history")
	}
	for i, event := range a.Status().Removals {
		want := uint64(8)
		if i == 0 {
			want = 4
		}
		if len(event.Confirmations) != 1 || event.Confirmations[0].Version != want {
			t.Fatal("invalid confirmation after skipping versions")
		}
	}
	for _, field := range []string{"node", "proof", "replaced", "joined"} {
		bad := r.Roster
		bad.Removals = slices.Clone(bad.Removals)
		x := &bad.Removals[1]
		switch field {
		case "node":
			x.Node = "another"
		case "proof":
			x.Proof = bad.Members[1].Proof
		case "replaced":
			x.Replaced = false
		case "joined":
			x.Joined = 3
		}
		x.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), x.message(bad.ID))
		if bad.admissions() != nil || bad.extends(initial) {
			t.Fatal("accepted inconsistent history", field)
		}
	}
}

// Both applications have valid but different membership keys. A request
// already on the wire may arrive after the applicant cancels recovery.
func TestReplacementCompetingApplications(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	joinForReplacement(t, a, b, issuer)
	old := b.Status()
	if _, err := b.Leave(old.ID, old.Version, old.MemberID, true); err != nil {
		t.Fatal(err)
	}
	type application struct {
		inv     Invitation
		request JoinRequest
	}
	var apps []application
	for range 2 {
		inv, err := a.IssueReplacement(issuer, old.ID, old.Version, old.MemberID, true)
		if err != nil {
			t.Fatal(err)
		}
		j, err := b.PrepareJoin(inv.Token)
		if err != nil {
			t.Fatal(err)
		}
		b.Release(j)
		apps = append(apps, application{inv, j.Request()})
		if _, err = b.CancelJoin(j.Request().MemberID, true); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	results := make(chan JoinResult, len(apps))
	for _, app := range apps {
		go func() {
			<-start
			r, err := a.RedeemInvitation(app.inv.Token, app.request)
			if err != nil && !errors.Is(err, ErrReplaceTarget) {
				t.Error("unexpected replacement failure", err)
			}
			results <- r
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first.MemberID == "" {
		first, second = second, first
	}
	saved := readGroup(t, New(a.dir, a.node))
	if first.MemberID == "" || second.MemberID != "" || saved.Roster.Version != old.Version+1 ||
		len(saved.Roster.Members) != 2 || saved.Roster.Members[1].ID != first.MemberID ||
		len(saved.Results) != 2 || saved.Results[1].MemberID != first.MemberID || len(saved.Roster.Removals) != 1 {
		t.Fatal("competing invitations published inconsistent membership or receipts")
	}
}
