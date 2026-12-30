package group

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"reflect"
	"testing"
	"time"
)

func restartHandoff(t *testing.T, s *Store) *Store {
	t.Helper()
	next := NewWithClock(s.dir, s.node, s.clock)
	if err := next.SetSyncInfo(*s.syncInfo); err != nil {
		t.Fatal(err)
	}
	return next
}

func transferAction(t *testing.T, s *Store, action, target string) Status {
	t.Helper()
	v := s.Status()
	id := ""
	if v.Transfer != nil {
		id = v.Transfer.ID
	}
	got, err := s.ChangeAdmin(v.ID, v.Version, action, target, id, true)
	if err != nil {
		t.Fatal(action, err)
	}
	return got
}

func TestHandoffResume(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c := testReplica(t, "c", &now)
	joinForReplacement(t, a, b, issuer)
	joinForReplacement(t, a, c, issuer)
	acceptOffer(t, b, offer(t, a, b))
	oldA, oldB := a.Status(), b.Status()
	assertFrozen := func() {
		t.Helper()
		for _, s := range []*Store{a, b} {
			v := s.Status()
			if v.CanInvite() || v.CanLeave() || v.Version != oldA.Version || v.State != Active {
				t.Fatal("unsafe transition")
			}
			if _, err := s.IssueInvitation(issuer); err == nil {
				t.Fatal("issued during handoff")
			}
			if _, err := s.Remove(v.ID, v.Version, c.Status().MemberID, true); err == nil {
				t.Fatal("removed during handoff")
			}
		}
	}
	first := transferAction(t, a, "start", oldB.MemberID)
	if first.Transfer == nil || first.Transfer.Phase != "preparing" {
		t.Fatal("no preparation")
	}
	a = restartHandoff(t, a)
	acceptOffer(t, b, offer(t, a, b))
	if b.Status().Transfer == nil || b.Status().Transfer.Phase != "offered" {
		t.Fatal("not offered")
	}
	transferAction(t, b, "accept", oldA.MemberID)
	b = restartHandoff(t, b)
	assertFrozen()
	acceptOffer(t, a, offer(t, b, a))
	if a.Status().Transfer == nil || a.Status().Transfer.Phase != "released" || a.Status().Role == Admin {
		t.Fatal("missing release")
	}
	now = now.Add(48 * time.Hour)
	a, b = restartHandoff(t, a), restartHandoff(t, b)
	assertFrozen()
	if _, err := a.ChangeAdmin(oldA.ID, oldA.Version, "cancel", oldB.MemberID, first.Transfer.ID, true); err == nil {
		t.Fatal("rolled back release")
	}
	if _, err := a.SetPause(oldA.ID, oldA.Version, oldB.MemberID, true); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, c, offer(t, a, c))
	// Drop the response after B has persisted its receipt.
	p := offer(t, a, b)
	if _, err := b.Accept(p, p.VerifyKey, p.Challenge); err != nil {
		t.Fatal(err)
	}
	a, b = restartHandoff(t, a), restartHandoff(t, b)
	if a.Status().CanInvite() || a.Status().CanLeave() || !b.Status().CanInvite() || b.Status().Version != 4 {
		t.Fatal("lost response changed authority")
	}
	receipt := offer(t, b, a)
	bad := offer(t, b, a)
	bad.Roster.Transfers[0].Receipt[0] ^= 1
	key := ed25519.NewKeyFromSeed(readGroup(t, b).MemberSeed)
	bad.Signature = ed25519.Sign(key, bad.Roster.message())
	bad.Proof = ed25519.Sign(key, bad.message())
	if _, err := a.Accept(bad, bad.VerifyKey, bad.Challenge); err == nil || a.Status().CanLeave() {
		t.Fatal("unproven succession")
	}
	acceptOffer(t, a, receipt)
	acceptOffer(t, c, offer(t, b, c))
	if !a.Status().CanLeave() || a.Status().CanInvite() || !a.Status().Members[1].Paused ||
		c.Status().ID != oldA.ID || c.Status().Members[1].Role != Admin || c.Status().Version != 4 {
		t.Fatal("did not adopt succession")
	}
	stale := offer(t, a, c)
	if _, err := b.Remove(oldA.ID, 4, oldA.MemberID, true); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, c, offer(t, b, c))
	_, err := c.Accept(stale, stale.VerifyKey, stale.Challenge)
	var removal *Removal
	if !errors.As(err, &removal) || a.AcceptRemoval(*removal) != nil || a.Status().State != Removed {
		t.Fatal("former administrator still authorized", err)
	}
}

