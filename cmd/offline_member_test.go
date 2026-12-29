package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/testrelay"
)

func addMember(t *testing.T, a, b *apiclient.Client) group.Status {
	t.Helper()
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	g, err := b.JoinGroup(inv.Token)
	if err != nil || g.AckPending || g.Role != "member" {
		t.Fatal("ordinary join failed", err)
	}
	return g
}

func assertOrdinaryMember(t *testing.T, cl *apiclient.Client, expected group.Status) {
	t.Helper()
	before, err := cl.GetGroup()
	if err != nil || before.Role != "member" || before.CanInvite() || before.CanEnd() ||
		before.ID != expected.ID || before.Version != expected.Version || !reflect.DeepEqual(before.Members, expected.Members) {
		t.Fatal("wrong membership or authority", err)
	}
	for _, action := range []string{"invite", "invite/cancel", "approve", "remove"} {
		code := groupAction(cl, action, "{}")
		if code < 400 || code >= 500 {
			t.Fatalf("unexpected member response for %s: %d", action, code)
		}
	}
	if after, err := cl.GetGroup(); err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("ordinary member changed membership", err)
	}
}

func TestTailcatOfflineAdmin(t *testing.T) {
	relay := testrelay.New(t)
	bDir, cDir := t.TempDir(), t.TempDir()
	const interval = 350 * time.Millisecond
	a, _, stopA := startReplica(t, t.TempDir(), relay, interval, 8521)
	b, _, stopB := startReplica(t, bDir, relay, interval, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	old := addMember(t, a, b)
	stopB()

	c, _, stopC := startReplica(t, cDir, relay, interval, 8721)
	latest := addMember(t, a, c)
	if old.Version != 2 || latest.Version != 3 || len(latest.Members) != 3 || len(snapshot(t, c).Vector) != 0 {
		t.Fatal("unexpected membership or phantom history")
	}
	stopA()
	stopC()

	// B boots with only A in its directory. Only C can initiate first contact.
	b, _, stopB = startReplica(t, bDir, relay, interval, 8621)
	if g, err := b.GetGroup(); err != nil || !reflect.DeepEqual(g, old) {
		t.Fatal("B already learned the newer roster")
	}
	first, err := b.CreateTodo("", "while C was offline", "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	c, _, stopC = startReplica(t, cDir, relay, interval, 8721)
	waitSync(t, b, c, 1)
	assertOrdinaryMember(t, b, latest)
	assertOrdinaryMember(t, c, latest)
	for _, cl := range []*apiclient.Client{b, c} {
		nodes, err := cl.GetNodes()
		if err != nil || len(nodes.Nodes) != 1 || nodes.Targets[first.ID] != latest.Members[1].Node {
			t.Fatal("idle members became origins", err)
		}
	}
	stopC()

	// Neither writer has seen the other's second edit. Reopen both with
	// the persisted version, with A still shut down.
	if _, err := b.CreateTodo("", "B offline", "", 2, ""); err != nil {
		t.Fatal(err)
	}
	stopB()
	c, _, stopC = startReplica(t, cDir, relay, interval, 8721)
	defer stopC()
	if _, err := c.CreateTodo("", "C offline", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	if len(snapshot(t, c).Todos) != 2 {
		t.Fatal("B's offline edit arrived without a connection")
	}
	b, _, stopB = startReplica(t, bDir, relay, interval, 8621)
	defer stopB()
	after := waitSync(t, b, c, 3)
	if len(after.Vector) != 2 || after.Vector[latest.Members[1].Node] != 3 || after.Vector[latest.Members[2].Node] != 1 {
		t.Fatal("incorrect sequences after offline editing")
	}
	for _, cl := range []*apiclient.Client{b, c} {
		assertOrdinaryMember(t, cl, latest)
		var onlineID string
		self := groupStatus(t, cl).MemberID
		for _, m := range latest.Members {
			if m.Role != group.Admin && m.ID != self {
				onlineID = m.ID
			}
		}
		deadline := time.Now().Add(6 * time.Second)
		for {
			st, err := cl.GetSyncStatus()
			if err != nil {
				t.Fatal(err)
			}
			if st.Online() == 1 && len(st.Peers) == 2 {
				for _, p := range st.Peers {
					if p.MemberID == "" || p.MemberID == self || p.Online != (p.MemberID == onlineID) || p.Node == "" {
						t.Fatal("mixed up same-name peers or membership")
					}
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("online member not distinguished from offline administrator")
			}
			time.Sleep(40 * time.Millisecond)
		}
		nodes, err := cl.GetNodes()
		if err != nil || len(nodes.Nodes) != 2 || nodes.Nodes[0].Hostname != "test-device" || nodes.Nodes[1].Hostname != "test-device" {
			t.Fatal("same-name origins collapsed", err)
		}
	}
}

func TestTailcatDuplicateOrigin(t *testing.T) {
	relay := testrelay.New(t)
	a, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8521)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateTodo("", "original", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	original := snapshot(t, a)
	otherDir := t.TempDir()
	// Simulate the old format with the same writer ID, never copy keys.
	data, _ := json.Marshal(core.State{NodeID: original.Node, CreatedAt: time.Now()})
	if err := os.WriteFile(filepath.Join(otherDir, "state.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	b, _, _ := startReplica(t, otherDir, relay, time.Second, 8621)
	if _, err := b.CreateTodo("", "another history", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	other := snapshot(t, b)
	if !reflect.DeepEqual(original.Vector, other.Vector) || reflect.DeepEqual(original.Todos, other.Todos) {
		t.Fatal("expected different histories with equal vectors")
	}
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"invitation": inv.Token})
	res, err := b.HC.Post(b.Base+"/group/join", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal("no join response")
	}
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 128))
	res.Body.Close()
	if res.StatusCode != http.StatusConflict || strings.TrimSpace(string(msg)) != "source_conflict" {
		t.Error("duplicate writer needs a distinct conflict warning")
	}
	g, err := b.GetGroup()
	if err != nil || g.State != group.Independent || g.PendingJoin != "" || groupStatus(t, a).Version != 1 ||
		!reflect.DeepEqual(original, snapshot(t, a)) || !reflect.DeepEqual(other, snapshot(t, b)) {
		t.Fatal("conflict consumed a slot or merged history")
	}
	if _, err := b.CreateTodo("", "kept locally", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	c, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8721)
	if _, err := c.JoinGroup(inv.Token); err != nil {
		t.Fatal("empty directory could not use the invitation", err)
	}
	waitSync(t, a, c, 1)
}

// Only the upgraded directory knows this legacy origin. It must not gain
// membership or become a direct peer when the log is forwarded.
func TestTailcatUpgradeAndRelay(t *testing.T) {
	relay := testrelay.New(t)
	dir := t.TempDir()
	old, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	old.SetNodeInfo(model.NodeInfo{Hostname: "test-device"})
	writer, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writer.SetNodeInfo(model.NodeInfo{Hostname: "test-device", Account: "old@example.invalid", IPs: []string{"192.0.2.6"}})
	const count = 1003
	for i := 0; i < count; i++ {
		kind := model.KindTodoUpdate
		if i == 0 {
			kind = model.KindTodoCreate
		}
		if _, err := writer.Mutate(kind, "legacy", map[string]any{"title": "legacy", "order": i}); err != nil {
			t.Fatal(err)
		}
	}
	ops := writer.Log.All()[writer.NodeID()]
	if old.ReceiveOps(ops).Applied != count {
		t.Fatal("legacy setup failed")
	}
	if _, err := old.Mutate(model.KindListCreate, "list", map[string]any{"name": "legacy"}); err != nil {
		t.Fatal(err)
	}
	a, _, _ := startReplica(t, dir, relay, time.Second, 8521)
	if snap := snapshot(t, a); snap.Node != old.NodeID() || !reflect.DeepEqual(snap.Vector, old.Vector()) {
		t.Fatal("upgrade changed origin or sequences")
	}
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	bDir := t.TempDir()
	b, _, stopB := startReplica(t, bDir, relay, time.Second, 8621)
	addMember(t, a, b)
	if _, err := a.CreateTodo("list", "after upgrade", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	snap := waitSync(t, a, b, 2)
	if snap.Vector[old.NodeID()] != 2 || snap.Vector[writer.NodeID()] != count {
		t.Fatal("history truncated")
	}
	nodes, err := b.GetNodes()
	if err != nil || nodes.Targets["legacy"] != writer.NodeID() || len(nodes.Nodes) != 2 {
		t.Fatal("lost relayed origin")
	}
	for _, member := range groupStatus(t, b).Members {
		if member.Node == writer.NodeID() {
			t.Fatal("origin acquired membership")
		}
	}
	stopB()
	reopened, err := core.Open(bDir)
	if err != nil || !reflect.DeepEqual(reopened.Vector(), snap.Vector) {
		t.Fatal("history missing after restart", err)
	}
	want, _ := json.Marshal(ops)
	got, _ := json.Marshal(reopened.Log.All()[writer.NodeID()])
	if !bytes.Equal(want, got) || reopened.ReceiveOps(ops).Applied != 0 {
		t.Fatal("relay rewrote a record or applied it twice")
	}
}
