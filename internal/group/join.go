package group

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strings"
)

// Format 3 has no live membership. A pending return retains its previous
// affiliation until the result is known. Each outcome takes one atomic
// record replacement without rewriting the separate replica proof.
const standalone = 3

type delivery struct {
	Replace      string    `json:"replace,omitempty"`
	InvitationID string    `json:"invitation_id"`
	Issuer       string    `json:"issuer"`
	Sync         *SyncInfo `json:"sync,omitempty"`
}

func keyID(seed []byte) string {
	if len(seed) != ed25519.SeedSize {
		return ""
	}
	return hex.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
}

func (r *record) localMessage(node string) []byte {
	return signedMessage("local-join", struct {
		Format         int
		Node, MemberID string
		Roster         Roster
		Delivery       *delivery
		Previous       *record `json:",omitempty"`
	}{r.Format, node, keyID(r.MemberSeed), r.Roster, r.Delivery, r.Previous})
}

func (r *record) signLocal(node string) {
	r.LocalSignature = ed25519.Sign(ed25519.NewKeyFromSeed(r.proofSeed), r.localMessage(node))
}

func (r *record) validLocal(node string) bool {
	if r.Format != standalone && r.Delivery == nil {
		return len(r.LocalSignature) == 0
	}
	if !verify(keyID(r.proofSeed), r.localMessage(node), r.LocalSignature) || len(r.EndSignature) != 0 || len(r.Results) != 0 {
		return false
	}
	if r.Delivery == nil {
		return len(r.MemberSeed) == 0 && len(r.Signature) == 0 && r.Roster.ID == "" && r.Roster.Node == node
	}
	return (r.Format == standalone || r.Format == 2) && validID(r.Delivery.InvitationID) &&
		validIssuer(r.Delivery.Issuer) && validID(r.Roster.ID) && r.Roster.Version > 0 &&
		len(r.MemberSeed) == ed25519.SeedSize && verify(r.Roster.Admin, r.Roster.message(), r.Signature)
}

// JoinAttempt never contains the bearer token. The per-application member
// key identifies this request, even for two attempts by the same replica.
type JoinAttempt struct {
	windowID string
	local    *record
	node     string
}

func (a *JoinAttempt) Request() JoinRequest {
	var syncInfo *SyncInfo
	if a.local.Delivery != nil && a.local.Delivery.Sync != nil {
		copy := *a.local.Delivery.Sync
		syncInfo = &copy
	}
	req := JoinRequest{Node: a.node, MemberID: keyID(a.local.MemberSeed), Proof: keyID(a.local.proofSeed), Sync: syncInfo}
	if a.local.Previous != nil && a.RequestID() != "" {
		req.ReturnProof = ed25519.Sign(ed25519.NewKeyFromSeed(a.local.proofSeed), req.returnMessage(a.local.Roster, a.RequestID(), a.local.Delivery.Replace))
	}
	return req
}

func (a *JoinAttempt) Issuer() string { return a.local.Delivery.Issuer }

func (a *JoinAttempt) Origin() string {
	origin, _, _ := strings.Cut(a.Issuer(), "/local/")
	return origin
}

func (a *JoinAttempt) Callback(instance string) (string, error) {
	if !validInstance(instance) {
		return "", ErrResultProof
	}
	return a.Origin() + "/local/" + instance, nil
}

func (a *JoinAttempt) NeedsResult() bool { return a.local.Format == standalone }

func (a *JoinAttempt) Query() ResultQuery {
	return a.query(nonce())
}

func (a *JoinAttempt) query(clientNonce string) ResultQuery {
	action := "ack"
	if a.NeedsResult() {
		action = "fetch"
	}
	return ResultQuery{GroupID: a.local.Roster.ID, InvitationID: a.local.Delivery.InvitationID,
		MemberID: keyID(a.local.MemberSeed), Action: action, ClientNonce: clientNonce}
}

