package netx_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tailscale.com/types/key"
	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

func joinSuccessionGroup(t *testing.T, a *replica, others ...*replica) {
	t.Helper()
	for _, peer := range others {
		inv, err := a.CreateInvitation()
		if err != nil {
			t.Fatal(err)
		}
		if v, err := peer.JoinGroup(inv.Token); err != nil || v.AckPending {
			t.Fatal("pairing failed", err)
		}
	}
}

func releaseTo(t *testing.T, from, to *replica) {
	t.Helper()
	a, b := from.groups.Status(), to.groups.Status()
	if _, err := from.ChangeAdmin(a, "start", b.MemberID); err != nil {
		t.Fatal(err)
	}
	verifyBetween(t, from, to)
	if _, err := to.ChangeAdmin(to.groups.Status(), "accept", a.MemberID); err != nil {
		t.Fatal(err)
	}
	verifyBetween(t, from, to)
	if g := from.groups.Status(); g.Transfer == nil || g.Transfer.Phase != "released" || g.CanLeave() || g.CanInvite() {
		t.Fatal("expected an irreversible release without a receipt")
	}
}

// Sign only the synthetic test replicas' incomplete messages. This keeps the
// live verification challenge, both envelope signatures and actual directory
// intact, isolating the missing history from a broken transport signature.
func signFixture(t *testing.T, r *replica, domain string, v any) []byte {
	t.Helper()
	var local struct {
		Seed []byte `json:"member_seed"`
	}
	b, err := os.ReadFile(filepath.Join(r.dir, "group.json"))
	if err != nil || json.Unmarshal(b, &local) != nil || len(local.Seed) != ed25519.SeedSize {
		t.Fatal("cannot load fixture identity")
	}
	message, err := json.Marshal(v)
	if err != nil {
		t.Fatal("cannot encode test message")
	}
	return ed25519.Sign(ed25519.NewKeyFromSeed(local.Seed), append([]byte("tsdo/"+domain+"/v1\x00"), message...))
}

func offerMissingHistory(t *testing.T, from, to, admin *replica) {
	t.Helper()
	target := to.groups.Status().MemberID
	for _, peer := range from.groups.Network().Peers {
		if peer.MemberID != target {
			continue
		}
		verifyKey := key.NewNode()
		client := tunnelClient(t, peer.Info.VerifyAddr, peer.Info.Port, verifyKey)
		challenge := request(t, client, "http://verify", "POST /verify/challenge", nil, http.StatusOK)
		p, err := from.groups.Present(target, verifyKey.Public().UntypedHexString(), key.NewNode().Public().UntypedHexString(), string(challenge))
		if err != nil || len(p.Roster.Transfers) != 2 {
			t.Fatal("missing fixture history", err)
		}
		p.Roster.Transfers = p.Roster.Transfers[1:]
		p.Signature = signFixture(t, admin, "roster", p.Roster)
		p.Proof = nil
		p.Proof = signFixture(t, from, "verify-membership", p)
		if len(request(t, client, "http://verify", "POST /verify", p, http.StatusForbidden)) != 0 {
			t.Fatal("incomplete history disclosed data")
		}
		return
	}
	t.Fatal("missing recipient")
}

