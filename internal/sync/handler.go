package sync

import (
	"encoding/json"
	"net/http"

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
	ops, truncated := e.core.Log.OpsSince(req.Vector, maxOpsPerRound)
	vc := e.core.Vector()
	e.contact(p, nil)
	writeBody(w, PullResponse{
		Node: e.core.NodeID(), Vector: vc, Prefixes: e.core.Log.Prefixes(vc),
		Ops: ops, Truncated: truncated,
	})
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
	res, ok := e.merge(r.Context(), p, req.Ops)
	if !ok {
		w.WriteHeader(http.StatusForbidden)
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
	ops := e.core.Log.Range(req.Node, req.From, req.To, maxOpsPerRound)
	e.contact(p, nil)
	writeBody(w, RangeResponse{
		Node:   e.core.NodeID(),
		Vector: e.core.Vector(),
		Ops:    ops,
	})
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
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(v); err != nil {
		http.Error(w, "bad json: "+err.Error(), http.StatusBadRequest)
		return false
	}
	// A pause may have interrupted an in-flight request body.
	return r.Context().Err() == nil
}

func writeBody(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
