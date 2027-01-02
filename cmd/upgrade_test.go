package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tsdo/internal/config"
	"tsdo/internal/core"
	"tsdo/internal/persist"
	"tsdo/internal/proc"
)

func oldReplica(t *testing.T) config.Config {
	t.Helper()
	dir := t.TempDir()
	if os.Mkdir(filepath.Join(dir, "ops"), 0700) != nil || os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{"node_id":"old","created_at":"2020-01-01T00:00:00.000000001Z"}`), 0600) != nil {
		t.Fatal("fixture")
	}
	if os.WriteFile(filepath.Join(dir, "ops", "old.jsonl"), []byte(`{"node":"old","seq":1,"hlc":{"wall":1,"counter":1},"kind":"todo.create","target":"original","fields":{"title":"local"}}`+"\n"), 0600) != nil {
		t.Fatal("row")
	}
	return isolatedConfig(t, dir)
}

func TestUpgradeFormatCommand(t *testing.T) {
	for _, mode := range []string{"direct", "maintenance", "running", "cancel", "changed", "invalid", "no-ops"} {
		t.Run(mode, func(t *testing.T) {
			cfg := oldReplica(t)
			dir := cfg.StateDir
			path := filepath.Join(dir, "ops", "old.jsonl")
			before, _ := os.ReadFile(path)
			var in io.Reader = strings.NewReader("yes\n")
			switch mode {
			case "maintenance":
				cfg.Lang = "zh"
				if _, err := maintenance(cfg, "enter"); err != nil {
					t.Fatal("maintenance")
				}
			case "running":
				_, cfg, _ = startLocal(t, dir)
			case "cancel":
				in = strings.NewReader("no\n")
			case "changed":
				in = onConfirm(func() {
					if os.WriteFile(path, append(before, before...), 0600) != nil {
						t.Fatal("fixture")
					}
				})
			case "invalid":
				for _, flags := range [][]string{{"--state-dir", dir}, {"--local-port", "42"}, {"--resume", "--resume"}, {"--resume=false"}, {"--yes"}, {"--all"}} {
					if _, err := offlineCommand(cfg, strings.NewReader("yes\n"), append([]string{"upgrade-format"}, flags...)...); err == nil {
						t.Fatal("unexpected authorization")
					}
				}
				return
			case "no-ops":
				if os.Remove(path) != nil || os.Remove(filepath.Dir(path)) != nil {
					t.Fatal("fixture")
				}
			}
			_, err := offlineCommand(cfg, in, "upgrade-format")
			if mode == "cancel" || mode == "changed" {
				if err == nil {
					t.Fatal("stale consent")
				}
				if _, e := os.Lstat(filepath.Join(dir, "upgrade")); !os.IsNotExist(e) {
					t.Fatal("published on cancel")
				}
				return
			}
			if err != nil {
				t.Fatal("upgrade failed")
			}
			if _, err := offlineCommand(cfg, strings.NewReader("yes\n"), "upgrade-format"); err == nil {
				t.Fatal("authorized twice")
			}
			if _, err := offlineCommand(cfg, strings.NewReader(""), "upgrade-format", "--resume"); err != nil {
				t.Fatal("lost completion")
			}
			if mode == "maintenance" {
				if _, err := core.Open(dir); err == nil {
					t.Fatal("automatic exit")
				}
				if _, err := maintenance(cfg, "exit"); err != nil {
					t.Fatal("explicit exit")
				}
			}
			if mode != "no-ops" {
				got, _ := os.ReadFile(path)
				if !bytes.Equal(got, before) {
					t.Fatal("rewritten legacy history")
				}
			}
			if b, e := proc.Probe(t.Context(), dir, cfg.LocalURL()); e != nil || b != "" {
				t.Fatal("unexpected restart")
			}
			cl, after, stop := startLocal(t, dir)
			if _, err := cl.CreateTodo("", "after", "", 1, ""); err != nil {
				t.Fatal("new operation")
			}
			stop()
			c, err := core.Open(dir)
			want := uint64(3)
			if mode == "no-ops" {
				want = 2
			}
			if err != nil || c.NodeID() != "old" || c.Vector()["old"] != want {
				t.Fatal("continuity")
			}
			rows, err := c.History()
			if err != nil || len(rows) != 1 || rows[0].Completed() != 2 {
				t.Fatal("receipt continuity")
			}
			if _, err := proc.BindReplacement(t.Context(), dir, after.LocalURL()); err != nil {
				t.Fatal("replacement")
			}
			if _, err := proc.PrepareUninstall(t.Context(), dir, after.LocalURL(), false); err != nil {
				t.Fatal("uninstall preflight")
			}
		})
	}
}

func TestUpgradeFormatDoctor(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			cfg := oldReplica(t)
			cfg.Lang = lang
			diagnose := func(code int, fresh bool) {
				t.Helper()
				out, err := offlineCommand(cfg, strings.NewReader(""), "doctor")
				if ExitCode(err) != code {
					t.Fatalf("doctor exit %d, want %d", ExitCode(err), code)
				}
				if strings.Contains(strings.ReplaceAll(out, "upgrade-format --resume", ""), "upgrade-format") != fresh {
					t.Fatal("unexpected first-upgrade advice")
				}
			}
			diagnose(0, true)
			if _, err := os.Lstat(filepath.Join(cfg.StateDir, "server.lock")); !os.IsNotExist(err) {
				t.Fatal("first offline inspection created a lock")
			}
			// An old identity alone does not imply a new grant is available.
			if os.Mkdir(filepath.Join(cfg.StateDir, "upgrade"), 0700) != nil {
				t.Fatal("incomplete preparation fixture")
			}
			diagnose(2, false)
			if os.WriteFile(filepath.Join(cfg.StateDir, "ops", "old.jsonl"), []byte("{"), 0600) != nil {
				t.Fatal("history fixture")
			}
			diagnose(2, false)
		})
	}
}

func TestInspectStoppedLegacyLock(t *testing.T) {
	dir := oldReplica(t).StateDir
	path := filepath.Join(dir, "server.lock")
	if _, err := persist.Identity(path); !os.IsNotExist(err) {
		t.Fatal("missing lock was not reported as absent")
	}
	check := func() {
		t.Helper()
		v, err := proc.InspectStopped(dir)
		if err != nil || v.Code() != 0 || v.Reason() != "upgradeRequired" {
			t.Fatal("expected a healthy legacy replica")
		}
	}
	check()
	lease, err := proc.Acquire(dir)
	if err != nil {
		t.Fatal("acquire lock")
	}
	defer lease.Close()
	if _, err := proc.InspectStopped(dir); err == nil {
		t.Fatal("inspection ignored the active writer")
	}
	if lease.Close() != nil {
		t.Fatal("release lock")
	}
	check()
	bad := oldReplica(t).StateDir
	if os.Mkdir(filepath.Join(bad, "server.lock"), 0700) != nil {
		t.Fatal("invalid lock fixture")
	}
	if _, err := proc.InspectStopped(bad); err == nil {
		t.Fatal("invalid lock treated as absent")
	}
}
