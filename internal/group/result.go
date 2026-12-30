package group

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"
)

const ResultTTL = 24 * time.Hour

// JoinResult preserves the exact signed version issued at redemption. The
// second signature binds its retention clock and the successful application.
// This is a delivery receipt, never a decision about current sync access.
type JoinResult struct {
	// Removed is attached only to a fetch response. It is a signed roster
	// fact, while the original receipt seal remains immutable.
	Removed      *Removal            `json:"removed,omitempty"`
	Roster       Roster              `json:"roster"`
	Signature    []byte              `json:"signature"`
	MemberID     string              `json:"member_id"`
	InvitationID string              `json:"invitation_id"`
	CompletedAt  time.Time           `json:"completed_at"`
	Sync         map[string]SyncInfo `json:"sync,omitempty"`
	Seal         []byte              `json:"seal"`
}

func signedMessage(domain string, v any) []byte {
	b, _ := json.Marshal(v)
	return append([]byte("tsdo/"+domain+"/v1\x00"), b...)
}

func (j JoinResult) message() []byte {
	j.Seal, j.Removed = nil, nil
	return signedMessage("redemption", j)
}

func verify(id string, message, signature []byte) bool {
	key, err := hex.DecodeString(id)
	return err == nil && len(key) == ed25519.PublicKeySize && ed25519.Verify(key, message, signature)
}

func (j JoinResult) valid(admin string) bool {
	if j.Roster.Admin != admin || !validID(j.InvitationID) || j.MemberID == "" || j.CompletedAt.IsZero() ||
		verify(admin, j.Roster.message(), j.Signature) == false || verify(admin, j.message(), j.Seal) == false {
		return false
	}
	return validDirectory(j.Roster, j.Sync)
}

func (r *record) prune(now time.Time) bool {
	count := len(r.Results)
	r.Results = slices.DeleteFunc(r.Results, func(j JoinResult) bool {
		return !now.Before(j.CompletedAt.Add(ResultTTL))
	})
	return len(r.Results) < count
}

func (s *Store) wakeExpiry() {
	select {
	case s.reschedule <- struct{}{}:
	default:
	}
}

// RunExpiry starts with an immediate sweep, then sleeps until the earliest
// persisted deadline. Delivery checks time under the same lock even when
// the timer is late. An unavailable disk never extends the delivery window.
func (s *Store) RunExpiry(ctx context.Context) {
	for {
		delay := s.sweep()
		var next <-chan time.Time
		if delay > 0 {
			next = time.After(delay)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.reschedule:
		case <-next:
		}
	}
}

func (s *Store) sweep() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return time.Minute
	}
	if r == nil {
		return 0
	}
	now := s.now()
	if r.prune(now) && s.write(r, false) != nil {
		return time.Minute
	}
	var delay time.Duration
	for _, result := range r.Results {
		if d := result.CompletedAt.Add(ResultTTL).Sub(now); delay == 0 || d < delay {
			delay = d
		}
	}
	return delay
}

// A fresh, single-use challenge binds the issuer and applicant to the same
// group, invitation, member key and operation. A fetch cannot acknowledge.
type ResultQuery struct {
	GroupID      string `json:"group_id"`
	InvitationID string `json:"invitation_id"`
	MemberID     string `json:"member_id"`
	Action       string `json:"action"`
	ClientNonce  string `json:"client_nonce"`
}

type ResultChallenge struct {
	Revoked   bool   `json:"revoked,omitempty"`
	Nonce     string `json:"nonce"`
	Available bool   `json:"available"`
	Signature []byte `json:"signature"`
}

type challenge struct {
	query   ResultQuery
	expires time.Time
}

type ResultProof struct {
	Nonce   string `json:"nonce"`
	Member  []byte `json:"member"`
	Replica []byte `json:"replica"`
}

func nonce() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (q ResultQuery) message(c ResultChallenge) []byte {
	c.Signature = nil
	return signedMessage("result-challenge", struct {
		Query     ResultQuery
		Challenge ResultChallenge
	}{q, c})
}

