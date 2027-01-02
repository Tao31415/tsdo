package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/testrelay"
)

func TestTailcatRejoin(t *testing.T) {
	for _, path := range []string{"leave", "removed"} {
		t.Run(path, func(t *testing.T) {
			relay := testrelay.New(t)
			dirA, dirB := t.TempDir(), t.TempDir()
			const tick = 200 * time.Millisecond
			a, _, stopA := startReplica(t, dirA, relay, tick, 8521)
			b, _, stopB := startReplica(t, dirB, relay, tick, 8621)
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			old := addMember(t, a, b)
			admin := waitRoster(t, a, 2)
			x, err := a.CreateTodo("", "restore while apart", "", 1, "")
			if err != nil || a.DeleteTodo(x.ID) != nil {
				t.Fatal("could not prepare deleted task")
			}
			// Wait for the verified deletion and its original list before
			// selecting the same destination on the second replica.
			waitSync(t, a, b, 0)
			y, err := b.CreateTodo(x.Str("list_id"), "delete while apart", "", 1, "")
			if err != nil {
				t.Fatal(err)
			}
			before := waitSync(t, a, b, 1)
			source := snapshot(t, b).Node
			if path == "leave" {
				if g, err := b.LeaveGroup(old); err != nil || !g.Left {
					t.Fatal("local leave failed", err)
				}
				if g, err := a.GetGroup(); err != nil || !reflect.DeepEqual(g, admin) {
					t.Fatal("leave modified the administrator's roster")
				}
			}
			if _, err = a.RemoveMember(admin, old.MemberID); err != nil {
				t.Fatal(err)
			}
			if path == "removed" && waitRoster(t, b, 3).State != group.Removed {
				t.Fatal("missing removal")
			}
			stopB()
			stopA()
			a, _, _ = startReplica(t, dirA, relay, tick, 8521)
			b, _, stopB = startReplica(t, dirB, relay, tick, 8621)
			if b.SyncNow() == nil || a.DeleteTodo(y.ID) != nil {
				t.Fatal("unexpected access or delete failed")
			}
			if _, err := b.RestoreTodo(x.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := b.CreateTodo(y.Str("list_id"), "new while apart", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			time.Sleep(3 * tick)
			local, remote := snapshot(t, b), snapshot(t, a)
			if len(local.Todos) != 3 || len(remote.Todos) != 0 || local.Vector[before.Node] != before.Vector[before.Node] || remote.Vector[source] != before.Vector[source] {
				t.Fatal("history crossed the membership boundary")
			}
			rejoined := addMember(t, a, b)
			if rejoined.MemberID == old.MemberID || rejoined.Version != 4 || rejoined.ID != old.ID || len(rejoined.Members) != 2 || rejoined.Members[1].Node != source {
				t.Fatal("rejoin did not replace authorization while keeping the source")
			}
			got := waitSync(t, a, b, 2)
			if len(got.Vector) != 2 || got.Vector[source] != before.Vector[source]+2 || got.Vector[before.Node] != before.Vector[before.Node]+1 {
				t.Fatal("rejoin changed original operation sequences")
			}
			for _, item := range []struct {
				id, node string
				kind     model.OpKind
			}{{x.ID, source, model.KindTodoRestore}, {y.ID, before.Node, model.KindTodoDelete}} {
				origins, err := a.GetOrigins(item.id, "")
				other, errB := b.GetOrigins(item.id, "")
				if err != nil || errB != nil || !reflect.DeepEqual(origins, other) || len(origins.Entries) < 2 ||
					origins.Entries[0].Node != item.node || origins.Entries[0].Kind != item.kind {
					t.Fatal("lost deletion, restoration or original writer")
				}
			}
			stopB()
			b, _, _ = startReplica(t, dirB, relay, tick, 8621)
			if g := waitRoster(t, b, 4); g.MemberID != rejoined.MemberID || snapshot(t, b).Node != source {
				t.Fatal("restart changed member or writer")
			}
			if _, err := b.CreateTodo(y.Str("list_id"), "after returning", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			if waitSync(t, a, b, 3).Vector[source] != got.Vector[source]+1 {
				t.Fatal("restarted writer sequence is not continuous")
			}
		})
	}
}

// Check the stable API error without echoing the invitation or response.
func rejectedJoin(t *testing.T, c *apiclient.Client, inv group.Invitation, want error) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"invitation": inv.Token})
	res, err := c.HC.Post(c.Base+"/group/join", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal("no join response")
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 128))
	if res.StatusCode < 400 || strings.TrimSpace(string(data)) != want.Error() {
		t.Fatalf("expected %s, received status %d", want, res.StatusCode)
	}
}

