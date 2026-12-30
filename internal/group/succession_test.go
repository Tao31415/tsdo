package group

import (
	"crypto/ed25519"
	"reflect"
	"slices"
	"testing"
	"time"
)

func signStep(t *testing.T, x *succession, id string, from, to *Store) {
	t.Helper()
	a := ed25519.NewKeyFromSeed(readGroup(t, from).MemberSeed)
	b := ed25519.NewKeyFromSeed(readGroup(t, to).MemberSeed)
	x.Offer = ed25519.Sign(a, x.message(id, "offer"))
	x.Decision = ed25519.Sign(b, x.message(id, "decision"))
	x.Release = ed25519.Sign(a, x.message(id, "release"))
	x.Receipt = ed25519.Sign(b, x.message(id, "receipt"))
}

func signPresentation(t *testing.T, p *Presentation, admin, peer *Store) {
	t.Helper()
	p.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(readGroup(t, admin).MemberSeed), p.Roster.message())
	p.Proof = ed25519.Sign(ed25519.NewKeyFromSeed(readGroup(t, peer).MemberSeed), p.message())
}

func TestSuccessionConflictPersistsAndBlocksSync(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c := testReplica(t, "c", &now)
	joinForReplacement(t, a, b, issuer)
	joinForReplacement(t, a, c, issuer)
	ga := a.Status()
	completeTransfer(t, a, b)
	if b.Status().Role != Admin || a.Status().Version != ga.Version+1 {
		t.Fatal("baseline succession did not complete")
	}

	current := readGroup(t, a)
	fork := current.Roster
	step := fork.Transfers[0]
	step.ID = nonce()
	step.To = c.Status().MemberID
	signStep(t, &step, fork.ID, a, c)
	fork.Transfers[0] = step
	fork.Admin = step.To
	for i := range fork.Members {
		fork.Members[i].Role = "member"
		if fork.Members[i].ID == step.To {
			fork.Members[i].Role = Admin
		}
	}
	p := offer(t, c, a)
	p.Roster = fork
	signPresentation(t, &p, c, c)
	// A valid roster signature alone does not make a damaged receipt
	// into a trusted fork.
	invalid := p
	invalid.Roster.Transfers = slices.Clone(p.Roster.Transfers)
	invalid.Roster.Transfers[0].Receipt = nil
	signPresentation(t, &invalid, c, c)
	if _, err := a.Accept(invalid, invalid.VerifyKey, invalid.Challenge); err != ErrResultProof ||
		a.Status().SuccessionConflict || a.Status().SuccessionPending {
		t.Fatal("invalid evidence induced a fork")
	}
	if _, err := a.Accept(p, p.VerifyKey, p.Challenge); err != ErrSuccessionConflict {
		t.Fatalf("fork was not blocked: %v", err)
	}
	view := a.Status()
	if !view.SuccessionConflict || view.SuccessionPending || view.CanInvite() {
		t.Fatal("trusted succession fork did not block administration")
	}
	if _, _, err := a.BeginTransfer(t.Context(), c.Status().MemberID); err != ErrSuccessionConflict {
		t.Fatalf("sync was not blocked by fork: %v", err)
	}
	restarted := restartHandoff(t, a)
	if !restarted.Status().SuccessionConflict || restarted.Status().CanInvite() {
		t.Fatal("succession conflict was not durable")
	}
	again := offer(t, b, restarted)
	if _, err := restarted.Accept(again, again.VerifyKey, again.Challenge); err != ErrSuccessionConflict {
		t.Fatal("fork cleared by majority")
	}
}

func completeTransfer(t *testing.T, a, b *Store) {
	t.Helper()
	ga, gb := a.Status(), b.Status()
	transferAction(t, a, "start", gb.MemberID)
	acceptOffer(t, b, offer(t, a, b))
	transferAction(t, b, "accept", ga.MemberID)
	acceptOffer(t, a, offer(t, b, a))
	p := offer(t, a, b)
	if _, err := b.Accept(p, p.VerifyKey, p.Challenge); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, a, offer(t, b, a))
}

