package group

import (
	"bytes"
	"crypto/ed25519"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func migrationFixture(t *testing.T, now *time.Time) (b, c *Store, entry MigrationEntry, issuer string) {
	t.Helper()
	a, b, issuer, _ := pairingFixture(t, now)
	c = testReplica(t, "c", now)
	d := testReplica(t, "d", now)
	joinForReplacement(t, a, b, issuer)
	joinForReplacement(t, a, d, issuer)
	acceptOffer(t, b, offer(t, a, b))
	completeTransfer(t, a, d)
	joinForReplacement(t, d, c, issuer)
	if _, err := rebuildForTest(b, b.Status()); err != nil {
		t.Fatal(err)
	}
	if err := b.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}); err != nil {
		t.Fatal(err)
	}
	out, _, err := b.OpenMigration(b.Status(), testEndpoint(), issuer)
	if err != nil {
		t.Fatal(err)
	}
	e, err := c.ParseMigration(out.Token)
	if err != nil {
		t.Fatal(err)
	}
	return b, c, e, issuer
}

func verifiedMigration(t *testing.T, b, c *Store, e MigrationEntry) (MigrationClaim, MigrationQuery) {
	t.Helper()
	a, err := c.StartMigration(e, c.Status())
	if err != nil {
		t.Fatal(err)
	}
	claim := a.Claim()
	p, err := b.CheckMigration(claim)
	if err != nil || c.ShowMigration(a, p) != nil {
		t.Fatal("verification failed", err)
	}
	_, q, err := c.MigrationQuery(e.ID, claim.Request, false)
	if err != nil {
		t.Fatal(err)
	}
	return claim, q
}

func TestMigrationEvidence(t *testing.T) {
	now := time.Now().UTC()
	b, c, e, _ := migrationFixture(t, &now)
	initial := b.Status()
	for _, change := range []func(*MigrationClaim){
		func(x *MigrationClaim) { x.Member = e.Admin },
		func(x *MigrationClaim) { x.Fresh = x.Member },
		func(x *MigrationClaim) { x.Replica = nil },
		func(x *MigrationClaim) { x.Membership = nil },
		func(x *MigrationClaim) { x.Request = nonce() },
		func(x *MigrationClaim) { x.History.Roster.Transfers = nil },
		func(x *MigrationClaim) { x.Node = "other" },
		func(x *MigrationClaim) { x.Proof = x.Fresh },
	} {
		a, err := c.StartMigration(e, c.Status())
		if err != nil {
			t.Fatal(err)
		}
		x := a.Claim()
		change(&x)
		if _, err := b.CheckMigration(x); err == nil || !reflect.DeepEqual(b.Status(), initial) {
			t.Fatal("unverified claim changed target")
		}
	}
	a, err := c.StartMigration(e, c.Status())
	if err != nil {
		t.Fatal(err)
	}
	x := a.Claim()
	p, err := b.CheckMigration(x)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []MigrationProposal{
		{History: p.History, Target: p.Target},
		{History: p.History, Target: x.History, Replica: p.Replica},
		{History: x.History, Target: p.Target, Replica: p.Replica},
	} {
		if err := c.ShowMigration(a, bad); err == nil || c.Status().Migration != nil {
			t.Fatal("unverified proposal installed")
		}
	}
	if err := c.ShowMigration(a, p); err != nil {
		t.Fatal(err)
	}
	if b.ApproveMigration(x.ID, x.Request, false) != ErrConfirm || b.ApproveMigration(x.ID, nonce(), true) == nil ||
		b.ApproveMigration(x.ID, x.Request, true) != nil || b.ApproveMigration(x.ID, x.Request, true) == nil {
		t.Fatal("stale approval or wrong selection")
	}
	_, q, err := c.MigrationQuery(x.ID, x.Request, false)
	if err != nil {
		t.Fatal(err)
	}
	fake := q
	fake.Cancel = true
	if _, err := b.GrantMigration(fake); err == nil {
		t.Fatal("query turned into withdrawal")
	}
	g, err := b.GrantMigration(q)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.DetachMigration(g, false); err != ErrConfirm {
		t.Fatal("unconfirmed detach")
	}
	bad := g
	bad.Issuer = "tailcat:" + testEndpoint()
	if _, err := c.DetachMigration(bad, true); err == nil || c.Status().ID != e.Source {
		t.Fatal("redirected grant")
	}
}

