//go:build s30

package cmd

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"tailscale.com/envknob"

	"tsdo/internal/apiclient"
	"tsdo/internal/core"
	"tsdo/internal/discovery"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/testrelay"
)

// Compile with -tags s30. Nothing leaves loopback unless the operator
// explicitly selects a network and the SSH destination for the second host.
var (
	s30Mode   = flag.String("s30-mode", "loopback", "loopback, shared, host-only, separate (different subnets) or isolated (Wi-Fi AP)")
	s30Worker = flag.Bool("s30-worker", false, "private peer process")
)

type s30Run struct {
	Adapter, Window, Relay string
	Isolated, HostOnly     bool
	LoopbackPort           int
}

func s30Loopback(t *testing.T, port int) int {
	t.Helper()
	port, restore, err := discovery.S30Loopback(port)
	if err != nil {
		t.Fatal("cannot configure loopback multicast")
	}
	t.Cleanup(restore)
	return port
}

func s30Setup(t *testing.T, adapter string, local bool) {
	t.Helper()
	if !local && (envknob.Bool("TS_DEBUG_ALWAYS_USE_DERP") || envknob.Bool("TS_DEBUG_NEVER_DIRECT_UDP")) {
		t.Fatal("remove transport overrides on both test hosts")
	}
	old := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(old) })
	useTestAdapter(t, adapter, local)
}

func s30Watch(t *testing.T, id string) func(bool) {
	t.Helper()
	d := discovery.MDNS{Interface: os.Getenv("TSDO_MDNS_INTERFACE")}
	stop, err := d.ObserveS30(id)
	if err != nil {
		t.Fatal("cannot observe DNS-SD")
	}
	t.Cleanup(func() { stop() })
	return func(visible bool) {
		t.Helper()
		if got := stop(); got != (discovery.S30Trace{Live: visible, Withdrawn: visible}) {
			t.Fatalf("unexpected DNS-SD trace: live=%t withdrawn=%t malformed-or-late=%t", got.Live, got.Withdrawn, got.Unexpected)
		}
	}
}

// Each edit predates the first Tailcat listener. Only synthetic source
// metadata enters the two histories, including on physical machines.
func s30Replica(t *testing.T, relay, title string) *apiclient.Client {
	t.Helper()
	c, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8421)
	if _, err := c.CreateTodo("", title, "", 1, ""); err != nil {
		t.Fatal("cannot seed isolated history")
	}
	return c
}

type s30History struct {
	state   core.Snapshot
	origins map[string]model.OriginEntry
}

// Capture the original Inbox and its todo before either is shared. A
// rejected selection must preserve the operation history as well as the UI.
func s30Original(t *testing.T, c *apiclient.Client) s30History {
	t.Helper()
	s := snapshot(t, c)
	if len(s.Lists) != 1 || len(s.Todos) != 1 || len(s.Vector) != 1 || s.Vector[s.Node] != 2 {
		t.Fatal("unexpected independent history")
	}
	return s30History{s, continuousOrigins(t, c, s.Vector)}
}

func s30Open(t *testing.T, c *apiclient.Client) string {
	t.Helper()
	g, err := c.CreateGroup()
	if err != nil {
		t.Fatal("cannot create isolated group")
	}
	waitPeerListeners(t, c)
	v, err := c.OpenNearby(g)
	if err != nil || v.Nearby == nil {
		t.Fatal("cannot open nearby window")
	}
	return v.Nearby.ID
}

func s30Scan(t *testing.T, c *apiclient.Client, ids ...string) {
	t.Helper()
	got, err := c.BrowseNearby()
	slices.Sort(ids)
	if err != nil || !slices.Equal(got, ids) {
		t.Fatalf("browse failed=%t, expected %d test windows, got %d", err != nil, len(ids), len(got))
	}
}

