package group

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"tsdo/internal/opstore"
)

var (
	ErrMigration         = errors.New("group_migration")
	ErrMigrationProof    = errors.New("group_migration_proof")
	ErrMigrationRetained = errors.New("group_migration_retained")
	ErrMigrationWaiting  = errors.New("group_migration_waiting")
)

// The local UI gets a selection, never an address, roster proof or grant.
type MigrationStatus struct {
	Replace   string    `json:"replace,omitempty"`
	ID        string    `json:"id"`
	Request   string    `json:"request,omitempty"`
	Source    string    `json:"source"`
	Target    string    `json:"target"`
	Member    string    `json:"member,omitempty"`
	Approved  bool      `json:"approved,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

type migration struct {
	MigrationStatus
	entry    MigrationEntry
	claim    MigrationClaim
	proposal MigrationProposal
	issuer   string // host only
	seed     []byte // applicant only, for its fresh membership
	grant    *MigrationGrant
	withdraw bool // read only after done closes
	done     chan struct{}
}

// This capability reaches only an ephemeral verification listener. It
// carries neither the issuer's pairing address nor a sync destination.
type MigrationEntry struct {
	ID, Address, Admin, Target, Source, Digest string
	ExpiresAt                                  time.Time
}

func (s *Store) ParseMigration(input string) (MigrationEntry, error) {
	var e MigrationEntry
	if len(input) > 16384 {
		return e, ErrMigration
	}
	data, err := base64.RawURLEncoding.DecodeString(input)
	if err != nil || json.Unmarshal(data, &e) != nil {
		return e, ErrMigration
	}
	canonical, _ := json.Marshal(e)
	if !bytes.Equal(canonical, data) || !validID(e.ID) || !validPublic(e.Admin) ||
		!validID(e.Source) || !validID(e.Target) || e.Target == e.Source ||
		!validPublic(e.Digest) || endpoint(e.Address) == nil || !s.now().Before(e.ExpiresAt) ||
		e.ExpiresAt.After(s.now().Add(WindowTTL)) {
		return e, ErrMigration
	}
	return e, nil
}

func (r *record) canHostMigration() bool {
	if r == nil || r.Prior == nil || r.Prior.Fork != nil || r.Transfer != nil ||
		r.SuccessionConflict != nil || len(r.SuccessionPending) != 0 ||
		len(r.EndSignature) != 0 || r.returning() || keyID(r.MemberSeed) != r.Roster.Admin {
		return false
	}
	return r.Format == 1 || r.Format == 2
}

func (r *record) canMigrate() bool {
	return r != nil && r.Format == 2 && (!r.returning() || r.MigrationReturn != nil) && len(r.EndSignature) == 0 &&
		keyID(r.MemberSeed) != r.Roster.Admin && r.Transfer == nil &&
		r.SuccessionConflict == nil && len(r.SuccessionPending) == 0 && len(r.Conflicts) == 0
}

func (s *Store) closeMigration() {
	if w := s.migration; w != nil {
		close(w.done)
		s.migration = nil
	}
}

// Re-evaluate after every committed record change, including changes at
// the same version. A canceled transfer cannot resurrect an old approval.
func (s *Store) currentMigration(r *record) *migration {
	w := s.migration
	if w == nil {
		return nil
	}
	valid := false
	if w.issuer != "" {
		valid = r.canHostMigration() && r.Roster.ID == w.Target && normalizedRoster(r).digest() == w.entry.Digest
	} else {
		valid = r.matchesMigration(w.claim)
	}
	if !valid || !s.now().Before(w.ExpiresAt) {
		// A roster change or removal cancels the remote review. A
		// successful detach instead keeps the grant for redemption.
		w.withdraw = w.issuer == "" && !valid && (r == nil || r.Format != standalone)
		s.closeMigration()
		return nil
	}
	return w
}

func (s *Store) OpenMigration(shown Status, address, issuer string) (Invitation, <-chan struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil || !r.canHostMigration() || r.Roster.ID != shown.ID || r.Roster.Version != shown.Version ||
		s.currentWindow() != nil || s.currentMigration(r) != nil || s.syncInfo == nil ||
		endpoint(address) == nil || !validIssuer(issuer) || !strings.HasPrefix(issuer, "tailcat:") {
		return Invitation{}, nil, ErrMigration
	}
	e := MigrationEntry{nonce(), address, r.Roster.Admin, r.Roster.ID, r.Prior.History.Roster.ID,
		normalizedRoster(r).digest(), s.now().Add(WindowTTL)}
	data, _ := json.Marshal(e)
	w := &migration{MigrationStatus: MigrationStatus{ID: e.ID, Source: e.Source, Target: e.Target, ExpiresAt: e.ExpiresAt},
		entry: e, issuer: issuer, done: make(chan struct{})}
	s.migration = w
	return Invitation{Token: base64.RawURLEncoding.EncodeToString(data), ExpiresAt: e.ExpiresAt}, w.done, nil
}

// Use the store clock for both sides. A stale timer cannot affect a
// replacement window or cut short an invitation issued just before expiry.
func (s *Store) MigrationRemaining(done <-chan struct{}) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.migration; w != nil && w.done == done {
		return max(0, w.ExpiresAt.Sub(s.now()))
	}
	return 0
}

// Only the owner of the exact listener may retire its window.
func (s *Store) ExpireMigration(done <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.migration != nil && s.migration.done == done {
		s.closeMigration()
	}
}

// Both old keys sign the new public member key, the destination snapshot
// and the application nonce. The signed history contains commitments only.
type MigrationClaim struct {
	Return                                  *registration `json:",omitempty"`
	ID, Request, Node, Member, Proof, Fresh string
	History                                 rosterEvidence
	Membership, Replica                     []byte
}

func (c MigrationClaim) message(e MigrationEntry) []byte {
	c.Membership, c.Replica = nil, nil
	return signedMessage("migration-claim", struct {
		Entry MigrationEntry
		Claim MigrationClaim
	}{e, c})
}

func (h rosterEvidence) validHistory() bool {
	v := h.Roster
	return v.Version >= 2 && verify(v.Admin, v.message(), h.Signature) && v.checkedAdmissions() != nil
}

// Membership must be live in the applicant's signed roster and in the
// newest trusted history. Equal versions must be identical, even when
// both signatures are genuine.
func (c MigrationClaim) matches(h rosterEvidence) bool {
	v, old := c.History.Roster, h.Roster
	if v.ID != old.ID || !c.History.validHistory() || !h.validHistory() ||
		!slices.ContainsFunc(v.Members, func(m RosterMember) bool {
			return m.ID == c.Member && m.Node == c.Node && m.Proof == c.Proof && m.Role == "member"
		}) || old.removal(c.Member) != nil {
		return false
	}
	if v.Version == old.Version {
		return bytes.Equal(c.History.Signature, h.Signature)
	}
	if v.Version > old.Version {
		return v.extends(old)
	}
	return old.extends(v) && old.Admin != c.Member
}

func (c MigrationClaim) authentic(e MigrationEntry) bool {
	if c.ID != e.ID || !validID(c.Request) || !validPublic(c.Fresh) ||
		c.Fresh == c.Member || c.Fresh == c.Proof || !opstore.ValidNode(c.Node) ||
		c.History.Roster.ID != e.Source {
		return false
	}
	msg := c.message(e)
	membership := msg
	if c.Return != nil {
		membership = migrationAuthority(c.History.Signature, e.Target)
	}
	return verify(c.Member, membership, c.Membership) && verify(c.Proof, msg, c.Replica)
}

func (c MigrationClaim) valid(e MigrationEntry, r *record) bool {
	if !r.canHostMigration() || !c.authentic(e) ||
		slices.Contains(r.Prior.Conflicts, c.Proof) || slices.Contains(r.Conflicts, c.Proof) {
		return false
	}
	v := normalizedRoster(r)
	if _, ok := c.destination(v); !ok || !v.availableMemberKey(c.Fresh, c.Proof) {
		return false
	}
	for _, m := range c.History.Roster.Members {
		if c.Fresh == m.ID || c.Fresh == m.Proof {
			return false
		}
	}
	for _, x := range c.History.Roster.Removals {
		if c.Fresh == x.MemberID || c.Fresh == x.Proof {
			return false
		}
	}
	p := r.Prior
	if !c.matches(p.History) || p.Latest != nil && !c.matches(*p.Latest) {
		return false
	}
	best := c.History.Roster
	if p.Latest != nil && p.Latest.Roster.Version > best.Version {
		best = p.Latest.Roster
	}
	if p.History.Roster.Version > best.Version {
		best = p.History.Roster
	}
	for _, missing := range p.Pending {
		if !slices.ContainsFunc(best.Transfers, func(x succession) bool { return bytes.Equal(x.Receipt, missing.Receipt) }) {
			return false
		}
	}
	if x := p.Transfer; x != nil && len(x.Release) != 0 && best.Version > p.History.Roster.Version {
		if !slices.ContainsFunc(best.Transfers, func(step succession) bool { return bytes.Equal(step.Release, x.Release) }) {
			return false
		}
	}
	return true
}

// The founder proves the link to the previous group. A successor
// supplies that signed link and proves possession of its own replica.
type MigrationProposal struct {
	Origin  []byte `json:",omitempty"`
	History rosterEvidence
	Latest  *rosterEvidence `json:",omitempty"`
	Target  rosterEvidence
	Replica []byte
}

func (p MigrationProposal) message(c MigrationClaim) []byte {
	p.Replica = nil
	return signedMessage("migration-target", struct {
		Claim    MigrationClaim
		Proposal MigrationProposal
	}{c, p})
}

func (p MigrationProposal) valid(e MigrationEntry, c MigrationClaim) bool {
	v := p.Target.Roster
	if v.ID != e.Target || v.Admin != e.Admin || v.digest() != e.Digest ||
		!verify(v.Admin, v.message(), p.Target.Signature) || v.checkedAdmissions() == nil ||
		!c.matches(p.History) || p.Latest != nil && (!p.Latest.Roster.extends(p.History.Roster) || !c.matches(*p.Latest)) {
		return false
	}
	if _, ok := c.destination(v); !ok {
		return false
	}
	if !slices.ContainsFunc(p.History.Roster.Members, func(b RosterMember) bool {
		return b.Proof == v.Proof && b.Node == v.Node && b.ID != v.adminAt(1)
	}) {
		return false
	}
	if len(v.Transfers) != 0 || len(p.Origin) != 0 {
		if !verify(v.Proof, originMessage(p.History.Roster, v), p.Origin) {
			return false
		}
	}
	return slices.ContainsFunc(v.Members, func(m RosterMember) bool {
		return m.ID == v.Admin && verify(m.Proof, p.message(c), p.Replica)
	})
}

// Start with no persistent changes. Only install the local prompt after
// receiving and verifying the target's answer.
type MigrationAttempt struct {
	w *migration
}

func (a *MigrationAttempt) Claim() MigrationClaim { return a.w.claim }
func (a *MigrationAttempt) Done() <-chan struct{} { return a.w.done }

// Withdrawal is best effort and applies only to this exact request.
func (a *MigrationAttempt) Withdrawal() (MigrationQuery, bool) {
	select {
	case <-a.w.done:
		if a.w.withdraw {
			return a.w.query(true), true
		}
	default:
	}
	return MigrationQuery{}, false
}

func (s *Store) StartMigration(e MigrationEntry, shown Status) (*MigrationAttempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil || !r.canMigrate() || r.Roster.ID != e.Source || r.Roster.ID != shown.ID ||
		r.Roster.Version != shown.Version || r.migrationMember() != shown.MemberID ||
		r.MigrationReturn != nil && r.MigrationReturn.Last.Group != e.Target ||
		s.currentMigration(r) != nil || s.joining != nil || !s.now().Before(e.ExpiresAt) {
		return nil, ErrMigrationProof
	}
	seed := make([]byte, ed25519.SeedSize)
	rand.Read(seed)
	c := MigrationClaim{ID: e.ID, Request: nonce(), Node: s.node, Member: r.migrationMember(), Proof: keyID(r.proofSeed),
		Fresh: keyID(seed), History: rosterEvidence{r.Roster, r.Signature}}
	if m := r.MigrationReturn; m != nil {
		c.Return, c.Membership = &m.Last, m.Authority
	} else {
		c.Membership = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), c.message(e))
	}
	c.Replica = ed25519.Sign(ed25519.NewKeyFromSeed(r.proofSeed), c.message(e))
	return &MigrationAttempt{&migration{MigrationStatus: MigrationStatus{ID: e.ID, Request: c.Request, Member: c.Member,
		Source: e.Source, Target: e.Target, ExpiresAt: e.ExpiresAt}, entry: e, claim: c, seed: seed, done: make(chan struct{})}}, nil
}

// Record a newer authenticated history independently of membership.
// In particular, withdrawing an application must never erase a removal
// that the host has already verified. The original anchor stays intact.
func (r *record) advancePrior(history rosterEvidence, node string) bool {
	p := r.Prior
	if history.Roster.Version <= p.History.Roster.Version ||
		p.Latest != nil && history.Roster.Version <= p.Latest.Roster.Version {
		return false
	}
	p.Latest = &history
	p.Seal = ed25519.Sign(ed25519.NewKeyFromSeed(r.proofSeed), p.message(r.Roster.ID, node))
	return true
}

func (s *Store) CheckMigration(c MigrationClaim) (MigrationProposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return MigrationProposal{}, ErrUnavailable
	}
	w := s.currentMigration(r)
	if w == nil || w.issuer == "" || w.ID != c.ID {
		return MigrationProposal{}, ErrMigration
	}
	if w.Request != "" {
		// No second application, approval or disclosure. A late signed
		// roster may still disqualify the one applicant under review.
		if err := s.recheckPrior(r, w, c); err != nil {
			return MigrationProposal{}, err
		}
		return MigrationProposal{}, ErrMigration
	}
	if !c.valid(w.entry, r) {
		return MigrationProposal{}, ErrMigrationProof
	}
	target, _ := c.destination(normalizedRoster(r))
	if !s.canReplaceMigration(r, target) {
		return MigrationProposal{}, ErrMigrationRetained
	}
	// A later signed removal is safety evidence even without approval.
	known := r.Prior.History
	if r.Prior.Latest != nil {
		known = *r.Prior.Latest
	}
	if len(c.History.Roster.Removals) > len(known.Roster.Removals) && r.advancePrior(c.History, s.node) {
		if !r.valid(s.node) || s.write(r, false) != nil {
			s.closeMigration()
			return MigrationProposal{}, ErrSave
		}
	}
	v := normalizedRoster(r)
	p := MigrationProposal{Origin: r.Prior.Origin, History: r.Prior.History, Latest: r.Prior.Latest,
		Target: rosterEvidence{v, ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), v.message())}}
	p.Replica = ed25519.Sign(ed25519.NewKeyFromSeed(r.proofSeed), p.message(c))
	w.Replace = target
	w.Request, w.Member, w.claim, w.proposal = c.Request, c.Member, c, p
	return p, nil
}

func (s *Store) ShowMigration(a *MigrationAttempt, p MigrationProposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	w := a.w
	if err != nil || !r.matchesMigration(w.claim) || s.currentMigration(r) != nil || s.joining != nil ||
		!s.now().Before(w.entry.ExpiresAt) || !p.valid(w.entry, w.claim) {
		return ErrMigrationProof
	}
	w.Replace, _ = w.claim.destination(p.Target.Roster)
	w.proposal = p
	s.migration = w
	return nil
}

// A delayed proof can reach the same window after the administrator has
// made a decision. Only authenticated, conflicting evidence can stop that
// decision. Never switch applicants or use a rejected claim to grant access.
func (s *Store) recheckPrior(r *record, w *migration, c MigrationClaim) error {
	if !c.authentic(w.entry) || !c.matches(c.History) {
		return nil
	}
	h := c.History
	known := r.Prior.History
	if r.Prior.Latest != nil {
		known = *r.Prior.Latest
	}
	// Both signatures must trace to a trusted signer. A different
	// group or an unsupported claim of succession proves nothing.
	for _, trusted := range []rosterEvidence{known, w.claim.History, r.Prior.History} {
		if h.conflicts(trusted) {
			s.closeMigration()
			return ErrMigrationProof
		}
	}
	if !h.Roster.extends(known.Roster) || !h.Roster.extends(w.claim.History.Roster) ||
		h.Roster.removal(w.Member) == nil {
		return nil
	}
	s.closeMigration()
	if !r.advancePrior(h, s.node) || !r.valid(s.node) || s.write(r, false) != nil {
		return ErrSave
	}
	return ErrMigrationProof
}

// Call only for two structurally valid, signed histories. Competing
// successors must prove their authority from the same release point.
func (h rosterEvidence) conflicts(trusted rosterEvidence) bool {
	v, old := h.Roster, trusted.Roster
	if v.ID != old.ID {
		return false
	}
	if v.Version == old.Version && v.Admin == old.Admin {
		return !bytes.Equal(h.Signature, trusted.Signature)
	}
	for _, x := range v.Transfers {
		if old.conflictsWith(x) {
			return true
		}
	}
	return false
}
