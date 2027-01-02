//go:build s39

package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"tailscale.com/envknob"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/netx"
	"tsdo/internal/testrelay"
)

var (
	s39Mode   = flag.String("s39-mode", "loopback", "loopback, loopback-direct, loopback-relay, outage, direct, relay, direct-relay or relay-direct")
	s39Worker = flag.Bool("s39-worker", false, "private reconnect peer")
)

type s39Run struct {
	Mode, Relay, Adapter string
}

func (run s39Run) local() bool {
	return run.Mode == "loopback" || run.Mode == "loopback-direct" || run.Mode == "loopback-relay"
}

// The local relay profile disables UDP in both test processes at startup.
// A debug setting must never substitute for a physical network condition.
func (run s39Run) transportOK(forceDERP, noDirect bool) bool {
	switch run.Mode {
	case "loopback":
		return true
	case "loopback-relay":
		return forceDERP
	default:
		return !forceDERP && !noDirect
	}
}

func (run s39Run) valid() bool {
	if run.local() {
		u, err := url.Parse(run.Relay)
		return err == nil && u.Scheme == "http" && u.User == nil && u.Hostname() == "127.0.0.1" &&
			u.Port() != "" && strings.HasPrefix(u.Path, "/derp/") && run.Adapter == ""
	}
	switch run.Mode {
	case "outage":
		return run.Relay == "" && run.Adapter != ""
	case "direct", "relay", "direct-relay", "relay-direct":
		return run.Relay == "" && run.Adapter == ""
	}
	return false
}

type s39Replica struct {
	*apiclient.Client
	network                       *netx.TailcatNet
	stop                          func()
	dir, name, relay              string
	node, member, other, revision string
	list, item                    *model.Entity
	extra                         []*model.Entity
	history                       map[string]model.OriginEntry
	peer                          testPeer
}

// The real background service owns the directory. The factory captures
// that exact transport and keeps physical endpoint candidates out of ops.
func (r *s39Replica) start(t *testing.T) {
	t.Helper()
	ready := make(chan *netx.TailcatNet, 1)
	local := func() model.NodeInfo { return model.NodeInfo{Hostname: "test-device", Platform: "test"} }
	r.Client, _, r.stop = startReplicaWithNetwork(t, r.dir, r.relay, time.Second, 8421, local,
		func(ctx context.Context, cfg netx.TailcatConfig) *netx.TailcatNet {
			stamp := cfg.OnInfo
			cfg.OnInfo = func(model.NodeInfo) { stamp(local()) }
			n := netx.NewTailcat(ctx, cfg)
			ready <- n
			return n
		})
	r.network = <-ready
}

// Both sides must finish checking a stage before either starts the next.
// Never include peer messages, snapshots or network errors in test output.
func (r *s39Replica) agree(t *testing.T, stage string, values ...any) {
	t.Helper()
	want := peerDigest(stage, values)
	r.peer.send(t, want)
	if r.peer.receive(t, stage) != want {
		t.Fatalf("peer results differ at %s", stage)
	}
}

func (r *s39Replica) pair(t *testing.T) {
	t.Helper()
	r.start(t)
	var err error
	r.list, err = r.CreateList(r.name)
	if err != nil {
		t.Fatal("could not create synthetic list")
	}
	r.item, err = r.CreateTodo(r.list.ID, r.name, "", 1, "")
	if err != nil {
		t.Fatal("could not seed history")
	}
	s := snapshot(t, r.Client)
	r.node = s.Node
	r.history = continuousOrigins(t, r.Client, s.Vector)
	r.agree(t, "independent histories")
	if r.name == "A" {
		if _, err := r.CreateGroup(); err != nil {
			t.Fatal("could not create group")
		}
		inv, err := r.CreateInvitation()
		if err != nil {
			t.Fatal("could not issue invitation")
		}
		r.peer.send(t, inv.Token)
	} else {
		if _, err := r.JoinGroup(r.peer.receive(t, "pairing")); err != nil {
			t.Fatal("initial join failed")
		}
	}
	r.converged(t, "initial merge")
}

