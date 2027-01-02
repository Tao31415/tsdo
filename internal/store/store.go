package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"

	"tsdo/internal/model"
)

// Store is the materialized state derived from the operation log. Merging is
// field-level last-writer-wins on HLC, so applying the same op set in any
// order converges to the same state.
type Store struct {
	mu    sync.RWMutex
	lists map[string]*model.Entity
	todos map[string]*model.Entity
}

func New() *Store {
	return &Store{
		lists: map[string]*model.Entity{},
		todos: map[string]*model.Entity{},
	}
}

// Apply merges op into the store and reports whether the entity is new.
func (s *Store) Apply(op model.Op) (created bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var target map[string]*model.Entity
	kind := model.EntityTodo
	if op.EntityKind() == model.EntityList {
		target = s.lists
		kind = model.EntityList
	} else {
		target = s.todos
	}
	e, ok := target[op.Target]
	if !ok {
		e = model.NewEntity(op.Target, kind)
		e.Incomplete = kind == model.EntityTodo
		target[op.Target] = e
		created = true
	}
	applyFields(e, op)
	return created
}

// Project applies exactly the same merge rules to a detached entity, so
// we can bind its post-write version before the durable append.
func Project(current *model.Entity, op model.Op) *model.Entity {
	var e *model.Entity
	if current == nil {
		e = model.NewEntity(op.Target, op.EntityKind())
	} else {
		e = current.Clone()
	}
	applyFields(e, op)
	return e
}

func applyFields(e *model.Entity, op model.Op) {
	if op.Kind == model.KindTodoCreate {
		e.Incomplete = false
	}
	for k, v := range op.EffectiveFields() {
		nv := model.NormalizeField(k, v)
		if cur, exists := e.FieldHLC[k]; exists && !cur.Less(op.HLC) {
			continue
		}
		e.Fields[k] = nv
		e.FieldHLC[k] = op.HLC
	}
	// Keep this on the entity itself. A reader must never stamp fields from
	// one snapshot with a version fetched after a concurrent write.
	e.EntityVersion, _ = entityVersion(e)

}

func (s *Store) GetList(id string) *model.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e, ok := s.lists[id]; ok && !e.Bool("deleted") {
		return e.Clone()
	}
	return nil
}

// todoViewLocked copies both sides of the association under the same lock.
func (s *Store) todoViewLocked(e *model.Entity) *model.Entity {
	out := e.Clone()
	out.Incomplete = e.Incomplete || strings.TrimSpace(e.Str("title")) == ""
	id := e.Str("list_id")
	list := s.lists[id]
	switch {
	case id == "":
		out.Assignment = "empty"
	case list == nil:
		out.Assignment = "missing"
	case list.Bool("deleted"):
		out.Assignment = "deleted"
	default:
		out.Assignment = "active"
		out.ListVersion = list.EntityVersion
	}
	return out
}

func (s *Store) GetTodo(id string) *model.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e, ok := s.todos[id]; ok && !e.Bool("deleted") {
		return s.todoViewLocked(e)
	}
	return nil
}

// GetTodoAny returns a todo including a deleted tombstone. Restore and
// recovery flows need the tombstone's entity version for optimistic locking.
func (s *Store) GetTodoAny(id string) *model.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e, ok := s.todos[id]; ok {
		return s.todoViewLocked(e)
	}
	return nil
}

// GetListAny returns a list including a deleted tombstone.
func (s *Store) GetListAny(id string) *model.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e, ok := s.lists[id]; ok {
		return e.Clone()
	}
	return nil
}

func (s *Store) Lists() []*model.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Entity, 0, len(s.lists))
	for _, e := range s.lists {
		if e.Bool("deleted") {
			continue
		}
		out = append(out, e.Clone())
	}
	sort.Slice(out, lessListFn(out))
	return out
}

func (s *Store) Todos(listID string, includeDone bool) []*model.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Entity, 0, len(s.todos))
	for _, e := range s.todos {
		if e.Bool("deleted") {
			continue
		}
		if listID != "" && e.Str("list_id") != listID {
			continue
		}
		if !includeDone && e.Bool("done") {
			continue
		}
		out = append(out, s.todoViewLocked(e))
	}
	sort.Slice(out, lessTodoFn(out))
	return out
}

