package cmd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/config"
	"tsdo/internal/group"
	"tsdo/internal/proc"
	"tsdo/internal/testrelay"
)

func uninstallCLI(t *testing.T, cfg config.Config, lang, input string, flags ...string) (string, error) {
	t.Helper()
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(input))
	root.SetArgs(append([]string{"uninstall", "--state-dir", cfg.StateDir, "--local-port", strconv.Itoa(cfg.LocalPort), "--lang", lang}, flags...))
	err := root.Execute()
	return out.String(), err
}

func TestUninstallMember(t *testing.T) {
	relay := testrelay.New(t)
	a, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8521)
	b, cfg, _ := startReplica(t, t.TempDir(), relay, time.Second, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal("cannot create group")
	}
	gb := addMember(t, a, b)
	if _, err := b.SetPause(gb, "all", true); err != nil {
		t.Fatal("cannot pause member")
	}
	if _, err := b.CreateTodo("", "unsent", "", 1, ""); err != nil {
		t.Fatal("cannot make local edit")
	}
	if _, err := a.CreateTodo("", "remote", "", 1, ""); err != nil {
		t.Fatal("cannot make control edit")
	}
	ga, before := nearbyState(t, a), snapshot(t, a)
	local := snapshot(t, b)
	if len(local.Todos) != 1 || len(before.Todos) != 1 {
		t.Fatal("expected independent edits")
	}
	for _, tc := range []struct {
		lang  string
		words []string
	}{
		{"zh", []string{"本地待办", "未同步", "原副本证明", "本机退组", "名单", "不会"}},
		{"en", []string{"local todos", "unsynced", "replica proof", "locally", "roster", "unchanged"}},
	} {
		out, err := uninstallCLI(t, cfg, tc.lang, "n\n")
		if err != nil || !strings.Contains(out, cfg.StateDir) {
			t.Error("missing confirmation for selected directory")
		}
		for _, word := range tc.words {
			if !strings.Contains(out, word) {
				t.Error("missing deletion warning", word)
			}
		}
		if !reflect.DeepEqual(local, snapshot(t, b)) || !nearbyState(t, b).CanLeave() {
			t.Fatal("cancelling uninstall stopped or changed the member")
		}
	}
	if out, err := uninstallCLI(t, cfg, "en", "", "--yes"); err != nil || !strings.Contains(out, "unsynced") {
		t.Fatal("ordinary member could not remove its own data")
	}
	if _, err := os.Stat(cfg.StateDir); !os.IsNotExist(err) {
		t.Fatal("member directory still exists")
	}
	if bound, err := proc.Probe(t.Context(), cfg.StateDir, cfg.LocalURL()); err != nil || bound != "" {
		t.Fatal("member still running")
	}
	if !reflect.DeepEqual(ga, nearbyState(t, a)) || !reflect.DeepEqual(before, snapshot(t, a)) {
		t.Fatal("local uninstall changed the remote roster or history")
	}
}

func TestUninstallAdmin(t *testing.T) {
	relay := testrelay.New(t)
	a, ca, _ := startReplica(t, t.TempDir(), relay, 200*time.Millisecond, 8521)
	b, cb, stopB := startReplica(t, t.TempDir(), relay, 200*time.Millisecond, 8621)
	ga, err := a.CreateGroup()
	if err != nil {
		t.Fatal("cannot create group")
	}
	if _, err := a.CreateTodo("", "keep this", "", 1, ""); err != nil {
		t.Fatal("cannot make local edit")
	}
	checkAdmin := func(before group.Status, next string) {
		t.Helper()
		local := snapshot(t, a)
		for _, lang := range []string{"en", "zh"} {
			_, err := uninstallCLI(t, ca, lang, "", "--yes")
			if err == nil || !strings.Contains(err.Error(), "tsdo devices "+next) {
				t.Error("missing actionable administrator guidance", next, lang)
			}
			if g, err := a.GetGroup(); err != nil || !reflect.DeepEqual(g, before) || !reflect.DeepEqual(snapshot(t, a), local) {
				t.Fatal("denied uninstall stopped or changed administrator")
			}
		}
	}
	checkAdmin(ga, "end")
	gb := addMember(t, a, b)
	waitSync(t, a, b, 1)
	stopB()
	ga = nearbyState(t, a)
	checkAdmin(ga, "transfer")
	b, _, _ = startReplica(t, cb.StateDir, relay, 200*time.Millisecond, 8621)
	if _, err := a.ChangeAdmin(ga, "start", gb.MemberID); err != nil {
		t.Fatal("cannot transfer after refused uninstall")
	}
	offer := waitAdminPhase(t, b, "offered")
	if _, err := b.ChangeAdmin(offer, "accept", ga.MemberID); err != nil {
		t.Fatal("cannot accept handoff")
	}
	if !waitRoster(t, a, 3).CanLeave() || !waitRoster(t, b, 3).CanInvite() {
		t.Fatal("transfer did not finish")
	}
}

