package group

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestRejoinProof(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	invite := func() Invitation {
		t.Helper()
		inv, err := a.IssueInvitation(issuer)
		if err != nil {
			t.Fatal(err)
		}
		return inv
	}
	first := invite()
	old, err := b.PrepareJoin(first.Token)
	if err != nil {
		t.Fatal(err)
	}
	out, err := a.RedeemInvitation(first.Token, old.Request())
	if err != nil {
		t.Fatal(err)
	}
	b1, err := b.CommitJoin(old, out)
	if err != nil {
		t.Fatal(err)
	}
	b.Release(old)
	if _, err := b.SetPause(b1.ID, b1.Version, "all", true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetPause(b1.ID, b1.Version, b1.MemberID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Leave(b1.ID, b1.Version, b1.MemberID, true); err != nil {
		t.Fatal(err)
	}
	if b.Network().Self != "" || len(b.Network().Peers) != 0 {
		t.Fatal("proof only: network directory exposed")
	}
	if _, err := b.Present(b1.Members[0].ID, "", "", nonce()); err == nil {
		t.Fatal("proof only: presented membership")
	}
	if _, _, err := b.BeginTransfer(t.Context(), b1.Members[0].ID); err == nil {
		t.Fatal("proof only: authorized transfer")
	}
	if _, err := b.PrepareJoin(invite().Token); !errors.Is(err, ErrReplaceRequired) {
		t.Fatal("old identity was not protected", err)
	}
	if _, err := a.Remove(b1.ID, b1.Version, b1.MemberID, true); err != nil {
		t.Fatal(err)
	}
	before := a.Status()
	valid, other := invite(), invite()
	apply, err := b.PrepareJoin(valid.Token)
	if err != nil {
		t.Fatal(err)
	}
	req := apply.Request()
	if req.Proof != old.Request().Proof || req.MemberID == b1.MemberID || len(req.ReturnProof) == 0 {
		t.Fatal("incorrect identity rotation")
	}
	for _, tc := range []string{"public-only", "wrong-signer", "new-member", "other-application", "origin", "proof", "sync", "retired", "alias", "invitation"} {
		t.Run(tc, func(t *testing.T) {
			bad, token := req, valid.Token
			switch tc {
			case "public-only":
				bad.ReturnProof = nil
			case "wrong-signer":
				bad.ReturnProof = ed25519.Sign(ed25519.NewKeyFromSeed(apply.local.MemberSeed), req.returnMessage(apply.local.Roster, apply.RequestID(), ""))
			case "new-member":
				bad.MemberID = keyID(make([]byte, ed25519.SeedSize))
			case "other-application":
				bad.ReturnProof = ed25519.Sign(ed25519.NewKeyFromSeed(apply.local.proofSeed), req.returnMessage(apply.local.Roster, nonce(), ""))
			case "origin":
				bad.Node = "another-origin"
			case "proof":
				bad.Proof = keyID(make([]byte, ed25519.SeedSize))
			case "sync":
				info := *bad.Sync
				info.Port++
				bad.Sync = &info
			case "retired":
				bad.MemberID = b1.MemberID
			case "alias":
				bad.MemberID = readGroup(t, a).Roster.Proof
			case "invitation":
				token = other.Token
			}
			if _, err := a.RedeemInvitation(token, bad); err == nil || !reflect.DeepEqual(a.Status(), before) {
				t.Fatal("invalid proof changed membership")
			}
		})
	}
	result, err := a.RedeemInvitation(valid.Token, req)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := b.CommitJoin(apply, result)
	if err != nil || !b2.PausedAll || !a.Status().Members[1].Paused || b2.MemberID != req.MemberID {
		t.Fatal("lost pause or membership", err)
	}
	b.Release(apply)
	if _, err := a.RedeemInvitation(valid.Token, req); err == nil || a.Status().Version != 4 {
		t.Fatal("replayed rejoin")
	}
}

func TestRejoinIssuerConflict(t *testing.T) {
	a, b := New(t.TempDir(), "a"), New(t.TempDir(), "b")
	if _, err := a.Create(); err != nil {
		t.Fatal(err)
	}
	_, result, _ := redeem(t, a, b)
	x, err := b.ResumeJoin()
	if err != nil {
		t.Fatal(err)
	}
	g, err := b.CommitJoin(x, result)
	if err != nil {
		t.Fatal(err)
	}
	b.Release(x)
	if err := a.NoteConflict(g.MemberID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Remove(g.ID, g.Version, g.MemberID, true); err != nil {
		t.Fatal(err)
	}
	if err := b.AcceptRemoval(readGroup(t, a).Roster.Removals[0]); err != nil {
		t.Fatal(err)
	}
	a = New(a.dir, a.node)
	inv, err := a.IssueInvitation(localIssuer)
	if err != nil {
		t.Fatal(err)
	}
	join, err := b.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.RedeemInvitation(inv.Token, join.Request()); !errors.Is(err, ErrSourceConflict) || a.Status().Version != 3 {
		t.Fatal("issuer forgot conflict after removal and restart", err)
	}
	if err := b.RejectJoin(join); err != nil || b.Status().State != Removed || b.Status().MemberID != g.MemberID || !b.Status().AckPending {
		t.Fatal("rejection lost prior removed state", err)
	}
	b.Release(join)
	fresh := New(t.TempDir(), "c")
	allowed, err := fresh.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.RedeemInvitation(inv.Token, allowed.Request()); err != nil {
		t.Fatal("blocked an unrelated fresh directory", err)
	}
}

func TestRejoinRejectAmbiguousProof(t *testing.T) {
	for _, data := range []string{
		`{"node":"b","member_id":"id","proof":"key","return_proof":null}`,
		`{"node":"b","member_id":"id","proof":"key","return_proof":"AA=="}`,
		`{"node":"b","member_id":"id","proof":"key","return_proof":"","return_proof":""}`,
	} {
		if json.Unmarshal([]byte(data), new(JoinRequest)) == nil {
			t.Fatal("accepted malformed proof")
		}
	}
}
