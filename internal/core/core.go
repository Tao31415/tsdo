package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"tsdo/internal/clock"
	"tsdo/internal/control"
	"tsdo/internal/events"
	"tsdo/internal/model"
	"tsdo/internal/opstore"
	"tsdo/internal/store"
)

const maxPendingPerNode = 10000

var ErrTargetChanged = errors.New("target_changed")

// Core glues clock, store, log and event hub together. Local mutations are
// serialized through mu so log append order and seq assignment are stable.
type Core struct {
	mu              sync.Mutex
	offline         context.Context
	stopReplication context.CancelFunc
	state           State
	protection      string
	scope           control.Scope
	archived        []control.Record
	gaps            []control.Gap
	executing       map[string]bool
	Clock           *clock.Clock
	Store           *store.Store
	Log             *opstore.Log
	Control         *control.Store
	Hub             *events.Hub

	OnLocalOp func(model.Op)

	pending   map[string]map[uint64]model.Op
	skipped   map[string]skippedOp
	skipOrder uint64
	vc        model.VectorClock
	warnings  []string
	nodeInfo  model.NodeInfo // identity stamped onto locally created ops
}

func Open(stateDir string) (*Core, error) {
	if MaintenanceBlocked(stateDir) {
		return nil, ErrMaintenance
	}
	st, err := openState(stateDir)
	if err != nil {
		return nil, err
	}
	journal, err := OpenJournal(stateDir, true)
	if err != nil {
		return nil, err
	}
	lg, err := opstore.Open(filepath.Join(stateDir, "ops"), true)
	if err != nil {
		return nil, err
	}
	if lg.Protected() {
		return nil, opstore.ErrProtected
	}
	scope, err := VerifySubmissions(stateDir, st, journal, lg)
	if err != nil {
		return nil, err
	}
	journal.BindPosition(func() (control.BusinessPosition, error) { return lg.Position(st.NodeID) })
	c := materialize(st, scope, journal, lg)
	c.archived, c.gaps, err = RetiredRecords(stateDir, st)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// OpenService can project the verified business prefix without granting
// any write or network authority. A protected handle is never promoted.
func OpenService(dir string) (*Core, error) {
	if MaintenanceBlocked(dir) {
		return nil, ErrMaintenance
	}
	if !HasReplica(dir) {
		return Open(dir)
	}
	v := Inspect(dir)
	if v.Reason() == "" {
		return Open(dir)
	}
	if v.Log == nil {
		return nil, ErrCheck
	}
	c := materialize(v.State, control.Scope{}, nil, v.Log)
	c.protection = v.Reason()
	return c, nil
}

// Offline closes once on the first observed storage or ownership failure.
// Shutdown runs outside the mutation lock and leaves the local API open.
func (c *Core) Offline() <-chan struct{} { return c.offline.Done() }

func (c *Core) Protection() string {
	if c.protection != "" {
		return c.protection
	}
	if c.Log.Protected() {
		c.stopReplication()
		return "history"
	}
	if err := c.CheckScope(); err != nil {
		if errors.Is(err, ErrMaintenance) {
			return "maintenance"
		}
		return "control"
	}
	return ""
}

func materialize(st State, scope control.Scope, journal *control.Store, lg *opstore.Log) *Core {
	offline, stop := context.WithCancel(context.Background())
	c := &Core{offline: offline, stopReplication: stop, scope: scope, executing: map[string]bool{},
		state:   st,
		Clock:   clock.New(st.NodeID),
		Store:   store.New(),
		Log:     lg,
		Control: journal,
		Hub:     events.NewHub(),
		pending: map[string]map[uint64]model.Op{},
		skipped: make(map[string]skippedOp),
		vc:      lg.Vector(),
	}
	var maxH model.HLC
	for _, ops := range lg.All() {
		for _, op := range ops {
			c.Store.Apply(op)
			if maxH.Less(op.HLC) {
				maxH = op.HLC
			}
		}
	}
	c.Clock.Observe(maxH)
	return c
}

func newID(n int) string {
	buf := make([]byte, n)
	rand.Read(buf)
	return hex.EncodeToString(buf)
}

// NewEntityID returns a time-prefixed unique id for lists and todos.
func NewEntityID() string {
	return fmt.Sprintf("%013x%s", time.Now().UnixMilli(), newID(6))
}

func (c *Core) NodeID() string { return c.state.NodeID }

// SetNodeInfo updates the identity stamped on newly created ops. The server
// calls it at startup and when local machine information changes.
func (c *Core) SetNodeInfo(info model.NodeInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	info.Node = c.NodeID()
	c.nodeInfo = info.Clone()
}

func (c *Core) NodeInfo() model.NodeInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nodeInfo.Clone()
}

