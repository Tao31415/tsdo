package cmd

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"tsdo/internal/model"
	"tsdo/internal/netx"

	"tsdo/internal/config"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/proc"
)

func isolatedConfig(t *testing.T, dir string) config.Config {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal("listener")
	}
	defer l.Close()
	return config.Config{StateDir: dir, LocalPort: l.Addr().(*net.TCPAddr).Port, Lang: "en"}
}

func offlineCommand(cfg config.Config, input io.Reader, args ...string) (string, error) {
	r := NewRootCmd()
	var b bytes.Buffer
	r.SetOut(&b)
	r.SetErr(&b)
	r.SetIn(input)
	if cfg.StateDir != "" {
		args = append(args, "--state-dir", cfg.StateDir)
	}
	if cfg.LocalPort != 0 {
		args = append(args, "--local-port", strconv.Itoa(cfg.LocalPort))
	}
	r.SetArgs(append(args, "--lang", cfg.Lang))
	err := r.Execute()
	return b.String(), err
}
func maintenance(cfg config.Config, action string) (string, error) {
	return offlineCommand(cfg, strings.NewReader("yes\n"), "maintenance", action)
}

func TestMaintenanceLifecycle(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			a, cfg, stop := startLocal(t, t.TempDir())
			b, _, _ := startLocal(t, t.TempDir())
			cfg.Lang = lang
			if _, err := a.CreateTodo("", "before", "", 1, ""); err != nil {
				t.Fatal("fixture")
			}
			out, err := maintenance(cfg, "enter")
			if err != nil || !strings.Contains(out, "active") {
				t.Fatal("cannot activate maintenance")
			}
			stop()
			if _, err = b.CreateTodo("", "other", "", 1, ""); err != nil {
				t.Fatal("blocked sibling")
			}
			if _, err := core.Open(cfg.StateDir); err == nil {
				t.Fatal("opened writer")
			}
			if lease, err := proc.Acquire(cfg.StateDir); err == nil {
				lease.Close()
				t.Fatal("started while active")
			}
			if _, err := proc.PrepareUninstall(t.Context(), cfg.StateDir, cfg.LocalURL(), false); err == nil {
				t.Fatal("allowed removal")
			}
			if _, err := proc.PrepareUninstall(t.Context(), cfg.StateDir, cfg.LocalURL(), true); err != nil {
				t.Fatal("blocked keep-data")
			}
			if _, err := proc.BindReplacement(t.Context(), cfg.StateDir, cfg.LocalURL()); err != nil {
				t.Fatal("compatible update refused")
			}
			other := isolatedConfig(t, cfg.StateDir)
			if _, err := offlineCommand(other, strings.NewReader(""), "ls"); err == nil {
				t.Fatal("maintenance bypass")
			}
			if _, err := maintenance(cfg, "enter"); err != nil {
				t.Fatal("active not idempotent")
			}
			if _, err := offlineCommand(cfg, strings.NewReader(""), "doctor"); err != nil {
				t.Fatal("offline doctor")
			}
			state := filepath.Join(cfg.StateDir, "state.json")
			saved, _ := os.ReadFile(state)
			os.WriteFile(state, []byte(`{"node_id":"other","created_at":"2020-01-01T00:00:00Z"}`), 0600)
			if _, err := maintenance(cfg, "exit"); err == nil {
				t.Fatal("different identity")
			}
			os.WriteFile(state, saved, 0600)
			if _, err := maintenance(cfg, "exit"); err != nil {
				t.Fatal("exit")
			}
			if p, err := proc.Probe(t.Context(), cfg.StateDir, cfg.LocalURL()); err != nil || p != "" {
				t.Fatal("exit restarted service")
			}
			if c, err := core.Open(cfg.StateDir); err != nil || len(c.Snapshot().Todos) != 1 {
				t.Fatal("lost history")
			}
		})
	}
}