func (q ResultQuery) response(nonce string) []byte {
	return signedMessage("result-proof", struct {
		Query ResultQuery
		Nonce string
	}{q, nonce})
}

func (r *record) resultIndex(q ResultQuery) int {
	return slices.IndexFunc(r.Results, func(j JoinResult) bool {
		return j.InvitationID == q.InvitationID && j.MemberID == q.MemberID && j.Roster.ID == q.GroupID
	})
}

// A former issuer keeps the same membership key for result challenges.
// Authority to redeem new invitations is checked separately under the lock.
func (r *record) canDeliver() bool {
	v := r.status()
	if v.State != Active {
		return false
	}
	if v.MemberID == r.Roster.Admin {
		return true
	}
	return slices.ContainsFunc(r.Roster.Transfers, func(x succession) bool { return x.From == v.MemberID })
}

func (s *Store) CanServePairing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	// A lost final reply may leave the applicant waiting even after the
	// last result was deleted. The original issuer can still sign absence.
	return err == nil && r != nil && r.canDeliver()
}

func (s *Store) deliveryRecord(id string) (*record, error) {
	r, err := s.read()
	if err != nil {
		return nil, ErrUnavailable
	}
	if r == nil || r.Roster.ID != id || !r.canDeliver() {
		return nil, ErrResultProof
	}
	if r.prune(s.now()) && s.write(r, false) != nil {
		return nil, ErrSave
	}
	return r, nil
}

func (s *Store) Challenge(q ResultQuery) (ResultChallenge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validID(q.ClientNonce) || !validID(q.GroupID) || !validID(q.InvitationID) ||
		!validPublic(q.MemberID) || (q.Action != "fetch" && q.Action != "ack") {
		return ResultChallenge{}, ErrResultProof
	}
	r, err := s.deliveryRecord(q.GroupID)
	if err != nil {
		return ResultChallenge{}, err
	}
	now := s.now()
	for n, c := range s.challenges {
		if !now.Before(c.expires) {
			delete(s.challenges, n)
		}
	}
	c := ResultChallenge{Nonce: nonce(), Available: r.resultIndex(q) >= 0}
	if c.Available {
		c.Revoked = r.Roster.removal(q.MemberID) != nil
		if len(s.challenges) >= 256 {
			return ResultChallenge{}, ErrUnavailable
		}
		s.challenges[c.Nonce] = challenge{q, now.Add(time.Minute)}
	}
	c.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(r.MemberSeed), q.message(c))
	return c, nil
}

// Deliver either returns the immutable snapshot or removes just that receipt.
// Both operations need the original replica key and this application's key.
func (s *Store) Deliver(p ResultProof) (*JoinResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.challenges[p.Nonce]
	delete(s.challenges, p.Nonce)
	if !ok || !s.now().Before(c.expires) {
		return nil, ErrResultProof
	}
	q := c.query
	r, err := s.deliveryRecord(q.GroupID)
	if err != nil {
		return nil, err
	}
	i := r.resultIndex(q)
	if i < 0 {
		return nil, ErrResultGone
	}
	j := &r.Results[i]
	msg := q.response(p.Nonce)
	var proof string
	for _, m := range j.Roster.Members {
		if m.ID == q.MemberID {
			proof = m.Proof
		}
	}
	if !verify(q.MemberID, msg, p.Member) || !verify(proof, msg, p.Replica) {
		return nil, ErrResultProof
	}
	if !s.now().Before(j.CompletedAt.Add(ResultTTL)) {
		return nil, ErrResultGone
	}
	if q.Action == "fetch" {
		out := *j
		out.Removed = r.Roster.removalProof(r.Roster.removal(q.MemberID))
		return &out, nil
	}
	r.Results = slices.Delete(r.Results, i, i+1)
	if s.write(r, false) != nil {
		return nil, ErrSave
	}
	if x := r.Roster.removal(q.MemberID); x != nil {
		return &JoinResult{Removed: r.Roster.removalProof(x)}, nil
	}
	return nil, nil
}
