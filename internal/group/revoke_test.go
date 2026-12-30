package group

import (
	"crypto/ed25519"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestRemovalHistoryAndProof(t *testing.T) {
	a, b, c, d := New(t.TempDir(), "a"), New(t.TempDir(), "b"), New(t.TempDir(), "c"), New(t.TempDir(), "d")
	if _, err := a.Create(); err != nil {
		t.Fatal(err)
	}
	_, old, _ := redeem(t, a, b)
	attempt, original, _ := redeem(t, a, c)
	admin := a.Status()
	if _, err := a.Remove(admin.ID, 3, original.MemberID, true); err != nil {
		t.Fatal(err)
	}
	after, err := a.read()
	if err != nil {
		t.Fatal(err)
	}
	x := after.Roster.Removals[0]
	if !after.Roster.extends(old.Roster) || !after.Roster.extends(original.Roster) || x.valid(Roster{Admin: after.Roster.Admin, ID: "other"}) {
		t.Fatal("incorrect ancestry or group binding")
	}
	// Even a newly signed change must preserve every prior admission.
	signer := ed25519.NewKeyFromSeed(after.MemberSeed)
	for _, field := range []string{"join", "node", "proof", "removed", "survivor"} {
		hi := after.Roster
		hi.Members = slices.Clone(hi.Members)
		bad := x
		switch field {
		case "join":
			bad.Joined = 2
		case "node":
			bad.Node = "other"
		case "proof":
			bad.Proof = hi.Members[1].Proof
		case "removed":
			bad.MemberID = hi.Members[1].ID
		case "survivor":
			hi.Members[1].Node = "other"
		}
		bad.Signature = ed25519.Sign(signer, bad.message(hi.ID))
		hi.Removals = []Removal{bad}
		if hi.extends(original.Roster) {
			t.Fatal("accepted inconsistent roster", field)
		}
	}
	inv, err := a.IssueInvitation(localIssuer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.RedeemInvitation(inv.Token, attempt.Request()); err == nil {
		t.Fatal("reissued a removed identity")
	}
	_, later, _ := redeem(t, a, d)
	if !later.Roster.extends(after.Roster) || later.Roster.extends(later.Roster) || after.Roster.extends(later.Roster) {
		t.Fatal("unexpected version ordering")
	}
	g := a.Status()
	if g.LastRemoval != 4 || !g.Members[1].Unconfirmed || g.Members[2].Unconfirmed {
		t.Fatal("waiting for the wrong member")
	}
	result, err := a.Deliver(prove(t, a, attempt))
	if err != nil || result.Removed == nil {
		t.Fatal("no removal attached")
	}
	result.Removed = nil
	if !reflect.DeepEqual(*result, original) {
		t.Fatal("changed original receipt")
	}
	join, err := c.ResumeJoin()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Release(join)
	bad := x
	bad.Signature = nil
	result.Removed = &bad
	if _, err = c.CommitJoin(join, *result); !errors.Is(err, ErrResultProof) || c.Status().PendingJoin == "" {
		t.Fatal("invalid removal changed pending state")
	}
	result.Removed = &x
	if v, err := c.CommitJoin(join, *result); err != nil || v.State != Removed || !v.AckPending || v.CanInvite() {
		t.Fatal("activated historical membership", err)
	}
	if _, err := a.Remove(g.ID, g.Version, old.MemberID, true); err != nil {
		t.Fatal(err)
	}
	next := a.Status()
	if next.Version != 6 || !next.Members[1].Unconfirmed || next.LastRemoval != 6 {
		t.Fatal("wrong latest confirmation set")
	}
	if _, err := a.Remove(g.ID, 6, later.MemberID, true); err != nil {
		t.Fatal(err)
	}
	if v, err := a.End(g.ID, 7, true); err != nil || !v.PreviousGroup || a.Status().State != Independent {
		t.Fatal("could not end after last removal", err)
	}
}
