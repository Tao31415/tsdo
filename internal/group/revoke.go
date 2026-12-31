package group

import (
	"bytes"
	"crypto/ed25519"
	"slices"

	"tsdo/internal/opstore"
)

// Removal is signed by the current administrator and names the exact member
// identity that stopped being authorized. The proof contains no endpoint.
type Removal struct {
	Witness   []succession `json:"witness,omitempty"`
	Replaced  bool         `json:"replaced,omitempty"`
	Version   uint64       `json:"version"`
	MemberID  string       `json:"member_id"`
	Node      string       `json:"node"`
	Proof     string       `json:"proof"`
	Joined    uint64       `json:"joined"`
	Signature []byte       `json:"signature"`
}

func (x Removal) message(groupID string) []byte {
	x.Signature = nil
	x.Witness = nil
	return signedMessage("member-removal", struct {
		Group   string
		Removal Removal
	}{groupID, x})
}

func (x Removal) valid(v Roster) bool {
	admin := v.adminAt(x.Version)
	if len(x.Witness) > 0 {
		if x.Version <= v.Version || len(x.Witness) < len(v.Transfers) {
			return false
		}
		for i, step := range v.Transfers {
			if !bytes.Equal(step.Receipt, x.Witness[i].Receipt) {
				return false
			}
		}
		last := v.Version
		for _, step := range x.Witness[len(v.Transfers):] {
			if step.Version <= last || step.Version >= x.Version || step.From != admin || !step.valid(v.ID) || len(step.Receipt) == 0 {
				return false
			}
			admin, last = step.To, step.Version
		}
	}
	return x.Joined > 0 && x.Version > x.Joined && validPublic(x.MemberID) && validPublic(x.Proof) &&
		x.MemberID != admin && opstore.ValidNode(x.Node) && verify(admin, x.message(v.ID), x.Signature)
}

// An offline member, or a recipient of an old receipt, may still trust
// the earlier issuer. Supply only the public succession chain up to removal.
func (v Roster) removalProof(x *Removal) *Removal {
	if x == nil {
		return nil
	}
	out := *x
	for _, step := range v.Transfers {
		if step.Version < x.Version {
			out.Witness = append(out.Witness, step)
		}
	}
	return &out
}

func (v Roster) removal(id string) *Removal {
	for i := range v.Removals {
		if v.Removals[i].MemberID == id {
			return &v.Removals[i]
		}
	}
	return nil
}

// Admissions reconstructs the signed history in version order. An ordinary
// removal leaves an empty slot. A replacement must admit exactly one fresh
// identity for the same replica in that slot, even if later removed itself.
func (v Roster) admissions() map[string]uint64 {
	if len(v.Members) == 0 || v.Version > uint64(len(v.Members)+2*len(v.Removals)+len(v.Transfers)) {
		return nil
	}
	type replica struct{ node, proof string }
	slots := make([]replica, v.Version+1)
	retired := make(map[uint64]Removal, len(v.Removals))
	added := make(map[string]uint64, len(v.Members)+len(v.Removals))
	var last uint64
	for _, x := range v.Removals {
		if len(x.Witness) != 0 || x.Version <= last || x.Version > v.Version || !x.valid(v) || added[x.MemberID] != 0 || slots[x.Joined].proof != "" {
			return nil
		}
		last = x.Version
		retired[x.Version] = x
		slots[x.Joined] = replica{x.Node, x.Proof}
		added[x.MemberID] = x.Joined
	}
	// Survivors are always listed in order of admission.
	i, change := 0, 0
	for version := uint64(1); version <= v.Version; version++ {
		x, removed := retired[version]
		if change < len(v.Transfers) && v.Transfers[change].Version == version {
			if removed || slots[version].proof != "" {
				return nil
			}
			change++
			continue
		}
		if removed && !x.Replaced {
			if slots[version].proof != "" {
				return nil
			}
			continue
		}
		if slots[version].proof == "" {
			if i >= len(v.Members) {
				return nil
			}
			m := v.Members[i]
			if added[m.ID] != 0 {
				return nil
			}
			i++
			slots[version] = replica{m.Node, m.Proof}
			added[m.ID] = version
		}
		if removed && slots[version] != (replica{x.Node, x.Proof}) {
			return nil
		}
	}
	if i != len(v.Members) || !v.validTransfers(added) {
		return nil
	}
	return added
}

