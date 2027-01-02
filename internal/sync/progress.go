package sync

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sort"
	"time"

	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/events"
	"tsdo/internal/model"
	"tsdo/internal/netx"
	"tsdo/internal/opstore"
)

var errPage = errors.New("unverified sync page")

// Keep only a small sample of current ranges, never the body or a growing
// list of repeated warnings. The vectors remain the only source of progress.
const maxDelays = 16

type cycleProgress struct {
	delays               []model.SyncDelay
	afterPull, afterPush string
}

func (c *cycleProgress) delay(direction, node string, from, to uint64, reason string) {
	if len(c.delays) < maxDelays {
		c.delays = append(c.delays, model.SyncDelay{Direction: direction, Source: node, From: from, To: to, Reason: reason})
	}
}

func (e *Engine) updateProgress(p netx.Peer, progress cycleProgress) {
	e.mu.Lock()
	st := e.stateLocked(p)
	changed := !slices.Equal(st.progress.delays, progress.delays)
	st.progress = progress
	e.mu.Unlock()
	if changed {
		e.core.Hub.Publish(events.Event{Type: "sync", Data: []byte("{}")})
	}
}

func (e *Engine) readyForPage(ctx context.Context, p netx.Peer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.blocked(p) {
		return errConflict
	}
	return e.core.CheckScope()
}

// Round-robin from the last selected source, including across cycles that
// used their entire request budget. Never advance a vector to skip a source.
func nextSource(want, have model.VectorClock, blocked map[string]string, after string) string {
	var first, next string
	for node, seq := range want {
		if seq <= have[node] || blocked[node] != "" {
			continue
		}
		if first == "" || node < first {
			first = node
		}
		if node > after && (next == "" || node < next) {
			next = node
		}
	}
	if next != "" {
		return next
	}
	return first
}

func validVector(vc model.VectorClock) bool {
	for node := range vc {
		if !opstore.ValidNode(node) {
			return false
		}
	}
	return true
}

func (e *Engine) receivePage(ctx context.Context, p netx.Peer, ops []model.Op) (core.ReceiveResult, error) {
	if err := e.readyForPage(ctx, p); err != nil {
		return core.ReceiveResult{}, err
	}
	res, ok := e.merge(ctx, p, ops)
	if !ok {
		return res, context.Canceled
	}
	if res.Conflict {
		return res, errConflict
	}
	if res.Protected {
		return res, opstore.ErrProtected
	}
	return res, nil
}

func (e *Engine) normalPull(ctx context.Context, p netx.Peer, vc model.VectorClock) (PullResponse, error) {
	var pull PullResponse
	if err := e.readyForPage(ctx, p); err != nil {
		return pull, err
	}
	req := PullRequest{Node: e.core.NodeID(), Vector: vc, Prefixes: e.core.Log.Prefixes(vc)}
	start := time.Now()
	if err := e.post(ctx, p.URL+"/sync/pull", req, &pull); err != nil {
		return pull, err
	}
	if err := e.readyForPage(ctx, p); err != nil {
		return pull, err
	}
	if p.Node != pull.Node || pull.Node == e.core.NodeID() || e.diverged(pull.Vector, pull.Prefixes) {
		return pull, errConflict
	}
	if pull.Vector == nil || !validVector(pull.Vector) || len(pull.Ops) > maxOpsPerRound {
		return pull, errPage
	}
	for _, op := range pull.Ops {
		if op.Seq == 0 || op.Seq > pull.Vector[op.Node] {
			return pull, errPage
		}
	}
	e.mu.Lock()
	e.stateLocked(p).rtt = time.Since(start)
	e.mu.Unlock()
	return pull, nil
}

// The original normal pull verified the shared prefix in both directions.
// A range has no prefix field. Stay inside that advertised snapshot and
// verify its tip directly when reached. A partial range is rechecked with
// an ordinary vector exchange before reverse transfer.
func (e *Engine) pullRange(ctx context.Context, p netx.Peer, base PullResponse, node string, from uint64) (core.ReceiveResult, error) {
	var empty core.ReceiveResult
	tip := base.Vector[node]
	proof := base.Prefixes[node]
	if !control.IsHex(proof, 64) || from == 0 || from > tip || node == e.core.NodeID() {
		return empty, errPage
	}
	if err := e.readyForPage(ctx, p); err != nil {
		return empty, err
	}
	if e.diverged(base.Vector, base.Prefixes) {
		return empty, errConflict
	}
	req := RangeRequest{Node: node, From: from, To: from + min(tip-from, maxOpsPerRound-1)}
	var reply RangeResponse
	if err := e.post(ctx, p.URL+"/sync/range", req, &reply); err != nil {
		return empty, err
	}
	if err := e.readyForPage(ctx, p); err != nil {
		return empty, err
	}
	if reply.Node != p.Node || reply.Node == e.core.NodeID() || e.diverged(reply.Vector, nil) {
		return empty, errConflict
	}
	if !validVector(reply.Vector) || reply.Vector[node] < tip || len(reply.Ops) == 0 || uint64(len(reply.Ops)) > req.To-from+1 {
		return empty, errPage
	}
	for i, op := range reply.Ops {
		if op.Node != node || op.Seq != from+uint64(i) || op.HLC.Node != "" && op.HLC.Node != node {
			return empty, errPage
		}
	}
	if reply.Ops[len(reply.Ops)-1].Seq == tip && !e.core.Log.CheckExtension(node, from-1, reply.Ops, proof) {
		return empty, errConflict
	}
	return e.receivePage(ctx, p, reply.Ops)
}

