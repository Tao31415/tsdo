package core

import (
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"time"

	"tsdo/internal/clock"
	"tsdo/internal/control"
	"tsdo/internal/model"
	"tsdo/internal/opstore"
	"tsdo/internal/persist"
	"tsdo/internal/store"
)

var ErrProgress = errors.New("submission_changed")

// SubmissionScope identifies the physical directory as well as the replica
// identity. Reopening on a new port or renaming in place preserves it.
// A copied state file, even with the same node ID, does not confer ownership.
func SubmissionScope(dir string, st State) (control.Scope, error) {
	g, err := loadGenerations(dir, st, false)
	return g.scope, err
}
func initialScope(dir string, st State) (control.Scope, error) {
	root, err := persist.Identity(dir)
	if err != nil {
		return control.Scope{}, control.ErrProtected
	}
	file, err := persist.Identity(filepath.Join(dir, "state.json"))
	if err != nil {
		return control.Scope{}, control.ErrProtected
	}
	replica := control.Fingerprint([]string{"replica-v1", root, st.NodeID, st.CreatedAt.UTC().Format(time.RFC3339Nano)})
	generation := control.Fingerprint([]string{"generation-v1", replica, file})[:32]
	if formatPresent(dir) {
		r, err := readFormat(dir)
		if err != nil || r.Phase != "active" {
			return control.Scope{}, ErrConversion
		}
		generation = r.Generation
	}
	return control.Scope{Replica: replica, Generation: generation}, nil
}

func VerifySubmissions(dir string, st State, j *control.Store, lg *opstore.Log) (control.Scope, error) {
	g, err := loadGenerations(dir, st, false)
	if err != nil {
		return control.Scope{}, err
	}
	home, e := filepath.Abs(g.home)
	if e != nil || j == nil || lg == nil || filepath.Dir(j.Path()) != home || g.sealed && !j.Initialized() || st.Format == 1 && !control.Absent(dir) {
		return g.scope, control.ErrProtected
	}
	proofs, _, err := g.proofs(dir, st, lg)
	if err != nil {
		return g.scope, err
	}
	return g.scope, j.Verify(g.scope, proofs)
}

// RetiredRecords is used by the stopped, independently checked uninstall
// path. Its rows must never be fed back to the current Store.
func RetiredRecords(dir string, st State) ([]control.Record, []control.Gap, error) {
	g, e := loadGenerations(dir, st, false)
	return g.archived, g.gaps, e
}

func (c *Core) Scope() control.Scope { return c.scope }

func (c *Core) verifyScopeLocked() (err error) {
	defer func() {
		if err != nil {
			c.stopReplication()
		}
	}()
	// Reading the latch must not subscribe a writer to the worker's channel.
	if c.offline.Err() != nil {
		return control.ErrProtected
	}
	if c.protection != "" {
		return control.ErrProtected
	}
	dir := filepath.Dir(c.Log.Dir())
	if MaintenanceBlocked(dir) {
		return ErrMaintenance
	}
	st, err := ReadState(filepath.Join(dir, "state.json"))
	now, check := SubmissionScope(dir, st)
	if err != nil || check != nil || now != c.scope || st.Format != 2 || st.NodeID != c.state.NodeID || !st.CreatedAt.Equal(c.state.CreatedAt) {
		c.Log.Protect()
		return control.ErrProtected
	}
	if err := c.Log.CheckFiles(); err != nil {
		return err
	}
	return c.Control.Check()
}

type Submission struct {
	Scope                  control.Scope
	ID, Digest, PlanDigest string
	Version                control.Version
	Retry                  bool
	Mutation               Mutation
}

type Progress struct {
	control.Record
	Running  bool `json:"running"`
	ReadOnly bool `json:"read_only,omitempty"`
}

func (c *Core) Progress(id string) (Progress, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.verifyScopeLocked(); err != nil {
		return Progress{}, err
	}
	r, err := c.Control.Lookup(id)
	if err != nil {
		return Progress{}, err
	}
	if r.Replica != c.scope.Replica || r.Generation != c.scope.Generation {
		return Progress{}, control.ErrNotFound
	}
	return Progress{Record: r, Running: c.executing[id]}, nil
}

