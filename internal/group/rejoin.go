package group

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"slices"
)

var (
	ErrReplaceTarget   = errors.New("group_replace_target")
	ErrReplaceRequired = errors.New("group_replace_required")
	ErrWrongGroup      = errors.New("group_wrong_group")
	ErrReplicaProof    = errors.New("group_replica_proof")
)

// CanPair describes the local entry point. The signed proposal determines
// whether this particular group can admit the applicant.
func (v Status) CanPair() bool {
	return v.Migration == nil && v.PendingJoin == "" && !v.RejoinBlocked &&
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

// A replacement is always pinned to one live, non-administrator identity.
// Never fall back to admission or follow the replica across a second change.
func (r *record) checkTarget(target string) error {
	for _, m := range r.Roster.Members {
		if m.ID == target && m.Role == "member" {
			if slices.Contains(r.Conflicts, m.Proof) {
				return ErrSourceConflict
			}
			return nil
		}
	}
	return ErrReplaceTarget
}

// Check both halves of the binding, including retired identities. A public
// proof key is visible to other members and is never proof of possession.
func (v Roster) matchReplica(node, proof, target string) (bool, error) {
	known := false
	for _, m := range v.Members {
		if m.Node == node && m.Proof == proof {
			if target == "" {
				return false, ErrReplaceRequired
			}
			if target != m.ID || m.Role != "member" {
				return false, ErrReplaceTarget
			}
			known = true
		} else if m.Node == node || m.Proof == proof {
			return false, ErrSourceConflict
		}
	}
	if target != "" && !known {
		return false, ErrReplaceTarget
	}
	for _, x := range v.Removals {
		if x.Node == node && x.Proof == proof {
			known = true
		} else if x.Node == node || x.Proof == proof {
			return false, ErrSourceConflict
		}
	}
	return known, nil
}

// The applicant already trusts a roster. An invitation signed by an
// unrelated administrator must never replace it, even after local leave.
func (r *record) checkProposal(node string, v Roster, target string) error {
	if err := r.canApply(); err != nil {
		return err
	}
	var proof string
	if r != nil {
		proof = keyID(r.proofSeed)
	}
	if r.returning() && (r.Roster.ID != v.ID || !v.continues(r.Roster)) {
		return ErrWrongGroup
	}
	known, err := v.matchReplica(node, proof, target)
	if err != nil {
		return err
	}
	if !r.returning() {
		if known && (r == nil || !r.Abandoned.matches(v, target)) {
			return ErrReplicaProof
		}
		return nil
	}
	// A local departure does not advance the administrator's roster.
	// A replacement may thus start from exactly our last trusted version.
	same := target != "" && v.Version == r.Roster.Version && bytes.Equal(v.message(), r.Roster.message())
	if !known || (!same && !v.extends(r.Roster)) {
		return ErrReplicaProof
	}
	// An interrupted return may have been registered, then removed
	// again. Verify the removal we actually know, not just the latest.
	for _, m := range r.Roster.Members {
		if m.Node == node && m.Proof == proof {
			if m.ID == target && r.Revocation == nil {
				return nil
			}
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

func (j JoinRequest) returnMessage(v Roster, id, target string) []byte {
	return signedMessage("rejoin", struct {
		Group, Request string
		Version        uint64
		Application    JoinRequest
		Target         string `json:",omitempty"`
	}{v.ID, id, v.Version, j.application(), target})
}

func (v Roster) availableMemberKey(member, proof string) bool {
	for _, m := range v.Members {
		if member == m.ID || member == m.Proof || proof == m.ID {
			return false
		}
	}
	for _, x := range v.Removals {
		if member == x.MemberID || member == x.Proof || proof == x.MemberID {
			return false
		}
	}
	return true
}

func (r *record) checkApplicant(req JoinRequest, id, target string) error {
	v := normalizedRoster(r)
	known, err := v.matchReplica(req.Node, req.Proof, target)
	if err != nil {
		return err
	}
	if !v.availableMemberKey(req.MemberID, req.Proof) {
		return ErrInvite
	}
	if !known {
		if len(req.ReturnProof) != 0 {
			return ErrReplicaProof
		}
		return nil
	}
	if !verify(req.Proof, req.returnMessage(v, id, target), req.ReturnProof) {
		return ErrReplicaProof
	}
	if slices.Contains(r.Conflicts, req.Proof) {
		return ErrSourceConflict
	}
	return nil
}

// Keep the complete, disconnected affiliation during result recovery. A
// rejection or cancellation restores it, never a never-grouped directory.
func (r *record) validPrevious(node string) bool {
	if d := r.Delivery; d != nil && d.Grant != nil {
		g := d.Grant
		if !d.Migration || !validID(g.ID) ||
			len(g.Signature) != ed25519.SignatureSize || g.ExpiresAt.IsZero() {
			return false
		}
	}
	old := r.Previous
	if old == nil {
		return r.Delivery == nil || !r.Delivery.Migration
	}
	if r.Format != standalone || r.Delivery == nil || old.Previous != nil || !old.returning() {
		return false
	}
	old.proofSeed = r.proofSeed
	if r.Delivery.Migration {
		if !old.valid(node) || !old.status().Left || old.Revocation != nil || len(old.Conflicts) != 0 ||
			old.Roster.ID == r.Roster.ID || r.Roster.checkedAdmissions() == nil {
			return false
		}
		c := MigrationClaim{Node: node, Proof: keyID(r.proofSeed)}
		if m := old.MigrationReturn; m != nil {
			c.Return = &m.Last
		}
		target, ok := c.destination(r.Roster)
		return ok && target == r.Delivery.Replace
	}
	return old.valid(node) && old.checkProposal(node, r.Roster, r.Delivery.Replace) == nil
}

// A detected fork must not disappear when the engine forgets a peer on
// removal, leave or restart. The local block is scoped to the replica,
// never to a hostname, network address or an individual membership key.
func (s *Store) NoteConflict(member string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	var pending *record
	if err == nil && r.beforeMigrationSend() {
		pending, r = r, r.Previous
	}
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
	if pending != nil {
		return s.stopBeforeSend(pending)
	}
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
