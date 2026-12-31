package group

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"github.com/tailscale/tailcat"
)

// SyncInfo is private. The signed roster (also carried by invitations) only
// carries a commitment. The addresses themselves include pre-shared keys.
type SyncInfo struct {
	SyncAddr   string `json:"sync_addr"`
	VerifyAddr string `json:"verify_addr"`
	Port       uint16 `json:"port"`
}

func (i SyncInfo) digest() string {
	h := sha256.Sum256(signedMessage("endpoints", i))
	return hex.EncodeToString(h[:])
}

func endpoint(raw string) *tailcat.ConnInfo {
	if len(raw) < 32 || len(raw) > 8192 {
		return nil
	}
	ci, err := tailcat.ParseAddr(tailcat.Addr(raw))
	if err != nil || ci.ServerPublic.IsZero() || ci.PresharedKey.IsZero() ||
		len(ci.Region) != 1 || ci.Region[0] == nil || len(ci.Region[0].Nodes) == 0 {
		return nil
	}
	for _, n := range ci.Region[0].Nodes {
		if n == nil {
			return nil
		}
	}
	return &ci
}

func validSyncInfo(info SyncInfo) bool {
	a, b := endpoint(info.SyncAddr), endpoint(info.VerifyAddr)
	return info.Port != 0 && a != nil && b != nil && !a.ServerPublic.Equal(b.ServerPublic) && !a.PresharedKey.Equal(b.PresharedKey)
}

func validDirectory(v Roster, entries map[string]SyncInfo) bool {
	if len(entries) != 0 && len(entries) != len(v.Members) {
		return false
	}
	seen := make(map[string]bool)
	for _, m := range v.Members {
		if len(entries) == 0 && m.Connection == "" {
			continue
		} // pre-transport records
		info, ok := entries[m.ID]
		if !ok || m.Connection != info.digest() || !validSyncInfo(info) {
			return false
		}
		for _, addr := range []string{info.SyncAddr, info.VerifyAddr} {
			id := endpoint(addr).ServerPublic.UntypedHexString()
			if seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	return true
}

// SetSyncInfo binds this daemon to its persisted service identities. Never
// silently replace addresses already signed by the group administrator.
func (s *Store) SetSyncInfo(info SyncInfo) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil || !validSyncInfo(info) {
		return ErrUnavailable
	}
	if r != nil && (r.status().State == Active && r.Format == 2 && r.Sync[keyID(r.MemberSeed)] != info ||
		r.Delivery != nil && r.Delivery.Sync != nil && *r.Delivery.Sync != info) {
		return ErrUnavailable
	}
	s.syncInfo = &info
	return nil
}

type SyncPeer struct {
	MemberID, Node string
	Info           SyncInfo
}

// A roster signature identifies the exact authorization snapshot, including
// the group, issuer, version, identities and all endpoint commitments.
type Network struct {
	HandoffPeer    string
	Paused         map[string]bool
	Self, Revision string
	Peers          []SyncPeer
}

func (s *Store) Network() Network {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil || !s.connected(r) {
		return Network{}
	}
	n := Network{Self: keyID(r.MemberSeed), Revision: hex.EncodeToString(r.Signature)}
	if x := r.transferView(n.Self); x != nil {
		n.HandoffPeer = x.Peer
	}
	for _, m := range r.Roster.Members {
		if m.ID != n.Self {
			n.Peers = append(n.Peers, SyncPeer{m.ID, m.Node, r.Sync[m.ID]})
			if r.successionError(m.ID) != nil || r.Pause != nil && (r.Pause.All || slices.Contains(r.Pause.Proofs, m.Proof)) {
				if n.Paused == nil {
					n.Paused = make(map[string]bool)
				}
				n.Paused[m.ID] = true
			}
		}
	}
	return n
}

func (s *Store) connected(r *record) bool {
	return r != nil && r.Format == 2 && len(r.LeaveSignature) == 0 && r.Revocation == nil && len(r.EndSignature) == 0 && s.syncInfo != nil && r.Sync[keyID(r.MemberSeed)] == *s.syncInfo
}

// Presentation binds both client keys to the exact member, recipient,
// challenge and administrator-signed directory, separately for each direction.
type Presentation struct {
	Prior              *priorGroup         `json:"prior_group,omitempty"`
	TransferSeq        uint64              `json:"transfer_seq,omitempty"`
	Transfer           *succession         `json:"transfer,omitempty"`
	SuccessionConflict *successionFork     `json:"succession_conflict,omitempty"`
	Acks               []removalAck        `json:"removal_acks,omitempty"`
	Roster             Roster              `json:"roster"`
	Signature          []byte              `json:"signature"`
	Sync               map[string]SyncInfo `json:"sync"`
	From               string              `json:"from"`
	To                 string              `json:"to"`
	VerifyKey          string              `json:"verify_key"`
	SyncKey            string              `json:"sync_key"`
	Challenge          string              `json:"challenge"`
	Nonce              string              `json:"nonce"`
	Proof              []byte              `json:"proof"`
}

func (p Presentation) message() []byte {
	p.Proof = nil
	return signedMessage("verify-membership", p)
}

func (s *Store) Present(remote, verifyKey, syncKey, challenge string) (Presentation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil || !s.connected(r) || remote == keyID(r.MemberSeed) || r.Sync[remote].Port == 0 || !validID(challenge) {
		return Presentation{}, ErrUnavailable
	}
	self := keyID(r.MemberSeed)
	if r.SuccessionConflict == nil {
		if err := s.acknowledge(r, self); err != nil {
			return Presentation{}, err
		}
	}
	p := Presentation{Acks: r.Acks, Roster: r.Roster, Signature: r.Signature, Sync: r.Sync, From: self, To: remote,
		SuccessionConflict: r.SuccessionConflict,
		VerifyKey:          verifyKey, SyncKey: syncKey, Challenge: challenge, Nonce: nonce()}
	if self == r.Roster.Admin && r.SuccessionConflict == nil {
		p.TransferSeq = r.TransferSeq[remote]
	}
	if x := r.transferView(self); x != nil && remote == x.Peer && r.SuccessionConflict == nil {
		// A previous rename may have completed just before an unsuccessful
		// directory sync. Confirm durability before sending the release.
		if x.Phase == "released" {
			if syncDir(s.dir) != nil {
				return Presentation{}, ErrSave
			}
			p.Prior = r.Prior
		}
		p.Transfer = r.Transfer
	}
	p.Proof = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), p.message())
	return p, nil
}