func newInvitation(t *testing.T, c *apiclient.Client) group.Invitation {
	t.Helper()
	inv, err := c.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func TestTailcatRejoinBoundaries(t *testing.T) {
	relay := testrelay.New(t)
	const tick = 200 * time.Millisecond
	a, _, _ := startReplica(t, t.TempDir(), relay, tick, 8521)
	dirB := t.TempDir()
	b, _, stopB := startReplica(t, dirB, relay, tick, 8621)
	other, _, _ := startReplica(t, t.TempDir(), relay, tick, 8721)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	if _, err := other.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	old := addMember(t, a, b)
	if _, err := b.CreateTodo("", "shared before leaving", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	waitSync(t, a, b, 1)
	admin := waitRoster(t, a, 2)
	left, err := b.LeaveGroup(old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateTodo("", "private while apart", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	beforeA, beforeB := snapshot(t, a), snapshot(t, b)
	foreign := newInvitation(t, other)
	rejectedJoin(t, b, foreign, group.ErrWrongGroup)
	rejectedJoin(t, b, newInvitation(t, a), group.ErrReplaceRequired)
	_, recoverErr := b.RecoverJoin()
	if _, err = b.SetPause(old, "all", false); err == nil || b.SyncNow() == nil || recoverErr == nil {
		t.Fatal("proof alone restored an old authorization")
	}
	if !reflect.DeepEqual(nearbyState(t, b), left) || !reflect.DeepEqual(nearbyState(t, a), admin) || nearbyState(t, other).Version != 1 {
		t.Fatal("rejected join modified a roster or left a pending request")
	}
	after, err := a.RemoveMember(admin, old.MemberID)
	if err != nil {
		t.Fatal(err)
	}
	cancelled := newInvitation(t, a)
	if err = a.CancelInvitations(); err != nil {
		t.Fatal(err)
	}
	rejectedJoin(t, b, cancelled, group.ErrInviteCancelled)
	stopB()
	b, _, stopB = startReplica(t, dirB, relay, tick, 8621)
	rejectedJoin(t, b, foreign, group.ErrWrongGroup)
	if !reflect.DeepEqual(nearbyState(t, b), left) || !reflect.DeepEqual(snapshot(t, b), beforeB) || !reflect.DeepEqual(snapshot(t, a), beforeA) {
		t.Fatal("denial or restart lost the original affiliation or changed history")
	}
	stopB()
	// Simulate a lost replica proof in an isolated, stopped test directory.
	if err = os.Remove(filepath.Join(dirB, "group", "replica.key")); err != nil {
		t.Fatal(err)
	}
	b, _, _ = startReplica(t, dirB, relay, tick, 8621)
	inv := newInvitation(t, a)
	rejectedJoin(t, b, inv, group.ErrUnavailable)
	if g := nearbyState(t, b); g.State != group.Unavailable || g.CanPair() || !reflect.DeepEqual(snapshot(t, b), beforeB) || b.SyncNow() == nil {
		t.Fatal("missing proof allowed access or changed the original log")
	}
	if _, err := b.CreateTodo("", "still independent", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	// An upgraded directory with the retired node ID cannot take its place.
	dup := t.TempDir()
	state, _ := json.Marshal(core.State{NodeID: beforeB.Node, CreatedAt: time.Now()})
	if err := os.WriteFile(filepath.Join(dup, "state.json"), state, 0600); err != nil {
		t.Fatal(err)
	}
	copyNode, _, _ := startReplica(t, dup, relay, tick, 8621)
	rejectedJoin(t, copyNode, inv, group.ErrSourceConflict)
	if !reflect.DeepEqual(nearbyState(t, a), after) || !reflect.DeepEqual(snapshot(t, a), beforeA) || len(snapshot(t, other).Vector) != 0 || len(snapshot(t, copyNode).Vector) != 0 {
		t.Fatal("denied rejoin consumed a slot or transferred history")
	}
	// Same synthetic hostname, IPs and port. A fresh directory is a new member.
	c, _, _ := startReplica(t, t.TempDir(), relay, tick, 8621)
	fresh, err := c.JoinGroup(inv.Token)
	if err != nil || fresh.MemberID == old.MemberID || fresh.Members[1].Node == beforeB.Node {
		t.Fatal("new directory confused with former replica", err)
	}
	if got := waitSync(t, a, c, 1); !reflect.DeepEqual(got.Vector, beforeA.Vector) || len(snapshot(t, b).Todos) != 3 {
		t.Fatal("private edits escaped the retained directory")
	}
}

func TestTailcatNearbyRejoin(t *testing.T) {
	loopbackDiscovery(t)
	relay := testrelay.New(t)
	a, _, _ := startReplica(t, t.TempDir(), relay, 200*time.Millisecond, 8521)
	b, _, _ := startReplica(t, t.TempDir(), relay, 200*time.Millisecond, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	old := addMember(t, a, b)
	if _, err := b.LeaveGroup(old); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateTodo("", "away", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	apply := func() group.Nearby {
		t.Helper()
		w, err := a.OpenNearby(nearbyState(t, a))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = b.BrowseNearby(); err != nil {
			t.Fatal(err)
		}
		local, err := b.ApplyNearby(w.Nearby.ID)
		if err != nil || local.Nearby == nil || local.Nearby.Code == "" || nearbyState(t, a).Nearby.Code != local.Nearby.Code {
			t.Fatal("nearby comparison failed", err)
		}
		return *local.Nearby
	}
	w := apply()
	if _, err := a.ApproveNearby(w, w.Code); err != nil {
		t.Fatal(err)
	}
	if g := waitClosed(t, b); g.NearbyError != group.ErrReplaceRequired.Error() || !g.Left || waitClosed(t, a).Version != 2 {
		t.Fatal("nearby duplicated an existing member")
	}
	if _, err := a.RemoveMember(nearbyState(t, a), old.MemberID); err != nil {
		t.Fatal(err)
	}
	w = apply()
	if _, err := b.CancelNearby(w); err != nil || !waitClosed(t, b).Left || waitClosed(t, a).Version != 3 || len(snapshot(t, a).Vector) != 0 {
		t.Fatal("cancellation changed membership or history", err)
	}
	w = apply()
	if _, err := a.ApproveNearby(w, w.Code); err != nil {
		t.Fatal(err)
	}
	if g := waitClosed(t, b); g.State != group.Active || g.Version != 4 || g.MemberID == old.MemberID || g.Members[1].Node != old.Members[1].Node {
		t.Fatal("nearby rejoin did not issue a fresh identity", g.State, g.NearbyError)
	}
	waitSync(t, a, b, 1)
}

func TestRejoinAfterDetectedConflict(t *testing.T) {
	relay := testrelay.New(t)
	const tick = 200 * time.Millisecond
	dirA, dirB := t.TempDir(), t.TempDir()
	for i, dir := range []string{dirA, dirB} {
		c, err := core.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		op := model.Op{Node: "legacy", Seq: 1, Kind: model.KindTodoCreate, Target: "fork", Fields: map[string]any{"priority": i}}
		if c.ReceiveOps([]model.Op{op}).Applied != 1 {
			t.Fatal("failed to seed divergent history")
		}
	}
	a, _, stopA := startReplica(t, dirA, relay, tick, 8521)
	b, _, stopB := startReplica(t, dirB, relay, tick, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	old := addMember(t, a, b)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		sa, _ := a.GetSyncStatus()
		sb, _ := b.GetSyncStatus()
		if sa.HasConflict() && sb.HasConflict() {
			break
		}
		if time.Now().After(end) {
			t.Fatal("no conflict observed")
		}
	}
	if _, err := b.LeaveGroup(old); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RemoveMember(nearbyState(t, a), old.MemberID); err != nil {
		t.Fatal(err)
	}
	stopB()
	stopA()
	a, _, _ = startReplica(t, dirA, relay, tick, 8521)
	b, _, _ = startReplica(t, dirB, relay, tick, 8621)
	if _, err := b.CreateTodo("", "kept locally", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	beforeA, beforeB := snapshot(t, a), snapshot(t, b)
	inv := newInvitation(t, a)
	rejectedJoin(t, b, inv, group.ErrSourceConflict)
	if g := nearbyState(t, b); !g.RejoinBlocked || !g.Left || g.CanPair() || nearbyState(t, a).Version != 3 || !reflect.DeepEqual(beforeB, snapshot(t, b)) || !reflect.DeepEqual(beforeA, snapshot(t, a)) {
		t.Fatal("known fork lost across leave and restart")
	}
}