func TestTailcatSuccessionRelay(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	d, witness := newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c, d, witness)
	verifyBetween(t, c, a)
	initial := c.groups.Status()
	wid, did := witness.groups.Status().MemberID, d.groups.Status().MemberID
	setPause(t, c, wid, true)
	setPause(t, c, "all", true)
	if _, err := c.CreateTodo("", "offline edit", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	c.net.Close()

	// S06. Drop the direct response after B commits. Reopen A and
	// disconnect B before A can learn anything from the new administrator.
	releaseTo(t, a, b)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b.groups.OnAdvance(cancel)
	if a.net.VerifyMember(ctx, b.groups.Status().MemberID) || !b.groups.Status().CanInvite() {
		t.Fatal("expected a lost reply after succession")
	}
	a = restartReplicaAt(t, a, relay)
	verifyBetween(t, witness, b)
	b.net.Close()
	if _, err := a.LeaveGroup(a.groups.Status()); err == nil {
		t.Fatal("release alone allowed leave")
	}
	verifyBetween(t, a, witness)
	if g := a.groups.Status(); !g.CanLeave() || g.CanInvite() || g.Version != initial.Version+1 {
		t.Fatal("ordinary witness did not relay B's receipt")
	}
	if g, err := a.LeaveGroup(a.groups.Status()); err != nil || !g.Left {
		t.Fatal("could not leave after relayed evidence", err)
	}
	a.net.Close()

	// S08/S09. C skipped both handoffs. Only the ordinary witness remains
	// available. Neither administrator can repair the test behind our back.
	b = restartReplicaAt(t, b, relay)
	releaseTo(t, b, d)
	verifyBetween(t, b, d)
	verifyBetween(t, witness, d)
	if !d.groups.Status().CanInvite() || b.groups.Status().CanInvite() || witness.groups.Status().CanInvite() {
		t.Fatal("wrong authority after second handoff")
	}
	b.net.Close()
	d.net.Close()
	if _, err := witness.CreateTodo("", "relayed edit", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	c = restartReplicaAt(t, c, relay)
	before, remote := c.core.Snapshot(), witness.core.Snapshot()
	offerMissingHistory(t, witness, c, d)
	if err := uninstallStopped(t, c, "en", false); err == nil {
		t.Fatal("missing succession history allowed deletion")
	}
	c = restartReplicaAt(t, c, relay)
	g, err := c.GetGroup()
	if err != nil || !g.SuccessionPending || g.SuccessionConflict || g.Version != initial.Version ||
		!g.Members[4].SuccessionPending || !g.Members[4].Paused || !g.PausedAll ||
		!reflect.DeepEqual(c.core.Snapshot().Todos, before.Todos) || !reflect.DeepEqual(c.core.Vector(), before.Vector) {
		t.Fatal("incomplete evidence changed local history or trust", err)
	}
	c.engine.Start(t.Context())
	waitFor(t, "automatic verification while paused", func() bool {
		g, err := c.GetGroup()
		return err == nil && g.Version == initial.Version+2 && !g.SuccessionPending
	})
	g = c.groups.Status()
	if !g.PausedAll || !g.Members[4].Paused || g.Members[4].SuccessionPending || g.Members[3].ID != did ||
		g.Members[3].Role != group.Admin || g.Members[1].Role == group.Admin || g.CanInvite() ||
		!reflect.DeepEqual(c.core.Vector(), before.Vector) || !reflect.DeepEqual(witness.core.Vector(), remote.Vector) {
		t.Fatal("repair lost a pause, changed data or chose the wrong authority")
	}
	setPause(t, c, "all", false)
	verifyBetween(t, c, witness)
	if !c.groups.Status().Members[4].Paused || !reflect.DeepEqual(c.core.Vector(), before.Vector) ||
		!reflect.DeepEqual(witness.core.Vector(), remote.Vector) {
		t.Fatal("global resume overrode the per-device pause")
	}
	setPause(t, c, wid, false)
	waitFor(t, "both origins after explicit resume", func() bool {
		c.engine.SyncNow()
		s := c.core.Snapshot()
		return len(s.Todos) == 2 && len(s.Vector) == 2 && reflect.DeepEqual(s.Todos, witness.core.Snapshot().Todos) &&
			reflect.DeepEqual(s.Vector, witness.core.Vector())
	})
}

// S10. Only synthetic local test directories are used. Capture B before
// either decision and start the second copy only after the first is closed.
// Two real handoffs produce independent, fully signed B -> D and B -> E
// histories, including a later removal on the E branch.
func TestTailcatSuccessionFork(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	d, e := newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c, d, e)
	verifyBetween(t, c, a)
	releaseTo(t, a, b)
	verifyBetween(t, a, b)
	if !b.groups.Status().CanInvite() {
		t.Fatal("B did not take over")
	}
	a.net.Close()
	b.net.Close()
	path := filepath.Join(b.dir, "group.json")
	branch, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("could not prepare isolated test branch")
	}
	b = restartReplicaAt(t, b, relay)
	releaseTo(t, b, d)
	verifyBetween(t, b, d)
	b.net.Close()
	verifyBetween(t, c, d)
	first := c.groups.Status()
	if first.Version != 7 || first.Members[3].Role != group.Admin {
		t.Fatal("C did not verify both segments")
	}
	if err := os.WriteFile(path, branch, 0600); err != nil {
		t.Fatal("could not stage the second test history")
	}
	b = restartReplicaAt(t, b, relay)
	releaseTo(t, b, e)
	verifyBetween(t, b, e)
	b.net.Close()
	if _, err := e.RemoveMember(e.groups.Status(), a.groups.Status().MemberID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateTodo("", "keep local", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	before := c.core.Snapshot()
	lease, done, err := c.groups.BeginTransfer(t.Context(), d.groups.Status().MemberID)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	if e.net.VerifyMember(t.Context(), first.MemberID) || lease.Err() == nil || c.groups.CommitTransfer(lease, func() {
		t.Fatal("old lease committed during a trusted fork")
	}) {
		t.Fatal("higher version displaced a trusted history")
	}
	e.net.Close()
	check := func(r *replica, version uint64) {
		t.Helper()
		g, err := r.GetGroup()
		if err != nil || !g.SuccessionConflict || g.SuccessionPending || g.Version != version ||
			g.CanInvite() || g.CanLeave() || r.SyncNow() == nil {
			t.Fatal("trusted conflict did not freeze access", err)
		}
		if _, err := r.CreateInvitation(); err == nil {
			t.Fatal("issued during conflict")
		}
	}
	check(c, 7)
	if err := uninstallStopped(t, c, "zh", false); err == nil {
		t.Fatal("conflicting succession records allowed deletion")
	}
	c = restartReplicaAt(t, c, relay)
	check(c, 7)
	if c.net.VerifyMember(t.Context(), d.groups.Status().MemberID) {
		t.Fatal("a second presenter resolved the conflict")
	}
	check(d, 7)
	if _, err := d.RemoveMember(d.groups.Status(), first.MemberID); err == nil {
		t.Fatal("disputed administrator removed a member")
	}
	// A knows B but neither branch. Forwarding the proof must not
	// silently select D or install its roster, even temporarily.
	a = restartReplicaAt(t, a, relay)
	c.engine.Start(t.Context())
	waitFor(t, "automatic fork relay to a member behind both branches", func() bool {
		return a.groups.Status().SuccessionConflict
	})
	c.engine.Stop()
	check(a, 6)
	check(restartReplicaAt(t, a, relay), 6)
	check(c, 7)
	if !reflect.DeepEqual(c.core.Snapshot().Todos, before.Todos) || !reflect.DeepEqual(c.core.Vector(), before.Vector) ||
		len(d.core.Snapshot().Todos) != 0 || len(a.core.Snapshot().Todos) != 0 {
		t.Fatal("trusted conflict exchanged or discarded local operations")
	}
	if _, err := c.CreateTodo("", "still editable", "", 1, ""); err != nil || len(c.core.Snapshot().Todos) != 2 {
		t.Fatal("conflict disabled offline editing")
	}
	// A verified fork is recoverable only by explicit separation. D is
	// still disputed on the other side and cannot administer C's new group.
	next := rebuildReplica(t, c)
	c = restartReplicaAt(t, c, relay)
	if !reflect.DeepEqual(c.groups.Status(), next) || len(c.core.Snapshot().Todos) != 2 {
		t.Fatal("rebuild did not preserve the conflicted replica")
	}
	check(d, 7)
}
