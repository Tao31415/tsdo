package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/events"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/netx"
)

const (
	maxOpsPerRound   = 500
	maxRounds        = 40
	maxParallelPeers = 4
	maxRetryDelay    = 30 * time.Second
)

var errConflict = group.ErrSourceConflict

// Production transports bind transfers to a verified group. In-process
// protocol tests also run without a roster.
type managedNet interface {
	SyncGroup() *group.Store
	VerifyPeer(context.Context, netx.Peer) bool
}

var _ managedNet = (*netx.TailcatNet)(nil)

// Engine replicates the op log between peers:
//   - immediate fanout push after every local mutation
//   - periodic anti-entropy pull (vector clock diff, both directions)
type Engine struct {
	core    *core.Core
	net     netx.Net
	managed managedNet

	interval time.Duration
	logf     func(string, ...any)

	discoveryFailed  bool
	receiveMu        sync.Mutex
	mu               sync.Mutex
	httpc            *http.Client
	peers            map[string]*peerState
	ctx              context.Context
	cancel           context.CancelFunc
	kick             chan struct{}
	pending          []*peerState
	active, retrying int
	started          bool
	wg               sync.WaitGroup
}

type peerState struct {
	peer            netx.Peer
	running, queued bool
	push            *model.Op // nil for a full pull/push cycle
	checked         bool
	dirty           bool
	retry           bool
	backoff         time.Duration
	nextTry         time.Time
	verified        time.Time // successful roster-only contact during a pause
	lastOK          time.Time
	lastErr         string
	rtt             time.Duration // round-trip time of the last successful pull
}

func New(c *core.Core, n netx.Net, interval time.Duration, logf func(string, ...any)) *Engine {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if interval <= 0 {
		interval = 5 * time.Second
	}
	managed, _ := n.(managedNet)
	return &Engine{
		managed: managed,
		core:    c,
		net:     n,

		interval: interval,
		logf:     logf,
		peers:    map[string]*peerState{},
		kick:     make(chan struct{}, 1),
	}
}

func (e *Engine) Start(ctx context.Context) {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return
	}
	e.started = true
	e.ctx, e.cancel = context.WithCancel(ctx)
	hc := e.net.HTTPClient()
	if hc == nil {
		hc = &http.Client{}
	}
	hcCopy := *hc
	hcCopy.Timeout = 10 * time.Second
	e.httpc = &hcCopy
	e.core.OnLocalOp = e.OnLocalOp
	e.wg.Add(1)
	e.mu.Unlock()
	go e.loop()
}

func (e *Engine) Stop() {
	e.mu.Lock()
	if e.cancel != nil {
		e.cancel()
	}
	e.mu.Unlock()
	e.wg.Wait()
}

func (e *Engine) loop() {
	defer e.wg.Done()
	t := time.NewTicker(e.interval)
	defer t.Stop()
	e.cycle()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-t.C:
			e.cycle()
		case <-e.kick:
			e.cycle()
		}
	}
}

// SyncNow schedules an immediate anti-entropy cycle.
func (e *Engine) SyncNow() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.started || e.ctx.Err() != nil {
		return
	}
	// A resume arriving during a verification-only cycle must not wait
	// for the next periodic tick. Only explicit requests set this flag.
	for _, st := range e.peers {
		st.nextTry = time.Time{}
		if st.running {
			st.retry = true
		}
	}
	select {
	case e.kick <- struct{}{}:
	default:
	}
}

func (e *Engine) cycle() {
	peers, err := e.net.Peers(e.ctx)
	e.mu.Lock()
	changed := e.discoveryFailed != (err != nil)
	e.discoveryFailed = err != nil
	e.mu.Unlock()
	if changed {
		e.core.Hub.Publish(events.Event{Type: "sync", Data: []byte("{}")})
	}
	if err != nil {
		e.logf("peer discovery: %v", err)
		return
	}
	// One in-flight cycle per member. A slow or offline administrator
	// must not hold up first contact between the other members.
	e.mu.Lock()
	defer e.mu.Unlock()
	current := make(map[string]*peerState, len(peers))
	for _, p := range peers {
		st := e.stateLocked(p)
		st.peer = p
		current[peerID(p)] = st
		if st.running || time.Now().Before(st.nextTry) || (e.managed == nil && st.lastErr == errConflict.Error()) {
			continue
		}
		e.enqueueLocked(st, nil)
	}
	e.peers = current
	e.dispatchLocked()
}