func TestHandoffCancel(t *testing.T) {
	for _, decision := range []string{"cancel", "decline"} {
		t.Run(decision, func(t *testing.T) {
			now := time.Now().UTC()
			a, b, issuer, peer := pairingFixture(t, &now)
			joinForReplacement(t, a, b, issuer)
			v, bid := a.Status(), b.Status().MemberID
			for _, target := range []string{"", v.MemberID, bid[:8], nonce()} {
				if _, err := a.ChangeAdmin(v.ID, v.Version, "start", target, "", true); err == nil {
					t.Fatal("wrong target")
				}
			}
			if _, err := a.ChangeAdmin(v.ID, v.Version, "start", bid, "", false); err == nil {
				t.Fatal("missing confirmation")
			}
			ordinary, _ := a.IssueInvitation(issuer)
			replacement, _ := a.IssueReplacement(issuer, v.ID, v.Version, bid, true)
			id := nonce()
			done, err := a.OpenWindow(id, issuer, v)
			if err != nil {
				t.Fatal(err)
			}
			c := testReplica(t, "c", &now)
			j, _, err := c.StartNearby(id, peer)
			if err != nil {
				t.Fatal(err)
			}
			reply, err := a.RequestWindow(id, peer, j.Commitment())
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err = a.CheckWindow(id, reply.Request, peer, j.Digest(), false); err != nil {
				t.Fatal(err)
			}
			if err = a.ApproveReplacement(id, reply.Request, a.Status().Nearby.Code, bid, true); err != nil {
				t.Fatal(err)
			}
			prepared := transferAction(t, a, "start", bid)
			select {
			case <-done:
			default:
				t.Fatal("window not closed")
			}
			acceptOffer(t, b, offer(t, a, b))
			if decision == "decline" {
				transferAction(t, b, "decline", v.MemberID)
				acceptOffer(t, a, offer(t, b, a))
			} else {
				transferAction(t, b, "accept", v.MemberID)
				late := offer(t, b, a)
				transferAction(t, a, "cancel", bid)
				acceptOffer(t, a, late)
			}
			acceptOffer(t, b, offer(t, a, b))
			if !reflect.DeepEqual(a.Status(), v) || b.Status().Transfer != nil || len(a.invites) != 0 {
				t.Fatal("cancellation did not reset")
			}
			for _, inv := range []Invitation{ordinary, replacement} {
				if _, err := a.RedeemInvitation(inv.Token, j.Request()); err == nil {
					t.Fatal("old invitation revived")
				}
			}
			if _, err := a.RedeemWindow(id, reply.Request, j.Request()); err == nil {
				t.Fatal("old approval revived")
			}
			transferAction(t, a, "start", bid)
			if _, err := a.ChangeAdmin(v.ID, v.Version, "cancel", bid, prepared.Transfer.ID, true); err == nil {
				t.Fatal("stale cancellation")
			}
		})
	}
}

