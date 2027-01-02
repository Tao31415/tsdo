package cmd

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/testrelay"
)

// Compare the actual origin pages, including the historical metadata on
// every operation. Require each sequence in the advertised prefix once.
func continuousOrigins(t *testing.T, c *apiclient.Client, vector model.VectorClock) map[string]model.OriginEntry {
	t.Helper()
	want := map[string]string{}
	for node, seq := range vector {
		for i := uint64(1); i <= seq; i++ {
			want[fmt.Sprintf("%s:%d", node, i)] = node
		}
	}
	got := make(map[string]model.OriginEntry)
	for cursor := ""; ; {
		page, err := c.GetOrigins("", cursor)
		if err != nil || len(page.Entries) == 0 {
			t.Fatal("missing operation history")
		}
		for _, entry := range page.Entries {
			if entry.Node == "" || want[entry.ID] != entry.Node {
				t.Fatal("unexpected or duplicate operation origin")
			}
			delete(want, entry.ID)
			got[entry.ID] = entry
		}
		if page.Next == "" {
			break
		}
		cursor = page.Next
	}
	if len(want) != 0 {
		t.Fatal("non-contiguous operation history")
	}
	return got
}

func TestTailcatRestoreRelay(t *testing.T) {
	loopbackDiscovery(t)
	var blocked atomic.Bool
	var denied atomic.Int32
	relay := testrelay.NewWithGate(t, func() bool {
		if blocked.Load() {
			denied.Add(1)
			return false
		}
		return true
	})
	// A third, unrelated window remains discoverable while both paired
	// daemons lose the relay. Neither of them needs a new window.
	other, _, _ := startReplica(t, t.TempDir(), testrelay.New(t), time.Second, 8421)
	g, err := other.CreateGroup()
	if err != nil {
		t.Fatal("cannot create independent group")
	}
	window, err := other.OpenNearby(g)
	if err != nil || window.Nearby == nil {
		t.Fatal("cannot open independent window")
	}

	dirs := []string{t.TempDir(), t.TempDir()}
	var peers [2]*apiclient.Client
	var stop [2]func()
	var original [2]group.Status
	var items [2]*model.Entity
	start := func(i int) {
		peers[i], _, stop[i] = startReplica(t, dirs[i], relay, 500*time.Millisecond, 8421)
	}
	for i := range peers {
		start(i)
		items[i], err = peers[i].CreateTodo("", fmt.Sprintf("before-%d", i), "", 1, "")
		if err != nil {
			t.Fatal("cannot seed history")
		}
	}
	if _, err := peers[0].CreateGroup(); err != nil {
		t.Fatal("cannot create pair")
	}
	addMember(t, peers[0], peers[1])
	before := waitSync(t, peers[0], peers[1], 2)
	history := continuousOrigins(t, peers[0], before.Vector)
	for i, c := range peers {
		original[i] = nearbyState(t, c)
		stop[i]()
	}
	blocked.Store(true)
	for i := range peers {
		start(i)
	}

	want := before.Vector.Clone()
	for i, c := range peers {
		ids, err := c.BrowseNearby()
		if err != nil || !slices.Contains(ids, window.Nearby.ID) {
			t.Fatal("discovery failed while relay was unavailable")
		}
		if _, err = c.PatchTodo(items[i].ID, map[string]any{"title": fmt.Sprintf("changed-%d", i)}); err != nil {
			t.Fatal("offline edit failed")
		}
		if _, err = c.CreateTodo(items[i].Str("list_id"), fmt.Sprintf("offline-%d", i), "", 2, ""); err != nil {
			t.Fatal("offline creation failed")
		}
		s := snapshot(t, c)
		expected := before.Vector.Clone()
		expected[s.Node] += 2
		if !maps.Equal(s.Vector, expected) || len(s.Todos) != 3 {
			t.Fatal("offline changes leaked or were lost")
		}
		want[s.Node] += 2
		for id, entry := range continuousOrigins(t, c, s.Vector) {
			if prior, ok := history[id]; ok {
				if !reflect.DeepEqual(prior, entry) {
					t.Fatal("old operation origin changed")
				}
			} else if entry.Node == s.Node {
				history[id] = entry
			}
		}
	}
	for i, c := range peers {
		for deadline := time.Now().Add(15 * time.Second); ; {
			st, err := c.GetSyncStatus()
			if err != nil || st.Online() != 0 {
				t.Fatal("nearby discovery reported a live peer")
			}
			if len(st.Peers) == 1 && st.Peers[0].LastErr == "peer_unavailable" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("missing failed peer contact")
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !reflect.DeepEqual(nearbyState(t, c).Members, original[i].Members) || len(snapshot(t, c).Todos) != 3 {
			t.Fatal("failed contact changed membership or data")
		}
	}
	if denied.Load() == 0 {
		t.Fatal("no relay connection was refused")
	}
	t.Log("both restarted replicas discovered the unrelated window and remained offline")
	blocked.Store(false)
	after := waitSync(t, peers[0], peers[1], 4)
	var titles []string
	for _, item := range after.Todos {
		titles = append(titles, item.Str("title"))
	}
	slices.Sort(titles)
	if !slices.Equal(titles, []string{"changed-0", "changed-1", "offline-0", "offline-1"}) || !maps.Equal(after.Vector, want) {
		t.Fatal("original or offline history missing after reconnect")
	}
	for i, c := range peers {
		g := nearbyState(t, c)
		if g.ID != original[i].ID || g.MemberID != original[i].MemberID || g.Version != 2 ||
			g.State != group.Active || g.Nearby != nil || !reflect.DeepEqual(g.Members, original[i].Members) ||
			!reflect.DeepEqual(continuousOrigins(t, c, want), history) {
			t.Fatal("automatic reconnect changed membership or operation sources")
		}
	}
	t.Log("original pair synchronized both offline edits and both new tasks after relay recovery")
}
