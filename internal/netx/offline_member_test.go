package netx_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"tailscale.com/types/key"

	"tsdo/internal/group"
	"tsdo/internal/model"
	syncer "tsdo/internal/sync"
	"tsdo/internal/testrelay"
)

func noSyncGrant(t *testing.T, target group.SyncInfo, k key.NodePrivate) {
	t.Helper()
	// Keep the denial probe short. A subsequent valid client using the
	// very same address and key must actually be able to read.
	client := tunnelClient(t, target.SyncAddr, target.Port, k)
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://sync/sync/range", strings.NewReader("{}"))
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("sync granted before verification: %d", resp.StatusCode)
		}
	}
	client.CloseIdleConnections()
}

func TestTailcatFirstContact(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	if _, err := b.CreateTodo("", "first readable only after approval", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	old := b.groups.Status()
	target := a.groups.Network().Peers[0]
	// Obtain a genuine version-2 presentation before C joins. This nonce
	// belongs to a separate verification client, so it remains unused.
	oldVerify, oldSync := key.NewNode(), key.NewNode()
	staleClient := tunnelClient(t, target.Info.VerifyAddr, target.Info.Port, oldVerify)
	challenge := func(cl *http.Client) string {
		return string(request(t, cl, "http://verify", "POST /verify/challenge", nil, 200))
	}
	stale, err := a.groups.Present(target.MemberID, oldVerify.Public().UntypedHexString(), oldSync.Public().UntypedHexString(), challenge(staleClient))
	if err != nil {
		t.Fatal(err)
	}
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	latest, err := c.JoinGroup(inv.Token)
	if err != nil || latest.Version != 3 {
		t.Fatal("C did not join", err)
	}
	a.net.Close()
	// No periodic workers are running. The only request that can change
	// old B's view is one of the following real verification requests.
	verifyKey, syncKey := key.NewNode(), key.NewNode()
	verify := tunnelClient(t, target.Info.VerifyAddr, target.Info.Port, verifyKey)
	present := func(k key.NodePrivate) group.Presentation {
		p, err := c.groups.Present(target.MemberID, k.Public().UntypedHexString(), syncKey.Public().UntypedHexString(), challenge(verify))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	beforeB, beforeC := b.core.Snapshot(), c.core.Snapshot()
	for _, fault := range []string{"foreign", "signature", "identity", "old"} {
		k := verifyKey
		if fault == "identity" {
			k = key.NewNode()
		}
		p := present(k)
		switch fault {
		case "foreign":
			p.Roster.ID = strings.Repeat("0", 32)
		case "signature":
			p.Signature[0] ^= 1
		case "old":
			p.Roster, p.Signature, p.Sync = stale.Roster, stale.Signature, stale.Sync
		}
		request(t, verify, "http://verify", "POST /verify", p, 403)
		noSyncGrant(t, target.Info, syncKey)
		if !reflect.DeepEqual(b.groups.Status(), old) || !reflect.DeepEqual(c.groups.Status(), latest) ||
			!reflect.DeepEqual(b.core.Snapshot(), beforeB) || !reflect.DeepEqual(c.core.Snapshot(), beforeC) {
			t.Fatalf("%s changed a roster or history", fault)
		}
	}
	events := b.core.Hub.Subscribe()
	defer b.core.Hub.Unsubscribe(events)
	request(t, verify, "http://verify", "POST /verify", present(verifyKey), 200)
	select {
	case event := <-events:
		if event.Type != "group" || string(event.Data) != "{}" {
			t.Fatal("unexpected roster notification")
		}
	case <-time.After(time.Second):
		t.Fatal("adopting C's roster did not refresh the open device view")
	}
	current := group.New(b.dir, b.core.NodeID()).Status()
	if current.Version != latest.Version || current.Role != "member" || !reflect.DeepEqual(current.Members, latest.Members) ||
		!reflect.DeepEqual(c.core.Snapshot(), beforeC) {
		t.Fatal("verification did not persist the roster separately from history")
	}
	// An older known member receives only the current signed directory.
	var reply group.Presentation
	wire := request(t, staleClient, "http://verify", "POST /verify", stale, 200)
	if json.Unmarshal(wire, &reply) != nil || reply.Roster.Version != latest.Version || !reflect.DeepEqual(current, b.groups.Status()) {
		t.Fatal("old roster rolled back the recipient")
	}
	noSyncGrant(t, target.Info, oldSync)
	client := tunnelClient(t, target.Info.SyncAddr, target.Info.Port, syncKey)
	var pull syncer.PullResponse
	wire = request(t, client, "http://sync", "POST /sync/pull", syncer.PullRequest{Node: c.core.NodeID()}, 200)
	if json.Unmarshal(wire, &pull) != nil || len(pull.Ops) != 2 || !reflect.DeepEqual(pull.Vector, beforeB.Vector) {
		t.Fatal("approved client could not read B's history")
	}
}

func TestTailcatRelayMultiPage(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	for i := range 1003 {
		kind := model.KindTodoUpdate
		if i == 0 {
			kind = model.KindTodoCreate
		}
		if _, err := a.core.Mutate(kind, "origin", map[string]any{"priority": i % 4}); err != nil {
			t.Fatal(err)
		}
	}
	// One-way pull only, interval one hour. B obtains all pages, then
	// becomes the only available source for the empty directory C.
	b.engine.Start(t.Context())
	waitFor(t, "first pull", func() bool { return b.core.Vector()[a.core.NodeID()] == 1003 })
	b.engine.Stop()
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.JoinGroup(inv.Token); err != nil {
		t.Fatal(err)
	}
	a.net.Close()
	if len(c.core.Vector()) != 0 || b.groups.Status().Version != 2 {
		t.Fatal("premature sync")
	}
	c.engine.Start(t.Context())
	waitFor(t, "multi-page relay while administrator is offline", func() bool { return c.core.Vector()[a.core.NodeID()] == 1003 })
	if !reflect.DeepEqual(b.core.Log.All(), c.core.Log.All()) || !reflect.DeepEqual(c.core.Nodes().Targets, b.core.Nodes().Targets) ||
		b.groups.Status().Version != 3 || c.core.Store.GetTodo("origin").Int("priority") != 2 {
		t.Fatal("relay lost history, origin or signed membership")
	}
	// Return the tail of A's history through C over its verified channel
	// to B. A legitimate duplicate must not be confused with a second A.
	peers, err := c.net.Peers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range peers {
		if p.Node != b.core.NodeID() {
			continue
		}
		ops := c.core.Log.Range(a.core.NodeID(), 999, 1003, 5)
		post := func(ops []model.Op, code int) []byte {
			return request(t, c.net.HTTPClient(), p.URL, "POST /sync/push", syncer.PushRequest{Node: c.core.NodeID(), Ops: ops}, code)
		}
		var result syncer.PushResponse
		if len(ops) != 5 || json.Unmarshal(post(ops, 200), &result) != nil || result.Applied != 0 || !reflect.DeepEqual(result.Vector, b.core.Vector()) {
			t.Fatal("duplicate relay changed history")
		}
		ops[0].Target = "fork"
		fresh := model.Op{Node: c.core.NodeID(), Seq: 1, Kind: model.KindTodoCreate, Target: "must-not-merge"}
		post([]model.Op{fresh, ops[0]}, 409)
		if !reflect.DeepEqual(b.core.Vector(), result.Vector) || b.core.Store.GetTodo(fresh.Target) != nil {
			t.Fatal("conflict after a valid operation partially committed the batch")
		}
		return
	}
	t.Fatal("missing B after verification")
}

func TestTailcatDivergentPrefix(t *testing.T) {
	relay := testrelay.New(t)
	a, b := newReplica(t, relay), newReplica(t, relay)
	// Identical vector and final op for the relayed origin. The first
	// position differs, so comparing vector lengths or just tips fails.
	for i, r := range []*replica{a, b} {
		ops := []model.Op{
			{Node: "legacy", Seq: 1, Kind: model.KindTodoCreate, Target: "fork", Fields: map[string]any{"priority": i}},
			{Node: "legacy", Seq: 2, Kind: model.KindTodoUpdate, Target: "fork", Fields: map[string]any{"title": "same"}},
		}
		if r.core.ReceiveOps(ops).Applied != 2 {
			t.Fatal("failed to seed prior history")
		}
		if _, err := r.CreateTodo("", "must stay local", "", 1, ""); err != nil {
			t.Fatal(err)
		}
	}
	pair(t, a, b)
	beforeA, beforeB := a.core.Snapshot(), b.core.Snapshot()
	b.engine.Start(t.Context())
	for _, r := range []*replica{a, b} {
		waitFor(t, "visible conflict", func() bool {
			st, err := r.GetSyncStatus()
			return err == nil && len(st.Peers) == 1 && !st.Peers[0].Online && st.Peers[0].LastErr == "source_conflict"
		})
	}
	if b.SyncNow() == nil {
		t.Fatal("reported a scheduled sync with only a conflicting peer")
	}
	peers, err := b.net.Peers(t.Context())
	if err != nil || len(peers) != 1 {
		t.Fatal("missing authorized destination")
	}
	for _, route := range []string{"pull", "push", "range"} {
		request(t, b.net.HTTPClient(), peers[0].URL, "POST /sync/"+route, map[string]string{"node": b.core.NodeID()}, 409)
	}
	if !reflect.DeepEqual(beforeA, a.core.Snapshot()) || !reflect.DeepEqual(beforeB, b.core.Snapshot()) {
		t.Fatal("partial merge after history conflict")
	}
	if _, err := b.CreateTodo("", "local editing survives", "", 1, ""); err != nil {
		t.Fatal(err)
	}
}
