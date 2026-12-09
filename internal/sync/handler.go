package sync

import (
	"encoding/json"
	"net/http"

	"tsdo/internal/model"
)

func (e *Engine) HandlePull(w http.ResponseWriter, r *http.Request) {
	var req PullRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Vector == nil {
		req.Vector = model.VectorClock{}
	}
	ops, truncated := e.core.Log.OpsSince(req.Vector, maxOpsPerRound)
	writeBody(w, PullResponse{
		Node:      e.core.NodeID(),
		Vector:    e.core.Log.Vector(),
		Ops:       ops,
		Truncated: truncated,
	})
}

func (e *Engine) HandlePush(w http.ResponseWriter, r *http.Request) {
	var req PushRequest
	if !decodeBody(w, r, &req) {
		return
	}
	res := e.core.ReceiveOps(req.Ops)
	writeBody(w, PushResponse{
		Node:    e.core.NodeID(),
		Vector:  e.core.Log.Vector(),
		Applied: res.Applied,
		Gaps:    res.Gaps,
	})
}

func (e *Engine) HandleRange(w http.ResponseWriter, r *http.Request) {
	var req RangeRequest
	if !decodeBody(w, r, &req) {
		return
	}
	ops := e.core.Log.Range(req.Node, req.From, req.To, maxOpsPerRound)
	writeBody(w, RangeResponse{
		Node:   e.core.NodeID(),
		Vector: e.core.Log.Vector(),
		Ops:    ops,
	})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(v); err != nil {
		http.Error(w, "bad json: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func writeBody(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
