package netx_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tailscale/tailcat"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"

	"tsdo/internal/api"
	"tsdo/internal/apiclient"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/netx"
	syncer "tsdo/internal/sync"
	"tsdo/internal/testrelay"
)

type replica struct {
	*apiclient.Client
	dir        string
	closeLocal func()
	core       *core.Core
	groups     *group.Store
	server     *api.API
	net        *netx.TailcatNet
	engine     *syncer.Engine
}

// Use real APIs and real listeners. Start the periodic loop explicitly
// where needed so it cannot mask a prohibited write or repair a test gap.
func newReplica(t *testing.T, relay string, wrap ...func(http.Handler) http.Handler) *replica {
	t.Helper()
	return newReplicaAt(t, t.TempDir(), relay, wrap...)
}

func newReplicaAt(t *testing.T, dir, relay string, wrap ...func(http.Handler) http.Handler) *replica {
	t.Helper()
	return newReplicaWithClock(t, dir, relay, time.Now, wrap...)
}

func newReplicaWithClock(t *testing.T, dir, relay string, now func() time.Time, wrap ...func(http.Handler) http.Handler) *replica {
	t.Helper()
	r := &replica{dir: dir}
	c, err := core.Open(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	r.core = c
	r.groups = group.NewWithClock(r.dir, c.NodeID(), now)
	localInfo := func() model.NodeInfo {
		return model.NodeInfo{Hostname: "test-device", Username: "sample-user", Platform: "linux", IPs: []string{"192.168.1.3"}}
	}
	r.net = netx.NewTailcat(t.Context(), netx.TailcatConfig{StateDir: r.dir, Groups: r.groups, DERPMapURL: relay, LocalInfo: localInfo, OnInfo: c.SetNodeInfo})
	t.Cleanup(func() { r.net.Close() })
	r.engine = syncer.New(c, r.net, time.Hour, nil)
	t.Cleanup(r.engine.Stop)
	server := api.New(c, r.engine, "test", r.groups)
	r.server = server
	server.SetPairing(r.net)
	syncMux, pairMux := server.SyncMux(), server.PairingMux()
	if len(wrap) > 0 {
		syncMux = wrap[0](syncMux)
	}
	if len(wrap) > 1 {
		pairMux = wrap[1](pairMux)
	}
	r.net.Bind(syncMux, pairMux)
	local := httptest.NewServer(server.LocalMux("test"))
	t.Cleanup(local.Close)
	r.closeLocal = local.Close
	r.Client = apiclient.New(local.URL + "/local/test")
	return r
}

func pair(t *testing.T, a, b *replica) group.Invitation {
	t.Helper()
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if v, err := b.JoinGroup(inv.Token); err != nil || v.AckPending || v.Version != 2 {
		t.Fatal("pairing failed", err)
	}
	return inv
}

func TestPairAfterRelayMapPortReuse(t *testing.T) {
	// Give consecutive fixtures the same map server address without
	// relying on the OS to recycle a particular ephemeral port.
	var active atomic.Value
	alias := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, active.Load().(string), http.StatusFound)
	}))
	defer alias.Close()
	next := func(t *testing.T) string {
		t.Helper()
		addr := testrelay.New(t)
		active.Store(addr)
		u, err := url.Parse(addr)
		if err != nil {
			t.Fatal(err)
		}
		return alias.URL + u.RequestURI()
	}
	t.Run("prime", func(t *testing.T) {
		if _, err := tailcat.FetchDERPMap(t.Context(), tailcat.ExpandForServer, tailcat.DERPMapURL(next(t))); err != nil {
			t.Fatal(err)
		}
	})
	// The first relay has shut down. Pairing must use the new one.
	relay := next(t)
	pair(t, newReplica(t, relay), newReplica(t, relay))
}