// Keep one entry per member, not one goroutine per edit. Two pending
// writes can be covered by a single vector exchange against the log.
func (e *Engine) enqueueLocked(st *peerState, op *model.Op) {
	if st.queued {
		st.push = nil
		return
	}
	st.queued, st.push = true, op
	e.pending = append(e.pending, st)
}

// Limit outbound pushes, pulls and roster checks together. Leave room for
// a healthy member even when many unavailable members are due for retry.
func (e *Engine) dispatchLocked() {
	for i := 0; i < len(e.pending) && e.active < maxParallelPeers && e.ctx.Err() == nil; {
		st := e.pending[i]
		p := st.peer
		retry := st.backoff != 0
		if retry && e.retrying >= maxParallelPeers-1 {
			i++
			continue
		}
		e.pending = slices.Delete(e.pending, i, i+1)
		st.queued = false
		if e.peers[peerID(p)] != st {
			continue
		}
		e.active++
		if retry {
			e.retrying++
		}
		op := st.push
		st.push, st.running = nil, true
		e.wg.Go(func() {
			err := e.syncPeer(p, op)
			e.rememberConflict(p, err)
			e.mu.Lock()
			defer e.mu.Unlock()
			e.active--
			if retry {
				e.retrying--
			}
			st.running = false
			if e.peers[peerID(p)] == st {
				// After a single missed push the next edit may still
				// repair the gap immediately. A second failure must wait.
				repair := op != nil && st.backoff == 0
				e.recordLocked(st, err)
				st.checked = err == nil || (repair && st.lastErr == "peer_unavailable")
				if st.retry || (st.dirty && st.checked) {
					e.enqueueLocked(st, nil)
				}
				st.retry, st.dirty = false, false
			}
			e.dispatchLocked()
		})
	}
}

func peerID(p netx.Peer) string {
	if p.MemberID == "" {
		return p.Node // in-process protocol tests without a roster
	}
	return p.MemberID
}

func (e *Engine) stateLocked(p netx.Peer) *peerState {
	id := peerID(p)
	st := e.peers[id]
	if st == nil {
		st = &peerState{peer: p}
		e.peers[id] = st
	}
	return st
}

