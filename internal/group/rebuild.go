package group

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"
)

// Format 4 is a durable point of no return. It has neither a membership
// key nor a directory. Only the daemon may finish it, after all old links
// have closed. Read-only probes and every normal group operation fail closed.
const detached = 4

// Only public evidence survives. In particular, never embed a record,
// a SyncInfo, a delivery callback or an earlier generation here. Connection
// fields in signed rosters are commitments, not dialable addresses.
type priorGroup struct {
	ReplaceAfter map[string]time.Time  `json:"replace_after,omitempty"`
	Origin       []byte                `json:"origin,omitempty"`
	Latest       *rosterEvidence       `json:"latest,omitempty"`
	History      rosterEvidence        `json:"history"`
	Transfer     *succession           `json:"transfer,omitempty"`
	Pending      map[string]succession `json:"pending,omitempty"`
	Fork         *successionFork       `json:"fork,omitempty"`
	Conflicts    []string              `json:"conflicts,omitempty"`
	Seal         []byte                `json:"seal,omitempty"`
}

func (r *record) evidence() *priorGroup {
	return &priorGroup{
		History: rosterEvidence{r.Roster, r.Signature}, Transfer: r.Transfer,
		Pending: r.SuccessionPending, Fork: r.SuccessionConflict, Conflicts: r.Conflicts,
	}
}

// A decision or a fork can arrive without advancing the roster version.
// Bind the prompt to that evidence too, without exporting the evidence.
func (r *record) rebuildRevision() string {
	digest := sha256.Sum256(signedMessage("rebuild-selection", r.evidence()))
	return hex.EncodeToString(digest[:])
}

func (v Status) CanRebuild() bool {
	return v.State == Active && v.RebuildRevision != "" && (v.Role == "member" || v.SuccessionConflict)
}

func (p priorGroup) message(id, node string) []byte {
	p.Seal = nil
	return signedMessage("previous-group", struct {
		Group, Node string
		Evidence    priorGroup
	}{id, node, p})
}

func (r *record) validPrior(node string) bool {
	p := r.Prior
	if p == nil {
		return r.Format != detached
	}
	for member, deadline := range p.ReplaceAfter {
		if !validPublic(member) || deadline.IsZero() {
			return false
		}
	}
	v := p.History.Roster
	proof := keyID(r.proofSeed)
	if r.Format == standalone || !validID(r.Roster.ID) || !validID(v.ID) || v.ID == r.Roster.ID ||
		!verify(proof, p.message(r.Roster.ID, node), p.Seal) ||
		!verify(v.Admin, v.message(), p.History.Signature) || v.checkedAdmissions() == nil || p.Latest != nil && (!p.Latest.validHistory() || !p.Latest.Roster.extends(v)) {
		return false
	}
	// The seal belongs to this directory. Following a handoff the
	// founding replica, rather than this device, links the two groups.
	if len(p.Origin) != 0 {
		if r.Format != 2 || !verify(r.Roster.Proof, originMessage(v, r.Roster), p.Origin) {
			return false
		}
		node, proof = r.Roster.Node, r.Roster.Proof
	}
	local := slices.IndexFunc(v.Members, func(m RosterMember) bool { return m.Node == node && m.Proof == proof })
	if local < 0 || p.Fork != nil && !p.Fork.valid(v) || p.Transfer != nil && !p.Transfer.pending(v, v.Members[local].ID) {
		return false
	}
	for _, step := range p.Pending {
		if len(step.Receipt) == 0 || !step.valid(v.ID) {
			return false
		}
	}
	return true
}

func (r *record) validDetached(node string) bool {
	// Reject any extra state, including accidental copies of old secrets.
	want := record{Format: detached, Prior: r.Prior, Pause: r.Pause, Roster: roster{ID: r.Roster.ID, Node: node}}
	a, _ := json.Marshal(r)
	b, _ := json.Marshal(want)
	return bytes.Equal(a, b) && r.validPause()
}

