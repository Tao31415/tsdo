package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
)

func inputCLI(t *testing.T) (*apiclient.Client, func(string, ...string) (string, error)) {
	t.Helper()
	prev := i18n.Current()
	t.Cleanup(func() { i18n.Init(string(prev)) })
	dir := t.TempDir()
	cl, cfg, stop := startLocal(t, dir)
	t.Cleanup(stop)
	return cl, func(lang string, args ...string) (string, error) {
		root := NewRootCmd()
		var buf bytes.Buffer
		root.SetOut(&buf)
		root.SetErr(&buf)
		root.SetIn(strings.NewReader("y\n"))
		root.SetArgs(append([]string{"--state-dir", dir, "--local-port", fmt.Sprint(cfg.LocalPort), "--lang", lang}, args...))
		err := root.Execute()
		return buf.String(), err
	}
}

func TestInputCLISelection(t *testing.T) {
	cl, run := inputCLI(t)
	one, err := cl.CreateList("Work")
	if err != nil {
		t.Fatal("fixture")
	}
	if got, err := findListByRef(cl, "Work"); err != nil || got.ID != one.ID || got.EntityVersion != one.EntityVersion {
		t.Fatal("unique name lost version")
	}
	if _, err := findListByRef(cl, "absent"); err == nil {
		t.Fatal("missing list accepted")
	}
	if _, err := findListByRef(cl, "WORK"); err == nil || !strings.Contains(err.Error(), one.ID) {
		t.Error("case-only selection needs explicit ID")
	}
	two, _ := cl.CreateList("work")
	three, _ := cl.CreateList("Work")
	inbox, _ := cl.CreateList("Inbox")
	other, _ := cl.CreateList("INBOX")
	before := snapshot(t, cl)
	for _, lang := range []string{"en", "zh"} {
		for _, tc := range []struct {
			ref string
			ids []string
		}{{"Work", []string{one.ID, two.ID, three.ID}}, {"", []string{inbox.ID, other.ID}}} {
			_, err := run(lang, "add", "item", "--list", tc.ref)
			for _, id := range tc.ids {
				if err == nil || !strings.Contains(err.Error(), id) || !strings.Contains(err.Error(), i18n.T("api.list_ambiguous")) {
					t.Error("missing localized candidate and full ID")
					break
				}
			}
		}
		if _, err := run(lang, "add", "item", "--list", strings.Repeat("f", 25)); err == nil {
			t.Error("missing full ID treated as new name")
		}
	}
	if !reflect.DeepEqual(snapshot(t, cl), before) {
		t.Fatal("selection wrote data")
	}
	for _, id := range []string{one.ID, three.ID} {
		if _, err := run("en", "add", "selected", "--list", id); err != nil {
			t.Fatal("exact ID failed")
		}
	}
	s := snapshot(t, cl)
	if len(s.Todos) != 2 || s.Todos[0].Str("list_id") == s.Todos[1].Str("list_id") {
		t.Fatal("different IDs collapsed")
	}
	if _, err := resolveTodo(cl, ""); err == nil {
		t.Error("empty prefix")
	}
	if _, err := resolveTodo(cl, s.Todos[0].ID[:1]); err == nil || !strings.Contains(err.Error(), s.Todos[0].ID) || !strings.Contains(err.Error(), s.Todos[1].ID) {
		t.Error("ambiguous todo needs IDs")
	}
	if e, err := resolveTodo(cl, s.Todos[0].ID[:24]); err != nil || e.EntityVersion != s.Todos[0].EntityVersion {
		t.Error("unique prefix lost version")
	}
}

