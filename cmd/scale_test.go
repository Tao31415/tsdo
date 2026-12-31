//go:build s49

package cmd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/testrelay"
)

// This test opens the full mesh of real Tailcat clients. Keep its larger
// socket and memory requirements out of the ordinary two-peer suite.
type scaleReplica struct {
	*apiclient.Client
	stop              func()
	dir, node, member string
	list, item, extra *model.Entity
	history           map[string]model.OriginEntry
}

func (r *scaleReplica) start(t *testing.T, relay string) {
	t.Helper()
	r.Client, _, r.stop = startReplica(t, r.dir, relay, time.Second, 8421)
}

func (r *scaleReplica) pause(t *testing.T, paused bool) {
	t.Helper()
	g, err := r.SetPause(nearbyState(t, r.Client), "all", paused)
	if err != nil || g.PausedAll != paused {
		t.Fatal("could not change local pause")
	}
}

// Capture expected fields and sources at the writer, independently of
// what the receivers eventually agree on. Each writer owns its own list.
func (r *scaleReplica) write(t *testing.T, i int) {
	t.Helper()
	var err error
	r.list, err = r.RenameList(r.list.ID, fmt.Sprintf("changed list %d", i))
	if err != nil {
		t.Fatal("list rename failed")
	}
	r.item, err = r.PatchTodo(r.item.ID, map[string]any{"title": fmt.Sprintf("changed item %d", i)})
	if err != nil {
		t.Fatal("item edit failed")
	}
	r.extra, err = r.CreateTodo(r.list.ID, fmt.Sprintf("extra %d", i), "second", 2, "")
	if err != nil {
		t.Fatal("extra item failed")
	}
	for _, entity := range []*model.Entity{r.list, r.item, r.extra} {
		page, err := r.GetOrigins(entity.ID, "")
		if err != nil || len(page.Entries) == 0 || page.Entries[0].Node != r.node {
			t.Fatal("missing writer history")
		}
		entry := page.Entries[0]
		r.history[entry.ID] = entry
	}
	if len(r.history) != 5 {
		t.Fatal("unexpected writer history")
	}
}

func scaleContent(got []*model.Entity, want map[string]*model.Entity) bool {
	if len(got) != len(want) {
		return false
	}
	for _, e := range got {
		if e == nil || !reflect.DeepEqual(e, want[e.ID]) {
			return false
		}
	}
	return true
}

