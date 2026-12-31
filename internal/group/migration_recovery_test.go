package group

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func openRecovery(t *testing.T, b, c *Store, issuer string) MigrationEntry {
	t.Helper()
	entry, _, err := b.OpenMigration(b.Status(), testEndpoint(), issuer)
	if err != nil {
		t.Fatal(err)
	}
	e, err := c.ParseMigration(entry.Token)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func prepareRedemption(t *testing.T, b, c *Store, e MigrationEntry, target string) (*JoinAttempt, MigrationRedemption) {
	t.Helper()
	claim, q := verifiedMigration(t, b, c, e)
	if target != "" {
		if b.Status().Migration.Replace != target || c.Status().Migration.Replace != target ||
			b.ApproveMigration(e.ID, claim.Request, true) == nil ||
			b.ApproveMigrationTarget(e.ID, claim.Request, target[:8], true) == nil ||
			b.ApproveMigrationTarget(e.ID, claim.Request, target, false) == nil {
			t.Fatal("replacement not pinned to exact selection")
		}
	}
	if b.ApproveMigrationTarget(e.ID, claim.Request, target, true) != nil {
		t.Fatal("approval failed")
	}
	g, err := b.GrantMigration(q)
	if err != nil || g.Replace != target {
		t.Fatal("grant omitted selection")
	}
	if target != "" {
		other := g
		other.Replace = ""
		other.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(readGroup(t, b).MemberSeed), other.message(claim))
		if c.ReceiveMigration(other) == nil {
			t.Fatal("signed downgrade accepted")
		}
	}
	a, err := c.DetachMigration(g, true)
	if err != nil || c.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}) != nil {
		t.Fatal("detach failed")
	}
	x, err := c.BindMigration(a)
	if err != nil {
		t.Fatal(err)
	}
	return a, x
}

func abandonedMigration(t *testing.T, now *time.Time) (*Store, *Store, string, string) {
	t.Helper()
	b, c, e, issuer := migrationFixture(t, now)
	a, x := prepareRedemption(t, b, c, e, "")
	out, err := b.RedeemMigration(x)
	if err != nil {
		t.Fatal(err)
	}
	c.Release(a)
	v, err := c.CancelJoin(out.MemberID, true)
	if err != nil || !v.Left || !v.CanMigrate || v.MigrationResidual != out.MemberID || len(c.Network().Peers) != 0 {
		t.Fatal("cancel did not retain the exact public identity")
	}
	c = NewWithClock(c.dir, c.node, func() time.Time { return *now })
	r := readGroup(t, c)
	data, err := json.Marshal(r)
	if err != nil || r.Delivery != nil || len(r.MemberSeed) != 0 || bytes.Contains(data, []byte(issuer)) || len(r.Sync) != 0 ||
		!reflect.DeepEqual(v, c.Status()) {
		t.Fatal("cancellation kept live authority or lost the warning")
	}
	for _, edit := range []func(*migrationReturn){
		func(m *migrationReturn) { m.Uncertain = false },
		func(m *migrationReturn) { m.Last.Member = m.Original },
		func(m *migrationReturn) { m.Authority = nil },
		func(m *migrationReturn) { m.Last.Group = nonce() },
	} {
		bad := readGroup(t, c)
		edit(bad.MigrationReturn)
		if bad.valid(c.node) {
			t.Fatal("altered migration return accepted")
		}
	}
	return b, c, issuer, out.MemberID
}

func TestMigrationRecoveryRetention(t *testing.T) {
	for _, handoff := range []bool{false, true} {
		name := "issuer"
		if handoff {
			name = "successor"
		}
		t.Run(name, func(t *testing.T) {
			now := time.Now().UTC()
			b, c, issuer, id := abandonedMigration(t, &now)
			host := b
			if handoff {
				d := testReplica(t, "next", &now)
				joinForReplacement(t, b, d, issuer)
				completeTransfer(t, b, d)
				host = restartHandoff(t, d)
				for _, j := range readGroup(t, host).Results {
					if j.MemberID == id {
						t.Fatal("successor received original result")
					}
				}
			}
			now = now.Add(ResultTTL - time.Nanosecond)
			e := openRecovery(t, host, c, issuer)
			a, err := c.StartMigration(e, c.Status())
			if err != nil {
				t.Fatal(err)
			}
			claim := a.Claim()
			for _, alter := range []func(*MigrationClaim){
				func(c *MigrationClaim) { c.Membership = nil },
				func(c *MigrationClaim) { c.Replica = nil },
				func(c *MigrationClaim) { c.Return = nil },
				func(c *MigrationClaim) { c.Request = nonce() },
			} {
				bad := claim
				alter(&bad)
				if _, err := host.CheckMigration(bad); err != ErrMigrationProof {
					t.Fatal("old proof sufficed")
				}
			}
			if _, err := host.CheckMigration(claim); err != ErrMigrationRetained || host.Status().Migration.Request != "" {
				t.Fatal("replacement offered while original result is retained")
			}
			now = now.Add(time.Nanosecond)
			attempt, x := prepareRedemption(t, host, c, e, id)
			defer c.Release(attempt)
			before := host.Status()
			out, err := host.RedeemMigration(x)
			if err != nil || out.Roster.Version != before.Version+1 || len(out.Roster.Members) != len(before.Members) ||
				out.Roster.removal(id) == nil || !out.Roster.removal(id).Replaced || !out.CompletedAt.Equal(now) {
				t.Fatal("replacement did not commit exactly once", err)
			}
			if _, err := host.RedeemMigration(x); err == nil {
				t.Fatal("duplicate replacement")
			}
			if v, err := c.CommitJoin(attempt, out); err != nil || v.MigrationResidual != "" || v.MemberID != x.Join.MemberID {
				t.Fatal("client did not verify replacement")
			}
		})
	}
}

