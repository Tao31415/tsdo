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
	if r != nil && (r.Format == 2 && r.Sync[keyID(r.MemberSeed)] != info ||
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
	for _, m := range r.Roster.Members {
		if m.ID != n.Self {
			n.Peers = append(n.Peers, SyncPeer{m.ID, m.Node, r.Sync[m.ID]})
			if r.Pause != nil && (r.Pause.All || slices.Contains(r.Pause.Proofs, m.Proof)) {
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
	return r != nil && r.Format == 2 && len(r.EndSignature) == 0 && s.syncInfo != nil && r.Sync[keyID(r.MemberSeed)] == *s.syncInfo
}

// Presentation binds both client keys to the exact member, recipient,
// challenge and administrator-signed directory, separately for each direction.
type Presentation struct {
	Roster    Roster              `json:"roster"`
	Signature []byte              `json:"signature"`
	Sync      map[string]SyncInfo `json:"sync"`
	From      string              `json:"from"`
	To        string              `json:"to"`
	VerifyKey string              `json:"verify_key"`
	SyncKey   string              `json:"sync_key"`
	Challenge string              `json:"challenge"`
	Nonce     string              `json:"nonce"`
	Proof     []byte              `json:"proof"`
}

func (p Presentation) message() []byte {
	p.Proof = nil
	return signedMessage("verify-membership", p)
}

func (s *Store) Present(remote, verifyKey, syncKey, challenge string) (Presentation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil || !s.connected(r) || r.Sync[remote].Port == 0 || remote == keyID(r.MemberSeed) || !validID(challenge) {
		return Presentation{}, ErrUnavailable
	}
	p := Presentation{Roster: r.Roster, Signature: r.Signature, Sync: r.Sync, From: keyID(r.MemberSeed), To: remote,
		VerifyKey: verifyKey, SyncKey: syncKey, Challenge: challenge, Nonce: nonce()}
	p.Proof = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), p.message())
	return p, nil
}

// OnAdvance registers a local notification for a durably adopted peer roster.
// The callback runs after the membership lock has been released.
func (s *Store) OnAdvance(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onAdvance = fn
}

// Accept verifies against the locally trusted administrator, never a key
// chosen by the sender. Only additive extensions are implemented. A verified
// older peer can learn our newer roster, but gets no grant until it retries.
func (s *Store) Accept(p Presentation, verifyKey, challenge string) (string, error) {
	s.mu.Lock()
	var notify func()
	defer func() {
		s.mu.Unlock()
		if notify != nil {
			notify()
		}
	}()
	r, err := s.read()
	if err != nil || !s.connected(r) || p.Roster.ID != r.Roster.ID || p.Roster.Admin != r.Roster.Admin ||
		p.To != keyID(r.MemberSeed) || p.From == p.To || p.VerifyKey != verifyKey || !validPublic(verifyKey) ||
		!validPublic(p.SyncKey) || p.SyncKey == verifyKey || p.Challenge != challenge || !validID(challenge) || !validID(p.Nonce) ||
		!verify(p.From, p.message(), p.Proof) || p.Sync[p.From].Port == 0 {
		return "", ErrResultProof
	}
	next := *r
	// Local delivery receipts may be newer than a stale peer's presentation.
	// Validate the offered roster independently, retaining our own receipts
	// on every durable advance.
	next.Results = nil
	next.Roster, next.Signature, next.Sync = p.Roster, p.Signature, p.Sync
	if next.Delivery != nil {
		next.signLocal(s.node)
	}
	if !next.valid(s.node) || !s.connected(&next) {
		return "", ErrResultProof
	}
	if !bytes.Equal(r.Signature, next.Signature) {
		lo, hi := r.Roster, p.Roster
		if lo.Version > hi.Version {
			lo, hi = hi, lo
		}
		if len(hi.Members) <= len(lo.Members) || hi.Version-lo.Version != uint64(len(hi.Members)-len(lo.Members)) || hi.Node != lo.Node || hi.Proof != lo.Proof ||
			!slices.Equal(lo.Members, hi.Members[:len(lo.Members)]) {
			return "", ErrResultProof
		}
		if p.Roster.Version < r.Roster.Version {
			return "", nil
		}
		next.Results = r.Results
		if s.write(&next, false) != nil {
			return "", ErrSave
		}
		notify = s.onAdvance
	}
	return hex.EncodeToString(p.Signature), nil
}
