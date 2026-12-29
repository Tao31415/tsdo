package store

import (
	"sort"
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
		target[op.Target] = e
		created = true
	}
	fields := op.Fields
	switch op.Kind {
	case model.KindTodoDelete, model.KindListDelete:
		fields = map[string]any{"deleted": true}
	case model.KindTodoRestore:
		fields = map[string]any{"deleted": false}
	}
	for k, v := range fields {
		nv := model.NormalizeField(k, v)
		if cur, exists := e.FieldHLC[k]; exists && !cur.Less(op.HLC) {
			continue
		}
		e.Fields[k] = nv
		e.FieldHLC[k] = op.HLC
	}
	return created
}

func (s *Store) GetList(id string) *model.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e, ok := s.lists[id]; ok && !e.Bool("deleted") {
		return e.Clone()
	}
	return nil
}

func (s *Store) GetTodo(id string) *model.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e, ok := s.todos[id]; ok && !e.Bool("deleted") {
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
		out = append(out, e.Clone())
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
			todos = append(todos, e.Clone())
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
