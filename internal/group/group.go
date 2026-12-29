// Package group owns the local replica's membership, separate from the op log.
package group

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
)

const (
	Independent = "independent"
	Active      = "active"
	Unavailable = "unavailable"
	Admin       = "admin"
)

var (
	ErrUnavailable = errors.New("group_unavailable")
	ErrChanged     = errors.New("group_changed")
	ErrConfirm     = errors.New("group_confirm")
	ErrExists      = errors.New("group_exists")
	ErrSave        = errors.New("group_save")
)

// Status is the public view. Never expose stored credentials to clients.
type Status struct {
	State         string   `json:"state"`
	PreviousGroup bool     `json:"previous_group,omitempty"`
	ID            string   `json:"id,omitempty"`
	Version       uint64   `json:"version,omitempty"`
	Role          string   `json:"role,omitempty"`
	MemberID      string   `json:"member_id,omitempty"`
	Members       []Member `json:"members,omitempty"`
}

func (v Status) CanEnd() bool {
	return v.State == Active && v.Role == Admin && len(v.Members) == 1 && v.Members[0].ID == v.MemberID
}

type Member struct {
	ID   string `json:"id"`
	Node string `json:"node"`
	Role string `json:"role"`
}

// The daemon holds the directory lease. Serialize each read/check/commit
// here as well, since different clients can use the same daemon.
type Store struct {
	mu        sync.Mutex
	dir, node string
}

func New(dir, node string) *Store {
	return &Store{dir: dir, node: node}
}

func (s *Store) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return Status{State: Unavailable}
	}
	return r.status()
}

func (r *record) status() Status {
	if r == nil {
		return Status{State: Independent}
	}
	if len(r.EndSignature) != 0 {
		return Status{State: Independent, PreviousGroup: true}
	}
	v := r.Roster
	return Status{State: Active, ID: v.ID, Version: v.Version, Role: Admin,
		MemberID: v.Admin, Members: []Member{{ID: v.Admin, Node: v.Node, Role: Admin}}}
}

func (s *Store) Create() (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.read()
	if err != nil {
		return Status{}, ErrUnavailable
	}
	if old.status().State == Active {
		return Status{}, ErrExists
	}

	// The member key signs the initial roster as its sole administrator.
	// The independent proof key can identify this replica, never authorize it.
	member, signer, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Status{}, ErrSave
	}
	var proof ed25519.PublicKey
	var secret ed25519.PrivateKey
	if old == nil {
		proof, secret, err = ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return Status{}, ErrSave
		}
	} else {
		secret = ed25519.NewKeyFromSeed(old.proofSeed)
		proof = secret.Public().(ed25519.PublicKey)
	}
	var id [16]byte
	rand.Read(id[:])
	v := roster{ID: hex.EncodeToString(id[:]), Version: 1, Node: s.node,
		Admin: hex.EncodeToString(member), Proof: hex.EncodeToString(proof)}
	r := &record{Format: 1, Roster: v, Signature: ed25519.Sign(signer, v.message()),
		MemberSeed: signer.Seed(), proofSeed: secret.Seed()}
	if err := s.write(r, old == nil); err != nil {
		return Status{}, ErrSave
	}
	return r.status(), nil
}

// End only the exact single-member group the user saw when confirming.
func (s *Store) End(id string, version uint64, confirm bool) (Status, error) {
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
	if !v.CanEnd() || v.ID != id || v.Version != version {
		return Status{}, ErrChanged
	}
	// Retain proof of the previous affiliation, but discard the authority
	// to sign as this member. An absent key alone is not evidence of ending.
	r.EndSignature = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), r.endMessage())
	r.MemberSeed = nil
	if err := s.write(r, false); err != nil {
		return Status{}, ErrSave
	}
	return r.status(), nil
}
