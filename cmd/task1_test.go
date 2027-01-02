package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tsdo/internal/config"
	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
	"tsdo/internal/proc"
)

func TestProtectedReplicaRefusesWritableStartupAndRemoval(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, kind := range []string{"legacy", "history", "control"} {
		for _, lang := range []string{"en", "zh"} {
			t.Run(kind+"-"+lang, func(t *testing.T) {
				dir := t.TempDir()
				c, err := core.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = c.Mutate(model.KindTodoCreate, "item", map[string]any{"title": "private input"}); err != nil {
					t.Fatal(err)
				}
				var name, key string
				switch kind {
				case "legacy":
					name = "state.json"
					key = "cli.err.upgradeRequired"
				case "history":
					name = filepath.Join("ops", c.NodeID()+".jsonl")
					key = "cli.err.history"
				case "control":
					name = "submissions.pending"
					key = "cli.err.control"
				}
				path := filepath.Join(dir, name)
				content := []byte("{")
				if kind == "legacy" {
					content = []byte(`{"node_id":"old","created_at":"2026-12-29T00:00:00Z"}`)
				}
				if err := os.WriteFile(path, content, 0600); err != nil {
					t.Fatal(err)
				}
				i18n.Init(lang)
				want := i18n.T(key)
				if want == key || want == "" {
					t.Fatal("missing translation")
				}
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal("loopback unavailable")
				}
				cfg := config.Config{StateDir: dir, Lang: lang, LocalPort: ln.Addr().(*net.TCPAddr).Port}
				ln.Close()
				if _, err = core.Open(dir); err == nil {
					t.Fatal("protected replica obtained writable core")
				}
				if _, err = proc.PrepareUninstall(t.Context(), dir, cfg.LocalURL(), false); err == nil || err.Error() != want {
					t.Fatal("destructive preflight did not report protection")
				}
				root := NewRootCmd()
				root.SetArgs([]string{"doctor", "--lang", lang, "--state-dir", dir})
				var out bytes.Buffer
				root.SetOut(&out)
				root.SetErr(io.Discard)
				err = root.Execute()
				if kind == "legacy" {
					if err != nil || !strings.Contains(out.String(), want) {
						t.Fatal("legacy inspection did not explain upgrade")
					}
				} else if err == nil || err.Error() != want {
					t.Fatal("doctor accepted unverified evidence")
				}
				if strings.Contains(out.String(), "private input") {
					t.Fatal("diagnosis exposed business content")
				}
				if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, content) {
					t.Fatal("inspection rewrote original material")
				}
			})
		}
	}
}

func TestControlRestartAndIsolation(t *testing.T) {
	dir := t.TempDir()
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Mutate(model.KindTodoCreate, "item", map[string]any{"title": "body"}); err != nil {
		t.Fatal(err)
	}
	before := c.Log.Prefixes(c.Vector())[c.NodeID()]
	sub := c.Hub.Subscribe()
	defer c.Hub.Unsubscribe(sub)
	req := control.Request{ID: "private-submission", Digest: "private-digest", Replica: "original", Generation: "one", CreatedAt: time.Unix(1700000000, 0).UTC(), Plan: control.Plan{Version: 1, Normalization: 1, Steps: []control.PlanStep{{Index: 1, Kind: "todo.update", Target: "item", Fields: map[string]bool{"title": true}, Preconditions: map[string]string{"entity_version": "v0"}}}}}
	if _, err := c.Control.Begin(req); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sub:
		t.Fatal("local control event reached SSE")
	default:
	}
	again, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := again.Control.Lookup(req.ID); err != nil || got.Version != 1 {
		t.Fatal("startup did not replay local control")
	}
	ops, more := again.Log.OpsSince(nil, 100)
	if more || len(ops) != 1 || before != again.Log.Prefixes(again.Vector())[c.NodeID()] {
		t.Fatal("control record changed sync history")
	}
	for _, obj := range []any{ops, again.Snapshot(), again.Nodes()} {
		b, err := json.Marshal(obj)
		if err != nil || bytes.Contains(b, []byte(req.ID)) || bytes.Contains(b, []byte(req.Digest)) {
			t.Fatal("control data leaked into business view")
		}
	}
	if b, err := os.ReadFile(again.Control.Path()); err != nil || bytes.Contains(b, []byte("body")) {
		t.Fatal("business content reached control journal")
	}
	if err := os.Truncate(again.Control.Path(), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Open(dir); !errors.Is(err, control.ErrProtected) {
		t.Fatal("opened with truncated control log")
	}
}

func TestDoctorDoesNotInitializeReplica(t *testing.T) {
	dir := t.TempDir()
	root := NewRootCmd()
	root.SetArgs([]string{"doctor", "--state-dir", dir})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	_ = root.Execute()
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("read-only doctor initialized a replica")
	}
}