// NodesView is the cross-machine identity view consumed by the UIs.
type NodesView struct {
	Self        model.NodeInfo    `json:"self"`
	Nodes       []model.NodeInfo  `json:"nodes"`
	Targets     map[string]string `json:"targets"`      // entity ID -> last writer node ID
	TargetHosts map[string]string `json:"target_hosts"` // hostname at that write
}

// Nodes aggregates origin metadata from the op log. It is derived data; no
// additional persistence is needed because every op carries its origin.
func (c *Core) Nodes() NodesView {
	self := c.NodeInfo()
	if self.Node == "" {
		self.Node = c.NodeID()
	}
	view := NodesView{Self: self, Targets: map[string]string{}, TargetHosts: map[string]string{}}
	byNode := map[string]model.NodeInfo{}
	latestSeq := map[string]uint64{}
	bestHLC := map[string]model.HLC{}
	for _, ops := range c.Log.All() {
		for _, op := range ops {
			if s, ok := latestSeq[op.Node]; !ok || op.Seq >= s {
				byNode[op.Node] = op.Origin()
				latestSeq[op.Node] = op.Seq
			}
			if op.Target == "" {
				continue
			}
			if h, ok := bestHLC[op.Target]; !ok || op.HLC.Compare(h) > 0 {
				bestHLC[op.Target] = op.HLC
				view.Targets[op.Target] = op.Node
				view.TargetHosts[op.Target] = op.Hostname
			}
		}
	}
	ids := make([]string, 0, len(byNode))
	for id := range byNode {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		view.Nodes = append(view.Nodes, byNode[id])
	}
	return view
}

func (c *Core) Warnings() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := append([]string{}, c.warnings...)
	if len(c.skipped) > 0 {
		out = append(out, "clock_skew")
	}
	out = append(out, c.Log.Warnings()...)
	if c.protection != "" {
		out = append(out, c.protection)
	} else if err := c.Control.Check(); err != nil {
		c.stopReplication()
		out = append(out, err.Error())
	}
	return out
}

func (c *Core) Vector() model.VectorClock {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.vc.Clone()
}

// EntityVersion returns the current opaque server version for one entity.
func (c *Core) EntityVersion(kind, id string) (string, error) {
	return c.Store.EntityVersion(kind, id)
}

func (c *Core) publish(op model.Op) {
	if data, err := json.Marshal(op); err == nil {
		c.Hub.Publish(events.Event{Type: "op", ID: op.ID, Data: data})
	}
}

type ReceiveResult struct {
	Conflict  bool
	Protected bool
	Deferred  map[string]uint64
	Applied   int
	Gaps      map[string][2]uint64
}

