package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

func waitSync(t *testing.T, a, b *apiclient.Client, want int) core.Snapshot {
	t.Helper()
	end := time.Now().Add(18 * time.Second)
	var x, y core.Snapshot
	for time.Now().Before(end) {
		x, y = snapshot(t, a), snapshot(t, b)
		if len(x.Todos) == want && reflect.DeepEqual(x.Vector, y.Vector) && reflect.DeepEqual(x.Todos, y.Todos) && reflect.DeepEqual(x.Lists, y.Lists) {
			return x
		}
		time.Sleep(60 * time.Millisecond)
	}
	t.Fatalf("sync did not converge: expected %d tasks, got %d/%d, %d/%d sources", want, len(x.Todos), len(y.Todos), len(x.Vector), len(y.Vector))
	return x
}

func TestTailcatSyncAndRestart(t *testing.T) {
	relay := testrelay.New(t)
	aDir, bDir := t.TempDir(), t.TempDir()
	t.Setenv("TSDO_PEER_HOST", "127.0.0.1")
	t.Setenv("TSDO_PEER_PORT", "1")
	a, _, stopA := startReplica(t, aDir, relay, 300*time.Millisecond, 8521)
	b, _, stopB := startReplica(t, bDir, relay, 300*time.Millisecond, 8621)
	x, err := a.CreateTodo("", "alpha", "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	y, err := b.CreateTodo("", "beta", "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	if a.SyncNow() == nil {
		t.Fatal("single member reported sync")
	}
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot(t, a).Todos) != 1 || len(snapshot(t, b).Todos) != 1 {
		t.Fatal("merged before pairing")
	}
	joined, err := b.JoinGroup(inv.Token)
	if err != nil || joined.AckPending {
		t.Fatal("join did not complete", err)
	}
	first := waitSync(t, a, b, 2)
	if len(first.Vector) != 2 {
		t.Fatal("missing history")
	}
	originalLists := []string{x.Str("list_id"), y.Str("list_id")}
	for i, cl := range []*apiclient.Client{a, b} {
		h, err := cl.GetHealth()
		if err != nil || h.Net.Mode != "tailcat" || h.Net.State != "ready" || cl.SyncNow() != nil {
			t.Fatal("paired transport unavailable", err)
		}
		if groupAction(cl, "redeem", "{}") == http.StatusOK {
			t.Fatal("local redemption accepted")
		}
		if _, err := cl.CreateTodo(originalLists[i], "more", "", 2, ""); err != nil {
			t.Fatal(err)
		}
	}
	waitSync(t, a, b, 4)
	if _, err = a.PatchTodo(y.ID, map[string]any{"title": "changed by A"}); err != nil {
		t.Fatal(err)
	}
	if _, err = b.PatchTodo(x.ID, map[string]any{"title": "changed by B"}); err != nil {
		t.Fatal(err)
	}
	changed := waitSync(t, a, b, 4)
	if reflect.DeepEqual(first.Vector, changed.Vector) {
		t.Fatal("edits lost")
	}
	if a.DeleteTodo(x.ID) != nil || b.DeleteTodo(y.ID) != nil {
		t.Fatal("delete failed")
	}
	waitSync(t, a, b, 2)
	if _, err = b.RestoreTodo(x.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.RestoreTodo(y.ID); err != nil {
		t.Fatal("restore failed")
	}
	before := waitSync(t, a, b, 4)
	nodes, err := a.GetNodes()
	if err != nil || len(nodes.Nodes) != 2 || nodes.Targets[x.ID] == nodes.Targets[y.ID] {
		t.Fatal("origin metadata missing", err)
	}
	stopA()
	stopB()
	read := func(dir string) []byte {
		path := filepath.Join(dir, "tailcat.json")
		data, err := os.ReadFile(path)
		if err != nil || !json.Valid(data) || bytes.Contains(data, []byte(inv.Token)) {
			t.Fatal("invalid persistent transport identity")
		}
		return data
	}
	aKeys, bKeys := read(aDir), read(bDir)
	// No map is reachable after restart. Only the original signed endpoints
	// and persisted region can find the opposite service.
	a, _, stopA = startReplica(t, aDir, "http://127.0.0.1:1", 300*time.Millisecond, 8421)
	defer stopA()
	if _, err = a.CreateTodo(x.Str("list_id"), "offline a", "", 2, ""); err != nil {
		t.Fatal(err)
	}
	b, _, stopB = startReplica(t, bDir, "http://127.0.0.1:1", 300*time.Millisecond, 8421)
	defer stopB()
	if _, err = b.CreateTodo(y.Str("list_id"), "offline b", "", 2, ""); err != nil {
		t.Fatal(err)
	}
	after := waitSync(t, a, b, 6)
	for id, v := range before.Vector {
		if after.Vector[id] != v+1 {
			t.Fatal("sequence changed on restart")
		}
	}
	if !bytes.Equal(aKeys, read(aDir)) || !bytes.Equal(bKeys, read(bDir)) {
		t.Fatal("identities rotated")
	}
	if groupStatus(t, a).Version != 2 || groupStatus(t, b).Version != 2 {
		t.Fatal("reconnect changed membership")
	}
	other, err := b.GetNodes()
	if err != nil || other.Targets[x.ID] != nodes.Targets[x.ID] || other.Targets[y.ID] != nodes.Targets[y.ID] {
		t.Fatal("restart changed source attribution")
	}
}

func TestTailcatUnavailableLocalEditing(t *testing.T) {
	stall := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer stall.Close()
	dir := t.TempDir()
	c, _, stop := startReplica(t, dir, stall.URL, time.Second, 8421)
	defer stop()
	if _, err := c.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateTodo("", "offline", "", 2, ""); err != nil {
		t.Fatal(err)
	}
	if c.SyncNow() == nil || groupStatus(t, c).State != group.Active || len(snapshot(t, c).Todos) != 1 {
		t.Fatal("lost offline access")
	}
	stop()
	if err := os.WriteFile(filepath.Join(dir, "tailcat.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	c, _, stop = startReplica(t, dir, stall.URL, time.Second, 8421)
	defer stop()
	if _, err := c.CreateInvitation(); err == nil {
		t.Fatal("invalid identity accepted")
	}
	if _, err := c.CreateTodo("", "still local", "", 2, ""); err != nil || len(snapshot(t, c).Todos) != 2 {
		t.Fatal("invalid identity blocked editing")
	}
}

func TestTailcatLostRelayOnRestart(t *testing.T) {
	aDir, bDir := t.TempDir(), t.TempDir()
	// Stop the actual DERP and STUN listeners after the two replicas close.
	if !t.Run("pair", func(t *testing.T) {
		relay := testrelay.New(t)
		a, _, _ := startReplica(t, aDir, relay, time.Second, 8421)
		b, _, _ := startReplica(t, bDir, relay, time.Second, 8421)
		if _, err := a.CreateGroup(); err != nil {
			t.Fatal(err)
		}
		inv, err := a.CreateInvitation()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = b.JoinGroup(inv.Token); err != nil {
			t.Fatal(err)
		}
		if _, err = a.CreateTodo("", "preserved", "", 1, ""); err != nil {
			t.Fatal(err)
		}
		waitSync(t, a, b, 1)
	}) {
		return
	}
	for _, dir := range []string{aDir, bDir} {
		cl, _, stop := startReplica(t, dir, "http://127.0.0.1:1", time.Second, 8421)
		if _, err := cl.CreateTodo("", "offline", "", 2, ""); err != nil {
			t.Fatal(err)
		}
		if len(snapshot(t, cl).Todos) != 2 || groupStatus(t, cl).Version != 2 {
			t.Fatal("offline membership or data lost")
		}
		if st, err := cl.GetSyncStatus(); err != nil || st.Online() != 0 {
			t.Fatal("incorrect offline status")
		}
		stop()
	}
}
