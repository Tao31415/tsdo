package opstore

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"tsdo/internal/model"
)

func TestPrefixesAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	open := func() *Log {
		t.Helper()
		l, err := Open(dir, false)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := open()
	one := model.Op{Node: "legacy", Seq: 1, Kind: model.KindTodoCreate, Target: "item", Fields: map[string]any{"priority": 1}}
	if err := l.Append(one); err != nil {
		t.Fatal(err)
	}
	first := l.Prefixes(l.Vector())
	if len(first) != 1 || first["legacy"] == "" {
		t.Fatal("missing prefix")
	}
	one.Seq = 2
	if err := l.Append(one); err != nil {
		t.Fatal(err)
	}
	second := l.Prefixes(l.Vector())
	if maps.Equal(first, second) {
		t.Fatal("prefix did not advance")
	}
	replayed := open()
	if !maps.Equal(first, replayed.Prefixes(model.VectorClock{"legacy": 1})) || !maps.Equal(second, replayed.Prefixes(replayed.Vector())) {
		t.Fatal("log replay changed the digest")
	}
	if len(replayed.Prefixes(model.VectorClock{"legacy": 3, "unknown": 1})) != 0 {
		t.Fatal("invented a digest for missing history")
	}
}

func TestInspectClassifiesStablePendingInvalidAndUnknownFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name+".jsonl"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	op := `{"id":"n1:1","node":"n1","seq":1,"hlc":{"wall":1,"counter":0,"node":"n1"},"kind":"todo.create","target":"t"}`
	write("n1", op+"\n")
	l, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		want FileState
	}{
		{"n1", FileStable},
		{"missing", FileMissing},
	} {
		r, err := l.Inspect(tc.name)
		if err != nil || r.State != tc.want {
			t.Fatalf("%s report = %+v, err=%v", tc.name, r, err)
		}
	}
	write("pending", strings.Replace(op, `"node":"n1"`, `"node":"pending"`, 1))
	write("invalid", op+"\nnot-json\n")
	write("n3", `{"id":"n3:2","node":"n3","seq":2,"hlc":{"wall":1,"counter":0,"node":"n3"},"kind":"todo.create","target":"t"}`+"\n")
	for _, tc := range []struct {
		name string
		want FileState
	}{
		{"pending", FilePending},
		{"invalid", FileInvalid},
		{"n3", FileUnknown},
	} {
		r, err := l.Inspect(tc.name)
		if err != nil || r.State != tc.want {
			t.Fatalf("%s report = %+v, err=%v", tc.name, r, err)
		}
	}
}

const (
	firstLine  = `{"node":"a","seq":1,"hlc":{"wall":1,"counter":0},"kind":"todo.create","target":"item","fields":{"title":"one"}}` + "\n"
	secondLine = `{"id":"a:2","node":"a","seq":2,"hlc":{"wall":2,"counter":0,"node":"a"},"kind":"todo.update","target":"item","fields":{"title":"two"}}` + "\n"
)

func TestValidatedPrefixAndReplayAgree(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		state      FileState
		prefix     uint64
	}{
		{"legacy", firstLine + secondLine, FileStable, 2},
		{"equal duplicate", firstLine + firstLine + secondLine, FileStable, 2},
		{"conflicting duplicate", firstLine + secondLine + strings.Replace(firstLine, "one", "changed", 1), FileInvalid, 0},
		{"partial", firstLine + "{", FilePending, 1},
		{"no newline", firstLine + strings.TrimSuffix(secondLine, "\n"), FilePending, 1},
		{"corrupt then valid", firstLine + "broken\n" + secondLine, FileInvalid, 1},
		{"gap", secondLine + firstLine, FileUnknown, 0},
		{"id mismatch", firstLine + strings.Replace(secondLine, "a:2", "b:2", 1), FileInvalid, 1},
		{"hlc origin", firstLine + strings.Replace(secondLine, `"counter":0,"node":"a"`, `"counter":0,"node":"b"`, 1), FileInvalid, 1},
		{"duplicate key", firstLine + strings.Replace(secondLine, `"seq":2`, `"seq":2,"seq":2`, 1), FileInvalid, 1},
		{"invalid target", firstLine + strings.Replace(secondLine, "item", "", 1), FileInvalid, 1},
		{"missing clock", firstLine + strings.Replace(secondLine, `"hlc":{"wall":2,"counter":0,"node":"a"},`, "", 1), FileInvalid, 1},
		{"unknown kind", firstLine + strings.Replace(secondLine, "todo.update", "todo.other", 1), FileInvalid, 1},
		{"unexpected extension", firstLine + strings.Replace(secondLine, `"seq":2`, `"seq":2,"receipt":{}`, 1), FileInvalid, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "a.jsonl")
			if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			l, err := Open(dir, false)
			if err != nil {
				t.Fatal(err)
			}
			r, err := l.Inspect("a")
			if err != nil || r.State != tc.state || r.ContinuousSeq != tc.prefix || r.Bytes != int64(len(tc.body)) || r.SHA256 == "" {
				t.Error("wrong diagnostic or trusted boundary")
			}
			if l.LastSeq("a") != tc.prefix || l.Vector()["a"] != tc.prefix || uint64(len(l.All()["a"])) != tc.prefix {
				t.Fatal("history exceeded verified prefix")
			}
			if _, ok := l.At("a", tc.prefix+1); ok || len(l.Prefixes(model.VectorClock{"a": tc.prefix + 1})) != 0 {
				t.Fatal("indexed uncertain suffix")
			}
			if tc.prefix > 0 {
				op, ok := l.At("a", 1)
				if !ok || op.ID != "a:1" || op.HLC.Node != "a" {
					t.Error("legacy operation not normalized")
				}
			}
			if tc.state != FileStable {
				if len(l.Warnings()) == 0 {
					t.Error("damage was silent")
				}
				if err := l.Append(model.Op{Node: "other", Seq: 1, Target: "o", Kind: model.KindTodoCreate}); err == nil {
					t.Error("untrusted log allowed append")
				}
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != tc.body {
				t.Fatal("rewrote original history")
			}
		})
	}
}

