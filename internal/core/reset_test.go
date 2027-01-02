package core

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tsdo/internal/control"
	"tsdo/internal/model"
)

func resetFixture(t *testing.T, converted bool) (string, *Core, Submission) {
	t.Helper()
	dir := t.TempDir()
	if converted {
		dir = legacyFixture(t)
		r, err := ReviewFormat(dir, false)
		if err != nil || r.Run(dir) != nil {
			t.Fatal("conversion")
		}
	}
	c, err := Open(dir)
	if err != nil {
		t.Fatal("open")
	}
	f := map[string]any{"name": "fixture"}
	s := Submission{Scope: c.Scope(), ID: strings.Repeat("a", 32), Digest: control.Sum([]byte("original")), Mutation: Mutation{Kind: model.KindListCreate, Target: "one", Fields: f, Input: f}}
	resetRefusal(t, c, s)
	if _, _, err = c.Submit(s); err != nil {
		t.Fatal("initial submission")
	}
	return dir, c, s
}

func resetRefusal(t *testing.T, c *Core, s Submission) {
	t.Helper()
	s.ID = strings.Repeat("f", 32)
	s.Mutation.Target = ""
	if _, _, err := c.Submit(s); !errors.Is(err, ErrTargetChanged) {
		t.Fatal("refusal fixture")
	}
}
func breakControl(t *testing.T, c *Core) string {
	t.Helper()
	path := filepath.Join(filepath.Dir(c.Control.Path()), "submissions.head")
	if os.WriteFile(path, []byte("{"), 0600) != nil {
		t.Fatal("fixture")
	}
	return path
}

func TestResetChain(t *testing.T) {
	for _, converted := range []bool{false, true} {
		t.Run(map[bool]string{true: "upgraded", false: "native"}[converted], func(t *testing.T) {
			dir, c, s := resetFixture(t, converted)
			path := breakControl(t, c)
			owner := strings.Repeat("c", 32)
			if _, err := Open(dir); err == nil {
				t.Fatal("broken head allowed writer")
			}
			before := c.Vector()[c.NodeID()]
			original, _ := os.ReadFile(c.Control.Path())
			for i := 0; i < 2; i++ {
				old := c.Scope()
				r, err := ReviewReset(dir, owner, false)
				if err != nil || r.Run(dir, owner) != nil {
					t.Fatal("reset")
				}
				c, err = Open(dir)
				if err != nil || c.Scope().Replica != old.Replica || c.Scope().Generation == old.Generation || c.Vector()[c.NodeID()] != before+uint64(i) {
					t.Fatal("wrong scope or history")
				}
				if _, _, err = c.Submit(s); !errors.Is(err, ErrProgress) {
					t.Fatal("late submission")
				}
				if _, err = c.EndSubmission(s); !errors.Is(err, ErrProgress) {
					t.Fatal("old end")
				}
				got, err := c.LookupSubmission(s.ID, s.Scope.Generation)
				if err != nil || !got.ReadOnly || got.Completed() != 1 || got.State != control.StateUnknown || got.Terminal() {
					t.Fatal("missing independent old receipt")
				}
				if _, err = c.Mutate(model.KindListCreate, "bypass", map[string]any{"name": "invalid"}); err == nil {
					t.Fatal("unreceipted write")
				}
				if r, e := c.LookupSubmission(strings.Repeat("f", 32), old.Generation); e != nil || r.State != control.StateRejected || !r.ReadOnly {
					t.Fatal("lost refusal")
				}
				s.Scope = c.Scope()
				resetRefusal(t, c, s)
				s.Mutation.Target = []string{"two", "three"}[i]
				if _, _, err = c.Submit(s); err != nil {
					t.Fatal("new generation")
				}
				if _, err = c.LookupSubmission(s.ID, ""); !errors.Is(err, ErrGeneration) {
					t.Fatal("ambiguous query")
				}
				c, err = Open(dir)
				if err != nil {
					t.Fatal("restart")
				}
				h, err := c.History()
				if err != nil || len(h) != 2*(i+2) || len(c.Gaps()) != i+1 {
					t.Fatal("history or gaps lost")
				}
				if i == 0 {
					breakControl(t, c)
				}
			}
			if b, _ := os.ReadFile(path); string(b) != "{" {
				t.Fatal("overwrote evidence")
			}
			if b, _ := os.ReadFile(filepath.Join(filepath.Dir(path), "submissions.jsonl")); !bytes.Equal(b, original) {
				t.Fatal("changed journal")
			}
			if os.Remove(path) != nil || c.CheckScope() == nil || Inspect(dir).Code() != 2 {
				t.Fatal("lost old evidence not detected")
			}
		})
	}
}