func TestUninstallKeepData(t *testing.T) {
	relay := testrelay.New(t)
	a, ca, stopA := startReplica(t, t.TempDir(), relay, 250*time.Millisecond, 8521)
	b, cb, stopB := startReplica(t, t.TempDir(), relay, 250*time.Millisecond, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal("cannot create group")
	}
	gb := addMember(t, a, b)
	if _, err := b.CreateTodo("", "shared", "", 1, ""); err != nil {
		t.Fatal("cannot make shared edit")
	}
	waitSync(t, a, b, 1)
	ga := nearbyState(t, a)
	beforeA, beforeB := snapshot(t, a), snapshot(t, b)
	keep := func(cfg config.Config, lang string, stop func()) {
		t.Helper()
		out, err := uninstallCLI(t, cfg, lang, "y\n", "--keep-data")
		if err != nil || !strings.Contains(out, cfg.StateDir) || strings.Contains(out, "unsynced") || strings.Contains(out, "丢失") {
			t.Fatal("keep-data failed or warned about deletion")
		}
		if bound, err := proc.Probe(t.Context(), cfg.StateDir, cfg.LocalURL()); err != nil || bound != "" {
			t.Fatal("keep-data left a running service")
		}
		stop()
	}
	keep(ca, "en", stopA)
	if !reflect.DeepEqual(beforeB, snapshot(t, b)) || !reflect.DeepEqual(gb, nearbyState(t, b)) {
		t.Fatal("stopping admin changed member")
	}
	keep(cb, "zh", stopB)
	a, ca, _ = startReplica(t, ca.StateDir, relay, 250*time.Millisecond, 8521)
	if !reflect.DeepEqual(beforeA, snapshot(t, a)) || !reflect.DeepEqual(ga, nearbyState(t, a)) {
		t.Fatal("lost administrator identity or history on reinstall")
	}
	removed, err := a.RemoveMember(ga, gb.MemberID)
	if err != nil || !removed.CanEnd() {
		t.Fatal("reinstalled administrator could not remove offline member")
	}
	if _, err := a.CreateTodo("", "after removal", "", 1, ""); err != nil {
		t.Fatal("cannot create private edit")
	}
	b, cb, _ = startReplica(t, cb.StateDir, relay, 250*time.Millisecond, 8621)
	got := waitRoster(t, b, removed.Version)
	if got.State != group.Removed || got.MemberID != gb.MemberID || b.SyncNow() == nil || !reflect.DeepEqual(beforeB, snapshot(t, b)) {
		t.Fatal("reinstalled member lost history or regained access")
	}
	if _, err := b.CreateTodo("", "independent", "", 1, ""); err != nil {
		t.Fatal("removed member cannot edit")
	}
	control := snapshot(t, a)
	if _, err := uninstallCLI(t, cb, "zh", "是\n"); err != nil {
		t.Fatal("cannot delete revoked directory")
	}
	if _, err := os.Stat(cb.StateDir); !os.IsNotExist(err) || !reflect.DeepEqual(control, snapshot(t, a)) || !reflect.DeepEqual(removed, nearbyState(t, a)) {
		t.Fatal("local deletion changed the administrator")
	}
	runAdminCLI(t, ca, "en", "n\n", "end")
	if _, err := uninstallCLI(t, ca, "en", "", "--yes"); err == nil {
		t.Fatal("uninstall bypassed explicit end confirmation")
	}
	runAdminCLI(t, ca, "zh", "y\n", "end")
	if _, err := uninstallCLI(t, ca, "zh", "", "--yes"); err != nil {
		t.Fatal("cannot delete ended group")
	}
	if _, err := os.Stat(ca.StateDir); !os.IsNotExist(err) {
		t.Fatal("ended directory remains")
	}
}

