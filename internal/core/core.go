package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"tsdo/internal/clock"
	"tsdo/internal/events"
	"tsdo/internal/model"
	"tsdo/internal/opstore"
	"tsdo/internal/store"
)

const maxPendingPerNode = 10000

type State struct {
	NodeID    string    `json:"node_id"`
	CreatedAt time.Time `json:"created_at"`
}

// Core glues clock, store, log and event hub together. Local mutations are
// serialized through mu so log append order and seq assignment are stable.
type Core struct {
	mu        sync.Mutex
	state     State
	statePath string
	Clock     *clock.Clock
	Store     *store.Store
	Log       *opstore.Log
	Hub       *events.Hub

	OnLocalOp func(model.Op)

	pending  map[string]map[uint64]model.Op
	vc       model.VectorClock
	warnings []string
	nodeInfo model.NodeInfo // identity stamped onto locally created ops
}

func Open(stateDir string) (*Core, error) {
	statePath := filepath.Join(stateDir, "state.json")
	var st State
	data, err := os.ReadFile(statePath)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &st); err != nil {
			return nil, fmt.Errorf("parse state.json: %w", err)
		}
	case os.IsNotExist(err):
		st = State{NodeID: newID(4), CreatedAt: time.Now()}
		if err := writeStateFile(statePath, st); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	if st.NodeID == "" {
		st.NodeID = newID(4)
		if err := writeStateFile(statePath, st); err != nil {
			return nil, err
		}
	}
	lg, err := opstore.Open(filepath.Join(stateDir, "ops"), false)
	if err != nil {
		return nil, err
	}
	c := &Core{
		state:     st,
		statePath: statePath,
		Clock:     clock.New(st.NodeID),
		Store:     store.New(),
		Log:       lg,
		Hub:       events.NewHub(),
		pending:   map[string]map[uint64]model.Op{},
		vc:        lg.Vector(),
		warnings:  lg.Warnings(),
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
	if maxH.Wall > 0 {
		c.Clock.Observe(maxH)
	}
	return c, nil
}

func writeStateFile(path string, st State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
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
// calls it at startup and whenever the Tailscale status is refreshed.
func (c *Core) SetNodeInfo(info model.NodeInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nodeInfo = info
}

func (c *Core) NodeInfo() model.NodeInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nodeInfo
}

// NodesView is the cross-machine identity view consumed by the UIs.
type NodesView struct {
	Self    model.NodeInfo    `json:"self"`
	Nodes   []model.NodeInfo  `json:"nodes"`
	Targets map[string]string `json:"targets"` // entity ID -> last writer node ID
}