func TestResetRejects(t *testing.T) {
	owner := strings.Repeat("d", 32)
	for _, name := range []string{"healthy", "legacy", "unfinished", "no-proof", "replaced", "business", "identity", "late", "foreign-maintenance", "foreign-control", "foreign-origin", "symbolic", "orphan"} {
		t.Run(name, func(t *testing.T) {
			dir, c, _ := resetFixture(t, false)
			if name != "healthy" {
				breakControl(t, c)
			}
			switch name {
			case "legacy", "unfinished":
				dir = legacyFixture(t)
				if name == "unfinished" {
					r, _ := ReviewFormat(dir, false)
					if r.prepare(dir) != nil {
						t.Fatal("prepare")
					}
				}
			case "no-proof":
				dir = t.TempDir()
				if _, e := Open(dir); e != nil {
					t.Fatal("open")
				}
				os.WriteFile(filepath.Join(dir, "submissions.head"), []byte("{"), 0600)
			case "replaced":
				p := filepath.Join(dir, "state.json")
				b, _ := os.ReadFile(p)
				os.Rename(p, p+".old")
				os.WriteFile(p, b, 0600)
			case "business":
				addLegacy(t, dir, "foreign", 2)
			case "identity":
				os.Remove(filepath.Join(dir, "state.json"))
			case "foreign-control":
				_, other, _ := resetFixture(t, false)
				for _, n := range []string{"submissions.first", "submissions.jsonl", "submissions.head"} {
					b, _ := os.ReadFile(filepath.Join(filepath.Dir(other.Control.Path()), n))
					os.WriteFile(filepath.Join(dir, n), b, 0600)
				}
			case "foreign-origin":
				os.Rename(filepath.Join(dir, "ops", c.NodeID()+".jsonl"), filepath.Join(dir, "ops", "alien.jsonl"))
			case "symbolic":
				os.Remove(c.Control.Path())
				os.Symlink("state.json", c.Control.Path())
			case "orphan":
				os.Mkdir(filepath.Join(dir, "generation-"+strings.Repeat("e", 32)), 0700)
			}
			r, err := ReviewReset(dir, owner, false)
			if name == "late" || name == "foreign-maintenance" {
				if err != nil {
					t.Fatal("review")
				}
				id := owner
				if name == "late" {
					addLegacy(t, dir, "newsource", 1)
				} else {
					id = strings.Repeat("b", 32)
				}
				if r.Run(dir, id) == nil {
					t.Fatal("stale authorization")
				}
			} else if err == nil {
				t.Fatal("accepted unsafe reset")
			}
		})
	}
}

func TestResetInterruptions(t *testing.T) {
	owner := strings.Repeat("b", 32)
	for _, phase := range []string{"intent", "prepared", "complete", "active"} {
		t.Run(phase, func(t *testing.T) {
			dir, c, _ := resetFixture(t, true)
			breakControl(t, c)
			r, e := ReviewReset(dir, owner, false)
			if e != nil {
				t.Fatal("review")
			}
			for r.Phase != phase {
				if r.Phase == "active" || r.advance(dir) != nil {
					t.Fatal("advance")
				}
				r, e = ReviewReset(dir, owner, true)
				if e != nil {
					t.Fatal("resume review")
				}
			}
			if phase != "active" {
				if Inspect(dir).Code() != 2 {
					t.Fatal("startup")
				}
				if _, e = ReviewReset(dir, owner, false); e == nil {
					t.Fatal("new authorization")
				}
			}
			if _, e = ReviewReset(dir, strings.Repeat("f", 32), true); e == nil {
				t.Fatal("wrong maintenance")
			}
			id := r.Pending.Generation
			if r.Run(dir, owner) != nil {
				t.Fatal("resume")
			}
			v := Inspect(dir)
			if v.Code() != 0 || v.Scope.Generation != id || !v.Journal.Empty() {
				t.Fatal("wrong generation")
			}
			if _, e = ReviewFormat(dir, true); e != nil {
				t.Fatal("original completion lost")
			}
		})
	}
}

func TestResetChainCorruption(t *testing.T) {
	for _, part := range []string{"index", "directory", "authorization", "completion", "new-head", "old-journal", "business", "orphan", "rollback", "pending-changed"} {
		t.Run(part, func(t *testing.T) {
			dir, c, _ := resetFixture(t, false)
			owner := strings.Repeat("b", 32)
			oldPath := breakControl(t, c)
			r, e := ReviewReset(dir, owner, false)
			if e != nil || r.advance(dir) != nil {
				t.Fatal("prepare")
			}
			r, e = ReviewReset(dir, owner, true)
			if e != nil {
				t.Fatal("review")
			}
			index := filepath.Join(dir, chainName)
			original, _ := os.ReadFile(index)
			if part == "pending-changed" {
				os.WriteFile(oldPath, []byte("{{"), 0600)
				if r.Run(dir, owner) == nil {
					t.Fatal("changed intent")
				}
				return
			}
			if r.Run(dir, owner) != nil {
				t.Fatal("activate")
			}
			c, e = Open(dir)
			if e != nil {
				t.Fatal("open")
			}
			home := filepath.Dir(c.Control.Path())
			switch part {
			case "index":
				os.Remove(index)
			case "directory":
				os.Rename(home, home+".saved")
			case "authorization":
				os.Remove(filepath.Join(home, "authorization.json"))
			case "completion":
				os.Remove(filepath.Join(home, "complete.json"))
			case "new-head":
				os.Remove(filepath.Join(home, "submissions.head"))
			case "old-journal":
				os.Remove(filepath.Join(dir, "submissions.jsonl"))
			case "business":
				os.Remove(filepath.Join(dir, "ops", c.NodeID()+".jsonl"))
			case "orphan":
				os.Mkdir(filepath.Join(dir, "generation-orphan"), 0700)
			case "rollback":
				os.WriteFile(index, original, 0600)
			}
			if c.CheckScope() == nil || Inspect(dir).Code() != 2 {
				t.Fatal("failed open")
			}
			if _, e = Open(dir); e == nil {
				t.Fatal("writer survived missing evidence")
			}
		})
	}
}