func TestHandoffResult(t *testing.T) {
	for _, path := range []string{"recover", "removed", "expired", "left"} {
		t.Run(path, func(t *testing.T) {
			now := time.Now().UTC()
			a, b, issuer, _ := pairingFixture(t, &now)
			joinForReplacement(t, a, b, issuer)
			c := testReplica(t, "c", &now)
			inv, err := a.IssueInvitation(issuer)
			if err != nil {
				t.Fatal(err)
			}
			j, err := c.PrepareJoin(inv.Token)
			if err != nil {
				t.Fatal(err)
			}
			original, err := a.RedeemInvitation(inv.Token, j.Request())
			if err != nil {
				t.Fatal(err)
			}
			now = now.Add(23 * time.Hour)
			acceptOffer(t, b, offer(t, a, b))
			transferAction(t, a, "start", b.Status().MemberID)
			acceptOffer(t, b, offer(t, a, b))
			transferAction(t, b, "accept", a.Status().MemberID)
			acceptOffer(t, a, offer(t, b, a))
			p := offer(t, a, b)
			if _, err = b.Accept(p, p.VerifyKey, p.Challenge); err != nil {
				t.Fatal(err)
			}
			acceptOffer(t, a, offer(t, b, a))
			a = restartHandoff(t, a)
			if path == "expired" {
				now = original.CompletedAt.Add(ResultTTL - time.Second)
				got, err := a.Deliver(prove(t, a, j))
				if err != nil || !reflect.DeepEqual(*got, original) {
					t.Fatal("result changed before expiry", err)
				}
				a = restartHandoff(t, a)
				inFlight := prove(t, a, j)
				now = original.CompletedAt.Add(ResultTTL)
				if _, err := a.Deliver(inFlight); err != ErrResultGone {
					t.Fatal("pre-expiry challenge extended retention", err)
				}
				a = restartHandoff(t, a)
				challenge, err := a.Challenge(j.Query())
				if err != nil || challenge.Available {
					t.Fatal("deadline changed", err)
				}
				return
			}
			if path == "left" {
				v := a.Status()
				if _, err = a.Leave(v.ID, v.Version, v.MemberID, true); err != nil {
					t.Fatal(err)
				}
				if _, err = a.Challenge(j.Query()); err == nil {
					t.Fatal("delivery after leaving")
				}
				return
			}
			if path == "removed" {
				if _, err = b.Remove(original.Roster.ID, 4, original.MemberID, true); err != nil {
					t.Fatal(err)
				}
				acceptOffer(t, a, offer(t, b, a))
			}
			before := a.Status()
			result, err := a.Deliver(prove(t, a, j))
			if err != nil || !bytes.Equal(original.Seal, result.Seal) || !reflect.DeepEqual(a.Status(), before) {
				t.Fatal("receipt changed", err)
			}
			status, err := c.CommitJoin(j, *result)
			if err != nil || (status.State == Removed) != (path == "removed") {
				t.Fatal("incorrect recovered access", err)
			}
			if path == "recover" {
				acceptOffer(t, c, offer(t, b, c))
			}
			if _, err = a.Deliver(prove(t, a, j)); err != nil {
				t.Fatal("ack failed", err)
			}
			if _, err = c.FinishAck(j); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Independent verification calls can finish out of order, even though each
// challenge is used exactly once. Delay distinct, valid signed presentations.
func TestHandoffDelayedPresentations(t *testing.T) {
	for _, scenario := range []string{"empty", "cancel", "offer", "replaced", "declined"} {
		t.Run(scenario, func(t *testing.T) {
			now := time.Now().UTC()
			a, b, issuer, _ := pairingFixture(t, &now)
			joinForReplacement(t, a, b, issuer)
			aid, bid := a.Status().MemberID, b.Status().MemberID
			late := offer(t, a, b)
			old := transferAction(t, a, "start", bid)
			previous := offer(t, a, b)
			acceptOffer(t, b, offer(t, a, b))
			if scenario != "empty" {
				if scenario == "declined" {
					transferAction(t, b, "decline", aid)
					acceptOffer(t, a, offer(t, b, a))
				} else {
					transferAction(t, a, "cancel", bid)
				}
				late = offer(t, a, b)
				if scenario != "cancel" {
					late = previous
				}
				acceptOffer(t, b, offer(t, a, b))
				a, b = restartHandoff(t, a), restartHandoff(t, b)
				if scenario == "offer" || scenario == "declined" {
					acceptOffer(t, b, late)
					if b.Status().Transfer != nil || !b.Status().CanLeave() {
						t.Fatal("retired offer revived")
					}
					return
				}
				next := transferAction(t, a, "start", bid)
				if old.Transfer.ID == next.Transfer.ID {
					t.Fatal("reused request")
				}
				acceptOffer(t, b, offer(t, a, b))
			}
			want := transferAction(t, b, "accept", aid)
			b = restartHandoff(t, b)
			acceptOffer(t, b, late)
			if !reflect.DeepEqual(want, b.Status()) || b.Status().CanLeave() {
				t.Fatal("delayed presentation erased accepted transfer")
			}
			acceptOffer(t, a, offer(t, b, a))
			if x := a.Status().Transfer; x == nil || x.ID != want.Transfer.ID || x.Phase != "released" {
				t.Fatal("could not resume accepted transfer")
			}
		})
	}
}

func TestHandoffCancelRacesConsent(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	joinForReplacement(t, a, b, issuer)
	ga, gb := a.Status(), b.Status()
	first := transferAction(t, a, "start", gb.MemberID)
	acceptOffer(t, b, offer(t, a, b))
	transferAction(t, b, "accept", ga.MemberID)
	reply := offer(t, b, a)
	start := make(chan struct{})
	cancel, release := make(chan error, 1), make(chan error, 1)
	go func() {
		<-start
		_, err := a.ChangeAdmin(ga.ID, ga.Version, "cancel", gb.MemberID, first.Transfer.ID, true)
		cancel <- err
	}()
	go func() {
		<-start
		_, err := a.Accept(reply, reply.VerifyKey, reply.Challenge)
		release <- err
	}()
	close(start)
	cancelErr, releaseErr := <-cancel, <-release
	if releaseErr != nil {
		t.Fatal(releaseErr)
	}
	a = restartHandoff(t, a)
	p := offer(t, a, b)
	if _, err := b.Accept(p, p.VerifyKey, p.Challenge); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, a, offer(t, b, a))
	switch cancelErr {
	case nil:
		if !a.Status().CanInvite() || b.Status().CanInvite() || b.Status().Transfer != nil || a.Status().Version != ga.Version {
			t.Fatal("canceled decision took effect")
		}
	case ErrChanged:
		if !b.Status().CanInvite() || !a.Status().CanLeave() || a.Status().Version != ga.Version+1 {
			t.Fatal("cancel undid release")
		}
	default:
		t.Fatal(cancelErr)
	}
}

func TestHandoffRemovalHistory(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c, d, e := testReplica(t, "c", &now), testReplica(t, "d", &now), testReplica(t, "e", &now)
	for _, peer := range []*Store{b, c, d, e} {
		joinForReplacement(t, a, peer, issuer)
	}
	ga, gb, gc, gd, ge := a.Status(), b.Status(), c.Status(), d.Status(), e.Status()
	if _, err := a.Remove(ga.ID, 5, ge.MemberID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Leave(gd.ID, gd.Version, gd.MemberID, true); err != nil {
		t.Fatal(err)
	}
	inv, err := a.IssueReplacement(issuer, ga.ID, 6, gd.MemberID, true)
	if err != nil {
		t.Fatal(err)
	}
	j, err := d.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	result, err := a.RedeemInvitation(inv.Token, j.Request())
	if err != nil {
		t.Fatal(err)
	}
	df, err := d.CommitJoin(j, result)
	if err != nil {
		t.Fatal(err)
	}
	d.Release(j)
	acceptOffer(t, c, offer(t, a, c))
	acceptOffer(t, a, offer(t, c, a))
	acceptOffer(t, b, offer(t, a, b))
	transferAction(t, a, "start", gb.MemberID)
	acceptOffer(t, b, offer(t, a, b))
	transferAction(t, b, "accept", ga.MemberID)
	acceptOffer(t, a, offer(t, b, a))
	p := offer(t, a, b)
	if _, err := b.Accept(p, p.VerifyKey, p.Challenge); err != nil {
		t.Fatal(err)
	}
	b = restartHandoff(t, b)
	check := func() {
		t.Helper()
		history := b.Status().Removals
		if len(history) < 2 || history[0].MemberID != ge.MemberID || history[1].MemberID != gd.MemberID {
			t.Fatal("lost pre-transfer removals")
		}
		for _, event := range history[:2] {
			if !reflect.DeepEqual(event.Confirmations, []Confirmation{{MemberID: gc.MemberID, Version: 7}}) {
				t.Fatal("changed witness or credited the issuer, successor or replacement")
			}
		}
	}
	check()
	acceptOffer(t, a, offer(t, b, a))
	if _, err := b.Remove(ga.ID, 8, df.MemberID, true); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, a, offer(t, b, a))
	acceptOffer(t, b, offer(t, a, b))
	check()
	want := []Confirmation{{MemberID: ga.MemberID, Version: 9}, {MemberID: gc.MemberID}}
	if v := b.Status(); !reflect.DeepEqual(v.Removals[2].Confirmations, want) {
		t.Fatal("former issuer did not acknowledge successor's removal")
	}
	// D trusts the old issuer. Only a removal with the correct public
	// succession can revoke its replacement identity at v9.
	stale := offer(t, d, b)
	_, err = b.Accept(stale, stale.VerifyKey, stale.Challenge)
	var removal *Removal
	if !errors.As(err, &removal) {
		t.Fatal("missing successor proof", err)
	}
	incomplete := *removal
	incomplete.Witness = nil
	if d.AcceptRemoval(incomplete) == nil || d.Status().State != Active || d.AcceptRemoval(*removal) != nil || d.Status().State != Removed {
		t.Fatal("wrong removal proof for old roster")
	}
}

func TestHandoffLastReceiptLost(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	joinForReplacement(t, a, b, issuer)
	j, err := b.ResumeJoin()
	if err != nil {
		t.Fatal(err)
	}
	ga, gb := a.Status(), b.Status()
	transferAction(t, a, "start", gb.MemberID)
	acceptOffer(t, b, offer(t, a, b))
	transferAction(t, b, "accept", ga.MemberID)
	acceptOffer(t, a, offer(t, b, a))
	if _, err := a.Deliver(prove(t, a, j)); err != nil {
		t.Fatal(err)
	}
	a, b = restartHandoff(t, a), restartHandoff(t, b)
	if !a.CanServePairing() || a.Status().CanInvite() {
		t.Fatal("last ack response lost during release")
	}
	if c, err := a.Challenge(j.Query()); err != nil || c.Available {
		t.Fatal("issuer could not confirm absence")
	}
	p := offer(t, a, b)
	if _, err := b.Accept(p, p.VerifyKey, p.Challenge); err != nil {
		t.Fatal(err)
	}
	b = restartHandoff(t, b)
	j, err = b.ResumeJoin()
	if err != nil {
		t.Fatal(err)
	}
	q := j.Query()
	challenge, err := a.Challenge(q)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.Prove(q, challenge); err != ErrResultGone {
		t.Fatal("successor lost original issuer")
	}
	if g, err := b.FinishAck(j); err != nil || !g.CanInvite() || g.AckPending {
		t.Fatal("could not finish original ack", err)
	}
}

func TestHandoffAbandonedRegistration(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	joinForReplacement(t, a, b, issuer)
	c := testReplica(t, "c", &now)
	inv, err := a.IssueInvitation(issuer)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := c.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	out, err := a.RedeemInvitation(inv.Token, attempt.Request())
	if err != nil {
		t.Fatal(err)
	}
	discard := func(j *JoinAttempt) {
		t.Helper()
		c.Release(j)
		if v, err := c.CancelJoin(j.Request().MemberID, true); err != nil || v.State != Independent || v.PendingJoin != "" {
			t.Fatal("could not discard unknown outcome", err)
		}
		c = restartHandoff(t, c)
		r := readGroup(t, c)
		if len(r.MemberSeed) != 0 || r.Delivery != nil || r.Abandoned == nil || c.Network().Self != "" {
			t.Fatal("discard retained authority or callback")
		}
	}
	discard(attempt)
	g := a.Status()
	inv, err = a.IssueReplacement(issuer, g.ID, g.Version, out.MemberID, true)
	if err != nil {
		t.Fatal(err)
	}
	r := readGroup(t, c)
	for _, field := range []string{"group", "administrator", "member", "version"} {
		bad := *r.Abandoned
		switch field {
		case "group":
			bad.Group = nonce()
		case "administrator":
			bad.Admin = b.Status().MemberID
		case "member":
			bad.Member = b.Status().MemberID
		case "version":
			bad.Version++
		}
		altered := *r
		altered.Abandoned = &bad
		if altered.valid(c.node) || altered.checkProposal(c.node, out.Roster, out.MemberID) == nil {
			t.Fatal("accepted unrelated registration", field)
		}
	}
	// The replacement itself times out before redemption. The original
	// target is still listed, and still requires a fresh signed application.
	next, err := c.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	discard(next)
	retry, err := c.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	req := retry.Request()
	invalid := req
	invalid.ReturnProof = nil
	if _, err = a.RedeemInvitation(inv.Token, invalid); err != ErrReplicaProof || !reflect.DeepEqual(a.Status(), g) {
		t.Fatal("registration alone authorized replacement", err)
	}
	fresh, err := a.RedeemInvitation(inv.Token, req)
	if err != nil {
		t.Fatal(err)
	}
	v, err := c.CommitJoin(retry, fresh)
	if err != nil || v.MemberID == out.MemberID || len(v.Members) != 3 || readGroup(t, c).Abandoned != nil {
		t.Fatal("wrong replacement", err)
	}
}

func TestHandoffSupersededTarget(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c := testReplica(t, "c", &now)
	joinForReplacement(t, a, b, issuer)
	joinForReplacement(t, a, c, issuer)
	aid, bid, cid := a.Status().MemberID, b.Status().MemberID, c.Status().MemberID
	transferAction(t, a, "start", bid)
	acceptOffer(t, b, offer(t, a, b))
	transferAction(t, b, "accept", aid)
	late := offer(t, b, a)
	transferAction(t, a, "cancel", bid)
	second := transferAction(t, a, "start", cid)
	acceptOffer(t, a, late)
	acceptOffer(t, b, offer(t, a, b))
	acceptOffer(t, c, offer(t, a, c))
	if b.Status().Transfer != nil || !b.Status().CanLeave() || c.Status().Transfer.ID != second.Transfer.ID ||
		!reflect.DeepEqual(a.Status(), second) {
		t.Fatal("consent crossed targets")
	}
	transferAction(t, c, "accept", aid)
	acceptOffer(t, a, offer(t, c, a))
	// A partially missing release must never be read as restored authority.
	damaged := readGroup(t, a)
	damaged.Transfer = nil
	if damaged.valid(a.node) {
		t.Fatal("lost release restored management")
	}
	if _, err := a.Leave(second.ID, second.Version, aid, true); err != ErrChanged {
		t.Fatal("left without successor receipt")
	}
	p := offer(t, a, c)
	if _, err := c.Accept(p, p.VerifyKey, p.Challenge); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, a, offer(t, c, a))
	acceptOffer(t, b, offer(t, c, b))
	if !c.Status().CanInvite() || !b.Status().CanLeave() || !a.Status().CanLeave() {
		t.Fatal("second transfer failed")
	}
}