func TestMigrationRecoveryChangedTarget(t *testing.T) {
	for _, change := range []string{"removed", "replaced"} {
		t.Run(change, func(t *testing.T) {
			now := time.Now().UTC()
			b, c, issuer, id := abandonedMigration(t, &now)
			now = now.Add(ResultTTL)
			e := openRecovery(t, b, c, issuer)
			attempt, x := prepareRedemption(t, b, c, e, id)
			defer c.Release(attempt)
			// Change the signed roster after C has disconnected and signed
			// the exact request but before the host publishes the result.
			if change == "removed" {
				if _, err := b.Remove(e.Target, 2, id, true); err != nil {
					t.Fatal(err)
				}
			} else {
				r := readGroup(t, b)
				other := r.Roster.Members[1]
				info := r.Sync[id]
				r.retire(id, true)
				other.ID = keyID(make([]byte, ed25519.SeedSize))
				r.Roster.Members = append(r.Roster.Members, other)
				r.Sync[other.ID] = info
				r.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), r.Roster.message())
				if !r.valid(b.node) || b.write(r, false) != nil {
					t.Fatal("invalid intervening roster")
				}
			}
			before := b.Status()
			if _, err := b.RedeemMigration(x); err == nil || !reflect.DeepEqual(before, b.Status()) ||
				c.RejectJoin(attempt) != nil || !c.Status().Left || len(c.Network().Peers) != 0 {
				t.Fatal("changed target was followed or re-added")
			}
			c.Release(attempt)
			next := openRecovery(t, b, c, issuer)
			retry, err := c.StartMigration(next, c.Status())
			if err != nil {
				t.Fatal(err)
			}
			if _, err = b.CheckMigration(retry.Claim()); err != ErrMigrationProof || b.Status().Migration.Request != "" {
				t.Fatal("a later window followed a changed identity")
			}
		})
	}
}

func TestMigrationRecoveryUnsentExpiry(t *testing.T) {
	now := time.Now().UTC()
	b, c, e, issuer := migrationFixture(t, &now)
	claim, q := verifiedMigration(t, b, c, e)
	if err := b.ApproveMigration(e.ID, claim.Request, true); err != nil {
		t.Fatal(err)
	}
	grant, err := b.GrantMigration(q)
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.DetachMigration(grant, true)
	if err != nil {
		t.Fatal(err)
	}
	c.Release(a)
	now = grant.ExpiresAt
	c = NewWithClock(c.dir, c.node, func() time.Time { return now })
	if _, err := c.ResumeJoin(); err != ErrResultGone || !c.Status().MigrationPending || b.Status().Version != 1 {
		t.Fatal("expired grant reused")
	}
	left, err := c.CancelJoin(claim.Fresh, true)
	if err != nil || left.MigrationResidual != "" || !left.CanMigrate {
		t.Fatal("unsent application shown as registered")
	}
	next := openRecovery(t, b, c, issuer)
	other := next
	other.Target = nonce()
	if _, err := c.StartMigration(other, left); err == nil {
		t.Fatal("changed destination accepted")
	}
	retry, x := prepareRedemption(t, b, c, next, "")
	defer c.Release(retry)
	out, err := b.RedeemMigration(x)
	if err != nil || out.MemberID == claim.Fresh || out.Roster.Version != 2 {
		t.Fatal("new verification failed after expiry")
	}
	if _, err := c.CommitJoin(retry, out); err != nil {
		t.Fatal(err)
	}
}
