package netx

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/user"
	"runtime"
	"slices"
	"strings"

	"github.com/tailscale/tailcat"
	"tailscale.com/net/tsaddr"

	"tsdo/internal/model"
)

const Transport = "tailcat"

type Peer struct {
	MemberID string `json:"member_id"`
	Node     string `json:"node"`
	// URL is an opaque transport endpoint selected by the owning Net. It is
	// deliberately absent from public status and may be backed by Tailcat.
	URL string `json:"-"`
}

// Net is the peer discovery and HTTP transport required by the sync engine.
type Net interface {
	Peers(ctx context.Context) ([]Peer, error)
	HTTPClient() *http.Client
}

func CurrentNodeInfo(hostname string) model.NodeInfo {
	return nodeInfoWithAddresses(model.NodeInfo{
		Hostname: hostname,
		Platform: runtime.GOOS,
		Username: localUsername(),
		IPs:      localInterfaceIPs(),
	}, "", "")
}

// Enumerate only the local interfaces. Tailcat runs in a userspace netstack.
func localInterfaceIPs() []string {
	interfaces, _ := net.Interfaces()
	var out []string
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, raw := range addrs {
			out = append(out, raw.String())
		}
	}
	return out
}

// Interface prefixes and literal endpoints only. Never resolve hostnames or
// accept a malformed port. Collapse IPv4-mapped IPv6 before classification.
func parseAddress(raw string) netip.Addr {
	raw = strings.TrimSpace(raw)
	if endpoint, err := netip.ParseAddrPort(raw); err == nil {
		return endpoint.Addr().WithZone("").Unmap()
	}
	if host, bits, ok := strings.Cut(raw, "/"); ok {
		host, _, _ = strings.Cut(host, "%")
		p, err := netip.ParsePrefix(host + "/" + bits)
		if err != nil {
			return netip.Addr{}
		}
		return p.Addr().Unmap()
	}
	if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
		raw = raw[1 : len(raw)-1]
	}
	addr, _ := netip.ParseAddr(raw)
	return addr.WithZone("").Unmap()
}

func uniqueSorted(values []string) []string {
	slices.Sort(values)
	return slices.Compact(values)
}

func publicCandidates(local []string, servers ...*tailcat.Server) []string {
	var out []string
	add := func(values []string) {
		for _, raw := range values {
			if addr := parseAddress(raw); publicCandidate(addr) {
				out = append(out, addr.String())
			}
		}
	}
	add(local)
	for _, server := range servers {
		if server != nil {
			if status := server.Status(); status != nil && status.Self != nil {
				// No peer, DERP region, relay or observed remote address.
				add(status.Self.Addrs)
			}
		}
	}
	return uniqueSorted(out)
}

var (
	globalIPv6  = netip.MustParsePrefix("2000::/3")
	benchmarkV4 = netip.MustParsePrefix("198.18.0.0/15")
)

func publicCandidate(addr netip.Addr) bool {
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	if addr.Is6() {
		return globalIPv6.Contains(addr)
	}
	// IsGlobalUnicast also includes shared, benchmark and reserved space.
	first := addr.As4()[0]
	return first != 0 && first < 240 && !tsaddr.CGNATRange().Contains(addr) && !benchmarkV4.Contains(addr)
}

// Only the two named persistent listeners are eligible. Pairing servers,
// disposable windows and outbound clients have no path to this snapshot.
func nodeInfoWithServices(base model.NodeInfo, sync, verify *service) model.NodeInfo {
	address := func(s *service) string {
		if s != nil && s.server != nil {
			if addr := s.server.Addr(); addr.Is6() && !addr.Is4In6() {
				return addr.String()
			}
		}
		return ""
	}
	return nodeInfoWithAddresses(base, address(sync), address(verify), sync, verify)
}

func nodeInfoWithAddresses(base model.NodeInfo, syncIP, verifyIP string, services ...*service) model.NodeInfo {
	out := base
	out.SyncIP, out.VerifyIP = syncIP, verifyIP
	out.IPs = nil
	for _, raw := range base.IPs {
		a := parseAddress(raw)
		if (a.IsPrivate() || a.IsLinkLocalUnicast()) && !tsaddr.TailscaleULARange().Contains(a) {
			out.IPs = append(out.IPs, a.String())
		}
	}
	out.IPs = uniqueSorted(out.IPs)
	var servers []*tailcat.Server
	for _, service := range services {
		if service != nil {
			servers = append(servers, service.server)
		}
	}
	values := append(slices.Clone(base.IPs), base.Candidates...)
	out.Candidates = publicCandidates(values, servers...)
	return out
}

func localUsername() string {
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	if name == "" {
		name = os.Getenv("USER")
	}
	if name == "" {
		name = os.Getenv("USERNAME")
	}
	// Windows reports DOMAIN\user; keep just the user part for display.
	if i := strings.LastIndex(name, `\`); i >= 0 {
		name = name[i+1:]
	}
	return name
}
