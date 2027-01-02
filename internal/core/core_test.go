package core

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"tsdo/internal/clock"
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

func TestLegacyStateRequiresExplicitUpgrade(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	legacy := `{"node_id":"legacy-node","created_at":"2026-12-29T00:00:00Z"}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	st, err := ReadState(path)
	if err != nil || st.Format != 1 || st.NodeID != "legacy-node" || st.CreatedAt.Unix() != 1798502400 {
		t.Fatal("could not inspect the original legacy identity")
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("legacy identity opened for writing without upgrade authorization")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != legacy {
		t.Fatal("legacy state was rewritten")
	}
	if items, err := os.ReadDir(dir); err != nil || len(items) != 1 {
		t.Fatal("opening legacy state created files")
	}
}

func TestStateStrictReadAndOpen(t *testing.T) {
	const valid = `{"format":2,"node_id":{"value":"legacy-node"},"created_at":"2026-12-29T00:00:00Z"}`
	for name, raw := range map[string]string{
		"missing format":       strings.Replace(valid, `"format":2,`, "", 1),
		"missing creation":     strings.Replace(valid, `,"created_at":"2026-12-29T00:00:00Z"`, "", 1),
		"missing value":        strings.Replace(valid, `"value":"legacy-node"`, "", 1),
		"null time":            strings.Replace(valid, `"2026-12-29T00:00:00Z"`, "null", 1),
		"zero time":            strings.Replace(valid, "2026-12-29", "0001-01-01", 1),
		"future format":        strings.Replace(valid, ":2", ":3", 1),
		"null format":          strings.Replace(valid, ":2", ":null", 1),
		"duplicate":            strings.Replace(valid, `"format":2`, `"format":2,"format":2`, 1),
		"escaped duplicate":    strings.Replace(valid, `"value":`, `"v\u0061lue":"a","value":`, 1),
		"case alias":           strings.Replace(valid, "node_id", "NODE_ID", 1),
		"nested unknown":       strings.Replace(valid, `"value":`, `"other":1,"value":`, 1),
		"unknown":              strings.Replace(valid, `"format":`, `"other":1,"format":`, 1),
		"bad node":             strings.Replace(valid, "legacy-node", "..", 1),
		"trailing":             valid + "{}",
		"malformed":            valid[:len(valid)-1],
		"legacy explicit zero": `{"format":0,"node_id":"old","created_at":"2026-12-29T00:00:00Z"}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "state.json")
			if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadState(path); err == nil {
				t.Error("read accepted invalid state")
			}
			if _, err := Open(dir); err == nil {
				t.Error("startup accepted invalid state")
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != raw {
				t.Fatal("identity was rewritten")
			}
		})
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	c := newTestCore(t, dir)
	if c.state.Format != 2 || c.NodeID() != "legacy-node" || c.state.CreatedAt.Unix() != 1798502400 {
		t.Fatal("identity changed")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != valid {
		t.Fatal("startup rewrote identity")
	}
}

func TestMissingIdentityWithHistoryAndSymlinks(t *testing.T) {
	for _, tc := range []string{"history", "linked", "dangling", "group", "control"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "state.json")
			switch tc {
			case "history":
				c := newTestCore(t, dir)
				if _, err := c.Mutate(model.KindTodoCreate, "t", nil); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "linked", "dangling":
				dest := t.TempDir()
				if tc == "linked" {
					newTestCore(t, dest)
				}
				if err := os.Symlink(filepath.Join(dest, "state.json"), path); err != nil {
					t.Skip("symlinks unavailable")
				}
				if _, err := ReadState(path); err == nil {
					t.Error("followed identity symlink")
				}
				defer func() {
					if tc == "dangling" {
						if _, err := os.Stat(filepath.Join(dest, "state.json")); !os.IsNotExist(err) {
							t.Error("wrote through dangling link")
						}
					}
				}()
			default:
				if err := os.Mkdir(filepath.Join(dir, tc), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Open(dir); err == nil {
				t.Error("replaced or borrowed identity")
			}
			if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
				t.Error("created a replacement identity")
			}
		})
	}
}

