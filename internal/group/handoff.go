package group

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
)

var ErrTransferOffline = errors.New("group_transfer_offline")

// AdminTransfer is the local view. No signatures or peer endpoints leave
// the membership store in the local API.
type AdminTransfer struct {
	ID    string `json:"id"`
	Peer  string `json:"peer"`
	Phase string `json:"phase"`
}

// Each signature covers the exact earlier signatures. The offer and the
// decision cannot authorize a new roster. Only release and receipt together
// constitute a completed succession. Base commits to the last old roster.
type succession struct {
	PriorDigest string `json:"prior_digest,omitempty"`
	ID          string `json:"id"`
	Version     uint64 `json:"version"`
	From        string `json:"from"`
	To          string `json:"to"`
	Base        string `json:"base"`
	Offer       []byte `json:"offer"`
	Declined    bool   `json:"declined,omitempty"`
	Decision    []byte `json:"decision,omitempty"`
	Release     []byte `json:"release,omitempty"`
	Receipt     []byte `json:"receipt,omitempty"`
}

func (v Roster) digest() string {
	h := sha256.Sum256(v.message())
	return hex.EncodeToString(h[:])
}

func (x succession) message(group, phase string) []byte {
	switch phase {
	case "offer":
		x.Offer = nil
		x.Declined = false
		fallthrough
	case "decision":
		x.Decision = nil
		fallthrough
	case "release":
		x.Release = nil
		fallthrough
	case "receipt":
		x.Receipt = nil
	}
	return signedMessage("handoff-"+phase, struct {
		Group  string
		Change succession
	}{group, x})
}

func (x succession) valid(group string) bool {
	if !validID(x.ID) || x.From == x.To || !validPublic(x.To) || !validPublic(x.Base) || x.Version < 3 ||
		(x.PriorDigest != "" && !validPublic(x.PriorDigest)) ||
		!verify(x.From, x.message(group, "offer"), x.Offer) {
		return false
	}
	if len(x.Decision) == 0 {
		return !x.Declined && len(x.Release) == 0 && len(x.Receipt) == 0
	}
	if !verify(x.To, x.message(group, "decision"), x.Decision) {
		return false
	}
	if len(x.Release) == 0 {
		return len(x.Receipt) == 0
	}
	return !x.Declined && verify(x.From, x.message(group, "release"), x.Release) &&
		(len(x.Receipt) == 0 || verify(x.To, x.message(group, "receipt"), x.Receipt))
}

func (x succession) pending(v Roster, self string) bool {
	return x.From == v.Admin && x.Version == v.Version+1 && x.Base == v.digest() && len(x.Receipt) == 0 &&
		(self == x.From && (len(x.Decision) == 0 || len(x.Release) > 0) || self == x.To && len(x.Release) == 0) &&
		slices.ContainsFunc(v.Members, func(m RosterMember) bool { return m.ID == x.To && m.Role == "member" }) && x.valid(v.ID)
}

func (r *record) transferView(self string) *AdminTransfer {
	x := r.Transfer
	if x == nil {
		return nil
	}
	v := &AdminTransfer{ID: x.ID, Peer: x.From, Phase: "offered"}
	switch {
	case self == x.From:
		v.Peer, v.Phase = x.To, "preparing"
		if len(x.Release) > 0 {
			v.Phase = "released"
		}
	case x.Declined:
		v.Phase = "declined"
	case len(x.Decision) > 0:
		v.Phase = "accepted"
	}
	return v
}

// A roster version can see several proposals without any membership change.
// The administrator advances a counter for the selected peer only. Odd is
// open, even is closed. A release stays in the same round as its offer.
// Keep the last closed counter across restarts until the roster changes.
func (r *record) setTransferSeq(peer string, seq uint64) {
	if r.TransferSeq == nil {
		r.TransferSeq = make(map[string]uint64)
	}
	r.TransferSeq[peer] = seq
}