func TestUninstallSafety(t *testing.T) {
	relay := testrelay.New(t)
	a, ca, _ := startReplica(t, t.TempDir(), relay, time.Second, 8521)
	b, cb, stopB := startReplica(t, t.TempDir(), relay, time.Second, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal("cannot create group")
	}
	gb := addMember(t, a, b)
	if _, err := b.SetPause(gb, "all", true); err != nil {
		t.Fatal("cannot pause member")
	}
	if _, err := b.CreateTodo("", "local control", "", 1, ""); err != nil {
		t.Fatal("cannot create local edit")
	}
	if _, err := a.CreateTodo("", "other control", "", 1, ""); err != nil {
		t.Fatal("cannot create remote edit")
	}
	beforeA, beforeB := snapshot(t, a), snapshot(t, b)
	ga, gb := nearbyState(t, a), nearbyState(t, b)
	wrong := cb
	wrong.LocalPort = ca.LocalPort
	for _, args := range [][]string{nil, {"--yes"}, {"--yes", "--keep-data"}} {
		if _, err := uninstallCLI(t, wrong, "en", "y\n", args...); err == nil || !strings.Contains(err.Error(), "--local-port") {
			t.Fatal("wrong service binding accepted")
		}
		if !reflect.DeepEqual(snapshot(t, a), beforeA) || !reflect.DeepEqual(snapshot(t, b), beforeB) {
			t.Fatal("wrong port stopped a service or lost an edit")
		}
	}
	stopB()
	// A matching listener acknowledges shutdown but keeps the lease.
	// Run the command with its actual timeout and check the data after recovery.
	lease, err := proc.Acquire(cb.StateDir)
	if err != nil {
		t.Fatal("cannot reserve test replica")
	}
	defer lease.Close()
	var shutdown atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/local/instance":
			io.WriteString(w, lease.ID)
		case r.Method == "POST" && r.URL.Path == "/local/"+lease.ID+"/shutdown":
			shutdown.Store(true)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	timeout := testConfig(t, cb.StateDir, srv.URL)
	if _, err := uninstallCLI(t, timeout, "zh", "", "--yes"); err == nil || !shutdown.Load() || !strings.Contains(err.Error(), "重试") {
		t.Fatal("unconfirmed shutdown did not produce retry guidance")
	}
	srv.Close()
	if err := lease.Close(); err != nil {
		t.Fatal("test lease did not close")
	}
	path := filepath.Join(cb.StateDir, "group.json")
	record, err := os.ReadFile(path)
	if err != nil || len(record) == 0 || os.WriteFile(path, record[:len(record)/2], 0600) != nil {
		t.Fatal("directory lost during shutdown timeout")
	}
	for _, flags := range [][]string{nil, {"--yes"}} {
		if _, err := uninstallCLI(t, cb, "en", "y\n", flags...); err == nil || !strings.Contains(err.Error(), "group records") {
			t.Fatal("unreadable group did not block uninstall")
		}
	}
	if os.WriteFile(path, record, 0600) != nil {
		t.Fatal("cannot restore test fixture")
	}
	b, _, _ = startReplica(t, cb.StateDir, relay, time.Second, 8621)
	if !reflect.DeepEqual(ga, nearbyState(t, a)) || !reflect.DeepEqual(gb, nearbyState(t, b)) ||
		!reflect.DeepEqual(snapshot(t, b), beforeB) || !reflect.DeepEqual(snapshot(t, a), beforeA) {
		t.Fatal("unsafe uninstall changed membership or history")
	}
}

// Change the selection while the user is reading the confirmation prompt.
type beforeConfirmation func()

func (f beforeConfirmation) Read(p []byte) (int, error) {
	f()
	return copy(p, "y\n"), io.EOF
}

func TestUninstallReplacedDirectory(t *testing.T) {
	base := t.TempDir()
	first, second := filepath.Join(base, "first"), filepath.Join(base, "second")
	a, ca, stopA := startLocal(t, first)
	b, _, stopB := startLocal(t, second)
	if _, err := b.CreateTodo("", "unrelated", "", 1, ""); err != nil {
		t.Fatal("cannot create unrelated edit")
	}
	beforeA, beforeB := snapshot(t, a), snapshot(t, b)
	stopA()
	stopB()
	moved := filepath.Join(base, "moved")
	root := NewRootCmd()
	root.SetArgs([]string{"uninstall", "--lang", "en", "--state-dir", first, "--local-port", strconv.Itoa(ca.LocalPort)})
	root.SetOut(io.Discard)
	root.SetIn(beforeConfirmation(func() {
		if os.Rename(first, moved) != nil || os.Rename(second, first) != nil {
			t.Fatal("cannot switch test directories")
		}
	}))
	if err := root.Execute(); err == nil {
		t.Fatal("confirmation for one directory deleted a different replica")
	}
	a, _, _ = startLocal(t, moved)
	b, _, _ = startLocal(t, first)
	if !reflect.DeepEqual(beforeA, snapshot(t, a)) || !reflect.DeepEqual(beforeB, snapshot(t, b)) {
		t.Fatal("directory replacement lost data")
	}
}

