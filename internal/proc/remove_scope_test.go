package proc

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/reminder"
)

func removalFixture(t *testing.T) (string, string, *core.Core) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("TSDO_REMINDER_DIR", filepath.Join(root, "reminders"))
	dir := filepath.Join(root, "data")
	if os.Mkdir(dir, 0700) != nil {
		t.Fatal("fixture directory")
	}
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal("fixture state")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal("loopback unavailable")
	}
	defer ln.Close()
	return dir, "http://" + ln.Addr().String(), c
}

func addForeign(t *testing.T, dir, kind string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(kind))
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal("foreign fixture")
	}
	switch kind {
	case "child":
		if os.Mkdir(p, 0700) != nil {
			t.Fatal("nested replica")
		}
		if _, err := core.Open(p); err != nil {
			t.Fatal("nested identity")
		}
		lease, err := Acquire(p)
		if err != nil {
			t.Fatal("nested lease")
		}
		t.Cleanup(func() { lease.Close() })
	case "link", "ops/link", "logs/server.log":
		if os.Symlink(t.TempDir(), p) != nil {
			t.Skip("cannot make directory link")
		}
	case "reminder-alias":
		link := filepath.Join(t.TempDir(), "alias")
		if os.Symlink(dir, link) != nil {
			t.Skip("cannot make directory link")
		}
		t.Setenv("TSDO_REMINDER_DIR", filepath.Join(link, "not-yet-created"))
	case "same":
		t.Setenv("TSDO_REMINDER_DIR", dir)
	case "parent":
		t.Setenv("TSDO_REMINDER_DIR", filepath.Dir(dir))
	case "aliased-lock":
		if os.Link(filepath.Join(dir, "state.json"), filepath.Join(dir, lockName)) != nil {
			t.Skip("cannot make hard link")
		}
	case "logs/foreign", "maintenance", "unknown":
		if os.Mkdir(p, 0700) != nil {
			t.Fatal("unknown directory")
		}
	default:
		if os.WriteFile(p, []byte("synthetic"), 0600) != nil {
			t.Fatal("foreign file")
		}
	}
}

func TestUninstallScope(t *testing.T) {
	for _, kind := range []string{"child", "nested/deep/state.json", "logs/foreign", "tsdo", "tsdo.exe", "bin/another",
		"ops/tsdo", "installation.json", "install.lock", "maintenance", "unknown", "tsnet/opaque", "pending.json",
		"logs/pending.lock", "link", "ops/link", "logs/server.log", "same", "parent", "reminder-alias", "aliased-lock"} {
		t.Run(kind, func(t *testing.T) {
			dir, base, _ := removalFixture(t)
			addForeign(t, dir, kind)
			if _, err := PrepareUninstall(t.Context(), dir, base, false); err == nil {
				t.Error("accepted ambiguous deletion scope")
			}
			keep, err := PrepareUninstall(t.Context(), dir, base, true)
			if err != nil || keep.Run(time.Second) != nil {
				t.Fatal("ambiguous tree prevented keep-data")
			}
		})
	}
}

func TestUninstallScopeChanges(t *testing.T) {
	for _, stage := range []string{"after prompt", "under lease"} {
		for _, change := range []string{"child", "reminder-alias", "installation.json", "same-identity-bytes", "local-action"} {
			t.Run(stage+"/"+change, func(t *testing.T) {
				dir, base, c := removalFixture(t)
				u, err := PrepareUninstall(t.Context(), dir, base, false)
				if err != nil {
					t.Fatal("preflight")
				}
				path := filepath.Join(dir, "state.json")
				switch change {
				case "same-identity-bytes":
					data, err := os.ReadFile(path)
					if err != nil || os.Rename(path, dir+".prior") != nil || os.WriteFile(path, data, 0600) != nil {
						t.Fatal("exchange identity")
					}
				case "local-action":
					b := reminder.Binding{Scope: c.Scope(), ID: reminder.NewID(), Digest: reminder.NewID() + reminder.NewID()}
					if _, err := reminder.ForReplica(dir).Prepare(b, "end", 0); err != nil {
						t.Fatal("client fixture")
					}
				default:
					addForeign(t, dir, change)
				}
				if stage == "after prompt" {
					err = u.checkRemovable()
				} else {
					err = u.removeStopped()
				}
				if err == nil {
					t.Fatal("stale selection allowed")
				}
				if _, err := os.Stat(path); err != nil {
					t.Fatal("lost original state")
				}
			})
		}
	}
}

func TestUninstallSibling(t *testing.T) {
	dir, base, _ := removalFixture(t)
	sibling := dir + "-other"
	if os.Mkdir(sibling, 0700) != nil {
		t.Fatal("sibling")
	}
	if _, err := core.Open(sibling); err != nil {
		t.Fatal("other replica")
	}
	lease, err := Acquire(sibling)
	if err != nil {
		t.Fatal("other lease")
	}
	defer lease.Close()
	u, err := PrepareUninstall(t.Context(), dir, base, false)
	if err != nil || u.Run(time.Second) != nil {
		t.Fatal("sibling prevented removal")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("selected replica still present")
	}
	if _, err := core.ReadState(filepath.Join(sibling, "state.json")); err != nil {
		t.Fatal("lost sibling")
	}
	if _, err := os.Stat(os.Getenv("TSDO_REMINDER_DIR")); !os.IsNotExist(err) {
		t.Fatal("inspection created a reminder store")
	}
}