func TestMigrationExpires(t *testing.T) {
	for _, stage := range []string{"window", "grant", "result"} {
		t.Run(stage, func(t *testing.T) {
			now := time.Now().UTC()
			b, c, e, _ := migrationFixture(t, &now)
			now = now.Add(4 * time.Minute)
			claim, q := verifiedMigration(t, b, c, e)
			if stage == "window" {
				now = e.ExpiresAt
				if b.ApproveMigration(e.ID, claim.Request, true) == nil || b.Status().Migration != nil {
					t.Fatal("expired review")
				}
				return
			}
			if err := b.ApproveMigration(e.ID, claim.Request, true); err != nil {
				t.Fatal(err)
			}
			now = now.Add(4 * time.Minute)
			g, err := b.GrantMigration(q)
			if err != nil || g.ExpiresAt.Sub(now) != time.Minute {
				t.Fatal("incorrect deadline", err)
			}
			if stage == "grant" {
				now = g.ExpiresAt
				if _, err := c.DetachMigration(g, true); err == nil {
					t.Fatal("expired grant detached")
				}
				if _, err := b.GrantMigration(q); err == nil {
					t.Fatal("expired grant retrieved")
				}
				return
			}
			a, err := c.DetachMigration(g, true)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Release(a)
			if c.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}) != nil {
				t.Fatal("bind")
			}
			x, err := c.BindMigration(a)
			if err != nil {
				t.Fatal(err)
			}
			for _, edit := range []func(*MigrationRedemption){
				func(bad *MigrationRedemption) { bad.Request = nonce() },
				func(bad *MigrationRedemption) { bad.Join.MemberID = claim.Member },
				func(bad *MigrationRedemption) { bad.Join.Sync = &SyncInfo{testEndpoint(), testEndpoint(), 8421} },
				func(bad *MigrationRedemption) { bad.Replica = nil },
				func(bad *MigrationRedemption) { bad.Grant = nil },
			} {
				bad := x
				edit(&bad)
				if _, err := b.RedeemMigration(bad); err == nil || b.Status().Version != 1 {
					t.Fatal("wrong redemption")
				}
			}
			var successes atomic.Int32
			var wg sync.WaitGroup
			var got JoinResult
			for range 6 {
				wg.Go(func() {
					if result, err := b.RedeemMigration(x); err == nil {
						if successes.Add(1) == 1 {
							got = result
						}
					}
				})
			}
			wg.Wait()
			if successes.Load() != 1 || len(b.Status().Members) != 2 || !got.CompletedAt.Equal(now) {
				t.Fatal("redemption was not unique")
			}
			bad := got
			bad.MemberID = claim.Member
			if _, err := c.CommitJoin(a, bad); err == nil || len(c.Network().Peers) > 0 {
				t.Fatal("bad result restored access")
			}
			// Drop the reply, restart and fetch the same completed result.
			reopened := NewWithClock(c.dir, c.node, func() time.Time { return now })
			resume, err := reopened.ResumeJoin()
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Release(resume)
			now = now.Add(ResultTTL - time.Second)
			query := resume.Query()
			challenge, err := b.Challenge(query)
			if err != nil {
				t.Fatal(err)
			}
			proof, err := resume.Prove(query, challenge)
			if err != nil {
				t.Fatal(err)
			}
			result, err := b.Deliver(proof)
			if err != nil || !reflect.DeepEqual(got, *result) {
				t.Fatal("result changed", err)
			}
			if view, err := reopened.CommitJoin(resume, *result); err != nil || view.MemberID != claim.Fresh {
				t.Fatal("recovery failed", err)
			}
			now = now.Add(time.Second)
			if ch, err := b.Challenge(query); err != nil || ch.Available || b.Status().Version != 2 {
				t.Fatal("result renewed")
			}
			rec := readGroup(t, b)
			if rec.Prior.Latest == nil || rec.Prior.Latest.Roster.Version != 5 || !bytes.Equal(rec.Prior.Latest.Signature, claim.History.Signature) {
				t.Fatal("later applicant can ignore supplied history")
			}
		})
	}
}

