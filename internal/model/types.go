package model

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

type OpKind string

const (
	KindListCreate  OpKind = "list.create"
	KindListUpdate  OpKind = "list.update"
	KindListDelete  OpKind = "list.delete"
	KindTodoCreate  OpKind = "todo.create"
	KindTodoUpdate  OpKind = "todo.update"
	KindTodoDelete  OpKind = "todo.delete"
	KindTodoRestore OpKind = "todo.restore"
)

const (
	EntityList = "list"
	EntityTodo = "todo"
)

// HLC is a hybrid logical clock value. Ordering: Wall, then Counter, then Node.
type HLC struct {
	Wall    int64  `json:"wall"`
	Counter uint32 `json:"counter"`
	Node    string `json:"node"`
}

func (h HLC) Compare(o HLC) int {
	if h.Wall != o.Wall {
		if h.Wall < o.Wall {
			return -1
		}
		return 1
	}
	if h.Counter != o.Counter {
		if h.Counter < o.Counter {
			return -1
		}
		return 1
	}
	switch {
	case h.Node < o.Node:
		return -1
	case h.Node > o.Node:
		return 1
	}
	return 0
}

func (h HLC) Less(o HLC) bool { return h.Compare(o) < 0 }

func (h HLC) String() string {
	return fmt.Sprintf("%013d.%05d.%s", h.Wall, h.Counter, h.Node)
}

type VectorClock map[string]uint64

func (v VectorClock) Clone() VectorClock {
	out := make(VectorClock, len(v))
	for k, s := range v {
		out[k] = s
	}
	return out
}

func (v VectorClock) Raise(node string, seq uint64) {
	if seq > v[node] {
		v[node] = seq
	}
}