func TestInspectedFileIdentityAndContent(t *testing.T) {
	for _, tc := range []string{"shorter", "replaced", "rewrite", "gone", "symlink", "duplicate", "append"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			l, err := Open(dir, true)
			if err != nil {
				t.Fatal(err)
			}
			one := model.Op{Node: "a", Seq: 1, Kind: model.KindTodoCreate, Target: "t", Fields: map[string]any{"title": "title"}}
			if err := l.Append(one); err != nil {
				t.Fatal(err)
			}
			baseline, err := l.Inspect("a")
			if err != nil || baseline.State != FileStable {
				t.Fatal("bad initial report")
			}
			path := baseline.Path
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			write := func(b []byte) {
				t.Helper()
				if err := os.WriteFile(path, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			switch tc {
			case "shorter":
				write(nil)
			case "replaced", "symlink":
				if err := os.Rename(path, path+".old"); err != nil {
					t.Fatal(err)
				}
				if tc == "replaced" {
					write(original)
				} else if err := os.Symlink(path+".old", path); err != nil {
					t.Skip("symlinks unavailable")
				}
			case "rewrite":
				write([]byte(strings.Replace(string(original), `:"title"`, `:"wrong"`, 1)))
			case "gone":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "duplicate":
				write(append(original, original...))
			case "append":
				write(append(original, secondLine...))
			}
			r, err := l.Inspect("a")
			if err != nil {
				t.Fatal(err)
			}
			switch tc {
			case "duplicate":
				if r.State != FileStable || r.ContinuousSeq != 1 || r.SHA256 == baseline.SHA256 {
					t.Error("bad equal duplicate report")
				}
			case "append":
				if r.State != FileStable || r.ContinuousSeq != 2 {
					t.Error("bad append report")
				}
			case "gone":
				if r.State != FileMissing {
					t.Error("missing origin not reported")
				}
			case "replaced", "symlink":
				if r.State != FileReplaced {
					t.Error("replacement not detected")
				}
			default:
				if r.State == FileStable {
					t.Error("shortening or rewriting was accepted")
				}
			}
			one.Seq = 2
			if err := l.Append(one); err == nil {
				t.Fatal("appended using a stale origin index")
			}
		})
	}
}

func TestAppendContinuityAndImmutableHistory(t *testing.T) {
	l, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	one := model.Op{Node: "n", Seq: 1, Kind: model.KindTodoCreate, Target: "t", Fields: map[string]any{"title": "unchanged"}, IPs: []string{"example"}}
	if err := l.Append(one); err != nil {
		t.Fatal(err)
	}
	if err := l.Append(one); err != nil {
		t.Fatal("same operation is not idempotent")
	}
	one.Fields["title"] = "changed"
	one.IPs[0] = "other"
	if err := l.Append(one); err == nil {
		t.Error("conflicting duplicate accepted")
	}
	one.Seq = 3
	if err := l.Append(one); err == nil {
		t.Error("gap accepted")
	}
	a, _ := l.At("n", 1)
	b, _ := l.OpsSince(nil, 1)
	for _, op := range []model.Op{a, b[0], l.All()["n"][0], l.Range("n", 1, 1, 1)[0]} {
		op.Fields["title"] = "overwritten"
		op.IPs[0] = "mutated"
	}
	got, _ := l.At("n", 1)
	if got.Fields["title"] != "unchanged" || got.IPs[0] != "example" {
		t.Fatal("caller changed the replay index")
	}
	if _, err := l.Inspect("../outside"); err == nil {
		t.Fatal("accepted a non-origin path")
	}
}

func TestReadOnlyEvidencePreservesOtherOrigins(t *testing.T) {
	dir := t.TempDir()
	if _, err := OpenReadOnly(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Fatal("missing directory initialized")
	}
	for name, data := range map[string]string{
		"a.jsonl": firstLine + firstLine + secondLine,
		"b.jsonl": strings.Replace(firstLine, `"node":"a"`, `"node":"b"`, 1) + "broken\n",
		"c.jsonl": strings.ReplaceAll(strings.ReplaceAll(secondLine, `"a"`, `"c"`), `"a:2"`, `"c:2"`),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	l, err := OpenReadOnly(dir)
	if err != nil || !l.Protected() || !maps.Equal(l.Vector(), model.VectorClock{"a": 2, "b": 1}) {
		t.Fatal("trusted prefixes were not isolated by source")
	}
	if g := l.SeqGaps()["c"]; len(g) != 1 || g[0] != [2]uint64{1, 1} {
		t.Fatal("wrong first gap")
	}
	report, err := l.Inspect("a")
	if err != nil || report.Identity == nil || report.Duplicates != 1 || report.Prefix == "" || report.Prefix != l.Prefixes(l.Vector())["a"] {
		t.Fatal("diagnostic proof and protocol diverged")
	}
	if err := l.Append(model.Op{Node: "a", Seq: 3, Kind: model.KindTodoUpdate, Target: "item"}); err == nil {
		t.Fatal("read-only log was writable")
	}
}
