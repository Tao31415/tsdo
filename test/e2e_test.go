package e2e_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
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
	hc       *http.Client
}

func (f *fakeNet) Mode() string                { return "fake" }
func (f *fakeNet) Start(context.Context) error { return nil }
func (f *fakeNet) Close() error                { return nil }
func (f *fakeNet) Status(context.Context) (netx.Status, error) {
	return netx.Status{BackendState: "Running"}, nil
}
func (f *fakeNet) Peers(context.Context) ([]netx.Peer, error) {
	if f.peerHost == "" {
		return nil, nil
	}
	return []netx.Peer{{Hostname: "tsdo-b", DNSName: f.peerHost, Online: true}}, nil
}
func (f *fakeNet) Dial(ctx context.Context, addr string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
}
func (f *fakeNet) Listen(string) (net.Listener, error) {
	return net.Listen("tcp", "127.0.0.1:0")
}
func (f *fakeNet) HTTPClient() *http.Client { return f.hc }
func (f *fakeNet) WhoIs(context.Context, string) (string, error) {
	return "", nil
}

func TestSyncBidirectional(t *testing.T) {
	// B serves the sync protocol but has no engine of its own; its ops are
	// created directly on the core.
	bCore, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bCore.SetNodeInfo(model.NodeInfo{
		Node: bCore.NodeID(), IPs: []string{"100.90.53.47"}, Hostname: "tao",
		Account: "Tao31415@github", Platform: "windows", Username: "zhout",
	})
	bNet := &fakeNet{hc: &http.Client{Timeout: 5 * time.Second}}
	bEngine := sync.New(bCore, bNet, 0, time.Second, nil)
	bSrv := httptest.NewServer(api.New(bCore, bEngine, "test", bNet).TailnetMux())
	defer bSrv.Close()

	u, err := url.Parse(bSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	// A runs a full engine pointed at B via the fake network.
	aCore, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	aCore.SetNodeInfo(model.NodeInfo{
		Node: aCore.NodeID(), IPs: []string{"100.79.227.73"}, Hostname: "ubuntu24",
		Account: "Tao31415@github", Platform: "linux", Username: "tao",
	})
	aNet := &fakeNet{peerHost: u.Hostname(), hc: &http.Client{Timeout: 5 * time.Second}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	aEngine := sync.New(aCore, aNet, port, 50*time.Millisecond, nil)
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
		if op.Hostname != "ubuntu24" || op.Account != "Tao31415@github" ||
			op.Platform != "linux" || op.Username != "tao" || len(op.IPs) == 0 {
			t.Fatalf("origin metadata not replicated: %+v", op)
		}
	}
	if !found {
		t.Fatal("A's create op not found in B's log")
	}

	// /nodes exposes the aggregated cross-machine identity view.
	resp, err := http.Get(bSrv.URL + "/nodes")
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
		if n.Hostname == "ubuntu24" && n.Account == "Tao31415@github" && n.Platform == "linux" {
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