func (s *Store) Snapshot() ([]*model.Entity, []*model.Entity) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	lists := make([]*model.Entity, 0, len(s.lists))
	for _, e := range s.lists {
		if !e.Bool("deleted") {
			lists = append(lists, e.Clone())
		}
	}
	todos := make([]*model.Entity, 0, len(s.todos))
	for _, e := range s.todos {
		if !e.Bool("deleted") {
			todos = append(todos, s.todoViewLocked(e))
		}
	}
	sort.Slice(lists, lessListFn(lists))
	sort.Slice(todos, lessTodoFn(todos))
	return lists, todos
}

func (s *Store) Counts() (lists, todos int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.lists {
		if !e.Bool("deleted") {
			lists++
		}
	}
	for _, e := range s.todos {
		if !e.Bool("deleted") {
			todos++
		}
	}
	return
}

func lessListFn(items []*model.Entity) func(i, j int) bool {
	return func(i, j int) bool {
		a, b := items[i], items[j]
		ao, bo := a.Int("order"), b.Int("order")
		if ao != bo {
			return ao < bo
		}
		an, bn := a.Str("name"), b.Str("name")
		if an != bn {
			return an < bn
		}
		// Deterministic final tie-breaker: without it, lists with equal order
		// and name (e.g. two "Inbox" lists) keep the random order of Go's map
		// iteration, making the sidebar order flicker between fetches.
		return a.ID < b.ID
	}
}

func lessTodoFn(items []*model.Entity) func(i, j int) bool {
	return func(i, j int) bool {
		a, b := items[i], items[j]
		ad, bd := a.Bool("done"), b.Bool("done")
		if ad != bd {
			return !ad
		}
		ap, bp := a.Int("priority"), b.Int("priority")
		if ap != bp {
			return ap < bp
		}
		au, bu := a.Str("due"), b.Str("due")
		if au != bu {
			if au == "" {
				return false
			}
			if bu == "" {
				return true
			}
			return au < bu
		}
		if at, bt := a.Str("created_at"), b.Str("created_at"); at != bt {
			return at < bt
		}
		// Replicas can create several todos within one timestamp tick.
		return a.ID < b.ID
	}
}

// EntityVersion returns a stable opaque version of the complete materialized
// entity, including field HLCs and deletion state. It is independent of the
// submission-control version and is safe to compare across replays.
func (s *Store) EntityVersion(kind, id string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var entities map[string]*model.Entity
	switch kind {
	case model.EntityList:
		entities = s.lists
	case model.EntityTodo:
		entities = s.todos
	default:
		return "", fmt.Errorf("unknown entity kind %q", kind)
	}
	e, ok := entities[id]
	if !ok {
		return "", fmt.Errorf("%s %q not found", kind, id)
	}
	if e.EntityVersion == "" {
		return "", fmt.Errorf("cannot encode entity version")
	}
	return e.EntityVersion, nil
}

// ChangedFields omits equal fields from mixed patches as well. A change
// to one field must not stamp an unrelated field with a fresh HLC.
func ChangedFields(e *model.Entity, fields map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		if e != nil {
			if cur, ok := e.Fields[k]; ok && reflect.DeepEqual(cur, model.NormalizeField(k, v)) {
				continue
			}
		}
		out[k] = v
	}
	return out
}

func entityVersion(e *model.Entity) (string, error) {
	payload := struct {
		ID       string               `json:"id"`
		Kind     string               `json:"kind"`
		Fields   map[string]any       `json:"fields"`
		FieldHLC map[string]model.HLC `json:"field_hlc"`
		Deleted  bool                 `json:"deleted"`
	}{ID: e.ID, Kind: e.Kind, Fields: e.Fields, FieldHLC: e.FieldHLC, Deleted: e.Bool("deleted")}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return "ev1-" + hex.EncodeToString(sum[:]), nil
}

func (s *Store) DeletedTodos() []*model.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*model.Entity
	for _, e := range s.todos {
		if e.Bool("deleted") {
			out = append(out, s.todoViewLocked(e))
		}
	}
	return out
}