// extends accepts a newer signed roster when every identity still known to
// the caller keeps its admission version or has an explicit later removal.
func (hi Roster) extends(lo Roster) bool {
	if hi.ID != lo.ID || !hi.continues(lo) || hi.Node != lo.Node || hi.Proof != lo.Proof ||
		hi.Version <= lo.Version || len(hi.Removals) < len(lo.Removals) {
		return false
	}
	for i := range lo.Removals {
		if !bytes.Equal(lo.Removals[i].Signature, hi.Removals[i].Signature) ||
			lo.Removals[i].MemberID != hi.Removals[i].MemberID {
			return false
		}
	}
	before, after := lo.admissions(), hi.admissions()
	if before == nil || after == nil {
		return false
	}
	for id, version := range before {
		if after[id] != version {
			return false
		}
	}
	for _, x := range hi.Removals[len(lo.Removals):] {
		if x.Version <= lo.Version {
			return false
		}
		for _, m := range lo.Members {
			if m.ID == x.MemberID && (m.Node != x.Node || m.Proof != x.Proof) {
				return false
			}
		}
	}
	for _, m := range hi.Members {
		if after[m.ID] <= lo.Version && !slices.ContainsFunc(lo.Members, func(old RosterMember) bool {
			old.Role = m.Role
			return old == m
		}) {
			return false
		}
	}
	return true
}

func (v Status) CanRemove(id string) bool {
	return v.CanInvite() && id != v.MemberID && slices.ContainsFunc(v.Members, func(m Member) bool {
		return m.ID == id && m.Role == "member"
	})
}

func (v Status) CanRemoveAt(i int) bool {
	return i >= 0 && i < len(v.Members) && v.CanRemove(v.Members[i].ID)
}

