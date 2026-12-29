package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

func TestOriginMetadataKeepsLegacyFieldsAndSeparatesTunnelAddresses(t *testing.T) {
	c := newTestCore(t, t.TempDir())
	legacy := model.Op{Node: "legacy", Seq: 1, ID: "legacy:1", Kind: model.KindTodoCreate,
		Target: "old", IPs: []string{"192.0.2.9:8421"}, Account: "old@example.invalid", Hostname: "old-host", Platform: "linux", Username: "old-user"}
	if got := c.ReceiveOps([]model.Op{legacy}); got.Applied != 1 {
		t.Fatalf("legacy op applied = %d", got.Applied)
	}
	c.SetNodeInfo(model.NodeInfo{Hostname: "new-host", Platform: "darwin", Username: "new-user",
		SyncIP: "fd7a::1", VerifyIP: "fd7a::2", Candidates: []string{"203.0.113.7"}})
	op, err := c.Mutate(model.KindTodoCreate, "new", map[string]any{"title": "new"})
	if err != nil {
		t.Fatal(err)
	}
	if op.SyncIP != "fd7a::1" || op.VerifyIP != "fd7a::2" || len(op.Candidates) != 1 {
		t.Fatalf("new origin missing classified addresses: %+v", op)
	}
	old, ok := c.Log.At("legacy", 1)
	if !ok || old.Account != "old@example.invalid" || old.IPs[0] != "192.0.2.9:8421" {
		t.Fatalf("legacy origin rewritten: %+v", old)
	}
	raw, _ := json.Marshal(op)
	if strings.Contains(string(raw), "tailcat:") || strings.Contains(string(raw), "sync_addr") || strings.Contains(string(raw), "verify_addr") {
		t.Fatalf("operation leaked a connection secret: %s", raw)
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

func TestConflictRejectsWholeBatch(t *testing.T) {
	a, b, c := newTestCore(t, t.TempDir()), newTestCore(t, t.TempDir()), newTestCore(t, t.TempDir())
	makeOp := func(core *Core, id string) model.Op {
		t.Helper()
		op, err := core.Mutate(model.KindTodoCreate, id, map[string]any{"title": id, "priority": 1})
		if err != nil {
			t.Fatal(err)
		}
		return op
	}
	first, second, fresh := makeOp(a, "one"), makeOp(a, "two"), makeOp(c, "fresh")
	fork := second
	fork.Target = "different"
	check := func(dst *Core, ops ...model.Op) {
		t.Helper()
		res := dst.ReceiveOps(ops)
		if !res.Conflict || res.Applied != 0 || dst.Store.GetTodo("fresh") != nil {
			t.Fatal("conflicting sequence partially merged")
		}
	}
	check(b, fresh, second, fork)
	b.ReceiveOps([]model.Op{second})
	check(b, fresh, first, fork)
	if res := b.ReceiveOps([]model.Op{first}); res.Conflict || res.Applied != 2 {
		t.Fatal("conflict replaced pending record")
	}
	check(b, fresh, fork)
	check(a, fresh, fork)
	future := second
	future.Seq++
	check(a, fresh, future)
	if res := a.ReceiveOps([]model.Op{second, first, fresh}); res.Conflict || res.Applied != 1 {
		t.Fatal("normal relay rejected")
	}
}
