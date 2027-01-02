//go:build s39

package netx

import (
	"testing"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

func TestS39PathEvidence(t *testing.T) {
	peer := ipnstate.PeerStatus{Active: true, RxBytes: 10, TxBytes: 20, Relay: "test"}
	for _, tc := range []struct {
		name   string
		change func(*ipnstate.PeerStatus)
		want   string
	}{
		{"relay", func(*ipnstate.PeerStatus) {}, "relay"},
		{"direct-with-fallback", func(p *ipnstate.PeerStatus) { p.CurAddr = "synthetic" }, "direct"},
		{"peer-relay", func(p *ipnstate.PeerStatus) { p.PeerRelay = "synthetic" }, ""},
		{"inactive", func(p *ipnstate.PeerStatus) { p.Active = false }, ""},
		{"no-route", func(p *ipnstate.PeerStatus) { p.Relay = "" }, ""},
		{"no-data", func(p *ipnstate.PeerStatus) { p.RxBytes = 0 }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := peer
			tc.change(&p)
			if s39Sample(&p, false).Path != tc.want {
				t.Fatal("wrong path classification")
			}
		})
	}
	before := s39Sample(&peer, false)
	peer.RxBytes++
	if !s39Sample(&peer, false).Continues(before) || s39Sample(&peer, false).Advanced(before) {
		t.Fatal("one-way traffic counted as a round trip")
	}
	peer.TxBytes++
	after := s39Sample(&peer, false)
	if !after.Advanced(before) || after.Advanced(after) || before.Advanced(after) {
		t.Fatal("missing or stale traffic evidence")
	}
	replaced := after
	replaced.key = key.NewNode().Public()
	if replaced.Continues(before) || replaced.Advanced(before) {
		t.Fatal("another connection identity counted as the original peer")
	}
	peer.CurAddr = "synthetic"
	if s39Sample(&peer, false).Continues(before) || after.Continues(S39Sample{}) {
		t.Fatal("different or unknown paths counted as stable")
	}
	reset := after
	reset.rx--
	reset.tx++
	if reset.Continues(after) || !after.Continues(after) || (S39Sample{}).Continues(S39Sample{}) {
		t.Fatal("invalid counter continuity")
	}
}

func TestS39ControlPathExcluded(t *testing.T) {
	p := &ipnstate.PeerStatus{Active: true, RxBytes: 10, TxBytes: 20, Relay: "backup"}
	for _, addr := range []string{"invalid", "127.0.0.1:99", "[::1]:99", "100.64.0.1:42", "[::ffff:100.64.0.1]:42", "[fd7a:115c:a1e0::1]:42", "192.0.2.1:0"} {
		p.CurAddr = addr
		if s39Sample(p, true).Path != "" {
			t.Fatal("control, local or invalid endpoint counted as a physical path")
		}
	}
	for _, addr := range []string{"192.0.2.1:42", "[2001:db8::2]:42"} {
		p.CurAddr = addr
		if s39Sample(p, true).Path != "direct" {
			t.Fatal("independent endpoint was ignored")
		}
	}
	p.CurAddr = ""
	if s39Sample(p, true).Path != "relay" {
		t.Fatal("missing relay evidence")
	}
}
