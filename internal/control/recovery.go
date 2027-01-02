package control

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"tsdo/internal/persist"
)

// BusinessPosition is an append boundary, not a backup of the request.
// The independent proof is collected before the first durable intent.
type BusinessPosition struct {
	Directory, File, Node, Sum string
	Size                       int64
	Sequence                   uint64
}

type CheckPosition func(BusinessPosition, Proof) (bool, error)

func (s *Store) BindPosition(fn func() (BusinessPosition, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.position = fn
}

type Recovery struct {
	ID, Outcome, Stamp                       string
	dir                                      string
	scope                                    Scope
	proofs                                   []Proof
	check                                    CheckPosition
	next                                     intent
	line                                     []byte
	previous                                 os.FileInfo
	appended, stable, first, redirect, prior bool
}

func appendLine(e entry) []byte {
	b, _ := json.Marshal(e)
	return append(b, '\n')
}

func replayPrefix(data []byte, want checkpoint) (*Store, []byte, error) {
	s := &Store{records: make(map[string]Record), operations: make(map[string]bool)}
	for s.head.Sequence < want.Sequence {
		line, rest, ok := bytes.Cut(data, []byte{'\n'})
		var e entry
		if !ok || json.Unmarshal(line, &e) != nil || !bytes.Equal(appendLine(e), data[:len(line)+1]) || e.Sequence != s.head.Sequence+1 {
			return nil, nil, ErrProtected
		}
		r, advance, err := s.transition(e)
		if err != nil || !advance || r.Version != e.Version {
			return nil, nil, ErrProtected
		}
		s.publish(e, r)
		s.head = s.head.next(data[:len(line)+1])
		if s.head.Sequence == 1 {
			s.firstDigest = s.head.Digest
			s.head.First = want.First
		}
		data = rest
	}
	if s.head != want || want.First != "" && want.First != s.firstDigest {
		return nil, nil, ErrProtected
	}
	return s, data, nil
}

func (s *Store) after(e entry) checkpoint {
	next := s.head.next(appendLine(e))
	next.First = s.firstDigest
	if next.Sequence == 1 {
		next.First = next.Digest
	}
	return next
}

func ReviewRecovery(dir string, scope Scope, proofs []Proof, check CheckPosition) (Recovery, error) {
	var r Recovery
	bad := func() (Recovery, error) { return Recovery{}, ErrProtected }
	read := func(name string) ([]byte, os.FileInfo, error) {
		return persist.ReadRegular(filepath.Join(dir, name), 0)
	}
	stamp, err := JournalStamp(dir)
	if err != nil {
		return bad()
	}
	raw, _, err := read(intentName)
	if err != nil {
		return bad()
	}
	p, err := persist.Decode[intent](raw)
	if err != nil || p.Event.Decision == nil || p.Event.Sequence == 0 || p.Event.Sequence != p.Before.Sequence+1 {
		return bad()
	}
	head, _, err := read(headName)
	if err != nil {
		return bad()
	}
	data, fi, e := read(logName)
	if e != nil && (!os.IsNotExist(e) || p.Before.Sequence != 0 || hasInitialization(dir)) {
		return bad()
	}
	s, tail, err := replayPrefix(data, p.Before)
	if err != nil || p.After != s.after(p.Event) || s.scope != (Scope{}) && s.scope != scope {
		return bad()
	}
	result, advance, err := s.transition(p.Event)
	if err != nil || !advance || result.Version != p.Event.Version || result.Replica != scope.Replica || result.Generation != scope.Generation {
		return bad()
	}
	d := p.Event.Decision
	// A crash after publishing the exclusive intent may leave the
	// independent head at the exact previous stable checkpoint. At this
	// point neither the business row nor the control line may yet exist.
	before, _ := json.Marshal(p.Before)
	r.prior = bytes.Equal(head, before) && (p.Before.Sequence > 0 || hasInitialization(dir))
	originalHead := raw
	if z := d.Result; z != nil && z.Operation != "" {
		if p.Local == nil || check == nil {
			return bad()
		}
		proof := Proof{Operation: z.Operation, Digest: z.OperationDigest, Receipt: Fingerprint(p.Event), Kind: z.Kind, Target: z.EntityID}
		found, err := check(*p.Local, proof)
		if err != nil {
			return bad()
		}
		if found && r.prior {
			return bad()
		}
		if !found {
			// A rollback to the old position looks identical to an interrupted
			// append. Preserve the binding but never assert non-execution.
			d.Result = &StepResult{At: z.At, Index: z.Index, Outcome: StateNotFound, Reason: "recovered_absent"}
			p.After = s.after(p.Event)
			p.Local = nil
			r.redirect = true
			result, advance, err = s.transition(p.Event)
			if err != nil || !advance || result.Version != p.Event.Version {
				return bad()
			}
		}
	} else if p.Local != nil {
		return bad()
	}
	s.publish(p.Event, result)
	if !slices.Equal(s.receipts, proofs) {
		return bad()
	}
	first, _, err := read(firstName)
	if err != nil && !os.IsNotExist(err) || err == nil && string(first) != p.After.First || err != nil && p.Before.First != "" {
		return bad()
	}
	r.first = err == nil
	r.line = appendLine(p.Event)
	r.appended = bytes.Equal(r.line, tail)
	stable, _ := json.Marshal(p.After)
	pending, _ := persist.Encode(p)
	r.stable = bytes.Equal(head, stable)
	if !r.appended && len(tail) > 0 || r.appended && !r.first || r.stable && !r.appended {
		return bad()
	}
	if r.prior && (r.appended || p.Before.First == "" && r.first) {
		return bad()
	}
	if !r.prior && !r.stable && !bytes.Equal(head, pending) && (!r.redirect || !bytes.Equal(head, originalHead) || r.appended) {
		return bad()
	}
	r.ID, r.Outcome = result.ID, result.State
	if after, e := JournalStamp(dir); e != nil || after != stamp {
		return bad()
	}
	r.Stamp = Fingerprint([]string{stamp, r.Outcome})
	r.dir, r.scope, r.proofs, r.check, r.next, r.previous = dir, scope, proofs, check, p, fi
	return r, nil
}

// Finish is only called under the selected replica's exclusive maintenance
// lease. It never writes a business operation and never truncates either log.
func (r Recovery) Finish() error {
	now, err := ReviewRecovery(r.dir, r.scope, r.proofs, r.check)
	if err != nil || now.Stamp != r.Stamp {
		return ErrProtected
	}
	r = now
	path := func(n string) string { return filepath.Join(r.dir, n) }
	if !r.stable {
		if r.redirect || r.prior {
			// Supersede the pending outcome directly, without exposing stable.
			if err = persist.WriteRecord(path(headName), r.next, true); err != nil {
				return err
			}
		}
		if !r.first {
			if err = persist.Publish(path(firstName), []byte(r.next.After.First), false, true); err != nil {
				return err
			}
		}
		if !r.appended {
			if _, err = persist.Append(path(logName), r.previous, r.line, true); err != nil {
				return err
			}
		}
		stable, _ := json.Marshal(r.next.After)
		if err = persist.Publish(path(headName), stable, true, true); err != nil {
			return err
		}
	}
	after, err := ReviewRecovery(r.dir, r.scope, r.proofs, r.check)
	if err != nil || !after.stable || !after.appended || after.next.After != r.next.After {
		return ErrProtected
	}
	if err = os.Remove(path(intentName)); err != nil {
		return err
	}
	return persist.SyncDir(r.dir)
}