func (r *record) validTransferState() bool {
	if r.Transfer == nil && len(r.TransferSeq) == 0 {
		return true
	}
	if r.Format != 2 || r.returning() || len(r.EndSignature) != 0 {
		return false
	}
	self := keyID(r.MemberSeed)
	open := ""
	if r.Transfer != nil {
		if !r.Transfer.pending(r.Roster, self) || self == r.Transfer.From && r.Transfer.PriorDigest != r.Prior.digest() {
			return false
		}
		open = r.transferView(self).Peer
		if r.TransferSeq[open]%2 != 1 {
			return false
		}
	}
	for peer, seq := range r.TransferSeq {
		if seq == 0 || peer == self || seq%2 == 1 && peer != open ||
			self != r.Roster.Admin && peer != r.Roster.Admin ||
			!slices.ContainsFunc(r.Roster.Members, func(m RosterMember) bool { return m.ID == peer }) {
			return false
		}
	}
	return true
}

func (v Status) CanTransfer(action, target, id string) bool {
	if v.State != Active || target == "" || v.SuccessionConflict || v.SuccessionPending {
		return false
	}
	if action == "start" {
		return id == "" && v.CanRemove(target)
	}
	x := v.Transfer
	if x == nil || x.ID != id || x.Peer != target {
		return false
	}
	switch action {
	case "cancel":
		return x.Phase == "preparing"
	case "accept", "decline":
		return x.Phase == "offered"
	}
	return false
}

// ChangeAdmin records a local human decision only. The daemon verifies the
// intended peer live before starting or accepting. Recheck the exact selection
// after that round trip, serializing it with redemption, removal and leave.
func (s *Store) ChangeAdmin(id string, version uint64, action, target, request string, confirm bool) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !confirm {
		return Status{}, ErrConfirm
	}
	r, err := s.read()
	if err != nil {
		return Status{}, ErrUnavailable
	}
	v := r.status()
	if v.ID != id || v.Version != version || !v.CanTransfer(action, target, request) {
		return Status{}, ErrChanged
	}
	signer := ed25519.NewKeyFromSeed(r.MemberSeed)
	switch action {
	case "start":
		if err := r.checkTarget(target); err != nil {
			return Status{}, err
		}
		x := &succession{ID: nonce(), Version: version + 1, From: v.MemberID, To: target, Base: r.Roster.digest()}
		x.PriorDigest = r.preparePrior(s.node, s.now())
		x.Offer = ed25519.Sign(signer, x.message(id, "offer"))
		r.Transfer = x
		r.setTransferSeq(target, r.TransferSeq[target]+1)
	case "cancel":
		r.Transfer = nil
		r.setTransferSeq(target, r.TransferSeq[target]+1)
	case "accept", "decline":
		x := r.Transfer
		x.Declined = action == "decline"
		x.Decision = ed25519.Sign(signer, x.message(id, "decision"))
	}
	if !r.valid(s.node) {
		return Status{}, ErrUnavailable
	}
	err = s.write(r, false)
	if action == "start" {
		// Rename may have succeeded even on a directory sync error.
		s.closeWindow()
		clear(s.invites)
	}
	if err != nil {
		return Status{}, ErrSave
	}
	return r.status(), nil
}

