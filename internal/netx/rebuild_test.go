package netx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"tsdo/internal/group"
	syncer "tsdo/internal/sync"
	"tsdo/internal/testrelay"
)

func rebuildReplica(t *testing.T, r *replica) group.Status {
	t.Helper()
	old, err := r.GetGroup()
	if err != nil || !old.CanRebuild() {
		t.Fatal("missing rebuild action", err)
	}
	before := r.core.Snapshot()
	g, err := r.RebuildGroup(old)
	if err != nil || !g.Rebuilt || !g.CanEnd() || g.CanRebuild() || g.Version != 1 || g.ID == old.ID ||
		g.MemberID == old.MemberID || g.Transfer != nil || g.SuccessionPending || g.SuccessionConflict ||
		len(r.groups.Network().Peers) != 0 || g.AckPending || g.Members[0].Node != before.Node {
		t.Fatal("invalid initial state of rebuilt group", err)
	}
	after := r.core.Snapshot()
	if !reflect.DeepEqual(before.Todos, after.Todos) || !reflect.DeepEqual(before.Lists, after.Lists) ||
		!reflect.DeepEqual(before.Vector, after.Vector) {
		t.Fatal("rebuild changed local history")
	}
	if _, err := r.RebuildGroup(old); err == nil {
		t.Fatal("replayed rebuild succeeded")
	}
	return g
}

