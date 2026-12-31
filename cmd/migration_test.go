package cmd

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"time"

	"tsdo/internal/config"
	"tsdo/internal/i18n"
	"tsdo/internal/testrelay"
)

func TestMigrationCLI(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			relay := testrelay.New(t)
			a, _, stopA := startReplica(t, t.TempDir(), relay, time.Hour, 8421)
			b, cfgB, _ := startReplica(t, t.TempDir(), relay, time.Hour, 8521)
			c, cfgC, _ := startReplica(t, t.TempDir(), relay, time.Hour, 8621)
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			addMember(t, a, b)
			old := addMember(t, a, c)
			stopA()
			before, err := b.GetGroup()
			if err != nil {
				t.Fatal(err)
			}
			fresh, err := b.RebuildGroup(before)
			if err != nil {
				t.Fatal(err)
			}
			i18n.Init(lang)
			run := func(cfg config.Config, action, input string, wantErr bool, want ...string) string {
				t.Helper()
				root := NewRootCmd()
				var out bytes.Buffer
				root.SetIn(strings.NewReader(input))
				root.SetOut(&out)
				root.SetErr(&out)
				args := []string{"devices", "--lang", lang, "--state-dir", cfg.StateDir, "--local-port", strconv.Itoa(cfg.LocalPort)}
				root.SetArgs(append(args, strings.Fields(action)...))
				err := root.Execute()
				if (err != nil) != wantErr {
					t.Fatal("unexpected command result", action, err)
				}
				if err != nil {
					out.WriteString(err.Error())
				}
				for _, key := range want {
					if !strings.Contains(out.String(), i18n.T(key)) {
						t.Fatal("missing feedback", action, key)
					}
				}
				return out.String()
			}
			run(cfgB, "", "", false, "migration.open")
			run(cfgC, "", "", false, "migration.input")
			run(cfgC, "migrate invalid", "", true, "group.usage")
			run(cfgC, "migrate", "bad\n", true, "api.group_migration")
			wrong := cfgC
			wrong.StateDir = t.TempDir()
			run(wrong, "migrate", "", true, "--state-dir")
			for pass := 0; pass < 2; pass++ {
				entry := strings.Split(strings.TrimSpace(run(cfgB, "open-migration", "", false, "migration.share")), "\n")
				input := entry[len(entry)-1]
				if len(input) < 64 {
					t.Fatal("missing private entry")
				}
				if strings.Contains(run(cfgC, "migrate", input+"\n", false, "migration.ready", old.MemberID, fresh.ID, old.ID), input) {
					t.Fatal("echoed private input")
				}
				run(cfgB, "approve-migration", "n\n", false, "migration.warning", "group.cancelled", old.MemberID, fresh.ID, old.ID)
				run(cfgC, "confirm-migration", "y\n", true, "api.group_migration_waiting")
				if pass == 0 {
					run(cfgC, "cancel-migration", "", false, "migration.closed")
					continue
				}
				run(cfgB, "approve-migration", "y\n", false, "migration.warning", "migration.approved")
				for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
					status, err := c.GetGroup()
					if err != nil || status.Migration == nil || time.Now().After(deadline) {
						t.Fatal("signed grant was not delivered")
					}
					if status.Migration.Approved {
						label := i18n.T("migration.redeemBy", status.Migration.ExpiresAt.Local().Format("15:04:05"))
						run(cfgC, "", "", false, "migration.received", label)
						run(cfgB, "", "", false, "migration.approved", label)
						break
					}
				}
				run(cfgC, "confirm-migration", "\n", false, "migration.warning", "group.cancelled", old.MemberID, fresh.ID, old.ID)
				if g, err := c.GetGroup(); err != nil || g.ID != old.ID {
					t.Fatal("default yes")
				}
				run(cfgC, "confirm-migration", "y\n", false, "migration.done")
			}
			if g, err := c.GetGroup(); err != nil || g.ID != fresh.ID || g.MemberID == old.MemberID || len(g.Members) != 2 {
				t.Fatal("migration not committed")
			}
		})
	}
}

func TestMigrationHandoffCLI(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			relay := testrelay.New(t)
			a, _, stopA := startReplica(t, t.TempDir(), relay, time.Second, 8421)
			b, cfgB, stopB := startReplica(t, t.TempDir(), relay, 200*time.Millisecond, 8521)
			d, cfgD, _ := startReplica(t, t.TempDir(), relay, 200*time.Millisecond, 8621)
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			old := addMember(t, a, b)
			stopA()
			if _, err := b.RebuildGroup(old); err != nil {
				t.Fatal(err)
			}
			next := addMember(t, b, d)
			runAdminCLI(t, cfgB, lang, "y\n", "transfer", next.MemberID[:8])
			waitAdminPhase(t, d, "offered")
			runAdminCLI(t, cfgD, lang, "y\n", "accept-transfer")
			if !waitRoster(t, d, 3).CanHostMigration || waitRoster(t, b, 3).CanHostMigration {
				t.Fatal("incorrect migration authority")
			}
			stopB()
			out := runAdminCLI(t, cfgD, lang, "")
			if !strings.Contains(out, i18n.T("migration.open")) {
				t.Fatal("missing successor action")
			}
			runAdminCLI(t, cfgD, lang, "", "open-migration")
			if current, err := d.GetGroup(); err != nil || current.Migration == nil || current.Migration.Source != old.ID {
				t.Fatal("missing prior group")
			}
			runAdminCLI(t, cfgD, lang, "", "cancel-migration")
		})
	}
}
