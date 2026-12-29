package group

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const localIssuer = "http://127.0.0.1:8420/local/test"

func redeem(t *testing.T, issuer, applicant *Store) (*JoinAttempt, JoinResult, Invitation) {
	t.Helper()
	inv, err := issuer.IssueInvitation(localIssuer)
	if err != nil {
		t.Fatal(err)
	}
	a, err := applicant.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	got, err := issuer.RedeemInvitation(inv.Token, a.Request())
	if err != nil {
		t.Fatal(err)
	}
	applicant.Release(a)
	return a, got, inv
}

func prove(t *testing.T, s *Store, a *JoinAttempt) ResultProof {
	t.Helper()
	q := a.Query()
	c, err := s.Challenge(q)
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.Prove(q, c)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestResultBoundToReplicaAndApplication(t *testing.T) {
	issuer := New(t.TempDir(), "a")
	if _, err := issuer.Create(); err != nil {
		t.Fatal(err)
	}
	b := New(t.TempDir(), "b")
	a, result, inv := redeem(t, issuer, b)
	before := issuer.Status()
	if err := issuer.CancelInvitations(); err != nil {
		t.Fatal(err)
	}
	if _, err := issuer.RedeemInvitation(inv.Token, a.Request()); err == nil {
		t.Fatal("consumed invitation reopened")
	}
	// A new request from the same replica reuses its proof but has another
	// member key. Knowledge of the original public identifiers is insufficient.
	other := New(t.TempDir(), "c")
	foreign, err := other.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = issuer.RedeemInvitation(inv.Token, foreign.Request()); err == nil {
		t.Fatal("another applicant redeemed an already consumed invitation")
	}
	if _, err = other.CommitJoin(foreign, result); err == nil {
		t.Fatal("signed result for another applicant was accepted")
	}
	if _, err := b.CancelJoin(b.Status().PendingJoin, true); err != nil {
		t.Fatal(err)
	}
	retry, err := b.PrepareJoin(inv.Token)
	if err != nil || a.Request().Proof != retry.Request().Proof || a.Request().MemberID == retry.Request().MemberID {
		t.Fatal("another attempt must have a fresh member identity")
	}
	for _, applicant := range []*JoinAttempt{foreign, retry} {
		q := applicant.Query()
		c, err := issuer.Challenge(q)
		if err != nil || c.Available {
			t.Fatal("different application matched held result")
		}
		// Even using the correct public query, neither key alone suffices.
		for _, key := range []string{"member", "replica"} {
			q = a.Query()
			c, err = issuer.Challenge(q)
			if err != nil {
				t.Fatal(err)
			}
			p, err := a.Prove(q, c)
			if err != nil {
				t.Fatal(err)
			}
			if key == "member" {
				p.Member = ed25519.Sign(ed25519.NewKeyFromSeed(applicant.local.MemberSeed), q.response(p.Nonce))
			} else {
				p.Replica = ed25519.Sign(ed25519.NewKeyFromSeed(foreign.local.proofSeed), q.response(p.Nonce))
			}
			if got, err := issuer.Deliver(p); !errors.Is(err, ErrResultProof) || got != nil {
				t.Fatal("partial proof received a result")
			}
		}
	}
	q := a.Query()
	c, err := issuer.Challenge(q)
	if err != nil {
		t.Fatal(err)
	}
	c.Available = false
	if _, err := a.Prove(q, c); !errors.Is(err, ErrResultProof) {
		t.Fatal("accepted an unsigned change in availability")
	}
	p := prove(t, issuer, a)
	if got, err := issuer.Deliver(p); err != nil || !reflect.DeepEqual(got, &result) {
		t.Fatal("original request did not receive its exact result")
	}
	if _, err := issuer.Deliver(p); !errors.Is(err, ErrResultProof) {
		t.Fatal("replayed a spent proof")
	}
	if !reflect.DeepEqual(before, issuer.Status()) {
		t.Fatal("lookup changed membership")
	}
}

func TestResultsSurviveLaterRosterAndConcurrentReads(t *testing.T) {
	issuer := New(t.TempDir(), "a")
	if _, err := issuer.Create(); err != nil {
		t.Fatal(err)
	}
	b, c := New(t.TempDir(), "b"), New(t.TempDir(), "c")
	first, original, token := redeem(t, issuer, b)
	second, later, _ := redeem(t, issuer, c)
	issuer = New(issuer.dir, "a")
	state := issuer.Status()
	if state.Version != 3 || len(state.Members) != 3 {
		t.Fatal("expected two independent registrations")
	}
	var wg sync.WaitGroup
	for range 8 {
		p := prove(t, issuer, first)
		wg.Go(func() {
			if got, err := issuer.Deliver(p); err != nil || !reflect.DeepEqual(got, &original) {
				t.Error("concurrent read failed or returned a later roster")
			}
		})
	}
	wg.Wait()
	b = New(b.dir, "b")
	resume, err := b.ResumeJoin()
	if err != nil {
		t.Fatal(err)
	}
	bad := original
	bad.CompletedAt = bad.CompletedAt.Add(time.Hour)
	if _, err := b.CommitJoin(resume, bad); !errors.Is(err, ErrResultProof) {
		t.Fatal("accepted altered receipt time")
	}
	if _, err := b.CommitJoin(resume, original); err != nil {
		t.Fatal(err)
	}
	staleFetch := prove(t, issuer, first)
	ack := prove(t, issuer, resume)
	if got, err := issuer.Deliver(ack); err != nil || got != nil {
		t.Fatal("ack returned the roster or failed")
	}
	if _, err := issuer.Deliver(staleFetch); !errors.Is(err, ErrResultGone) {
		t.Fatal("proof issued before ack still worked")
	}
	issuer = New(issuer.dir, "a")
	if _, err := issuer.RedeemInvitation(token.Token, first.Request()); err == nil {
		t.Fatal("ack revived a consumed invitation")
	}
	if challenge, err := issuer.Challenge(first.Query()); err != nil || challenge.Available {
		t.Fatal("acknowledged result survived restart")
	}
	if got, err := issuer.Deliver(prove(t, issuer, second)); err != nil || !reflect.DeepEqual(got, &later) {
		t.Fatal("ack removed another result")
	}
	if !reflect.DeepEqual(issuer.Status(), state) {
		t.Fatal("fetch or acknowledgment modified the current roster")
	}
}

func TestScheduledResultExpiry(t *testing.T) {
	// Use the runtime's isolated test clock so the actual expiry worker
	// crosses both deadlines without a wall-clock wait or a client request.
	synctest.Test(t, func(t *testing.T) {
		issuer := New(t.TempDir(), "a")
		if _, err := issuer.Create(); err != nil {
			t.Fatal(err)
		}
		go issuer.RunExpiry(t.Context())
		synctest.Wait()
		a, _, _ := redeem(t, issuer, New(t.TempDir(), "b"))
		time.Sleep(time.Hour)
		b, _, _ := redeem(t, issuer, New(t.TempDir(), "c"))
		state := issuer.Status()
		check := func(one, two bool) {
			t.Helper()
			synctest.Wait()
			data, err := os.ReadFile(filepath.Join(issuer.dir, recordName))
			if err != nil || bytes.Contains(data, []byte(a.local.Delivery.InvitationID)) != one ||
				bytes.Contains(data, []byte(b.local.Delivery.InvitationID)) != two ||
				!reflect.DeepEqual(issuer.Status(), state) {
				t.Fatal("idle sweep missed a deadline or changed membership")
			}
		}
		time.Sleep(ResultTTL - time.Hour - time.Nanosecond)
		check(true, true)
		p := prove(t, issuer, a)
		time.Sleep(time.Nanosecond)
		check(false, true)
		if got, err := issuer.Deliver(p); !errors.Is(err, ErrResultGone) || got != nil {
			t.Fatal("pre-expiry challenge extended the result deadline")
		}
		time.Sleep(time.Hour)
		check(false, false)
	})
}

func TestRedemptionWriteFault(t *testing.T) {
	issuer, b := New(t.TempDir(), "a"), New(t.TempDir(), "b")
	before, err := issuer.Create()
	if err != nil {
		t.Fatal(err)
	}
	inv, err := issuer.IssueInvitation(localIssuer)
	if err != nil {
		t.Fatal(err)
	}
	a, err := b.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	readonly := func(dir string) {
		t.Helper()
		if err := os.Chmod(dir, 0500); err != nil {
			t.Skip("read-only directory unavailable")
		}
		t.Cleanup(func() { os.Chmod(dir, 0700) })
		if f, err := os.CreateTemp(dir, "probe"); err == nil {
			f.Close()
			t.Skip("directory permissions are not enforced")
		}
	}
	readonly(issuer.dir)
	if _, err := issuer.RedeemInvitation(inv.Token, a.Request()); !errors.Is(err, ErrSave) ||
		!reflect.DeepEqual(before, issuer.Status()) {
		t.Fatal("failed write consumed an invitation or published a registration")
	}
	if err := os.Chmod(issuer.dir, 0700); err != nil {
		t.Fatal(err)
	}
	result, err := issuer.RedeemInvitation(inv.Token, a.Request())
	if err != nil {
		t.Fatal(err)
	}
	readonly(b.dir)
	if _, err := b.CommitJoin(a, result); !errors.Is(err, ErrSave) || b.Status().PendingJoin == "" {
		t.Fatal("failed join write lost the pending application")
	}
	if err := os.Chmod(b.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := issuer.Deliver(prove(t, issuer, a)); err != nil || !reflect.DeepEqual(got, &result) {
		t.Fatal("lost the successful result after local write failure")
	}
	if _, err := b.CommitJoin(a, result); err != nil {
		t.Fatal(err)
	}
	readonly(issuer.dir)
	if _, err := issuer.Deliver(prove(t, issuer, a)); !errors.Is(err, ErrSave) {
		t.Fatal("failed ack write was reported as successful")
	}
	if err := os.Chmod(issuer.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := issuer.Deliver(prove(t, issuer, a)); err != nil || issuer.Status().Version != 2 {
		t.Fatal("retry after failed ack changed registration")
	}
}