// SourceConflict reports whether conflicts block all unpaused peers.
func (e *Engine) SourceConflict() bool {
	var roster group.Status
	if e.managed != nil {
		roster = e.managed.SyncGroup().Status()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.managed != nil {
		conflict := false
		for _, m := range roster.Members {
			if roster.PausedAll || m.Paused || m.ID == roster.MemberID {
				continue
			}
			st := e.peers[m.ID]
			if st == nil || st.lastErr != errConflict.Error() {
				return false
			}
			conflict = true
		}
		return conflict
	}
	for _, st := range e.peers {
		if st.lastErr != errConflict.Error() {
			return false
		}
	}
	return len(e.peers) > 0
}

func (e *Engine) Ready() bool {
	if e.SourceConflict() {
		return false
	}
	if n, ok := e.net.(interface{ Ready() bool }); ok {
		return n.Ready()
	}
	return true
}

func (e *Engine) begin(ctx context.Context, p netx.Peer) (context.Context, func(), error) {
	if e.managed == nil {
		if p.MemberID != "" {
			return nil, nil, group.ErrUnavailable
		}
		return ctx, func() {}, nil
	}
	return e.managed.SyncGroup().BeginTransfer(ctx, p.MemberID)
}

func (e *Engine) syncPeer(p netx.Peer, op *model.Op) error {
	if e.managed != nil && e.blocked(p) {
		// Divergent operation histories do not invalidate roster evidence.
		e.managed.VerifyPeer(e.ctx, p)
		return errConflict
	}
	ctx, done, err := e.begin(e.ctx, p)
	if errors.Is(err, group.ErrSuccessionConflict) {
		// Announce the verifiable fork to known peers without granting
		// either side a data lease or adopting a disputed roster.
		e.managed.VerifyPeer(e.ctx, p)
		return err
	}
	if errors.Is(err, group.ErrPaused) || errors.Is(err, group.ErrSuccessionPending) {
		if !e.managed.VerifyPeer(e.ctx, p) {
			return group.ErrUnavailable
		}
		return err
	}
	if err != nil {
		return err
	}
	defer done()
	if op != nil {
		_, err = e.push(ctx, p, []model.Op{*op})
		return err
	}
	return e.syncPeerAddr(ctx, p)
}

func (e *Engine) syncPeerAddr(ctx context.Context, p netx.Peer) error {
	var remoteVC model.VectorClock
	for range maxRounds {
		if e.blocked(p) {
			return errConflict
		}
		vc := e.core.Vector()
		var pull PullResponse
		start := time.Now()
		req := PullRequest{Node: e.core.NodeID(), Vector: vc, Prefixes: e.core.Log.Prefixes(vc)}
		if err := e.post(ctx, p.URL+"/sync/pull", req, &pull); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if p.Node != pull.Node || pull.Node == e.core.NodeID() || e.diverged(pull.Vector, pull.Prefixes) {
			return errConflict
		}
		e.mu.Lock()
		e.stateLocked(p).rtt = time.Since(start)
		e.mu.Unlock()
		res, ok := e.merge(ctx, p, pull.Ops)
		if !ok {
			return ctx.Err()
		}
		if res.Conflict {
			return errConflict
		}
		remoteVC = pull.Vector
		if !pull.Truncated {
			break
		}
		if maps.Equal(vc, e.core.Vector()) {
			return errors.New("pull made no progress")
		}
	}
	for range maxRounds {
		ops, truncated := e.core.Log.OpsSince(remoteVC, maxOpsPerRound)
		if len(ops) == 0 {
			return nil
		}
		push, err := e.push(ctx, p, ops)
		if err != nil {
			return err
		}
		if maps.Equal(remoteVC, push.Vector) {
			return errors.New("push made no progress")
		}
		remoteVC = push.Vector
		if !truncated {
			return nil
		}
	}
	return nil
}

// Attach the known prefix immediately preceding the first op per origin.
// A receiver behind that sequence still uses ordinary gap repair.
func beforeBatch(ops []model.Op) model.VectorClock {
	vc := model.VectorClock{}
	for _, op := range ops {
		if seq, ok := vc[op.Node]; op.Seq > 0 && (!ok || op.Seq-1 < seq) {
			vc[op.Node] = op.Seq - 1
		}
	}
	return vc
}

func (e *Engine) push(ctx context.Context, p netx.Peer, ops []model.Op) (PushResponse, error) {
	send := func(batch []model.Op) (PushResponse, error) {
		var reply PushResponse
		if e.blocked(p) {
			return reply, errConflict
		}
		req := PushRequest{Node: e.core.NodeID(), Ops: batch, Prefixes: e.core.Log.Prefixes(beforeBatch(batch))}
		err := e.post(ctx, p.URL+"/sync/push", req, &reply)
		if err == nil && (reply.Node != p.Node || reply.Node == e.core.NodeID() || reply.Vector[e.core.NodeID()] > e.core.Log.LastSeq(e.core.NodeID())) {
			return reply, errConflict
		}
		return reply, err
	}
	resp, err := send(ops)
	if g, ok := resp.Gaps[e.core.NodeID()]; err == nil && ok && g[1] >= g[0] {
		refill := e.core.Log.Range(e.core.NodeID(), g[0], g[1], maxOpsPerRound)
		if len(refill) > 0 {
			return send(refill)
		}
	}
	return resp, err
}

// OnLocalOp is the fanout hook invoked by core after a local mutation.
func (e *Engine) OnLocalOp(op model.Op) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ctx == nil || e.ctx.Err() != nil {
		return
	}
	for _, st := range e.peers {
		if st.peer.URL == "" || st.lastErr == errConflict.Error() {
			continue
		}
		if st.running {
			st.dirty = true
		} else if st.checked {
			e.enqueueLocked(st, &op)
		}
	}
	e.dispatchLocked()
}

// Publish only a change of contact state. No error details or network
// credentials belong in local events.
func (e *Engine) recordLocked(st *peerState, err error) {
	previous, first := st.lastErr, st.lastOK.IsZero()
	st.verified = time.Time{}
	// An older, concurrent success cannot clear an observed fork.
	switch {
	case st.lastErr == errConflict.Error():
	case errors.Is(err, group.ErrPaused):
		st.verified = time.Now()
		st.checked = false
		st.lastErr = ""
	case errors.Is(err, errConflict):
		st.lastErr = errConflict.Error()
	case err != nil:
		st.lastErr = "peer_unavailable"
	default:
		st.lastOK = time.Now()
		st.lastErr = ""
	}
	// Back off only unavailable peers. A successful inbound request or
	// roster-only contact also proves the peer is reachable again.
	if st.lastErr == "peer_unavailable" {
		if st.backoff == 0 {
			st.backoff = min(e.interval, maxRetryDelay)
		} else {
			st.backoff = min(2*st.backoff, maxRetryDelay)
		}
		st.nextTry = time.Now().Add(st.backoff)
	} else {
		st.backoff = 0
		st.nextTry = time.Time{}
	}
	if previous != st.lastErr || first != st.lastOK.IsZero() {
		e.core.Hub.Publish(events.Event{Type: "sync", Data: []byte("{}")})
	}
}

