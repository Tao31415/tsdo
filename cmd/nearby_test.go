package cmd

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/testrelay"
)

func loopbackDiscovery(t *testing.T) {
	t.Helper()
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 {
			t.Setenv("TSDO_MDNS_INTERFACE", i.Name)
			return
		}
	}
	t.Skip("loopback unavailable")
}

func nearbyState(t *testing.T, c *apiclient.Client) group.Status {
	t.Helper()
	g, err := c.GetGroup()
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func waitClosed(t *testing.T, c *apiclient.Client) group.Status {
	t.Helper()
	end := time.Now().Add(10 * time.Second)
	for time.Now().Before(end) {
		g := nearbyState(t, c)
		if g.Nearby == nil && g.PendingJoin == "" && !g.AckPending {
			return g
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("nearby window did not close")
	return group.Status{}
}

func TestTailcatNearby(t *testing.T) {
	loopbackDiscovery(t)
	relay := testrelay.New(t)
	aDir, bDir := t.TempDir(), t.TempDir()
	a, _, stopA := startReplica(t, aDir, relay, 300*time.Millisecond, 8421)
	b, _, stopB := startReplica(t, bDir, relay, 300*time.Millisecond, 8421)
	c, _, _ := startReplica(t, t.TempDir(), relay, 300*time.Millisecond, 8421)
	d, _, _ := startReplica(t, t.TempDir(), relay, 300*time.Millisecond, 8421)
	var ours []string
	scan := func(cl *apiclient.Client, want ...string) {
		t.Helper()
		ids, err := cl.BrowseNearby()
		if err != nil {
			t.Fatal("browse", err)
		}
		// Other packages can run their own multicast tests in parallel.
		ours = append(ours, want...)
		ids = slices.DeleteFunc(ids, func(id string) bool { return !slices.Contains(ours, id) })
		slices.Sort(want)
		if !slices.Equal(ids, want) {
			t.Fatalf("wanted %d windows, got %d", len(want), len(ids))
		}
	}
	scan(b)
	for _, file := range []string{"group.json", "group", "tailcat.json"} {
		if _, err := os.Stat(filepath.Join(bDir, file)); !os.IsNotExist(err) {
			t.Fatal("browsing created persistent identities")
		}
	}
	if _, err := b.OpenNearby(nearbyState(t, b)); err == nil {
		t.Fatal("independent replica opened a window")
	}
	if _, err := a.CreateTodo("", "private A", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateTodo("", "private B", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	left, right := snapshot(t, a), snapshot(t, b)
	ag, err := a.CreateGroup()
	if err != nil {
		t.Fatal(err)
	}
	cg, err := c.CreateGroup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateInvitation(); err != nil {
		t.Fatal(err)
	}
	scan(b)
	if nearbyState(t, a).Nearby != nil {
		t.Fatal("ordinary invitation opened a window")
	}
	before := time.Now()
	av, err := a.OpenNearby(ag)
	if err != nil || av.Nearby == nil {
		t.Fatal("open A", err)
	}
	if av.Nearby.ExpiresAt.Before(before.Add(5*time.Minute)) || av.Nearby.ExpiresAt.After(time.Now().Add(5*time.Minute)) {
		t.Fatal("wrong default expiration")
	}
	cv, err := c.OpenNearby(cg)
	if err != nil || cv.Nearby == nil || cv.Nearby.ID == av.Nearby.ID {
		t.Fatal("open same-name C", err)
	}
	if err := a.CancelInvitations(); err != nil {
		t.Fatal(err)
	}
	scan(b, av.Nearby.ID, cv.Nearby.ID)
	scan(d, av.Nearby.ID, cv.Nearby.ID)
	if _, err := b.ApplyNearby(strings.Repeat("a", 32)); err == nil {
		t.Fatal("accepted unobserved target")
	}
	if groupAction(b, "nearby/apply", `{"id":"`+av.Nearby.ID+`","confirm":false}`) != 409 {
		t.Fatal("unconfirmed application")
	}
	bv, err := b.ApplyNearby(av.Nearby.ID)
	if err != nil || bv.Nearby == nil {
		t.Fatal("apply", err)
	}
	w := nearbyState(t, a).Nearby
	if w == nil || w.Request == "" || len(w.Code) != 8 || *w != *bv.Nearby || nearbyState(t, c).Nearby.Request != "" {
		t.Fatal("wrong comparison target")
	}
	if _, err := d.ApplyNearby(w.ID); err == nil {
		t.Fatal("second applicant displaced the first")
	}
	if _, err := b.CreateGroup(); err == nil {
		t.Fatal("created group over application")
	}
	if _, err := a.ApproveNearby(*av.Nearby, w.Code); err == nil {
		t.Fatal("approved stale view")
	}
	if _, err := c.ApproveNearby(*w, w.Code); err == nil {
		t.Fatal("approved wrong window")
	}
	if _, err := a.CancelNearby(*av.Nearby); err == nil {
		t.Fatal("stale cancellation")
	}
	time.Sleep(650 * time.Millisecond)
	if !reflect.DeepEqual(left, snapshot(t, a)) || !reflect.DeepEqual(right, snapshot(t, b)) || nearbyState(t, a).Version != 1 || nearbyState(t, b).State != group.Independent || b.SyncNow() == nil {
		t.Fatal("premature access")
	}
	for _, cl := range []*apiclient.Client{a, b} {
		raw, _ := json.Marshal(snapshot(t, cl))
		if strings.Contains(string(raw), w.Code) || strings.Contains(string(raw), w.ID) {
			t.Fatal("window in history")
		}
	}
	if _, err := a.ApproveNearby(*w, w.Code); err != nil {
		t.Fatal("approve", err)
	}
	if _, err := a.ApproveNearby(*w, w.Code); err == nil {
		t.Fatal("approved twice")
	}
	joined := waitClosed(t, b)
	if joined.Version != 2 || joined.Role != "member" || waitClosed(t, a).Version != 2 {
		t.Fatal("approval did not complete")
	}
	if _, err := b.OpenNearby(joined); err == nil {
		t.Fatal("member opened window")
	}
	if _, err := b.ApproveNearby(*w, w.Code); err == nil {
		t.Fatal("member approved request")
	}
	waitSync(t, a, b, 2)
	scan(d, cv.Nearby.ID)
	if _, err := c.CancelNearby(*cv.Nearby); err != nil {
		t.Fatal(err)
	}
	scan(d)
	stopA()
	stopB()
	a, _, _ = startReplica(t, aDir, relay, 300*time.Millisecond, 8421)
	b, _, _ = startReplica(t, bDir, relay, 300*time.Millisecond, 8421)
	if _, err := a.CreateTodo(left.Todos[0].Str("list_id"), "reconnected", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	waitSync(t, a, b, 3)
	scan(d)
}

// Let the real discovery cycle refresh the applicant's addresses while the
// administrator is still comparing codes. Only later edits may see the change.
func TestTailcatNearbyOriginRefresh(t *testing.T) {
	loopbackDiscovery(t)
	relay := testrelay.New(t)
	dir := t.TempDir()
	a, _, stopA := startReplica(t, dir, relay, 300*time.Millisecond, 8421)
	var moved atomic.Bool
	b, _, _ := startReplicaWithInfo(t, t.TempDir(), relay, 300*time.Millisecond, 8421, func() model.NodeInfo {
		info := model.NodeInfo{Hostname: "test-device", Platform: "linux", Username: "sample-user",
			IPs: []string{"192.168.1.7/24"}, Candidates: []string{"203.0.113.8:4567"}}
		if moved.Load() {
			info.IPs = []string{"10.0.0.5/24"}
			info.Candidates = []string{"[2001:db8::2]:1234"}
		}
		return info
	})
	todo, err := b.CreateTodo("", "private", "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	initial, err := b.GetOrigins(todo.ID, "")
	if err != nil || len(initial.Entries) != 1 {
		t.Fatal("missing offline edit", err)
	}
	first := initial.Entries[0]
	if first.SyncIP != "" || first.VerifyIP != "" || !slices.Equal(first.IPs, []string{"192.168.1.7"}) || !slices.Equal(first.Candidates, []string{"203.0.113.8"}) {
		t.Fatal("unexpected offline addresses")
	}
	g, err := a.CreateGroup()
	if err != nil {
		t.Fatal(err)
	}
	open, err := a.OpenNearby(g)
	if err != nil || open.Nearby == nil {
		t.Fatal("open", err)
	}
	if ids, err := b.BrowseNearby(); err != nil || !slices.Contains(ids, open.Nearby.ID) {
		t.Fatal("missing window", err)
	}
	applied, err := b.ApplyNearby(open.Nearby.ID)
	if err != nil || applied.Nearby == nil || len(applied.Nearby.Code) != 8 {
		t.Fatal("apply", err)
	}
	shown := *applied.Nearby
	before, err := b.GetNodes()
	if err != nil || before.Self.SyncIP == "" || before.Self.VerifyIP == "" || before.Self.SyncIP == before.Self.VerifyIP {
		t.Fatal("missing persistent listeners", err)
	}
	moved.Store(true)
	deadline := time.Now().Add(12 * time.Second)
	for {
		nodes, err := b.GetNodes()
		if err != nil {
			t.Fatal(err)
		}
		if slices.Equal(nodes.Self.IPs, []string{"10.0.0.5"}) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no address refresh while waiting for approval")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if _, err := b.PatchTodo(todo.ID, map[string]any{"title": "edited while waiting"}); err != nil {
		t.Fatal(err)
	}
	want, err := b.GetOrigins(todo.ID, "")
	if err != nil || len(want.Entries) != 2 || !reflect.DeepEqual(want.Entries[1], first) {
		t.Fatal("refresh rewrote the offline edit", err)
	}
	last := want.Entries[0]
	if last.Node != first.Node || last.SyncIP != before.Self.SyncIP || last.VerifyIP != before.Self.VerifyIP ||
		!slices.Equal(last.IPs, []string{"10.0.0.5"}) || !slices.Contains(last.Candidates, "2001:db8::2") || slices.Contains(last.Candidates, "203.0.113.8") {
		t.Fatal("edit did not retain the applicant's refreshed addresses and persistent tunnels")
	}
	admin, applicant := nearbyState(t, a), nearbyState(t, b)
	if !reflect.DeepEqual(admin.Nearby, &shown) || !reflect.DeepEqual(applicant.Nearby, &shown) ||
		admin.Version != 1 || applicant.State != group.Independent || len(snapshot(t, a).Vector) != 0 {
		t.Fatal("refresh changed the comparison or granted premature access")
	}
	if _, err := a.ApproveNearby(shown, shown.Code); err != nil {
		t.Fatal("original comparison no longer valid", err)
	}
	if waitClosed(t, b).Version != 2 || waitClosed(t, a).Version != 2 {
		t.Fatal("approval did not close both windows")
	}
	waitSync(t, a, b, 1)
	stopA()
	a, _, _ = startReplica(t, dir, relay, 300*time.Millisecond, 8421)
	if got, err := a.GetOrigins(todo.ID, ""); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("sync or restart changed the applicant's operation snapshots", err)
	}
}

func TestTailcatNearbyRejection(t *testing.T) {
	loopbackDiscovery(t)
	relay := testrelay.New(t)
	dir := t.TempDir()
	a, _, stopA := startReplica(t, dir, relay, time.Second, 8421)
	b, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8421)
	ag, err := a.CreateGroup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateTodo("", "keep separate", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateTodo("", "another", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	left, right := snapshot(t, a), snapshot(t, b)
	var previous *group.Nearby
	for _, action := range []string{"wrong-code", "cancel-admin", "cancel-applicant", "restart"} {
		opened, err := a.OpenNearby(ag)
		if err != nil {
			t.Fatal(action, err)
		}
		if previous != nil && previous.ID == opened.Nearby.ID {
			t.Fatal("reused ephemeral identity")
		}
		ids, err := b.BrowseNearby()
		if err != nil || !slices.Contains(ids, opened.Nearby.ID) {
			t.Fatal("not discovered")
		}
		v, err := b.ApplyNearby(opened.Nearby.ID)
		if err != nil || v.Nearby == nil {
			t.Fatal("application", err)
		}
		if previous != nil {
			if _, err := a.ApproveNearby(*previous, previous.Code); err == nil {
				t.Fatal("old request approved new applicant")
			}
		}
		previous = v.Nearby
		switch action {
		case "wrong-code":
			if _, err := a.ApproveNearby(*previous, "mismatch"); err == nil {
				t.Fatal("accepted mismatch")
			}
		case "cancel-admin":
			if _, err := a.CancelNearby(*previous); err != nil {
				t.Fatal(err)
			}
		case "cancel-applicant":
			if _, err := b.CancelNearby(*previous); err != nil {
				t.Fatal(err)
			}
		case "restart":
			stopA()
			a, _, _ = startReplica(t, dir, relay, time.Second, 8421)
		}
		if !reflect.DeepEqual(waitClosed(t, a), ag) || waitClosed(t, b).State != group.Independent || !reflect.DeepEqual(left, snapshot(t, a)) || !reflect.DeepEqual(right, snapshot(t, b)) {
			t.Fatal(action, "changed membership or history")
		}
		ids, err = b.BrowseNearby()
		if err != nil || slices.Contains(ids, previous.ID) {
			t.Fatal("stale broadcast")
		}
		if _, err := a.ApproveNearby(*previous, previous.Code); err == nil {
			t.Fatal("accepted closed request")
		}
	}
	// With no usable multicast interface, the same private invitation
	// survives closing a separate nearby window and works over Tailcat.
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	opened, err := a.OpenNearby(ag)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TSDO_MDNS_INTERFACE", "missing-test-adapter")
	c, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8421)
	if ids, err := c.BrowseNearby(); err == nil || len(ids) != 0 {
		t.Fatal("isolated browse unexpectedly succeeded")
	}
	if _, err := a.CancelNearby(*opened.Nearby); err != nil {
		t.Fatal(err)
	}
	if _, err := c.JoinGroup(inv.Token); err != nil {
		t.Fatal("fallback", err)
	}
	waitSync(t, a, c, 1)
	if !reflect.DeepEqual(right, snapshot(t, b)) || nearbyState(t, b).State != group.Independent {
		t.Fatal("rejected applicant granted access")
	}
}

func TestTailcatNearbyDuplicateSource(t *testing.T) {
	loopbackDiscovery(t)
	relay := testrelay.New(t)
	a, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8421)
	if _, err := a.CreateTodo("", "original", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	left := snapshot(t, a)
	other := t.TempDir()
	state, _ := json.Marshal(core.State{NodeID: left.Node, CreatedAt: time.Now()})
	if err := os.WriteFile(filepath.Join(other, "state.json"), state, 0600); err != nil {
		t.Fatal(err)
	}
	b, _, _ := startReplica(t, other, relay, time.Second, 8421)
	if _, err := b.CreateTodo("", "other", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	right := snapshot(t, b)
	g, err := a.CreateGroup()
	if err != nil {
		t.Fatal(err)
	}
	v, err := a.OpenNearby(g)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.BrowseNearby(); err != nil {
		t.Fatal(err)
	}
	applied, err := b.ApplyNearby(v.Nearby.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.ApproveNearby(*applied.Nearby, applied.Nearby.Code); err != nil {
		t.Fatal(err)
	}
	denied := waitClosed(t, b)
	if denied.NearbyError != "source_conflict" || denied.State != group.Independent || !reflect.DeepEqual(waitClosed(t, a), g) || !reflect.DeepEqual(left, snapshot(t, a)) || !reflect.DeepEqual(right, snapshot(t, b)) {
		t.Fatal("expected a conflict notice and separate histories")
	}
}
