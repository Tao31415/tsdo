package group

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"slices"
)

var (
	ErrReplaceRequired = errors.New("group_replace_required")
	ErrWrongGroup      = errors.New("group_wrong_group")
	ErrReplicaProof    = errors.New("group_replica_proof")
)

// CanPair describes the local entry point. The signed proposal determines
// whether this particular group can admit the applicant.
func (v Status) CanPair() bool {
	return v.PendingJoin == "" && !v.RejoinBlocked &&
		(v.State == Independent && (!v.PreviousGroup || v.Left) || v.State == Removed)
}

func (r *record) returning() bool {
	return r != nil && (len(r.LeaveSignature) != 0 || r.Revocation != nil)
}

func (r *record) canApply() error {
	if r == nil {
		return nil
	}
	if r.Format == standalone {
		if r.Delivery != nil {
			return ErrJoinPending
		}
		return nil
	}
	if !r.returning() {
		return ErrAlreadyGrouped
	}
	if len(r.Conflicts) != 0 {
		return ErrSourceConflict
	}
	return nil
}

// Check both halves of the binding, including retired identities. A public
// proof key is visible to other members and is never proof of possession.
func (v Roster) formerReplica(node, proof string) (*Removal, error) {
	for _, m := range v.Members {
		if m.Node == node && m.Proof == proof {
			return nil, ErrReplaceRequired
		}
		if m.Node == node || m.Proof == proof {
			return nil, ErrSourceConflict
		}
	}
	var last *Removal
	for i := range v.Removals {
		x := &v.Removals[i]
		if x.Node == node && x.Proof == proof {
			last = x
		} else if x.Node == node || x.Proof == proof {
			return nil, ErrSourceConflict
		}
	}
	return last, nil
}

// The applicant already trusts a roster. An invitation signed by an
// unrelated administrator must never replace it, even after local leave.
func (r *record) checkProposal(node string, v Roster) error {
	if err := r.canApply(); err != nil {
		return err
	}
	var proof string
	if r != nil {
		proof = keyID(r.proofSeed)
	}
	if r.returning() && (r.Roster.ID != v.ID || r.Roster.Admin != v.Admin) {
		return ErrWrongGroup
	}
	last, err := v.formerReplica(node, proof)
	if err != nil {
		return err
	}
	if !r.returning() {
		if last != nil {
			return ErrReplicaProof
		}
		return nil
	}
	if last == nil || !v.extends(r.Roster) {
		return ErrReplicaProof
	}
	// An interrupted return may have been registered, then removed
	// again. Verify the removal we actually know, not just the latest.
	for _, m := range r.Roster.Members {
		if m.Node == node && m.Proof == proof {
			x := v.removal(m.ID)
			if x != nil && (r.Revocation == nil || bytes.Equal(x.Signature, r.Revocation.Signature)) {
				return nil
			}
		}
	}
	return ErrReplicaProof
}

// Bind possession to the particular invitation (or approved nearby
// request), new authorization key and service addresses. The comparison
// code commits to these fields before the nearby request ID is known.
func (j JoinRequest) application() JoinRequest {
	j.ReturnProof = nil
	return j
}

func (j JoinRequest) returnMessage(v Roster, id string) []byte {
	return signedMessage("rejoin", struct {
		Group, Request string
		Version        uint64
		Application    JoinRequest
	}{v.ID, id, v.Version, j.application()})
}

func (r *record) checkApplicant(req JoinRequest, id string) error {
	v := normalizedRoster(r)
	last, err := v.formerReplica(req.Node, req.Proof)
	if err != nil {
		return err
	}
	for _, m := range v.Members {
		if req.MemberID == m.ID || req.MemberID == m.Proof || req.Proof == m.ID {
			return ErrInvite
		}
	}
	for _, x := range v.Removals {
		if req.MemberID == x.MemberID || req.MemberID == x.Proof || req.Proof == x.MemberID {
			return ErrInvite
		}
	}
	if last == nil {
		if len(req.ReturnProof) != 0 {
			return ErrReplicaProof
		}
		return nil
	}
	if !verify(last.Proof, req.returnMessage(v, id), req.ReturnProof) {
		return ErrReplicaProof
	}
	if slices.Contains(r.Conflicts, last.Proof) {
		return ErrSourceConflict
	}
	return nil
}

// Keep the complete, disconnected affiliation during result recovery. A
// rejection or cancellation restores it, never a never-grouped directory.
func (r *record) validPrevious(node string) bool {
	old := r.Previous
	if old == nil {
		return true
	}
	if r.Format != standalone || r.Delivery == nil || old.Previous != nil || !old.returning() {
		return false
	}
	old.proofSeed = r.proofSeed
	return old.valid(node) && old.checkProposal(node, r.Roster) == nil
}

// A detected fork must not disappear when the engine forgets a peer on
// removal, leave or restart. The local block is scoped to the replica,
// never to a hostname, network address or an individual membership key.
func (s *Store) NoteConflict(member string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil || r == nil || r.Format != 2 {
		return ErrUnavailable
	}
	var proof string
	for _, m := range r.Roster.Members {
		if m.ID == member {
			proof = m.Proof
			break
		}
	}
	if x := r.Roster.removal(member); x != nil {
		proof = x.Proof
	}
	if proof == "" || proof == keyID(r.proofSeed) || slices.Contains(r.Conflicts, proof) {
		return nil
	}
	r.Conflicts = append(r.Conflicts, proof)
	r.ConflictSignature = ed25519.Sign(ed25519.NewKeyFromSeed(r.proofSeed), r.conflictMessage())
	if s.write(r, false) != nil {
		return ErrSave
	}
	return nil
}

func (r *record) conflictMessage() []byte {
	return signedMessage("local-conflicts", struct {
		Group string
		Peers []string
	}{r.Roster.ID, r.Conflicts})
}

func (r *record) validConflicts() bool {
	if len(r.Conflicts) == 0 {
		return len(r.ConflictSignature) == 0
	}
	return r.Format == 2 && verify(keyID(r.proofSeed), r.conflictMessage(), r.ConflictSignature)
}