func (c *Core) CheckScope() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.verifyScopeLocked()
}

func (c *Core) History() ([]Progress, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.verifyScopeLocked(); err != nil {
		return nil, err
	}
	rows, err := c.Control.Records()
	if err != nil {
		return nil, err
	}
	out := make([]Progress, 0, len(rows))
	for _, r := range rows {
		if r.Replica == c.scope.Replica && r.Generation == c.scope.Generation {
			out = append(out, Progress{Record: r, Running: c.executing[r.ID]})
		}
	}
	for _, r := range c.archived {
		out = append(out, Progress{Record: r.Clone(), ReadOnly: true})
	}
	return out, nil
}

func (c *Core) Gaps() []control.Gap { return append([]control.Gap(nil), c.gaps...) }

// An unqualified read must never silently choose between two generations.
// Execution paths deliberately continue to use current-only Progress.
func (c *Core) LookupSubmission(id, generation string) (Progress, error) {
	if generation == c.scope.Generation || generation == "" && len(c.gaps) == 0 {
		return c.Progress(id)
	}
	rows, err := c.History()
	if err != nil {
		return Progress{}, err
	}
	var out Progress
	for _, r := range rows {
		if r.ID == id && (generation == "" || generation == r.Generation) {
			if out.ID != "" {
				return Progress{}, ErrGeneration
			}
			out = r
		}
	}
	if out.ID != "" {
		return out, nil
	}
	for _, gap := range c.gaps {
		if generation == "" || generation == gap.Generation {
			return Progress{}, ErrUnknownResult
		}
	}
	return Progress{}, control.ErrNotFound
}

// Check the latch before releasing a writer after an interrupted decision.
func (c *Core) finishSubmission() {
	if c.Log.Protected() || c.Control == nil || c.Control.Check() != nil {
		c.stopReplication()
	}
	c.mu.Unlock()
}

func (c *Core) checkSubmission(s Submission) (control.Record, bool, error) {
	if err := c.verifyScopeLocked(); err != nil {
		return control.Record{}, false, err
	}
	if s.Scope != c.scope {
		return control.Record{}, false, ErrProgress
	}
	if !control.IsHex(s.ID, 32) || !control.IsHex(s.Digest, 64) {
		return control.Record{}, false, control.ErrInvalid
	}
	r, err := c.Control.Lookup(s.ID)
	if errors.Is(err, control.ErrNotFound) {
		return control.Record{}, false, nil
	}
	if err != nil {
		return control.Record{}, false, err
	}
	if r.Digest != s.Digest || r.Replica != s.Scope.Replica || r.Generation != s.Scope.Generation {
		return control.Record{}, false, control.ErrConflict
	}
	return r, true, nil
}

func (s Submission) request(p control.Plan) control.Request {
	return control.Request{ID: s.ID, Replica: s.Scope.Replica, Generation: s.Scope.Generation, Digest: s.Digest, Plan: p, CreatedAt: time.Now().UTC()}
}

// End is independent of the retry version. It also works when the client
// saved a binding but the original send has not reached this replica yet.
func (c *Core) EndSubmission(s Submission) (control.Record, error) {
	c.mu.Lock()
	defer c.finishSubmission()
	r, found, err := c.checkSubmission(s)
	if err != nil {
		return control.Record{}, err
	}
	d := control.Decision{End: &control.EndIntent{At: time.Now().UTC(), Reason: "user-ended"}}
	if found {
		if r.Terminal() {
			return r, nil
		}
		if s.Version > r.Version || s.PlanDigest != "" && s.PlanDigest != r.PlanDigest {
			return control.Record{}, ErrProgress
		}
		d.Request = r.Request()
		d.Base = r.Version
		d.PlanDigest = r.PlanDigest
	} else {
		if s.Version != 0 || s.PlanDigest != "" {
			return control.Record{}, ErrProgress
		}
		d.Request = s.request(control.Plan{NoPlan: true})
	}
	return c.Control.Decide(d, nil)
}

