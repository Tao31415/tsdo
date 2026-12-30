package cmd

import (
	"reflect"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

func TestTailcatReplacement(t *testing.T) {
	for _, path := range []string{"remote", "nearby"} {
		t.Run(path, func(t *testing.T) {
			loopbackDiscovery(t)
			relay := testrelay.New(t)
			const tick = 200 * time.Millisecond
			a, _, _ := startReplica(t, t.TempDir(), relay, tick, 8521)
			b, _, _ := startReplica(t, t.TempDir(), relay, tick, 8621)
			c, _, _ := startReplica(t, t.TempDir(), relay, tick, 8721)
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			old := addMember(t, a, b)
			admin := nearbyState(t, a)
			if _, err := b.CreateReplacement(old, admin.MemberID); err == nil {
				t.Fatal("ordinary member issued a replacement")
			}
			if _, err := b.CreateTodo("", "before", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			before := waitSync(t, a, b, 1)
			source := snapshot(t, b).Node
			left, err := b.LeaveGroup(old)
			if err != nil {
				t.Fatal(err)
			}
			for _, peer := range []*apiclient.Client{a, b} {
				if _, err := peer.CreateTodo("", "offline", "", 1, ""); err != nil {
					t.Fatal(err)
				}
			}
			issue := func() group.Invitation {
				t.Helper()
				inv, err := a.CreateReplacement(admin, old.MemberID)
				if err != nil {
					t.Fatal(err)
				}
				return inv
			}
			stale := issue()
			untouched := func() {
				t.Helper()
				if !reflect.DeepEqual(nearbyState(t, a), admin) || !reflect.DeepEqual(nearbyState(t, b), left) ||
					len(snapshot(t, b).Todos) != 2 || len(snapshot(t, a).Todos) != 2 || len(snapshot(t, c).Todos) != 0 {
					t.Fatal("denied request changed registration or transferred history")
				}
			}
			rejectedJoin(t, b, newInvitation(t, a), group.ErrReplaceRequired)
			rejectedJoin(t, c, stale, group.ErrReplaceTarget)
			untouched()
			if path == "remote" {
				cancelled := issue()
				if err := a.CancelInvitations(); err != nil {
					t.Fatal(err)
				}
				rejectedJoin(t, b, cancelled, group.ErrInviteCancelled)
				untouched()
				stale = issue()
				if _, err := b.JoinGroup(issue().Token); err != nil {
					t.Fatal(err)
				}
			} else {
				request := func(peer *apiclient.Client) group.Nearby {
					t.Helper()
					w, err := a.OpenNearby(admin)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := peer.BrowseNearby(); err != nil {
						t.Fatal(err)
					}
					g, err := peer.ApplyNearby(w.Nearby.ID)
					if err != nil || g.Nearby == nil || g.Nearby.Code == "" || nearbyState(t, a).Nearby.Code != g.Nearby.Code {
						t.Fatal("missing comparison", err)
					}
					return *g.Nearby
				}
				w := request(c)
				if _, err := a.ApproveReplacement(w, w.Code, old.MemberID); err != nil {
					t.Fatal(err)
				}
				if g := waitClosed(t, c); g.NearbyError != group.ErrReplaceTarget.Error() || !g.CanPair() {
					t.Fatal("wrong applicant was not rejected")
				}
				waitClosed(t, a)
				untouched()
				w = request(b)
				if _, err := a.ApproveReplacement(w, "mismatch", old.MemberID); err == nil {
					t.Fatal("code mismatch accepted")
				}
				waitClosed(t, b)
				w = request(b)
				if _, err := a.ApproveReplacement(w, w.Code, admin.MemberID); err == nil {
					t.Fatal("administrator selected as replacement")
				}
				if g := nearbyState(t, a); g.Version != 2 || g.Nearby.Approved || len(snapshot(t, b).Todos) != 2 {
					t.Fatal("window granted access before explicit approval")
				}
				if _, err := a.ApproveReplacement(w, w.Code, old.MemberID); err != nil {
					t.Fatal(err)
				}
				waitClosed(t, b)
			}
			next, current := nearbyState(t, b), nearbyState(t, a)
			if next.State != group.Active || next.Version != 3 || next.MemberID == old.MemberID || next.ID != old.ID ||
				current.Version != 3 || len(current.Members) != 2 || current.Members[1].Node != source || current.Members[1].ID != next.MemberID ||
				len(current.Removals) != 1 || current.Removals[0].MemberID != old.MemberID || len(current.Removals[0].Confirmations) != 0 {
				t.Fatal("replacement did not retire exactly one identity in one version")
			}
			merged := waitSync(t, a, b, 3)
			if merged.Vector[source] != before.Vector[source]+1 || merged.Vector[before.Node] != before.Vector[before.Node]+1 {
				t.Fatal("replacement lost writer continuity")
			}
			if _, err := a.CreateReplacement(admin, old.MemberID); err == nil {
				t.Fatal("stale selection followed the new member")
			}
			left, err = b.LeaveGroup(next)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := b.JoinGroup(stale.Token); err == nil || !reflect.DeepEqual(nearbyState(t, a), current) || !reflect.DeepEqual(nearbyState(t, b), left) {
				t.Fatal("old invitation replaced the successor")
			}
		})
	}
}

// B pauses C. A remains available for roster changes but cannot relay todos.
func TestTailcatReplacementPause(t *testing.T) {
	relay := testrelay.New(t)
	dirA, dirB, dirC := t.TempDir(), t.TempDir(), t.TempDir()
	start := func(dir string, port int) (*apiclient.Client, func()) {
		c, _, stop := startReplica(t, dir, relay, 200*time.Millisecond, port)
		return c, stop
	}
	a, stopA := start(dirA, 8521)
	b, stopB := start(dirB, 8621)
	c, stopC := start(dirC, 8721)
	d, stopD := start(t.TempDir(), 8821)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	gb := addMember(t, a, b)
	old := addMember(t, a, c)
	gd := addMember(t, a, d)
	stopD()
	if _, err := a.RemoveMember(nearbyState(t, a), gd.MemberID); err != nil {
		t.Fatal(err)
	}
	waitConfirmation(t, a, 5, gb.MemberID, 5)
	admin := waitConfirmation(t, a, 5, old.MemberID, 5)
	if _, err := a.SetPause(admin, "all", true); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SetPause(waitRoster(t, b, 5), old.MemberID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.LeaveGroup(waitRoster(t, c, 5)); err != nil {
		t.Fatal(err)
	}
	for _, peer := range []*apiclient.Client{b, c} {
		if _, err := peer.CreateTodo("", "private until resumed", "", 1, ""); err != nil {
			t.Fatal(err)
		}
	}
	inv, err := a.CreateReplacement(admin, old.MemberID)
	if err != nil {
		t.Fatal(err)
	}
	next, err := c.JoinGroup(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		v := waitConfirmation(t, a, 6, gb.MemberID, 6)
		if !v.PausedAll || len(v.Members) != 3 || v.Members[2].ID != next.MemberID || v.Members[2].Unconfirmed || len(v.Removals) != 2 {
			t.Fatal("unexpected replacement roster")
		}
		for i, x := range v.Removals {
			if len(x.Confirmations) != 1 || x.Confirmations[0].MemberID != gb.MemberID || x.Confirmations[0].Version != uint64(5+i) {
				t.Fatal("old confirmation transferred or another member's receipt changed")
			}
		}
		g := waitRoster(t, b, 6)
		if g.Members[2].ID != next.MemberID || !g.Members[2].Paused || waitRoster(t, c, 6).MemberID != next.MemberID {
			t.Fatal("verified replica lost its pause")
		}
		for range 3 {
			_ = c.SyncNow()
			_ = b.SyncNow()
			time.Sleep(250 * time.Millisecond)
		}
		if len(snapshot(t, b).Todos) != 1 || len(snapshot(t, c).Todos) != 1 {
			t.Fatal("paused history leaked")
		}
	}
	check()
	stopC()
	stopB()
	stopA()
	a, _ = start(dirA, 8521)
	b, _ = start(dirB, 8621)
	c, stopC = start(dirC, 8721)
	check()
	if _, err := b.SetPause(nearbyState(t, b), next.MemberID, false); err != nil {
		t.Fatal(err)
	}
	waitSync(t, b, c, 2)
	if _, err := b.SetPause(nearbyState(t, b), next.MemberID, true); err != nil {
		t.Fatal(err)
	}
	stopC()
	stale, err := a.CreateReplacement(nearbyState(t, a), next.MemberID)
	if err != nil {
		t.Fatal(err)
	}
	after, err := a.RemoveMember(nearbyState(t, a), next.MemberID)
	if err != nil {
		t.Fatal(err)
	}
	waitConfirmation(t, a, 7, gb.MemberID, 7)
	// A new directory has the same synthetic machine name, IPs and port.
	fresh, _ := start(t.TempDir(), 8721)
	rejectedJoin(t, fresh, stale, group.ErrReplaceTarget)
	joined := addMember(t, a, fresh)
	g := waitRoster(t, b, 8)
	if after.Version != 7 || g.Members[2].Paused || g.Members[2].ID != joined.MemberID || g.Members[2].Node == next.Members[2].Node {
		t.Fatal("fresh directory inherited the pause or identity")
	}
	for _, event := range nearbyState(t, a).Removals {
		if len(event.Confirmations) != 1 || event.Confirmations[0].MemberID != gb.MemberID {
			t.Fatal("fresh directory inherited confirmation history")
		}
	}
	waitSync(t, b, fresh, 2)
}