func tunnelClient(t *testing.T, addr string, port uint16, k key.NodePrivate) *http.Client {
	t.Helper()
	c := &tailcat.Client{Server: tailcat.Addr(addr), Key: k, Logf: logger.Discard}
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		return c.DialTCPPort(ctx, port)
	}}
	t.Cleanup(func() { tr.CloseIdleConnections(); c.Close() })
	return &http.Client{Transport: tr, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func request(t *testing.T, c *http.Client, base, route string, body any, want int) []byte {
	t.Helper()
	method, path, _ := strings.Cut(route, " ")
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(t.Context(), method, base+path, bytes.NewReader(b))
	if err != nil {
		t.Fatal("invalid request")
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("%s did not respond", route)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("%s status %d, want %d", route, resp.StatusCode, want)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		t.Fatal("response interrupted")
	}
	return data
}

func TestTailcatEntranceIsolation(t *testing.T) {
	relay := testrelay.New(t)
	a, b := newReplica(t, relay), newReplica(t, relay)
	if _, err := a.CreateTodo("", "private", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	inv := pair(t, a, b)
	peers, err := b.net.Peers(t.Context())
	roster := b.groups.Network()
	if err != nil || len(peers) != 1 || len(roster.Peers) != 1 {
		t.Fatal("no roster destination")
	}
	target := roster.Peers[0]
	issuer, err := a.net.Pairing(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	pairClient, closePair := b.net.PairClient(strings.TrimPrefix(issuer, "tailcat:"))
	defer closePair()
	verifyKey := key.NewNode()
	verify := tunnelClient(t, target.Info.VerifyAddr, target.Info.Port, verifyKey)
	unknown := tunnelClient(t, target.Info.SyncAddr, target.Info.Port, key.NewNode())
	// An unregistered client with the verification address may ask for
	// a challenge. A presentation naming a different WireGuard key fails.
	nonce := string(request(t, verify, "http://verify", "POST /verify/challenge", nil, 200))
	p, err := b.groups.Present(target.MemberID, key.NewNode().Public().UntypedHexString(), key.NewNode().Public().UntypedHexString(), nonce)
	if err != nil {
		t.Fatal(err)
	}
	request(t, verify, "http://verify", "POST /verify", p, 403)
	for _, field := range []string{"challenge", "group", "version", "issuer", "signature", "sender", "destination", "endpoint"} {
		nonce = string(request(t, verify, "http://verify", "POST /verify/challenge", nil, 200))
		p, err = b.groups.Present(target.MemberID, verifyKey.Public().UntypedHexString(), key.NewNode().Public().UntypedHexString(), nonce)
		if err != nil {
			t.Fatal(err)
		}
		switch field {
		case "challenge":
			p.Challenge = "invalid"
		case "group":
			p.Roster.ID = "another"
		case "version":
			p.Roster.Version++
		case "issuer":
			p.Roster.Admin = p.From
		case "signature":
			p.Signature[0] ^= 1
		case "sender":
			p.From = p.To
		case "destination":
			p.To = p.From
		case "endpoint":
			p.Sync[p.From] = target.Info
		}
		request(t, verify, "http://verify", "POST /verify", p, 403)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://unknown/sync/pull", strings.NewReader("{}"))
	if resp, err := unknown.Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("unknown client was admitted to the sync service")
	}
	localOnly := []string{"POST /group/migration/open", "POST /group/migration/apply", "POST /group/migration/approve", "POST /group/migration/confirm", "POST /group/migration/cancel", "POST /group/rebuild", "POST /group/transfer", "POST /group/replace", "POST /group/approve-replacement", "POST /group/remove", "POST /group/leave", "POST /group/pause", "POST /group/nearby/browse", "POST /group/nearby/open", "POST /group/nearby/apply", "POST /group/nearby/cancel", "GET /", "GET /web/", "GET /web/app.js", "GET /events", "GET /health", "GET /nodes", "GET /origins", "GET /sync/status", "POST /sync/now", "GET /local/instance", "GET /todos", "POST /todos", "PATCH /todos/id", "DELETE /todos/id", "POST /todos/id/restore", "GET /lists", "POST /lists", "PATCH /lists/id", "DELETE /lists/id", "GET /group", "POST /group/create", "POST /group/invite", "POST /group/invite/cancel", "POST /group/join", "POST /group/join/cancel", "POST /group/recover", "POST /group/end", "POST /group/approve", "POST /shutdown"}
	syncOnly := []string{"POST /sync/pull", "POST /sync/push", "POST /sync/range"}
	callbacks := []string{"POST /migration/redeem", "POST /nearby/redeem", "POST /group/redeem", "POST /group/result", "POST /group/result/challenge"}
	verification := []string{"POST /verify/challenge", "POST /verify"}
	authorized, base := b.net.HTTPClient(), peers[0].URL
	for _, entry := range []struct {
		name   string
		client *http.Client
		base   string
		denied []string
	}{
		{"pair", pairClient, "http://pairing", append(syncOnly, verification...)},
		{"verify", verify, "http://verify", append(syncOnly, callbacks...)},
		{"sync", authorized, base, append(callbacks, verification...)},
	} {
		t.Run(entry.name, func(t *testing.T) {
			for _, route := range append(append(entry.denied, localOnly...), "POST /nearby/request", "POST /nearby/check", "POST /migration/apply", "POST /migration/grant") {
				request(t, entry.client, entry.base, route, map[string]string{"title": "prohibited"}, 404)
				request(t, entry.client, entry.base, strings.Replace(route, " /", " /local/test/", 1), nil, 404)
			}
		})
	}
	for _, route := range append(syncOnly, callbacks...) {
		request(t, a.HC, a.Base, route, nil, 405)
	}
	if len(a.core.Snapshot().Todos) != 1 || len(b.core.Snapshot().Todos) != 0 || len(a.groups.Status().Members) != 2 {
		t.Fatal("denied request changed state")
	}
	for _, route := range syncOnly[:2] {
		request(t, authorized, base, route, map[string]string{"node": a.core.NodeID()}, 403)
	}
	var pulled syncer.PullResponse
	if json.Unmarshal(request(t, authorized, base, syncOnly[0], syncer.PullRequest{Node: b.core.NodeID()}, 200), &pulled) != nil || len(pulled.Ops) != 2 {
		t.Fatal("missing authorized pull")
	}
	var ranged syncer.RangeResponse
	if json.Unmarshal(request(t, authorized, base, syncOnly[2], syncer.RangeRequest{Node: a.core.NodeID(), From: 1, To: 2}, 200), &ranged) != nil || !reflect.DeepEqual(ranged.Ops, pulled.Ops) {
		t.Fatal("range mismatch")
	}
	request(t, authorized, base, syncOnly[1], syncer.PushRequest{Node: b.core.NodeID(), Ops: pulled.Ops}, 200)
	if !reflect.DeepEqual(a.core.Vector(), pulled.Vector) {
		t.Fatal("duplicate push changed history")
	}
	// Removing a local proof must close the authorization gate even for an
	// existing connection and a previously successful challenge.
	proof := filepath.Join(a.dir, "group", "replica.key")
	if err := os.Rename(proof, proof+".held"); err != nil {
		t.Fatal(err)
	}
	request(t, authorized, base, syncOnly[0], nil, 403)
	if _, err := a.CreateTodo("", "local only", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(proof+".held", proof); err != nil {
		t.Fatal(err)
	}
	request(t, authorized, base, syncOnly[0], syncer.PullRequest{Node: b.core.NodeID()}, 200)
	raw, _ := base64.RawURLEncoding.DecodeString(inv.Token)
	for _, item := range []string{target.Info.SyncAddr, target.Info.VerifyAddr} {
		if bytes.Contains(raw, []byte(item)) {
			t.Fatal("invitation disclosed a group service")
		}
	}
	for _, r := range []*replica{a, b} {
		for _, route := range []string{"GET /group", "GET /health", "GET /nodes", "GET /origins", "GET /todos", "GET /sync/status"} {
			data := request(t, r.HC, r.Base, route, nil, 200)
			for _, secret := range []string{inv.Token, issuer, target.Info.SyncAddr, target.Info.VerifyAddr} {
				if bytes.Contains(data, []byte(secret)) {
					t.Fatal("secret in public response")
				}
			}
		}
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timeout", what)
}

func TestTailcatImmediateGapRepair(t *testing.T) {
	relay := testrelay.New(t)
	var drop, unexpectedRange atomic.Bool
	var missed atomic.Bool
	a := newReplica(t, relay)
	b := newReplica(t, relay, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/sync/range" {
				unexpectedRange.Store(true)
			}
			if r.URL.Path == "/sync/push" && drop.Swap(false) {
				missed.Store(true)
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	if _, err := a.CreateList("Inbox"); err != nil {
		t.Fatal(err)
	}
	pair(t, a, b)
	// Only A starts a loop, with an hour between automatic pulls. Drain its
	// initial kick before dropping a single operation in flight.
	a.engine.Start(t.Context())
	waitFor(t, "authorized peer", func() bool {
		st, _ := a.GetSyncStatus()
		return len(st.Peers) == 1 && st.Peers[0].Online
	})
	drop.Store(true)
	if _, err := a.CreateTodo("", "missing", "", 2, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "dropped push", func() bool { return missed.Load() })
	if len(b.core.Snapshot().Todos) != 0 {
		t.Fatal("first write reached receiver")
	}
	if _, err := a.CreateTodo("", "out of order", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "sender log repair", func() bool { return len(b.core.Snapshot().Todos) == 2 })
	if unexpectedRange.Load() || !reflect.DeepEqual(a.core.Vector(), b.core.Vector()) {
		t.Fatal("missing local retry")
	}
	// Repeat the second op. No reapplication and no gap may remain.
	peers, err := a.net.Peers(t.Context())
	if err != nil || len(peers) != 1 {
		t.Fatal("no authorized peer")
	}
	ops := a.core.Log.Range(a.core.NodeID(), 3, 3, 1)
	var res syncer.PushResponse
	wire := request(t, a.net.HTTPClient(), peers[0].URL, "POST /sync/push", syncer.PushRequest{Node: a.core.NodeID(), Ops: ops}, 200)
	if len(ops) != 1 || json.Unmarshal(wire, &res) != nil || res.Applied != 0 || len(res.Gaps) != 0 || !reflect.DeepEqual(a.core.Vector(), b.core.Vector()) {
		t.Fatal("duplicate changed history")
	}
}

// A signed delivery receipt is a snapshot, not a sync authorization. Keep
// B's response pending while A approves another device. B must advance
// through verification before A's sync service can return any operations.
func TestTailcatRecoveryRequiresCurrentRoster(t *testing.T) {
	relay := testrelay.New(t)
	var lost atomic.Bool
	a := newReplica(t, relay, func(h http.Handler) http.Handler { return h }, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/group/redeem" && lost.CompareAndSwap(false, true) {
				reply := httptest.NewRecorder()
				h.ServeHTTP(reply, r)
				w.WriteHeader(reply.Code)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	b, c := newReplica(t, relay), newReplica(t, relay)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateTodo("", "admin", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	original, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.JoinGroup(original.Token); err == nil || b.groups.Status().PendingJoin == "" || b.net.Ready() {
		t.Fatal("lost response granted access")
	}
	another, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.JoinGroup(another.Token); err != nil {
		t.Fatal(err)
	}
	if v, err := b.RecoverJoin(); err != nil || v.Version != 2 || v.AckPending {
		t.Fatal("failed to recover historical receipt", err)
	}
	if a.groups.Status().Version != 3 || len(b.core.Snapshot().Todos) != 0 {
		t.Fatal("recovery changed roster or shared history")
	}
	peers, err := b.net.Peers(t.Context())
	if err != nil || len(peers) != 1 {
		t.Fatal("expected original signed destination")
	}
	wire := request(t, b.net.HTTPClient(), peers[0].URL, "POST /sync/pull", syncer.PullRequest{Node: b.core.NodeID()}, 200)
	var got syncer.PullResponse
	if json.Unmarshal(wire, &got) != nil || len(got.Ops) != 2 || b.groups.Status().Version != 3 || a.groups.Status().Version != 3 {
		t.Fatal("sync did not require the newer signed roster")
	}
	// Signed endpoint commitments outlive both receipts. Changing only the
	// local directory must invalidate admission, including cached clients.
	file := filepath.Join(a.dir, "group.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	bi := b.groups.Network().Peers[0].Info
	if !bytes.Contains(raw, []byte(bi.SyncAddr)) {
		t.Fatal("missing service address")
	}
	bad := bytes.ReplaceAll(raw, []byte(bi.SyncAddr), []byte(bi.VerifyAddr))
	if err = os.WriteFile(file, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if a.groups.Status().State != group.Unavailable {
		t.Fatal("tampered directory remained active")
	}
	request(t, b.net.HTTPClient(), peers[0].URL, "POST /sync/pull", syncer.PullRequest{Node: b.core.NodeID()}, 403)
}

func TestTailcatPeriodicPull(t *testing.T) {
	relay := testrelay.New(t)
	a, b := newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	// B serves the protocol, but has no outbound worker. The only way for A
	// to learn a later B operation is a real periodic pull.
	engine := syncer.New(a.core, a.net, 250*time.Millisecond, nil)
	engine.Start(t.Context())
	defer engine.Stop()
	waitFor(t, "initial cycle", func() bool {
		st := engine.Status()
		return len(st.Peers) == 1 && st.Peers[0].Online
	})
	if _, err := b.CreateTodo("", "periodic", "", 2, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "periodic pull", func() bool { return len(a.core.Snapshot().Todos) == 1 })
	if !reflect.DeepEqual(a.core.Vector(), b.core.Vector()) {
		t.Fatal("periodic pull did not converge")
	}
}
