package netx_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

func migrationEntry(t *testing.T, b *replica) group.Invitation {
	t.Helper()
	before := b.groups.Status()
	entry, err := b.OpenMigration(before)
	if err != nil || entry.Token == "" || b.groups.Status().Migration == nil {
		t.Fatal("could not open migration window", err)
	}
	return entry
}

func applyMigration(t *testing.T, b, c *replica, entry group.Invitation) (group.Status, group.Status) {
	t.Helper()
	before := c.groups.Status()
	got, err := c.ApplyMigration(before, entry.Token)
	host := b.groups.Status()
	if err != nil || host.Migration == nil || got.Migration == nil || got.Migration.Request == "" ||
		host.Migration.Request != got.Migration.Request || got.Migration.Member != before.MemberID ||
		got.Migration.Target != host.ID || got.Migration.Source != before.ID || got.ID != before.ID {
		t.Fatal("verification did not bind the same selection", err)
	}
	return host, got
}

func approveMigration(t *testing.T, b *replica, shown group.Status) {
	t.Helper()
	g, err := b.ChangeMigration(shown, "approve")
	if err != nil || g.Migration == nil || !g.Migration.Approved || g.Version != shown.Version || len(g.Members) != len(shown.Members) {
		t.Fatal("approval changed membership or did not persist", err)
	}
}

// S13. Hold B at v3. Transfer A -> D at v4, then enroll C at v5.
// The observer on B's pairing service runs *before* adding C.
func TestTailcatMigrationHistory(t *testing.T) {
	relay := testrelay.New(t)
	a, c, d := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	cut := make(chan bool, 1)
	b := newReplica(t, relay, func(h http.Handler) http.Handler { return h }, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/migration/redeem" {
				v := c.groups.Status()
				cut <- v.State == group.Independent && v.MigrationPending && len(c.groups.Network().Peers) == 0 && len(c.core.Snapshot().Todos) == 1
			}
			h.ServeHTTP(w, r)
		})
	})
	pair(t, a, b)
	joinSuccessionGroup(t, a, d)
	verifyBetween(t, b, a)
	oldB := b.groups.Status()
	if oldB.Version != 3 {
		t.Fatal("expected v3")
	}
	setPause(t, b, "all", true)
	newB := rebuildReplica(t, b)
	releaseTo(t, a, d)
	verifyBetween(t, a, d)
	joinSuccessionGroup(t, d, c)
	verifyBetween(t, c, d)
	verifyBetween(t, d, c)
	oldC := c.groups.Status()
	if oldC.Version != 5 || oldC.ID != oldB.ID {
		t.Fatal("expected v5")
	}
	oldAddr := d.groups.Network().Peers[len(d.groups.Network().Peers)-1].Info
	setPause(t, c, oldB.MemberID, true)
	for _, r := range []*replica{b, c} {
		if _, err := r.CreateTodo("", "edit-"+r.core.NodeID(), "", 1, ""); err != nil {
			t.Fatal(err)
		}
	}
	bv, cv := b.core.Vector(), c.core.Vector()
	entry := migrationEntry(t, b)
	e, err := c.groups.ParseMigration(entry.Token)
	if err != nil {
		t.Fatal(err)
	}
	client, closeClient := c.net.PairClient(e.Address)
	for _, route := range []string{"GET /todos", "GET /group", "GET /web/", "POST /sync/pull", "POST /verify/challenge", "POST /migration/redeem", "POST /group/redeem", "POST /group/migration/approve", "POST /group/result", "POST /shutdown"} {
		request(t, client, "http://migration", route, nil, 404)
	}
	closeClient()
	if _, err := c.JoinGroup(entry.Token); err == nil {
		t.Fatal("entry worked as an invitation")
	}
	gb, gc := applyMigration(t, b, c, entry)
	if _, err := c.ChangeMigration(gc, "confirm"); err == nil || c.groups.Status().ID != oldC.ID {
		t.Fatal("unapproved detach")
	}
	verifyBetween(t, c, d)
	approveMigration(t, b, gb)
	if !reflect.DeepEqual(bv, b.core.Vector()) || !reflect.DeepEqual(cv, c.core.Vector()) || len(cut) != 0 {
		t.Fatal("data or registration before final consent")
	}
	view, err := c.ChangeMigration(gc, "confirm")
	if err != nil || view.State != group.Active || view.MemberID == oldC.MemberID || view.ID != newB.ID ||
		view.Version != 2 || view.AckPending || view.Migration != nil || len(cut) != 1 || !<-cut {
		t.Fatal("wrong cutover or final roster", err)
	}
	if !view.Members[0].Paused || !b.groups.Status().PausedAll || len(b.groups.Status().Members) != 2 ||
		len(c.groups.Network().Peers) != 1 || c.groups.Network().Peers[0].MemberID != newB.MemberID {
		t.Fatal("pause or peer selection lost")
	}
	newAddr := b.groups.Network().Peers[0].Info
	if oldAddr.SyncAddr == newAddr.SyncAddr || oldAddr.VerifyAddr == newAddr.VerifyAddr {
		t.Fatal("old listener reused")
	}
	for _, r := range []*replica{b, c} {
		data, err := os.ReadFile(filepath.Join(r.dir, "group.json"))
		status, _ := json.Marshal(r.groups.Status())
		if err != nil || bytes.Contains(data, []byte(oldAddr.SyncAddr)) || bytes.Contains(data, []byte(oldAddr.VerifyAddr)) ||
			bytes.Contains(data, []byte(e.Address)) || bytes.Contains(status, []byte(entry.Token)) {
			t.Fatal("old transport retained")
		}
	}
	if _, err := c.ChangeMigration(gc, "confirm"); err == nil {
		t.Fatal("repeat confirmation")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if d.net.VerifyMember(ctx, oldC.MemberID) {
		t.Fatal("old group reached new replica")
	}
	c = restartReplicaAt(t, c, relay)
	b = restartReplicaAt(t, b, relay)
	verifyBetween(t, b, c)
	if !reflect.DeepEqual(bv, b.core.Vector()) || !reflect.DeepEqual(cv, c.core.Vector()) {
		t.Fatal("paused todo transfer")
	}
	setPause(t, b, "all", false)
	setPause(t, c, newB.MemberID, false)
	b.engine.Start(t.Context())
	waitFor(t, "new group merged both offline histories", func() bool {
		return len(c.core.Snapshot().Todos) == 2 && len(b.core.Snapshot().Todos) == 2 && reflect.DeepEqual(b.core.Vector(), c.core.Vector())
	})
	if len(b.core.Vector()) != 2 || len(d.core.Snapshot().Todos) != 0 || !reflect.DeepEqual(b.core.Snapshot().Todos, c.core.Snapshot().Todos) {
		t.Fatal("history crossed old boundary or changed origin")
	}
	t.Log("v3 + v5 verified, old links closed before issuance, v2 active while paused, two histories after resume")
}

