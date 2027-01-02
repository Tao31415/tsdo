package api

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"tsdo/internal/clock"
	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/model"
)

func (a *API) submissionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /submissions/context", func(w http.ResponseWriter, r *http.Request) {
		if err := a.core.CheckScope(); err != nil {
			http.Error(w, "write_unverified", 503)
			return
		}
		writeJSON(w, 200, a.core.Scope())
	})
	mux.HandleFunc("POST /submissions", a.accept)
	mux.HandleFunc("GET /submissions/history", a.history)
	mux.HandleFunc("GET /submissions/{id}", a.submission)
	mux.HandleFunc("POST /submissions/{id}/retry", a.action)
	mux.HandleFunc("POST /submissions/{id}/end", a.action)
	mux.HandleFunc("GET /deleted/todos", a.deleted)
}

func (a *API) submission(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	q, err := url.ParseQuery(r.URL.RawQuery)
	gen := q.Get("generation")
	if !validSubmission(id) || r.URL.ForceQuery || err != nil || r.URL.RawQuery != "" && (len(q) != 1 || len(q["generation"]) != 1 || !control.IsHex(gen, 32)) {
		http.Error(w, "submission_request", 400)
		return
	}
	p, err := a.core.LookupSubmission(id, gen)
	if errors.Is(err, core.ErrGeneration) || errors.Is(err, core.ErrUnknownResult) {
		http.Error(w, err.Error(), 409)
		return
	}
	if errors.Is(err, control.ErrNotFound) {
		http.Error(w, "submission_not_found", 404)
		return
	}
	if err != nil {
		http.Error(w, "write_unverified", 503)
		return
	}
	writeJSON(w, 200, p)
}

type envelope struct {
	ID         string           `json:"id"`
	Replica    string           `json:"replica"`
	Generation string           `json:"generation"`
	Digest     string           `json:"digest"`
	Version    *control.Version `json:"version"`
	PlanDigest string           `json:"plan_digest"`
	Confirm    bool             `json:"confirm"`
	Kind       model.OpKind     `json:"kind"`
	Target     string           `json:"target"`
	Fields     jsontext.Value   `json:"fields"`
}

func readEnvelope(r *http.Request) (envelope, error) {
	var v envelope
	raw, err := readLocalBody(r)
	if err != nil {
		return v, err
	}
	if r.URL.RawQuery != "" || len(r.Header.Values("If-Match")) > 0 || len(r.Header.Values(submissionHeader)) > 0 ||
		jsonv2.Unmarshal(raw, &v, jsonv2.RejectUnknownMembers(true)) != nil || !v.Confirm || !control.IsHex(v.Digest, 64) || v.Replica == "" || v.Generation == "" {
		return envelope{}, errInvalidRequest
	}
	return v, nil
}