// Nodes aggregates origin metadata from the op log. It is derived data; no
// additional persistence is needed because every op carries its origin.
func (c *Core) Nodes() NodesView {
	self := c.NodeInfo()
	if self.Node == "" {
		self.Node = c.NodeID()
	}
	view := NodesView{Self: self, Targets: map[string]string{}}
	byNode := map[string]model.NodeInfo{}
	latestSeq := map[string]uint64{}
	bestHLC := map[string]model.HLC{}
	for _, ops := range c.Log.All() {
		for _, op := range ops {
			info := op.Origin()
			if s, ok := latestSeq[info.Node]; !ok || op.Seq >= s {
				byNode[info.Node] = info
				latestSeq[info.Node] = op.Seq
			}
			if op.Target == "" {
				continue
			}
			if h, ok := bestHLC[op.Target]; !ok || op.HLC.Compare(h) > 0 {
				bestHLC[op.Target] = op.HLC
				view.Targets[op.Target] = info.Node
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
	out = append(out, c.Log.Warnings()...)
	return out
}

func (c *Core) Vector() model.VectorClock {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.vc.Clone()
}

// Mutate appends a locally-originated op, applies it and broadcasts it.
func (c *Core) Mutate(kind model.OpKind, target string, fields map[string]any) (model.Op, error) {
	c.mu.Lock()
	seq := c.Log.LastSeq(c.state.NodeID) + 1
	info := c.nodeInfo
	op := model.Op{
		ID:       fmt.Sprintf("%s:%d", c.state.NodeID, seq),
		Node:     c.state.NodeID,
		Seq:      seq,
		HLC:      c.Clock.Now(),
		Kind:     kind,
		Target:   target,
		Fields:   fields,
		IPs:      append([]string{}, info.IPs...),
		Hostname: info.Hostname,
		Account:  info.Account,
		Platform: info.Platform,
		Username: info.Username,
	}
	if err := c.Log.Append(op); err != nil {
		c.mu.Unlock()
		return op, err
	}
	c.Store.Apply(op)
	c.vc.Raise(op.Node, op.Seq)
	c.mu.Unlock()

	c.publish(op)
	if cb := c.OnLocalOp; cb != nil {
		cb(op)
	}
	return op, nil
}

func (c *Core) publish(op model.Op) {
	if data, err := json.Marshal(op); err == nil {
		c.Hub.Publish(events.Event{Type: "op", ID: op.ID, Data: data})
	}
}

type ReceiveResult struct {
	Applied int
	Gaps    map[string][2]uint64
}

// ReceiveOps merges remote ops. Ops must be contiguous per node; ops that
// arrive early are buffered until the gap is filled.
func (c *Core) ReceiveOps(ops []model.Op) ReceiveResult {
	c.mu.Lock()
	res := ReceiveResult{Gaps: map[string][2]uint64{}}
	var applied []model.Op
	now := time.Now().UnixMilli()
	const skew = int64(5 * 60 * 1000)
	for _, op := range ops {
		if !opstore.ValidNode(op.Node) || op.Seq == 0 || op.Node == c.state.NodeID {
			continue
		}
		if op.HLC.Wall > now+skew {
			c.warnings = append(c.warnings,
				fmt.Sprintf("rejected op %s:%d: HLC wall too far ahead (%dms)", op.Node, op.Seq, op.HLC.Wall-now))
			continue
		}
		if op.HLC.Node == "" {
			op.HLC.Node = op.Node
		} else if op.HLC.Node != op.Node {
			// HLC values are always issued by the op's origin node; anything
			// else would allow crafting equal timestamps and breaking LWW.
			c.warnings = append(c.warnings,
				fmt.Sprintf("rejected op %s:%d: HLC node mismatch %q", op.Node, op.Seq, op.HLC.Node))
			continue
		}
		if op.ID == "" {
			op.ID = fmt.Sprintf("%s:%d", op.Node, op.Seq)
		}
		cur := c.vc[op.Node]
		if op.Seq <= cur {
			continue
		}
		if op.Seq == cur+1 {
			if c.applyRemoteLocked(op, &applied) {
				c.drainPendingLocked(op.Node, &applied)
			}
			continue
		}
		m := c.pending[op.Node]
		if m == nil {
			m = map[uint64]model.Op{}
			c.pending[op.Node] = m
		}
		if len(m) < maxPendingPerNode {
			m[op.Seq] = op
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
	c.mu.Unlock()
	res.Applied = len(applied)
	for _, op := range applied {
		c.publish(op)
	}
	return res
}

func (c *Core) applyRemoteLocked(op model.Op, applied *[]model.Op) bool {
	if err := c.Log.Append(op); err != nil {
		c.warnings = append(c.warnings, fmt.Sprintf("append %s: %v", op.ID, err))
		return false
	}
	c.Store.Apply(op)
	c.vc.Raise(op.Node, op.Seq)
	c.Clock.Observe(op.HLC)
	*applied = append(*applied, op)
	return true
}

func (c *Core) drainPendingLocked(node string, applied *[]model.Op) {
	m := c.pending[node]
	for {
		if m == nil {
			return
		}
		next, ok := m[c.vc[node]+1]
		if !ok {
			break
		}
		delete(m, c.vc[node]+1)
		if !c.applyRemoteLocked(next, applied) {
			break
		}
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
	lists, todos := c.Store.Snapshot()
	return Snapshot{Node: c.state.NodeID, Vector: c.Vector(), Lists: lists, Todos: todos}
}