func TestMigrationCutover(t *testing.T) {
	now := time.Now().UTC()
	b, c, e, _ := migrationFixture(t, &now)
	claim, q := verifiedMigration(t, b, c, e)
	if err := b.ApproveMigration(e.ID, claim.Request, true); err != nil {
		t.Fatal(err)
	}
	g, err := b.GrantMigration(q)
	if err != nil {
		t.Fatal(err)
	}
	lease, done, err := c.BeginTransfer(t.Context(), c.Status().Members[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	detached := make(chan bool, 1)
	c.OnDisconnect(func(id string) { detached <- id == "" && c.Status().MigrationPending && lease.Err() != nil })
	result := make(chan *JoinAttempt, 1)
	go func() { a, _ := c.DetachMigration(g, true); result <- a }()
	select {
	case v := <-detached:
		if !v {
			t.Fatal("disconnect before revocation")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("disconnect stalled")
	}
	if c.CommitTransfer(lease, func() { t.Error("old merge") }) {
		t.Fatal("revoked transfer committed")
	}
	select {
	case <-result:
		t.Fatal("lease not drained")
	default:
	}
	done()
	a := <-result
	if a == nil {
		t.Fatal("missing attempt")
	}
	defer c.Release(a)
	if c.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}) != nil {
		t.Fatal("bind")
	}
	x, err := c.BindMigration(a)
	if err != nil {
		t.Fatal(err)
	}
	// Even an authentic fresh response fails if the host changes after disconnect.
	if _, _, err := b.MigrationQuery(e.ID, claim.Request, true); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RedeemMigration(x); err == nil || b.Status().Version != 1 {
		t.Fatal("canceled grant accepted")
	}
	if err := c.RejectJoin(a); err != nil || !c.Status().Left || len(c.Network().Peers) != 0 {
		t.Fatal("old group reconnected")
	}
}

func TestMigrationDifferentSignedRosters(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c := testReplica(t, "c", &now)
	joinForReplacement(t, a, b, issuer)
	joinForReplacement(t, a, c, issuer)
	acceptOffer(t, b, offer(t, a, b))
	if _, err := rebuildForTest(b, b.Status()); err != nil {
		t.Fatal(err)
	}
	if err := b.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}); err != nil {
		t.Fatal(err)
	}
	entry, _, err := b.OpenMigration(b.Status(), testEndpoint(), issuer)
	if err != nil {
		t.Fatal(err)
	}
	e, err := c.ParseMigration(entry.Token)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := c.StartMigration(e, c.Status())
	if err != nil {
		t.Fatal(err)
	}
	claim := attempt.Claim()
	v := &claim.History.Roster
	v.Members[0].Connection = invitationHash("other test endpoint")
	claim.History.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(readGroup(t, a).MemberSeed), v.message())
	applicant := readGroup(t, c)
	claim.Membership = ed25519.Sign(ed25519.NewKeyFromSeed(applicant.MemberSeed), claim.message(e))
	claim.Replica = ed25519.Sign(ed25519.NewKeyFromSeed(applicant.proofSeed), claim.message(e))
	if !claim.History.validHistory() {
		t.Fatal("fixture signature invalid")
	}
	if _, err := b.CheckMigration(claim); err != ErrMigrationProof || b.Status().Migration.Request != "" {
		t.Fatal("same version fork accepted")
	}
}

func TestMigrationRememberKnownRemoval(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c, d := testReplica(t, "c", &now), testReplica(t, "d", &now)
	joinForReplacement(t, a, b, issuer)
	joinForReplacement(t, a, d, issuer)
	acceptOffer(t, b, offer(t, a, b))
	if _, err := rebuildForTest(b, b.Status()); err != nil {
		t.Fatal(err)
	}
	joinForReplacement(t, a, testReplica(t, "e", &now), issuer)
	joinForReplacement(t, a, c, issuer)
	if _, err := a.Remove(a.Status().ID, 5, c.Status().MemberID, true); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, d, offer(t, a, d))
	open := func() MigrationEntry {
		t.Helper()
		if err := b.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}); err != nil {
			t.Fatal(err)
		}
		entry, _, err := b.OpenMigration(b.Status(), testEndpoint(), issuer)
		if err != nil {
			t.Fatal(err)
		}
		e, err := d.ParseMigration(entry.Token)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := open()
	claim, _ := verifiedMigration(t, b, d, e)
	if _, _, err := b.MigrationQuery(e.ID, claim.Request, true); err != nil {
		t.Fatal(err)
	}
	// D did not migrate. Its verified v6 removal still supersedes C's v5.
	b = NewWithClock(b.dir, b.node, func() time.Time { return now })
	e = open()
	attempt, err := c.StartMigration(e, c.Status())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.CheckMigration(attempt.Claim()); err != ErrMigrationProof || !b.Status().CanEnd() || c.Status().Version != 5 {
		t.Fatal("withdrawing D made a known removal disappear")
	}
}
