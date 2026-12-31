package group

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"strings"
	"time"
)

// Resume needs the grant signature, window ID and original deadline only.
// The issuer, request ID and selected replacement already belong to delivery.
type migrationCheckpoint struct {
	ID        string    `json:"id"`
	ExpiresAt time.Time `json:"expires_at"`
	Signature []byte    `json:"signature"`
}

// A grant is delivered only to the owner of the fresh application key.
// It cannot be used as an ordinary invitation or for a different claim.
type MigrationGrant struct {
	Replace             string `json:",omitempty"`
	ID, Request, Issuer string
	ExpiresAt           time.Time
	Signature           []byte
}

func (g MigrationGrant) message(c MigrationClaim) []byte {
	g.Signature = nil
	return signedMessage("migration-grant", struct {
		Grant MigrationGrant
		Claim MigrationClaim
	}{g, c})
}

func (s *Store) ApproveMigration(id, request string, confirm bool) error {
	return s.ApproveMigrationTarget(id, request, "", confirm)
}

func (s *Store) ApproveMigrationTarget(id, request, target string, confirm bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !confirm {
		return ErrConfirm
	}
	r, err := s.read()
	if err != nil {
		return ErrUnavailable
	}
	w := s.currentMigration(r)
	if w == nil || w.issuer == "" || w.ID != id || w.Request == "" || w.Request != request || w.Approved || target != w.Replace {
		return ErrMigration
	}
	if !w.claim.valid(w.entry, r) || !s.canReplaceMigration(r, w.Replace) {
		s.closeMigration()
		return ErrMigrationProof
	}
	now := s.now()
	if !now.Before(w.entry.ExpiresAt) {
		s.closeMigration()
		return ErrMigration
	}
	g := MigrationGrant{Replace: target, ID: id, Request: request, Issuer: w.issuer, ExpiresAt: now.Add(InvitationTTL)}
	g.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), g.message(w.claim))
	w.grant, w.Approved, w.ExpiresAt = &g, true, g.ExpiresAt
	return nil
}

type MigrationQuery struct {
	ID, Request string
	Cancel      bool
	Signature   []byte
}

func (q MigrationQuery) message() []byte {
	q.Signature = nil
	return signedMessage("migration-query", q)
}

func (w *migration) query(cancel bool) MigrationQuery {
	q := MigrationQuery{ID: w.ID, Request: w.Request, Cancel: cancel}
	q.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(w.seed), q.message())
	return q
}

// Cancel locally before attempting withdrawal, even if the peer is offline.
func (s *Store) MigrationQuery(id, request string, cancel bool) (string, MigrationQuery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return "", MigrationQuery{}, ErrUnavailable
	}
	w := s.currentMigration(r)
	if w == nil || w.ID != id || w.Request != request || w.issuer != "" && !cancel {
		return "", MigrationQuery{}, ErrMigration
	}
	if cancel {
		s.closeMigration()
	}
	if w.issuer != "" {
		return "", MigrationQuery{}, nil
	}
	return w.entry.Address, w.query(cancel), nil
}

func (s *Store) GrantMigration(q MigrationQuery) (MigrationGrant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return MigrationGrant{}, ErrUnavailable
	}
	w := s.currentMigration(r)
	if w == nil || w.issuer == "" || w.ID != q.ID || w.Request != q.Request ||
		!verify(w.claim.Fresh, q.message(), q.Signature) {
		return MigrationGrant{}, ErrMigration
	}
	if q.Cancel {
		s.closeMigration()
		return MigrationGrant{}, nil
	}
	if w.grant == nil {
		return MigrationGrant{}, ErrMigrationWaiting
	}
	if !w.claim.valid(w.entry, r) || !s.canReplaceMigration(r, w.Replace) {
		s.closeMigration()
		return MigrationGrant{}, ErrMigrationProof
	}
	return *w.grant, nil
}

type MigrationRedemption struct {
	ID, Request     string
	Grant           []byte
	Join            JoinRequest
	Member, Replica []byte
}

