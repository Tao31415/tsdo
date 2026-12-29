package cmd

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/api"
	"tsdo/internal/config"
	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/proc"
)

func testConfig(t *testing.T, dir, base string) config.Config {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return config.Config{StateDir: dir, LocalPort: port}
}

func TestUnverifiedPort(t *testing.T) {
	dir := t.TempDir()
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var writes atomic.Int32
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writes.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true,"node":"` + c.NodeID() + `"}`))
	}))
	defer foreign.Close()
	cfg := testConfig(t, dir, foreign.URL)
	if _, err := ensureClient(cfg); err == nil {
		t.Error("accepted an unrelated listener with a matching origin")
	}
	if err := stopServer(cfg, false, 50*time.Millisecond); err == nil {
		t.Error("reported an unconfirmed stop as success")
	}
	if writes.Load() != 0 {
		t.Error("sent a side effect to an unverified listener")
	}
}

// Serve the same loopback API as the production server without starting a
// real tailnet. Both the directory lock and HTTP listener are real.
func serveReplica(t *testing.T, dir, addr string) (config.Config, func()) {
	t.Helper()
	lease, err := proc.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t, dir, "http://"+ln.Addr().String())
	a := api.New(c, nil, "test", nil)
	srv := &http.Server{Handler: a.LocalMux(lease.ID)}
	done := make(chan struct{})
	var once sync.Once
	stop := func() {
		once.Do(func() {
			if err := srv.Shutdown(context.Background()); err != nil {
				t.Error(err)
			}
			if err := lease.Close(); err != nil {
				t.Error(err)
			}
			close(done)
		})
		<-done
	}
	a.SetShutdown(stop)
	go func() { srv.Serve(ln) }()
	t.Cleanup(stop)
	return cfg, stop
}

func TestReplicaPortReuse(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	cfg, stop := serveReplica(t, a, "127.0.0.1:0")
	first, err := ensureClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.CreateTodo("", "first", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	// A copy of the NodeID, hostname and even a stale lock file must not
	// convince a client using a second directory that it owns this listener.
	for _, name := range []string{"state.json", "server.lock"} {
		data, err := os.ReadFile(filepath.Join(a, name))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(b, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	wrong := cfg
	wrong.StateDir = b
	if _, err = ensureClient(wrong); err == nil {
		t.Fatal("accepted copied directory")
	}
	if err = stopServer(wrong, true, time.Second); err == nil {
		t.Fatal("stopped wrong server")
	}
	if _, err = proc.Acquire(a); err == nil {
		t.Fatal("second writer admitted")
	}
	if got, err := first.GetTodos("", true); err != nil || len(got) != 1 {
		t.Fatalf("original changed: %v", err)
	}
	other, stopOther := serveReplica(t, b, "127.0.0.1:0")
	if _, err = ensureClient(wrong); err == nil {
		t.Fatal("two running replicas confused")
	}
	if cl, err := ensureClient(other); err != nil || cl.Base == first.Base {
		t.Fatal("could not bind second client", err)
	}
	stopOther()
	if err := stopServer(cfg, true, time.Second); err != nil {
		t.Fatal(err)
	}
	stop()
	reused, _ := serveReplica(t, b, fmt.Sprintf("127.0.0.1:%d", cfg.LocalPort))
	second, err := ensureClient(reused)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = first.CreateTodo("", "stale", "", 1, ""); err == nil {
		t.Fatal("stale client wrote after port reuse")
	}
	for _, endpoint := range []string{first.EventURL(), first.Base + "/web/", first.Base + "/shutdown", cfg.LocalURL() + "/shutdown"} {
		method := "GET"
		if strings.HasSuffix(endpoint, "/shutdown") {
			method = "POST"
		}
		req, _ := http.NewRequest(method, endpoint, nil)
		res, err := first.HC.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusPreconditionFailed {
			t.Fatalf("stale endpoint %s = %d", endpoint, res.StatusCode)
		}
	}
	if got, err := second.GetTodos("", true); err != nil || len(got) != 0 {
		t.Fatal("new replica changed", err)
	}
	if _, err = second.CreateTodo("", "second", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	reopened, _ := serveReplica(t, a, "127.0.0.1:0")
	cl, err := ensureClient(reopened)
	if err != nil {
		t.Fatal(err)
	}
	todos, err := cl.GetTodos("", true)
	if err != nil || len(todos) != 1 || todos[0].Str("title") != "first" {
		t.Fatal("lost original history", err)
	}
}

func TestStopRequiresConfirmedExit(t *testing.T) {
	for _, tc := range []string{"rejected", "still-serving", "listener-gone-writer-active", "redirect", "probe-timeout"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := core.Open(dir); err != nil {
				t.Fatal(err)
			}
			lease, err := proc.Acquire(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer lease.Close()
			var posts atomic.Int32
			var ln net.Listener
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					if tc == "probe-timeout" {
						<-r.Context().Done()
						return
					}
					io.WriteString(w, lease.ID)
					return
				}
				if r.URL.Path != "/local/"+lease.ID+"/shutdown" {
					t.Error("unexpected request")
					return
				}
				posts.Add(1)
				switch tc {
				case "rejected":
					w.WriteHeader(503)
				case "redirect":
					http.Redirect(w, r, "/local/instance", http.StatusTemporaryRedirect)
				case "listener-gone-writer-active":
					w.Header().Set("Connection", "close")
					ln.Close()
				}
			})
			server := httptest.NewUnstartedServer(handler)
			ln = server.Listener
			server.Start()
			defer server.Close()
			cfg := testConfig(t, dir, server.URL)
			if err := stopServer(cfg, false, 180*time.Millisecond); err == nil {
				t.Fatal("unverified stop succeeded")
			}
			want := int32(1)
			if tc == "probe-timeout" {
				want = 0
			}
			if posts.Load() != want {
				t.Errorf("shutdown attempts = %d", posts.Load())
			}
			if _, err := os.Stat(filepath.Join(dir, "state.json")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUninstallDirectoryChecks(t *testing.T) {
	for _, tc := range []string{"legacy", "keep", "unknown-group", "broken-state", "bad-node", "state-missing", "state-extended", "wrong-port", "wrong-directory", "shutdown-rejected", "removing", "starting"} {
		t.Run(tc, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "data")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			c, err := core.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = c.Mutate(model.KindTodoCreate, "offline", map[string]any{"title": "preserve"}); err != nil {
				t.Fatal(err)
			}
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			cfg := testConfig(t, dir, "http://"+ln.Addr().String())
			ln.Close()
			write := func(name, body string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			args := []string{"uninstall", "--yes"}
			switch tc {
			case "keep":
				args = append(args, "--keep-data")
				write("group.json", "unreadable")
			case "unknown-group":
				write("group.json", "{")
			case "broken-state":
				write("state.json", "{")
			case "bad-node":
				write("state.json", `{"node_id":"..","created_at":"2026-12-29T00:00:00Z"}`)
			case "state-extended":
				write("state.json", `{"node_id":"first","created_at":"2026-12-29T00:00:00Z","group":null}`)
			case "state-missing":
				if err = os.Remove(filepath.Join(dir, "state.json")); err != nil {
					t.Fatal(err)
				}
			case "wrong-port":
				active, _ := serveReplica(t, dir, "127.0.0.1:0")
				if active.LocalPort == cfg.LocalPort {
					t.Skip("OS reassigned the same ephemeral port")
				}
			case "wrong-directory":
				other, _ := serveReplica(t, t.TempDir(), "127.0.0.1:0")
				cfg.LocalPort = other.LocalPort
				defer func() {
					if _, e := ensureClient(other); e != nil {
						t.Error(e)
					}
				}()
			case "shutdown-rejected":
				l, err := proc.Acquire(dir)
				if err != nil {
					t.Fatal(err)
				}
				defer l.Close()
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method == "GET" {
						io.WriteString(w, l.ID)
						return
					}
					w.WriteHeader(503)
				}))
				defer srv.Close()
				cfg = testConfig(t, dir, srv.URL)
			case "removing":
				write("remove.lock", "")
			case "starting":
				write("start.lock", "")
			}
			root := NewRootCmd()
			root.SetArgs(append(args, "--state-dir", dir, "--local-port", strconv.Itoa(cfg.LocalPort), "--lang", "en"))
			err = root.Execute()
			if tc == "legacy" {
				if err != nil {
					t.Fatal(err)
				}
				if _, err = os.Stat(dir); !os.IsNotExist(err) {
					t.Fatal("old standalone directory not removed")
				}
				return
			}
			if (err == nil) != (tc == "keep") {
				t.Fatalf("unexpected uninstall result %v", err)
			}
			data, err := os.ReadFile(filepath.Join(dir, "ops", c.NodeID()+".jsonl"))
			if err != nil || !strings.Contains(string(data), "preserve") {
				t.Fatal("lost local changes", err)
			}
		})
	}
}
