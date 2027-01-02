package store

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"tsdo/internal/model"
)

func randOps(r *rand.Rand, n int) []model.Op {
	nodes := []string{"a", "b"}
	ids := []string{"t1", "t2", "t3"}
	seqs := map[string]uint64{}
	var ops []model.Op
	for i := 0; i < n; i++ {
		node := nodes[r.Intn(len(nodes))]
		seqs[node]++
		// HLC per node is strictly increasing: wall grows with node seq.
		op := model.Op{
			Node:   node,
			Seq:    seqs[node],
			Target: ids[r.Intn(len(ids))],
			Kind:   model.KindTodoUpdate,
			HLC:    model.HLC{Wall: int64(seqs[node]), Counter: uint32(r.Intn(3)), Node: node},
		}
		switch r.Intn(6) {
		case 0:
			op.Kind = model.KindTodoCreate
			op.Fields = map[string]any{"title": fmt.Sprintf("t%d", i), "priority": r.Intn(4), "done": false, "list_id": "l1", "created_at": "2026-01-01T00:00:00Z"}
		case 1:
			op.Kind = model.KindTodoUpdate
			op.Fields = map[string]any{"title": fmt.Sprintf("u%d", i)}
		case 2:
			op.Kind = model.KindTodoUpdate
			op.Fields = map[string]any{"done": r.Intn(2) == 0}
		case 3:
			op.Kind = model.KindTodoUpdate
			op.Fields = map[string]any{"priority": r.Intn(4)}
		case 4:
			op.Kind = model.KindTodoDelete
		case 5:
			op.Kind = model.KindTodoRestore
		}
		ops = append(ops, op)
	}
	return ops
}

func snapshotState(s *Store) map[string]map[string]any {
	_, todos := s.Snapshot()
	out := map[string]map[string]any{}
	for _, e := range todos {
		out[e.ID] = e.Fields
	}
	return out
}

// TestConvergence: the same op set applied in any order yields identical
// state (field-level LWW is order independent).
func TestConvergence(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	for iter := 0; iter < 50; iter++ {
		ops := randOps(r, 200)
		s1 := New()
		for _, op := range ops {
			s1.Apply(op)
		}
		shuffled := append([]model.Op{}, ops...)
		r.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		s2 := New()
		for _, op := range shuffled {
			s2.Apply(op)
		}
		if !reflect.DeepEqual(snapshotState(s1), snapshotState(s2)) {
			t.Fatalf("stores diverged on iteration %d", iter)
		}
	}
}

func TestIdempotentApply(t *testing.T) {
	op := model.Op{
		Node: "a", Seq: 1, Target: "t1", Kind: model.KindTodoCreate,
		HLC:    model.HLC{Wall: 10, Node: "a"},
		Fields: map[string]any{"title": "hello", "done": false, "priority": 2, "list_id": "l1"},
	}
	s := New()
	s.Apply(op)
	s.Apply(op)
	s.Apply(op)
	todos := s.Todos("", true)
	if len(todos) != 1 || todos[0].Str("title") != "hello" {
		t.Fatalf("unexpected state: %+v", todos)
	}
}

func TestFieldLevelLWW(t *testing.T) {
	base := model.Op{
		Node: "a", Seq: 1, Target: "t1", Kind: model.KindTodoCreate,
		HLC:    model.HLC{Wall: 10, Node: "a"},
		Fields: map[string]any{"title": "v1", "priority": 2, "done": false, "list_id": "l1"},
	}
	titleLater := model.Op{
		Node: "b", Seq: 1, Target: "t1", Kind: model.KindTodoUpdate,
		HLC:    model.HLC{Wall: 11, Node: "b"},
		Fields: map[string]any{"title": "v2"},
	}
	prioEarlier := model.Op{
		Node: "b", Seq: 2, Target: "t1", Kind: model.KindTodoUpdate,
		HLC:    model.HLC{Wall: 9, Node: "b"},
		Fields: map[string]any{"priority": 0},
	}
	s := New()
	for _, op := range []model.Op{titleLater, prioEarlier, base} {
		s.Apply(op)
	}
	e := s.GetTodo("t1")
	if e == nil {
		t.Fatal("todo not found")
	}
	if got := e.Str("title"); got != "v2" {
		t.Fatalf("title = %q, want v2", got)
	}
	if got := e.Int("priority"); got != 2 {
		t.Fatalf("priority = %d, want 2 (earlier write must lose)", got)
	}
}

