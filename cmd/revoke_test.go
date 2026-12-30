package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

func removalRequest(v group.Status, target string) string {
	return fmt.Sprintf(`{"id":%q,"version":%d,"target":%q,"confirm":true}`, v.ID, v.Version, target)
}

func TestRemoveOnlyCurrentMember(t *testing.T) {
	relay := testrelay.New(t)
	a, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8521)
	b, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	vb := addMember(t, a, b)
	va := waitRoster(t, a, 2)
	body := removalRequest(va, vb.MemberID)
	base, _, _ := strings.Cut(a.Base, "/local/")
	for _, prefix := range []string{"", "/local/stale"} {
		for _, action := range []string{"remove", "replace", "approve-replacement", "transfer"} {
			if groupAction(apiclient.New(base+prefix), action, body) != 412 {
				t.Fatal("unverified local action", action)
			}
		}
	}
	for _, tc := range []struct {
		cl   *apiclient.Client
		body string
		want int
	}{
		{b, removalRequest(vb, va.MemberID), 409},
		{a, removalRequest(va, va.MemberID), 409},
		{a, removalRequest(va, "all"), 409},
		{a, removalRequest(va, vb.MemberID[:8]), 409},
		{a, removalRequest(va, vb.Members[1].Node), 409},
		{a, strings.Replace(body, va.ID, "other", 1), 409},
		{a, strings.Replace(body, `"version":2`, `"version":1`, 1), 409},
		{a, strings.Replace(body, "true", "false", 1), 409},
		{a, strings.Replace(body, "true", `true,"confirm":false`, 1), 400},
		{a, strings.Replace(body, `,"confirm":true`, "", 1), 400},
	} {
		for _, action := range []string{"remove", "replace", "transfer"} {
			body := tc.body
			if action == "transfer" {
				body = strings.TrimSuffix(body, "}") + `,"action":"start","request":""}`
			}
			if got := groupAction(tc.cl, action, body); got != tc.want {
				t.Fatalf("%s returned %d, want %d", action, got, tc.want)
			}
		}
		if v, err := a.GetGroup(); err != nil || !reflect.DeepEqual(v, va) {
			t.Fatal("invalid request changed membership")
		}
	}
	if got := groupAction(a, "remove", body); got != 200 {
		t.Fatalf("remove returned %d", got)
	}
	if v := waitRoster(t, a, 3); !v.CanEnd() || v.MemberID != va.MemberID || groupAction(a, "remove", body) != 409 {
		t.Fatal("remove was not exact and single-use")
	}
}