// Never prefer one of two observed versions of a sequence, including
// out-of-order copies and records returned to their own origin. Comparing
// serialized values treats JSON numbers and locally built integers alike.
func sameOp(a, b model.Op) bool {
	if a.HLC.Node == "" {
		a.HLC.Node = a.Node
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func (c *Core) conflictLocked(ops []model.Op) bool {
	type position struct {
		node string
		seq  uint64
	}
	seen := make(map[position]int, len(ops))
	for i, op := range ops {
		k := position{op.Node, op.Seq}
		if prior, ok := seen[k]; ok && !sameOp(ops[prior], op) {
			return true
		}
		seen[k] = i
		if skipped, ok := c.skipped[op.Node]; ok && skipped.seq == op.Seq && skipped.digest != control.Fingerprint(op) {
			return true
		}
		if old, ok := c.pending[op.Node][op.Seq]; ok && !sameOp(old, op) {
			return true
		}
		if op.Seq <= c.vc[op.Node] {
			if old, ok := c.Log.At(op.Node, op.Seq); !ok || !sameOp(old, op) {
				return true
			}
		} else if op.Node == c.state.NodeID {
			// Another replica claims an operation we have never issued.
			return true
		}
	}
	return false
}

// ReceiveOps merges remote ops. Ops must be contiguous per node; ops that
// arrive early are buffered until the gap is filled.
func (c *Core) ReceiveOps(ops []model.Op) ReceiveResult {
	c.mu.Lock()
	if c.verifyScopeLocked() != nil || c.Log.Protected() {
		c.mu.Unlock()
		return ReceiveResult{Protected: true}
	}
	res := ReceiveResult{Gaps: map[string][2]uint64{}}
	var applied []model.Op
	valid := make([]model.Op, 0, len(ops))
	for _, op := range ops {
		if !opstore.ValidNode(op.Node) || op.Seq == 0 {
			continue
		}
		if op.HLC.Node == "" {
			op.HLC.Node = op.Node
		} else if op.HLC.Node != op.Node {
			// HLC values are always issued by the op's origin node; anything
			// else would allow crafting equal timestamps and breaking LWW.
			c.warnOnce("HLC node mismatch")
			continue
		}
		if op.ID == "" {
			op.ID = fmt.Sprintf("%s:%d", op.Node, op.Seq)
		}
		valid = append(valid, op)
	}
	// Reject the whole batch before appending, publishing or draining gaps.
	if c.conflictLocked(valid) {
		c.mu.Unlock()
		return ReceiveResult{Conflict: true}
	}
	for _, op := range valid {
		cur := c.vc[op.Node]
		if op.Seq <= cur || c.deferAhead(op, &res) {
			continue
		}
		if op.Seq == cur+1 {
			if !c.applyRemoteLocked(op, &applied) {
				res.Protected = c.Log.Protected()
				if res.Protected {
					break
				}
				continue
			}
			delete(c.pending[op.Node], op.Seq)
			c.drainPendingLocked(op.Node, &applied, &res)
			if res.Protected {
				break
			}
			continue
		}
		m := c.pending[op.Node]
		if m == nil {
			m = map[uint64]model.Op{}
			c.pending[op.Node] = m
		}
		if len(m) < maxPendingPerNode {
			m[op.Seq] = op.Clone()
		}
	}
	for node, m := range c.pending {
		if len(m) == 0 {
			continue
		}
		var maxSeq uint64
		for s := range m {
			if s > maxSeq {
				maxSeq = s
			}
		}
		if maxSeq > c.vc[node] {
			res.Gaps[node] = [2]uint64{c.vc[node] + 1, maxSeq}
		}
	}
	if res.Protected {
		c.stopReplication()
	}
	c.mu.Unlock()
	res.Applied = len(applied)
	for _, op := range applied {
		c.publish(op)
	}
	return res
}

func (c *Core) applyRemoteLocked(op model.Op, applied *[]model.Op) bool {
	if err := c.Log.Append(op); err != nil {
		c.warnOnce("operation append failed")
		return false
	}
	c.Store.Apply(op)
	c.vc.Raise(op.Node, op.Seq)
	if c.skipped[op.Node].seq == op.Seq {
		delete(c.skipped, op.Node)
	}
	c.Clock.Observe(op.HLC)
	*applied = append(*applied, op)
	return true
}

func (c *Core) drainPendingLocked(node string, applied *[]model.Op, res *ReceiveResult) {
	m := c.pending[node]
	for {
		if m == nil {
			return
		}
		next, ok := m[c.vc[node]+1]
		if !ok {
			break
		}
		// The clock may have rolled back since this position was buffered.
		if c.deferAhead(next, res) {
			break
		}
		if !c.applyRemoteLocked(next, applied) {
			res.Protected = c.Log.Protected()
			break
		}
		delete(m, next.Seq)
	}
	if len(m) == 0 {
		delete(c.pending, node)
	}
}

type Snapshot struct {
	Node   string            `json:"node"`
	Vector model.VectorClock `json:"vector"`
	Lists  []*model.Entity   `json:"lists"`
	Todos  []*model.Entity   `json:"todos"`
}

func (c *Core) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	lists, todos := c.Store.Snapshot()
	return Snapshot{Node: c.state.NodeID, Vector: c.vc.Clone(), Lists: lists, Todos: todos}
}