// Both writers own a different list. Check the writer's returned entities,
// not just equality between two potentially incomplete copies.
func (r *s39Replica) edit(t *testing.T, stage string) {
	t.Helper()
	var err error
	r.item, err = r.PatchTodo(r.item.ID, map[string]any{"title": r.name + " changed " + stage})
	if err != nil {
		t.Fatal("could not edit original todo")
	}
	added, err := r.CreateTodo(r.list.ID, r.name+" new "+stage, "", 2, "")
	if err != nil {
		t.Fatal("could not add todo")
	}
	r.extra = append(r.extra, added)
	for _, e := range []*model.Entity{r.item, added} {
		page, err := r.GetOrigins(e.ID, "")
		if err != nil || len(page.Entries) == 0 || page.Entries[0].Node != r.node {
			t.Fatal("writer lost its operation history")
		}
		op := page.Entries[0]
		r.history[op.ID] = op
	}
}

func (r *s39Replica) checkRoster(t *testing.T) group.Status {
	t.Helper()
	g, err := r.GetGroup()
	n := r.network.SyncGroup().Network()
	if err != nil || g.State != group.Active || g.Version != 2 || len(g.Members) != 2 ||
		g.CanInvite() != (r.name == "A") || g.CanLeave() != (r.name == "B") ||
		g.Nearby != nil || g.PendingJoin != "" || g.AckPending ||
		n.Revision == "" || n.Self != g.MemberID || len(n.Peers) != 1 || len(n.Paused) != 0 {
		t.Fatal("unexpected membership, role or pending pairing")
	}
	if r.member == "" {
		r.member, r.other, r.revision = g.MemberID, n.Peers[0].MemberID, n.Revision
	}
	if g.MemberID != r.member || n.Peers[0].MemberID != r.other || n.Revision != r.revision {
		t.Fatal("original identities or signed roster changed")
	}
	return g
}

func (r *s39Replica) checkHistory(t *testing.T, offline bool) {
	t.Helper()
	s := snapshot(t, r.Client)
	want := uint64(2 + 2*len(r.extra))
	delta := 0
	if offline {
		delta = 1
	}
	if s.Node != r.node || len(s.Vector) != 2 || s.Vector[r.node] != want || len(s.Lists) != 2 || len(s.Todos) != 2+2*len(r.extra)-delta {
		t.Fatal("unexpected replica, vector or content size")
	}
	for node, seq := range s.Vector {
		expected := want
		if node != r.node && offline {
			expected -= 2
		}
		if seq != expected {
			t.Fatal("operation sequence incomplete or leaked during outage")
		}
	}
	for _, original := range append([]*model.Entity{r.list, r.item}, r.extra...) {
		entities := s.Todos
		if original == r.list {
			entities = s.Lists
		}
		if !slices.ContainsFunc(entities, func(e *model.Entity) bool { return reflect.DeepEqual(e, original) }) {
			t.Fatal("writer content lost or altered")
		}
	}
	got := continuousOrigins(t, r.Client, s.Vector)
	for _, op := range got {
		if op.Hostname != "test-device" || op.Platform != "test" || op.Username != "" || op.Account != "" ||
			op.SyncIP != "" || op.VerifyIP != "" || len(op.IPs)+len(op.Candidates) != 0 {
			t.Fatal("non-synthetic origin metadata")
		}
	}
	for id, op := range r.history {
		if !reflect.DeepEqual(got[id], op) {
			t.Fatal("original operation was lost or altered")
		}
	}
	r.history = got
	g := r.checkRoster(t)
	if !offline {
		r.agree(t, "signed roster and full history", r.revision, g.ID, g.Version, g.Members, s.Vector, s.Lists, s.Todos, got)
	}
}

