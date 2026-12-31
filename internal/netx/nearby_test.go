package netx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tailscale/tailcat"

	"tsdo/internal/api"
	"tsdo/internal/apiclient"
	"tsdo/internal/core"
	"tsdo/internal/discovery"
	"tsdo/internal/group"
	"tsdo/internal/netx"
	syncer "tsdo/internal/sync"
	"tsdo/internal/testrelay"
)

// Inspect the actual announced keys while an existing private group is
// active. Then lose the first private redemption reply, restart both
// replicas and recover the single registration with the original proof.
func TestTailcatNearbyIsolationAndRecovery(t *testing.T) {
	t.Run("ordinary", func(t *testing.T) { nearbyRecovery(t, false) })
	t.Run("replacement", func(t *testing.T) { nearbyRecovery(t, true) })
}

func nearbyLoopback(t *testing.T) discovery.MDNS {
	t.Helper()
	ifs, _ := net.Interfaces()
	var mdns discovery.MDNS
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 {
			mdns.Interface = i.Name
			break
		}
	}
	if mdns.Interface == "" {
		t.Skip("no loopback")
	}
	return mdns
}

// A client may time out while the transport is still preparing a window.
// Cancel at the moment the store reserves the window, before publication.
func TestTailcatNearbyCanceledOpen(t *testing.T) {
	mdns := nearbyLoopback(t)
	dir := t.TempDir()
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var armed atomic.Bool
	g := group.NewWithClock(dir, c.NodeID(), func() time.Time {
		if armed.Swap(false) {
			cancel()
		}
		return time.Now()
	})
	n := netx.NewTailcat(t.Context(), netx.TailcatConfig{StateDir: dir, Groups: g, DERPMapURL: testrelay.New(t), Discovery: mdns})
	defer n.Close()
	shown, err := g.Create()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.Pairing(ctx); err != nil {
		t.Fatal(err)
	}

	armed.Store(true)
	changed := func() {}
	err = n.OpenNearby(ctx, shown, nil, changed)
	if ctx.Err() == nil || err != group.ErrWindow || !reflect.DeepEqual(g.Status(), shown) {
		t.Fatal("canceled opening left a live nearby window")
	}
	// Reopening is allowed. Once the call succeeds its request can end
	// without taking down the daemon-owned window.
	retry, finish := context.WithCancel(t.Context())
	err = n.OpenNearby(retry, shown, nil, changed)
	finish()
	w := g.Status().Nearby
	if err != nil || w == nil {
		t.Fatal("could not reopen after cancellation", err)
	}
	scan, stop := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer stop()
	entries, err := mdns.Browse(scan)
	if err != nil || !slices.ContainsFunc(entries, func(e discovery.Entry) bool { return e.ID() == w.ID }) {
		t.Fatal("successful window disappeared when the request ended")
	}
	if err := g.CancelWindow(w.ID, ""); err != nil {
		t.Fatal(err)
	}
}