func (x MigrationRedemption) message() []byte {
	x.Member, x.Replica = nil, nil
	return signedMessage("migration-redemption", x)
}

// ReceiveMigration updates the prompt on the original device. Receiving a
// grant never implies consent to disconnect. Confirmation queries the live
// issuer again and compares the exact signed response.
func (s *Store) ReceiveMigration(g MigrationGrant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return ErrUnavailable
	}
	return s.receiveMigration(r, g)
}

func (s *Store) receiveMigration(r *record, g MigrationGrant) error {
	w := s.migration
	if w == nil || w.issuer != "" || w.ID != g.ID || w.Request != g.Request || w.Replace != g.Replace ||
		!verify(w.entry.Admin, g.message(w.claim), g.Signature) {
		return ErrMigration
	}
	// The response may arrive after the window closed. The signature
	// must still prove issuance before the *original* window deadline.
	if !strings.HasPrefix(g.Issuer, "tailcat:") || !validIssuer(g.Issuer) ||
		!g.ExpiresAt.Before(w.entry.ExpiresAt.Add(InvitationTTL)) || !s.now().Before(g.ExpiresAt) ||
		w.grant != nil && !bytes.Equal(w.grant.Signature, g.Signature) ||
		!w.proposal.valid(w.entry, w.claim) {
		w.withdraw = true
		s.closeMigration()
		return ErrMigrationProof
	}
	w.grant, w.Approved, w.ExpiresAt = &g, true, g.ExpiresAt
	if s.currentMigration(r) == nil {
		return ErrMigration
	}
	return nil
}

// The pending join embeds a signed *departure*, never a live old record.
// Even rejection, cancellation or a crash cannot restore old connections.
func (s *Store) DetachMigration(g MigrationGrant, confirm bool) (*JoinAttempt, error) {
	if !confirm {
		return nil, ErrConfirm
	}
	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	s.mu.Lock()
	r, err := s.read()
	if err != nil {
		s.mu.Unlock()
		return nil, ErrUnavailable
	}
	if s.joining != nil || s.applying != 0 {
		s.mu.Unlock()
		return nil, ErrMigration
	}
	if err := s.receiveMigration(r, g); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	w := s.migration
	previous := r
	if r.MigrationReturn == nil {
		signer := ed25519.NewKeyFromSeed(r.MemberSeed)
		previous = &record{Format: 2, Roster: r.Roster, Signature: r.Signature, proofSeed: r.proofSeed, Pause: r.Pause}
		previous.LeaveSignature = ed25519.Sign(signer, previous.leaveMessage())
		previous.MigrationReturn = &migrationReturn{Original: w.Member,
			Authority: ed25519.Sign(signer, migrationAuthority(r.Signature, w.Target))}
	}
	next := &record{Format: standalone, Roster: w.proposal.Target.Roster, Signature: w.proposal.Target.Signature,
		MemberSeed: w.seed, proofSeed: r.proofSeed, Previous: previous,
		Delivery: &delivery{Migration: true, Grant: &migrationCheckpoint{g.ID, g.ExpiresAt, g.Signature}, Replace: g.Replace, Issuer: g.Issuer, InvitationID: g.Request}}
	if r.MigrationReturn == nil {
		previous.rememberMigration(next, false)
	}
	next.signLocal(s.node)
	if !next.valid(s.node) {
		s.mu.Unlock()
		return nil, ErrMigrationProof
	}
	a := &JoinAttempt{local: next, node: s.node}
	s.joining = a
	reset := s.onRebuild
	if err := s.disconnectLocked(next, r.Roster.ID); err != nil {
		s.Release(a)
		return nil, err
	}
	if reset != nil && reset() != nil {
		s.Release(a)
		return nil, ErrSave
	}
	return a, nil
}

func (a *JoinAttempt) Migrating() bool { return a.local.Delivery.Migration }

func (a *JoinAttempt) Bound() bool { return a.local.Delivery.Sync != nil }

