package control

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"slices"
	"strings"

	"tsdo/internal/model"
)

type Scope struct {
	Replica    string `json:"replica"`
	Generation string `json:"generation"`
}

func Sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func Fingerprint(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return Sum(b)
}

// RequestDigest uses the supplied fields after normalization and before
// creation IDs, timestamps or defaults are added. The tuple order is shared
// with Web. A supplied empty string is distinct from an absent field.
func RequestDigest(kind model.OpKind, target, deletion string, fields map[string]any) (string, error) {
	b, err := jsonv2.Marshal([]any{string(kind), target, deletion, fields}, jsonv2.Deterministic(true))
	if err != nil {
		return "", ErrInvalid
	}
	return Sum(b), nil
}

type Proof struct {
	Operation, Digest, Receipt, Kind, Target string
}

// Verify compares the ordered, independently scanned local business rows to
// the journal. A missing side or a receipt from a copied replica is unsafe.
func (s *Store) Verify(scope Scope, proofs []Proof) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.current() || s.scope != (Scope{}) && s.scope != scope || !slices.Equal(s.receipts, proofs) {
		s.failed = true
		return ErrProtected
	}
	return nil
}

// Decision is one server result, not a client attempt. The first decision
// carries the complete plan in the intent, including an accepted refusal
// by the clock. Later decisions must refer to exactly that same plan.
type Decision struct {
	Request    Request     `json:"request"`
	Base       Version     `json:"base"`
	PlanDigest string      `json:"plan_digest,omitempty"`
	Result     *StepResult `json:"result,omitempty"`
	End        *EndIntent  `json:"end,omitempty"`
	Rejected   string      `json:"rejected,omitempty"`
}

// WriteReceipt appends the supplied evidence to the business row, then
// calls finish while that row is still invisible to replication readers.
type WriteReceipt func(receipt []byte, finish func() error) error

func (s *Store) Decide(d Decision, write WriteReceipt) (Record, error) {
	if (d.Result != nil && d.Result.Operation != "") != (write != nil) {
		return Record{}, ErrInvalid
	}
	return s.commit(entry{ID: d.Request.ID, Decision: &d}, write)
}