func TestTailcatRebuildLostAdmin(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	verifyBetween(t, b, a)
	ga, gb, gc := a.groups.Status(), b.groups.Status(), c.groups.Status()
	a.net.Close()
	if _, err := b.RemoveMember(gb, ga.MemberID); err == nil || b.groups.Status().CanInvite() {
		t.Fatal("offline administrator displaced")
	}
	if _, err := c.CreateTodo("", "old shared", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	// Warm actual verification, sync grants and idle connections in both
	// directions before switching groups. Keep C online throughout.
	c.engine.Start(t.Context())
	waitFor(t, "non-admin sync while A is offline", func() bool {
		return len(b.core.Snapshot().Todos) == 1 && reflect.DeepEqual(c.core.Vector(), b.core.Vector())
	})
	peers, err := b.net.Peers(t.Context())
	if err != nil || len(peers) != 2 || peers[1].MemberID != gc.MemberID {
		t.Fatal("old peers missing")
	}
	request(t, b.net.HTTPClient(), peers[1].URL, "POST /sync/pull", syncer.PullRequest{Node: b.core.NodeID()}, http.StatusOK)
	oldInfo := c.groups.Network().Peers[1].Info
	setPause(t, b, "all", true)
	if _, err := b.CreateTodo("", "never sent", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	// A rejected confirmation leaves the existing transport usable.
	request(t, b.HC, b.Base, "POST /group/rebuild", map[string]any{
		"id": gb.ID, "version": gb.Version, "member_id": gb.MemberID, "rebuild_revision": gb.RebuildRevision, "confirm": false,
	}, http.StatusConflict)
	verifyBetween(t, b, c)
	if b.groups.Status().ID != gb.ID || !reflect.DeepEqual(c.groups.Status(), gc) || len(c.core.Snapshot().Todos) != 1 {
		t.Fatal("cancel changed group or transferred offline edits")
	}
	first := rebuildReplica(t, b)
	if !first.PausedAll || b.SyncNow() == nil {
		t.Fatal("rebuild lifted a local pause")
	}
	if _, err := b.LeaveGroup(gb); err == nil {
		t.Fatal("old leave succeeded")
	}
	// A previously authorized connection cannot issue a pull in the new group.
	req, _ := http.NewRequestWithContext(t.Context(), "POST", peers[1].URL+"/sync/pull", nil)
	if resp, err := b.net.HTTPClient().Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("old outgoing connection survived")
	}
	b = restartReplicaAt(t, b, relay)
	if !reflect.DeepEqual(b.groups.Status(), first) || len(b.groups.Network().Peers) != 0 {
		t.Fatal("restart restored an old peer")
	}
	// An old member must use a different directory for ordinary
	// pairing. Check both active and departed replicas.
	inv, err := b.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.JoinGroup(inv.Token); err == nil || !reflect.DeepEqual(c.groups.Status(), gc) {
		t.Fatal("active old replica joined by ordinary invitation")
	}
	empty := newReplica(t, relay)
	if g, err := empty.JoinGroup(inv.Token); err != nil || g.ID != first.ID || g.Version != 2 || g.MemberID == gc.MemberID {
		t.Fatal("empty directory could not join rebuilt group", err)
	}
	newInfo := empty.groups.Network().Peers[0].Info
	if newInfo.SyncAddr == oldInfo.SyncAddr || newInfo.VerifyAddr == oldInfo.VerifyAddr {
		t.Fatal("reused a previous group's listener")
	}
	for _, file := range []string{"group.json", "tailcat.json"} {
		data, err := os.ReadFile(filepath.Join(b.dir, file))
		if err != nil || bytes.Contains(data, []byte(oldInfo.SyncAddr)) || bytes.Contains(data, []byte(oldInfo.VerifyAddr)) ||
			file == "tailcat.json" && (bytes.Contains(data, []byte(ga.MemberID)) || bytes.Contains(data, []byte(gc.MemberID))) {
			t.Fatal("old transport directory survived")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	if c.net.VerifyMember(ctx, gb.MemberID) {
		t.Fatal("old member reverified over the retired address")
	}
	if _, err := b.CreateTodo("", "new only", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	setPause(t, b, "all", false)
	b.engine.Start(t.Context())
	waitFor(t, "new group convergence", func() bool {
		return len(empty.core.Snapshot().Todos) == 3 && reflect.DeepEqual(b.core.Vector(), empty.core.Vector())
	})
	newSnapshot := b.core.Snapshot()
	if len(newSnapshot.Vector) != 2 || len(newSnapshot.Todos) != 3 {
		t.Fatal("new group did not keep both original sources")
	}
	a = restartReplicaAt(t, a, relay)
	if _, err := a.CreateTodo("", "old only", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	a.engine.Start(t.Context())
	waitFor(t, "independent old group convergence", func() bool {
		return len(c.core.Snapshot().Todos) == 2 && reflect.DeepEqual(a.core.Vector(), c.core.Vector())
	})
	if !reflect.DeepEqual(a.groups.Status(), ga) || !reflect.DeepEqual(c.groups.Status(), gc) ||
		!reflect.DeepEqual(b.core.Vector(), newSnapshot.Vector) || !reflect.DeepEqual(b.core.Snapshot().Todos, newSnapshot.Todos) ||
		!reflect.DeepEqual(empty.core.Snapshot().Todos, newSnapshot.Todos) || c.core.Vector()[b.core.NodeID()] != 0 {
		t.Fatal("edits or rights crossed group boundary")
	}
	b = restartReplicaAt(t, b, relay)
	verifyBetween(t, b, empty)
	if n := b.groups.Network(); len(n.Peers) != 1 || n.Peers[0].MemberID != empty.groups.Status().MemberID {
		t.Fatal("restart recovered an old destination")
	}
	if _, err := c.LeaveGroup(gc); err != nil {
		t.Fatal(err)
	}
	nextInvite, err := b.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.JoinGroup(nextInvite.Token); err == nil || !c.groups.Status().Left || b.groups.Status().Version != 2 {
		t.Fatal("leaving bypassed migration checks")
	}
}

func TestTailcatRebuildReleased(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	releaseTo(t, a, b)
	old := a.groups.Status()
	b.net.Close()
	a = restartReplicaAt(t, a, relay)
	if !reflect.DeepEqual(a.groups.Status(), old) || old.CanInvite() || old.CanLeave() || old.Transfer.Phase != "released" {
		t.Fatal("temporary outage rolled back the release")
	}
	if _, err := a.ChangeAdmin(old, "cancel", old.Transfer.Peer); err == nil {
		t.Fatal("canceled irreversible release")
	}
	if _, err := a.CreateTodo("", "local after release", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	g := rebuildReplica(t, a)
	a = restartReplicaAt(t, a, relay)
	if !reflect.DeepEqual(a.groups.Status(), g) || len(a.core.Snapshot().Todos) != 1 || c.groups.Status().ID != old.ID {
		t.Fatal("lost rebuilt group or changed old witness")
	}
	// The old pairing listener and the release must never be restored.
	if _, err := a.CreateInvitation(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.groups.Present(old.Transfer.Peer, "", "", ""); err == nil {
		t.Fatal("issued old presentation")
	}
	data, err := json.Marshal(g)
	if err != nil || bytes.Contains(data, []byte(old.ID)) || bytes.Contains(data, []byte(old.Transfer.ID)) {
		t.Fatal("local API disclosed archived handoff")
	}
}

func TestTailcatRebuildLateTransfer(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	verifyBetween(t, c, a)
	releaseTo(t, a, b)
	old := a.groups.Status()
	if _, err := c.CreateTodo("", "not in old group", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	next := rebuildReplica(t, c)
	verifyBetween(t, a, b)
	c = restartReplicaAt(t, c, relay)
	if !b.groups.Status().CanInvite() || b.groups.Status().ID != old.ID || !a.groups.Status().CanLeave() ||
		!reflect.DeepEqual(c.groups.Status(), next) || len(a.core.Snapshot().Todos)+len(b.core.Snapshot().Todos) != 0 {
		t.Fatal("late handoff affected the new group")
	}
}

// Use a fresh process view after the test relay, STUN server, map server
// and both participants have gone offline. Do not start the engine.
func TestTailcatRebuildOffline(t *testing.T) {
	dir := t.TempDir()
	var relay string
	var old group.Status
	t.Run("prepare", func(t *testing.T) {
		relay = testrelay.New(t)
		a, b := newReplica(t, relay), newReplicaAt(t, dir, relay)
		pair(t, a, b)
		verifyBetween(t, b, a)
		old = b.groups.Status()
	})
	type identities struct {
		Pair, Verify, Sync json.RawMessage
		Clients            map[string]json.RawMessage
	}
	read := func() identities {
		t.Helper()
		var d identities
		data, err := os.ReadFile(filepath.Join(dir, "tailcat.json"))
		if err != nil || json.Unmarshal(data, &d) != nil || len(d.Pair) == 0 || len(d.Sync) == 0 || len(d.Verify) == 0 {
			t.Fatal("could not read fixture transport state")
		}
		return d
	}
	before := read()
	if len(before.Clients) == 0 {
		t.Fatal("fixture did not retain a previous client")
	}
	b := newReplicaAt(t, dir, relay)
	if _, err := b.CreateTodo("", "no relay required", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	fresh := rebuildReplica(t, b)
	after := read()
	if fresh.ID == old.ID || len(after.Clients) != 0 || bytes.Equal(after.Pair, before.Pair) ||
		bytes.Equal(after.Verify, before.Verify) || bytes.Equal(after.Sync, before.Sync) {
		t.Fatal("offline rebuild reused transport identities")
	}
}

// Inject a storage interruption only after the old group has been
// disconnected. Recovery must not require any old peer or trust decision.
func TestTailcatRebuildInterrupted(t *testing.T) {
	relay := testrelay.New(t)
	a, b := newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	verifyBetween(t, b, a)
	old := b.groups.Status()
	b.groups.OnRebuild(func() error { return group.ErrSave })
	if _, err := b.RebuildGroup(old); err == nil || b.groups.Status().State != group.Unavailable ||
		len(b.groups.Network().Peers) > 0 || b.groups.CanServePairing() {
		t.Fatal("failed reset restored old authority")
	}
	if _, err := b.CreateTodo("", "while detached", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	b.net.Close()
	b = newReplicaAt(t, b.dir, relay)
	if b.groups.Status().State != group.Unavailable || b.groups.ResumeRebuild() != nil {
		t.Fatal("could not resume after interruption")
	}
	g := b.groups.Status()
	if !g.Rebuilt || !g.CanEnd() || g.ID == old.ID || len(b.core.Snapshot().Todos) != 1 {
		t.Fatal("wrong recovery result")
	}
	if _, err := b.CreateInvitation(); err != nil {
		t.Fatal(err)
	}
}
