package group

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestMigrationHandoffProof(t *testing.T) {
	now := time.Now().UTC()
	b, c, _, issuer := migrationFixture(t, &now)
	d, other := testReplica(t, "successor", &now), testReplica(t, "other", &now)
	joinForReplacement(t, b, d, issuer)
	joinForReplacement(t, b, other, issuer)
	acceptOffer(t, d, offer(t, b, d))
	transferAction(t, b, "start", d.Status().MemberID)
	start := offer(t, b, d)
	if start.Prior != nil || start.Transfer == nil || start.Transfer.PriorDigest == "" {
		t.Fatal("offer must carry only the commitment")
	}
	acceptOffer(t, d, start)
	transferAction(t, d, "accept", b.Status().MemberID)
	acceptOffer(t, b, offer(t, d, b))
	b, d = restartHandoff(t, b), restartHandoff(t, d)
	if msg := offer(t, b, other); msg.Prior != nil || msg.Transfer != nil {
		t.Fatal("unrelated peer received handoff evidence")
	}
	before := d.Status()
	for _, change := range []func(*Presentation){
		func(p *Presentation) { p.Prior = nil },
		func(p *Presentation) { p.Prior.History.Signature = nil },
		func(p *Presentation) { p.Prior.Origin = nil },
		func(p *Presentation) { p.Prior.Seal = nil },
	} {
		msg := offer(t, b, d)
		if msg.Prior == nil {
			t.Fatal("missing private evidence")
		}
		change(&msg)
		msg.Proof = ed25519.Sign(ed25519.NewKeyFromSeed(readGroup(t, b).MemberSeed), msg.message())
		if _, err := d.Accept(msg, msg.VerifyKey, msg.Challenge); err == nil || !reflect.DeepEqual(before, d.Status()) {
			t.Fatal("incomplete but freshly signed release installed")
		}
	}
	msg := offer(t, b, d)
	if _, err := d.Accept(msg, msg.VerifyKey, msg.Challenge); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, b, offer(t, d, b))
	d = restartHandoff(t, d)
	acceptOffer(t, other, offer(t, d, other))
	if readGroup(t, other).Prior != nil || other.Status().CanHostMigration {
		t.Fatal("public receipt disclosed old group")
	}
	// The second successor must still be able to prove continuity even
	// after the founding identity is removed from the new group.
	completeTransfer(t, d, other)
	if _, err := other.Remove(other.Status().ID, other.Status().Version, b.Status().MemberID, true); err != nil {
		t.Fatal(err)
	}
	other = restartHandoff(t, other)
	out, _, err := other.OpenMigration(other.Status(), testEndpoint(), issuer)
	if err != nil {
		t.Fatal(err)
	}
	e, err := c.ParseMigration(out.Token)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := c.StartMigration(e, c.Status())
	if err != nil {
		t.Fatal(err)
	}
	p, err := other.CheckMigration(attempt.Claim())
	if err != nil || len(attempt.Claim().History.Roster.Transfers) == 0 {
		t.Fatal("lost original succession path", err)
	}
	for _, origin := range [][]byte{nil, p.Replica} {
		bad := p
		bad.Origin = origin
		bad.Replica = ed25519.Sign(ed25519.NewKeyFromSeed(readGroup(t, other).proofSeed), bad.message(attempt.Claim()))
		if c.ShowMigration(attempt, bad) == nil || c.Status().Migration != nil {
			t.Fatal("successor's own proof substituted for the founder")
		}
	}
	if err := c.ShowMigration(attempt, p); err != nil {
		t.Fatal("valid multi-step migration refused", err)
	}
	if _, _, err := c.MigrationQuery(e.ID, attempt.Claim().Request, true); err != nil {
		t.Fatal(err)
	}
	// A rebuild by D now makes the original group two generations old.
	acceptOffer(t, d, offer(t, other, d))
	if _, err := rebuildForTest(d, d.Status()); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}); err != nil {
		t.Fatal(err)
	}
	last := testReplica(t, "last", &now)
	joinForReplacement(t, d, last, issuer)
	completeTransfer(t, d, last)
	out, _, err = last.OpenMigration(last.Status(), testEndpoint(), issuer)
	if err != nil {
		t.Fatal(err)
	}
	next, err := c.ParseMigration(out.Token)
	if err != nil || next.Source != e.Target {
		t.Fatal("successor inherited the wrong generation")
	}
	if _, err := c.StartMigration(next, c.Status()); err != ErrMigrationProof {
		t.Fatal("accepted a grandparent group")
	}
}

func TestMigrationHandoffRemoval(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c, witness, d := testReplica(t, "c", &now), testReplica(t, "witness", &now), testReplica(t, "d", &now)
	joinForReplacement(t, a, b, issuer)
	joinForReplacement(t, a, witness, issuer)
	joinForReplacement(t, a, c, issuer)
	acceptOffer(t, b, offer(t, a, b))
	old := readGroup(t, b)
	if _, err := rebuildForTest(b, b.Status()); err != nil {
		t.Fatal(err)
	}
	if err := b.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}); err != nil {
		t.Fatal(err)
	}
	issuer = "tailcat:" + testEndpoint()
	joinForReplacement(t, b, d, issuer)
	if _, err := a.Remove(a.Status().ID, a.Status().Version, c.Status().MemberID, true); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, witness, offer(t, a, witness))
	open := func(host *Store) MigrationEntry {
		t.Helper()
		out, _, err := host.OpenMigration(host.Status(), testEndpoint(), issuer)
		if err != nil {
			t.Fatal(err)
		}
		e, err := c.ParseMigration(out.Token)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := open(b)
	claim, _ := verifiedMigration(t, b, witness, e)
	if _, _, err := b.MigrationQuery(e.ID, claim.Request, true); err != nil {
		t.Fatal(err)
	}
	completeTransfer(t, b, d)
	d = restartHandoff(t, d)
	current := readGroup(t, d)
	if current.Prior == nil || current.Prior.Latest == nil || current.Prior.Latest.Roster.removal(c.Status().MemberID) == nil {
		t.Fatal("lost withdrawal evidence")
	}
	data, err := json.Marshal(current)
	if err != nil || bytes.Contains(data, []byte(old.Delivery.Issuer)) {
		t.Fatal("old issuer copied")
	}
	for _, peer := range old.Sync {
		if bytes.Contains(data, []byte(peer.SyncAddr)) || bytes.Contains(data, []byte(peer.VerifyAddr)) {
			t.Fatal("old directory copied")
		}
	}
	attempt, err := c.StartMigration(open(d), c.Status())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.CheckMigration(attempt.Claim()); err != ErrMigrationProof || d.Status().Migration.Request != "" || len(d.Status().Members) != 2 {
		t.Fatal("successor ignored a known removal")
	}
}
