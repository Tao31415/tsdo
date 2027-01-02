package core

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"strings"

	"tsdo/internal/model"
	"tsdo/internal/opstore"
	"tsdo/internal/store"
)

var (
	ErrListVersionRequired = errors.New("list_version required")
	ErrListAmbiguous       = errors.New("list_ambiguous")
)

// Mutation contains normalized business fields and separate local-only
// preconditions. None of the preconditions belong in the operation log.
type Mutation struct {
	Input                    map[string]any
	OriginalTarget, DeleteID string
	Kind                     model.OpKind
	Target                   string
	Fields                   map[string]any
	Expected                 string
	ListVersion              string
	Assignment               string
	DeleteOperation          string
	NewList                  string
}

type MutationResult struct {
	Op     model.Op
	Entity *model.Entity
}

// Mutate is the low-level local writer. The local HTTP API uses ApplyMutation
// so that every user-selected target is checked before the first append.
func (c *Core) Mutate(kind model.OpKind, target string, fields map[string]any) (model.Op, error) {
	res, err := c.runMutation(Mutation{Kind: kind, Target: target, Fields: fields}, false)
	return res.Op, err
}

func (c *Core) MutateIfVersion(kind model.OpKind, target string, fields map[string]any, expected string) (model.Op, string, error) {
	res, err := c.ApplyMutation(Mutation{Kind: kind, Target: target, Fields: fields, Expected: expected})
	var version string
	if res.Entity != nil {
		version = res.Entity.EntityVersion
	}
	return res.Op, version, err
}

// ApplyMutation returns the exact projection observed at the write boundary,
// even if a subsequent change arrives before the HTTP response is encoded.
func (c *Core) ApplyMutation(m Mutation) (MutationResult, error) {
	return c.runMutation(m, true)
}

func (c *Core) runMutation(m Mutation, guarded bool) (MutationResult, error) {
	c.mu.Lock()
	var written []model.Op
	res, err := c.mutateLocked(m, guarded, &written)
	if c.Log.Protected() {
		c.stopReplication()
	}
	c.mu.Unlock()
	// Never call into sync while holding the mutation lock. A successful
	// list creation remains a real operation if the next disk write fails.
	for _, op := range written {
		c.notifyLocal(op)
	}
	return res, err
}
func (c *Core) notifyLocal(op model.Op) {
	c.publish(op)
	if cb := c.OnLocalOp; cb != nil {
		cb(op)
	}
}

func (c *Core) target(kind model.OpKind, id string) *model.Entity {
	op := model.Op{Kind: kind}
	if op.EntityKind() == model.EntityList {
		return c.Store.GetListAny(id)
	}
	return c.Store.GetTodoAny(id)
}

func (c *Core) writableLocked() error {
	if c.Log.Protected() {
		return opstore.ErrProtected
	}
	return c.verifyScopeLocked()
}

func (c *Core) mutateLocked(m Mutation, guarded bool, written *[]model.Op) (MutationResult, error) {
	if err := c.writableLocked(); err != nil {
		return MutationResult{}, err
	}
	// Converted replicas must have a receipt for every new local operation.
	if len(c.gaps) > 0 || formatPresent(filepath.Dir(c.Log.Dir())) {
		return MutationResult{}, opstore.ErrProtected
	}
	current := c.target(m.Kind, m.Target)
	before := MutationResult{Entity: current}
	if guarded {
		if strings.TrimSpace(m.Target) == "" {
			return before, ErrTargetChanged
		}
		switch m.Kind {
		case model.KindListCreate, model.KindTodoCreate:
			if current != nil || m.Expected != "" || m.Fields == nil {
				return before, ErrTargetChanged
			}
		default:
			if current == nil || current.Incomplete || m.Expected == "" || current.EntityVersion != m.Expected || current.Bool("deleted") != (m.Kind == model.KindTodoRestore) {
				return before, ErrTargetChanged
			}
		}
		if m.Assignment != "" && (current == nil || m.Assignment != current.Assignment) {
			return before, ErrTargetChanged
		}
		if m.Kind == model.KindTodoRestore {
			deletion := c.deletionLocked(current)
			if current.Assignment != "active" || deletion == "" ||
				(m.DeleteOperation != "" && m.DeleteOperation != deletion) ||
				(m.ListVersion != "" && m.ListVersion != current.ListVersion) {
				return before, ErrTargetChanged
			}
		}
		if m.Kind == model.KindListCreate {
			m.Fields = maps.Clone(m.Fields)
			m.Fields["order"] = c.nextOrderLocked()
		}
		_, move := m.Fields["list_id"]
		if m.Kind == model.KindTodoCreate || m.Kind == model.KindTodoUpdate && (move || m.NewList != "") {
			if m.Kind == model.KindTodoUpdate && m.Assignment == "" {
				return before, ErrTargetChanged
			}
			id, err := c.listForWriteLocked(m, written)
			if err != nil {
				return before, err
			}
			m.Fields = maps.Clone(m.Fields)
			m.Fields["list_id"] = id
		}
	}
	if m.Kind == model.KindListUpdate || m.Kind == model.KindTodoUpdate {
		m.Fields = store.ChangedFields(current, m.Fields)
		if len(m.Fields) == 0 {
			return before, nil
		}
	}
	return c.appendLocked(m.Kind, m.Target, m.Fields, written)
}

