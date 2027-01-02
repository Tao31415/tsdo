package sync

import (
	"encoding/json"
	"io"
	"net/http"
	"tsdo/internal/opstore"

	"tsdo/internal/netx"
)

func (e *Engine) HandlePull(w http.ResponseWriter, r *http.Request) {
	var req PullRequest
	if !decodeBody(w, r, &req) {
		return
	}
	p := netx.RequestPeer(r)
	if !e.allow(w, p, req.Node) || !e.checkHistory(w, p, e.diverged(req.Vector, req.Prefixes)) {
		return
	}
	if !e.readable(w, r) {
		return
	}
	ops, truncated, vc := e.core.Log.BatchSince(req.Vector, maxOpsPerRound)
	reply := PullResponse{
		Node: e.core.NodeID(), Vector: vc, Prefixes: e.core.Log.Prefixes(vc),
		Ops: ops, Truncated: truncated,
	}
	if fitPull(&reply) != nil {
		tooLarge(w)
		return
	}
	if !e.readable(w, r) {
		return
	}
	e.contact(p, nil)
	writeBody(w, reply)
}

func (e *Engine) HandlePush(w http.ResponseWriter, r *http.Request) {
	var req PushRequest
	if !decodeBody(w, r, &req) {
		return
	}
	p := netx.RequestPeer(r)
	if !e.allow(w, p, req.Node) || !e.checkHistory(w, p, e.diverged(beforeBatch(req.Ops), req.Prefixes)) {
		return
	}
	if len(req.Ops) > maxOpsPerRound {
		tooLarge(w)
		return
	}
	res, ok := e.merge(r.Context(), p, req.Ops)
	if !ok {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if res.Protected {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if res.Conflict {
		http.Error(w, errConflict.Error(), http.StatusConflict)
		return
	}
	e.contact(p, nil)
	writeBody(w, PushResponse{
		Node:    e.core.NodeID(),
		Vector:  e.core.Vector(),
		Applied: res.Applied,
		Gaps:    res.Gaps,
	})
}

func (e *Engine) HandleRange(w http.ResponseWriter, r *http.Request) {
	var req RangeRequest
	if !decodeBody(w, r, &req) {
		return
	}
	p := netx.RequestPeer(r)
	if !e.checkHistory(w, p, e.blocked(p)) {
		return
	}
	if !opstore.ValidNode(req.Node) || req.From == 0 || req.To < req.From {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !e.readable(w, r) {
		return
	}
	ops := e.core.Log.Range(req.Node, req.From, req.To, maxOpsPerRound)
	reply := RangeResponse{
		Node:   e.core.NodeID(),
		Vector: e.core.Vector(),
		Ops:    ops,
	}
	if fitRange(&reply) != nil {
		tooLarge(w)
		return
	}
	if !e.readable(w, r) {
		return
	}
	e.contact(p, nil)
	writeBody(w, reply)
}

// Only the authenticated direct sender must match. Operation origins and
// the source selected by a range request may legitimately be third parties.
func (e *Engine) allow(w http.ResponseWriter, peer netx.Peer, node string) bool {
	if peer.Node != "" && node != peer.Node {
		w.WriteHeader(http.StatusForbidden)
		return false
	}
	return e.checkHistory(w, peer, node == e.core.NodeID() || e.blocked(peer))
}

func (e *Engine) checkHistory(w http.ResponseWriter, p netx.Peer, conflict bool) bool {
	if !conflict {
		return true
	}
	e.contact(p, errConflict)
	http.Error(w, errConflict.Error(), http.StatusConflict)
	return false
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	defer r.Body.Close()
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMessageBytes))
	if err != nil || json.Unmarshal(raw, v) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return r.Context().Err() == nil
}

func (e *Engine) readable(w http.ResponseWriter, r *http.Request) bool {
	if r.Context().Err() != nil || e.core.CheckScope() != nil || e.core.Log.Protected() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return false
	}
	return true
}

func tooLarge(w http.ResponseWriter) {
	http.Error(w, "sync_batch_too_large", http.StatusRequestEntityTooLarge)
}

func writeBody(w http.ResponseWriter, v any) {
	data, err := json.Marshal(v)
	if err != nil || len(data) > maxMessageBytes {
		tooLarge(w)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}