// OnAdvance reports a durably adopted roster or new removal receipts.
// The callback runs after the membership lock has been released.
func (s *Store) OnAdvance(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onAdvance = fn
}

// Accept verifies against the locally trusted administrator, never a key
// chosen by the sender. Only a still-current peer can learn our newer
// roster. It must then retry verification before receiving a grant.
func (s *Store) Accept(p Presentation, verifyKey, challenge string) (string, error) {
	s.mu.Lock()
	var notify func()
	var disconnect func(string)
	var removed []Removal
	defer func() {
		s.mu.Unlock()
		if disconnect != nil {
			for _, x := range removed {
				disconnect(x.MemberID)
			}
			s.mu.Lock()
			s.applying--
			s.mu.Unlock()
		}
		if notify != nil {
			notify()
		}
	}()
	r, err := s.read()
	if err == nil && r.beforeMigrationSend() {
		// Inspect only public proof of a fork. No former peer can
		// install its directory or regain access during the drain.
		old := r.Previous
		h := rosterEvidence{p.Roster, p.Signature}
		if p.VerifyKey == verifyKey && p.Challenge == challenge && verify(p.From, p.message(), p.Proof) &&
			h.validHistory() && h.conflicts(rosterEvidence{old.Roster, old.Signature}) {
			if err := s.stopBeforeSend(r); err != nil {
				return "", err
			}
		}
		return "", ErrResultProof
	}
	if err != nil || !s.connected(r) || p.Roster.ID != r.Roster.ID ||
		p.To != keyID(r.MemberSeed) || p.From == p.To || p.VerifyKey != verifyKey || !validPublic(verifyKey) ||
		!validPublic(p.SyncKey) || p.SyncKey == verifyKey || p.Challenge != challenge || !validID(challenge) || !validID(p.Nonce) ||
		!verify(p.From, p.message(), p.Proof) || p.Sync[p.From].Port == 0 {
		return "", ErrResultProof
	}
	if p.Prior != nil && (p.Transfer == nil || len(p.Transfer.Release) == 0 ||
		p.Transfer.From != p.From || p.Transfer.To != p.To) {
		return "", ErrResultProof
	}
	if r.SuccessionConflict != nil {
		return "", ErrSuccessionConflict
	}
	next := *r
	next.SuccessionPending = nil
	// Local delivery receipts may be newer than a stale peer's presentation.
	// Validate the offered roster independently, retaining our own receipts
	// on every durable advance.
	next.Results, next.Acks, next.Transfer, next.TransferSeq = nil, nil, nil, nil
	next.Roster, next.Signature, next.Sync = p.Roster, p.Signature, p.Sync
	if next.Delivery != nil {
		// A rejected candidate must not change the issuer in r. The
		// original local signature is still needed to persist a hold.
		delivery := *r.Delivery
		next.Delivery = &delivery
		next.preserveIssuer(r.Roster.Admin, s.node)
	}
	if !next.valid(s.node) || !s.connected(&next) {
		step, missing := r.missingStep(p)
		if !missing {
			return "", ErrResultProof
		}
		if _, held := r.SuccessionPending[p.From]; held {
			return "", ErrSuccessionPending
		}
		if r.SuccessionPending == nil {
			r.SuccessionPending = make(map[string]succession)
		}
		r.SuccessionPending[p.From] = step
		notify = s.onAdvance
		return "", s.blockSuccession(r, p.From)
	}
	if fork := r.fork(p); fork != nil {
		r.SuccessionPending, r.SuccessionConflict = nil, fork
		notify = s.onAdvance
		return "", s.blockSuccession(r, p.From)
	}
	if p.SuccessionConflict != nil {
		return "", ErrResultProof
	}
	advance := !bytes.Equal(r.Signature, next.Signature)
	if advance {
		lo, hi := r.Roster, p.Roster
		if lo.Version > hi.Version {
			lo, hi = hi, lo
		}
		if !hi.extends(lo) {
			// A fully verified, competing snapshot cannot advance the
			// directory, but it invalidates the pending migration.
			if w := s.migration; w != nil && w.issuer == "" &&
				(rosterEvidence{p.Roster, p.Signature}).conflicts(w.claim.History) {
				w.withdraw = true
				s.closeMigration()
				notify = s.onAdvance
			}
			return "", ErrResultProof
		}
		if p.Roster.Version < r.Roster.Version {
			if x := r.Roster.removal(p.From); x != nil {
				return "", r.Roster.removalProof(x)
			}
			return "", nil
		}
		if !r.acceptsSuccession(hi) {
			return "", ErrResultProof
		}
		removed = hi.Removals[len(lo.Removals):]
	}
	next.Results, next.Acks = r.Results, r.Acks
	for _, x := range removed {
		next.dropAcks(x.MemberID)
	}
	if !advance {
		next.Transfer, next.TransferSeq = r.Transfer, r.TransferSeq
	}
	next.SuccessionPending = r.SuccessionPending
	if advance {
		next.resolveSuccession()
	}
	changed := false
	if len(next.SuccessionPending) == 0 {
		changed, err = next.receiveHandoff(p)
		if err != nil {
			return "", err
		}
		if next.Roster.Admin != p.Roster.Admin {
			next.preserveIssuer(p.Roster.Admin, s.node)
		}
	}
	if next.mergeAcks(p.Acks) || advance || changed {
		if !next.valid(s.node) {
			return "", ErrResultProof
		}
		err = s.write(&next, false)
		if len(removed) > 0 && s.onDisconnect != nil {
			disconnect = s.onDisconnect
			s.applying++
		}
		for _, x := range removed {
			for t := range s.transfers {
				if t.member == x.MemberID {
					t.cancel()
				}
			}
		}
		if err != nil {
			return "", ErrSave
		}
		notify = s.onAdvance
	}
	if err := next.successionError(p.From); err != nil {
		return "", err
	}
	if !bytes.Equal(next.Signature, p.Signature) {
		return "", nil
	}
	return hex.EncodeToString(p.Signature), nil
}