func checkScale(t *testing.T, all []*scaleReplica, roster group.Status, active ...int) {
	t.Helper()
	expected := model.VectorClock{}
	lists, todos := map[string]*model.Entity{}, map[string]*model.Entity{}
	history := map[string]model.OriginEntry{}
	for _, r := range all {
		expected[r.node] = uint64(len(r.history))
		lists[r.list.ID], todos[r.item.ID] = r.list, r.item
		if r.extra != nil {
			todos[r.extra.ID] = r.extra
		}
		maps.Copy(history, r.history)
	}
	start := time.Now()
	for _, i := range active {
		r := all[i]
		for {
			s := snapshot(t, r.Client)
			g := nearbyState(t, r.Client)
			if s.Node != r.node || g.MemberID != r.member || g.ID != roster.ID || g.State != group.Active ||
				g.CanInvite() != (i == 0) || g.PausedAll || g.PendingJoin != "" || g.AckPending || g.Nearby != nil {
				t.Fatalf("replica %d changed identity or authority", i)
			}
			if g.Version == roster.Version && reflect.DeepEqual(g.Members, roster.Members) &&
				maps.Equal(s.Vector, expected) && scaleContent(s.Lists, lists) && scaleContent(s.Todos, todos) {
				if !reflect.DeepEqual(continuousOrigins(t, r.Client, s.Vector), history) {
					t.Fatalf("replica %d changed operation metadata", i)
				}
				break
			}
			if time.Since(start) > 60*time.Second {
				t.Fatalf("replica %d did not converge: version=%d vector=%t lists=%d/%d items=%d/%d", i, g.Version, maps.Equal(s.Vector, expected), len(s.Lists), len(lists), len(s.Todos), len(todos))
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	t.Logf("verified %d replicas, version %d, %d origins, %d operations, %d lists and %d tasks", len(active), roster.Version, len(expected), len(history), len(lists), len(todos))
}

func TestS49(t *testing.T) {
	relay := testrelay.New(t)
	peers := make([]*scaleReplica, 10)
	var roster group.Status
	var everyone []int
	for i := range peers {
		r := &scaleReplica{dir: t.TempDir()}
		peers[i] = r
		r.start(t, relay)
		var err error
		r.list, err = r.CreateList(fmt.Sprintf("list %d", i))
		if err != nil {
			t.Fatal("list creation failed")
		}
		r.item, err = r.CreateTodo(r.list.ID, fmt.Sprintf("item %d", i), "first", 1, "")
		if err != nil {
			t.Fatal("item creation failed")
		}
		s := snapshot(t, r.Client)
		r.node = s.Node
		r.history = continuousOrigins(t, r.Client, s.Vector)
		if len(r.history) != 2 {
			t.Fatal("expected one list and one task per source")
		}
		if i == 0 {
			roster, err = r.CreateGroup()
			if err != nil {
				t.Fatal("could not create group")
			}
		} else {
			inv, err := peers[0].CreateInvitation()
			if err != nil {
				t.Fatalf("invitation for replica %d failed", i)
			}
			roster, err = r.JoinGroup(inv.Token)
			if err != nil || roster.AckPending || roster.Role != "member" {
				t.Fatalf("replica %d admission failed: timeout=%t ack_pending=%t", i, errors.Is(err, context.DeadlineExceeded), roster.AckPending)
			}
		}
		r.member = roster.MemberID
		everyone = append(everyone, i)
		// Establish each signed roster and its initial histories before
		// the next admission invalidates grants for that roster. Never
		// retry a join or extend the production request deadline.
		checkScale(t, peers[:i+1], roster, everyone...)
	}
	if roster.Version != 10 || len(roster.Members) != 10 {
		t.Fatal("incomplete signed roster")
	}

	// Administrator and three members go offline. Two others stay
	// connected for roster verification only. E through H keep editing.
	for _, i := range []int{0, 1, 2, 3} {
		peers[i].stop()
	}
	for _, i := range []int{8, 9} {
		peers[i].pause(t, true)
	}
	for _, i := range []int{4, 5, 6, 7} {
		peers[i].write(t, i)
	}
	checkScale(t, peers, roster, 4, 5, 6, 7)
	for _, i := range []int{8, 9} {
		s := snapshot(t, peers[i].Client)
		if len(s.Vector) != 10 || len(s.Todos) != 10 || len(s.Lists) != 10 || !nearbyState(t, peers[i].Client).PausedAll {
			t.Fatal("paused member accepted edits")
		}
		for _, seq := range s.Vector {
			if seq != 2 {
				t.Fatal("paused history advanced")
			}
		}
	}
	for _, i := range []int{1, 2} {
		peers[i].start(t, relay)
		peers[i].write(t, i)
	}
	checkScale(t, peers, roster, 1, 2, 4, 5, 6, 7)
	for _, i := range []int{0, 3} {
		peers[i].start(t, relay)
		peers[i].write(t, i)
	}
	checkScale(t, peers, roster, 0, 1, 2, 3, 4, 5, 6, 7)

	for _, i := range []int{8, 9} {
		peers[i].write(t, i)
	}
	for i, r := range peers {
		s := snapshot(t, r.Client)
		if (i < 8 && (s.Vector[peers[8].node] != 2 || s.Vector[peers[9].node] != 2)) || (i >= 8 && len(s.Todos) != 11) {
			t.Fatal("paused member exchanged tasks")
		}
	}
	for _, i := range []int{8, 9} {
		peers[i].pause(t, false)
	}
	checkScale(t, peers, roster, everyone...)
	for _, r := range peers {
		r.stop()
	}
	// Check each directory alone so a neighbor cannot repair a missing
	// record before we verify replay of that replica's log.
	for i, r := range peers {
		r.start(t, relay)
		checkScale(t, peers, roster, i)
		r.stop()
	}
}