// Submit holds the mutation guard for one complete step. Notifications
// run outside it, allowing a concurrent end or a remote change to win
// before the next step. No execution lease survives a process restart.
func (c *Core) Submit(s Submission) (control.Record, MutationResult, error) {
	c.mu.Lock()
	defer c.finishSubmission()
	r, found, err := c.checkSubmission(s)
	if err != nil {
		return control.Record{}, MutationResult{}, err
	}
	m := s.Mutation
	if found && !s.Retry {
		return c.replaySubmission(r, m)
	}
	if c.executing[s.ID] {
		return r, MutationResult{}, ErrProgress
	}
	var q control.Request
	if s.Retry {
		if !found || r.Terminal() || r.Version != s.Version || r.PlanDigest != s.PlanDigest || r.PlanDigest == "" ||
			(r.State != control.StateNotExecuted && r.State != control.StateNotFound && r.State != control.StateAccepted) {
			return r, MutationResult{}, ErrProgress
		}
		q = r.Request()
		m.Target = q.Plan.Steps[len(q.Plan.Steps)-1].Target
	} else {
		p, err := c.makePlan(m)
		if err != nil {
			if !errors.Is(err, ErrTargetChanged) {
				return r, MutationResult{}, err
			}
			r, err = c.Control.Decide(control.Decision{Request: s.request(control.Plan{NoPlan: true}), Rejected: "target_changed"}, nil)
			if err != nil {
				return control.Record{}, MutationResult{}, err
			}
			return r, MutationResult{}, ErrTargetChanged
		}
		q = s.request(p)
	}
	c.executing[s.ID] = true
	defer delete(c.executing, s.ID)
	for {
		step := q.Plan.Steps[r.Completed()]
		fields, err := c.stepFields(m, r, step)
		if err != nil {
			return r, MutationResult{}, err
		}
		d := control.Decision{Request: q, Base: r.Version, PlanDigest: control.Fingerprint(q.Plan)}
		z := control.StepResult{Index: step.Index, At: time.Now().UTC()}
		d.Result = &z
		kind := model.OpKind(step.Kind)
		if (kind == model.KindListUpdate || kind == model.KindTodoUpdate) && len(fields) == 0 {
			z.Outcome = control.StateUnchanged
			r, err = c.Control.Decide(d, nil)
			return r, MutationResult{Entity: c.target(kind, step.Target)}, err
		}
		var res MutationResult
		var next control.Record
		err = c.Clock.CheckSteps(uint32(len(q.Plan.Steps)) - uint32(r.Completed()))
		if err == nil {
			res, err = c.writeLocked(kind, step.Target, fields, func(op model.Op) error {
				e := store.Project(c.target(kind, step.Target), op)
				z.Outcome = control.StateCompleted
				z.Kind = step.Kind
				z.EntityID = step.Target
				z.Operation = op.ID
				z.OperationDigest = control.Fingerprint(op)
				z.EntityVersion = e.EntityVersion
				if e.Kind == model.EntityList {
					z.ListID, z.ListVersion = e.ID, e.EntityVersion
				} else {
					z.ListID = e.Str("list_id")
					if l := c.Store.GetList(z.ListID); l != nil {
						z.ListVersion = l.EntityVersion
					}
					if kind == model.KindTodoDelete {
						z.DeleteOperation = op.ID
					} else if m.Kind == model.KindTodoRestore {
						z.DeleteOperation = m.DeleteOperation
					}
				}
				var commitErr error
				next, commitErr = c.Control.Decide(d, func(raw []byte, finish func() error) error {
					return c.Log.AppendWithReceipt(op, raw, finish)
				})
				return commitErr
			})
		}
		if errors.Is(err, clock.ErrCounterExhausted) || errors.Is(err, clock.ErrClockSkew) {
			z.Outcome = control.StateNotExecuted
			z.Reason = "clock_exhausted"
			if errors.Is(err, clock.ErrClockSkew) {
				z.Reason = "clock_skew"
			}
			next, saveErr := c.Control.Decide(d, nil)
			if saveErr != nil {
				return control.Record{}, MutationResult{}, saveErr
			}
			return next, MutationResult{}, err
		}
		if err != nil {
			return control.Record{}, MutationResult{}, err
		}
		if res.Entity.EntityVersion != z.EntityVersion {
			c.Log.Protect()
			return control.Record{}, MutationResult{}, opstore.ErrProtected
		}
		r = next
		c.mu.Unlock()
		c.notifyLocal(res.Op)
		c.mu.Lock()
		if r.Complete() {
			return r, res, nil
		}
		latest, ok, err := c.checkSubmission(s)
		if err != nil {
			return control.Record{}, MutationResult{}, err
		}
		if !ok || latest.Version != r.Version || latest.Terminal() || latest.PlanDigest != r.PlanDigest {
			return latest, MutationResult{}, ErrProgress
		}
	}
}

