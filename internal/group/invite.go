package group

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"net/url"
	"strings"
	"time"

	"tsdo/internal/opstore"
)

const (
	InvitationTTL    = 5 * time.Minute
	invitationFormat = 1
)

// Invitation is returned only by the explicit invite action. The token is a
// bearer credential and is never included in group status or event payloads.
type Invitation struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	Warning   string    `json:"warning"`
}

// JoinRequest is sent over the issuer's pairing endpoint. Both values are
// public keys. Their private seeds remain only in the joining replica.
type JoinRequest struct {
	ReturnProof []byte    `json:"return_proof,omitempty"`
	Node        string    `json:"node"`
	MemberID    string    `json:"member_id"`
	Proof       string    `json:"proof"`
	Sync        *SyncInfo `json:"sync,omitempty"`
}

// UnmarshalJSON keeps the issuer callback strict even though JoinRequest is a
// nested value inside the flat group request. Duplicate or unknown fields
// could otherwise be silently accepted by encoding/json's last-value rules.
func (j *JoinRequest) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	first, err := dec.Token()
	if err != nil || first != json.Delim('{') {
		return ErrInvite
	}
	seen := make(map[string]bool, 4)
	for dec.More() {
		tok, err := dec.Token()
		key, ok := tok.(string)
		if err != nil || !ok || seen[key] {
			return ErrInvite
		}
		seen[key] = true
		var dst *string
		switch key {
		case "node":
			dst = &j.Node
		case "member_id":
			dst = &j.MemberID
		case "proof":
			dst = &j.Proof
		case "return_proof":
			if dec.Decode(&j.ReturnProof) != nil || len(j.ReturnProof) != ed25519.SignatureSize {
				return ErrInvite
			}
			continue
		case "sync":
			var info SyncInfo
			var raw json.RawMessage
			if dec.Decode(&raw) != nil || json.Unmarshal(raw, &info) != nil || !validSyncInfo(info) {
				return ErrInvite
			}
			encoded, _ := json.Marshal(info)
			if !bytes.Equal(encoded, raw) {
				return ErrInvite
			}
			j.Sync = &info
			continue
		default:
			return ErrInvite
		}
		if dec.Decode(dst) != nil {
			return ErrInvite
		}
	}
	if last, err := dec.Token(); err != nil || last != json.Delim('}') || !seen["node"] || !seen["member_id"] || !seen["proof"] || dec.Decode(new(any)) != io.EOF {
		return ErrInvite
	}
	return nil
}

type invitationPayload struct {
	Replace   string    `json:"replace,omitempty"`
	Format    int       `json:"format"`
	ID        string    `json:"id"`
	GroupID   string    `json:"group_id"`
	Version   uint64    `json:"version"`
	Issuer    string    `json:"issuer"`
	ExpiresAt time.Time `json:"expires_at"`
	Secret    string    `json:"secret"`
	Roster    Roster    `json:"roster"`
	RosterSig []byte    `json:"roster_signature"`
	Signature []byte    `json:"signature"`
}

func (p invitationPayload) message() []byte {
	p.Signature = nil
	b, _ := json.Marshal(p)
	return append([]byte("tsdo/invitation/v1\x00"), b...)
}

// Unused invitations are valid only within the issuing daemon's lifetime.
type invitationRecord struct {
	expires   time.Time
	cancelled bool
}

func invitationWarning() string {
	return "Sync includes edits made while apart. All lists, todos, deletions, machine information and relayed history merge both ways. Shared data cannot be recalled."
}

