package group

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestInvitationExpiryAndIssuerValidation(t *testing.T) {
	adminDir := t.TempDir()
	admin := New(adminDir, "node-a")
	if _, err := admin.Create(); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 29, 7, 0, 0, 0, time.UTC)
	admin.clock = func() time.Time { return now }
	if _, err := admin.IssueInvitationAt("http://127.0.0.1:8420/local/instance?secret=bad", now); !errors.Is(err, ErrInvite) {
		t.Fatalf("issuer query was accepted: %v", err)
	}
	inv, err := admin.IssueInvitationAt("http://127.0.0.1:8420/local/instance", now)
	if err != nil {
		t.Fatal(err)
	}
	join := New(t.TempDir(), "node-b")
	join.clock = func() time.Time { return now.Add(InvitationTTL) }
	if _, err := join.PrepareJoin(inv.Token); !errors.Is(err, ErrInviteExpired) {
		t.Fatalf("invitation at its deadline returned %v, want %v", err, ErrInviteExpired)
	}
}

func TestJoinRequestRejectsAmbiguousJSON(t *testing.T) {
	for _, input := range []string{
		`{"node":"node-b","member_id":"0123","proof":"4567","extra":"x"}`,
		`{"node":"node-b","node":"node-c","member_id":"0123","proof":"4567"}`,
		`{"node":"node-b","member_id":"0123","proof":"4567"} {}`,
	} {
		var req JoinRequest
		if err := json.Unmarshal([]byte(input), &req); err == nil {
			t.Fatalf("ambiguous join request was accepted: %s", input)
		}
	}
}

func TestUnusedInvitationDiesWithIssuer(t *testing.T) {
	dir := t.TempDir()
	issuer := New(dir, "node-a")
	if _, err := issuer.Create(); err != nil {
		t.Fatal(err)
	}
	inv, err := issuer.IssueInvitation("http://127.0.0.1:8420/local/instance")
	if err != nil {
		t.Fatal(err)
	}
	applicant := New(t.TempDir(), "node-b")
	attempt, err := applicant.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	restarted := New(dir, "node-a")
	if _, err := restarted.RedeemInvitation(inv.Token, attempt.Request()); err == nil || restarted.Status().Version != 1 {
		t.Fatal("restarted issuer accepted an unused invitation")
	}
	if _, err := New(applicant.dir, "node-b").Create(); err == nil {
		t.Fatal("restart forgot the outstanding application and allowed a conflicting group")
	}
}

func TestIssuerRejectsDuplicateSource(t *testing.T) {
	admin := New(t.TempDir(), "origin-a")
	if _, err := admin.Create(); err != nil {
		t.Fatal(err)
	}
	inv, err := admin.IssueInvitation("http://127.0.0.1:8420/local/test")
	if err != nil {
		t.Fatal(err)
	}
	b := New(t.TempDir(), "origin-b")
	join, err := b.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	request := join.Request()
	request.Node = "origin-a"
	if _, err = admin.RedeemInvitation(inv.Token, request); !errors.Is(err, ErrSourceConflict) || admin.Status().Version != 1 {
		t.Fatal("duplicate writer was not rejected at the issuer")
	}
	if _, err = admin.RedeemInvitation(inv.Token, join.Request()); err != nil {
		t.Fatal("inadmissible request consumed invitation", err)
	}
}
