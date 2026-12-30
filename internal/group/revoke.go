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
	Version   uint64 `json:"version"`
	MemberID  string `json:"member_id"`
	Node      string `json:"node"`
	Proof     string `json:"proof"`
	Joined    uint64 `json:"joined"`
	Signature []byte `json:"signature"`
}

func (x Removal) message(groupID string) []byte {
	x.Signature = nil
	return signedMessage("member-removal", struct {
		Group   string
		Removal Removal
	}{groupID, x})
}

func (x Removal) valid(v Roster) bool {
	return x.Joined > 1 && x.Version > x.Joined && validPublic(x.MemberID) && validPublic(x.Proof) &&
		x.MemberID != v.Admin && opstore.ValidNode(x.Node) && verify(v.Admin, x.message(v.ID), x.Signature)
}

func (v Roster) removal(id string) *Removal {
	for i := range v.Removals {
		if v.Removals[i].MemberID == id {
			return &v.Removals[i]
		}
	}
	return nil
}

// Admissions reconstructs the version in which each currently retained
// identity was added. A removal occupies its version and its original join
// version, which makes the relation stable across skipped roster versions.
func (v Roster) admissions() map[string]uint64 {
	if len(v.Members) == 0 || v.Members[0].ID != v.Admin || v.Version != uint64(len(v.Members)+2*len(v.Removals)) {
		return nil
	}
	added := make(map[string]uint64, len(v.Members)+len(v.Removals))
	occupied := make(map[uint64]bool)
	var last uint64
	for _, x := range v.Removals {
		if x.Version <= last || x.Version > v.Version || x.Joined <= 1 || x.Joined >= x.Version || occupied[x.Version] || occupied[x.Joined] || added[x.MemberID] != 0 || !x.valid(v) {
			return nil
		}
		last = x.Version
		occupied[x.Version], occupied[x.Joined] = true, true
		added[x.MemberID] = x.Joined
	}
	version := uint64(1)
	for _, m := range v.Members {
		if added[m.ID] != 0 {
			return nil
		}
		for occupied[version] {
			version++
		}
		added[m.ID] = version
		version++
	}
	return added
}

// extends accepts a newer signed roster when every identity still known to
// the caller keeps its admission version or has an explicit later removal.
func (hi Roster) extends(lo Roster) bool {
	if hi.ID != lo.ID || hi.Admin != lo.Admin || hi.Node != lo.Node || hi.Proof != lo.Proof ||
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
		if after[m.ID] <= lo.Version && !slices.Contains(lo.Members, m) {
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
	var member RosterMember
	for _, m := range r.Roster.Members {
		if m.ID == target {
			member = m
			break
		}
	}
	joined := r.Roster.admissions()[target]
	x := Removal{Version: version + 1, MemberID: target, Node: member.Node, Proof: member.Proof, Joined: joined}
	signer := ed25519.NewKeyFromSeed(r.MemberSeed)
	x.Signature = ed25519.Sign(signer, x.message(id))
	next := r.Roster
	next.Version = x.Version
	next.Removals = append(slices.Clone(next.Removals), x)
	next.Members = slices.DeleteFunc(slices.Clone(next.Members), func(m RosterMember) bool { return m.ID == target })
	delete(r.Sync, target)
	r.dropAcks(target)
	r.Roster = next
	r.Signature = ed25519.Sign(signer, next.message())
	if !r.valid(s.node) {
		s.mu.Unlock()
		return Status{}, ErrUnavailable
	}
	// A directory sync error can follow a successful atomic replacement.
	// Invalidate the old connection even when publication is uncertain.
	err = s.write(r, false)
	for transfer := range s.transfers {
		if transfer.member == target {
			transfer.cancel()
		}
	}
	notify := s.onDisconnect
	view := r.status()
	s.closeWindow()
	clear(s.invites)
	s.mu.Unlock()
	if notify != nil {
		notify(target)
	}
	if err != nil {
		return Status{}, ErrSave
	}
	return view, nil
}

// A verified former member may receive only its own signed removal.
func (x *Removal) Error() string { return "group_removed" }

func (s *Store) AcceptRemoval(x Removal) error {
	s.mu.Lock()
	r, err := s.read()
	if err != nil || r == nil || r.Format != 2 || len(r.MemberSeed) != ed25519.SeedSize {
		s.mu.Unlock()
		return ErrUnavailable
	}
	if r.Revocation != nil {
		s.mu.Unlock()
		if bytes.Equal(r.Revocation.Signature, x.Signature) && x.valid(r.Roster) {
			return nil
		}
		return ErrResultProof
	}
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
	return v.State == Removed || v.State == Active && v.Role == "member"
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
