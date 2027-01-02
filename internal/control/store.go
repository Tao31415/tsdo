package control

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

var (
	ErrConflict  = errors.New("submission binding or progress changed")
	ErrInvalid   = errors.New("invalid submission control record")
	ErrNotFound  = errors.New("submission not found")
	ErrProtected = errors.New("unverified submission journal")
)

// Store is kept separate from the business log. Every operation that can
// advance progress, including replay, goes through transition.
type Store struct {
	mu sync.Mutex
	journal
	records    map[string]Record
	operations map[string]bool
	receipts   []Proof
	scope      Scope
}

func Open(dir string, fsync bool) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, ErrInvalid
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrInvalid
	}
	s := &Store{
		journal: journal{dir: root, dirInfo: info, fsync: fsync},
		records: make(map[string]Record), operations: make(map[string]bool),
	}
	if err = s.replay(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Begin(req Request) (Record, error) {
	return s.apply(entry{ID: req.ID, Begin: &req})
}

// Reject binds a pre-acceptance refusal at version zero. There is no
// accepted plan, business sequence or retry right.
func (s *Store) Reject(req Request) (Record, error) {
	req.Plan = Plan{NoPlan: true}
	return s.apply(entry{ID: req.ID, Begin: &req, Rejected: true})
}

func (s *Store) MarkMaybeSent(id string, a Attempt) (Record, error) {
	return s.apply(entry{ID: id, Attempt: &a})
}

func (s *Store) RecordStep(id string, result StepResult) (Record, error) {
	return s.apply(entry{ID: id, Result: &result})
}

func (s *Store) End(id string, end EndIntent) (Record, error) {
	return s.apply(entry{ID: id, End: &end})
}

func (s *Store) Clear(id string, proof ClearProof) error {
	_, err := s.apply(entry{ID: id, Clear: &proof})
	return err
}

// Check verifies that this handle still owns a verified journal view.
// A failed check permanently revokes it, even if files later reappear.
func (s *Store) Check() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.current() {
		s.failed = true
		return ErrProtected
	}
	return nil
}

func (s *Store) Lookup(id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.current() {
		s.failed = true
		return Record{}, ErrProtected
	}
	r, ok := s.records[id]
	if !ok {
		return Record{}, ErrNotFound
	}
	return r.clone(), nil
}

func (s *Store) Records() ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.current() {
		s.failed = true
		return nil, ErrProtected
	}
	out := make([]Record, 0, len(s.records))
	for _, r := range s.records {
		out = append(out, r.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Store) apply(e entry) (Record, error) {
	return s.commit(e, nil)
}
func (s *Store) commit(e entry, writer WriteReceipt) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.current() {
		s.failed = true
		return Record{}, ErrProtected
	}
	r, advance, err := s.transition(e)
	if err != nil {
		return Record{}, err
	}
	if advance {
		e.Version = r.Version
		e.Sequence = s.head.Sequence + 1
		if e.Sequence == 0 {
			return Record{}, ErrInvalid
		}
		if err := s.append(e, writer); err != nil {
			return Record{}, err
		}
		s.publish(e, r)
	}
	return r.clone(), nil
}

func (s *Store) publish(e entry, r Record) {
	s.records[r.ID] = r
	if d := e.Decision; d != nil {
		s.scope = Scope{Replica: r.Replica, Generation: r.Generation}
		if z := d.Result; z != nil && z.Operation != "" {
			s.operations[z.Operation] = true
			s.receipts = append(s.receipts, Proof{Operation: z.Operation, Digest: z.OperationDigest, Receipt: Fingerprint(e), Kind: z.Kind, Target: z.EntityID})
		}
	}
	if e.Result != nil && e.Result.Operation != "" {
		s.operations[e.Result.Operation] = true
	}
}

// A repeated request can return its old result, but is never a second
// durable event. A replayed line must advance exactly one legal transition.
func (s *Store) transition(e entry) (Record, bool, error) {
	count := 0
	for _, present := range []bool{e.Begin != nil, e.Attempt != nil, e.Result != nil, e.End != nil, e.Clear != nil} {
		if present {
			count++
		}
	}
	if e.Decision != nil {
		if count != 0 || e.Rejected {
			return Record{}, false, ErrInvalid
		}
		return s.decide(e)
	}
	if e.Decision == nil && s.records[e.ID].Plan.Kind != "" {
		return Record{}, false, ErrConflict
	}
	if count != 1 || e.Rejected && e.Begin == nil {
		return Record{}, false, ErrInvalid
	}
	old, found := s.records[e.ID]
	if req := e.Begin; req != nil {
		if e.ID != req.ID {
			return Record{}, false, ErrInvalid
		}
		r, err := begin(*req, e.Rejected)
		if err != nil {
			return Record{}, false, err
		}
		if !found {
			return r, true, nil
		}
		if old.Replica != req.Replica || old.Generation != req.Generation || old.Digest != req.Digest ||
			(!e.Rejected && old.State != StateRejected && !sameJSON(old.Plan, req.Plan)) {
			return Record{}, false, ErrConflict
		}
		return old, false, nil
	}
	if !found {
		return Record{}, false, ErrNotFound
	}
	if old.Cleared {
		if e.Clear != nil && sameJSON(old.Clear, e.Clear) {
			return old, false, nil
		}
		return Record{}, false, ErrConflict
	}
	if old.State == StateRejected {
		if e.End != nil {
			return old, false, nil
		}
		return Record{}, false, ErrConflict
	}

	r := old.clone()
	switch {
	case e.Attempt != nil:
		for _, a := range old.Attempts {
			if a.ID == e.Attempt.ID {
				if sameJSON(a, e.Attempt) {
					return old, false, nil
				}
				return Record{}, false, ErrConflict
			}
		}
		if err := r.mark(*e.Attempt); err != nil {
			return Record{}, false, err
		}
	case e.Result != nil:
		for _, s := range old.Results {
			if sameJSON(s, e.Result) {
				return old, false, nil
			}
		}
		if s.operations[e.Result.Operation] {
			return Record{}, false, ErrConflict
		}
		if err := r.step(*e.Result); err != nil {
			return Record{}, false, err
		}
	case e.End != nil:
		if !validID(e.End.Reason) || e.End.At.IsZero() {
			return Record{}, false, ErrInvalid
		}
		if old.complete() || sameJSON(old.End, e.End) {
			return old, false, nil
		}
		if old.End != nil {
			return Record{}, false, ErrConflict
		}
		end := *e.End
		r.End = &end
		r.EndPending = false
		r.State = StateEnded
		r.UpdatedAt = end.At
	case e.Clear != nil:
		proof := *e.Clear
		if proof.At.IsZero() || proof.Reason != "trusted-terminal" {
			return Record{}, false, ErrInvalid
		}
		if proof.BaseVersion != old.Version || old.EndPending ||
			!(old.End != nil || old.complete() || old.State == StateNotExecuted && old.completed() == 0) {
			return Record{}, false, ErrConflict
		}
		r.Clear = &proof
		r.Cleared = true
		r.State = StateCleared
		// Reminder cleanup never changes the recorded time of the result.
	}
	r.Version++
	if r.Version == 0 {
		return Record{}, false, ErrInvalid
	}
	return r, true, nil
}