func TestTailcatRemoveKeepsRelayedHistory(t *testing.T) {
	relay := testrelay.New(t)
	dirA, dirB, dirC := t.TempDir(), t.TempDir(), t.TempDir()
	const tick = 200 * time.Millisecond
	a, _, stopA := startReplica(t, dirA, relay, tick, 8521)
	b, _, stopB := startReplica(t, dirB, relay, tick, 8621)
	c, _, stopC := startReplica(t, dirC, relay, tick, 8721)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	addMember(t, a, b)
	gc := addMember(t, a, c)
	ga, gb := waitRoster(t, a, 3), waitRoster(t, b, 3)
	stopB()
	stopC()
	removed, err := a.RemoveMember(ga, gc.MemberID)
	if err != nil || removed.Version != 4 || removed.CanRemove(gc.MemberID) || len(removed.Members) != 2 {
		t.Fatal("administrator kept the removed identity", err)
	}
	if removed.LastRemoval != 4 || !removed.Members[1].Unconfirmed || removed.Members[1].ID != gb.MemberID || removed.Members[0].Unconfirmed {
		t.Fatal("missing or incorrect removal confirmation status")
	}
	stopA()
	// Neither B nor C could have learned of v4 before this edit.
	b, _, _ = startReplica(t, dirB, relay, tick, 8621)
	c, _, stopC = startReplica(t, dirC, relay, tick, 8721)
	item, err := c.CreateTodo("", "after removal, before B knows", "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	before := waitSync(t, b, c, 1)
	cNode := snapshot(t, c).Node
	if g, err := b.SetPause(gb, "all", true); err != nil || !g.PausedAll || g.Version != 3 {
		t.Fatal("B could not pause the original roster", err)
	}
	stopC()
	a, _, stopA = startReplica(t, dirA, relay, tick, 8521)
	current := waitRoster(t, b, 4)
	if !current.PausedAll || len(current.Members) != 2 || !reflect.DeepEqual(snapshot(t, b), before) || len(snapshot(t, a).Vector) != 0 {
		t.Fatal("adoption while paused lost history or transferred edits")
	}
	if _, err := b.SetPause(current, gc.MemberID, false); err == nil {
		t.Fatal("resuming a removed member succeeded")
	}
	// Only B can now convey the removal to C, even while globally paused.
	stopA()
	c, _, stopC = startReplica(t, dirC, relay, tick, 8721)
	if g := waitRoster(t, c, 4); g.State != group.Removed || g.MemberID != gc.MemberID || len(g.Members) != 0 {
		t.Fatal("C did not receive a removal from B")
	}
	if _, err := c.CreateTodo("", "private after removal", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	stopC()
	c, _, _ = startReplica(t, dirC, relay, tick, 8721)
	if g := waitRoster(t, c, 4); g.State != group.Removed || c.SyncNow() == nil || len(snapshot(t, c).Todos) != 2 {
		t.Fatal("restart restored eligibility or lost edits")
	}
	if _, err := b.SetPause(current, "all", false); err != nil {
		t.Fatal(err)
	}
	a, _, _ = startReplica(t, dirA, relay, tick, 8521)
	after := waitSync(t, a, b, 1)
	if !reflect.DeepEqual(before.Vector, after.Vector) || after.Todos[0].ID != item.ID {
		t.Fatal("relay changed the source vector")
	}
	origins, err := a.GetOrigins(item.ID, "")
	if err != nil || len(origins.Entries) != 1 || origins.Entries[0].Node != cNode {
		t.Fatal("relay lost its original source")
	}
	if g := waitConfirmation(t, a, 4, gb.MemberID, 4); g.Members[1].Unconfirmed {
		t.Fatal("signed confirmation did not clear the pending status")
	}
}

func TestTailcatLeaveLocally(t *testing.T) {
	for _, state := range []string{"unconfirmed", "removed"} {
		t.Run(state, func(t *testing.T) {
			relay := testrelay.New(t)
			dirA, dirB := t.TempDir(), t.TempDir()
			const tick = 200 * time.Millisecond
			a, _, stopA := startReplica(t, dirA, relay, tick, 8521)
			b, _, stopB := startReplica(t, dirB, relay, tick, 8621)
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			gb := addMember(t, a, b)
			ga := waitRoster(t, a, 2)
			if _, err := a.LeaveGroup(ga); err == nil {
				t.Fatal("administrator left a multi-member group")
			}
			if _, err := a.CreateTodo("", "shared", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			waitSync(t, a, b, 1)
			proof := filepath.Join(dirB, "group", "replica.key")
			before, err := os.ReadFile(proof)
			if err != nil {
				t.Fatal(err)
			}
			stopB()
			if state == "removed" {
				if ga, err = a.RemoveMember(ga, gb.MemberID); err != nil {
					t.Fatal(err)
				}
			}
			stopA()
			b, _, stopB = startReplica(t, dirB, relay, tick, 8621)
			for deadline := time.Now().Add(16 * time.Second); ; time.Sleep(50 * time.Millisecond) {
				st, err := b.GetSyncStatus()
				if err != nil {
					t.Fatal(err)
				}
				if st.MembershipUnconfirmed {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("missing unconfirmed status after dial failure")
				}
			}
			if v := waitRoster(t, b, 2); v.State != group.Active || !v.CanLeave() {
				t.Fatal("connection failure misidentified as removal")
			}
			if _, err := b.CreateTodo("", "offline", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			if state == "removed" {
				a, _, _ = startReplica(t, dirA, relay, tick, 8521)
				gb = waitRoster(t, b, 3)
				if gb.State != group.Removed || !gb.CanLeave() || b.SyncNow() == nil {
					t.Fatal("verified removal missing")
				}
				if _, err := b.CreateTodo("", "after proof", "", 1, ""); err != nil {
					t.Fatal(err)
				}
			}
			for _, field := range []string{"version", "member", "group", "confirm"} {
				v := gb
				if field == "member" {
					v.MemberID = ga.MemberID
				}
				if field == "group" {
					v.ID = "another"
				}
				if field == "version" {
					v.Version--
				}
				body := fmt.Sprintf(`{"id":%q,"version":%d,"member_id":%q,"confirm":%t}`, v.ID, v.Version, v.MemberID, field != "confirm")
				if groupAction(b, "leave", body) != 409 {
					t.Fatal("accepted stale or unconfirmed leave", field)
				}
			}
			local := snapshot(t, b)
			left, err := b.LeaveGroup(gb)
			if err != nil || left.State != group.Independent || !left.Left || !left.PreviousGroup || !reflect.DeepEqual(local, snapshot(t, b)) {
				t.Fatal("leave changed local data or affiliation", err)
			}
			if _, err = b.LeaveGroup(gb); err == nil {
				t.Fatal("accepted repeated leave")
			}
			stopB()
			if state == "unconfirmed" {
				a, _, _ = startReplica(t, dirA, relay, tick, 8521)
			}
			b, _, _ = startReplica(t, dirB, relay, tick, 8621)
			if got, err := os.ReadFile(proof); err != nil || !bytes.Equal(got, before) {
				t.Fatal("lost original replica proof")
			}
			if g, err := b.GetGroup(); err != nil || !reflect.DeepEqual(g, left) || b.SyncNow() == nil {
				t.Fatal("restart restored access")
			}
			if g, err := a.GetGroup(); err != nil || !reflect.DeepEqual(ga, g) {
				t.Fatal("local leave changed issuer roster")
			}
			if _, err := b.CreateTodo("", "independent", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := a.CreateTodo("", "group-only", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			if ga.CanEnd() {
				if _, err := a.LeaveGroup(ga); err == nil {
					t.Fatal("administrator must end group")
				}
			}
			other, _, _ := startReplica(t, t.TempDir(), relay, tick, 8821)
			addMember(t, a, other)
			waitSync(t, a, other, 2)
			after := snapshot(t, b)
			time.Sleep(3 * tick)
			if len(after.Todos) != len(local.Todos)+1 || !reflect.DeepEqual(after, snapshot(t, b)) || len(snapshot(t, a).Todos) != 2 {
				t.Fatal("departed replica still exchanged history")
			}
			if st, err := b.GetSyncStatus(); err != nil || len(st.Peers) != 0 || st.MembershipUnconfirmed {
				t.Fatal("departed replica showed stale contacts")
			}
			if v, err := b.GetGroup(); err != nil || !reflect.DeepEqual(v, left) {
				t.Fatal("departed replica accepted a roster")
			}
			if _, err := other.CreateInvitation(); err == nil {
				t.Fatal("ordinary member issued invitation")
			}
			inv, err := a.CreateInvitation()
			if err != nil {
				t.Fatal(err)
			}
			rejoined, err := b.JoinGroup(inv.Token)
			if state == "unconfirmed" {
				if err == nil || !reflect.DeepEqual(snapshot(t, b), after) || !nearbyState(t, b).Left {
					t.Fatal("ordinary invitation duplicated a still-listed member")
				}
			} else if err != nil || rejoined.MemberID == gb.MemberID || rejoined.Version != 5 {
				t.Fatal("removed, then departed member did not obtain a new identity", err)
			}
		})
	}
}
