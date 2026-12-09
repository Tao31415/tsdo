package netx

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/user"
	"runtime"
	"strings"

	"tsdo/internal/model"
)

// HostnamePrefix: every tsdo node names itself "tsdo-<something>" on the
// tailnet; peers are discovered by this convention.
const HostnamePrefix = "tsdo-"

type Peer struct {
	Hostname string   `json:"hostname"`
	DNSName  string   `json:"dns_name"`
	IPs      []string `json:"ips"`
	Online   bool     `json:"online"`
}

type Status struct {
	BackendState string   `json:"backend_state"`
	AuthURL      string   `json:"auth_url,omitempty"`
	SelfHost     string   `json:"self_host"`
	SelfIPs      []string `json:"self_ips"`
	Account      string   `json:"account,omitempty"`  // Tailscale login name
	Platform     string   `json:"platform,omitempty"` // node OS from Tailscale
}

type Config struct {
	StateDir string
	Hostname string
	SyncPort int
	Verbose  bool
	Logf     func(format string, args ...any)
}

// Net abstracts the two transport flavors:
//   - embedded tsnet node (default build)
//   - system tailscaled via LocalAPI (build tag "lite")
type Net interface {
	Mode() string
	Start(ctx context.Context) error
	Close() error
	Status(ctx context.Context) (Status, error)
	Peers(ctx context.Context) ([]Peer, error)
	Dial(ctx context.Context, addr string) (net.Conn, error)
	Listen(addr string) (net.Listener, error)
	HTTPClient() *http.Client
	WhoIs(ctx context.Context, remoteAddr string) (string, error)
}

// CurrentNodeInfo collects the local machine's identity from Tailscale and
// the OS. It never fails: unreachable tailscaled simply leaves the Tailscale
// specific fields empty and keeps hostname/platform/username fallbacks.
func CurrentNodeInfo(ctx context.Context, n Net, fallbackHostname string) model.NodeInfo {
	info := model.NodeInfo{
		Hostname: fallbackHostname,
		Platform: runtime.GOOS,
		Username: localUsername(),
	}
	if n == nil {
		return info
	}
	st, err := n.Status(ctx)
	if err != nil {
		return info
	}
	if st.SelfHost != "" {
		info.Hostname = st.SelfHost
	}
	if len(st.SelfIPs) > 0 {
		info.IPs = append([]string{}, st.SelfIPs...)
	}
	if st.Account != "" {
		info.Account = st.Account
	}
	if st.Platform != "" {
		info.Platform = st.Platform
	}
	return info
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
