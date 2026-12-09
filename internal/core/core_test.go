package core

import (
	"os"
	"path/filepath"
	"testing"

	"tsdo/internal/model"
)

func newTestCore(t *testing.T, dir string) *Core {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLocalMutateAndReplay(t *testing.T) {
	dir := t.TempDir()
	c := newTestCore(t, dir)
	op, err := c.Mutate(model.KindTodoCreate, "t1", map[string]any{
		"title": "hello", "list_id": "l1", "done": false, "priority": 2, "created_at": model.NowRFC3339(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if op.Seq != 1 || op.Node != c.NodeID() {
		t.Fatalf("unexpected op: %+v", op)
	}
	// reopen: state must be replayed from the log
	c2 := newTestCore(t, dir)
	e := c2.Store.GetTodo("t1")
	if e == nil || e.Str("title") != "hello" {
		t.Fatalf("replay lost state: %+v", e)
	}
	if got := c2.Vector()[c2.NodeID()]; got != 1 {
		t.Fatalf("vector = %d, want 1", got)
	}
}

func TestReceiveOpsWithGap(t *testing.T) {
	a := newTestCore(t, t.TempDir())
	b := newTestCore(t, t.TempDir())

	var ops []model.Op
	for i := 0; i < 3; i++ {
		op, err := a.Mutate(model.KindTodoUpdate, "t1", map[string]any{"title": string(rune('a' + i))})
		if err != nil {
			t.Fatal(err)
		}
		ops = append(ops, op)
	}
	// deliver out of order: seq 3 first
	res := b.ReceiveOps([]model.Op{ops[2]})
	if res.Applied != 0 {
		t.Fatalf("applied = %d, want 0 (gap)", res.Applied)
	}
	gap, ok := res.Gaps[a.NodeID()]
	if !ok || gap[0] != 1 || gap[1] != 3 {
		t.Fatalf("gap = %+v", res.Gaps)
	}
	res = b.ReceiveOps([]model.Op{ops[0]})
	if res.Applied != 1 {
		t.Fatalf("applied = %d, want 1", res.Applied)
	}
	// op2 fills the gap and drains buffered op3
	res = b.ReceiveOps([]model.Op{ops[1]})
	if res.Applied != 2 {
		t.Fatalf("applied = %d, want 2 (gap fill drains pending)", res.Applied)
	}
	if got := b.Vector()[a.NodeID()]; got != 3 {
		t.Fatalf("vector = %d, want 3", got)
	}
	e := b.Store.GetTodo("t1")
	if e == nil || e.Str("title") != "c" {
		t.Fatalf("unexpected state: %+v", e)
	}
	// duplicates are ignored
	res = b.ReceiveOps(ops)
	if res.Applied != 0 {
		t.Fatalf("duplicate delivery applied %d ops", res.Applied)
	}
}

func TestConflictConverges(t *testing.T) {
	a := newTestCore(t, t.TempDir())
	b := newTestCore(t, t.TempDir())

	opA, err := a.Mutate(model.KindTodoCreate, "t1", map[string]any{"title": "from-a", "priority": 1})
	if err != nil {
		t.Fatal(err)
	}
	b.ReceiveOps([]model.Op{opA})

	// concurrent edits to different + same fields
	updA, _ := a.Mutate(model.KindTodoUpdate, "t1", map[string]any{"title": "a-title"})
	updB, _ := b.Mutate(model.KindTodoUpdate, "t1", map[string]any{"title": "b-title", "priority": 3})

	a.ReceiveOps([]model.Op{updB})
	b.ReceiveOps([]model.Op{updA})

	ea, eb := a.Store.GetTodo("t1"), b.Store.GetTodo("t1")
	if ea.Str("title") != eb.Str("title") {
		t.Fatalf("diverged: %q vs %q", ea.Str("title"), eb.Str("title"))
	}
	if ea.Int("priority") != 3 || eb.Int("priority") != 3 {
		t.Fatalf("priority: %d vs %d, want 3", ea.Int("priority"), eb.Int("priority"))
	}
}

func TestRejectBadNodeAndSkew(t *testing.T) {
	b := newTestCore(t, t.TempDir())
	bad := model.Op{Node: "../../evil", Seq: 1, Kind: model.KindTodoUpdate, Target: "t1"}
	res := b.ReceiveOps([]model.Op{bad})
	if res.Applied != 0 {
		t.Fatal("malicious node id was applied")
	}
	skewed := model.Op{Node: "n2", Seq: 1, Kind: model.KindTodoUpdate, Target: "t1",
		HLC: model.HLC{Wall: 4102444800000, Node: "n2"}} // year 2100
	res = b.ReceiveOps([]model.Op{skewed})
	if res.Applied != 0 {
		t.Fatal("skewed op was applied")
	}
	if len(b.Warnings()) == 0 {
		t.Fatal("expected warnings")
	}
	if _, err := os.Stat(filepath.Join(b.Log.Dir(), "..", "evil.jsonl")); err == nil {
		t.Fatal("path traversal wrote outside ops dir")
	}
}