func (c *Core) replaySubmission(r control.Record, m Mutation) (control.Record, MutationResult, error) {
	if r.State == control.StateRejected {
		return r, MutationResult{}, ErrTargetChanged
	}
	if r.State == control.StateNotExecuted {
		if r.Results[len(r.Results)-1].Reason == "clock_skew" {
			return r, MutationResult{}, clock.ErrClockSkew
		}
		return r, MutationResult{}, clock.ErrCounterExhausted
	}
	if !r.Complete() {
		return r, MutationResult{}, ErrProgress
	}
	step := r.Plan.Steps[len(r.Plan.Steps)-1]
	e := c.target(m.Kind, step.Target)
	z, _ := r.LastSuccess()
	// A replay cannot manufacture a fresh undo for a later deletion.
	if e == nil || m.DeleteID != "" && e.EntityVersion != z.EntityVersion {
		return r, MutationResult{}, ErrTargetChanged
	}
	return r, MutationResult{Entity: e, Op: model.Op{ID: z.Operation}}, nil
}

func (c *Core) makePlan(m Mutation) (control.Plan, error) {
	p := control.Plan{Version: 1, Normalization: 1, Kind: string(m.Kind), Target: m.OriginalTarget, Fields: map[string]bool{}, Conditions: map[string]string{}}
	invalid := func() (control.Plan, error) { return control.Plan{}, ErrTargetChanged }
	for k, v := range m.Input {
		switch k {
		case "entity_version", "list_version", "assignment", "delete_operation", "list_id", "selection":
			p.Conditions[k] = v.(string)
		default:
			p.Fields[k] = true
		}
	}
	if m.DeleteID != "" {
		p.Conditions["submission_id"] = m.DeleteID
	}
	original := c.target(m.Kind, m.Target)
	if err := c.checkOriginal(m, original); err != nil {
		return invalid()
	}
	add := func(kind model.OpKind, id string) *control.PlanStep {
		p.Steps = append(p.Steps, control.PlanStep{Index: uint64(len(p.Steps) + 1), Kind: string(kind), Target: id, EntityID: id})
		return &p.Steps[len(p.Steps)-1]
	}
	listID, byID := m.Fields["list_id"].(string)
	selects := byID || m.NewList != ""
	restore := m.Kind == model.KindTodoRestore
	if restore {
		if original.Assignment == "active" {
			if selects || m.ListVersion == "" || original.ListVersion != m.ListVersion {
				return invalid()
			}
			listID = original.Str("list_id")
		} else if !selects || listID == "" && m.NewList == "" || m.Assignment == "" {
			return invalid()
		}
	}
	selection := ""
	if m.Kind == model.KindTodoCreate || selects || restore {
		if listID == "" {
			name := m.NewList
			if name == "" {
				name = "Inbox"
			}
			for _, l := range c.Store.Lists() {
				if !strings.EqualFold(l.Str("name"), name) {
					continue
				}
				if m.NewList != "" || listID != "" || l.Str("name") != name {
					return invalid()
				}
				listID = l.ID
			}
			if listID == "" {
				if m.ListVersion != "" {
					return invalid()
				}
				listID = NewEntityID()
				if c.Store.GetListAny(listID) != nil {
					return invalid()
				}
				create := add(model.KindListCreate, listID)
				create.Fields = map[string]bool{"name": m.NewList != ""}
				selection = "create"
			} else {
				selection = "default"
			}
		} else {
			selection = "id"
			if m.Input["selection"] == "name" {
				selection = "name"
			}
		}
		if selection != "create" {
			if m.ListVersion == "" {
				return control.Plan{}, ErrListVersionRequired
			}
			if l := c.Store.GetList(listID); l == nil || l.EntityVersion != m.ListVersion {
				return invalid()
			}
		}
	}
	addTarget := func(kind model.OpKind) {
		step := add(kind, m.Target)
		step.ListID = listID
		step.Selection = selection
		step.Preconditions = maps.Clone(p.Conditions)
		delete(step.Preconditions, "list_id")
		delete(step.Preconditions, "selection")
	}
	if restore && selects {
		addTarget(model.KindTodoUpdate)
	}
	addTarget(m.Kind)
	return p, nil
}

