package group

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"tsdo/internal/opstore"
)

const WindowTTL = 5 * time.Minute

var (
	ErrWindow     = errors.New("nearby_closed")
	ErrWindowBusy = errors.New("nearby_busy")
	ErrCode       = errors.New("nearby_mismatch")
	ErrDiscovery  = errors.New("nearby_unavailable")
)

// Nearby is visible only to local clients of this replica. The full IDs
// pin an action to the exact window and application the user saw.
type Nearby struct {
	ID        string    `json:"id"`
	Request   string    `json:"request,omitempty"`
	Code      string    `json:"code,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	Approved  bool      `json:"approved,omitempty"`
}

type window struct {
	Nearby
	groupID, issuer, replace string
	version                  uint64
	peer, commit, digest     string
	attempt                  *JoinAttempt
	first                    bool
	done                     chan struct{}
}

// Closing the channel retires the corresponding listener or outbound poll.
// Neither an unused window nor a human approval survives a daemon restart.
func (s *Store) closeWindow() {
	if w := s.window; w != nil {
		close(w.done)
		if w.attempt != nil && s.joining == w.attempt {
			s.joining = nil
		}
		s.window = nil
	}
}

func (s *Store) currentWindow() *window {
	if s.window != nil && !s.now().Before(s.window.ExpiresAt) {
		s.closeWindow()
	}
	return s.window
}

func (s *Store) OpenWindow(id, issuer string, shown Status) (<-chan struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return nil, ErrUnavailable
	}
	v := r.status()
	if !v.CanInvite() {
		return nil, ErrNotAdmin
	}
	if shown.ID != v.ID || shown.Version != v.Version {
		return nil, ErrChanged
	}
	if s.currentWindow() != nil || s.currentMigration(r) != nil {
		return nil, ErrWindowBusy
	}
	if !validID(id) || s.syncInfo == nil || !strings.HasPrefix(issuer, "tailcat:") || !validIssuer(issuer) {
		return nil, ErrWindow
	}
	s.window = &window{Nearby: Nearby{ID: id, ExpiresAt: s.now().Add(WindowTTL)}, groupID: v.ID, version: v.Version, issuer: issuer, done: make(chan struct{})}
	return s.window.done, nil
}

// ExpireWindow is also used on shutdown. An old timer cannot close a
// replacement, even if another client opened it in the meantime.
func (s *Store) ExpireWindow(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.window != nil && s.window.attempt == nil && s.window.ID == id {
		s.closeWindow()
	}
}

// FinishNearby only retires this applicant. A delayed poll for an older
// request must never clear a newer request to the same target. Retain a
// safe local explanation of asynchronous failures until the next action.
func (s *Store) FinishNearby(a *JoinAttempt, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a == nil || s.joining != a {
		return
	}
	s.closeWindow()
	s.joining = nil
	switch err {
	case ErrReplaceTarget, ErrReplaceRequired, ErrWrongGroup, ErrReplicaProof, ErrSourceConflict, ErrResultProof, ErrSave, ErrUnavailable, ErrInviteOffline, ErrWindow:
		s.nearbyError = err.Error()
	}
}

func (s *Store) CancelWindow(id, request string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.currentWindow()
	if w == nil || w.ID != id || w.Request != request {
		return ErrWindow
	}
	s.closeWindow()
	return nil
}

func (s *Store) adminWindow(id string) (*window, *record, error) {
	r, err := s.read()
	if err != nil {
		return nil, nil, ErrUnavailable
	}
	if !r.status().CanInvite() {
		return nil, nil, ErrNotAdmin
	}
	w := s.currentWindow()
	if w == nil || w.ID != id || w.groupID != r.Roster.ID || w.version != r.Roster.Version {
		return nil, nil, ErrWindow
	}
	return w, r, nil
}

func nearbyHash(domain string, data any) string {
	h := sha256.Sum256(signedMessage("nearby-"+domain, data))
	return hex.EncodeToString(h[:])
}

// The applicant commits before learning the server nonce. Reveal only a
// digest of the exact application (including fresh keys), never its service
// addresses. Both screens compute the number locally, including the actual
// ephemeral WireGuard client identity. No number travels over either tunnel.
func comparison(id, request, peer, digest string) string {
	h := sha256.Sum256(signedMessage("nearby-code", []string{id, request, peer, digest}))
	return fmt.Sprintf("%08d", binary.BigEndian.Uint64(h[:8])%100000000)
}

type ChallengeReply struct {
	Request   string    `json:"request"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Store) RequestWindow(id, peer, commit string) (ChallengeReply, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, _, err := s.adminWindow(id)
	if err != nil {
		return ChallengeReply{}, err
	}
	if !validPublic(peer) || !validPublic(commit) {
		return ChallengeReply{}, ErrWindow
	}
	if w.Request != "" && (w.peer != peer || w.commit != commit) {
		return ChallengeReply{}, ErrWindowBusy
	}
	if w.Request == "" {
		w.Request, w.peer, w.commit = nonce(), peer, commit
	}
	return ChallengeReply{w.Request, w.ExpiresAt}, nil
}

// A proposal is not a bearer credential. Only the exact approved
// application can redeem it, while this window is live.
type Proposal struct {
	Replace   string `json:"replace,omitempty"`
	Roster    Roster `json:"roster"`
	Signature []byte `json:"signature"`
	Issuer    string `json:"issuer"`
}