func (e *Engine) syncPeerAddr(ctx context.Context, p netx.Peer) error {
	e.mu.Lock()
	prev := e.stateLocked(p).progress
	e.mu.Unlock()
	progress := cycleProgress{afterPull: prev.afterPull, afterPush: prev.afterPush}
	blocked := make(map[string]string)
	var base PullResponse
	reads := 0
	for reads < maxRounds {
		vc := e.core.Vector()
		pull, err := e.normalPull(ctx, p, vc)
		reads++
		if errors.Is(err, errTooLarge) || errors.Is(err, errLocalSize) {
			progress.delay("pull", "", 0, 0, "metadata")
			e.updateProgress(p, progress)
			if errors.Is(err, errLocalSize) {
				return err
			}
			return nil
		}
		if err != nil {
			return err
		}
		base = pull
		res, err := e.receivePage(ctx, p, pull.Ops)
		if err != nil {
			return err
		}
		for node := range res.Deferred {
			blocked[node] = "clock_skew"
		}
		if len(blocked) > 0 || !pull.Truncated || len(pull.Ops) == 0 {
			break
		}
		if maps.Equal(vc, e.core.Vector()) {
			return errPage
		}
	}
	// Reserve a normal pull to independently verify prefixes after ranges.
	// An empty truncated response is a byte-blocked page, never completion.
	usedRange := false
	if len(blocked) > 0 || base.Truncated && len(base.Ops) == 0 {
		for reads+1 < maxRounds {
			local := e.core.Vector()
			node := nextSource(base.Vector, local, blocked, progress.afterPull)
			if node == "" {
				break
			}
			progress.afterPull = node
			reads++
			res, err := e.pullRange(ctx, p, base, node, local[node]+1)
			if errors.Is(err, errTooLarge) {
				blocked[node] = "size"
				continue
			}
			if err != nil {
				return err
			}
			usedRange = true
			if res.Deferred[node] != 0 {
				blocked[node] = "clock_skew"
			} else if e.core.Vector()[node] <= local[node] {
				return errPage
			}
		}
	}
	if usedRange {
		vc := e.core.Vector()
		check, err := e.normalPull(ctx, p, vc)
		if err != nil {
			return err
		}
		for node, seq := range base.Vector {
			if check.Vector[node] < seq || check.Vector[node] == seq && check.Prefixes[node] != base.Prefixes[node] {
				return errConflict
			}
		}
		// A regular pull may carry a conflicting copy of a deferred position.
		res, err := e.receivePage(ctx, p, check.Ops)
		if err != nil {
			return err
		}
		for node := range res.Deferred {
			blocked[node] = "clock_skew"
		}
		base = check
	}
	if e.diverged(base.Vector, base.Prefixes) {
		return errConflict
	}
	progress.remaining("pull", base.Vector, e.core.Vector(), blocked)
	if err := e.pushMissing(ctx, p, base.Vector, &progress); err != nil {
		return err
	}
	e.updateProgress(p, progress)
	return nil
}

func (c *cycleProgress) remaining(direction string, want, have model.VectorClock, blocked map[string]string) {
	nodes := slices.Sorted(maps.Keys(want))
	// Prioritize specific known causes when the sample is full.
	sort.SliceStable(nodes, func(i, j int) bool { return blocked[nodes[i]] != "" && blocked[nodes[j]] == "" })
	for _, node := range nodes {
		if have[node] >= want[node] {
			continue
		}
		reason := blocked[node]
		if reason == "" {
			reason = "pending"
		}
		c.delay(direction, node, have[node]+1, want[node], reason)
	}
}

func (e *Engine) pushMissing(ctx context.Context, p netx.Peer, remote model.VectorClock, progress *cycleProgress) error {
	blocked := map[string]string{}
	for range maxRounds {
		if err := e.readyForPage(ctx, p); err != nil {
			return err
		}
		var ops []model.Op
		if len(blocked) == 0 {
			ops, _ = e.core.Log.OpsSince(remote, maxOpsPerRound)
		} else {
			local := e.core.Vector()
			node := nextSource(local, remote, blocked, progress.afterPush)
			if node == "" {
				break
			}
			progress.afterPush = node
			ops = e.core.Log.Range(node, remote[node]+1, local[node], maxOpsPerRound)
		}
		if len(ops) == 0 {
			break
		}
		req, err := e.pushBatch(ops)
		if errors.Is(err, errTooLarge) {
			blocked[ops[0].Node] = "size"
			continue
		}
		if err != nil {
			return err
		}
		reply, err := e.sendPush(ctx, p, req)
		if errors.Is(err, errTooLarge) {
			// The request fit here. No reliable evidence distinguishes
			// an oversized response vector from a stricter remote limit.
			progress.delay("push", "", 0, 0, "remote_size")
			return nil
		}
		if err != nil {
			return err
		}
		for node, seq := range remote {
			if reply.Vector[node] < seq {
				return errPage
			}
		}
		// A reachable peer may decline a suffix. Its vector, never the sent
		// sequence or an inferred clock reason, bounds the next request.
		for _, op := range req.Ops {
			if reply.Vector[op.Node] < op.Seq {
				blocked[op.Node] = "pending"
			}
		}
		remote = reply.Vector
	}
	progress.remaining("push", e.core.Vector(), remote, blocked)
	return nil
}