func (c *Core) checkOriginal(m Mutation, e *model.Entity) error {
	if m.Target == "" {
		return ErrTargetChanged
	}
	if m.Kind == model.KindListCreate || m.Kind == model.KindTodoCreate {
		if e != nil {
			return ErrTargetChanged
		}
		return nil
	}
	if e == nil || e.Incomplete || m.Expected != e.EntityVersion || e.Bool("deleted") != (m.Kind == model.KindTodoRestore) || m.Assignment != "" && m.Assignment != e.Assignment {
		return ErrTargetChanged
	}
	if m.Kind == model.KindTodoRestore && (m.DeleteOperation == "" || c.deletionLocked(e) != m.DeleteOperation) {
		return ErrTargetChanged
	}
	return nil
}

// Recheck the original assignment until the hidden move commits. After
// that point only its receipt, destination and effective deletion matter.
func (c *Core) stepFields(m Mutation, r control.Record, step control.PlanStep) (map[string]any, error) {
	last, _ := r.LastSuccess()
	e := c.target(m.Kind, m.Target)
	if m.Kind == model.KindTodoRestore && last.Kind == string(model.KindTodoUpdate) {
		if e == nil || !e.Bool("deleted") || e.EntityVersion != last.EntityVersion || e.Str("list_id") != last.ListID || c.deletionLocked(e) != last.DeleteOperation || e.ListVersion != last.ListVersion {
			return nil, ErrTargetChanged
		}
	} else if err := c.checkOriginal(m, e); err != nil {
		return nil, err
	}
	kind := model.OpKind(step.Kind)
	if kind == model.KindListCreate && m.Kind != kind {
		name := m.NewList
		order := 0
		if name == "" {
			name = "Inbox"
		} else {
			order = c.nextOrderLocked()
		}
		for _, l := range c.Store.Lists() {
			if strings.EqualFold(l.Str("name"), name) {
				return nil, ErrTargetChanged
			}
		}
		if c.Store.GetListAny(step.Target) != nil {
			return nil, ErrTargetChanged
		}
		return map[string]any{"name": name, "order": order, "created_at": model.NowRFC3339()}, nil
	}
	fields := maps.Clone(m.Fields)
	if kind == model.KindListCreate {
		fields["order"] = c.nextOrderLocked()
	}
	if step.ListID != "" {
		expected := m.ListVersion
		if step.Selection == "create" {
			expected = last.ListVersion
		}
		if l := c.Store.GetList(step.ListID); expected == "" || l == nil || l.EntityVersion != expected {
			return nil, ErrTargetChanged
		}
		if step.Selection == "default" && r.Completed() == 0 {
			for _, l := range c.Store.Lists() {
				if l.ID != step.ListID && strings.EqualFold(l.Str("name"), "Inbox") {
					return nil, ErrTargetChanged
				}
			}
		}
		fields["list_id"] = step.ListID
	}
	switch kind {
	case model.KindTodoRestore:
		return nil, nil
	case model.KindListUpdate, model.KindTodoUpdate:
		return store.ChangedFields(e, fields), nil
	}
	return fields, nil
}

type DeletedView struct {
	control.Deleted
	Stamp     model.HLC
	Operation string
}

func (c *Core) DeletedView() []DeletedView {
	c.mu.Lock()
	defer c.mu.Unlock()
	var rows []DeletedView
	for _, e := range c.Store.DeletedTodos() {
		row := DeletedView{Deleted: control.Deleted{ID: e.ID, Title: e.Str("title"), ListID: e.Str("list_id"), Assignment: e.Assignment}, Stamp: e.FieldHLC["deleted"]}
		row.Operation = c.deletionLocked(e)
		if row.Operation != "" {
			wall := row.Stamp.Wall
			row.DeletedAt = &wall
		}
		rows = append(rows, row)
	}
	return rows
}