func badSubmissionRequest(w http.ResponseWriter, err error) {
	if err == errRequestSize || err == errBusinessSize {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Error(w, "submission_request", http.StatusBadRequest)
}

func (v envelope) submission() core.Submission {
	return core.Submission{Scope: control.Scope{Replica: v.Replica, Generation: v.Generation}, ID: v.ID, Digest: v.Digest, PlanDigest: v.PlanDigest}
}

func (v envelope) mutation() (core.Mutation, error) {
	switch v.Kind {
	case model.KindTodoCreate, model.KindListCreate:
		if v.Target != "" {
			return core.Mutation{}, errInvalidRequest
		}
	case model.KindTodoUpdate, model.KindTodoDelete, model.KindTodoRestore, model.KindListUpdate, model.KindListDelete:
		if v.Target == "" || strings.TrimSpace(v.Target) != v.Target || strings.ContainsAny(v.Target, "/\x00\r\n") {
			return core.Mutation{}, errInvalidRequest
		}
	default:
		return core.Mutation{}, errInvalidRequest
	}
	if v.Fields.Kind() != '{' {
		return core.Mutation{}, errInvalidRequest
	}
	r := &http.Request{Body: io.NopCloser(bytes.NewReader(v.Fields))}
	r.SetPathValue("id", v.Target)
	return readRequest(r, v.Kind)
}

// The envelope is the actual write. There is deliberately no registration
// endpoint that could acknowledge an unexecuted preliminary request.
func (a *API) accept(w http.ResponseWriter, r *http.Request) {
	v, err := readEnvelope(r)
	if err != nil || !validSubmission(v.ID) || v.Version != nil || v.PlanDigest != "" || !a.noUndoHeaders(r) {
		badSubmissionRequest(w, err)
		return
	}
	m, err := v.mutation()
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	s := v.submission()
	s.Mutation = m
	a.execute(w, s)
}

func (a *API) noUndoHeaders(r *http.Request) bool {
	return len(r.Header.Values("X-Tsdo-Delete-ID"))+len(r.Header.Values("X-Tsdo-Undo")) == 0
}

func (a *API) action(w http.ResponseWriter, r *http.Request) {
	v, err := readEnvelope(r)
	id := r.PathValue("id")
	if err != nil || !validSubmission(id) || v.ID != "" || v.Version == nil || v.Kind != "" || v.Target != "" || !a.noUndoHeaders(r) {
		badSubmissionRequest(w, err)
		return
	}
	s := v.submission()
	s.ID = id
	s.Version = *v.Version
	if s.Scope != a.core.Scope() {
		http.Error(w, "submission_changed", 409)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/end") {
		if v.Fields != nil {
			http.Error(w, "submission_request", 400)
			return
		}
		record, err := a.core.EndSubmission(s)
		if err != nil {
			a.submissionError(w, err)
			return
		}
		resultHeaders(w, record)
		writeJSON(w, 200, record)
		return
	}
	p, err := a.core.Progress(id)
	if err != nil || p.Running || p.Version != s.Version || p.Digest != s.Digest || p.PlanDigest != s.PlanDigest || p.Plan.NoPlan || p.Plan.Version != 1 || p.Plan.Normalization != 1 || p.Terminal() {
		http.Error(w, "submission_changed", 409)
		return
	}
	v.Kind = model.OpKind(p.Plan.Kind)
	v.Target = p.Plan.Target
	m, err := v.mutation()
	if err != nil {
		badSubmissionRequest(w, err)
		return
	}
	m.DeleteID = p.Plan.Conditions["submission_id"]
	s.Retry = true
	s.Mutation = m
	a.execute(w, s)
}

func (a *API) execute(w http.ResponseWriter, s core.Submission) {
	m := s.Mutation
	digest, err := control.RequestDigest(m.Kind, m.OriginalTarget, m.DeleteID, m.Input)
	if err != nil || s.Digest != "" && digest != s.Digest {
		http.Error(w, "submission_digest", 409)
		return
	}
	s.Digest = digest
	record, res, err := a.core.Submit(s)
	if record.ID != "" {
		resultHeaders(w, record)
	}
	if err != nil {
		a.submissionError(w, err)
		return
	}
	code := http.StatusOK
	if !s.Retry && (m.Kind == model.KindTodoCreate || m.Kind == model.KindListCreate) {
		code = http.StatusCreated
	}
	out := map[string]any{"submission": record}
	z, ok := record.LastSuccess()
	if m.Kind == model.KindTodoDelete || m.Kind == model.KindListDelete {
		out["ok"], out["entity_version"], out["delete_operation"], out["list_version"] = true, z.EntityVersion, z.Operation, z.ListVersion
		if m.Kind == model.KindTodoDelete && res.Entity.EntityVersion == z.EntityVersion && res.Entity.ListVersion == z.ListVersion {
			out["submission_id"] = record.ID
			out["replica"] = a.replicaRef()
			out["undo"] = a.undoProof(m.Target, record.ID, z.Operation, z.EntityVersion, z.ListVersion)
		}
	} else if !ok || res.Entity.EntityVersion == z.EntityVersion {
		out[res.Entity.Kind] = res.Entity
	} else {
		out["current_changed"] = true
	}
	writeJSON(w, code, out)
}
func versionText(v control.Version) string { b, _ := json.Marshal(v); return string(b[1 : len(b)-1]) }

func (a *API) submissionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, control.ErrConflict):
		http.Error(w, "submission_conflict", 409)
	case errors.Is(err, core.ErrProgress):
		http.Error(w, "submission_changed", 409)
	case errors.Is(err, control.ErrInvalid):
		http.Error(w, "submission_request", 400)
	case errors.Is(err, core.ErrTargetChanged), errors.Is(err, core.ErrListAmbiguous):
		http.Error(w, "target_changed", 409)
	case errors.Is(err, core.ErrListVersionRequired):
		http.Error(w, err.Error(), 428)
	case errors.Is(err, clock.ErrCounterExhausted):
		http.Error(w, "clock_exhausted", 503)
	case errors.Is(err, clock.ErrClockSkew):
		_, lead := a.core.Clock.BusinessReady(time.Now())
		if lead > 5*time.Minute {
			http.Error(w, fmt.Sprintf("clock_skew %d", lead.Milliseconds()), 503)
		} else {
			http.Error(w, "clock_skew", 503)
		}
	default:
		http.Error(w, "write_unverified", 503)
	}
}

func (a *API) boundMutation(w http.ResponseWriter, r *http.Request, m core.Mutation) {
	m.DeleteID = r.Header.Get("X-Tsdo-Delete-ID")
	scope := a.core.Scope()
	for _, k := range []string{"X-Tsdo-Replica", "X-Tsdo-Generation", "X-Tsdo-Digest"} {
		if len(r.Header.Values(k)) > 1 {
			http.Error(w, "submission_request", 400)
			return
		}
	}
	if len(a.core.Gaps()) > 0 || r.Header.Get("X-Tsdo-Replica") != "" || r.Header.Get("X-Tsdo-Generation") != "" || r.Header.Get("X-Tsdo-Digest") != "" {
		if r.Header.Get("X-Tsdo-Replica") != scope.Replica || r.Header.Get("X-Tsdo-Generation") != scope.Generation || !control.IsHex(r.Header.Get("X-Tsdo-Digest"), 64) {
			http.Error(w, "submission_changed", 409)
			return
		}
	}
	a.execute(w, core.Submission{ID: r.Header.Get(submissionHeader), Scope: scope, Digest: r.Header.Get("X-Tsdo-Digest"), Mutation: m})
}

func resultHeaders(w http.ResponseWriter, record control.Record) {
	w.Header().Set("X-Tsdo-Submission-ID", record.ID)
	// Small proof of which action result was observed, including errors.
	w.Header().Set("X-Tsdo-Result", record.State)
	w.Header().Set("X-Tsdo-Digest", record.Digest)
	w.Header().Set("X-Tsdo-Version", versionText(record.Version))
	w.Header().Set("X-Tsdo-Completed", versionText(control.Version(record.Completed())))
}