func nearbyRecovery(t *testing.T, replace bool) {
	t.Helper()
	mdns := nearbyLoopback(t)
	relay := testrelay.New(t)
	var lost atomic.Bool
	start := func(dir string) *replica {
		c, err := core.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		g := group.New(dir, c.NodeID())
		n := netx.NewTailcat(t.Context(), netx.TailcatConfig{StateDir: dir, Groups: g, DERPMapURL: relay, Discovery: mdns})
		t.Cleanup(func() { n.Close() })
		engine := syncer.New(c, n, time.Hour, nil)
		t.Cleanup(engine.Stop)
		h := api.New(c, engine, "test", g)
		h.SetPairing(n)
		private := h.PairingMux()
		n.Bind(h.SyncMux(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/nearby/redeem" && !lost.Swap(true) {
				rec := httptest.NewRecorder()
				private.ServeHTTP(rec, r)
				w.WriteHeader(rec.Code)
				return
			}
			private.ServeHTTP(w, r)
		}))
		local := httptest.NewServer(h.LocalMux("test"))
		t.Cleanup(local.Close)
		return &replica{Client: apiclient.New(local.URL + "/local/test"), dir: dir, closeLocal: local.Close,
			core: c, groups: g, server: h, net: n, engine: engine}
	}
	a, b, c := start(t.TempDir()), start(t.TempDir()), start(t.TempDir())
	inv := pair(t, a, c)
	var target string
	if replace {
		initial, err := a.CreateInvitation()
		if err != nil {
			t.Fatal(err)
		}
		old, err := b.JoinGroup(initial.Token)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.LeaveGroup(old); err != nil {
			t.Fatal(err)
		}
		target = old.MemberID
	}
	before := a.groups.Status()
	if _, err := a.CreateTodo("", "private", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	av, err := a.OpenNearby(a.groups.Status())
	if err != nil {
		t.Fatal(err)
	}
	w := av.Nearby
	ids, err := b.BrowseNearby()
	if err != nil || !slices.Contains(ids, w.ID) {
		t.Fatal("window missing", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	entries, err := mdns.Browse(ctx)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(entries, func(e discovery.Entry) bool { return e.ID() == w.ID })
	if i < 0 {
		t.Fatal("missing live announcement")
	}
	issuer, err := a.net.Pairing(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	private := c.groups.Network().Peers[0].Info
	for _, addr := range []string{strings.TrimPrefix(issuer, "tailcat:"), private.SyncAddr, private.VerifyAddr} {
		server, err := tailcat.ParseAddr(tailcat.Addr(addr))
		if err != nil || server.ServerPublic.Raw32() == entries[i].Server || server.ServerDiscoPublic.Raw32() == entries[i].Disco {
			t.Fatal("broadcast a persistent service identity")
		}
	}
	pub, _, stop, err := b.net.NearbyClient(t.Context(), w.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, route := range []string{"GET /", "GET /web/", "GET /todos", "GET /group", "GET /nodes", "GET /origins", "GET /events", "GET /health", "GET /sync/status", "POST /group/transfer", "POST /group/replace", "POST /group/approve-replacement", "POST /group/remove", "POST /group/leave", "POST /group/pause", "POST /group/approve", "POST /group/nearby/open", "POST /group/invite", "POST /group/redeem", "POST /group/result", "POST /group/result/challenge", "POST /nearby/redeem", "POST /verify", "POST /verify/challenge", "POST /sync/push", "POST /sync/pull", "POST /sync/range", "POST /shutdown"} {
		request(t, pub, "http://window", route, nil, 404)
		request(t, pub, "http://window", strings.Replace(route, " /", " /local/test/", 1), nil, 404)
	}
	v, err := b.ApplyNearby(w.ID)
	if err != nil {
		t.Fatal(err)
	}
	shown := *v.Nearby
	if _, err := c.ApproveNearby(shown, shown.Code); err == nil {
		t.Fatal("member approved")
	}
	if a.groups.Status().Version != before.Version || len(b.core.Vector()) != 0 || b.net.Ready() {
		t.Fatal("admitted prematurely")
	}
	q := map[string]any{"id": w.ID, "request": shown.Request, "digest": strings.Repeat("0", 64), "cancel": false}
	request(t, pub, "http://window", "POST /nearby/check", q, 409)
	for _, cl := range []*replica{a, b} {
		data, _ := json.Marshal(cl.groups.Status())
		for _, secret := range []string{private.VerifyAddr, private.SyncAddr, issuer, inv.Token} {
			if bytes.Contains(data, []byte(secret)) {
				t.Fatal("secret in public status")
			}
		}
	}
	if replace {
		_, err = a.ApproveReplacement(shown, shown.Code, target)
	} else {
		_, err = a.ApproveNearby(shown, shown.Code)
	}
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "nearby redemption interrupted", func() bool {
		return lost.Load() && a.groups.Status().Version == before.Version+1 && b.groups.Status().PendingJoin != ""
	})
	if a.groups.Status().Nearby != nil || b.groups.Status().State != group.Independent || len(b.core.Vector()) != 0 {
		t.Fatal("lost reply granted access")
	}
	a.net.Close()
	b.net.Close()
	a, b = start(a.dir), start(b.dir)
	if a.groups.Status().Nearby != nil || b.groups.Status().Nearby != nil {
		t.Fatal("restarted with active window")
	}
	// Production starts the engine at boot. This fixture deliberately
	// has no background workers until now, so bring up the issuer first.
	a.engine.Start(t.Context())
	waitFor(t, "restarted administrator", func() bool { return a.net.Ready() })
	got, err := b.RecoverJoin()
	if err != nil || got.Version != before.Version+1 || got.AckPending || a.groups.Status().Version != got.Version ||
		len(got.Members) != 3 || got.MemberID == target || got.Members[2].ID != got.MemberID {
		t.Fatal("recovery did not restore original receipt", err)
	}
	b.engine.Start(t.Context())
	waitFor(t, "authorized sync after recovery", func() bool { return len(b.core.Snapshot().Todos) == 1 })
}