func encodeInvitation(p invitationPayload) (string, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func decodeInvitation(token string) (invitationPayload, error) {
	var p invitationPayload
	token = strings.TrimSpace(token)
	if len(token) < 64 || len(token) > 16384 {
		return p, ErrInvite
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || json.Unmarshal(b, &p) != nil {
		return p, ErrInvite
	}
	canonical, _ := json.Marshal(p)
	if !bytes.Equal(b, canonical) || p.Format != invitationFormat || p.ID == "" || p.GroupID == "" ||
		p.Version == 0 || p.Issuer == "" || p.Secret == "" || len(p.Signature) != ed25519.SignatureSize {
		return p, ErrInvite
	}
	if !validIssuer(p.Issuer) || !validID(p.ID) || !validID(p.GroupID) {
		return p, ErrInvite
	}
	admin, err := hex.DecodeString(p.Roster.Admin)
	if err != nil || len(admin) != ed25519.PublicKeySize || p.Roster.ID != p.GroupID || p.Roster.Version != p.Version ||
		len(p.RosterSig) != ed25519.SignatureSize || !ed25519.Verify(admin, p.message(), p.Signature) ||
		!ed25519.Verify(admin, p.Roster.message(), p.RosterSig) {
		return p, ErrInvite
	}
	return p, nil
}

// The loopback form is retained for local-only protocol tests and older records.
// Never let an invitation select an arbitrary endpoint or a redirect.
func validIssuer(raw string) bool {
	if addr, ok := strings.CutPrefix(raw, "tailcat:"); ok {
		return endpoint(addr) != nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || raw != "http://"+u.Host+u.Path {
		return false
	}
	instance, ok := strings.CutPrefix(u.Path, "/local/")
	return ok && validInstance(instance)
}

func validInstance(instance string) bool {
	return len(instance) > 0 && len(instance) <= 64 && strings.IndexFunc(instance, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) < 0
}

func validID(id string) bool {
	b, err := hex.DecodeString(id)
	return err == nil && len(b) == 16 && hex.EncodeToString(b) == id
}

func invitationHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func normalizedRoster(r *record) Roster {
	v := r.Roster
	v.Members = r.members()
	return v
}

// IssueInvitation binds the five-minute credential to the pairing endpoint.
func (s *Store) IssueInvitation(issuerURL string) (Invitation, error) {
	return s.IssueInvitationAt(issuerURL, s.now())
}

func (s *Store) IssueInvitationAt(issuerURL string, now time.Time) (Invitation, error) {
	return s.issue(issuerURL, now, "", 0, "")
}

func (s *Store) IssueReplacement(issuerURL, groupID string, version uint64, target string, confirm bool) (Invitation, error) {
	if !confirm {
		return Invitation{}, ErrConfirm
	}
	if target == "" {
		return Invitation{}, ErrReplaceTarget
	}
	return s.issue(issuerURL, s.now(), groupID, version, target)
}

func (s *Store) issue(issuerURL string, now time.Time, groupID string, version uint64, target string) (Invitation, error) {
	var out Invitation
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return out, ErrUnavailable
	}
	if r == nil || !r.status().CanInvite() {
		return out, ErrNotAdmin
	}
	if target != "" {
		if r.Roster.ID != groupID || r.Roster.Version != version {
			return out, ErrChanged
		}
		if err := r.checkTarget(target); err != nil {
			return out, err
		}
	}
	if !validIssuer(issuerURL) || strings.HasPrefix(issuerURL, "tailcat:") != (s.syncInfo != nil) {
		return out, ErrInvite
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return out, ErrSave
	}
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return out, ErrSave
	}
	p := invitationPayload{
		Replace:   target,
		Format:    invitationFormat,
		ID:        hex.EncodeToString(idBytes),
		GroupID:   r.Roster.ID,
		Version:   r.Roster.Version,
		Issuer:    strings.TrimRight(issuerURL, "/"),
		ExpiresAt: now.UTC().Add(InvitationTTL),
		Secret:    base64.RawURLEncoding.EncodeToString(secret),
		Roster:    normalizedRoster(r),
	}
	adminSeed := r.MemberSeed
	if len(adminSeed) != ed25519.SeedSize {
		return out, ErrNotAdmin
	}
	// Format 1 stored a single member outside the members array. The token
	// carries the normalized public roster, so sign that exact representation.
	p.RosterSig = ed25519.Sign(ed25519.NewKeyFromSeed(adminSeed), p.Roster.message())
	p.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(adminSeed), p.message())
	token, err := encodeInvitation(p)
	if err != nil {
		return out, ErrSave
	}
	for key, item := range s.invites {
		if item.cancelled || !now.Before(item.expires) {
			delete(s.invites, key)
		}
	}
	if len(s.invites) >= 128 || len(token) > 16384 {
		return out, ErrSave
	}
	s.invites[invitationHash(token)] = invitationRecord{expires: p.ExpiresAt}
	return Invitation{Token: token, ExpiresAt: p.ExpiresAt, Warning: invitationWarning()}, nil
}

// CancelInvitations invalidates every still-unused invitation for
// the current group. It never changes the roster.
func (s *Store) CancelInvitations() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil {
		return ErrUnavailable
	}
	if r == nil || !r.status().CanInvite() {
		return ErrNotAdmin
	}
	for key, item := range s.invites {
		item.cancelled = true
		s.invites[key] = item
	}
	return nil
}