func TestListsDeterministicOrder(t *testing.T) {
	// Two lists share the same order and name (e.g. two "Inbox" lists from
	// different nodes). Their relative order must be stable regardless of the
	// random map iteration order that List() starts from.
	makeOps := func() []model.Op {
		return []model.Op{
			{Node: "a", Seq: 1, Target: "z-list", Kind: model.KindListCreate,
				HLC: model.HLC{Wall: 1, Node: "a"}, Fields: map[string]any{"name": "Inbox", "order": 0}},
			{Node: "b", Seq: 1, Target: "a-list", Kind: model.KindListCreate,
				HLC: model.HLC{Wall: 1, Node: "b"}, Fields: map[string]any{"name": "Inbox", "order": 0}},
			{Node: "a", Seq: 2, Target: "m-list", Kind: model.KindListCreate,
				HLC: model.HLC{Wall: 2, Node: "a"}, Fields: map[string]any{"name": "Work", "order": 1}},
		}
	}
	var want []string
	for i := 0; i < 20; i++ {
		s := New()
		ops := makeOps()
		r := rand.New(rand.NewSource(int64(i)))
		r.Shuffle(len(ops), func(x, y int) { ops[x], ops[y] = ops[y], ops[x] })
		for _, op := range ops {
			s.Apply(op)
		}
		var ids []string
		for _, l := range s.Lists() {
			ids = append(ids, l.ID)
		}
		if i == 0 {
			want = ids
		} else if !reflect.DeepEqual(ids, want) {
			t.Fatalf("iteration %d: list order %v, want %v", i, ids, want)
		}
	}
	// Also assert the tie-break is by ID (lexicographic): a-list < z-list.
	if want[0] != "a-list" || want[1] != "z-list" || want[2] != "m-list" {
		t.Fatalf("unexpected deterministic order: %v", want)
	}
}

func TestTodoOrderOnEqualTimestamps(t *testing.T) {
	// Two replicas may create different items in the same clock tick. Sorting
	// must yield the same order independently of replay and map iteration.
	a := model.NewEntity("a", "todo")
	b := model.NewEntity("b", "todo")
	for _, e := range []*model.Entity{a, b} {
		e.Fields["created_at"] = "2026-12-29T00:00:00Z"
	}
	less := lessTodoFn([]*model.Entity{b, a})
	if !less(1, 0) || less(0, 1) {
		t.Fatal("equal times must use stable todo IDs")
	}
}