// Handoff messages travel only between the selected pair inside fresh,
// mutually authenticated verification exchanges. Old decisions have no effect
// once an offer has been canceled or superseded.
func (r *record) receiveHandoff(p Presentation) (bool, error) {
	x := p.Transfer
	local := r.Transfer
	v := r.Roster
	if p.From == v.Admin {
		// The presentation signature covers this peer's sequence and roster.
		// A late empty reply is not a cancellation of a newer request.
		seq := r.TransferSeq[p.From]
		if p.TransferSeq < seq {
			return false, nil
		}
		if (p.TransferSeq%2 == 1) != (x != nil) {
			return false, ErrResultProof
		}
		if x == nil {
			if p.TransferSeq == seq {
				return false, nil
			}
			r.setTransferSeq(p.From, p.TransferSeq)
			r.Transfer = nil
			return true, nil
		}
		if x.To != p.To || !x.pending(v, p.From) {
			return false, ErrResultProof
		}
		same := local != nil && bytes.Equal(x.Offer, local.Offer)
		if p.TransferSeq == seq && !same {
			return false, ErrResultProof
		}
		if len(x.Release) == 0 {
			if same {
				return false, nil
			}
			r.setTransferSeq(p.From, p.TransferSeq)
			r.Transfer = x
			return true, nil
		}
		if p.TransferSeq != seq || !same || !bytes.Equal(local.Decision, x.Decision) {
			return false, ErrResultProof
		}
		if !r.acceptPrior(p) {
			return false, ErrResultProof
		}
		r.succeed(*x)
		return true, nil
	}
	if x == nil || local == nil || local.From != p.To || local.To != p.From || len(local.Release) > 0 ||
		!bytes.Equal(local.Offer, x.Offer) || len(x.Decision) == 0 {
		return false, nil
	}
	if !x.pending(v, p.From) || x.To != p.From || len(x.Release) != 0 {
		return false, ErrResultProof
	}
	if x.Declined {
		r.Transfer = nil
		r.setTransferSeq(p.From, r.TransferSeq[p.From]+1)
		return true, nil
	}
	// Present cannot expose this signature until Accept has committed the
	// frozen record. There is no local action that undoes this step.
	change := *x
	change.Release = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), change.message(v.ID, "release"))
	r.Transfer = &change
	return true, nil
}

func (r *record) succeed(x succession) {
	v := &r.Roster
	signer := ed25519.NewKeyFromSeed(r.MemberSeed)
	x.Receipt = ed25519.Sign(signer, x.message(v.ID, "receipt"))
	v.Transfers = append(v.Transfers, x)
	v.Version, v.Admin = x.Version, x.To
	for i, m := range v.Members {
		if m.ID == x.To {
			v.Members[i].Role = Admin
		}
		if m.ID == x.From {
			v.Members[i].Role = "member"
		}
	}
	r.Signature = ed25519.Sign(signer, v.message())
	r.Transfer = nil
	r.TransferSeq = nil
}

// Preserve the creator's node and proof and every admission slot. Roles
// change in place. Historical removals keep their original signing authority.
func (v Roster) adminAt(version uint64) string {
	admin := v.Admin
	for i := len(v.Transfers) - 1; i >= 0 && v.Transfers[i].Version > version; i-- {
		admin = v.Transfers[i].From
	}
	return admin
}

func (v Roster) validTransfers(joined map[string]uint64) bool {
	if len(v.Transfers) == 0 {
		return v.Members[0].ID == v.Admin
	}
	current := v.adminAt(1)
	if joined[current] != 1 {
		return false
	}
	last := uint64(1)
	for _, x := range v.Transfers {
		if x.From != current || x.Version <= last || x.Version > v.Version || len(x.Receipt) == 0 || !x.valid(v.ID) ||
			joined[x.To] == 0 || joined[x.To] >= x.Version {
			return false
		}
		for _, id := range []string{x.From, x.To} {
			if gone := v.removal(id); gone != nil && gone.Version <= x.Version {
				return false
			}
		}
		last, current = x.Version, x.To
	}
	return current == v.Admin
}

func (hi Roster) continues(lo Roster) bool {
	if len(hi.Transfers) < len(lo.Transfers) || hi.adminAt(lo.Version) != lo.Admin {
		return false
	}
	for i, x := range lo.Transfers {
		if !bytes.Equal(hi.Transfers[i].Receipt, x.Receipt) {
			return false
		}
	}
	for _, x := range hi.Transfers[len(lo.Transfers):] {
		if x.Version <= lo.Version || x.Version == lo.Version+1 && x.Base != lo.digest() {
			return false
		}
	}
	return true
}

// Only a matching receipt may retire our only durable copy of a release.
func (r *record) acceptsSuccession(hi Roster) bool {
	if keyID(r.MemberSeed) != r.Roster.Admin {
		return true
	}
	if r.Transfer == nil || len(r.Transfer.Release) == 0 || len(hi.Transfers) <= len(r.Roster.Transfers) {
		return false
	}
	x := hi.Transfers[len(r.Roster.Transfers)]
	return bytes.Equal(x.Release, r.Transfer.Release)
}