func (e *Engine) blocked(p netx.Peer) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.peers[peerID(p)]
	return st != nil && st.lastErr == errConflict.Error()
}

// Check against what we have actually written, never against a stale
// request vector. Own operations can return through an intermediary.
func (e *Engine) diverged(vc model.VectorClock, prefixes map[string]string) bool {
	self := e.core.NodeID()
	if vc[self] > e.core.Log.LastSeq(self) {
		return true
	}
	for node, local := range e.core.Log.Prefixes(vc) {
		if remote, ok := prefixes[node]; ok && remote != local {
			return true
		}
	}
	return false
}

func (e *Engine) merge(ctx context.Context, p netx.Peer, ops []model.Op) (core.ReceiveResult, bool) {
	// A pull and a push may arrive together. Record a conflicting batch
	// before the next one checks this peer, without holding the status
	// lock during disk writes.
	e.receiveMu.Lock()
	defer e.receiveMu.Unlock()
	if e.blocked(p) {
		return core.ReceiveResult{Conflict: true}, true
	}
	var res core.ReceiveResult
	apply := func() { res = e.core.ReceiveOps(ops) }
	if e.managed == nil {
		apply()
	} else if !e.managed.SyncGroup().CommitTransfer(ctx, apply) {
		return res, false
	}
	if res.Conflict {
		e.contact(p, errConflict)
	}
	return res, true
}

// Persist the observed fork before reporting it. Do not hold the engine
// mutex while the group store validates and replaces its local record.
func (e *Engine) rememberConflict(p netx.Peer, err error) {
	if e.managed != nil && errors.Is(err, errConflict) && !e.blocked(p) {
		if e.managed.SyncGroup().NoteConflict(p.MemberID) != nil {
			e.logf("could not save source conflict")
		}
	}
}

func (e *Engine) contact(p netx.Peer, err error) {
	if p.MemberID == "" {
		return
	}
	e.rememberConflict(p, err)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.recordLocked(e.stateLocked(p), err)
}

func (e *Engine) Status() Status {
	var g group.Status
	if e.managed != nil {
		g = e.managed.SyncGroup().Status()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	st := Status{PausedAll: g.PausedAll, Node: e.core.NodeID(), Interval: e.interval.String()}
	failed, connected := e.discoveryFailed, false
	for _, ps := range e.peers {
		current, paused, held := e.managed == nil, false, g.SuccessionConflict
		for _, m := range g.Members {
			if m.ID == ps.peer.MemberID {
				current, paused = true, m.Paused
				held = held || m.SuccessionPending
				break
			}
		}
		if !current {
			continue
		}
		failed = failed || ps.lastErr == "peer_unavailable"
		online := !held && !paused && !g.PausedAll && ps.lastErr == "" && !ps.lastOK.IsZero() && time.Since(ps.lastOK) < 3*e.interval
		connected = connected || online || ps.lastErr == errConflict.Error() || time.Since(ps.verified) < 3*e.interval
		last := ""
		if !ps.lastOK.IsZero() {
			last = ps.lastOK.Format(time.RFC3339)
		}
		st.Peers = append(st.Peers, PeerStatus{
			Paused: paused, MemberID: ps.peer.MemberID, Node: ps.peer.Node, Hostname: ps.peer.Node,
			Online:  online,
			LastOK:  last,
			LastErr: ps.lastErr,
			RTTMS:   ps.rtt.Milliseconds(),
			RTTUS:   ps.rtt.Microseconds(),
		})
	}
	st.MembershipUnconfirmed = g.CanLeave() && g.State == group.Active && failed && !connected
	sort.Slice(st.Peers, func(i, j int) bool { return st.Peers[i].Hostname < st.Peers[j].Hostname })
	return st
}

// StatusView satisfies the api.Syncer interface without leaking the concrete
// Status type into the API package.
func (e *Engine) StatusView() any { return e.Status() }

func (e *Engine) post(ctx context.Context, url string, body any, out any) error {
	e.mu.Lock()
	hc := e.httpc
	e.mu.Unlock()
	if hc == nil || ctx == nil {
		return fmt.Errorf("sync engine not started")
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return errConflict
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("sync response status %d", resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