func TestStateFormatTwoRejectsUnstructuredNodeID(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"format":2,"node_id":"legacy-node","created_at":"2026-12-29T00:00:00Z"}`)
	if err := os.WriteFile(filepath.Join(dir, "state.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("format 2 accepted string node_id")
	}
}

func TestMutateIfVersionRejectsStaleTargetWithoutAppending(t *testing.T) {
	c := newTestCore(t, t.TempDir())
	created, err := c.Mutate(model.KindTodoCreate, "t1", map[string]any{"title": "old"})
	if err != nil {
		t.Fatal(err)
	}
	before := c.Log.LastSeq(c.NodeID())
	version, err := c.EntityVersion(model.EntityTodo, created.Target)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.MutateIfVersion(model.KindTodoUpdate, created.Target, map[string]any{"title": "new"}, "ev1-stale"); !errors.Is(err, ErrTargetChanged) {
		t.Fatalf("stale mutation err = %v", err)
	}
	if got := c.Log.LastSeq(c.NodeID()); got != before {
		t.Fatalf("stale mutation advanced seq to %d", got)
	}
	updated, next, err := c.MutateIfVersion(model.KindTodoUpdate, created.Target, map[string]any{"title": "new"}, version)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Seq != before+1 || next == version || c.Store.GetTodo(created.Target).Str("title") != "new" {
		t.Fatalf("accepted mutation = %+v, version %q", updated, next)
	}
}

func TestMutateRefusesObservedClockTooFarAhead(t *testing.T) {
	c := newTestCore(t, t.TempDir())
	c.Clock.Observe(model.HLC{Wall: time.Now().Add(6 * time.Minute).UnixMilli(), Counter: 1, Node: "remote"})
	before := c.Log.LastSeq(c.NodeID())
	if _, err := c.Mutate(model.KindTodoCreate, "clock-skew", map[string]any{"title": "blocked"}); !errors.Is(err, clock.ErrClockSkew) {
		t.Fatalf("clock-skew mutation error = %v", err)
	}
	if c.Log.LastSeq(c.NodeID()) != before || c.Store.GetTodo("clock-skew") != nil {
		t.Fatal("clock-skew mutation changed business state")
	}
}

func TestHistoryProtectionAndLegacyClockReplay(t *testing.T) {
	dir := t.TempDir()
	c := newTestCore(t, dir)
	op := model.Op{Node: "other", Seq: 1, HLC: model.HLC{Wall: 3, Counter: 1}, Kind: model.KindTodoCreate, Target: "item", Fields: map[string]any{"title": "item"}}
	raw, err := json.Marshal(op)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "ops", "other.jsonl")
	data := append(raw, '\n')
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	replayed := newTestCore(t, dir)
	if c.ReceiveOps([]model.Op{op}).Applied != 0 {
		t.Fatal("stale writer unexpectedly appended to another source")
	}
	other := newTestCore(t, t.TempDir())
	if other.ReceiveOps([]model.Op{op}).Applied != 1 {
		t.Fatal("relay failed")
	}
	v, err := replayed.EntityVersion(model.EntityTodo, "item")
	forwarded, err2 := other.EntityVersion(model.EntityTodo, "item")
	if err != nil || err2 != nil || v != forwarded || replayed.Store.GetTodo("item").FieldHLC["title"].Node != "other" {
		t.Fatal("replay differed from forwarded history")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != string(data) {
		t.Fatal("replay rewrote legacy history")
	}
	data = append(data, raw...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("started with an unfinished record")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != string(data) {
		t.Fatal("startup repaired damaged history")
	}
}

func TestControlFaultBlocksBothWriters(t *testing.T) {
	dir := t.TempDir()
	c := newTestCore(t, dir)
	pending := filepath.Join(dir, "submissions.pending")
	if err := os.WriteFile(pending, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"pending", "removed"} {
		if stage == "removed" {
			if err := os.Remove(pending); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := c.Mutate(model.KindTodoCreate, "local", nil); err == nil {
			t.Fatal("unverified local write")
		}
		got := c.ReceiveOps([]model.Op{{Node: "peer", Seq: 1, Target: "remote", Kind: model.KindTodoCreate}})
		if got.Applied != 0 || got.Conflict || len(c.Vector()) != 0 || len(c.Log.Nodes()) != 0 || len(c.Warnings()) == 0 {
			t.Fatal("control fault was ignored or blamed on peer")
		}
	}
}

func TestReplayedClockAndLastCounterRestore(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		c := newTestCore(t, dir)
		wall := time.Now().UnixMilli()
		ops := []model.Op{
			{Node: "peer", Seq: 1, Target: "l", Kind: model.KindListCreate, HLC: model.HLC{Wall: wall}, Fields: map[string]any{"name": "Inbox"}},
			{Node: "peer", Seq: 2, Target: "t", Kind: model.KindTodoCreate, HLC: model.HLC{Wall: wall, Counter: 7}, Fields: map[string]any{"title": "original", "list_id": "l"}},
			{Node: "peer", Seq: 3, Target: "t", Kind: model.KindTodoDelete, HLC: model.HLC{Wall: wall, Counter: math.MaxUint32 - 1}},
		}
		if res := c.ReceiveOps(ops); res.Applied != 3 {
			t.Fatal("history not received")
		}
		c = newTestCore(t, dir)
		hidden, opID := c.TodoDetail("t")
		if opID != "peer:3" || hidden.Assignment != "active" {
			t.Fatal("missing legacy deletion proof")
		}
		res, err := c.ApplyMutation(Mutation{Kind: model.KindTodoRestore, Target: "t", Expected: hidden.EntityVersion, ListVersion: hidden.ListVersion, DeleteOperation: opID})
		if err != nil || res.Op.HLC.Counter != math.MaxUint32 || res.Op.HLC.Wall != wall || res.Entity.Bool("deleted") {
			t.Fatalf("last tick failed: %v", err)
		}
		c = newTestCore(t, dir)
		if got := c.Store.GetTodo("t"); got == nil || got.EntityVersion != res.Entity.EntityVersion {
			t.Fatal("restore did not survive replay")
		}
		before := c.Vector()
		if _, _, err := c.MutateIfVersion(model.KindTodoUpdate, "t", map[string]any{"title": "edit"}, hidden.EntityVersion); !errors.Is(err, ErrTargetChanged) {
			t.Fatal("stale target must fail before clock admission")
		}
		if op, ver, err := c.MutateIfVersion(model.KindTodoUpdate, "t", map[string]any{"title": "original"}, res.Entity.EntityVersion); err != nil || op.Seq != 0 || ver != res.Entity.EntityVersion {
			t.Fatal("no-op consumed a clock")
		}
		if _, err := c.Mutate(model.KindTodoDelete, "t", nil); !errors.Is(err, clock.ErrCounterExhausted) {
			t.Fatal("exhausted clock accepted")
		}
		if !maps.Equal(before, c.Vector()) || c.Store.GetTodo("t") == nil || c.Log.Protected() {
			t.Fatal("refusal affected business state")
		}
		if res := c.ReceiveOps([]model.Op{{Node: "other", Seq: 1, Target: "t", Kind: model.KindTodoUpdate, HLC: model.HLC{Wall: wall - 1}, Fields: map[string]any{"notes": "remote"}}}); res.Applied != 1 {
			t.Fatal("counter blocked remote history")
		}
		time.Sleep(time.Millisecond)
		op, err := c.Mutate(model.KindTodoDelete, "t", nil)
		if err != nil || op.HLC.Wall != wall+1 || op.HLC.Counter != 0 || op.Seq != 2 {
			t.Fatal("clock did not recover")
		}
	})
}

func TestRollbackAdmissionUsesDurableHistory(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		c := newTestCore(t, dir)
		time.Sleep(5*time.Minute + time.Millisecond)
		if _, err := c.Mutate(model.KindListCreate, "l", map[string]any{"name": "source"}); err != nil {
			t.Fatal(err)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		c := newTestCore(t, dir)
		shown := c.Store.GetList("l")
		if _, _, err := c.MutateIfVersion(model.KindListUpdate, "l", map[string]any{"name": "new"}, shown.EntityVersion); !errors.Is(err, clock.ErrClockSkew) {
			t.Fatal("clock rollback was ignored")
		}
		if c.Log.LastSeq(c.NodeID()) != 1 || c.Store.GetList("l").Str("name") != "source" || c.Log.Protected() {
			t.Fatal("refusal changed history")
		}
		if records, err := c.Control.Records(); err != nil || len(records) != 0 {
			t.Fatal("unbound request changed control journal")
		}
		time.Sleep(time.Millisecond)
		op, _, err := c.MutateIfVersion(model.KindListUpdate, "l", map[string]any{"name": "new"}, shown.EntityVersion)
		if err != nil || op.Seq != 2 || op.HLC.Counter != 1 {
			t.Fatal("five-minute retry failed")
		}
	})
}

func TestGuardPreflightAndClockObservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newTestCore(t, t.TempDir())
		wall := time.Now().UnixMilli()
		h := model.HLC{Wall: wall + 500, Counter: math.MaxUint32, Node: "future"}
		gap := model.Op{Target: "g", Kind: model.KindTodoUpdate, Seq: 2, HLC: h, Node: h.Node, Fields: map[string]any{"title": "later"}}
		if res := c.ReceiveOps([]model.Op{gap}); len(res.Gaps) != 1 {
			t.Fatal("missing pending gap")
		}
		if op, err := c.Mutate(model.KindTodoCreate, "t", map[string]any{"title": "original"}); err != nil || op.HLC.Wall != wall {
			t.Fatal("pending gap moved the clock")
		}
		// Inject an inconsistent projection to exercise pre-append LWW checks.
		c.Store.Apply(model.Op{Target: "t", Kind: model.KindTodoUpdate, Node: h.Node, HLC: h, Fields: map[string]any{"notes": "ahead"}})
		v, _ := c.EntityVersion(model.EntityTodo, "t")
		events := c.Hub.Subscribe()
		defer c.Hub.Unsubscribe(events)
		if _, _, err := c.MutateIfVersion(model.KindTodoUpdate, "t", map[string]any{"title": "x", "notes": "lost"}, v); !errors.Is(err, ErrTargetChanged) {
			t.Fatal("one losing field allowed a partial update")
		}
		if c.Store.GetTodo("t").Str("title") != "original" || c.Log.LastSeq(c.NodeID()) != 1 || len(events) != 0 {
			t.Fatal("published a losing operation")
		}
		op, err := c.Mutate(model.KindTodoUpdate, "t", map[string]any{"title": "accepted"})
		if err != nil || op.HLC.Counter != 1 {
			t.Fatal("preflight failure consumed a tick")
		}
	})
}