func (s *Store) OnDisconnect(fn func(string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onDisconnect = fn
}

// Remove changes only the signed roster. Existing operation history and any
// stored delivery receipts remain available for audit, but no longer grant
// synchronization to the removed identity.
func (s *Store) Remove(id string, version uint64, target string, confirm bool) (Status, error) {
	s.mu.Lock()
	r, err := s.read()
	if err != nil {
		s.mu.Unlock()
		return Status{}, ErrUnavailable
	}
	v := r.status()
	if !v.CanInvite() {
		s.mu.Unlock()
		return Status{}, ErrNotAdmin
	}
	if !confirm {
		s.mu.Unlock()
		return Status{}, ErrConfirm
	}
	if v.ID != id || v.Version != version || !v.CanRemove(target) {
		s.mu.Unlock()
		return Status{}, ErrChanged
	}
	r.retire(target, false)
	signer := ed25519.NewKeyFromSeed(r.MemberSeed)
	r.Signature = ed25519.Sign(signer, r.Roster.message())
	r.preserveIssuer(r.Roster.Admin, s.node)
	if !r.valid(s.node) {
		s.mu.Unlock()
		return Status{}, ErrUnavailable
	}
	notify, err := s.publish(r, target)
	view := r.status()
	s.mu.Unlock()
	if notify != nil {
		notify()
	}
	if err != nil {
		return Status{}, err
	}
	return view, nil
}

// retire stages the exact removal. For replacement, the new member is
// appended at this same version before signing or writing anything.
func (r *record) retire(target string, replaced bool) {
	r.TransferSeq = nil
	var member RosterMember
	for _, m := range r.Roster.Members {
		if m.ID == target {
			member = m
			break
		}
	}
	joined := r.Roster.admissions()[target]
	x := Removal{Replaced: replaced, Version: r.Roster.Version + 1, MemberID: target, Node: member.Node, Proof: member.Proof, Joined: joined}
	signer := ed25519.NewKeyFromSeed(r.MemberSeed)
	x.Signature = ed25519.Sign(signer, x.message(r.Roster.ID))
	r.Roster.Version = x.Version
	r.Roster.Removals = append(r.Roster.Removals, x)
	r.Roster.Members = slices.DeleteFunc(r.Roster.Members, func(m RosterMember) bool { return m.ID == target })
	delete(r.Sync, target)
	r.dropAcks(target)
}

// publish runs under mu. A directory sync error can follow a successful
// rename, so revoke outstanding leases even on an uncertain write. Network
// callbacks must run after releasing mu.
func (s *Store) publish(r *record, target string) (func(), error) {
	err := s.write(r, false)
	// A failed staging write must not consume unused invitations. A rename
	// followed by a sync failure still invalidates them via the roster version.
	if err == nil {
		s.closeWindow()
		clear(s.invites)
	}
	var notify func()
	if target != "" {
		for t := range s.transfers {
			if t.member == target {
				t.cancel()
			}
		}
		if disconnect := s.onDisconnect; disconnect != nil {
			notify = func() { disconnect(target) }
		}
	}
	if err != nil {
		return notify, ErrSave
	}
	return notify, nil
}

// A verified former member may receive only its own signed removal.
func (x *Removal) Error() string { return "group_removed" }

func (s *Store) AcceptRemoval(x Removal) error {
	s.mu.Lock()
	r, err := s.read()
	if err == nil && r.beforeMigrationSend() {
		defer s.mu.Unlock()
		old := r.Previous.Roster
		if x.Node != s.node || x.Proof != keyID(r.proofSeed) || x.Version <= old.Version ||
			old.admissions()[x.MemberID] != x.Joined || !x.valid(old) {
			return ErrResultProof
		}
		return s.stopBeforeSend(r)
	}
	if err != nil || r == nil || r.Format != 2 || len(r.MemberSeed) != ed25519.SeedSize {
		s.mu.Unlock()
		return ErrUnavailable
	}
	if r.SuccessionConflict != nil {
		s.mu.Unlock()
		return ErrSuccessionConflict
	}
	if r.Revocation != nil {
		s.mu.Unlock()
		if bytes.Equal(r.Revocation.Signature, x.Signature) && x.valid(r.Roster) {
			return nil
		}
		return ErrResultProof
	}
	if r.Transfer != nil && len(r.Transfer.Release) > 0 && !r.acceptsSuccession(Roster{Transfers: x.Witness}) {
		s.mu.Unlock()
		return ErrResultProof
	}
	r.Results = nil
	r.Transfer = nil
	r.TransferSeq = nil
	r.SuccessionPending = nil
	r.Revocation = &x
	r.Sync = nil
	if !r.valid(s.node) {
		s.mu.Unlock()
		return ErrResultProof
	}
	err = s.write(r, false)
	for t := range s.transfers {
		t.cancel()
	}
	disconnect, notify := s.onDisconnect, s.onAdvance
	s.mu.Unlock()
	if disconnect != nil {
		disconnect("")
	}
	if err != nil {
		return ErrSave
	}
	if notify != nil {
		notify()
	}
	return nil
}

func (v Status) CanLeave() bool {
	return v.State == Removed || v.Transfer == nil && !v.SuccessionConflict && v.State == Active && v.Role == "member"
}

func (r *record) leaveMessage() []byte {
	return signedMessage("leave", struct {
		Roster     []byte
		Revocation *Removal
	}{r.Signature, r.Revocation})
}

// Leave is a local decision. Retain verifiable affiliation and the separate
// replica proof, but discard all authority and outstanding callbacks.
func (s *Store) Leave(id string, version uint64, member string, confirm bool) (Status, error) {
	s.mu.Lock()
	var disconnect func(string)
	defer func() {
		s.mu.Unlock()
		if disconnect != nil {
			disconnect("")
		}
	}()
	r, err := s.read()
	if err != nil {
		return Status{}, ErrUnavailable
	}
	v := r.status()
	if !confirm {
		return Status{}, ErrConfirm
	}
	if !v.CanLeave() || v.ID != id || v.Version != version || v.MemberID != member || s.joining != nil {
		return Status{}, ErrChanged
	}
	r.Results = nil
	r.TransferSeq = nil
	r.SuccessionPending = nil
	r.LeaveSignature = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), r.leaveMessage())
	r.MemberSeed, r.Sync, r.Delivery, r.LocalSignature = nil, nil, nil, nil
	if !r.valid(s.node) {
		return Status{}, ErrUnavailable
	}
	err = s.write(r, false)
	for t := range s.transfers {
		t.cancel()
	}
	disconnect = s.onDisconnect
	if err != nil {
		return Status{}, ErrSave
	}
	return r.status(), nil
}
