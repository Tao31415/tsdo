//go:build s30

package cmd

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"net"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/discovery"
	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

// Compile with -tags s30. Nothing leaves loopback unless the operator
// explicitly selects a network and the SSH destination for the second host.
var (
	s30Mode   = flag.String("s30-mode", "loopback", "loopback, shared, host-only or isolated")
	s30Worker = flag.Bool("s30-worker", false, "private peer process")
)

type s30Run struct {
	Adapter, Window, Relay string
	Isolated, HostOnly     bool
}

func s30Setup(t *testing.T, adapter string, local bool) {
	t.Helper()
	old := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(old) })
	n, err := net.InterfaceByName(adapter)
	if err != nil || n.Flags&net.FlagUp == 0 || (n.Flags&net.FlagLoopback != 0) != local ||
		!local && n.Flags&net.FlagMulticast == 0 {
		t.Fatal("choose an active multicast adapter of the requested kind")
	}
	t.Setenv("TSDO_MDNS_INTERFACE", adapter)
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

func s30Result(t *testing.T, c *apiclient.Client, role string) string {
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
			return peerDigest(g.ID, g.Version, g.Members, s.Vector, s.Lists, s.Todos)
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
	case "shared", "host-only", "isolated":
		s30Admin(t, false, *s30Mode != "shared")
	default:
		t.Fatal("unknown S30 mode")
	}
}

func s30Admin(t *testing.T, local, isolated bool) {
	run := s30Run{Isolated: isolated, HostOnly: *s30Mode == "host-only", Adapter: os.Getenv("TSDO_S30_PEER_INTERFACE")}
	if local {
		loopbackDiscovery(t)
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
	before := snapshot(t, a)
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
	s30Scan(t, a, run.Window)
	watchC(!isolated)
	g = nearbyState(t, a)
	if g.Nearby == nil || g.Nearby.ID != run.Window || g.Version != 1 || !reflect.DeepEqual(snapshot(t, a), before) {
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
	if s30Result(t, a, group.Admin) != remote {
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
	if local && run.Isolated && discovery.SeparateS30Loopback() != nil {
		t.Fatal("cannot separate loopback multicast")
	}
	b, c := s30Replica(t, run.Relay, "B"), s30Replica(t, run.Relay, "C")
	left, right := snapshot(t, b), snapshot(t, c)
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
		!reflect.DeepEqual(left, snapshot(t, b)) || !reflect.DeepEqual(right, snapshot(t, c)) {
		t.Fatal("cancellation changed membership or history")
	}
	if run.Isolated {
		s30Scan(t, b)
		s30Scan(t, b)
		if _, err := b.ApplyNearby(run.Window); err == nil || nearbyState(t, b).State != group.Independent || !reflect.DeepEqual(left, snapshot(t, b)) {
			t.Fatal("unobserved window accepted")
		}
		p.send(t, "empty")
		if _, err := b.JoinGroup(p.receive(t, "private invitation")); err != nil {
			t.Fatal("private fallback failed")
		}
	} else {
		s30Scan(t, b, run.Window)
		v, err := b.ApplyNearby(run.Window)
		if err != nil || v.Nearby == nil || len(v.Nearby.Code) != 8 || v.Nearby.Request == bv.Nearby.Request ||
			v.State != group.Independent || !reflect.DeepEqual(left, snapshot(t, b)) {
			t.Fatal("wrong target or history before approval")
		}
		w := v.Nearby
		p.send(t, peerDigest(w.ID, w.Request, w.Code))
	}
	if g := waitClosed(t, b); g.State != group.Active || g.Version != 2 {
		t.Fatal("admission did not finish")
	}
	p.send(t, "admission")
	result := s30Result(t, b, "member")
	if g := nearbyState(t, c); g.Nearby != nil || g.Version != 1 || len(g.Members) != 1 || !reflect.DeepEqual(right, snapshot(t, c)) {
		t.Fatal("unselected administrator changed")
	}
	s30Scan(t, b)
	watchA(!run.Isolated)
	watchC(true)
	p.send(t, result)
}