func (s *Store) CheckWindow(id, request, peer, digest string, cancel bool) (*Proposal, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, r, err := s.adminWindow(id)
	if err != nil {
		return nil, false, err
	}
	if w.Request == "" || w.Request != request || w.peer != peer || !validPublic(digest) || nearbyHash("commit", digest) != w.commit {
		return nil, false, ErrWindow
	}
	if cancel {
		s.closeWindow()
		return nil, true, nil
	}
	if w.digest == "" {
		w.digest = digest
		w.Code = comparison(id, request, peer, digest)
		return nil, true, nil
	}
	if !w.Approved {
		return nil, false, nil
	}
	v := normalizedRoster(r)
	return &Proposal{Roster: v, Signature: ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), v.message()),
		Issuer: w.issuer, Replace: w.replace}, false, nil
}

func (s *Store) ApproveWindow(id, request, code string, confirm bool) error {
	return s.approve(id, request, code, "", confirm)
}

func (s *Store) ApproveReplacement(id, request, code, target string, confirm bool) error {
	if target == "" {
		return ErrReplaceTarget
	}
	return s.approve(id, request, code, target, confirm)
}

func (s *Store) approve(id, request, code, target string, confirm bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, r, err := s.adminWindow(id)
	if err != nil {
		return err
	}
	if w.Request != request || w.Code == "" || w.Approved {
		return ErrWindow
	}
	if !confirm || w.Code != code {
		s.closeWindow()
		return ErrCode
	}
	if target != "" {
		if err := r.checkTarget(target); err != nil {
			return err
		}
	}
	w.Approved, w.replace = true, target
	return nil
}

func (s *Store) RedeemWindow(id, request string, req JoinRequest) (JoinResult, error) {
	s.mu.Lock()
	var notify func()
	defer func() {
		s.mu.Unlock()
		if notify != nil {
			notify()
		}
	}()
	w, r, err := s.adminWindow(id)
	if err != nil {
		return JoinResult{}, ErrWindow
	}
	if !w.Approved || w.Request != request || w.digest != nearbyHash("join", req.application()) || !opstore.ValidNode(req.Node) ||
		!validPublic(req.MemberID) || !validPublic(req.Proof) || req.MemberID == req.Proof || req.Sync == nil || !validSyncInfo(*req.Sync) {
		return JoinResult{}, ErrWindow
	}
	defer s.closeWindow()
	result, notify, err := s.addMember(r, req, request, w.replace, w.ExpiresAt)
	return result, err
}

// Keep the applicant's new key in memory while comparing screens. This
// lease excludes group creation and ordinary joins, but not local editing.
func (s *Store) StartNearby(id, peer string) (*JoinAttempt, <-chan struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil || s.syncInfo == nil {
		return nil, nil, ErrUnavailable
	}
	if !validID(id) || !validPublic(peer) {
		return nil, nil, ErrWindow
	}
	if s.currentWindow() != nil || s.joining != nil || s.currentMigration(r) != nil {
		return nil, nil, ErrWindowBusy
	}
	if err := r.canApply(); err != nil {
		return nil, nil, err
	}
	first := r == nil
	a := &JoinAttempt{local: s.newAttempt(r), node: s.node, windowID: id}
	s.joining = a
	s.nearbyError = ""
	w := &window{Nearby: Nearby{ID: id, ExpiresAt: s.now().Add(WindowTTL)}, peer: peer, attempt: a, first: first, done: make(chan struct{})}
	w.digest = nearbyHash("join", a.Request().application())
	s.window = w
	return a, w.done, nil
}

func (a *JoinAttempt) RequestID() string  { return a.local.Delivery.InvitationID }
func (a *JoinAttempt) WindowID() string   { return a.windowID }
func (a *JoinAttempt) Digest() string     { return nearbyHash("join", a.Request().application()) }
func (a *JoinAttempt) Commitment() string { return nearbyHash("commit", a.Digest()) }

func (s *Store) ShowCode(a *JoinAttempt, reply ChallengeReply) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.currentWindow()
	if a == nil || w == nil || w.attempt != a || w.Request != "" || !validID(reply.Request) || !s.now().Before(reply.ExpiresAt) {
		return ErrWindow
	}
	w.Request = reply.Request
	if reply.ExpiresAt.Before(w.ExpiresAt) {
		w.ExpiresAt = reply.ExpiresAt
	}
	w.Code = comparison(w.ID, w.Request, w.peer, w.digest)
	return nil
}

// Persist the recovery identity before the first request that can register
// us. From this point use the same result proof and acknowledgment as T04.
func (s *Store) PrepareNearby(a *JoinAttempt, proposal Proposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.currentWindow()
	if a == nil || w == nil || w.attempt != a || w.Code == "" || s.joining != a {
		return ErrWindow
	}
	v := proposal.Roster
	if !validID(v.ID) || v.Version == 0 || !verify(v.Admin, v.message(), proposal.Signature) ||
		!strings.HasPrefix(proposal.Issuer, "tailcat:") || !validIssuer(proposal.Issuer) {
		return ErrResultProof
	}
	old, err := s.read()
	if err != nil || (old == nil) != w.first || old != nil && keyID(old.proofSeed) != a.Request().Proof {
		return ErrUnavailable
	}
	if err := old.checkProposal(s.node, v, proposal.Replace); err != nil {
		return err
	}
	if old.returning() {
		a.local.Previous = old
	}
	r := a.local
	r.Roster, r.Signature = v, proposal.Signature
	r.Delivery.InvitationID, r.Delivery.Issuer, r.Delivery.Replace = w.Request, proposal.Issuer, proposal.Replace
	r.signLocal(s.node)
	if s.write(r, w.first) != nil {
		return ErrSave
	}
	w.attempt = nil // transfer the in-process lease to result delivery
	s.closeWindow()
	return nil
}
