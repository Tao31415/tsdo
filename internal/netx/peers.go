package netx

import (
	"os"
	"runtime"
	"sort"
	"strings"

	"tailscale.com/ipn/ipnstate"
)

// peerPrefixes returns allowed tailnet hostname prefixes. The default keeps
// the tsdo-* convention; TSDO_PEER_PREFIX overrides it with a comma-separated
// list (an empty value disables filtering, useful when machines keep their
// existing tailnet names).
func peerPrefixes() []string {
	v := os.Getenv("TSDO_PEER_PREFIX")
	if v == "" {
		return []string{HostnamePrefix}
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func hasPrefix(host string, prefixes []string) bool {
	if len(prefixes) == 0 {
		return true
	}
	for _, p := range prefixes {
		if strings.HasPrefix(host, p) {
			return true
		}
	}
	return false
}

func PeersFromStatus(st *ipnstate.Status, selfHost string) []Peer {
	if st == nil {
		return nil
	}
	prefixes := peerPrefixes()
	seen := map[string]bool{}
	var out []Peer
	for _, ps := range st.Peer {
		if ps == nil {
			continue
		}
		host := ps.HostName
		if host == "" || !hasPrefix(host, prefixes) {
			continue
		}
		if host == selfHost || seen[host] {
			continue
		}
		seen[host] = true
		p := Peer{Hostname: host, DNSName: ps.DNSName, Online: ps.Online}
		for _, ip := range ps.TailscaleIPs {
			p.IPs = append(p.IPs, ip.String())
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hostname < out[j].Hostname })
	return out
}

func StatusFromIPN(st *ipnstate.Status) Status {
	ns := Status{}
	if st == nil {
		return ns
	}
	ns.BackendState = st.BackendState
	ns.AuthURL = st.AuthURL
	ns.Platform = runtime.GOOS
	if st.Self != nil {
		ns.SelfHost = st.Self.HostName
		if st.Self.OS != "" {
			ns.Platform = st.Self.OS
		}
		if up, ok := st.User[st.Self.UserID]; ok {
			ns.Account = up.LoginName
		}
		for _, ip := range st.Self.TailscaleIPs {
			ns.SelfIPs = append(ns.SelfIPs, ip.String())
		}
	}
	return ns
}