// RedeemInvitation is called by the issuer endpoint. The mutex makes the
// first qualifying request the only one that can add a member.
func (s *Store) RedeemInvitation(token string, req JoinRequest) (JoinResult, error) {
	var out JoinResult
	s.mu.Lock()
	var notify func()
	defer func() {
		s.mu.Unlock()
		if notify != nil {
			notify()
		}
	}()
	p, err := decodeInvitation(token)
	if err != nil {
		return out, ErrInvite
	}
	if !opstore.ValidNode(req.Node) || !validPublic(req.MemberID) || !validPublic(req.Proof) || req.MemberID == req.Proof {
		return out, ErrInvite
	}
	if (req.Sync != nil) != (s.syncInfo != nil) || req.Sync != nil && !validSyncInfo(*req.Sync) {
		return out, ErrInvite
	}
	if !s.now().Before(p.ExpiresAt) {
		return out, ErrInviteExpired
	}
	r, err := s.read()
	if err != nil {
		return out, ErrUnavailable
	}
	if r == nil || !r.status().CanInvite() || r.Roster.ID != p.GroupID || r.Roster.Admin != p.Roster.Admin {
		return out, ErrInvite
	}
	for _, result := range r.Results {
		if result.InvitationID == p.ID {
			return out, ErrInviteUsed
		}
	}
	if p.Replace != "" {
		if err := r.checkTarget(p.Replace); err != nil {
			return out, err
		}
	}
	if r.Roster.Version != p.Version {
		return out, ErrInvite
	}
	item, ok := s.invites[invitationHash(token)]
	if !ok {
		return out, ErrInvite
	}
	if item.cancelled {
		return out, ErrInviteCancelled
	}
	out, notify, err = s.addMember(r, req, p.ID, p.Replace, item.expires)
	return out, err
}

// Both admission paths serialize the same signed roster and receipt in
// one replacement. Authorization is specific to the calling path.
func (s *Store) addMember(r *record, req JoinRequest, id, target string, expires time.Time) (JoinResult, func(), error) {
	var out JoinResult
	if err := r.checkApplicant(req, id, target); err != nil {
		return out, nil, err
	}
	if target != "" {
		r.retire(target, true)
	} else {
		r.Roster.Version++
		r.TransferSeq = nil
	}
	v := normalizedRoster(r)
	v.Members = append(v.Members, RosterMember{ID: req.MemberID, Node: req.Node, Role: "member", Proof: req.Proof})
	if req.Sync != nil {
		if r.Sync == nil {
			r.Sync = make(map[string]SyncInfo)
		}
		r.Sync[req.MemberID] = *req.Sync
		r.Sync[v.Admin] = *s.syncInfo
		for i, m := range v.Members {
			v.Members[i].Connection = r.Sync[m.ID].digest()
		}
		if !validDirectory(v, r.Sync) {
			return out, nil, ErrInvite
		}
	}
	adminSeed := r.MemberSeed
	if len(adminSeed) != ed25519.SeedSize {
		return out, nil, ErrNotAdmin
	}
	now := s.now()
	if !now.Before(expires) {
		return out, nil, ErrInviteExpired
	}
	signer := ed25519.NewKeyFromSeed(adminSeed)
	out = JoinResult{Roster: v, Signature: ed25519.Sign(signer, v.message()), MemberID: req.MemberID,
		InvitationID: id, CompletedAt: now, Sync: maps.Clone(r.Sync)}
	out.Seal = ed25519.Sign(signer, out.message())

	// The roster version consumes every invitation issued for the previous
	// version. One rename publishes that fact and the matching result together.
	r.prune(now)
	r.Format, r.Roster, r.Signature = 2, v, out.Signature
	r.Results = append(r.Results, out)
	r.preserveIssuer(r.Roster.Admin, s.node)
	if !r.valid(s.node) {
		return JoinResult{}, nil, ErrUnavailable
	}
	notify, err := s.publish(r, target)
	s.wakeExpiry()
	if err != nil {
		return JoinResult{}, notify, err
	}
	return out, notify, nil
}

func validPublic(raw string) bool {
	b, err := hex.DecodeString(raw)
	return err == nil && len(b) == ed25519.PublicKeySize && hex.EncodeToString(b) == raw
}
