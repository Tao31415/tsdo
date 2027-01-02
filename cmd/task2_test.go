package cmd

import (
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"

	"tsdo/internal/i18n"
)

func TestCLIValidatesBeforeListCreation(t *testing.T) {
	prev := i18n.Current()
	t.Cleanup(func() { i18n.Init(string(prev)) })
	dir := t.TempDir()
	cl, cfg, stop := startLocal(t, dir)
	defer stop()
	run := func(lang string, args ...string) error {
		root := NewRootCmd()
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)
		root.SetArgs(append([]string{"--state-dir", dir, "--local-port", fmt.Sprint(cfg.LocalPort), "--lang", lang}, args...))
		return root.Execute()
	}
	for _, lang := range []string{"en", "zh"} {
		before := snapshot(t, cl)
		err := run(lang, "add", "bad date", "--list", "not created", "--due", "2026-01-01T01:00:00.00000000001Z")
		if err == nil || !strings.Contains(err.Error(), i18n.T("api.invalid_due")) || !reflect.DeepEqual(snapshot(t, cl), before) {
			t.Fatal("date rejection missing or created a list")
		}
		if err := run(lang, "add", "large", "--list", "not created", "--notes", strings.Repeat("n", 1<<20)); err == nil || !strings.Contains(err.Error(), "1 MiB") || !reflect.DeepEqual(snapshot(t, cl), before) {
			t.Fatal("size rejection missing or created a list")
		}
	}
	if err := run("en", "add", "item", "--list", "fresh", "--priority", "0"); err != nil {
		t.Fatal("valid add failed")
	}
	initial := snapshot(t, cl)
	if len(initial.Lists) != 1 || len(initial.Todos) != 1 || initial.Todos[0].Str("list_id") != initial.Lists[0].ID || initial.Vector[initial.Node] != 2 {
		t.Fatal("creation missing or duplicated")
	}
	id := initial.Todos[0].ID
	if err := run("en", "edit", id, "--list", "other", "--due", "invalid"); err == nil || !reflect.DeepEqual(snapshot(t, cl), initial) {
		t.Fatal("failed move created a list")
	}
	if err := run("zh", "edit", id, "--list", "other", "--title", "changed"); err != nil {
		t.Fatal("valid move failed")
	}
	moved := snapshot(t, cl)
	if len(moved.Lists) != 2 || moved.Vector[moved.Node] != 4 || moved.Todos[0].Str("list_id") != moved.Lists[1].ID || moved.Todos[0].Str("title") != "changed" {
		t.Fatal("wrong move target")
	}
	if err := run("zh", "edit", id, "--list", "other", "--title", " changed "); err != nil || !reflect.DeepEqual(moved, snapshot(t, cl)) {
		t.Fatal("no-op wrote a new operation")
	}
	for _, args := range [][]string{{"done", id}, {"list", "rename", "other", "renamed"}, {"rm", id}, {"restore", id}, {"list", "rm", "fresh"}} {
		if err := run("en", args...); err != nil {
			t.Fatalf("command %s failed", args[0])
		}
	}
	final := snapshot(t, cl)
	if len(final.Lists) != 1 || len(final.Todos) != 1 || !final.Todos[0].Bool("done") || final.Lists[0].Str("name") != "renamed" || final.Vector[final.Node] != 9 {
		t.Fatal("wrong final state or operation count")
	}
}