// WatchMigrationJoin lets local cancellation interrupt both redemption
// and result retrieval. A canceled callback cannot commit via checkAttempt.
func (s *Store) WatchMigrationJoin(a *JoinAttempt, cancel context.CancelFunc) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a == nil || a != s.joining || !a.Migrating() {
		return ErrJoinChanged
	}
	a.cancel = cancel
	return nil
}

func (s *Store) resumeRotation(a *JoinAttempt) error {
	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	s.mu.Lock()
	r, err := s.checkAttempt(a, true)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	if !r.beforeMigrationSend() || r.Delivery.Grant == nil || !s.now().Before(r.Delivery.Grant.ExpiresAt) {
		s.mu.Unlock()
		return ErrResultGone
	}
	disconnect, reset := s.onDisconnect, s.onRebuild
	s.syncInfo = nil
	s.mu.Unlock()
	if disconnect != nil {
		disconnect("")
	}
	if reset != nil && reset() != nil {
		return ErrSave
	}
	return nil
}

// Persist the exact addresses before the first send. After an authenticated
// absence, only this same request can be reconstructed, within its grant.
func (s *Store) BindMigration(a *JoinAttempt) (MigrationRedemption, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.checkAttempt(a, true)
	if err != nil || !r.Delivery.Migration || s.syncInfo == nil {
		return MigrationRedemption{}, ErrMigration
	}
	g := r.Delivery.Grant
	if g == nil || !s.now().Before(g.ExpiresAt) {
		return MigrationRedemption{}, ErrResultGone
	}
	if r.Delivery.Sync == nil {
		r.Delivery.Sync = s.syncInfo
		r.signLocal(s.node)
		if !r.valid(s.node) || s.write(r, false) != nil {
			return MigrationRedemption{}, ErrSave
		}
		a.local = r
	} else if *r.Delivery.Sync != *s.syncInfo {
		return MigrationRedemption{}, ErrMigration
	}
	x := MigrationRedemption{ID: g.ID, Request: r.Delivery.InvitationID, Grant: g.Signature, Join: a.Request()}
	msg := x.message()
	x.Member = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), msg)
	x.Replica = ed25519.Sign(ed25519.NewKeyFromSeed(r.proofSeed), msg)
	return x, nil
}

func (s *Store) RedeemMigration(x MigrationRedemption) (JoinResult, error) {
	s.mu.Lock()
	var notify func()
	defer func() {
		s.mu.Unlock()
		if notify != nil {
			notify()
		}
	}()
	r, err := s.read()
	if err != nil {
		return JoinResult{}, ErrUnavailable
	}
	w := s.currentMigration(r)
	if w == nil || w.issuer == "" || w.grant == nil || w.ID != x.ID || w.Request != x.Request ||
		!bytes.Equal(x.Grant, w.grant.Signature) || s.syncInfo == nil {
		return JoinResult{}, ErrMigration
	}
	c, j := w.claim, x.Join
	msg := x.message()
	if j.Node != c.Node || j.Proof != c.Proof || j.MemberID != c.Fresh || (len(j.ReturnProof) != 0) != (w.Replace != "") ||
		j.Sync == nil || !validSyncInfo(*j.Sync) || !verify(c.Fresh, msg, x.Member) || !verify(c.Proof, msg, x.Replica) ||
		!c.valid(w.entry, r) || !s.canReplaceMigration(r, w.Replace) {
		return JoinResult{}, ErrMigrationProof
	}
	r.advancePrior(c.History, s.node)
	out, notify, err := s.addMember(r, j, w.Request, w.Replace, w.ExpiresAt)
	return out, err
}

// The old listeners may already have read a reply when the durable
// departure is written. Until BindMigration publishes a signed request,
// a verified late refusal can still abort locally with a known outcome.
func (r *record) beforeMigrationSend() bool {
	return r != nil && r.Format == standalone && r.Delivery != nil &&
		r.Delivery.Migration && r.Delivery.Sync == nil && r.Previous != nil
}

func (s *Store) stopBeforeSend(r *record) error {
	r.Previous.MigrationReturn = nil
	_, err := s.clearJoin(r, false)
	return err
}