func (a *JoinAttempt) Prove(q ResultQuery, c ResultChallenge) (ResultProof, error) {
	if q != a.query(q.ClientNonce) || !validID(c.Nonce) || !verify(a.local.Roster.Admin, q.message(c), c.Signature) {
		return ResultProof{}, ErrResultProof
	}
	if !c.Available {
		return ResultProof{}, ErrResultGone
	}
	b := q.response(c.Nonce)
	return ResultProof{Nonce: c.Nonce,
		Member:  ed25519.Sign(ed25519.NewKeyFromSeed(a.local.MemberSeed), b),
		Replica: ed25519.Sign(ed25519.NewKeyFromSeed(a.local.proofSeed), b)}, nil
}

// CheckInvitation rejects invalid input and old loopback destinations
// before starting any network work. PrepareJoin repeats the checks on commit.
func (s *Store) CheckInvitation(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _, err := s.checkInvitation(token, true)
	return err
}

func (s *Store) checkInvitation(token string, tunnel bool) (*record, invitationPayload, error) {
	var empty invitationPayload
	r, err := s.read()
	if err != nil {
		return nil, empty, ErrUnavailable
	}
	if s.currentWindow() != nil {
		return nil, empty, ErrWindowBusy
	}
	if s.joining != nil {
		return nil, empty, ErrJoinPending
	}
	if err := r.canApply(); err != nil {
		return nil, empty, err
	}
	p, err := decodeInvitation(token)
	if err != nil || strings.HasPrefix(p.Issuer, "tailcat:") != tunnel {
		return nil, empty, ErrInvite
	}
	if !s.now().Before(p.ExpiresAt) {
		return nil, empty, ErrInviteExpired
	}
	return r, p, r.checkProposal(s.node, p.Roster, p.Replace)
}

// Both pairing paths rotate the authorization key, never the replica proof.
func (s *Store) newAttempt(old *record) *record {
	r := &record{Format: standalone, MemberSeed: make([]byte, ed25519.SeedSize), Delivery: &delivery{Sync: s.syncInfo}}
	rand.Read(r.MemberSeed)
	if old == nil {
		r.proofSeed = make([]byte, ed25519.SeedSize)
		rand.Read(r.proofSeed)
	} else {
		r.proofSeed = old.proofSeed
		if old.returning() {
			r.Previous = old
		}
	}
	return r
}

func (s *Store) PrepareJoin(token string) (*JoinAttempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, p, err := s.checkInvitation(token, s.syncInfo != nil)
	if err != nil {
		return nil, err
	}
	r := s.newAttempt(old)
	r.Roster, r.Signature = p.Roster, p.RosterSig
	r.Delivery.InvitationID, r.Delivery.Issuer, r.Delivery.Replace = p.ID, p.Issuer, p.Replace
	r.signLocal(s.node)
	if s.write(r, old == nil) != nil {
		return nil, ErrSave
	}
	s.nearbyError = ""
	s.joining = &JoinAttempt{local: r, node: s.node}
	return s.joining, nil
}

func (s *Store) ResumeJoin() (*JoinAttempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return nil, ErrUnavailable
	}
	if s.joining != nil || r == nil || r.Delivery == nil {
		return nil, ErrJoinChanged
	}
	s.nearbyError = ""
	s.joining = &JoinAttempt{local: r, node: s.node}
	return s.joining, nil
}

// Release only the in-process lease. A lost response must leave the attempt
// available for recovery after this handler or the daemon exits.
func (s *Store) Release(a *JoinAttempt) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.joining == a {
		s.joining = nil
	}
}

// No store lock is held across a callback. Re-read both files before
// replacing anything or acknowledging the receipt. A missing proof or a
// changed record must not be overwritten using the in-memory snapshot.
func (s *Store) checkAttempt(a *JoinAttempt, pending bool) (*record, error) {
	if a == nil || a != s.joining || a.NeedsResult() != pending {
		return nil, ErrJoinChanged
	}
	r, err := s.read()
	if err != nil {
		return nil, ErrUnavailable
	}
	if r == nil || r.Delivery == nil || !bytes.Equal(r.LocalSignature, a.local.LocalSignature) {
		return nil, ErrJoinChanged
	}
	return r, nil
}

