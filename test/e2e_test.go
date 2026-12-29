package e2e_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"testing"
	"time"

	"tsdo/internal/api"
	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/netx"
	"tsdo/internal/sync"
)

// fakeNet points every discovered peer at one httptest server, so two real
// cores + engines + the real HTTP sync handlers can be exercised locally.
type fakeNet struct {
	peerHost string
	peerNode string
	hc       *http.Client
}

func (f *fakeNet) Peers(context.Context) ([]netx.Peer, error) {
	if f.peerHost == "" {
		return nil, nil
	}
	return []netx.Peer{{Node: f.peerNode, URL: f.peerHost}}, nil
}
func (f *fakeNet) HTTPClient() *http.Client { return f.hc }

func TestSyncBidirectional(t *testing.T) {
	// B serves the sync protocol but has no engine of its own; its ops are
	// created directly on the core.
	bCore, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bCore.SetNodeInfo(model.NodeInfo{
		Node: bCore.NodeID(), IPs: []string{"192.0.2.2"}, Hostname: "device-b",
		Account: "test@example.invalid", Platform: "windows", Username: "user-b",
	})
	bNet := &fakeNet{hc: &http.Client{Timeout: 5 * time.Second}}
	bEngine := sync.New(bCore, bNet, time.Second, nil)
	bAPI := api.New(bCore, bEngine, "test", nil)
	bSrv := httptest.NewServer(bAPI.SyncMux())
	defer bSrv.Close()

	// A runs a full engine pointed at B via the fake network.
	aCore, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	aCore.SetNodeInfo(model.NodeInfo{
		Node: aCore.NodeID(), IPs: []string{"192.0.2.1"}, Hostname: "device-a",
		Account: "test@example.invalid", Platform: "linux", Username: "device-b",
	})
	aNet := &fakeNet{peerHost: bSrv.URL, peerNode: bCore.NodeID(), hc: &http.Client{Timeout: 5 * time.Second}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	aEngine := sync.New(aCore, aNet, 50*time.Millisecond, nil)
	aEngine.Start(ctx)
	defer aEngine.Stop()

	id := core.NewEntityID()
	_, err = aCore.Mutate(model.KindTodoCreate, id, map[string]any{
		"title": "write e2e test", "done": false, "priority": 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "create A->B", func() bool {
		got := bCore.Store.GetTodo(id)
		return got != nil && got.Str("title") == "write e2e test"
	})

	// Origin metadata is persisted in the op log and replicated with the op.
	found := false
	for _, op := range bCore.Log.All()[aCore.NodeID()] {
		if op.Target != id {
			continue
		}
		found = true
		if op.Hostname != "device-a" || op.Account != "test@example.invalid" ||
			op.Platform != "linux" || op.Username != "device-b" || len(op.IPs) == 0 {
			t.Fatalf("origin metadata not replicated: %+v", op)
		}
	}
	if !found {
		t.Fatal("A's create op not found in B's log")
	}

	// A replication listener must not accept local group management or
	// result delivery, including with an otherwise valid local prefix.
	for _, action := range []string{"redeem", "recover", "join/cancel", "result/challenge", "result"} {
		for _, prefix := range []string{"", "/local/test"} {
			resp, err := http.Post(bSrv.URL+prefix+"/group/"+action, "application/json", nil)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Fatalf("peer accepted group route %s, status %d", action, resp.StatusCode)
			}
		}
	}
	// /nodes exposes the aggregated cross-machine identity view.
	for _, path := range []string{"/nodes", "/origins", "/group", "/todos", "/web/"} {
		resp, err := http.Get(bSrv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("peer route %s = %d", path, resp.StatusCode)
		}
	}
	local := httptest.NewServer(bAPI.LocalMux("test"))
	defer local.Close()
	resp, err := http.Get(local.URL + "/local/test/nodes")
	if err != nil {
		t.Fatal(err)
	}
	var view core.NodesView
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	hasOrigin := false
	for _, n := range view.Nodes {
		if n.Hostname == "device-a" && n.Account == "test@example.invalid" && n.Platform == "linux" {
			hasOrigin = true
		}
	}
	if !hasOrigin {
		t.Fatalf("/nodes missing remote origin: %+v", view.Nodes)
	}
	if view.Targets[id] != aCore.NodeID() {
		t.Fatalf("/nodes target origin = %q, want %q", view.Targets[id], aCore.NodeID())
	}

	// B's change reaches A through anti-entropy pull.
	if _, err := bCore.Mutate(model.KindTodoUpdate, id, map[string]any{"done": true}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "update B->A", func() bool {
		got := aCore.Store.GetTodo(id)
		return got != nil && got.Bool("done")
	})

	// Deletion is pushed immediately; restore arrives on the next pull.
	if _, err := aCore.Mutate(model.KindTodoDelete, id, nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "delete A->B", func() bool {
		return bCore.Store.GetTodo(id) == nil
	})
	if _, err := bCore.Mutate(model.KindTodoRestore, id, nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "restore B->A", func() bool {
		return aCore.Store.GetTodo(id) != nil
	})
}

func waitFor(t *testing.T, timeout time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