func TestSuccessionThirdPartyRelay(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c, d := testReplica(t, "c", &now), testReplica(t, "d", &now)
	joinForReplacement(t, a, b, issuer)
	for _, peer := range []*Store{c, d} {
		joinForReplacement(t, a, peer, issuer)
	}
	// Leave A on the pre-receipt side of the first handoff. C learns the
	// completed B roster and relays it back to A.
	ga, gb := a.Status(), b.Status()
	if ga.Role != Admin || len(ga.Members) != 4 || gb.Role != "member" {
		t.Fatal("unexpected baseline roles")
	}
	transferAction(t, a, "start", gb.MemberID)
	acceptOffer(t, b, offer(t, a, b))
	transferAction(t, b, "accept", ga.MemberID)
	acceptOffer(t, a, offer(t, b, a))
	p := offer(t, a, b)
	if _, err := b.Accept(p, p.VerifyKey, p.Challenge); err != nil {
		t.Fatal(err)
	}
	if b.Status().Version != 5 {
		t.Fatal("B did not finish first succession")
	}
	acceptOffer(t, c, offer(t, b, c))
	if c.Status().Version != 5 || c.Status().Members[1].Role != Admin {
		t.Fatal("third party did not receive the completed succession")
	}
	// The intended recipient really signed this other request. Even
	// that is insufficient to retire A's outstanding release.
	for _, mismatch := range []string{"group", "request", "receipt"} {
		bad := offer(t, c, a)
		x := &bad.Roster.Transfers[0]
		switch mismatch {
		case "group":
			bad.Roster.ID = nonce()
		case "request":
			x.ID = nonce()
			signStep(t, x, ga.ID, a, b)
		case "receipt":
			x.Receipt = nil
		}
		signPresentation(t, &bad, b, c)
		if rev, err := a.Accept(bad, bad.VerifyKey, bad.Challenge); err != ErrResultProof || rev != "" {
			t.Fatal("accepted mismatched evidence", mismatch)
		}
		a = restartHandoff(t, a)
		if g := a.Status(); g.Transfer == nil || g.Transfer.Phase != "released" || g.CanLeave() || g.CanInvite() {
			t.Fatal("lost release", mismatch)
		}
	}
	acceptOffer(t, a, offer(t, c, a))
	if !a.Status().CanLeave() || a.Status().Role != "member" || a.Status().Version != 5 {
		t.Fatal("former administrator could not verify a relayed receipt")
	}
}

func TestSuccessionWrongGroupDoesNotBlock(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	joinForReplacement(t, a, b, issuer)
	p := offer(t, b, a)
	r := readGroup(t, b)
	p.Roster.ID = nonce()
	p.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), p.Roster.message())
	p.Proof = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), p.message())
	if _, err := a.Accept(p, p.VerifyKey, p.Challenge); err != ErrResultProof {
		t.Fatalf("wrong group material was accepted: %v", err)
	}
	if a.Status().SuccessionPending || a.Status().SuccessionConflict {
		t.Fatal("invalid succession material created a trusted block")
	}
}

func TestSuccessionGapOnlyHoldsSender(t *testing.T) {
	for _, fault := range []string{"missing", "foreign"} {
		t.Run(fault, func(t *testing.T) {
			now := time.Now().UTC()
			a, b, issuer, _ := pairingFixture(t, &now)
			c, d, e := testReplica(t, "c", &now), testReplica(t, "d", &now), testReplica(t, "e", &now)
			for _, r := range []*Store{b, c, d, e} {
				joinForReplacement(t, a, r, issuer)
			}
			acceptOffer(t, c, offer(t, a, c))
			before := c.Status()
			if !before.AckPending {
				t.Fatal("fixture needs an outstanding acknowledgement")
			}
			completeTransfer(t, a, b)
			partial := offer(t, b, c)
			completeTransfer(t, b, d)
			acceptOffer(t, e, offer(t, d, e))
			p := offer(t, e, c)
			if fault == "missing" {
				p.Roster.Transfers = p.Roster.Transfers[1:]
			} else {
				signStep(t, &p.Roster.Transfers[0], nonce(), a, b)
			}
			signPresentation(t, &p, d, e)
			lease, done, err := c.BeginTransfer(t.Context(), p.From)
			if err != nil {
				t.Fatal(err)
			}
			defer done()
			other, finish, err := c.BeginTransfer(t.Context(), a.Status().MemberID)
			if err != nil {
				t.Fatal(err)
			}
			defer finish()
			events := 0
			c.OnAdvance(func() { events++; _ = c.Status() })
			for range 2 {
				if rev, err := c.Accept(p, p.VerifyKey, p.Challenge); err != ErrSuccessionPending || rev != "" {
					t.Fatal("gap was not distinguished", err)
				}
			}
			if events != 1 || lease.Err() == nil || other.Err() != nil {
				t.Fatal("wrong event or lease cancellation")
			}
			c = restartHandoff(t, c)
			if g := c.Status(); !g.SuccessionPending || g.SuccessionConflict || g.Version != before.Version ||
				!g.AckPending || !g.Members[4].SuccessionPending || g.Members[4].Paused || !c.Network().Paused[p.From] {
				t.Fatal("gap lost local state")
			}
			if _, _, err := c.BeginTransfer(t.Context(), p.From); err != ErrSuccessionPending {
				t.Fatal("affected peer still authorized")
			}
			if _, end, err := c.BeginTransfer(t.Context(), a.Status().MemberID); err != nil {
				t.Fatal("unrelated peer blocked")
			} else {
				end()
			}
			acceptOffer(t, c, partial)
			if g := c.Status(); g.Version != 6 || !g.SuccessionPending {
				t.Fatal("intermediate roster cleared the hold")
			}
			acceptOffer(t, c, offer(t, d, c))
			if g := c.Status(); g.SuccessionPending || g.Version != 7 || g.Members[3].Role != Admin || !g.AckPending {
				t.Fatal("full proof did not repair gap")
			}
			if _, end, err := c.BeginTransfer(t.Context(), p.From); err != nil {
				t.Fatal("verified peer still blocked")
			} else {
				end()
			}
		})
	}
}