// S14. Both sides can cancel before detachment. A delayed decision or an
// ordinary invitation must not bypass either party's consent.
func TestTailcatMigrationCancel(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	verifyBetween(t, b, a)
	rebuildReplica(t, b)
	if _, err := c.CreateTodo("", "kept offline", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	beforeB, beforeC := b.groups.Status(), c.groups.Status()
	inv, err := b.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ApplyMigration(beforeC, inv.Token); err == nil {
		t.Fatal("ordinary invitation worked as migration entry")
	}
	if _, err := c.JoinGroup(inv.Token); err == nil {
		t.Fatal("ordinary invitation allowed old directory")
	}
	for _, side := range []string{"applicant", "host"} {
		gb, gc := applyMigration(t, b, c, migrationEntry(t, b))
		for _, r := range []*replica{b, c} {
			step := "approve"
			if r == c {
				step = "confirm"
			}
			request(t, r.HC, r.Base, "POST /group/migration/"+step, map[string]any{"id": gc.Migration.ID, "request": gc.Migration.Request, "confirm": false}, 409)
		}
		if side == "host" {
			if _, err := b.ChangeMigration(gb, "cancel"); err != nil {
				t.Fatal(err)
			}
			if _, err := b.ChangeMigration(gb, "approve"); err == nil {
				t.Fatal("approved canceled window")
			}
			if _, err := c.ChangeMigration(gc, "confirm"); err == nil {
				t.Fatal("host cancellation ignored")
			}
		} else {
			approveMigration(t, b, gb)
		}
		if _, err := c.ChangeMigration(gc, "cancel"); err != nil {
			t.Fatal(err)
		}
		if _, err := c.ChangeMigration(gc, "confirm"); err == nil {
			t.Fatal("canceled request accepted")
		}
		waitFor(t, "withdrawal", func() bool { return b.groups.Status().Migration == nil })
		if !reflect.DeepEqual(b.groups.Status(), beforeB) || !reflect.DeepEqual(c.groups.Status(), beforeC) ||
			len(b.core.Snapshot().Todos) != 0 || len(c.core.Snapshot().Todos) != 1 {
			t.Fatal("cancellation changed membership or history", side)
		}
		verifyBetween(t, c, a)
	}
}

func TestTailcatMigrationRemoval(t *testing.T) {
	for _, who := range []string{"host", "applicant", "during-review"} {
		t.Run(who, func(t *testing.T) {
			relay := testrelay.New(t)
			a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
			pair(t, a, b)
			joinSuccessionGroup(t, a, newReplica(t, relay), newReplica(t, relay), c)
			gv := c.groups.Status()
			if gv.Version != 5 {
				t.Fatal("expected v5")
			}
			if _, err := c.CreateTodo("", "private edit", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			verifyBetween(t, b, a)
			if who != "host" {
				rebuildReplica(t, b)
			}
			var shown group.Status
			if who == "during-review" {
				gb, gc := applyMigration(t, b, c, migrationEntry(t, b))
				approveMigration(t, b, gb)
				shown = gc
			}
			g, err := a.RemoveMember(a.groups.Status(), gv.MemberID)
			if err != nil || g.Version != 6 {
				t.Fatal("no v6 removal", err)
			}
			if who == "host" {
				verifyBetween(t, b, a)
				rebuildReplica(t, b)
			} else {
				c.net.VerifyMember(t.Context(), a.groups.Status().MemberID)
				if c.groups.Status().State != group.Removed {
					t.Fatal("applicant did not learn removal")
				}
			}
			if who == "during-review" {
				if _, err := c.ChangeMigration(shown, "confirm"); err == nil {
					t.Fatal("stale confirmation")
				}
			} else {
				entry := migrationEntry(t, b)
				if _, err := c.ApplyMigration(c.groups.Status(), entry.Token); err == nil {
					t.Fatal("known removal accepted")
				}
				if m := b.groups.Status().Migration; m == nil || m.Request != "" {
					t.Fatal("invalid applicant installed")
				}
			}
			if b.groups.Status().Version != 1 || len(b.core.Snapshot().Todos) != 0 || len(c.core.Snapshot().Todos) != 1 ||
				c.groups.Status().ID != gv.ID || c.groups.Status().MemberID != gv.MemberID {
				t.Fatal("rejection changed either replica")
			}
		})
	}
}

// S22. Successions within a generation are not rebuilds.
func TestTailcatMigrationOneGeneration(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c, d := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	verifyBetween(t, b, a)
	g0 := c.groups.Status()
	g1 := rebuildReplica(t, b)
	joinSuccessionGroup(t, b, d)
	for _, step := range [][2]*replica{{b, d}, {d, b}, {b, d}} {
		releaseTo(t, step[0], step[1])
		verifyBetween(t, step[0], step[1])
		if b.groups.Status().ID != g1.ID || d.groups.Status().ID != g1.ID {
			t.Fatal("group changed on succession")
		}
	}
	g2 := rebuildReplica(t, b)
	if g0.ID == g2.ID || g1.ID == g2.ID {
		t.Fatal("reused group")
	}
	if _, err := c.CreateTodo("", "G0 only", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	entry := migrationEntry(t, b)
	if _, err := c.ApplyMigration(g0, entry.Token); err == nil {
		t.Fatal("two generations accepted")
	}
	other := newReplica(t, relay)
	outsider := newReplica(t, relay)
	pair(t, other, outsider)
	if _, err := outsider.ApplyMigration(outsider.groups.Status(), entry.Token); err == nil {
		t.Fatal("unrelated group accepted")
	}
	if _, err := b.ChangeMigration(b.groups.Status(), "cancel"); err != nil {
		t.Fatal(err)
	}
	inv, err := b.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.JoinGroup(inv.Token); err == nil {
		t.Fatal("ordinary cross-group join")
	}
	empty := newReplica(t, relay)
	if v, err := empty.JoinGroup(inv.Token); err != nil || v.ID != g2.ID || v.MemberID == g0.MemberID {
		t.Fatal("fresh directory rejected", err)
	}
	if !reflect.DeepEqual(c.groups.Status(), g0) || len(c.core.Snapshot().Todos) != 1 || len(b.core.Snapshot().Todos)+len(empty.core.Snapshot().Todos) != 0 {
		t.Fatal("G0 history imported")
	}
}

func TestTailcatMigrationInterrupted(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	verifyBetween(t, b, a)
	rebuildReplica(t, b)
	gb, gc := applyMigration(t, b, c, migrationEntry(t, b))
	approveMigration(t, b, gb)
	c.groups.OnRebuild(func() error { return group.ErrSave })
	if _, err := c.ChangeMigration(gc, "confirm"); err == nil {
		t.Fatal("ignored rotation failure")
	}
	c = restartReplicaAt(t, c, relay)
	v := c.groups.Status()
	if !v.MigrationPending || v.State != group.Independent || v.PendingJoin == "" || len(c.groups.Network().Peers) != 0 ||
		len(b.groups.Status().Members) != 1 || c.net.VerifyMember(t.Context(), a.groups.Status().MemberID) {
		t.Fatal("restart selected a live group")
	}
	if _, err := c.CreateTodo("", "still editable", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateGroup(); err == nil {
		t.Fatal("pending migration treated as empty")
	}
	if g, err := c.CancelJoin(v); err != nil || !g.Left || len(c.groups.Network().Peers) != 0 || len(c.core.Snapshot().Todos) != 1 {
		t.Fatal("local cancellation restored old authority", err)
	}
}

// Alter only the synthetic public evidence, keeping a genuine administrator
// signature and both applicant signatures. This exercises the history checks
// rather than failing early on a broken envelope.
func TestTailcatMigrationEvidence(t *testing.T) {
	for _, scenario := range []string{"same-version", "missing-handoff", "roster-only"} {
		t.Run(scenario, func(t *testing.T) {
			relay := testrelay.New(t)
			a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
			pair(t, a, b)
			signer := a
			if scenario == "missing-handoff" {
				d := newReplica(t, relay)
				joinSuccessionGroup(t, a, d)
				verifyBetween(t, b, a)
				rebuildReplica(t, b)
				releaseTo(t, a, d)
				verifyBetween(t, a, d)
				joinSuccessionGroup(t, d, c)
				signer = d
			} else {
				joinSuccessionGroup(t, a, c)
				verifyBetween(t, b, a)
				rebuildReplica(t, b)
			}
			if _, err := c.CreateTodo("", "local only", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			beforeC := c.groups.Status()
			entry := migrationEntry(t, b)
			beforeB := b.groups.Status()
			e, err := c.groups.ParseMigration(entry.Token)
			if err != nil {
				t.Fatal(err)
			}
			attempt, err := c.groups.StartMigration(e, beforeC)
			if err != nil {
				t.Fatal(err)
			}
			claim := attempt.Claim()
			switch scenario {
			case "same-version":
				claim.History.Roster.Members[0].Connection = claim.Fresh
			case "missing-handoff":
				if len(claim.History.Roster.Transfers) != 1 {
					t.Fatal("missing original transition")
				}
				claim.History.Roster.Transfers = nil
			case "roster-only":
				claim.Replica, claim.Membership = nil, nil
			}
			if scenario != "roster-only" {
				resignClaim(t, c, signer, e, &claim)
			}
			client, closeClient := c.net.PairClient(e.Address)
			defer closeClient()
			result := request(t, client, "http://migration", "POST /migration/apply", claim, 409)
			if string(bytes.TrimSpace(result)) != group.ErrMigrationProof.Error() || !reflect.DeepEqual(b.groups.Status(), beforeB) ||
				!reflect.DeepEqual(c.groups.Status(), beforeC) || len(b.core.Snapshot().Todos) != 0 || len(c.core.Snapshot().Todos) != 1 {
				t.Fatal("rejected evidence changed state")
			}
		})
	}
}

// Re-sign only test evidence using the original synthetic participants.
func resignClaim(t *testing.T, c, signer *replica, e group.MigrationEntry, claim *group.MigrationClaim) {
	t.Helper()
	claim.History.Signature = signFixture(t, signer, "roster", claim.History.Roster)
	claim.Replica, claim.Membership = nil, nil
	body := struct {
		Entry group.MigrationEntry
		Claim group.MigrationClaim
	}{e, *claim}
	claim.Membership = signFixture(t, c, "migration-claim", body)
	seed, err := os.ReadFile(filepath.Join(c.dir, "group", "replica.key"))
	if err != nil || len(seed) != ed25519.SeedSize {
		t.Fatal("missing synthetic replica")
	}
	msg, _ := json.Marshal(body)
	claim.Replica = ed25519.Sign(ed25519.NewKeyFromSeed(seed), append([]byte("tsdo/migration-claim/v1\x00"), msg...))
}