func (r *s39Replica) converged(t *testing.T, stage string) {
	t.Helper()
	want := uint64(2 + 2*len(r.extra))
	for deadline := time.Now().Add(90 * time.Second); ; {
		s := snapshot(t, r.Client)
		st, err := r.GetSyncStatus()
		g, groupErr := r.GetGroup()
		if err == nil && groupErr == nil && st.Online() == 1 && !g.AckPending && len(s.Vector) == 2 &&
			len(s.Todos) == int(want) && s.Vector[s.Node] == want {
			for node, seq := range s.Vector {
				if node != s.Node && seq == want {
					r.checkHistory(t, false)
					return
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("automatic convergence failed at %s", stage)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// After restarting with DERP blocked the new engine has no past successes.
// A later transport failure can clear Online but must not hide a prior sync.
func s39HadContact(st apiclient.SyncStatus) bool {
	return slices.ContainsFunc(st.Peers, func(p apiclient.PeerStatus) bool {
		return p.Online || p.LastOK != ""
	})
}

func (r *s39Replica) offline(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(40 * time.Second); ; {
		st, err := r.GetSyncStatus()
		if err != nil || s39HadContact(st) {
			t.Fatal("unexpected contact during outage")
		}
		if len(st.Peers) == 1 && st.Peers[0].MemberID == r.other && st.Peers[0].LastErr == "peer_unavailable" &&
			!st.PausedAll && !st.Peers[0].Paused {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no evidence of failed peer contact")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// A third, unrelated group stays discoverable on each host. Both peers
// must browse the other host's window, including during the actual outage.
func (r *s39Replica) discovery(t *testing.T) func() {
	t.Helper()
	c, _, _ := startReplica(t, t.TempDir(), testrelay.New(t), time.Second, 8521)
	g, err := c.CreateGroup()
	if err != nil {
		t.Fatal("could not create independent group")
	}
	waitPeerListeners(t, c)
	v, err := c.OpenNearby(g)
	if err != nil || v.Nearby == nil {
		t.Fatal("could not open independent window")
	}
	r.peer.send(t, v.Nearby.ID)
	other := r.peer.receive(t, "independent discovery")
	return func() {
		ids, err := r.BrowseNearby()
		if err != nil || !slices.Contains(ids, other) || other == v.Nearby.ID {
			t.Fatal("could not discover the other host's independent window")
		}
	}
}

// Keep sampling while either side is blocked on an edit, convergence or
// the control channel. A bad sample invalidates the whole interval, even
// if the original path returns. Join the observer on every exit, including
// a failed assertion in the foreground.
func s39WatchPath(before netx.S39Sample, observe func() netx.S39Sample) func() netx.S39Sample {
	stop := make(chan struct{})
	done := make(chan struct{})
	last := before
	go func() {
		defer close(done)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				now := observe()
				if !now.Continues(last) {
					last = netx.S39Sample{}
					return
				}
				last = now
			}
		}
	}()
	return sync.OnceValue(func() netx.S39Sample {
		close(stop)
		<-done
		return last
	})
}

func (r *s39Replica) path(t *testing.T, wanted string, sent func() int64) {
	t.Helper()
	observing := time.Now()
	observe := func() netx.S39Sample { return r.network.ObserveS39(r.other, r.relay == "") }
	var before, last netx.S39Sample
	for deadline := time.Now().Add(90 * time.Second); ; {
		// A route with no fresh traffic could still be cached from the
		// previous network. Require traffic on this path before editing.
		now := observe()
		if !now.Continues(last) {
			before = now
		}
		last = now
		if now.Advanced(before) && (wanted == "" || now.Path == wanted) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("requested sync path not observed before writes")
		}
		time.Sleep(150 * time.Millisecond)
	}
	r.agree(t, "ready for writes", wanted)
	// Periodic pulls while waiting for the other end must not satisfy
	// the post-write traffic check. Take a fresh baseline at the barrier.
	before = observe()
	if !before.Continues(last) {
		t.Fatal("sync path changed before writes")
	}
	finish := s39WatchPath(before, observe)
	defer finish()
	var packets int64
	if sent != nil {
		packets = sent()
	}
	start := time.Now()
	r.edit(t, "path "+wanted)
	r.converged(t, "path writes")
	last = finish()
	if last.Path == "" {
		t.Fatal("sync path interrupted during writes")
	}
	for deadline := time.Now().Add(15 * time.Second); ; {
		after := observe()
		if !after.Continues(last) {
			t.Fatal("sync path or counters changed during measurement")
		}
		last = after
		if after.Advanced(before) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no bidirectional sync traffic on the sampled path")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if sent != nil {
		delta := sent() - packets
		if delta <= 0 {
			t.Fatal("test DERP did not forward packets during writes")
		}
		t.Logf("local relay sent %d packets during the write and convergence interval", delta)
	}
	r.agree(t, "traffic observed", wanted)
	if r.name == "A" {
		t.Logf("sync path sample=%s after %s, both listeners exchanged traffic, identical content and origins in %s",
			before.Path, start.Sub(observing).Round(time.Millisecond), time.Since(start).Round(time.Millisecond))
	}
}

func s39Confirm(t *testing.T, input *bufio.Scanner, action, prompt string) {
	t.Helper()
	t.Logf("%s Type %q to continue.", prompt, action)
	if !input.Scan() || input.Text() != action {
		t.Fatal("network condition not confirmed")
	}
}

func TestS39(t *testing.T) {
	old := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(old) })
	var run s39Run
	var blocked atomic.Bool
	var denied atomic.Int32
	var sent func() int64
	var input *bufio.Scanner
	r := &s39Replica{dir: t.TempDir(), name: "A"}
	if *s39Worker {
		r.name = "B"
		r.peer = testPeer{json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)}
		if r.peer.in.Decode(&run) != nil || !run.valid() {
			t.Fatal("invalid reconnect setup")
		}
	} else {
		run.Mode = *s39Mode
	}
	if !run.transportOK(envknob.Bool("TS_DEBUG_ALWAYS_USE_DERP"), envknob.Bool("TS_DEBUG_NEVER_DIRECT_UDP")) {
		t.Fatal("set TS_DEBUG_ALWAYS_USE_DERP=true only for loopback-relay and remove direct UDP overrides")
	}
	if !*s39Worker {
		if run.local() {
			allow := func() bool {
				if blocked.Load() {
					denied.Add(1)
					return false
				}
				return true
			}
			if run.Mode == "loopback-relay" {
				run.Relay, sent = testrelay.NewMetered(t, allow)
			} else {
				run.Relay = testrelay.NewWithGate(t, allow)
			}
		} else {
			input = bufio.NewScanner(os.Stdin)
			if run.Mode == "outage" {
				useTestAdapter(t, os.Getenv("TSDO_MDNS_INTERFACE"), false)
				run.Adapter = os.Getenv("TSDO_S39_PEER_INTERFACE")
				if run.Adapter == "" {
					t.Fatal("missing peer multicast adapter")
				}
			}
			if !run.valid() {
				t.Fatal("unknown S39 mode")
			}
			s39Confirm(t, input, run.Mode, "Confirm trusted hosts, a separate control path and the initial test network.")
		}
		r.peer = startTestPeer(t, "S39", run.local())
		r.peer.send(t, run)
	}
	r.relay = run.Relay
	if run.local() {
		loopbackDiscovery(t)
	} else if run.Mode == "outage" && *s39Worker {
		useTestAdapter(t, run.Adapter, false)
	}
	r.pair(t)
	if !*s39Worker {
		t.Log("paired once, verified initial two-source sync")
	}
	if run.local() || run.Mode == "outage" {
		scan := r.discovery(t)
		scan()
		r.stop()
		r.agree(t, "both stopped")
		if !*s39Worker {
			if run.local() {
				blocked.Store(true)
			} else {
				s39Confirm(t, input, "offline", "Both stopped. Confirm DERP is unavailable on both hosts and multicast remains enabled.")
			}
		}
		r.agree(t, "restart offline")
		r.start(t)
		r.offline(t)
		scan()
		r.edit(t, "offline")
		r.checkHistory(t, true)
		r.agree(t, "both edited offline")
		r.offline(t)
		r.checkHistory(t, true)
		r.agree(t, "outage verified")
		if !*s39Worker {
			t.Log("both restarted offline, cross-process discovery worked, edits and additions stayed local")
			if run.local() {
				if denied.Load() == 0 {
					t.Fatal("relay never refused a session")
				}
			} else {
				s39Confirm(t, input, "restore", "Keep DERP blocked until the timer starts, then restore it on both hosts.")
			}
		}
		// The operator may have spent time at the prompt. Both daemons
		// must still have only their own changes when timing begins.
		r.agree(t, "prepare to restore")
		r.offline(t)
		r.checkHistory(t, true)
		r.agree(t, "still isolated")
		start := time.Now()
		if !*s39Worker && !run.local() {
			t.Log("Timer started. Restore DERP now.")
		}
		blocked.Store(false)
		r.agree(t, "restore")
		r.converged(t, "relay recovery")
		if !*s39Worker {
			t.Logf("original pairing and both offline histories converged in %s", time.Since(start).Round(time.Millisecond))
		}
		if run.local() {
			_, wanted, _ := strings.Cut(run.Mode, "-")
			r.path(t, wanted, sent)
		}
		return
	}
	for i, path := range strings.Split(run.Mode, "-") {
		if i != 0 && !*s39Worker {
			s39Confirm(t, input, path, "Change the test network now. Keep both daemons running. Confirm the new network condition.")
		}
		r.agree(t, "network ready", path)
		r.path(t, path, nil)
	}
}

func TestS39WorkerLifecycle(t *testing.T) { testWorkerLifecycle(t, "S39") }

func TestS39OutageContact(t *testing.T) {
	p := apiclient.PeerStatus{LastErr: "peer_unavailable"}
	st := apiclient.SyncStatus{Peers: []apiclient.PeerStatus{p}}
	if s39HadContact(st) {
		t.Fatal("failed attempt counted as a successful contact")
	}
	st.Peers[0].LastOK = "previous success"
	if !s39HadContact(st) {
		t.Fatal("a later failure hid contact during the outage")
	}
}

func TestS39WatchPath(t *testing.T) {
	for _, changed := range []string{"direct", "relay", ""} {
		synctest.Test(t, func(t *testing.T) {
			before := netx.S39Sample{Path: "direct"}
			calls := 0
			finish := s39WatchPath(before, func() netx.S39Sample {
				calls++
				if calls == 2 {
					return netx.S39Sample{Path: changed}
				}
				return before
			})
			time.Sleep(350 * time.Millisecond)
			last := finish()
			if calls < 2 || last.Continues(before) != (changed == before.Path) || finish() != last {
				t.Fatal("transient path interruption or observer shutdown mishandled")
			}
		})
	}
}

func TestS39Configuration(t *testing.T) {
	const relay = "http://127.0.0.1:8421/derp/1"
	for _, setup := range []s39Run{
		{Mode: "loopback", Relay: relay}, {Mode: "outage", Adapter: "test"},
		{Mode: "loopback-direct", Relay: relay}, {Mode: "loopback-relay", Relay: relay},
		{Mode: "direct"}, {Mode: "relay"}, {Mode: "direct-relay"}, {Mode: "relay-direct"},
	} {
		if !setup.valid() {
			t.Error("valid setup refused")
		}
	}
	for _, setup := range []s39Run{
		{}, {Mode: "loopback"}, {Mode: "loopback", Relay: "http://example.invalid:8421/derp/1"},
		{Mode: "loopback-relay"}, {Mode: "loopback-direct", Relay: "http://example.invalid:8421/derp/1"},
		{Mode: "loopback-unknown", Relay: relay}, {Mode: "loopback-relay", Relay: relay, Adapter: "test"},
		{Mode: "loopback", Relay: relay, Adapter: "test"}, {Mode: "outage"},
		{Mode: "outage", Adapter: "test", Relay: relay}, {Mode: "direct", Relay: relay},
		{Mode: "relay", Adapter: "test"}, {Mode: "unknown"},
	} {
		if setup.valid() {
			t.Error("inconsistent setup accepted")
		}
	}
}

func TestS39TransportOverrides(t *testing.T) {
	for _, mode := range []string{"outage", "direct", "relay", "direct-relay", "relay-direct", "loopback-direct"} {
		run := s39Run{Mode: mode}
		if !run.transportOK(false, false) || run.transportOK(true, false) || run.transportOK(false, true) {
			t.Errorf("%s must use the normal transport", mode)
		}
	}
	run := s39Run{Mode: "loopback-relay"}
	if !run.local() || !run.transportOK(true, false) || run.transportOK(false, false) || run.transportOK(false, true) {
		t.Fatal("loopback-relay requires the local DERP-only transport")
	}
}