func (r *record) detach(node string) *record {
	id := nonce()
	signer := ed25519.NewKeyFromSeed(r.proofSeed)
	p := r.evidence()
	p.Seal = ed25519.Sign(signer, p.message(id, node))
	next := &record{Format: detached, Roster: roster{ID: id, Node: node}, Prior: p, proofSeed: r.proofSeed}
	// Pauses belong to the replica. Retain them even though none of
	// the previous identities are members of the new group.
	if r.Pause != nil {
		pause := *r.Pause
		pause.Signature = ed25519.Sign(signer, pause.message(id))
		next.Pause = &pause
	}
	return next
}

// OnRebuild registers the transport reset used for both a live rebuild
// and recovery before the daemon starts serving. It must work offline.
func (s *Store) OnRebuild(fn func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onRebuild = fn
}

func (s *Store) Rebuild(id string, version uint64, member, revision string, confirm bool) (Status, error) {
	if !confirm {
		return Status{}, ErrConfirm
	}
	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	s.mu.Lock()
	r, err := s.read()
	if err != nil {
		s.mu.Unlock()
		return Status{}, ErrUnavailable
	}
	v := r.status()
	if !v.CanRebuild() || v.ID != id || v.Version != version || v.MemberID != member ||
		v.RebuildRevision != revision || s.joining != nil || s.applying != 0 {
		s.mu.Unlock()
		return Status{}, ErrChanged
	}
	next := r.detach(s.node)
	if !next.valid(s.node) {
		s.mu.Unlock()
		return Status{}, ErrUnavailable
	}
	if err := s.disconnectLocked(next, id); err != nil {
		return Status{}, err
	}
	return s.finishRebuild(next.Roster.ID)
}

// Called with pauseMu and mu held. Return with mu released. Rebuild and
// migration share one durable cutover and drain all old sync leases.
func (s *Store) disconnectLocked(next *record, id string) error {
	err := s.write(next, false)
	// A staging failure did not detach the old group. A directory sync
	// error may follow a successful rename, so check before returning.
	if err != nil {
		if current, readErr := s.read(); readErr == nil && current != nil && current.Roster.ID == id {
			s.mu.Unlock()
			return ErrSave
		}
	}
	var wait []chan struct{}
	for t := range s.transfers {
		t.cancel()
		wait = append(wait, t.done)
	}
	s.closeWindow()
	s.closeMigration()
	s.nearbyError = ""
	clear(s.invites)
	clear(s.challenges)
	s.syncInfo = nil
	disconnect := s.onDisconnect
	s.mu.Unlock()
	if disconnect != nil {
		disconnect("")
	}
	for _, done := range wait {
		<-done
	}
	if err != nil {
		return ErrSave
	}
	return nil
}

// ResumeRebuild runs under the daemon directory lease before starting
// listeners. Merely opening the device panel must never create a group.
func (s *Store) ResumeRebuild() error {
	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	s.mu.Lock()
	r, err := s.load()
	s.mu.Unlock()
	if err != nil || r == nil || r.Format != detached {
		return err
	}
	_, err = s.finishRebuild(r.Roster.ID)
	return err
}

func (s *Store) finishRebuild(expected string) (Status, error) {
	s.mu.Lock()
	reset := s.onRebuild
	s.mu.Unlock()
	// The disconnected record blocks every group operation during I/O.
	// A failed reset remains disconnected and is retried on daemon restart.
	if reset != nil && reset() != nil {
		return Status{}, ErrSave
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.load()
	if err != nil {
		return Status{}, ErrUnavailable
	}
	if old == nil || old.Format != detached || expected != old.Roster.ID {
		return Status{}, ErrChanged
	}
	r, err := s.newGroup(old, old.Roster.ID)
	if err != nil {
		return Status{}, err
	}
	r.Prior, r.Pause = old.Prior, old.Pause
	if !r.valid(s.node) || s.write(r, false) != nil {
		return Status{}, ErrSave
	}
	return r.status(), nil
}