func TestMaintenancePending(t *testing.T) {
	dir := t.TempDir()
	if _, err := core.Open(dir); err != nil {
		t.Fatal(err)
	}
	lease, err := proc.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/local/instance" {
			io.WriteString(w, lease.ID)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	cfg := testConfig(t, dir, srv.URL)
	if _, err := maintenance(cfg, "enter"); err == nil {
		t.Fatal("unconfirmed stop")
	}
	if out, err := maintenance(cfg, "status"); err != nil || !strings.Contains(out, "pending") {
		t.Fatal("missing pending")
	}
	srv.Close()
	lease.Close()
	if _, err := maintenance(cfg, "exit"); err == nil {
		t.Fatal("exited pending")
	}
	if _, err := maintenance(cfg, "enter"); err != nil {
		t.Fatal("resume after stopped")
	}
	marker := filepath.Join(dir, "maintenance", "record.json")
	os.WriteFile(marker, []byte("{"), 0600)
	if _, err := maintenance(cfg, "exit"); err == nil {
		t.Fatal("exited damaged")
	}
	if _, err := maintenance(cfg, "recover"); err != nil {
		t.Fatal("recover")
	}
	if _, err := maintenance(cfg, "exit"); err != nil {
		t.Fatal("exit after recovery")
	}
}

type onConfirm func()

func (fn onConfirm) Read(b []byte) (int, error) { fn(); return copy(b, "yes\n"), io.EOF }

func TestMaintenanceSelection(t *testing.T) {
	dir := t.TempDir()
	if _, err := core.Open(dir); err != nil {
		t.Fatal(err)
	}
	cfg := isolatedConfig(t, dir)
	t.Setenv("TSDO_STATE_DIR", dir)
	t.Setenv("TSDO_LOCAL_PORT", strconv.Itoa(cfg.LocalPort))
	for _, args := range [][]string{nil, {"--state-dir", dir}, {"--local-port", "42"}, {"--state-dir", dir, "--local-port", "42", "--local-port", "42"}, {"--state-dir", dir, "--state-dir", dir, "--local-port", "42"}, {"--state-dir=", "--local-port", "42"}, {"--state-dir", dir, "--local-port", "0"}} {
		if _, err := offlineCommand(config.Config{}, strings.NewReader("yes\n"), append([]string{"maintenance", "enter"}, args...)...); err == nil {
			t.Fatal("ambiguous selection")
		}
	}
	for _, replace := range []bool{true, false} {
		called := false
		var lease *proc.Lease
		_, err := offlineCommand(cfg, onConfirm(func() {
			called = true
			if replace {
				path := filepath.Join(t.TempDir(), "original")
				if os.Rename(dir, path) != nil || os.CopyFS(dir, os.DirFS(path)) != nil {
					t.Fatal("fixture swap")
				}
			} else {
				var e error
				lease, e = proc.Acquire(dir)
				if e != nil {
					t.Fatal(e)
				}
			}
		}), "maintenance", "enter")
		if lease != nil {
			lease.Close()
		}
		if !called || err == nil {
			t.Fatal("confirmation not bound to instance and directory")
		}
		if _, err := os.Lstat(filepath.Join(dir, "maintenance")); !os.IsNotExist(err) {
			t.Fatal("published stale selection")
		}
	}
}

