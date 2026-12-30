package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/proc"
	"tsdo/internal/testrelay"
)

func pauseBody(g group.Status, target string, paused bool) string {
	data, _ := json.Marshal(map[string]any{"id": g.ID, "version": g.Version, "target": target, "paused": paused})
	return string(data)
}

func waitRoster(t *testing.T, cl *apiclient.Client, version uint64) group.Status {
	t.Helper()
	for end := time.Now().Add(12 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		g, err := cl.GetGroup()
		if err != nil {
			t.Fatal(err)
		}
		if g.Version == version {
			return g
		}
	}
	t.Fatal("roster did not advance")
	return group.Status{}
}

func TestTailcatPause(t *testing.T) {
	relay := testrelay.New(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	const interval = 250 * time.Millisecond
	a, _, stopA := startReplica(t, dirA, relay, interval, 8521)
	b, cfg, stopB := startReplica(t, dirB, relay, interval, 8621)
	c, _, stopC := startReplica(t, t.TempDir(), relay, interval, 8721)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	old := addMember(t, a, b)
	gc := addMember(t, a, c)
	gb := waitRoster(t, b, 3)
	edit := func(cl *apiclient.Client, title string) string {
		t.Helper()
		item, err := cl.CreateTodo("", title, "", 1, "")
		if err != nil {
			t.Fatal(err)
		}
		return item.ID
	}
	edit(c, "before")
	waitSync(t, b, c, 1)
	waitSync(t, a, c, 1)
	stopA()
	set := func(target string, paused bool) {
		t.Helper()
		if code := groupAction(b, "pause", pauseBody(gb, target, paused)); code != http.StatusOK {
			t.Fatalf("pause returned %d", code)
		}
	}
	checkPause := func(all, individual bool) {
		t.Helper()
		g, err := b.GetGroup()
		if err != nil || g.PausedAll != all || g.Members[2].Paused != individual || g.Members[0].Paused || g.Members[1].Paused || g.Version != gb.Version {
			t.Fatal("local pause layers or roster changed", err)
		}
		st, err := b.GetSyncStatus()
		if err != nil || st.PausedAll != all || all && st.Online() != 0 {
			t.Fatal("sync status disagrees with global pause")
		}
		for _, peer := range st.Peers {
			if peer.Paused != (individual && peer.MemberID == gc.MemberID) || peer.Paused && peer.Online {
				t.Fatal("wrong direct pause status")
			}
		}
		if g, err := c.GetGroup(); err != nil || g.PausedAll || g.Members[1].Paused {
			t.Fatal("remote preference changed", err)
		}
	}
	set(gc.MemberID, true)
	checkPause(false, true)
	if _, err := proc.Probe(t.Context(), t.TempDir(), cfg.LocalURL()); err == nil {
		t.Fatal("wrong directory gained access")
	}
	// The URL of a previous instance and an unpinned local URL must fail.
	base, _, _ := strings.Cut(b.Base, "/local/")
	for _, prefix := range []string{"", "/local/stale"} {
		if groupAction(apiclient.New(base+prefix), "pause", pauseBody(gb, gc.MemberID, false)) != http.StatusPreconditionFailed {
			t.Fatal("unverified local pause")
		}
	}
	good := pauseBody(gb, gc.MemberID, false)
	for _, body := range []string{pauseBody(old, "all", true), pauseBody(gb, gb.MemberID, true), pauseBody(gb, "", true),
		pauseBody(gb, gc.MemberID[:8], true), pauseBody(gb, "test-device", true), pauseBody(gb, gc.Members[2].Node, true),
		strings.Replace(good, gb.ID, "another", 1), strings.Replace(good, "false", "null", 1), strings.Replace(good, "false", `false,"paused":true`, 1)} {
		if code := groupAction(b, "pause", body); code != 400 && code != 409 {
			t.Fatalf("invalid target or request: %d", code)
		}
	}
	// A is down. There is no legitimate path between B and C.
	checkPause(false, true)
	edit(b, "from B")
	id := edit(c, "from C")
	isolated := func(wantB, wantC int) {
		t.Helper()
		left, right := snapshot(t, b), snapshot(t, c)
		if len(left.Todos) != wantB || len(right.Todos) != wantC {
			t.Fatal("unexpected history before manual sync")
		}
		for range 3 {
			_ = b.SyncNow()
			_ = c.SyncNow()
			time.Sleep(2 * interval)
			if !reflect.DeepEqual(left, snapshot(t, b)) || !reflect.DeepEqual(right, snapshot(t, c)) {
				t.Fatal("paused devices exchanged operations")
			}
		}
	}
	isolated(2, 2)
	a, _, stopA = startReplica(t, dirA, relay, interval, 8521)
	waitSync(t, a, c, 3)
	waitSync(t, b, c, 3)
	nodes, err := b.GetNodes()
	if err != nil || nodes.Targets[id] != gc.Members[2].Node {
		t.Fatal("relay changed C's origin")
	}
	set("all", true)
	stopB()
	edit(a, "from A")
	d, _, stopD := startReplica(t, t.TempDir(), relay, interval, 8821)
	addMember(t, a, d)
	waitSync(t, c, d, 4)
	b, _, stopB = startReplica(t, dirB, relay, interval, 8621)
	gb = waitRoster(t, b, 4)
	checkPause(true, true)
	edit(b, "during pause")
	if b.SyncNow() == nil {
		t.Fatal("manual sync reported success while all paused")
	}
	isolated(4, 4)
	stopD()
	set("all", false)
	checkPause(false, true)
	waitSync(t, b, a, 5)
	waitSync(t, c, a, 5)
	stopA()
	edit(c, "still separately paused")
	isolated(5, 6)
	set("all", true)
	set(gc.MemberID, false)
	checkPause(true, false)
	if b.SyncNow() == nil {
		t.Fatal("single resume cleared global pause")
	}
	isolated(5, 6)
	set("all", false)
	checkPause(false, false)
	waitSync(t, b, c, 6)
	if got, err := b.GetGroup(); err != nil || got.Version != 4 || got.MemberID != gb.MemberID || got.Role == group.Admin {
		t.Fatal("resuming changed membership")
	}
	stopB()
	stopC()
}

func TestPauseCLI(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	relay := testrelay.New(t)
	a, cfg, _ := startReplica(t, t.TempDir(), relay, time.Second, 8521)
	b, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	g := addMember(t, a, b)
	id := g.MemberID[:8]
	wrong := t.TempDir()
	for _, lang := range []string{"zh", "en"} {
		i18n.Init(lang)
		run := func(dir string, ok bool, want string, args ...string) {
			t.Helper()
			root := NewRootCmd()
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs(append([]string{"--state-dir", dir, "--local-port", strconv.Itoa(cfg.LocalPort), "--lang", lang}, args...))
			err := root.Execute()
			if err != nil {
				out.WriteString(err.Error())
			}
			if (err == nil) != ok || !strings.Contains(out.String(), want) {
				t.Fatalf("unexpected %s CLI result for %s", lang, args[0])
			}
		}
		run(cfg.StateDir, false, i18n.T("group.pauseUsage"), "devices", "pause")
		for _, arg := range []string{"test-device", id[:7], g.Members[0].ID} {
			run(cfg.StateDir, false, i18n.T("group.pauseTarget"), "devices", "pause", arg)
		}
		run(cfg.StateDir, true, i18n.T("group.paused"), "devices", "pause", id)
		run(wrong, false, "--state-dir", "devices", "resume", id)
		run(wrong, false, "--state-dir", "devices", "pause", "all")
		run(wrong, false, "--state-dir", "devices", "invite")
		run(wrong, false, "--state-dir", "devices", "join")
		run(wrong, false, "--state-dir", "devices", "remove", id)
		run(wrong, false, "--state-dir", "devices", "replace", id)
		run(wrong, false, "--state-dir", "devices", "approve-replacement", id)
		run(cfg.StateDir, false, i18n.T("group.replaceUsage"), "devices", "replace")
		run(cfg.StateDir, false, i18n.T("near.replaceUsage"), "devices", "approve-replacement")
		run(cfg.StateDir, false, i18n.T("group.removeTarget"), "devices", "replace", "all")
		run(cfg.StateDir, false, i18n.T("api.group_join_changed"), "devices", "approve-replacement", id)
		run(wrong, false, "--state-dir", "devices", "leave")
		run(cfg.StateDir, false, i18n.T("group.removeUsage"), "devices", "remove")
		run(cfg.StateDir, false, i18n.T("group.removeTarget"), "devices", "remove", "all")
		run(cfg.StateDir, false, i18n.T("group.leaveAdmin"), "devices", "leave")
		if v, err := a.GetGroup(); err != nil || !v.Members[1].Paused || v.PausedAll {
			t.Fatal("other directory modified preference")
		}
		run(cfg.StateDir, false, i18n.T("api.sync_paused"), "sync")
		run(cfg.StateDir, true, i18n.T("group.pausedAll"), "devices", "pause", "all")
		run(cfg.StateDir, true, i18n.T("group.pauseHeld"), "devices", "resume", id)
		run(cfg.StateDir, true, i18n.T("group.pausedAll"), "status")
		run(cfg.StateDir, true, i18n.T("group.pauseSaved"), "devices", "resume", "all")
		run(cfg.StateDir, true, i18n.T("cli.syncTriggered"), "sync")
	}
	collision := group.Status{State: group.Active, MemberID: "self", Members: []group.Member{{ID: "12345678aa"}, {ID: "12345678ab"}}}
	if pauseTarget(collision, "12345678") != "" || pauseTarget(collision, apiclient.MemberLabel(collision, "12345678aa")) != "12345678aa" {
		t.Fatal("ambiguous short member IDs")
	}
}
