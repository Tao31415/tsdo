package cmd

import (
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/testrelay"
)

// S11 follows the same roster through a real outage, an acknowledged
// handoff, local leave and finally the end of a single-member group.
func TestAdminExitOfflineRoster(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	relay := testrelay.New(t)
	const tick = 250 * time.Millisecond
	a, ca, _ := startReplica(t, t.TempDir(), relay, tick, 8521)
	b, cb, stopB := startReplica(t, t.TempDir(), relay, tick, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal("could not create group")
	}
	member := addMember(t, a, b)
	if _, err := b.CreateTodo("", "keep across exit", "", 1, ""); err != nil {
		t.Fatal("could not seed history")
	}
	before := waitSync(t, a, b, 1)
	history := continuousOrigins(t, a, before.Vector)
	stopB()
	for until := time.Now().Add(18 * time.Second); ; {
		st, err := a.GetSyncStatus()
		if err == nil && st.Online() == 0 && len(st.Peers) == 1 && st.Peers[0].LastErr == "peer_unavailable" {
			break
		}
		if time.Now().After(until) {
			t.Fatal("remaining member did not go offline")
		}
		time.Sleep(50 * time.Millisecond)
	}
	admin := nearbyState(t, a)
	for _, lang := range []string{"en", "zh"} {
		for _, action := range []string{"leave", "end"} {
			_, err := executeDeviceCLI(ca, lang, "y\n", action)
			if err == nil || err.Error() != i18n.T("group.leaveAdmin") {
				t.Errorf("%s %s did not explain the required transfer", lang, action)
			}
		}
	}
	_, leaveErr := a.LeaveGroup(admin)
	_, endErr := a.EndGroup(admin)
	if leaveErr == nil || endErr == nil || !reflect.DeepEqual(nearbyState(t, a), admin) ||
		!reflect.DeepEqual(snapshot(t, a), before) || admin.CanEnd() || admin.CanLeave() {
		t.Fatal("offline member was excluded from the exit decision")
	}

	b, cb, stopB = startReplica(t, cb.StateDir, relay, tick, 8621)
	if _, err := a.ChangeAdmin(admin, "start", member.MemberID); err != nil {
		t.Fatal("could not start handoff after restart")
	}
	if _, err := b.ChangeAdmin(waitAdminPhase(t, b, "offered"), "accept", admin.MemberID); err != nil {
		t.Fatal("could not accept handoff")
	}
	former, next := waitRoster(t, a, 3), waitRoster(t, b, 3)
	if !former.CanLeave() || !next.CanInvite() || next.CanEnd() {
		t.Fatal("wrong exit rights after handoff")
	}
	runAdminCLI(t, ca, "en", "yes\n", "leave")
	if !nearbyState(t, a).Left || !reflect.DeepEqual(snapshot(t, a), before) || !reflect.DeepEqual(nearbyState(t, b), next) {
		t.Fatal("local leave lost history or changed the successor's roster")
	}
	alone, err := b.RemoveMember(next, admin.MemberID)
	if err != nil || !alone.CanEnd() || alone.Version != 4 {
		t.Fatal("last administrator could not end the group")
	}
	for _, lang := range []string{"en", "zh"} {
		if _, err := executeDeviceCLI(cb, lang, "yes\n", "leave"); err == nil || err.Error() != i18n.T("group.endAlone") {
			t.Error("sole administrator needs explicit end guidance")
		}
	}
	if _, err := b.EndGroup(next); err == nil {
		t.Fatal("stale confirmation applied to the new roster")
	}
	runAdminCLI(t, cb, "en", "n\n", "end")
	if !reflect.DeepEqual(nearbyState(t, b), alone) {
		t.Fatal("cancellation ended the group")
	}
	prior := snapshot(t, b)
	runAdminCLI(t, cb, "zh", "是\n", "end")
	stopB()
	b, _, _ = startReplica(t, cb.StateDir, relay, tick, 8621)
	g := nearbyState(t, b)
	if g.State != group.Independent || !g.PreviousGroup || g.Left || !reflect.DeepEqual(snapshot(t, b), prior) ||
		!reflect.DeepEqual(continuousOrigins(t, b, prior.Vector), history) {
		t.Fatal("ending the group did not survive restart with the original history")
	}
}

