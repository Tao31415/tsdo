//go:build s39

package netx

import (
	"net/netip"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/tsaddr"
	"tailscale.com/types/key"
)

// S39Sample describes the current send path of an authorized sync peer.
// The peer key and counters are private and used only for local comparison.
type S39Sample struct {
	Path   string
	key    key.NodePublic
	rx, tx int64
}

// Continues permits split send/receive updates, but a path change, a
// different peer or a counter reset invalidates the measurement interval.
func (s S39Sample) Continues(before S39Sample) bool {
	return s.Path != "" && s.Path == before.Path && s.key == before.key && s.rx >= before.rx && s.tx >= before.tx
}

func (s S39Sample) Advanced(before S39Sample) bool {
	return s.Continues(before) && s.rx > before.rx && s.tx > before.tx
}

func s39Sample(p *ipnstate.PeerStatus, remote bool) S39Sample {
	if p == nil || !p.Active || p.RxBytes <= 0 || p.TxBytes <= 0 || p.PeerRelay != "" {
		return S39Sample{}
	}
	s := S39Sample{rx: p.RxBytes, tx: p.TxBytes}
	switch {
	case p.CurAddr != "":
		// A direct route over the SSH control tailnet is not evidence
		// of an independent cross-network path. Never retain the address.
		if remote {
			ep, err := netip.ParseAddrPort(p.CurAddr)
			ip := ep.Addr().Unmap()
			if err != nil || ep.Port() == 0 || !ip.IsGlobalUnicast() ||
				tsaddr.CGNATRange().Contains(ip) || tsaddr.TailscaleULARange().Contains(ip) {
				return S39Sample{}
			}
		}
		s.Path = "direct"
	case p.Relay != "":
		// DERP is available without a selected direct path. Only a
		// separately confirmed network restriction proves relay-only.
		s.Path = "relay"
	}
	return s
}

// ObserveS39 does not dial, ping, refresh a grant or run a sync cycle.
// Only the data listener counts. Ignore pairing and roster verification.
func (n *TailcatNet) ObserveS39(member string, remote bool) S39Sample {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed || n.syncService == nil || member == "" {
		return S39Sample{}
	}
	status := n.syncService.server.Status()
	if status == nil {
		return S39Sample{}
	}
	for k, p := range status.Peer {
		if n.gate.peer(k).MemberID == member {
			s := s39Sample(p, remote)
			s.key = k
			return s
		}
	}
	return S39Sample{}
}
