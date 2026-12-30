package group

import (
	"bytes"
	"slices"
)

// A fork needs only the competing receipt. When a relay already knows
// both sides and we have not reached the split yet, keep its verified
// public history separately. Never install a disputed directory.
type successionFork struct {
	Other succession      `json:"other"`
	Ahead *rosterEvidence `json:"ahead,omitempty"`
}

type rosterEvidence struct {
	Roster    Roster `json:"roster"`
	Signature []byte `json:"signature"`
}

// Both successors must have been eligible at the same, already trusted
// release point. Later changes on either branch do not settle the fork.
func (v Roster) conflictsWith(x succession) bool {
	for _, step := range v.Transfers {
		if step.Version != x.Version {
			continue
		}
		if step.From != x.From || step.Base != x.Base || step.To == x.To ||
			len(x.Receipt) == 0 || !x.valid(v.ID) {
			return false
		}
		joined := v.admissions()[x.To]
		gone := v.removal(x.To)
		return joined > 0 && joined < x.Version && (gone == nil || gone.Version > x.Version)
	}
	return false
}

func (f *successionFork) valid(v Roster) bool {
	if f.Ahead == nil {
		return v.conflictsWith(f.Other)
	}
	h := f.Ahead.Roster
	return f.Other.Version > v.Version && h.extends(v) &&
		verify(h.Admin, h.message(), f.Ahead.Signature) && h.conflictsWith(f.Other)
}

// Compare actual signed steps, never the claimed status of a peer.
// A relay may have advanced beyond the split, or still be on the other
// branch at an older version.
func (r *record) fork(p Presentation) *successionFork {
	v := r.Roster
	for i, x := range p.Roster.Transfers {
		if i >= len(v.Transfers) {
			break
		}
		if !bytes.Equal(v.Transfers[i].Receipt, x.Receipt) {
			if v.conflictsWith(x) {
				return &successionFork{Other: x}
			}
			return nil
		}
	}
	// The candidate may be the first evidence authorizing a signer
	// whose competing receipt we retained while waiting for a prefix.
	for _, x := range r.SuccessionPending {
		if x.Version <= p.Roster.Version && p.Roster.conflictsWith(x) && p.Roster.extends(v) {
			return &successionFork{Other: x, Ahead: &rosterEvidence{Roster: p.Roster, Signature: p.Signature}}
		}
	}
	if f := p.SuccessionConflict; f != nil && f.valid(p.Roster) {
		if v.conflictsWith(f.Other) {
			return &successionFork{Other: f.Other}
		}
		if f.Ahead != nil {
			for _, step := range f.Ahead.Roster.Transfers {
				if step.Version == f.Other.Version && v.conflictsWith(step) {
					return &successionFork{Other: step}
				}
			}
		}
		evidence := f.Ahead
		if evidence == nil {
			evidence = &rosterEvidence{Roster: p.Roster, Signature: p.Signature}
		}
		relayed := &successionFork{Other: f.Other, Ahead: evidence}
		if relayed.valid(v) {
			return relayed
		}
	}
	return nil
}

// A signed suffix is a reason to recheck this peer, never authority to
// install a roster. Walk backwards to the first missing link. Even if the
// supplied prefix belongs to a different group, a complete local-group
// suffix can still identify the gap.
func (r *record) missingStep(p Presentation) (succession, bool) {
	v, local := p.Roster, r.Roster
	// An administrator that never released authority cannot have
	// missed its own succession. An unrelated suffix must not freeze it.
	if local.Admin == p.To && (r.Transfer == nil || len(r.Transfer.Release) == 0) {
		return succession{}, false
	}
	if v.Version <= local.Version || len(v.Transfers) == 0 ||
		v.Node != local.Node || v.Proof != local.Proof || r.Sync[p.From].Port == 0 ||
		p.Sync[p.From] != r.Sync[p.From] || p.Sync[p.To] != r.Sync[p.To] ||
		!validDirectory(v, p.Sync) || !verify(v.Admin, v.message(), p.Signature) {
		return succession{}, false
	}
	var first succession
	for i := len(v.Transfers) - 1; i >= 0; i-- {
		x := v.Transfers[i]
		if x.Version <= local.Version || x.Version > v.Version || len(x.Receipt) == 0 || !x.valid(v.ID) ||
			first.Version == 0 && x.To != v.Admin ||
			first.Version != 0 && (x.To != first.From || x.Version >= first.Version) {
			break
		}
		first = x
	}
	return first, first.Version > local.Version+1 && first.From != local.Admin
}

func (r *record) validSuccessionEvidence() bool {
	if r.SuccessionConflict == nil && len(r.SuccessionPending) == 0 {
		return true
	}
	if r.Format != 2 || r.returning() || len(r.EndSignature) != 0 {
		return false
	}
	if r.SuccessionConflict != nil {
		return len(r.SuccessionPending) == 0 && r.SuccessionConflict.valid(r.Roster)
	}
	for peer, step := range r.SuccessionPending {
		if peer == keyID(r.MemberSeed) || r.Sync[peer].Port == 0 ||
			len(step.Receipt) == 0 || !step.valid(r.Roster.ID) {
			return false
		}
	}
	return true
}

// A partial advance (for example, just A -> B) is not the missing
// completed chain. Keep the hold until the exact suffix is authenticated
// or the sender is removed. Local pause preferences live separately.
func (r *record) resolveSuccession() {
	for peer, step := range r.SuccessionPending {
		if r.Sync[peer].Port == 0 || slices.ContainsFunc(r.Roster.Transfers, func(x succession) bool {
			return bytes.Equal(x.Receipt, step.Receipt)
		}) {
			delete(r.SuccessionPending, peer)
		}
	}
}

func (r *record) successionError(peer string) error {
	if r.SuccessionConflict != nil {
		return ErrSuccessionConflict
	}
	if _, ok := r.SuccessionPending[peer]; ok {
		return ErrSuccessionPending
	}
	return nil
}

// Called under the same lock as BeginTransfer and CommitTransfer.
// A rename may have succeeded even if directory sync failed.
func (s *Store) blockSuccession(r *record, peer string) error {
	if !r.valid(s.node) {
		return ErrResultProof
	}
	err := s.write(r, false)
	for t := range s.transfers {
		if r.successionError(t.member) != nil {
			t.cancel()
		}
	}
	s.closeWindow()
	clear(s.invites)
	if err != nil {
		return ErrSave
	}
	return r.successionError(peer)
}