// A timeout or an unreachable issuer does not prove that the undiscovered
// window was rejected locally. Check the API's exact, untranslated refusal.
func s30RejectedUnseen(c *apiclient.Client, id string) bool {
	body, err := json.Marshal(map[string]any{"id": id, "confirm": true})
	if err != nil {
		return false
	}
	resp, err := c.HC.Post(c.Base+"/group/nearby/apply", "application/json", bytes.NewReader(body))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	return err == nil && resp.StatusCode == http.StatusConflict && len(data) < 128 &&
		string(bytes.TrimSpace(data)) == group.ErrWindow.Error()
}

func s30Result(t *testing.T, c *apiclient.Client, role string, original s30History) string {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		g, s := nearbyState(t, c), snapshot(t, c)
		if g.State == group.Active && g.Role == role && g.Version == 2 && len(g.Members) == 2 &&
			g.Nearby == nil && !g.AckPending && g.PendingJoin == "" && len(s.Todos) == 2 && len(s.Vector) == 2 {
			titles := []string{s.Todos[0].Str("title"), s.Todos[1].Str("title")}
			slices.Sort(titles)
			if !slices.Equal(titles, []string{"A", "B"}) {
				t.Fatal("unexpected history")
			}
			if s.Node != original.state.Node || len(s.Lists) != 2 ||
				!slices.ContainsFunc(s.Lists, func(e *model.Entity) bool { return reflect.DeepEqual(e, original.state.Lists[0]) }) ||
				!slices.ContainsFunc(s.Todos, func(e *model.Entity) bool { return reflect.DeepEqual(e, original.state.Todos[0]) }) {
				t.Fatal("writer lost its original list or todo")
			}
			for _, member := range g.Members {
				if s.Vector[member.Node] != 2 {
					t.Fatal("unexpected operation count for a roster member")
				}
			}
			origins := continuousOrigins(t, c, s.Vector)
			for id, op := range original.origins {
				if !reflect.DeepEqual(origins[id], op) {
					t.Fatal("original operation history changed")
				}
			}
			return peerDigest(g.ID, g.Version, g.Members, s.Vector, s.Lists, s.Todos, origins)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("roster and histories did not converge")
	return ""
}

func TestS30(t *testing.T) {
	if *s30Worker {
		s30Peer(t)
		return
	}
	switch *s30Mode {
	case "loopback":
		t.Run("shared", func(t *testing.T) { s30Admin(t, true, false) })
		t.Run("isolated", func(t *testing.T) { s30Admin(t, true, true) })
	case "shared", "host-only", "separate", "isolated":
		// Separate subnets can exercise the same fallback without
		// providing any evidence about Wi-Fi AP multicast isolation.
		s30Admin(t, false, *s30Mode != "shared")
	default:
		t.Fatal("unknown S30 mode")
	}
}

func s30Admin(t *testing.T, local, isolated bool) {
	run := s30Run{Isolated: isolated, HostOnly: *s30Mode == "host-only", Adapter: os.Getenv("TSDO_S30_PEER_INTERFACE")}
	if local {
		loopbackDiscovery(t)
		run.LoopbackPort = s30Loopback(t, 0)
		run.Adapter = os.Getenv("TSDO_MDNS_INTERFACE")
		run.Relay = testrelay.New(t)
	} else if run.Adapter == "" {
		t.Fatal("set TSDO_S30_PEER_INTERFACE")
	}
	s30Setup(t, os.Getenv("TSDO_MDNS_INTERFACE"), local)
	if run.HostOnly {
		t.Cleanup(discovery.LimitS30ToHost())
	}
	peer := startTestPeer(t, "S30", local)
	a := s30Replica(t, run.Relay, "A")
	before := s30Original(t, a)
	run.Window = s30Open(t, a)
	watch := s30Watch(t, run.Window)
	s30Scan(t, a, run.Window)
	peer.send(t, run)
	control := peer.receive(t, "opening the other administrator")
	watchC := s30Watch(t, control)
	if isolated {
		s30Scan(t, a, run.Window)
	} else {
		s30Scan(t, a, run.Window, control)
	}
	peer.send(t, "compare")
	if peer.receive(t, "same-name selection") != "selected" {
		t.Fatal("other administrator was not selected")
	}
	g := nearbyState(t, a)
	if g.Nearby == nil || g.Nearby.ID != run.Window || g.Nearby.Request != "" || g.Version != 1 {
		t.Fatal("wrong administrator received request")
	}
	t.Log("both scans matched the expected windows, only the selected administrator received the first request")
	peer.send(t, "cancel")
	proof := peer.receive(t, "withdrawal and fresh browse")
	if proof == "wrong refusal" {
		t.Fatal("unobserved window did not return HTTP 409 nearby_closed")
	}
	s30Scan(t, a, run.Window)
	watchC(!isolated)
	g = nearbyState(t, a)
	if g.Nearby == nil || g.Nearby.ID != run.Window || g.Version != 1 || !reflect.DeepEqual(s30Original(t, a), before) {
		t.Fatal("window or history changed before approval")
	}
	if isolated {
		if proof != "empty" || g.Nearby.Request != "" {
			t.Fatal("isolated scan saw a window")
		}
		t.Log("two successful empty scans while the other window stayed live, unobserved selection rejected")
		inv, err := a.CreateInvitation()
		if err != nil {
			t.Fatal("could not issue private invitation")
		}
		if _, err = a.CancelNearby(*g.Nearby); err != nil {
			t.Fatal("could not cancel window")
		}
		// The invitation travels only via the child's private standard input.
		peer.send(t, inv.Token)
	} else {
		w := *g.Nearby
		if len(w.Code) != 8 || w.Request == "" || proof != peerDigest(w.ID, w.Request, w.Code) {
			t.Fatal("comparison did not match")
		}
		t.Log("the second comparison matched, no history before approval")
		if _, err := a.ApproveNearby(w, w.Code); err != nil {
			t.Fatal("approval failed")
		}
	}
	if peer.receive(t, "joining") != "admission" {
		t.Fatal("unexpected admission state")
	}
	remote := peer.receive(t, "synchronization and withdrawal")
	if s30Result(t, a, group.Admin, before) != remote {
		t.Fatal("different rosters, vectors or histories")
	}
	s30Scan(t, a)
	watch(true)
	t.Logf("S30 mode=%s isolated=%t, DNS-SD fields and withdrawal, version 2, two members, two sources, matching histories", *s30Mode, isolated)
}

// The worker owns the applicant B and a second, same-name administrator C.
// No API port is forwarded. Only the control dialogue uses the private pipe.
func s30Peer(t *testing.T) {
	p := testPeer{json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)}
	var run s30Run
	if p.in.Decode(&run) != nil {
		t.Fatal("missing peer configuration")
	}
	local := run.Relay != ""
	s30Setup(t, run.Adapter, local)
	if run.HostOnly {
		t.Cleanup(discovery.LimitS30ToHost())
	}
	if local {
		if run.LoopbackPort == 0 {
			t.Fatal("missing loopback multicast port")
		}
		if run.Isolated {
			if s30Loopback(t, 0) == run.LoopbackPort {
				t.Fatal("isolated loopback ports must differ")
			}
		} else {
			s30Loopback(t, run.LoopbackPort)
		}
	} else if run.LoopbackPort != 0 {
		t.Fatal("real networks must use standard multicast")
	}
	b, c := s30Replica(t, run.Relay, "B"), s30Replica(t, run.Relay, "C")
	left, right := s30Original(t, b), s30Original(t, c)
	other := s30Open(t, c)
	watchA, watchC := s30Watch(t, run.Window), s30Watch(t, other)
	p.send(t, other)
	if p.receive(t, "control check") != "compare" {
		t.Fatal("unexpected control state")
	}
	want := []string{other}
	if !run.Isolated {
		want = append(want, run.Window)
	}
	s30Scan(t, b, want...)
	bv, err := b.ApplyNearby(other)
	if err != nil || bv.Nearby == nil || len(bv.Nearby.Code) != 8 || !reflect.DeepEqual(nearbyState(t, c).Nearby, bv.Nearby) {
		t.Fatal("same-name comparison failed")
	}
	p.send(t, "selected")
	if p.receive(t, "cancellation") != "cancel" {
		t.Fatal("unexpected selection")
	}
	if _, err := c.CancelNearby(*bv.Nearby); err != nil {
		t.Fatal("cancellation failed")
	}
	if waitClosed(t, b).State != group.Independent || waitClosed(t, c).Version != 1 ||
		!reflect.DeepEqual(left, s30Original(t, b)) || !reflect.DeepEqual(right, s30Original(t, c)) {
		t.Fatal("cancellation changed membership or history")
	}
	if run.Isolated {
		s30Scan(t, b)
		s30Scan(t, b)
		if !s30RejectedUnseen(b, run.Window) {
			p.send(t, "wrong refusal")
			t.Fatal("missing local refusal of unobserved window")
		}
		if g := nearbyState(t, b); g.State != group.Independent || g.Nearby != nil || g.PendingJoin != "" || !reflect.DeepEqual(left, s30Original(t, b)) {
			t.Fatal("unobserved selection changed membership or history")
		}
		p.send(t, "empty")
		if _, err := b.JoinGroup(p.receive(t, "private invitation")); err != nil {
			t.Fatal("private fallback failed")
		}
	} else {
		s30Scan(t, b, run.Window)
		v, err := b.ApplyNearby(run.Window)
		if err != nil || v.Nearby == nil || len(v.Nearby.Code) != 8 || v.Nearby.Request == bv.Nearby.Request ||
			v.State != group.Independent || !reflect.DeepEqual(left, s30Original(t, b)) {
			t.Fatal("wrong target or history before approval")
		}
		w := v.Nearby
		p.send(t, peerDigest(w.ID, w.Request, w.Code))
	}
	if g := waitClosed(t, b); g.State != group.Active || g.Version != 2 {
		t.Fatal("admission did not finish")
	}
	p.send(t, "admission")
	result := s30Result(t, b, "member", left)
	if g := nearbyState(t, c); g.Nearby != nil || g.Version != 1 || len(g.Members) != 1 || !reflect.DeepEqual(right, s30Original(t, c)) {
		t.Fatal("unselected administrator changed")
	}
	s30Scan(t, b)
	watchA(!run.Isolated)
	watchC(true)
	p.send(t, result)
}

func TestS30WorkerLifecycle(t *testing.T) { testWorkerLifecycle(t, "S30") }

func TestS30UnseenRefusal(t *testing.T) {
	for _, tc := range []struct {
		status int
		reason error
		want   bool
	}{
		{http.StatusConflict, group.ErrWindow, true},
		{http.StatusConflict, group.ErrWindowBusy, false},
		{http.StatusServiceUnavailable, group.ErrInviteOffline, false},
		{http.StatusServiceUnavailable, group.ErrWindow, false},
		{http.StatusAccepted, group.ErrWindow, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct {
				ID      string
				Confirm bool
			}
			if r.Method != http.MethodPost || r.URL.Path != "/group/nearby/apply" ||
				json.NewDecoder(r.Body).Decode(&request) != nil || request.ID != "unseen" || !request.Confirm {
				t.Error("wrong selection request")
			}
			http.Error(w, tc.reason.Error(), tc.status)
		}))
		got := s30RejectedUnseen(apiclient.New(srv.URL), "unseen")
		srv.Close()
		if got != tc.want {
			t.Errorf("unexpected result for HTTP %d %s", tc.status, tc.reason)
		}
	}
}
