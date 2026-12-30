package group

import (
	"crypto/ed25519"
	"crypto/sha256"
	"slices"
)

// RemovalProgress is the administrator's view. A missing version means
// no receipt has arrived, not that the member failed to apply the change.
type RemovalProgress struct {
	Version       uint64         `json:"version"`
	MemberID      string         `json:"member_id"`
	Confirmations []Confirmation `json:"confirmations"`
}

type Confirmation struct {
	MemberID string `json:"member_id"`
	Version  uint64 `json:"version,omitempty"`
}

// A relay must forward the original member signature. The recipient
// reconstructs the signed facts from its own administrator-signed roster.
type removalAck struct {
	MemberID  string `json:"member_id"`
	Removal   uint64 `json:"removal"`
	Version   uint64 `json:"version"`
	Signature []byte `json:"signature"`
}

type ackKey struct {
	member  string
	removal uint64
}

func (a removalAck) key() ackKey { return ackKey{a.MemberID, a.Removal} }

// A version can contain both an admission and a signed removal. Reconstruct
// the membership history from a validated roster, including admissions
// of since-removed members. Endpoint secrets and old directories play no
// part in this commitment. Each prefix stays stable across later changes.
type ackHistory struct {
	group    string
	current  map[string]uint64
	removals map[uint64][]byte
	prefix   [][]byte
}

func (v Roster) ackHistory(joined map[string]uint64) ackHistory {
	h := ackHistory{
		group:    v.ID,
		current:  make(map[string]uint64, len(v.Members)),
		removals: make(map[uint64][]byte, len(v.Removals)),
		prefix:   make([][]byte, v.Version+1),
	}
	admission := func(version uint64, id, node, proof string) {
		h.prefix[version] = signedMessage("admission", struct{ ID, Node, Proof string }{id, node, proof})
	}
	for _, m := range v.Members {
		admission(joined[m.ID], m.ID, m.Node, m.Proof)
		h.current[m.ID] = joined[m.ID]
	}
	for _, x := range v.Removals {
		admission(x.Joined, x.MemberID, x.Node, x.Proof)
	}
	// Fill every admission first. An identity introduced by a replacement
	// can have been retired in a later version. Commit to both changes.
	for _, x := range v.Removals {
		if x.Replaced {
			h.prefix[x.Version] = signedMessage("replacement", [][]byte{x.Signature, h.prefix[x.Version]})
		} else {
			h.prefix[x.Version] = signedMessage("removal", x.Signature)
		}
		h.removals[x.Version] = x.Signature
	}
	for _, x := range v.Transfers {
		h.prefix[x.Version] = signedMessage("succession", x.Receipt)
	}
	digest := sha256.New()
	for i := 1; i < len(h.prefix); i++ {
		digest.Write(h.prefix[i])
		h.prefix[i] = digest.Sum(nil)
	}
	return h
}

func (h ackHistory) message(a removalAck) []byte {
	return signedMessage("applied-removal", struct {
		Group, Member string
		Removal       []byte
		Version       uint64
		History       []byte
	}{h.group, a.MemberID, h.removals[a.Removal], a.Version, h.prefix[a.Version]})
}

func (h ackHistory) valid(a removalAck) bool {
	joined := h.current[a.MemberID]
	return joined != 0 && joined < a.Removal && h.removals[a.Removal] != nil &&
		a.Version >= a.Removal && a.Version < uint64(len(h.prefix)) &&
		verify(a.MemberID, h.message(a), a.Signature)
}

func (r *record) validAcks(joined map[string]uint64) bool {
	if len(r.Acks) == 0 {
		return true
	}
	h := r.Roster.ackHistory(joined)
	seen := make(map[ackKey]bool)
	for _, a := range r.Acks {
		if seen[a.key()] || !h.valid(a) {
			return false
		}
		seen[a.key()] = true
	}
	return true
}

func (r *record) ackVersions() map[ackKey]uint64 {
	versions := make(map[ackKey]uint64, len(r.Acks))
	for _, a := range r.Acks {
		versions[a.key()] = a.Version
	}
	return versions
}

// Keep one receipt per event and surviving member. A later removal retires
// that signer's progress but retains the exact membership change itself.
func (r *record) dropAcks(member string) {
	r.Acks = slices.DeleteFunc(r.Acks, func(a removalAck) bool { return a.MemberID == member })
}

func (r *record) mergeAcks(incoming []removalAck) bool {
	if len(incoming) == 0 || len(r.Roster.Removals) == 0 {
		return false
	}
	var h ackHistory
	known := r.ackVersions()
	self := keyID(r.MemberSeed)
	before := len(r.Acks)
	for _, a := range incoming {
		if a.MemberID == self || known[a.key()] != 0 {
			continue
		}
		if h.prefix == nil {
			h = r.Roster.ackHistory(r.Roster.admissions())
		}
		if !h.valid(a) {
			continue
		}
		r.Acks = append(r.Acks, a)
		known[a.key()] = a.Version
	}
	return len(r.Acks) > before
}

// Present holds s.mu. Never sign from the incoming presentation: re-read
// the persisted roster and wait for all disconnect callbacks to finish.
// This also covers a restart between adopting a roster and replying.
func (s *Store) acknowledge(r *record, self string) error {
	v := r.Roster
	if s.applying != 0 || self == v.Admin || len(v.Removals) == 0 {
		return nil
	}
	known := r.ackVersions()
	var h ackHistory
	var signer ed25519.PrivateKey
	before := len(r.Acks)
	for _, x := range v.Removals {
		if known[ackKey{self, x.Version}] != 0 {
			continue
		}
		if h.prefix == nil {
			h = v.ackHistory(v.admissions())
			signer = ed25519.NewKeyFromSeed(r.MemberSeed)
		}
		if h.current[self] >= x.Version || self == v.adminAt(x.Version) {
			continue
		}
		a := removalAck{MemberID: self, Removal: x.Version, Version: v.Version}
		a.Signature = ed25519.Sign(signer, h.message(a))
		r.Acks = append(r.Acks, a)
	}
	if len(r.Acks) > before && s.write(r, false) != nil {
		return ErrSave
	}
	return nil
}

func (r *record) progress(joined map[string]uint64) []RemovalProgress {
	known := r.ackVersions()
	var events []RemovalProgress
	for _, x := range r.Roster.Removals {
		event := RemovalProgress{Version: x.Version, MemberID: x.MemberID, Confirmations: []Confirmation{}}
		for _, m := range r.Roster.Members {
			if m.ID != r.Roster.Admin && m.ID != r.Roster.adminAt(x.Version) && joined[m.ID] < x.Version {
				event.Confirmations = append(event.Confirmations, Confirmation{m.ID, known[ackKey{m.ID, x.Version}]})
			}
		}
		events = append(events, event)
	}
	return events
}
