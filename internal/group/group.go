// Package group owns the local replica's membership, separate from the op log.
package group

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"
)

const (
	Independent = "independent"
	Active      = "active"
	Removed     = "removed"
	Unavailable = "unavailable"
	Admin       = "admin"
)

var (
	ErrUnavailable        = errors.New("group_unavailable")
	ErrChanged            = errors.New("group_changed")
	ErrConfirm            = errors.New("group_confirm")
	ErrExists             = errors.New("group_exists")
	ErrSave               = errors.New("group_save")
	ErrInvite             = errors.New("group_invitation")
	ErrInviteUsed         = errors.New("group_invitation_used")
	ErrInviteExpired      = errors.New("group_invitation_expired")
	ErrInviteCancelled    = errors.New("group_invitation_cancelled")
	ErrInviteOffline      = errors.New("group_invitation_offline")
	ErrAlreadyGrouped     = errors.New("group_already_grouped")
	ErrJoinPending        = errors.New("group_join_pending")
	ErrJoinChanged        = errors.New("group_join_changed")
	ErrResultGone         = errors.New("group_result_gone")
	ErrResultProof        = errors.New("group_result_proof")
	ErrSourceConflict     = errors.New("source_conflict")
	ErrSuccessionPending  = errors.New("group_succession_pending")
	ErrSuccessionConflict = errors.New("group_succession_conflict")
	ErrNotAdmin           = errors.New("group_not_admin")
)

// Status is the public view. Never expose stored credentials to clients.
type Status struct {
	MigrationResidual  string            `json:"migration_residual,omitempty"`
	Migration          *MigrationStatus  `json:"migration,omitempty"`
	MigrationPending   bool              `json:"migration_pending,omitempty"`
	CanHostMigration   bool              `json:"can_host_migration,omitempty"`
	CanMigrate         bool              `json:"can_migrate,omitempty"`
	RebuildRevision    string            `json:"rebuild_revision,omitempty"`
	Rebuilt            bool              `json:"rebuilt,omitempty"`
	Transfer           *AdminTransfer    `json:"transfer,omitempty"`
	RejoinBlocked      bool              `json:"rejoin_blocked,omitempty"`
	SuccessionPending  bool              `json:"succession_pending,omitempty"`
	SuccessionConflict bool              `json:"succession_conflict,omitempty"`
	Removals           []RemovalProgress `json:"removals,omitempty"`
	Left               bool              `json:"left,omitempty"`
	LastRemoval        uint64            `json:"last_removal,omitempty"`
	PausedAll          bool              `json:"paused_all,omitempty"`
	State              string            `json:"state"`
	Nearby             *Nearby           `json:"nearby,omitempty"`
	NearbyError        string            `json:"nearby_error,omitempty"`
	PendingJoin        string            `json:"pending_join,omitempty"`
	AckPending         bool              `json:"ack_pending,omitempty"`
	PreviousGroup      bool              `json:"previous_group,omitempty"`
	ID                 string            `json:"id,omitempty"`
	Version            uint64            `json:"version,omitempty"`
	Role               string            `json:"role,omitempty"`
	MemberID           string            `json:"member_id,omitempty"`
	Members            []Member          `json:"members,omitempty"`
}

func (v Status) CanEnd() bool {
	return v.CanInvite() && len(v.Members) == 1 && v.Members[0].ID == v.MemberID
}

func (v Status) CanInvite() bool {
	return v.Transfer == nil && !v.SuccessionPending && !v.SuccessionConflict && v.State == Active && v.Role == Admin && len(v.Members) >= 1
}

type Member struct {
	SuccessionPending bool   `json:"succession_pending,omitempty"`
	Unconfirmed       bool   `json:"unconfirmed,omitempty"`
	Paused            bool   `json:"paused,omitempty"`
	ID                string `json:"id"`
	Node              string `json:"node"`
	Role              string `json:"role"`
}

// The daemon holds the directory lease. Serialize each read/check/commit
// here as well, since different clients can use the same daemon.
type Store struct {
	guard        func() (func(bool), error)
	migration    *migration
	applying     int // roster changes still disconnecting peers outside mu
	pauseMu      sync.Mutex
	transfers    map[*transfer]struct{}
	mu           sync.Mutex
	dir, node    string
	clock        func() time.Time
	joining      *JoinAttempt
	window       *window
	nearbyError  string
	invites      map[string]invitationRecord
	challenges   map[string]challenge
	reschedule   chan struct{}
	syncInfo     *SyncInfo
	onAdvance    func()
	onDisconnect func(string)
	onRebuild    func() error
}

func New(dir, node string) *Store {
	return NewWithClock(dir, node, time.Now)
}

// NewWithClock uses the same clock for invitation and result deadlines.
func NewWithClock(dir, node string, clock func() time.Time) *Store {
	return &Store{dir: dir, node: node, clock: clock, invites: make(map[string]invitationRecord),
		challenges: make(map[string]challenge), reschedule: make(chan struct{}, 1)}
}

func (s *Store) now() time.Time {
	if s.clock != nil {
		return s.clock().UTC()
	}
	return time.Now().UTC()
}

func (s *Store) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return Status{State: Unavailable}
	}
	v := r.status()
	v.NearbyError = s.nearbyError
	if m := s.currentMigration(r); m != nil {
		copy := m.MigrationStatus
		v.Migration = &copy
	}
	if w := s.currentWindow(); w != nil {
		copy := w.Nearby
		v.Nearby = &copy
	}
	return v
}