func TestMaintenanceExclusiveExit(t *testing.T) {
	cfg := isolatedConfig(t, t.TempDir())
	c, err := core.Open(cfg.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance(cfg, "enter"); err != nil {
		t.Fatal("enter")
	}
	path := filepath.Join(cfg.StateDir, "ops", c.NodeID()+".jsonl")
	if os.WriteFile(path, []byte("{"), 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err := maintenance(cfg, "exit"); err == nil {
		t.Fatal("ignored history")
	}
	if _, err := maintenance(cfg, "status"); err != nil {
		t.Fatal("lost maintenance")
	}
	if os.Truncate(path, 0) != nil || os.Chmod(path, 0400) != nil {
		t.Fatal("fixture")
	}
	if _, err := maintenance(cfg, "exit"); err == nil {
		t.Fatal("read-only log")
	}
	if os.Chmod(path, 0600) != nil {
		t.Fatal("fixture")
	}
	if _, err := maintenance(cfg, "exit"); err != nil {
		t.Fatal("complete exit")
	}
}

func TestMaintenancePortConflict(t *testing.T) {
	dir := t.TempDir()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal("fixture")
	}
	defer l.Close()
	cfg := testConfig(t, dir, "http://"+l.Addr().String())
	cfg.SyncInterval = time.Second
	if err := runServer(cfg); err == nil {
		t.Fatal("occupied port accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); !os.IsNotExist(err) {
		t.Fatal("port conflict created identity")
	}
}

func TestMaintenanceDoctor(t *testing.T) {
	cfg := isolatedConfig(t, t.TempDir())
	check := func(want int) {
		t.Helper()
		_, err := offlineCommand(cfg, strings.NewReader(""), "doctor")
		if ExitCode(err) != want {
			t.Fatalf("doctor exit %d want %d", ExitCode(err), want)
		}
	}
	check(1)
	ops := filepath.Join(cfg.StateDir, "ops")
	if os.Mkdir(ops, 0700) != nil || os.WriteFile(filepath.Join(ops, "old.jsonl"), []byte("{"), 0600) != nil {
		t.Fatal("fixture")
	}
	check(2)
	if os.Remove(filepath.Join(ops, "old.jsonl")) != nil {
		t.Fatal("fixture")
	}
	if os.WriteFile(filepath.Join(cfg.StateDir, "state.json"), []byte(`{"node_id":"old","created_at":"2020-01-01T00:00:00Z"}`), 0600) != nil {
		t.Fatal("fixture")
	}
	check(0)
	if os.WriteFile(filepath.Join(cfg.StateDir, "state.json"), []byte(`{"format":3,"node_id":{"value":"old"},"created_at":"2020-01-01T00:00:00Z"}`), 0600) != nil {
		t.Fatal("future format")
	}
	check(2)
	if _, err := os.Stat(filepath.Join(cfg.StateDir, "server.lock")); !os.IsNotExist(err) {
		t.Fatal("doctor created lock")
	}
}

func TestOfflineProtection(t *testing.T) {
	for _, kind := range []string{"upgradeRequired", "history", "control", "state"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			c, err := core.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = c.Mutate(model.KindTodoCreate, "item", map[string]any{"title": "example"}); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "state.json")
			data := []byte("{")
			if kind == "history" {
				file = filepath.Join(dir, "ops", c.NodeID()+".jsonl")
				original, _ := os.ReadFile(file)
				data = append(original, data...)
			} else if kind == "control" {
				file = filepath.Join(dir, "submissions.pending")
			} else if kind == "upgradeRequired" {
				data = []byte(`{"node_id":"old","created_at":"2020-01-01T00:00:00Z"}`)
			}
			if os.WriteFile(file, data, 0600) != nil {
				t.Fatal("fixture")
			}
			var contacted atomic.Bool
			cl, cfg, stop := startReplicaWithNetwork(t, dir, "", time.Second, 8421, func() model.NodeInfo { return model.NodeInfo{} }, func(context.Context, netx.TailcatConfig) *netx.TailcatNet { contacted.Store(true); return nil })
			h, err := cl.GetHealth()
			if err != nil || h.Protection != kind || h.Net.Mode != "local" || contacted.Load() {
				t.Fatal("missing offline status")
			}
			snap, err := cl.Snapshot()
			if err != nil || len(snap.Todos) != 1 {
				t.Fatal("verified history unavailable")
			}
			for _, path := range []string{"/todos", "/lists", "/group/create", "/group/rebuild", "/sync/now", "/submissions", "/submissions/id/end"} {
				resp, e := cl.HC.Post(cl.Base+path, "application/json", strings.NewReader("{}"))
				if e != nil || resp.StatusCode != 409 {
					t.Fatal("unprotected endpoint", path)
				}
				resp.Body.Close()
			}
			if _, err = offlineCommand(cfg, strings.NewReader(""), "status"); err != nil {
				t.Fatal("status unavailable")
			}
			stop()
			if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, data) {
				t.Fatal("evidence changed")
			}
			for _, name := range []string{"group", "group.json", "tailcat.json", "submissions.jsonl"} {
				if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
					t.Fatal("offline startup wrote", name)
				}
			}
		})
	}
}

func TestMaintenanceGuard(t *testing.T) {
	dir := t.TempDir()
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	g := group.New(dir, c.NodeID())
	g.SetWriteGuard(c.ReserveWrite)
	release, err := c.ReserveWrite()
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, e := g.Create(); result <- e }()
	release(true)
	if err := <-result; err == nil {
		t.Fatal("group write after uncertain append")
	}
	if _, err := os.Lstat(filepath.Join(dir, "group.json")); !os.IsNotExist(err) {
		t.Fatal("group record written")
	}
	if _, err := c.Mutate(model.KindListCreate, "x", map[string]any{"name": "x"}); err == nil {
		t.Fatal("local write after uncertainty")
	}
}