func (c *Core) nextOrderLocked() int {
	order := 0
	for _, l := range c.Store.Lists() {
		if l.Int("order") >= order {
			order = l.Int("order") + 1
		}
	}
	return order
}

// Resolve an explicit ID, a default Inbox, or a confirmed absent name.
// Recheck the candidate set before creating anything, under the same lock
// as the dependent todo. A changed target never falls back to a new list.
func (c *Core) listForWriteLocked(m Mutation, written *[]model.Op) (string, error) {
	id, _ := m.Fields["list_id"].(string)
	if id != "" {
		if m.ListVersion == "" {
			return "", ErrListVersionRequired
		}
		l := c.Store.GetList(id)
		if l == nil || l.EntityVersion != m.ListVersion {
			return "", ErrTargetChanged
		}
		return id, nil
	}
	name := m.NewList
	if name == "" {
		name = "Inbox"
	}
	var match *model.Entity
	for _, l := range c.Store.Lists() {
		if strings.EqualFold(l.Str("name"), name) {
			if m.NewList != "" {
				return "", ErrTargetChanged
			}
			if match != nil {
				if m.ListVersion != "" {
					return "", ErrTargetChanged
				}
				return "", ErrListAmbiguous
			}
			match = l
		}
	}
	if match != nil {
		if m.ListVersion == "" {
			return "", ErrListVersionRequired
		}
		if match.EntityVersion != m.ListVersion {
			return "", ErrTargetChanged
		}
		return match.ID, nil
	}
	if m.ListVersion != "" {
		return "", ErrTargetChanged
	}
	if err := c.Clock.CheckSteps(2); err != nil {
		return "", err
	}
	id = NewEntityID()
	if c.Store.GetListAny(id) != nil {
		return "", ErrTargetChanged
	}
	order := 0
	if m.NewList != "" {
		order = c.nextOrderLocked()
	}
	_, err := c.appendLocked(model.KindListCreate, id, map[string]any{"name": name, "order": order, "created_at": model.NowRFC3339()}, written)
	return id, err
}

func (c *Core) appendLocked(kind model.OpKind, target string, fields map[string]any, written *[]model.Op) (MutationResult, error) {
	if err := c.writableLocked(); err != nil {
		return MutationResult{}, err
	}
	res, err := c.writeLocked(kind, target, fields, c.Log.Append)
	if err == nil {
		*written = append(*written, res.Op)
	}
	return res, err
}
func (c *Core) writeLocked(kind model.OpKind, target string, fields map[string]any, write func(model.Op) error) (MutationResult, error) {
	seq := c.Log.LastSeq(c.state.NodeID) + 1
	info := c.nodeInfo.Clone()
	op := model.Op{
		ID: fmt.Sprintf("%s:%d", c.state.NodeID, seq), Node: c.state.NodeID, Seq: seq,
		Kind: kind, Target: target, Fields: fields, IPs: info.IPs, Hostname: info.Hostname,
		Account: info.Account, Platform: info.Platform, Username: info.Username,
		SyncIP: info.SyncIP, VerifyIP: info.VerifyIP, Candidates: info.Candidates,
	}
	want := op.EffectiveFields()
	hlc, err := c.Clock.Issue(func(next model.HLC) error {
		if e := c.target(kind, target); e != nil {
			for k := range want {
				if cur, ok := e.FieldHLC[k]; ok && !cur.Less(next) {
					return ErrTargetChanged
				}
			}
		}
		op.HLC = next
		return write(op)
	})
	if err != nil {
		return MutationResult{}, err
	}
	c.Store.Apply(op)
	e := c.target(kind, target)
	if e == nil || e.EntityVersion == "" {
		c.Log.Protect()
		return MutationResult{}, opstore.ErrProtected
	}
	for k, v := range want {
		if e.FieldHLC[k] != hlc || !reflect.DeepEqual(e.Fields[k], model.NormalizeField(k, v)) {
			c.Log.Protect()
			return MutationResult{}, opstore.ErrProtected
		}
	}
	c.vc.Raise(op.Node, op.Seq)

	return MutationResult{Op: op, Entity: e}, nil
}

// TodoDetail is local-only. Never infer the effective deletion from the
// most recent operation: a later edit may have changed a different field.
func (c *Core) TodoDetail(id string) (*model.Entity, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	todo := c.Store.GetTodoAny(id)
	if todo == nil || !todo.Bool("deleted") {
		return todo, ""
	}
	return todo, c.deletionLocked(todo)
}

func (c *Core) deletionLocked(todo *model.Entity) string {
	if strings.TrimSpace(todo.Str("title")) == "" {
		return ""
	}
	var created bool
	winners := make(map[string]string, len(todo.Fields))
	for _, op := range c.Log.EntityOps(model.EntityTodo, todo.ID) {
		if op.Kind == model.KindTodoCreate {
			created = true
		}
		for k, v := range op.EffectiveFields() {
			if stamp, ok := todo.FieldHLC[k]; !ok || stamp != op.HLC {
				continue
			}
			if winners[k] != "" || !reflect.DeepEqual(todo.Fields[k], model.NormalizeField(k, v)) || k == "deleted" && op.Kind != model.KindTodoDelete {
				return ""
			}
			winners[k] = op.ID
		}
	}
	if !created || len(winners) != len(todo.Fields) {
		return ""
	}
	return winners["deleted"]
}
