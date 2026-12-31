package group

import (
	"bytes"
	"crypto/ed25519"
	"slices"
)

// Retain only public evidence on the signed departure. The old membership
// key authorizes a new review for this exact destination before it is erased.
// The replica must still sign a fresh claim over the live window and request.
type migrationReturn struct {
	Original  string       `json:"original"`
	Last      registration `json:"last"`
	Uncertain bool         `json:"uncertain,omitempty"`
	Authority []byte       `json:"authority"`
	Seal      []byte       `json:"seal"`
}

func migrationAuthority(history []byte, target string) []byte {
	return signedMessage("migration-return", struct {
		History []byte
		Target  string
	}{history, target})
}

func (m migrationReturn) message() []byte {
	m.Seal = nil
	return signedMessage("local-migration-return", m)
}

func (r *record) rememberMigration(pending *record, uncertain bool) {
	d := pending.Delivery
	m := r.MigrationReturn
	m.Last = registration{Group: pending.Roster.ID, Admin: pending.Roster.Admin,
		Version: pending.Roster.Version, Member: keyID(pending.MemberSeed), Replace: d.Replace}
	m.Uncertain = uncertain
	m.Seal = ed25519.Sign(ed25519.NewKeyFromSeed(r.proofSeed), m.message())
}

func (r *record) validMigrationReturn(node string) bool {
	m := r.MigrationReturn
	if m == nil {
		return true
	}
	a := m.Last
	return r.Format == 2 && len(r.LeaveSignature) != 0 && r.Revocation == nil &&
		validID(a.Group) && a.Group != r.Roster.ID && validPublic(a.Admin) && a.Version > 0 &&
		validPublic(a.Member) && (a.Replace == "" || validPublic(a.Replace)) &&
		slices.ContainsFunc(r.Roster.Members, func(old RosterMember) bool {
			return old.ID == m.Original && old.Node == node && old.Proof == keyID(r.proofSeed) && old.Role == "member"
		}) && verify(m.Original, migrationAuthority(r.Signature, a.Group), m.Authority) &&
		verify(keyID(r.proofSeed), m.message(), m.Seal)
}

func (r *record) migrationMember() string {
	if m := r.MigrationReturn; m != nil {
		return m.Original
	}
	return keyID(r.MemberSeed)
}

// Two reviews of a disconnected replica can have the same old roster
// and member ID. Reject a delayed proposal for a different local attempt.
func (r *record) matchesMigration(c MigrationClaim) bool {
	if !r.canMigrate() || r.migrationMember() != c.Member || !bytes.Equal(r.Signature, c.History.Signature) {
		return false
	}
	if m := r.MigrationReturn; m != nil {
		return c.Return != nil && m.Last == *c.Return && bytes.Equal(m.Authority, c.Membership)
	}
	return c.Return == nil
}

// Only the original admission slot or a still-unreplaced predecessor of
// an interrupted replacement is eligible. Never follow a later identity.
// A request that never arrived can still be verified for first admission.
func (c MigrationClaim) destination(v Roster) (string, bool) {
	var target string
	if a := c.Return; a != nil {
		if a.Group != v.ID || a.Version == 0 || a.Version > v.Version || a.Admin != v.adminAt(a.Version) ||
			!validPublic(a.Member) || a.Replace != "" && !validPublic(a.Replace) {
			return "", false
		}
		for _, m := range v.Members {
			if m.Node == c.Node && m.Proof == c.Proof {
				if !a.matches(v, m.ID) {
					return "", false
				}
				target = m.ID
			}
		}
		if target == "" && a.Replace != "" {
			return "", false
		}
	}
	known, err := v.matchReplica(c.Node, c.Proof, target)
	return target, err == nil && known == (target != "")
}

// A retained result must be delivered by its issuer. A fresh verification
// can never consume or renew that result.
func (s *Store) canReplaceMigration(r *record, target string) bool {
	if target == "" {
		return true
	}
	if s.now().Before(r.Prior.ReplaceAfter[target]) {
		return false
	}
	return r.checkTarget(target) == nil && !slices.ContainsFunc(r.Results, func(j JoinResult) bool {
		return j.MemberID == target && s.now().Before(j.CompletedAt.Add(ResultTTL))
	})
}
