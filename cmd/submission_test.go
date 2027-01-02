package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"tsdo/internal/control"
	"tsdo/internal/i18n"
	"tsdo/internal/reminder"
)

// Never let a real CLI exercised in this package use the user's ledger.
func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "tsdo-test-reminders-*")
	if err != nil {
		panic("isolated ledger unavailable")
	}
	if os.Setenv("TSDO_REMINDER_DIR", root) != nil {
		panic("cannot select isolated ledger")
	}
	code := m.Run()
	if os.RemoveAll(root) != nil {
		code = 1
	}
	os.Exit(code)
}

func TestSubmissionCLI(t *testing.T) {
	prev := i18n.Current()
	t.Cleanup(func() { i18n.Init(string(prev)) })
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TSDO_REMINDER_DIR", filepath.Join(t.TempDir(), "client"))
			cl, cfg, stop := startLocal(t, dir)
			defer stop()
			run := func(input string, expectErr bool, args ...string) string {
				t.Helper()
				cmd := NewRootCmd()
				var out bytes.Buffer
				cmd.SetIn(strings.NewReader(input))
				cmd.SetOut(&out)
				cmd.SetErr(io.Discard)
				cmd.SetArgs(append([]string{"--state-dir", dir, "--local-port", fmt.Sprint(cfg.LocalPort), "--lang", lang}, args...))
				if err := cmd.Execute(); (err != nil) != expectErr {
					t.Fatalf("command %s unexpected error status %t", args[0], err != nil)
				}
				return out.String()
			}
			run("", false, "add", "marker", "--list", "first")
			data := snapshot(t, cl)
			id := data.Todos[0].ID
			run("", false, "rm", id)
			run("", false, "list", "rm", "first")
			if !strings.Contains(run("", false, "deleted"), id) || !strings.Contains(run("", false, "show", id), "marker") {
				t.Fatal("missing deleted item")
			}
			run("", true, "restore", id)
			run("", false, "restore", id, "--list", "second")
			page, err := cl.History("")
			if err != nil || len(page.Entries) != 4 || page.Entries[0].Completed != 3 {
				t.Fatal("incomplete restore plan")
			}
			stamp := page.Entries[0].ID
			if !strings.Contains(run("", false, "submissions"), stamp) || !strings.Contains(run("", false, "submissions", "show", stamp), "3/3") {
				t.Fatal("missing history")
			}
			s := reminder.ForReplica(dir)
			rows, err := s.List()
			if err != nil || len(rows) != 0 {
				t.Fatal("confirmed action left reminder")
			}
			scope, err := cl.Scope()
			if err != nil {
				t.Fatal("scope")
			}
			b := reminder.Binding{Scope: scope, ID: reminder.NewID(), Digest: strings.Repeat("1", 64)}
			x, err := s.Prepare(b, "send", 0)
			if err != nil {
				t.Fatal("prepare")
			}
			x, err = s.Mark(x)
			if err != nil {
				t.Fatal("mark")
			}
			run("", false, "pending", "mute", x.Action().Local)
			if strings.Contains(run("", false, "pending"), b.ID) || !strings.Contains(run("", false, "pending", "--all"), b.ID) {
				t.Fatal("mute")
			}
			run("", false, "pending", "unmute", x.Action().Local)
			warning := "Clearing does not cancel it"
			if lang == "zh" {
				warning = "清理不能取消请求"
			}
			for _, answer := range []string{"n\n", "", "yes\n"} {
				if out := run(answer, true, "pending", "forget", x.Action().Local); !strings.Contains(out, warning) || !strings.Contains(out, x.ID) || !strings.Contains(run("", false, "pending"), x.ID) {
					t.Fatal("unclear warning or cleared without explicit confirmation")
				}
			}
			run("y\n", false, "pending", "end", x.Action().Local)
			r, err := cl.Submission(x.ID)
			if err != nil || r.State != control.StateEnded || !r.Plan.NoPlan || strings.Contains(run("", false, "pending"), x.ID) {
				t.Fatal("unknown end not bound")
			}
			other := b
			other.Generation = reminder.NewID()
			legacy, err := s.Prepare(other, "end", 0)
			if err != nil {
				t.Fatal("fixture reminder")
			}
			if out := run("y\n", true, "pending", "end", legacy.Action().Local); strings.Contains(out, i18n.T("sub.confirmEnd")) || !strings.Contains(out, i18n.T("sub.other")) {
				t.Error("off-scope action offered for execution")
			}
			if out := run("y\n", false, "pending", "forget", legacy.Action().Local); !strings.Contains(out, warning) || strings.Contains(run("", false, "pending", "--all"), other.Generation) {
				t.Fatal("local-only confirmation failed")
			}

			for range 16 {
				if _, err := cl.CreateList("page-test"); err != nil {
					t.Fatal("page fixture")
				}
			}
			first := run("", false, "submissions")
			actual, err := cl.History("")
			if err != nil || len(actual.Entries) != 20 || actual.Next == "" || !strings.Contains(first, "--cursor "+actual.Next) {
				t.Fatal("missing CLI continuation")
			}
			pos := -1
			for _, v := range actual.Entries {
				at := strings.Index(first, v.ID)
				if at <= pos {
					t.Fatal("CLI changed the displayed order")
				}
				pos = at
			}
			second := run("", false, "submissions", "--cursor", actual.Next)
			if !strings.Contains(second, page.Entries[3].ID) || strings.Contains(second, "--cursor") {
				t.Fatal("wrong last page")
			}
			if _, err := cl.CreateList("another"); err != nil {
				t.Fatal("fixture")
			}
			run("", true, "submissions", "--cursor", actual.Next)
			run("", true, "submissions", "--cursor", "")
			run("", true, "submissions", "--cursor", actual.Next, "--cursor", actual.Next)
			var table bytes.Buffer
			writeHistory(&table, []control.Summary{
				{ID: "first", Generation: "a", State: control.StateEnded, UpdatedAt: time.Unix(50, 0)},
				{ID: "second", Generation: "b", State: control.StateEnded, UpdatedAt: time.Unix(50, 0)},
				{ID: "third", Generation: "c", State: control.StateNotExecuted, Version: 2, Completed: 1, Total: 3},
			})
			lines := strings.Split(strings.TrimSpace(table.String()), "\n")
			if len(lines) != 4 || !strings.HasPrefix(lines[1], "first") || !strings.HasPrefix(lines[2], "second") ||
				!strings.Contains(lines[3], "1/3") || !strings.HasSuffix(lines[3], map[string]string{"en": "Time unknown", "zh": "时间未知"}[lang]) {
				t.Fatal("history order, progress or unknown-time label")
			}
		})
	}
}