func (r *record) status() Status {
	if r == nil || r.Format == standalone {
		v := Status{State: Independent}
		if r != nil && r.Delivery != nil {
			v.PendingJoin = keyID(r.MemberSeed)
			v.MigrationPending = r.Delivery.Migration
			v.PreviousGroup = r.Previous != nil
		}
		return v
	}
	if len(r.LeaveSignature) != 0 {
		v := Status{State: Independent, PreviousGroup: true, Left: true, RejoinBlocked: len(r.Conflicts) != 0}
		if m := r.MigrationReturn; m != nil {
			v.ID, v.Version, v.MemberID = r.Roster.ID, r.Roster.Version, m.Original
			v.CanMigrate = r.canMigrate()
			if m.Uncertain {
				v.MigrationResidual = m.Last.Member
			}
		}
		return v
	}
	if len(r.EndSignature) != 0 {
		return Status{State: Independent, PreviousGroup: true}
	}
	v := r.Roster
	members := r.members()
	public := make([]Member, 0, len(members))
	role, memberID := "", ""
	if len(r.MemberSeed) == ed25519.SeedSize {
		memberID = hex.EncodeToString(ed25519.NewKeyFromSeed(r.MemberSeed).Public().(ed25519.PublicKey))
	}
	if x := r.Revocation; x != nil {
		return Status{State: Removed, RejoinBlocked: len(r.Conflicts) != 0, AckPending: r.Delivery != nil, ID: v.ID, Version: x.Version, MemberID: memberID, LastRemoval: x.Version}
	}
	var last uint64
	var progress []RemovalProgress
	pending := make(map[string]bool)
	released := r.Transfer != nil && len(r.Transfer.Release) > 0
	if memberID == v.Admin && !released && len(v.Removals) > 0 {
		last = v.Removals[len(v.Removals)-1].Version
		progress = r.progress(v.admissions())
		for _, c := range progress[len(progress)-1].Confirmations {
			pending[c.MemberID] = c.Version == 0
		}
	}
	for _, m := range members {
		_, missing := r.SuccessionPending[m.ID]
		public = append(public, Member{SuccessionPending: missing, ID: m.ID, Node: m.Node, Role: m.Role, Unconfirmed: pending[m.ID], Paused: r.Pause != nil && slices.Contains(r.Pause.Proofs, m.Proof)})
		if m.ID == memberID {
			role = m.Role
			if released {
				role = "member"
				public[len(public)-1].Role = role
			}
		}
	}
	var revision string
	if role == "member" || r.SuccessionConflict != nil {
		revision = r.rebuildRevision()
	}
	return Status{State: Active, CanHostMigration: r.canHostMigration(), CanMigrate: r.canMigrate(), RebuildRevision: revision, Rebuilt: r.Prior != nil, Transfer: r.transferView(memberID), Removals: progress, LastRemoval: last, PausedAll: r.Pause != nil && r.Pause.All, ID: v.ID, Version: v.Version, Role: role,
		MemberID: memberID, Members: public, AckPending: r.Delivery != nil,
		SuccessionPending: len(r.SuccessionPending) != 0, SuccessionConflict: r.SuccessionConflict != nil}
}

func (s *Store) Create() (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.read()
	if err != nil {
		return Status{}, ErrUnavailable
	}
	vOld := old.status()
	if s.currentWindow() != nil && s.joining != nil || s.currentMigration(old) != nil {
		return Status{}, ErrWindowBusy
	}
	if s.joining != nil || vOld.PendingJoin != "" {
		return Status{}, ErrJoinPending
	}
	if vOld.State != Independent {
		return Status{}, ErrExists
	}

	r, err := s.newGroup(old, nonce())
	if err != nil || s.write(r, old == nil) != nil {
		return Status{}, ErrSave
	}
	s.closeWindow()
	s.nearbyError = ""
	clear(s.invites)
	return r.status(), nil
}

func (s *Store) newGroup(old *record, id string) (*record, error) {
	// The member key signs the initial roster as its sole administrator.
	// The independent proof key can identify this replica, never authorize it.
	member, signer, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, ErrSave
	}
	var proof ed25519.PublicKey
	var secret ed25519.PrivateKey
	if old == nil {
		proof, secret, err = ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, ErrSave
		}
	} else {
		secret = ed25519.NewKeyFromSeed(old.proofSeed)
		proof = secret.Public().(ed25519.PublicKey)
	}
	v := roster{ID: id, Version: 1, Node: s.node,
		Admin: hex.EncodeToString(member), Proof: hex.EncodeToString(proof)}
	r := &record{Format: 1, Roster: v, Signature: ed25519.Sign(signer, v.message()),
		MemberSeed: signer.Seed(), proofSeed: secret.Seed()}
	return r, nil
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
	r.Delivery, r.LocalSignature, r.Results = nil, nil, nil
	r.EndSignature = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), r.endMessage())
	r.MemberSeed = nil
	r.Sync = nil
	if err := s.write(r, false); err != nil {
		return Status{}, ErrSave
	}
	s.closeWindow()
	s.nearbyError = ""
	clear(s.invites)
	return r.status(), nil
}

// SetWriteGuard is configured once before the network and expiry worker
// start. Acquiring the guard must not call back into the membership store.
func (s *Store) SetWriteGuard(guard func() (func(bool), error)) { s.guard = guard }

func (s *Store) ReserveWrite() (func(bool), error) {
	if s == nil || s.guard == nil {
		return func(bool) {}, nil
	}
	return s.guard()
}