func TestEntityVersionIsStableAcrossReplayAndTracksFullState(t *testing.T) {
	s := New()
	create := model.Op{Node: "n1", Seq: 1, HLC: model.HLC{Wall: 10, Counter: 0, Node: "n1"}, Kind: model.KindTodoCreate, Target: "t1", Fields: map[string]any{"title": "same", "priority": 1}}
	if !s.Apply(create) {
		t.Fatal("create was not applied")
	}
	v1, err := s.EntityVersion(model.EntityTodo, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if v1 == "" {
		t.Fatal("empty entity version")
	}
	rewrite := create
	rewrite.Seq = 2
	rewrite.HLC = model.HLC{Wall: 11, Counter: 0, Node: "n1"}
	rewrite.Kind = model.KindTodoUpdate
	rewrite.Fields = map[string]any{"title": "same"}
	s.Apply(rewrite)
	v2, err := s.EntityVersion(model.EntityTodo, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if v1 == v2 {
		t.Fatal("field HLC rewrite did not change version")
	}
	deleteOp := model.Op{Node: "n1", Seq: 3, HLC: model.HLC{Wall: 12, Counter: 0, Node: "n1"}, Kind: model.KindTodoDelete, Target: "t1"}
	s.Apply(deleteOp)
	v3, err := s.EntityVersion(model.EntityTodo, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if v2 == v3 {
		t.Fatal("delete state did not change version")
	}
	if s.GetTodo("t1") != nil {
		t.Fatal("deleted entity became visible")
	}
	if _, err := s.EntityVersion(model.EntityTodo, "missing"); err == nil {
		t.Fatal("missing entity has a version")
	}
}

func TestVersionFollowsOnlyWinningFieldsAndFullIdentity(t *testing.T) {
	create := model.Op{Node: "a", HLC: model.HLC{Wall: 42, Counter: 7, Node: "a"}, Kind: model.KindTodoCreate, Target: "same-id", Fields: map[string]any{"title": "item", "priority": 2}}
	update := create
	update.Kind = model.KindTodoUpdate
	update.HLC.Counter++
	update.Fields = map[string]any{"priority": 2}
	s := New()
	get := func(s *Store, kind, id string) string {
		t.Helper()
		v, err := s.EntityVersion(kind, id)
		if err != nil || v == "" {
			t.Fatal("missing version")
		}
		return v
	}
	version := func() string { return get(s, model.EntityTodo, create.Target) }
	s.Apply(create)
	first := version()
	s.Apply(update)
	second := version()
	if first == second {
		t.Fatal("counter-only rewrite did not advance the version")
	}
	for _, other := range []model.Op{create, update} {
		s.Apply(other)
	}
	list := create
	list.Kind = model.KindListCreate
	list.Fields = map[string]any{"priority": 2, "title": "item"}
	s.Apply(list)
	other := create
	other.Target += "-2"
	s.Apply(other)
	if version() != second || get(s, model.EntityList, list.Target) == first || get(s, model.EntityTodo, other.Target) == first {
		t.Fatal("type or full ID not isolated")
	}
	replayed := New()
	replayed.Apply(update)
	create.Fields["priority"] = float64(2)
	replayed.Apply(create)
	if get(replayed, model.EntityTodo, create.Target) != second {
		t.Fatal("delivery order or equivalent JSON changed version")
	}
	rewrite := update
	rewrite.Node = "z"
	rewrite.HLC.Node = "z"
	s.Apply(rewrite)
	third := version()
	if third == second {
		t.Fatal("clock origin ignored")
	}
	del := model.Op{Kind: model.KindTodoDelete, Target: create.Target, HLC: model.HLC{Wall: 44, Node: "a"}}
	s.Apply(del)
	deleted := version()
	del.Kind = model.KindTodoRestore
	del.HLC.Counter++
	s.Apply(del)
	restored := version()
	if deleted == third || restored == third || deleted == restored {
		t.Fatal("delete and restore have no distinct versions")
	}
	lists, todos := s.Snapshot()
	if lists[0].EntityVersion != get(s, model.EntityList, list.Target) || s.GetTodo(create.Target).EntityVersion != restored || s.GetList(list.Target).EntityVersion != lists[0].EntityVersion || s.Lists()[0].EntityVersion != lists[0].EntityVersion {
		t.Fatal("read did not include the version of the returned fields")
	}
	for _, todo := range append(todos, s.Todos("", true)...) {
		if todo.EntityVersion != get(s, todo.Kind, todo.ID) {
			t.Fatal("inconsistent snapshot version")
		}
	}
}

func TestAssignmentSnapshotIsSeparateFromTodoVersion(t *testing.T) {
	s := New()
	todo := model.Op{Kind: model.KindTodoCreate, Target: "t", Fields: map[string]any{"title": "kept", "list_id": "old"}, HLC: model.HLC{Wall: 1, Node: "peer"}}
	s.Apply(todo)
	original := s.GetTodo("t")
	if original.Assignment != "missing" {
		t.Fatal("missing origin not distinguished")
	}
	list := model.Op{Kind: model.KindListCreate, Target: "old", Fields: map[string]any{"name": "same"}, HLC: model.HLC{Wall: 2, Node: "peer"}}
	s.Apply(list)
	lists, todos := s.Snapshot()
	if todos[0].Assignment != "active" || todos[0].ListVersion != lists[0].EntityVersion || todos[0].EntityVersion != original.EntityVersion {
		t.Fatal("list arrival changed the todo version or missed the snapshot")
	}
	s.Apply(model.Op{Kind: model.KindListDelete, Target: "old", HLC: model.HLC{Wall: 3, Node: "peer"}})
	list.Target = "new"
	s.Apply(list)
	now := s.Todos("", true)[0]
	if now.Assignment != "deleted" || now.ListVersion != "" || now.Str("list_id") != "old" || now.EntityVersion != original.EntityVersion || original.Assignment != "missing" {
		t.Fatal("deletion rebound the todo or mutated an earlier snapshot")
	}
}