func TestInputCLIFiles(t *testing.T) {
	cl, run := inputCLI(t)
	dir := t.TempDir()
	file := func(name, data string) string {
		p := filepath.Join(dir, name)
		if os.WriteFile(p, []byte(data), 0600) != nil {
			t.Fatal("write fixture")
		}
		return p
	}
	title := file("title", "\u0085\ufefffirst\r\nsecond\n")
	notes := file("notes", "\ufeffn\r\n\x00\u2028\n")
	list := file("list", "  Work\n")
	bad := file("bad", "\xff")
	for _, lang := range []string{"zh", "en"} {
		for _, args := range [][]string{
			{"add", "a", "--title-file", title}, {"add", "a", "--notes=", "--notes-file", notes},
			{"add", "a", "--list=", "--list-file", list}, {"add", "a", "--notes-file="},
			{"add", "a", "--notes-file", bad}, {"add", "a", "--list-file", list, "--list-file", list},
			{"edit", "missing", "--title=", "--title-file", title},
		} {
			out, err := run(lang, args...)
			if err == nil || strings.Contains(out+fmt.Sprint(err), dir) {
				t.Error("conflicting or invalid input accepted or leaked path")
			}
		}
	}
	if len(snapshot(t, cl).Vector) != 0 {
		t.Fatal("bad input wrote data")
	}
	args := []string{"add", "--title-file", title, "--notes-file", notes, "--list-file", list}
	out, err := run("en", append(args, "--preview")...)
	re := regexp.MustCompile("[0-9a-f]{64}")
	digest := re.FindString(out)
	if err != nil || digest == "" || !strings.Contains(out, `\ufeff`) || !strings.Contains(out, `\r\n`) || !strings.Contains(out, `\x00`) || strings.Contains(out, dir) {
		t.Fatal("preview must show invisible text without paths")
	}
	if len(snapshot(t, cl).Vector) != 0 {
		t.Fatal("preview wrote data")
	}
	if _, err := run("zh", append(args, "--expect-digest", strings.Repeat("0", 64))...); err == nil || len(snapshot(t, cl).Vector) != 0 {
		t.Fatal("digest mismatch accepted")
	}
	if _, err := run("zh", append(args, "--expect-digest", digest)...); err != nil {
		t.Fatal("confirmed input rejected")
	}
	s := snapshot(t, cl)
	if len(s.Todos) != 1 || len(s.Lists) != 1 || s.Lists[0].Str("name") != "Work" || s.Todos[0].Str("title") != "\ufefffirst\r\nsecond" || s.Todos[0].Str("notes") != "\ufeffn\r\n\x00\u2028\n" {
		t.Fatal("text changed")
	}
	if _, err := run("en", "edit", s.Todos[0].ID, "--list-file", file("move", "Next\n"), "--notes-file", file("empty", "")); err != nil {
		t.Fatal("file move failed")
	}
	after := snapshot(t, cl)
	if len(after.Lists) != 2 || after.Todos[0].Str("list_id") == s.Lists[0].ID || after.Todos[0].Str("notes") != "" {
		t.Fatal("empty supplied notes or move lost")
	}
}

func TestInputCLIUnassigned(t *testing.T) {
	cl, run := inputCLI(t)
	list, _ := cl.CreateList("Gone")
	item, _ := cl.CreateTodo(list.ID, "orphan", "", 1, "")
	done, _ := cl.CreateTodo(list.ID, "complete", "", 1, "")
	if _, err := cl.PatchTodo(done.ID, map[string]any{"done": true}); err != nil {
		t.Fatal("done fixture")
	}
	if err := cl.DeleteList(list.ID); err != nil {
		t.Fatal("delete fixture")
	}
	for _, lang := range []string{"en", "zh"} {
		out, err := run(lang, "ls", "--unassigned")
		if err != nil || !strings.Contains(out, "orphan") || strings.Contains(out, "complete") {
			t.Fatal("unassigned filter")
		}
		if out, err = run(lang, "ls", "--unassigned", "--all"); err != nil || !strings.Contains(out, "complete") {
			t.Fatal("all unassigned")
		}
		if _, err = run(lang, "ls", "--list=", "--unassigned"); err == nil {
			t.Fatal("contradictory filters")
		}
		if lang == "en" {
			if _, err = cl.CreateList("Gone"); err != nil {
				t.Fatal("same name fixture")
			}
		}
	}
	if _, err := run("zh", "edit", item.ID, "--notes", "still here"); err != nil {
		t.Fatal("edit orphan")
	}
	if s := snapshot(t, cl); len(s.Lists) != 1 || s.Todos[0].Str("list_id") != list.ID || s.Todos[0].Assignment != "deleted" {
		t.Fatal("orphan retargeted")
	}
}