// NodeInfo describes the machine that owns a node ID. It is stamped onto
// every op so peers can see which device/account/user produced a change.
type NodeInfo struct {
	Node       string   `json:"node"`
	IPs        []string `json:"ips,omitempty"`
	Hostname   string   `json:"hostname,omitempty"`
	Account    string   `json:"account,omitempty"`
	Platform   string   `json:"platform,omitempty"`
	Username   string   `json:"username,omitempty"`
	SyncIP     string   `json:"sync_ip,omitempty"`
	VerifyIP   string   `json:"verify_ip,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
}

// Clone separates the mutable address lists from the local snapshot.
func (n NodeInfo) Clone() NodeInfo {
	n.IPs = slices.Clone(n.IPs)
	n.Candidates = slices.Clone(n.Candidates)
	return n
}

// OriginEntry is a read-only projection for the local history viewer.
// Never include todo contents or any routing or membership material.
type OriginEntry struct {
	ID     string `json:"id"`
	Target string `json:"target"`
	Kind   OpKind `json:"kind"`
	Wall   int64  `json:"wall"`
	NodeInfo
}

type OriginPage struct {
	Entries []OriginEntry `json:"entries"`
	Next    string        `json:"next,omitempty"`
}

// Op is one entry of the append-only operation log. Seq is per-node and
// starts at 1; ID is always "node:seq". The origin fields are metadata about
// the machine that created the op; they travel with the op across peers.
type Op struct {
	ID         string         `json:"id"`
	Node       string         `json:"node"`
	Seq        uint64         `json:"seq"`
	HLC        HLC            `json:"hlc"`
	Kind       OpKind         `json:"kind"`
	Target     string         `json:"target"`
	Fields     map[string]any `json:"fields,omitempty"`
	IPs        []string       `json:"ips,omitempty"`
	Hostname   string         `json:"hostname,omitempty"`
	Account    string         `json:"account,omitempty"`
	Platform   string         `json:"platform,omitempty"`
	Username   string         `json:"username,omitempty"`
	SyncIP     string         `json:"sync_ip,omitempty"`
	VerifyIP   string         `json:"verify_ip,omitempty"`
	Candidates []string       `json:"candidates,omitempty"`
}

// Clone detaches the mutable containers of an operation. Business fields
// are JSON scalars, so a shallow map copy is sufficient.
func (o Op) Clone() Op {
	o.Fields = maps.Clone(o.Fields)
	o.IPs = slices.Clone(o.IPs)
	o.Candidates = slices.Clone(o.Candidates)
	return o
}

// Origin returns the node metadata carried by this op.
func (o *Op) Origin() NodeInfo {
	return NodeInfo{
		Node: o.Node, IPs: slices.Clone(o.IPs), Hostname: o.Hostname,
		Account: o.Account, Platform: o.Platform, Username: o.Username,
		SyncIP: o.SyncIP, VerifyIP: o.VerifyIP, Candidates: slices.Clone(o.Candidates),
	}
}

func (o *Op) EntityKind() string {
	switch o.Kind {
	case KindListCreate, KindListUpdate, KindListDelete:
		return EntityList
	}
	return EntityTodo
}

// EffectiveFields is the write set used by merging, admission and recovery.
// A delete or restore changes only the tombstone, regardless of payload.
func (o Op) EffectiveFields() map[string]any {
	switch o.Kind {
	case KindTodoDelete, KindListDelete:
		return map[string]any{"deleted": true}
	case KindTodoRestore:
		return map[string]any{"deleted": false}
	}
	return o.Fields
}

// Entity is the materialized state of a list or todo. Fields holds the
// normalized field values; FieldHLC keeps the HLC of the winning write per
// field. FieldHLC is derived on replay and never persisted in snapshots.
type Entity struct {
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	Fields        map[string]any `json:"fields"`
	FieldHLC      map[string]HLC `json:"-"`
	EntityVersion string         `json:"entity_version,omitempty"`
	// Assignment is derived on read. Related list changes do not rewrite
	// a todo or change its own version.
	Incomplete  bool   `json:"incomplete,omitempty"`
	Assignment  string `json:"assignment,omitempty"`
	ListVersion string `json:"list_version,omitempty"`
}

func NewEntity(id, kind string) *Entity {
	return &Entity{ID: id, Kind: kind, Fields: map[string]any{}, FieldHLC: map[string]HLC{}}
}

func (e *Entity) Clone() *Entity {
	c := &Entity{
		ID:            e.ID,
		Kind:          e.Kind,
		Fields:        make(map[string]any, len(e.Fields)),
		FieldHLC:      make(map[string]HLC, len(e.FieldHLC)),
		EntityVersion: e.EntityVersion,
		Assignment:    e.Assignment,
		Incomplete:    e.Incomplete,
		ListVersion:   e.ListVersion,
	}
	for k, v := range e.Fields {
		c.Fields[k] = v
	}
	for k, v := range e.FieldHLC {
		c.FieldHLC[k] = v
	}
	return c
}

func (e *Entity) Str(k string) string {
	if v, ok := e.Fields[k]; ok {
		return AsString(v)
	}
	return ""
}

func (e *Entity) Int(k string) int {
	if v, ok := e.Fields[k]; ok {
		return AsInt(v)
	}
	return 0
}

func (e *Entity) Bool(k string) bool {
	if v, ok := e.Fields[k]; ok {
		return AsBool(v)
	}
	return false
}

func AsString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

func AsInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case uint64:
		return int(t)
	case float64:
		return int(t)
	case float32:
		return int(t)
	case bool:
		if t {
			return 1
		}
		return 0
	case string:
		var n int
		fmt.Sscanf(t, "%d", &n)
		return n
	}
	return 0
}

func AsBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case int:
		return t != 0
	case float64:
		return t != 0
	case string:
		return t == "true" || t == "1"
	}
	return false
}

// NormalizeField coerces a field value to its canonical Go type so that
// entities merged from JSON-decoded ops (float64 numbers) and locally built
// ops behave identically.
func NormalizeField(key string, v any) any {
	switch key {
	case "priority", "order":
		return AsInt(v)
	case "done", "deleted":
		return AsBool(v)
	case "title", "notes", "name", "list_id", "due", "created_at":
		return AsString(v)
	}
	return v
}

func NowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}