func (r Record) Complete() bool {
	return r.State != StateUnknown && (r.complete() || r.State == StateUnchanged)
}
func (r Record) Completed() uint64 { return r.completed() }
func (r Record) Terminal() bool {
	return r.Complete() || r.State == StateRejected || r.State == StateEnded
}
func (r Record) Request() Request {
	return Request{ID: r.ID, Replica: r.Replica, Generation: r.Generation, Digest: r.Digest, Plan: r.Plan, CreatedAt: r.CreatedAt}
}
func (r Record) LastSuccess() (StepResult, bool) {
	for i := len(r.Results) - 1; i >= 0; i-- {
		if r.Results[i].Operation != "" {
			return r.Results[i], true
		}
	}
	return StepResult{}, false
}
func IsHex(s string, n int) bool {
	if len(s) != n || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// Validate the sequence independently of the checkpoint digest. In
// particular, an end before first acceptance and a refusal are exclusive.
func (s *Store) decide(e entry) (Record, bool, error) {
	d := e.Decision
	q := d.Request
	scope := Scope{Replica: q.Replica, Generation: q.Generation}
	bad := func() (Record, bool, error) { return Record{}, false, ErrInvalid }
	if q.ID != e.ID || !IsHex(q.ID, 32) || !IsHex(q.Digest, 64) || !IsHex(q.Replica, 64) || !IsHex(q.Generation, 32) || q.CreatedAt.IsZero() || s.scope != (Scope{}) && s.scope != scope {
		return bad()
	}
	old, found := s.records[e.ID]
	if found && (old.Terminal() || old.Plan.Kind == "" || !sameJSON(old.Request(), q)) || d.Base != old.Version {
		return Record{}, false, ErrConflict
	}
	if d.Rejected != "" {
		if found || d.Rejected != "target_changed" || d.Result != nil || d.End != nil || d.PlanDigest != "" {
			return bad()
		}
		r, err := begin(q, true)
		return r, true, err
	}
	r := old.clone()
	if !found {
		var err error
		r, err = begin(q, q.Plan.NoPlan)
		if err != nil || q.Plan.NoPlan && d.End == nil || !q.Plan.NoPlan && !validServerPlan(q.Plan) {
			return bad()
		}
	}
	if d.PlanDigest != r.PlanDigest || old.Version+1 == 0 {
		return bad()
	}
	r.Version = old.Version + 1
	if end := d.End; end != nil {
		if d.Result != nil || end.Reason != "user-ended" || end.At.IsZero() {
			return bad()
		}
		r.End = end
		r.State = StateEnded
		r.UpdatedAt = end.At
		return r.clone(), true, nil
	}
	z := d.Result
	if z == nil || z.At.IsZero() || z.Index != r.completed()+1 || z.Index > uint64(len(r.Plan.Steps)) || z.AttemptID != "" {
		return bad()
	}
	switch z.Outcome {
	case StateNotExecuted, StateUnchanged, StateNotFound:
		if z.Outcome == StateNotFound && z.Reason != "recovered_absent" {
			return bad()
		}
		if z.Outcome == StateNotExecuted && z.Reason != "clock_skew" && z.Reason != "clock_exhausted" ||
			z.Outcome == StateUnchanged && (found || z.Reason != "" || len(r.Plan.Steps) != 1) {
			return bad()
		}
		if *z != (StepResult{At: z.At, Index: z.Index, Outcome: z.Outcome, Reason: z.Reason}) {
			return bad()
		}
		r.State = z.Outcome
		r.Results = append(r.Results, *z)
		r.UpdatedAt = z.At
	case StateCompleted:
		if z.Reason != "" || !IsHex(z.OperationDigest, 64) || s.operations[z.Operation] || !validReceipt(r, *z) {
			return bad()
		}
		// A fresh, version-bound retry may follow a durable clock refusal.
		if r.State == StateNotExecuted || r.State == StateNotFound {
			r.State = StatePrepared
		}
		if r.step(*z) != nil {
			return bad()
		}
		if r.complete() {
			r.State = StateCompleted
		}
	default:
		return bad()
	}
	return r, true, nil
}

func validServerPlan(p Plan) bool {
	n := len(p.Steps)
	if n == 0 || n > 3 || p.Steps[n-1].Kind != p.Kind {
		return false
	}
	for k, v := range p.Fields {
		if !v {
			return false
		}
		switch k {
		case "title", "name", "notes", "priority", "due", "done", "new_list", "order":
		default:
			return false
		}
	}
	for k, v := range p.Conditions {
		switch k {
		case "list_id":
			if v == "" {
				continue
			}
		case "entity_version", "list_version", "assignment", "delete_operation", "submission_id", "selection":
		default:
			return false
		}
		if !validID(v) {
			return false
		}
	}
	for i, step := range p.Steps {
		if step.EntityID == "" || step.Target != step.EntityID {
			return false
		}
		if i < n-1 && !(i == 0 && step.Kind == string(model.KindListCreate) || i == n-2 && p.Kind == string(model.KindTodoRestore) && step.Kind == string(model.KindTodoUpdate) && step.Target == p.Target) {
			return false
		}
	}
	last := p.Steps[n-1]
	if p.Kind == string(model.KindTodoCreate) || p.Kind == string(model.KindListCreate) {
		return p.Target == ""
	}
	return p.Target == last.Target && last.Preconditions["entity_version"] == p.Conditions["entity_version"]
}

func validReceipt(r Record, z StepResult) bool {
	if !strings.HasPrefix(z.EntityVersion, "ev1-") {
		return false
	}
	step := r.Plan.Steps[z.Index-1]
	if step.Kind != z.Kind || step.EntityID != z.EntityID {
		return false
	}
	if z.Kind == string(model.KindListCreate) || z.Kind == string(model.KindListUpdate) || z.Kind == string(model.KindListDelete) {
		return z.ListID == z.EntityID && z.ListVersion == z.EntityVersion
	}
	if z.Kind == string(model.KindTodoDelete) && z.DeleteOperation != z.Operation {
		return false
	}
	if z.Kind == string(model.KindTodoRestore) && z.DeleteOperation != r.Plan.Conditions["delete_operation"] {
		return false
	}
	if step.ListID != "" {
		if step.ListID != z.ListID || z.ListVersion == "" {
			return false
		}
		if expected := step.Preconditions["list_version"]; expected != "" && z.ListVersion != expected {
			return false
		}
		if prior, ok := r.LastSuccess(); step.Selection == "create" && (!ok || prior.ListID != z.ListID || prior.ListVersion != z.ListVersion) {
			return false
		}
	}
	return true
}

// DecodeProof accepts only the exact canonical decision alongside its
// original operation. Verify also checks it against the journal sequence.
func DecodeProof(raw []byte, op model.Op) (Proof, error) {
	var e entry
	if jsonv2.Unmarshal(raw, &e, jsonv2.RejectUnknownMembers(true)) != nil || e.Decision == nil || e.Decision.Result == nil || Sum(raw) != Fingerprint(e) {
		return Proof{}, ErrProtected
	}
	z := e.Decision.Result
	if z.Operation != op.ID || z.OperationDigest != Fingerprint(op) || z.EntityID != op.Target || z.Kind != string(op.Kind) {
		return Proof{}, ErrProtected
	}
	return Proof{Operation: op.ID, Digest: z.OperationDigest, Receipt: Sum(raw), Kind: z.Kind, Target: op.Target}, nil
}