func TestSuccessionRejectsFormerAdministrator(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c, d := testReplica(t, "c", &now), testReplica(t, "d", &now)
	for _, r := range []*Store{b, c, d} {
		joinForReplacement(t, a, r, issuer)
	}
	acceptOffer(t, c, offer(t, a, c))
	completeTransfer(t, a, b)
	stale := readGroup(t, b)
	completeTransfer(t, b, d)
	acceptOffer(t, c, offer(t, d, c))
	before := c.Status()
	// The former issuer signs a structurally valid, higher-version history
	// containing two removals instead of the known B -> D transfer.
	stale.retire(a.Status().MemberID, false)
	stale.retire(d.Status().MemberID, false)
	p := offer(t, b, c)
	p.Roster, p.Sync = stale.Roster, stale.Sync
	signPresentation(t, &p, b, b)
	if p.Roster.admissions() == nil || p.Roster.Version <= before.Version {
		t.Fatal("invalid test history")
	}
	if rev, err := c.Accept(p, p.VerifyKey, p.Challenge); err != ErrResultProof || rev != "" || !reflect.DeepEqual(before, c.Status()) {
		t.Fatal("retired administrator changed the roster", err)
	}
	// Two claims about the same receipt are not two distinct successors.
	p = offer(t, d, c)
	p.SuccessionConflict = &successionFork{Other: p.Roster.Transfers[1]}
	signPresentation(t, &p, d, d)
	if _, err := c.Accept(p, p.VerifyKey, p.Challenge); err != ErrResultProof || !reflect.DeepEqual(before, c.Status()) {
		t.Fatal("unsubstantiated conflict promoted to trusted evidence")
	}
}

// A later prefix can establish the authority behind a previously untrusted
// suffix. Check the two destinations before installing either branch.
func TestSuccessionGapRevealsFork(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c, d, e := testReplica(t, "c", &now), testReplica(t, "d", &now), testReplica(t, "e", &now)
	for _, peer := range []*Store{b, c, d, e} {
		joinForReplacement(t, a, peer, issuer)
	}
	acceptOffer(t, c, offer(t, a, c))
	initial := c.Status()
	completeTransfer(t, a, b)
	completeTransfer(t, b, d)
	incomplete := offer(t, d, c)
	x := incomplete.Roster.Transfers[1]
	x.ID, x.To = nonce(), e.Status().MemberID
	signStep(t, &x, initial.ID, b, e)
	incomplete.Roster.Transfers = []succession{x}
	incomplete.Roster.Admin = x.To
	for i, m := range incomplete.Roster.Members {
		incomplete.Roster.Members[i].Role = "member"
		if m.ID == x.To {
			incomplete.Roster.Members[i].Role = Admin
		}
	}
	signPresentation(t, &incomplete, e, d)
	if _, err := c.Accept(incomplete, incomplete.VerifyKey, incomplete.Challenge); err != ErrSuccessionPending {
		t.Fatal("unanchored B to E did not wait for proof", err)
	}
	c = restartHandoff(t, c)
	full := offer(t, d, c)
	if rev, err := c.Accept(full, full.VerifyKey, full.Challenge); err != ErrSuccessionConflict || rev != "" {
		t.Fatal("trusted B to E was not compared with B to D", err)
	}
	g := restartHandoff(t, c).Status()
	if !g.SuccessionConflict || g.SuccessionPending || g.Version != initial.Version || !reflect.DeepEqual(g.Members, initial.Members) {
		t.Fatal("disputed repair changed the trusted roster")
	}
}