// S28 checks the warning before the secret changes hands. Keep the token
// in memory and never include command output or request data in failures.
func TestOrdinaryJoinHistoryBoundary(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			relay := testrelay.New(t)
			const tick = 250 * time.Millisecond
			a, ca, _ := startReplica(t, t.TempDir(), relay, tick, 8521)
			b, cb, _ := startReplica(t, t.TempDir(), relay, tick, 8621)
			c, _, _ := startReplica(t, t.TempDir(), relay, tick, 8721)
			for _, cl := range []*apiclient.Client{a, b, c} {
				list, err := cl.CreateList("original")
				if err != nil {
					t.Fatal("could not create isolated list")
				}
				removed, err := cl.CreateTodo(list.ID, "deleted", "", 1, "")
				if err != nil || cl.DeleteTodo(removed.ID) != nil {
					t.Fatal("could not seed deletion")
				}
				if _, err := cl.CreateTodo(list.ID, "retained", "", 1, ""); err != nil {
					t.Fatal("could not create isolated task")
				}
			}
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal("could not create destination group")
			}
			if _, err := c.CreateGroup(); err != nil {
				t.Fatal("could not create unrelated group")
			}
			x, y, z := snapshot(t, a), snapshot(t, b), snapshot(t, c)
			ga, gc := nearbyState(t, a), nearbyState(t, c)
			fromA, fromB, fromC := continuousOrigins(t, a, x.Vector), continuousOrigins(t, b, y.Vector), continuousOrigins(t, c, z.Vector)
			out := runAdminCLI(t, ca, lang, "", "invite")
			warning := i18n.T("group.mergeWarning")
			lines := strings.Split(out, "\n")
			if len(lines) < 4 || lines[0] != warning || lines[1] != i18n.T("group.invited") || lines[2] == "" {
				t.Fatal("issuer did not explain the merge before displaying the invitation")
			}
			invite := group.Invitation{Token: lines[2]}
			rejectedJoin(t, c, invite, group.ErrAlreadyGrouped)
			if !reflect.DeepEqual(nearbyState(t, a), ga) || !reflect.DeepEqual(nearbyState(t, c), gc) ||
				!reflect.DeepEqual(snapshot(t, a), x) || !reflect.DeepEqual(snapshot(t, b), y) || !reflect.DeepEqual(snapshot(t, c), z) ||
				!reflect.DeepEqual(continuousOrigins(t, a, x.Vector), fromA) || !reflect.DeepEqual(continuousOrigins(t, c, z.Vector), fromC) {
				t.Fatal("cross-group refusal changed membership or history")
			}
			// A refusal must not spend the invitation. B can still join once.
			out = runAdminCLI(t, cb, lang, invite.Token+"\n", "join")
			if !strings.HasPrefix(out, warning+"\n"+i18n.T("group.invitePrompt")) || strings.Contains(out, invite.Token) {
				t.Fatal("import warning missing or input echoed")
			}
			got := waitSync(t, a, b, 2)
			want := x.Vector.Clone()
			maps.Copy(want, y.Vector)
			origins := maps.Clone(fromA)
			maps.Copy(origins, fromB)
			if len(got.Lists) != 2 || len(want) != 2 || len(origins) != 8 || !maps.Equal(got.Vector, want) ||
				!reflect.DeepEqual(continuousOrigins(t, a, want), origins) || !reflect.DeepEqual(continuousOrigins(t, b, want), origins) ||
				!reflect.DeepEqual(snapshot(t, c), z) || !reflect.DeepEqual(nearbyState(t, c), gc) ||
				!reflect.DeepEqual(continuousOrigins(t, c, z.Vector), fromC) {
				t.Fatal("the two histories did not merge exactly or included the unrelated group")
			}
			assertOrdinaryMember(t, b, waitRoster(t, a, 2))
		})
	}
}
