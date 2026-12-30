package group

import (
	"context"
	"crypto/ed25519"
	"errors"
	"slices"
)

var ErrPaused = errors.New("sync_paused")

// Pause settings belong to this directory, never to the signed roster,
// invitation, or peer presentation. Bind the preference to a verified
// replica proof so a change of member ID cannot accidentally resume it.
type pauseSettings struct {
	All       bool     `json:"all,omitempty"`
	Proofs    []string `json:"proofs,omitempty"`
	Signature []byte   `json:"signature"`
}

func (p pauseSettings) message(id string) []byte {
	return signedMessage("local-pause", struct {
		Group  string
		All    bool
		Proofs []string `json:"proofs,omitempty"`
	}{id, p.All, p.Proofs})
}

func (r *record) validPause() bool {
	p := r.Pause
	if p == nil {
		return true
	}
	if r.Format == standalone || (!p.All && len(p.Proofs) == 0) || !slices.IsSorted(p.Proofs) {
		return false
	}
	for i, proof := range p.Proofs {
		if !validPublic(proof) || i > 0 && proof == p.Proofs[i-1] || proof == keyID(r.proofSeed) {
			return false
		}
	}
	return verify(keyID(r.proofSeed), p.message(r.Roster.ID), p.Signature)
}

// SyncPaused reports the effective block, including a pause on each peer.
// PausedAll alone represents the independent global switch.
func (v Status) SyncPaused() bool {
	if v.PausedAll {
		return true
	}
	for _, m := range v.Members {
		if m.ID != v.MemberID && !m.Paused {
			return false
		}
	}
	return len(v.Members) > 1
}

// SetPause applies an explicit desired state to the exact roster the
// user saw. It never edits membership or reuses a historical source ID.
func (s *Store) SetPause(id string, version uint64, target string, paused bool) (Status, error) {
	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	s.mu.Lock()
	wait, err := s.setPauseLocked(id, version, target, paused)
	s.mu.Unlock()
	// Release the store lock before draining. Outstanding requests may
	// themselves need it to finish authorization or release their slot.
	for _, done := range wait {
		<-done
	}
	if err != nil {
		return Status{}, err
	}
	view := s.Status()
	if view.State == Unavailable {
		return Status{}, ErrUnavailable
	}
	return view, nil
}

func (s *Store) setPauseLocked(id string, version uint64, target string, paused bool) ([]chan struct{}, error) {
	r, err := s.read()
	if err != nil {
		return nil, ErrUnavailable
	}
	v := r.status()
	if v.State != Active || v.ID != id || v.Version != version || target == v.MemberID {
		return nil, ErrChanged
	}
	p := r.Pause
	if p == nil {
		p = &pauseSettings{}
	}
	if target == "all" {
		p.All = paused
	} else {
		var proof string
		for _, m := range r.members() {
			if m.ID == target {
				proof = m.Proof
				break
			}
		}
		if proof == "" {
			return nil, ErrChanged
		}
		i, found := slices.BinarySearch(p.Proofs, proof)
		if paused && !found {
			p.Proofs = slices.Insert(p.Proofs, i, proof)
		}
		if !paused && found {
			p.Proofs = slices.Delete(p.Proofs, i, i+1)
		}
	}
	r.Pause = nil
	if p.All || len(p.Proofs) > 0 {
		p.Signature = ed25519.Sign(ed25519.NewKeyFromSeed(r.proofSeed), p.message(id))
		r.Pause = p
	}
	if s.write(r, false) != nil {
		err = ErrSave
	}
	var wait []chan struct{}
	if paused {
		for x := range s.transfers {
			if target == "all" || x.member == target {
				x.cancel()
				wait = append(wait, x.done)
			}
		}
	}
	return wait, err
}

type transfer struct {
	member string
	cancel context.CancelFunc
	done   chan struct{}
}

// BeginTransfer serializes admission with SetPause. Keep the lease through
// the last merge or response, but never hold the store lock over network I/O.
func (s *Store) BeginTransfer(ctx context.Context, member string) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.read()
	if err != nil || !s.connected(r) {
		return nil, nil, ErrUnavailable
	}
	v := r.status()
	if err := r.successionError(member); err != nil {
		return nil, nil, err
	}
	for _, m := range v.Members {
		if m.ID != member || m.ID == v.MemberID {
			continue
		}
		if m.Paused || v.PausedAll {
			return nil, nil, ErrPaused
		}
		ctx, cancel := context.WithCancel(ctx)
		x := &transfer{member, cancel, make(chan struct{})}
		if s.transfers == nil {
			s.transfers = make(map[*transfer]struct{})
		}
		s.transfers[x] = struct{}{}
		return ctx, func() {
			cancel()
			s.mu.Lock()
			delete(s.transfers, x)
			close(x.done)
			s.mu.Unlock()
		}, nil
	}
	return nil, nil, ErrChanged
}

// CommitTransfer orders the final local write against pause, removal and
// leave. No network work may run here. A response queued behind another
// merge can have lost its lease after it was decoded.
func (s *Store) CommitTransfer(ctx context.Context, apply func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	apply()
	return true
}
