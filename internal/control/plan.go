package control

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"tsdo/internal/model"
)

func validID(id string) bool {
	return id != "" && strings.TrimSpace(id) == id && utf8.ValidString(id) && !strings.ContainsAny(id, "\r\n\x00")
}

func validateRequest(req Request, rejected bool) error {
	if !validID(req.ID) || !validID(req.Replica) || !validID(req.Generation) || !validID(req.Digest) || req.CreatedAt.IsZero() {
		return ErrInvalid
	}
	p := req.Plan
	if rejected {
		if !sameJSON(p, Plan{NoPlan: true}) {
			return ErrInvalid
		}
		return nil
	}
	if p.NoPlan || p.Version != 1 || p.Normalization != 1 || len(p.Steps) == 0 {
		return ErrInvalid
	}
	for i, step := range p.Steps {
		if step.Index != uint64(i)+1 {
			return ErrInvalid
		}
		switch model.OpKind(step.Kind) {
		case model.KindListCreate, model.KindTodoCreate:
		case model.KindListDelete, model.KindListUpdate, model.KindTodoUpdate, model.KindTodoDelete, model.KindTodoRestore:
			if !validID(step.Target) || step.EntityID != "" && step.EntityID != step.Target || !validID(step.Preconditions["entity_version"]) {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
		if (step.EntityID != "" && !validID(step.EntityID)) || (step.ListID != "" && !validID(step.ListID)) || (step.Target != "" && !validID(step.Target)) {
			return ErrInvalid
		}
		switch step.Selection {
		case "", "create":
		case "id", "name", "default":
			if !validID(step.ListID) || !validID(step.Preconditions["list_version"]) {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
		for k := range step.Fields {
			switch k {
			case "name", "order", "title", "notes", "priority", "done", "list_id", "due":
			default:
				return ErrInvalid
			}
		}
		for k, v := range step.Preconditions {
			switch k {
			case "entity_version", "list_version", "delete_operation", "assignment", "candidate_digest", "submission_id":
				if !validID(v) {
					return ErrInvalid
				}
			default:
				return ErrInvalid
			}
		}
	}
	return nil
}

func (r Record) Clone() Record { return r.clone() }

func (r Record) clone() Record {
	r.Plan.Fields = maps.Clone(r.Plan.Fields)
	r.Plan.Conditions = maps.Clone(r.Plan.Conditions)
	r.Plan.Steps = slices.Clone(r.Plan.Steps)
	for i := range r.Plan.Steps {
		step := &r.Plan.Steps[i]
		step.Fields = maps.Clone(step.Fields)
		step.Preconditions = maps.Clone(step.Preconditions)
	}
	r.Attempts = slices.Clone(r.Attempts)
	r.Results = slices.Clone(r.Results)
	if r.End != nil {
		v := *r.End
		r.End = &v
	}
	if r.Clear != nil {
		v := *r.Clear
		r.Clear = &v
	}
	return r
}

func begin(req Request, rejected bool) (Record, error) {
	if err := validateRequest(req, rejected); err != nil {
		return Record{}, err
	}
	r := Record{ID: req.ID, Replica: req.Replica, Generation: req.Generation, Digest: req.Digest,
		Version: 1, State: StatePrepared, Plan: req.Plan, CreatedAt: req.CreatedAt, UpdatedAt: req.CreatedAt}
	if rejected {
		r.State = StateRejected
		r.Version = 0
		r.Plan = Plan{NoPlan: true}
		return r, nil
	}
	data, err := json.Marshal(r.Plan)
	if err != nil {
		return Record{}, ErrInvalid
	}
	sum := sha256.Sum256(data)
	r.PlanDigest = hex.EncodeToString(sum[:])
	return r.clone(), nil
}

func (r Record) completed() uint64 {
	var n uint64
	for _, s := range r.Results {
		if s.Outcome == "accepted" || s.Outcome == "completed" {
			n++
		}
	}
	return n
}

func (r Record) complete() bool {
	return !r.Plan.NoPlan && r.completed() == uint64(len(r.Plan.Steps))
}

func (r Record) lastExecution() string {
	for i := len(r.Attempts) - 1; i >= 0; i-- {
		if r.Attempts[i].Action != "end" {
			return r.Attempts[i].ID
		}
	}
	return ""
}

func (r *Record) mark(a Attempt) error {
	if !validID(a.ID) || a.At.IsZero() {
		return ErrInvalid
	}
	if r.End != nil || r.complete() || r.EndPending && a.Action != "end" {
		return ErrConflict
	}
	switch a.Action {
	case "", "send":
		if r.State != StatePrepared || a.BaseVersion != 0 && a.BaseVersion != r.Version {
			return ErrConflict
		}
	case "retry":
		if r.State != StateNotExecuted || a.BaseVersion != r.Version {
			return ErrConflict
		}
	case "resume":
		if r.State != StateAccepted || a.BaseVersion != r.Version {
			return ErrConflict
		}
	case "end":
		// This is an outstanding local end request, not proof of a server
		// result. An already in-flight attempt may still report progress.
		r.EndPending = true
	default:
		return ErrInvalid
	}
	if a.Action != "end" {
		r.State = StateMaybeSent
	}
	r.Attempts = append(r.Attempts, a)
	r.UpdatedAt = a.At
	return nil
}

func (r *Record) step(s StepResult) error {
	if s.At.IsZero() || s.Index == 0 || s.Index > uint64(len(r.Plan.Steps)) {
		return ErrInvalid
	}
	if r.End != nil || r.State == StateNotExecuted || s.Index != r.completed()+1 || s.AttemptID != r.lastExecution() {
		return ErrConflict
	}
	if r.State == StateUnknown && s.Outcome == "unknown" {
		return ErrConflict
	}
	plan := r.Plan.Steps[s.Index-1]
	switch s.Outcome {
	case "accepted", "completed":
		if s.Kind != plan.Kind || !validID(s.Operation) || !validID(s.EntityID) || !validID(s.EntityVersion) ||
			plan.Target != "" && plan.Target != s.EntityID || plan.EntityID != "" && plan.EntityID != s.EntityID ||
			plan.ListID != "" && plan.ListID != s.ListID {
			return ErrInvalid
		}
		r.State = StateAccepted
	case "unknown", "not_executed":
		if s.Operation != "" || s.EntityID != "" || s.EntityVersion != "" || s.ListID != "" || s.ListVersion != "" || s.DeleteOperation != "" || s.Kind != "" {
			return ErrInvalid
		}
		r.State = s.Outcome
	default:
		return ErrInvalid
	}
	r.Results = append(r.Results, s)
	if r.complete() {
		r.EndPending = false
	}
	r.UpdatedAt = s.At
	return nil
}