func TestMaintenanceDamagedWitness(t *testing.T) {
	for _, what := range []string{"missing", "copied", "conflict", "future", "missing-main"} {
		t.Run(what, func(t *testing.T) {
			cfg := oldReplica(t)
			if _, err := maintenance(cfg, "enter"); err != nil {
				t.Fatal("enter")
			}
			base := filepath.Join(cfg.StateDir, "maintenance")
			w := filepath.Join(base, "identity.json")
			r := filepath.Join(base, "record.json")
			switch what {
			case "missing":
				os.Remove(w)
			case "copied":
				dup := t.TempDir()
				if os.CopyFS(dup, os.DirFS(cfg.StateDir)) != nil {
					t.Fatal("copy")
				}
				cfg.StateDir = dup
			case "conflict":
				second := oldReplica(t)
				if _, err := maintenance(second, "enter"); err != nil {
					t.Fatal("second")
				}
				raw, _ := os.ReadFile(filepath.Join(second.StateDir, "maintenance", "record.json"))
				os.WriteFile(r, raw, 0600)
			case "future":
				os.WriteFile(r, []byte(`{"Data":{"Witness":{"Format":999}}}`), 0600)
			case "missing-main":
				if os.Remove(r) != nil {
					t.Fatal("remove fixture")
				}
				if _, err := maintenance(cfg, "recover"); err != nil {
					t.Fatal("missing main recover")
				}
				if _, err := maintenance(cfg, "exit"); err != nil {
					t.Fatal("exit")
				}
				return
			}
			for _, action := range []string{"recover", "enter", "exit"} {
				if _, err := maintenance(cfg, action); err == nil {
					t.Fatal("bypassed conflicting evidence")
				}
			}
			if _, err := core.Open(cfg.StateDir); err == nil {
				t.Fatal("unprotected")
			}
		})
	}
}

func TestOfflineProtectionRuntime(t *testing.T) {
	for _, kind := range []string{"control", "local", "remote", "new-source"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			c, e := core.Open(dir)
			if e != nil {
				t.Fatal("fixture")
			}
			if _, e = c.Mutate(model.KindListCreate, "known", map[string]any{"name": "before"}); e != nil {
				t.Fatal("seed")
			}
			if r := c.ReceiveOps([]model.Op{{Node: "peer", Seq: 1, Kind: model.KindTodoCreate, Target: "remote", Fields: map[string]any{"title": "original"}}}); r.Applied != 1 {
				t.Fatal("remote seed")
			}
			transport := make(chan context.Context, 1)
			cl, _, stop := startReplicaWithNetwork(t, dir, "", time.Hour, 8421, func() model.NodeInfo { return model.NodeInfo{} }, func(ctx context.Context, cfg netx.TailcatConfig) *netx.TailcatNet {
				transport <- ctx
				return netx.NewTailcat(ctx, cfg)
			})
			defer stop()
			ctx := <-transport
			if h, err := cl.GetHealth(); err != nil || h.Protection != "" || ctx.Err() != nil {
				t.Fatal("healthy startup")
			}
			path := filepath.Join(dir, "submissions.pending")
			if kind != "control" {
				n := map[string]string{"local": c.NodeID(), "remote": "peer", "new-source": "unexpected"}[kind]
				path = filepath.Join(dir, "ops", n+".jsonl")
			}
			old, err := os.ReadFile(path)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal("fixture")
			}
			if os.WriteFile(path, []byte("{"), 0600) != nil {
				t.Fatal("fault")
			}
			h, e := cl.GetHealth()
			if e != nil || h.Protection == "" || h.Net.Mode != "local" {
				t.Fatal("runtime damage ignored")
			}
			select {
			case <-ctx.Done():
			case <-time.After(3 * time.Second):
				t.Fatal("transport still active")
			}
			if old == nil {
				os.Remove(path)
			} else {
				os.WriteFile(path, old, 0600)
			}
			h, e = cl.GetHealth()
			if e != nil || h.Protection == "" {
				t.Fatal("protection did not latch")
			}
			snap, e := cl.Snapshot()
			if e != nil || len(snap.Lists) != 1 || len(snap.Todos) != 1 {
				t.Fatal("lost local projection")
			}
			for _, url := range []string{"/lists", "/sync/now", "/group/create"} {
				res, err := cl.HC.Post(cl.Base+url, "application/json", strings.NewReader("{}"))
				if err != nil || res.StatusCode != 409 {
					t.Fatal("write after protection")
				}
				res.Body.Close()
			}
		})
	}
}
