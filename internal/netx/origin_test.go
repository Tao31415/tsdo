package netx

import (
	"reflect"
	"testing"

	"tsdo/internal/model"
)

func TestParseAddressDropsPortZoneAndCIDR(t *testing.T) {
	tests := map[string]string{
		"192.0.2.10/24":       "192.0.2.10",
		"[2001:db8::10]:8421": "2001:db8::10",
		"fe80::1%en0/64":      "fe80::1",
		"2001:db8::10":        "2001:db8::10",
		"not-an-address":      "",
		"[2001:db8::10]":      "2001:db8::10",
		"2001:db8::10/128":    "2001:db8::10",
	}
	for raw, want := range tests {
		got := parseAddress(raw)
		if want == "" {
			if got.IsValid() {
				t.Errorf("parseAddress(%q) = %q, want invalid", raw, got)
			}
			continue
		}
		if got.String() != want {
			t.Errorf("parseAddress(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestPublicCandidatesOnlyUseLocalGlobalIPs(t *testing.T) {
	got := publicCandidates([]string{
		"192.168.1.20",
		"203.0.113.8:1234",
		"203.0.113.8",
		"2001:db8::8/64",
		"fe80::1%en0",
		"127.0.0.1",
	})
	// Documentation and test-net addresses are still global-unicast from the
	// filtering perspective. Ports, duplicates, private and link-local values
	// are removed.
	want := []string{"2001:db8::8", "203.0.113.8"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("publicCandidates() = %#v, want %#v", got, want)
	}
}

func TestNodeInfoWithAddressesKeepsFourAvailabilityStates(t *testing.T) {
	base := model.NodeInfo{Node: "n", IPs: []string{"192.168.1.20"}, Account: "old@example.invalid"}
	tests := []struct {
		name         string
		sync, verify string
	}{
		{"both", "fd7a::1", "fd7a::2"},
		{"sync-only", "fd7a::1", ""},
		{"verify-only", "", "fd7a::2"},
		{"neither", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := nodeInfoWithAddresses(base, tc.sync, tc.verify)
			if got.SyncIP != tc.sync || got.VerifyIP != tc.verify {
				t.Fatalf("tunnel addresses = (%q, %q), want (%q, %q)", got.SyncIP, got.VerifyIP, tc.sync, tc.verify)
			}
			if got.Account != base.Account || !reflect.DeepEqual(got.IPs, base.IPs) {
				t.Fatalf("legacy metadata changed: %#v", got)
			}
		})
	}
}

func TestNodeInfoCandidatesNormalizeCachedValues(t *testing.T) {
	base := model.NodeInfo{IPs: []string{"192.168.1.4", "203.0.113.8:9000"}, Candidates: []string{"203.0.113.8", "198.51.100.2:1234", "10.0.0.1"}}
	got := nodeInfoWithAddresses(base, "", "")
	want := []string{"198.51.100.2", "203.0.113.8"}
	if !reflect.DeepEqual(got.Candidates, want) {
		t.Fatalf("normalized candidates = %#v, want %#v", got.Candidates, want)
	}
}

func TestPublicCandidatesIgnoreSharedAndMappedDuplicates(t *testing.T) {
	got := publicCandidates([]string{
		"100.64.1.10:80", "100.127.255.255", "198.19.1.1", "0.1.2.3", "240.0.0.1",
		"[::ffff:203.0.113.7]:999", "203.0.113.7:9000", "[::ffff:10.0.0.1]:8000",
		"[2001:db8::4%en0]:443", "2001:db8::4/64", "fd7a:115c:a1e0::1",
		"198.51.100.8:not-a-port", "198.51.100.8/99", "198.51.100.8:70000",
	})
	if !reflect.DeepEqual(got, []string{"2001:db8::4", "203.0.113.7"}) {
		t.Errorf("unexpected public candidates: %v", got)
	}
}