func TestUninstallReplacedService(t *testing.T) {
	for _, keep := range []bool{true, false} {
		cfg, stop := serveReplica(t, t.TempDir(), "127.0.0.1:0")
		root := NewRootCmd()
		args := []string{"uninstall", "--state-dir", cfg.StateDir, "--local-port", strconv.Itoa(cfg.LocalPort)}
		if keep {
			args = append(args, "--keep-data")
		}
		root.SetArgs(args)
		root.SetOut(io.Discard)
		var replacement string
		root.SetIn(beforeConfirmation(func() {
			stop()
			serveReplica(t, cfg.StateDir, strings.TrimPrefix(cfg.LocalURL(), "http://"))
			replacement, _ = proc.Probe(t.Context(), cfg.StateDir, cfg.LocalURL())
		}))
		if err := root.Execute(); err == nil {
			t.Fatal("stale prompt applied to a restarted service")
		}
		if bound, err := proc.Probe(t.Context(), cfg.StateDir, cfg.LocalURL()); err != nil || bound == "" || bound != replacement {
			t.Fatal("uninstall stopped a replacement service")
		}
	}
}

func TestUninstallKeepTransfer(t *testing.T) {
	relay := testrelay.New(t)
	a, ca, stopA := startReplica(t, t.TempDir(), relay, 250*time.Millisecond, 8521)
	b, cb, stopB := startReplica(t, t.TempDir(), relay, 250*time.Millisecond, 8621)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal("cannot create group")
	}
	gb := addMember(t, a, b)
	if _, err := b.CreateTodo("", "before transfer", "", 1, ""); err != nil {
		t.Fatal("cannot create edit")
	}
	waitSync(t, a, b, 1)
	beforeA, beforeB := snapshot(t, a), snapshot(t, b)
	ga, err := a.ChangeAdmin(nearbyState(t, a), "start", gb.MemberID)
	if err != nil {
		t.Fatal("cannot start transfer")
	}
	offer := waitAdminPhase(t, b, "offered")
	for _, cfg := range []config.Config{ca, cb} {
		if _, err := uninstallCLI(t, cfg, "zh", "", "--yes"); err == nil || !strings.Contains(err.Error(), "转交进度") {
			t.Fatal("unresolved handoff did not block deletion")
		}
	}
	if !reflect.DeepEqual(ga, nearbyState(t, a)) || !reflect.DeepEqual(offer, nearbyState(t, b)) {
		t.Fatal("refused uninstall changed the offer")
	}
	for _, cfg := range []config.Config{ca, cb} {
		if _, err := uninstallCLI(t, cfg, "en", "", "--keep-data", "--yes"); err != nil {
			t.Fatal("cannot keep transfer in progress")
		}
	}
	stopA()
	stopB()
	a, _, _ = startReplica(t, ca.StateDir, relay, 250*time.Millisecond, 8521)
	b, _, _ = startReplica(t, cb.StateDir, relay, 250*time.Millisecond, 8621)
	if !reflect.DeepEqual(ga, nearbyState(t, a)) || !reflect.DeepEqual(offer, nearbyState(t, b)) ||
		!reflect.DeepEqual(beforeA, snapshot(t, a)) || !reflect.DeepEqual(beforeB, snapshot(t, b)) {
		t.Fatal("reinstall lost the original offer or local data")
	}
	if _, err := b.ChangeAdmin(offer, "accept", ga.MemberID); err != nil {
		t.Fatal("cannot accept original offer")
	}
	if !waitRoster(t, a, 3).CanLeave() || !waitRoster(t, b, 3).CanInvite() {
		t.Fatal("failed to transfer after reinstall")
	}
}

func TestUninstallRoleChanged(t *testing.T) {
	a, cfg, _ := startLocal(t, t.TempDir())
	root := NewRootCmd()
	root.SetArgs([]string{"uninstall", "--state-dir", cfg.StateDir, "--local-port", strconv.Itoa(cfg.LocalPort)})
	root.SetOut(io.Discard)
	root.SetIn(beforeConfirmation(func() {
		if _, err := a.CreateGroup(); err != nil {
			t.Fatal("cannot create group during confirmation")
		}
	}))
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "devices end") || !nearbyState(t, a).CanEnd() {
		t.Fatal("stale confirmation bypassed a new role")
	}
}