func (s *Store) clearJoin(r *record) (Status, error) {
	next := r.Previous
	if next == nil {
		next = &record{Format: standalone, Roster: roster{Node: s.node}, proofSeed: r.proofSeed}
		next.signLocal(s.node)
	}
	if s.write(next, false) != nil {
		return Status{}, ErrSave
	}
	return next.status(), nil
}

// RejectJoin is only for a definitive rejection of the initial redemption.
func (s *Store) RejectJoin(a *JoinAttempt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.checkAttempt(a, true); err != nil {
		return err
	}
	_, err := s.clearJoin(a.local)
	return err
}

func (s *Store) CancelJoin(id string, confirm bool) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return Status{}, ErrUnavailable
	}
	if !confirm || id == "" || s.joining != nil || r.status().PendingJoin != id {
		return Status{}, ErrJoinChanged
	}
	return s.clearJoin(r)
}

// CommitJoin verifies the exact change before publishing membership. Keep
// the callback until the receipt is acknowledged, including across a crash.
func (s *Store) CommitJoin(a *JoinAttempt, result JoinResult) (Status, error) {
	s.mu.Lock()
	var disconnect func(string)
	defer func() {
		s.mu.Unlock()
		if disconnect != nil {
			disconnect("")
		}
	}()
	if _, err := s.checkAttempt(a, true); err != nil {
		return Status{}, err
	}
	old, v, req := a.local.Roster, result.Roster, a.Request()
	expected := RosterMember{ID: req.MemberID, Node: req.Node, Role: "member", Proof: req.Proof}
	if req.Sync != nil {
		if result.Sync[req.MemberID] != *req.Sync {
			return Status{}, ErrResultProof
		}
		expected.Connection = req.Sync.digest()
		if old.Version == 1 && len(old.Members) == 1 {
			old.Members = slices.Clone(old.Members)
			old.Members[0].Connection = result.Sync[old.Admin].digest()
		}
	} else if len(result.Sync) != 0 {
		return Status{}, ErrResultProof
	}
	if result.MemberID != req.MemberID || result.InvitationID != a.local.Delivery.InvitationID ||
		!v.extends(old) ||
		v.ID != old.ID || v.Version != old.Version+1 || v.Node != old.Node || v.Proof != old.Proof ||
		!result.valid(old.Admin) {
		return Status{}, ErrResultProof
	}
	retained := old.Members
	if target := a.local.Delivery.Replace; target != "" {
		x := v.removal(target)
		if x == nil || !x.Replaced || x.Version != v.Version || x.Node != req.Node || x.Proof != req.Proof {
			return Status{}, ErrResultProof
		}
		retained = slices.DeleteFunc(slices.Clone(retained), func(m RosterMember) bool { return m.ID == target })
	} else if len(v.Removals) != len(old.Removals) {
		return Status{}, ErrResultProof
	}
	if len(v.Members) != len(retained)+1 || !slices.Equal(v.Members[:len(retained)], retained) ||
		v.Members[len(retained)] != expected {
		return Status{}, ErrResultProof
	}
	next := *a.local
	if next.Previous != nil {
		next.Pause = next.Previous.Pause
		next.Previous = nil
	}
	next.Format, next.Roster, next.Signature, next.Sync = 2, v, result.Signature, result.Sync
	next.Revocation = result.Removed
	if next.Revocation != nil {
		next.Sync = nil
	}
	next.signLocal(s.node)
	if !next.valid(s.node) {
		return Status{}, ErrResultProof
	}
	if s.write(&next, false) != nil {
		return Status{}, ErrSave
	}
	if next.Revocation != nil {
		disconnect = s.onDisconnect
	}
	a.local = &next
	return next.status(), nil
}

func (s *Store) FinishAck(a *JoinAttempt) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.checkAttempt(a, false)
	if err != nil {
		return Status{}, err
	}
	// Preserve local preferences updated while the acknowledgement was in flight.
	next.Delivery, next.LocalSignature = nil, nil
	if s.write(next, false) != nil {
		return Status{}, ErrSave
	}
	return next.status(), nil
}
