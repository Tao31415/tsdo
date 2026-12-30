package group

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"tailscale.com/types/key"
)

func offer(t *testing.T, from, to *Store) Presentation {
	t.Helper()
	p, err := from.Present(to.Status().MemberID, key.NewNode().Public().UntypedHexString(), key.NewNode().Public().UntypedHexString(), nonce())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func acceptOffer(t *testing.T, to *Store, p Presentation) {
	t.Helper()
	rev, err := to.Accept(p, p.VerifyKey, p.Challenge)
	if err != nil || rev == "" {
		t.Fatal("valid presentation rejected", err)
	}
}

func readGroup(t *testing.T, s *Store) *record {
	t.Helper()
	r, err := s.read()
	if err != nil || r == nil {
		t.Fatal("missing record", err)
	}
	return r
}

func TestRosterAckEvidence(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	join := func(peer *Store) *JoinAttempt {
		t.Helper()
		inv, err := a.IssueInvitation(issuer)
		if err != nil {
			t.Fatal(err)
		}
		x, err := peer.PrepareJoin(inv.Token)
		if err != nil {
			t.Fatal(err)
		}
		defer peer.Release(x)
		result, err := a.RedeemInvitation(inv.Token, x.Request())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = peer.CommitJoin(x, result); err != nil {
			t.Fatal(err)
		}
		// Deliberately keep signed redemption results until the TTL.
		return x
	}
	remove := func(peer *Store) {
		t.Helper()
		v := a.Status()
		if _, err := a.Remove(v.ID, v.Version, peer.Status().MemberID, true); err != nil {
			t.Fatal(err)
		}
	}
	bJoin := join(b) // v2
	d := testReplica(t, "d", &now)
	join(d) // v3
	c0 := testReplica(t, "c", &now)
	join(c0) // v4
	returning := testReplica(t, "c1", &now)
	join(returning) // v5
	acceptOffer(t, b, offer(t, a, b))
	remove(returning) // v6
	remove(c0)        // v7
	// Reuse the original directory and its proof, never a synthetic
	// duplicate of a retired source. C2 cannot speak for C1.
	rejoin := func(peer *Store) {
		t.Helper()
		v := peer.Status()
		if _, err := peer.Leave(v.ID, v.Version, v.MemberID, true); err != nil {
			t.Fatal(err)
		}
		join(peer)
		if peer.Status().MemberID == v.MemberID {
			t.Fatal("reused a revoked membership")
		}
	}
	c1ID := returning.Status().MemberID
	rejoin(returning) // v8
	acceptOffer(t, d, offer(t, a, d))
	acceptOffer(t, b, offer(t, d, b))
	fromB := offer(t, b, d)
	if len(fromB.Acks) != 4 {
		t.Fatal("expected two receipts each from B and D")
	}
	acceptOffer(t, d, fromB)
	rb, rd := readGroup(t, b), readGroup(t, d)
	bID := b.Status().MemberID
	i := slices.IndexFunc(rd.Acks, func(a removalAck) bool { return a.MemberID == bID && a.Removal == 6 })
	if i < 0 || rd.Acks[i].Version != 8 {
		t.Fatal("no relayed receipt for v6 at v8")
	}
	good := rd.Acks[i]
	relay := func(acks ...removalAck) {
		t.Helper()
		p := offer(t, d, a)
		p.Acks = acks
		// The outer signature and the roster are valid in every case.
		p.Proof = ed25519.Sign(ed25519.NewKeyFromSeed(rd.MemberSeed), p.message())
		acceptOffer(t, a, p)
	}
	before := a.Status()
	if len(before.Removals) != 2 || before.Removals[0].MemberID != c1ID || len(before.Removals[0].Confirmations) != 2 {
		t.Fatal("wrong waiting set")
	}
	for _, tc := range []string{"missing", "other-group", "other-signer", "replica-proof", "other-event", "other-history", "version-only", "future", "too-early", "new-identity", "no-signature"} {
		t.Run(tc, func(t *testing.T) {
			h := rb.Roster.ackHistory(rb.Roster.admissions())
			bad := good
			signer := rb.MemberSeed
			switch tc {
			case "other-group":
				h.group = nonce()
			case "other-signer":
				signer = rd.MemberSeed
			case "replica-proof":
				signer = rb.proofSeed
			case "other-event":
				h.removals[6] = h.removals[7]
			case "other-history":
				fork := rb.Roster
				fork.Members = slices.Clone(fork.Members)
				fork.Members[len(fork.Members)-1].Node = "different"
				h = fork.ackHistory(fork.admissions())
			case "too-early":
				bad.Version = 5
			case "new-identity":
				bad.MemberID = returning.Status().MemberID
				signer = readGroup(t, returning).MemberSeed
			}
			bad.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(signer), h.message(bad))
			switch tc {
			case "version-only":
				bad.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(signer), signedMessage("roster-version", bad.Version))
			case "future":
				bad.Version++
			case "no-signature":
				bad.Signature = nil
			}
			if tc == "missing" {
				relay()
			} else {
				relay(bad)
			}
			if !reflect.DeepEqual(before, a.Status()) {
				t.Fatal("invalid evidence changed progress")
			}
		})
	}

	// Crossing the wire with a modified receipt also invalidates the
	// sender's presentation. The recipient must not merge any part of it.
	tampered := offer(t, d, a)
	tampered.Acks[0].Removal++
	if _, err := a.Accept(tampered, tampered.VerifyKey, tampered.Challenge); !errors.Is(err, ErrResultProof) || !reflect.DeepEqual(before, a.Status()) {
		t.Fatal("tampered presentation modified progress")
	}

	// Cleanup must not remove proof needed for the first delivery.
	unused, err := a.IssueInvitation(issuer)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(ResultTTL + time.Minute)
	reopen := func(s *Store) *Store {
		t.Helper()
		next := NewWithClock(s.dir, s.node, s.clock)
		if err := next.SetSyncInfo(*s.syncInfo); err != nil {
			t.Fatal(err)
		}
		return next
	}
	a = reopen(a)
	d = reopen(d)
	if a.sweep() != 0 || len(readGroup(t, a).Results) != 0 || !now.After(unused.ExpiresAt) {
		t.Fatal("expired material survived")
	}
	if c, err := a.Challenge(bJoin.Query()); err != nil || c.Available {
		t.Fatal("old receipt still available")
	}
	if _, err := a.RedeemInvitation(unused.Token, bJoin.Request()); !errors.Is(err, ErrInviteExpired) {
		t.Fatal("expired invitation accepted")
	}
	if !reflect.DeepEqual(before, a.Status()) {
		t.Fatal("progress changed on cleanup")
	}
	bad := good
	bad.Signature = nil
	relay(bad, good, good)
	g := a.Status()
	if g.Removals[0].Confirmations[0].Version != 8 || !g.Members[1].Unconfirmed ||
		g.Removals[1].Confirmations[0].Version != 0 {
		t.Fatal("independent events were conflated")
	}
	for range 2 {
		acceptOffer(t, a, offer(t, d, a))
	}
	a = reopen(a)
	g = a.Status()
	if len(readGroup(t, a).Acks) != 4 || g.Members[1].Unconfirmed || g.Removals[1].Confirmations[0].Version != 8 {
		t.Fatal("replay lost or duplicated receipts")
	}
	public, _ := json.Marshal(g)
	for _, private := range []string{"removal_acks", "signature", "proof", "sync_addr", "verify_addr", "invitation", "seed"} {
		if bytes.Contains(public, []byte(private)) {
			t.Fatal("private field in group view", private)
		}
	}
	remove(returning) // v9: an admission once in the prefix is now historical.
	if g := a.Status(); g.Removals[0].Confirmations[0].Version != 8 || !g.Members[1].Unconfirmed {
		t.Fatal("new event changed historical confirmation")
	}
	// D first receives v9 after acknowledging both earlier events.
	// Its old receipts must keep the original v8, not be re-signed at v9.
	acceptOffer(t, d, offer(t, a, d))
	later := offer(t, d, a)
	for _, ack := range later.Acks {
		if ack.Removal < 9 && ack.Version != 8 {
			t.Fatal("rewrote earlier acknowledgement")
		}
	}
	acceptOffer(t, a, later)
	if got := a.Status().Removals[2].Confirmations; got[0].Version != 0 || got[1].Version != 9 {
		t.Fatal("new event inherited an acknowledgement")
	}
	remove(b)
	rejoin(b)
	for _, x := range a.Status().Removals {
		for _, c := range x.Confirmations {
			if c.MemberID == bID || c.MemberID == b.Status().MemberID {
				t.Fatal("confirmation survived identity change")
			}
		}
	}
	// Corruption on disk must never produce a trusted status.
	r := readGroup(t, a)
	r.Acks[0].Version++
	data, _ := json.Marshal(r)
	if err := os.WriteFile(filepath.Join(a.dir, recordName), data, 0600); err != nil {
		t.Fatal(err)
	}
	if a.Status().State != Unavailable {
		t.Fatal("corrupt acknowledgement accepted on restart")
	}
}
