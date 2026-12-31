package group

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// Bind the exact previous roster to the founding membership of this
// rebuilt group. The founder need not remain online or even a member.
// Only a digest of the sealed evidence is included in public handoffs.
func originMessage(previous, target Roster) []byte {
	return signedMessage("rebuild-origin", struct {
		Previous, Group, Founder string
	}{previous.digest(), target.ID, target.adminAt(1)})
}

func (p *priorGroup) digest() string {
	if p == nil {
		return ""
	}
	h := sha256.Sum256(signedMessage("handoff-prior", p))
	return hex.EncodeToString(h[:])
}

// The origin remains stable through later transfers. Each offer commits
// to the latest authenticated evidence, including any additional removals.
func (r *record) preparePrior(node string, now time.Time) string {
	p := r.Prior
	if p == nil {
		return ""
	}
	key := ed25519.NewKeyFromSeed(r.proofSeed)
	if len(p.Origin) == 0 {
		p.Origin = ed25519.Sign(key, originMessage(p.History.Roster, r.Roster))
	}
	// A successor has no receipts to consult. Preserve just the cutoff
	// for a live previous-group replica, never a query or a receipt.
	for id, until := range p.ReplaceAfter {
		if !now.Before(until) || r.Roster.removal(id) != nil {
			delete(p.ReplaceAfter, id)
		}
	}
	history := p.History.Roster
	if p.Latest != nil {
		history = p.Latest.Roster
	}
	previous := make(map[string]string, len(history.Members))
	for _, m := range history.Members {
		previous[m.Node] = m.Proof
	}
	eligible := make(map[string]bool)
	for _, m := range r.Roster.Members {
		if previous[m.Node] == m.Proof {
			eligible[m.ID] = true
		}
	}
	for _, j := range r.Results {
		until := j.CompletedAt.Add(ResultTTL)
		if !now.Before(until) || !eligible[j.MemberID] {
			continue
		}
		if p.ReplaceAfter == nil {
			p.ReplaceAfter = make(map[string]time.Time)
		}
		p.ReplaceAfter[j.MemberID] = until
	}
	p.Seal = ed25519.Sign(key, p.message(r.Roster.ID, node))
	return p.digest()
}

// Called only for the exact accepted offer and signed release. Install
// the evidence in the same durable write as the new administrator's receipt.
func (r *record) acceptPrior(p Presentation) bool {
	if p.Prior.digest() != p.Transfer.PriorDigest {
		return false
	}
	if p.Prior == nil {
		return r.Prior == nil
	}
	if len(p.Prior.Origin) == 0 {
		return false
	}
	var sender, recipient RosterMember
	for _, m := range r.Roster.Members {
		switch m.ID {
		case p.From:
			sender = m
		case p.To:
			recipient = m
		}
	}
	if !verify(sender.Proof, p.Prior.message(r.Roster.ID, sender.Node), p.Prior.Seal) {
		return false
	}
	node := recipient.Node
	prior := *p.Prior
	prior.Seal = ed25519.Sign(ed25519.NewKeyFromSeed(r.proofSeed), prior.message(r.Roster.ID, node))
	r.Prior = &prior
	return r.validPrior(node)
}
