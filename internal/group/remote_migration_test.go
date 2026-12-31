package group

import (
	"crypto/ed25519"
	"testing"
	"time"
)

// If an issuer changes its selection after the first response, another
// grant for the same request must not change the user's decision.
func TestMigrationSignedDeadline(t *testing.T) {
	now := time.Now().UTC()
	b, c, e, _ := migrationFixture(t, &now)
	claim, q := verifiedMigration(t, b, c, e)
	if !c.Status().Migration.ExpiresAt.Equal(e.ExpiresAt) {
		t.Fatal("applicant extended an unapproved window")
	}
	now = now.Add(4 * time.Minute)
	if err := b.ApproveMigration(e.ID, claim.Request, true); err != nil {
		t.Fatal(err)
	}
	g, err := b.GrantMigration(q)
	if err != nil || !g.ExpiresAt.Equal(now.Add(5*time.Minute)) {
		t.Fatal("incorrect approval time")
	}
	if err := c.ReceiveMigration(g); err != nil {
		t.Fatal(err)
	}
	now = now.Add(4 * time.Minute)
	if m := c.Status().Migration; m == nil || !m.Approved || !m.ExpiresAt.Equal(g.ExpiresAt) {
		t.Fatal("the signed deadline was lost")
	}
	changed := g
	changed.Issuer = "tailcat:" + testEndpoint()
	changed.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(readGroup(t, b).MemberSeed), changed.message(claim))
	if _, err := c.DetachMigration(changed, true); err == nil || c.Status().Migration != nil || c.Status().ID != e.Source {
		t.Fatal("changed target accepted or prompt still active")
	}
	if _, err := c.DetachMigration(g, true); err == nil {
		t.Fatal("withdrawing the change revived the grant")
	}
}

func TestMigrationDeadlineAtRedemption(t *testing.T) {
	for _, before := range []bool{true, false} {
		now := time.Now().UTC()
		b, c, e, _ := migrationFixture(t, &now)
		claim, q := verifiedMigration(t, b, c, e)
		now = now.Add(4 * time.Minute)
		if err := b.ApproveMigration(e.ID, claim.Request, true); err != nil {
			t.Fatal(err)
		}
		g, err := b.GrantMigration(q)
		if err != nil {
			t.Fatal(err)
		}
		a, err := c.DetachMigration(g, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}); err != nil {
			t.Fatal(err)
		}
		x, err := c.BindMigration(a)
		if err != nil {
			t.Fatal(err)
		}
		now = g.ExpiresAt
		if before {
			now = now.Add(-time.Nanosecond)
		}
		out, err := b.RedeemMigration(x)
		if before {
			if err != nil || !out.CompletedAt.Equal(now) || b.Status().Version != 2 {
				t.Fatal("early expiry", err)
			}
		} else if err == nil || b.Status().Version != 1 || b.Status().Migration != nil {
			t.Fatal("registration at the deadline")
		}
		c.Release(a)
	}
}

func TestMigrationLateProofDuringDrain(t *testing.T) {
	for _, reason := range []string{"removal", "conflict", "directory"} {
		t.Run(reason, func(t *testing.T) {
			now := time.Now().UTC()
			a, b, issuer, _ := pairingFixture(t, &now)
			c := testReplica(t, "c", &now)
			joinForReplacement(t, a, b, issuer)
			joinForReplacement(t, a, c, issuer)
			acceptOffer(t, b, offer(t, a, b))
			if _, err := rebuildForTest(b, b.Status()); err != nil {
				t.Fatal(err)
			}
			info := SyncInfo{testEndpoint(), testEndpoint(), 8421}
			if err := b.SetSyncInfo(info); err != nil {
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
			claim, q := verifiedMigration(t, b, c, e)
			if err := b.ApproveMigration(e.ID, claim.Request, true); err != nil {
				t.Fatal(err)
			}
			g, err := b.GrantMigration(q)
			if err != nil {
				t.Fatal(err)
			}
			p := offer(t, a, c)
			if _, err := a.Remove(e.Source, 3, claim.Member, true); err != nil {
				t.Fatal(err)
			}
			removal := *readGroup(t, a).Roster.removal(claim.Member)
			c.OnDisconnect(func(string) {
				bad := removal
				bad.Version++
				if c.AcceptRemoval(bad) != ErrResultProof || !c.Status().MigrationPending {
					t.Error("unauthenticated removal interrupted migration")
				}
				switch reason {
				case "removal":
					if err := c.AcceptRemoval(removal); err != nil {
						t.Error(err)
					}
				case "conflict":
					if err := c.NoteConflict(p.From); err != nil {
						t.Error(err)
					}
				case "directory":
					signer := ed25519.NewKeyFromSeed(readGroup(t, a).MemberSeed)
					p.Roster.Members[0].Connection = claim.Fresh
					p.Signature = ed25519.Sign(signer, p.Roster.message())
					p.Proof = ed25519.Sign(signer, p.message())
					if _, err := c.Accept(p, p.VerifyKey, p.Challenge); err == nil {
						t.Error("late directory granted access")
					}
				}
			})
			attempt, err := c.DetachMigration(g, true)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Release(attempt)
			if err := c.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}); err != nil {
				t.Fatal(err)
			}
			if _, err := c.BindMigration(attempt); err == nil {
				t.Fatal("signed after late refusal")
			}
			reopened := New(c.dir, c.node)
			if v := reopened.Status(); !v.Left || v.MigrationPending || v.State != Independent || v.RejoinBlocked != (reason == "conflict") || b.Status().Version != 1 {
				t.Fatal("late rejection lost at restart")
			}
		})
	}
}
