//go:build lite

package netx

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"

	"tailscale.com/client/local"
)

// Transport and Variant describe this build for `tsdo version` / `info`.
const (
	Transport = "system"
	Variant   = "lite"
)

// New returns the system-tailscale transport: tsdo relies on an already
// installed and logged-in tailscaled. Much smaller binary, but the host must
// have Tailscale running.
func New(cfg Config) Net {
	return &liteNet{cfg: cfg, lc: &local.Client{}}
}

type liteNet struct {
	cfg Config
	lc  *local.Client
}

func (n *liteNet) Mode() string { return "system" }

func (n *liteNet) Start(ctx context.Context) error { return nil }

func (n *liteNet) Close() error { return nil }

func (n *liteNet) Status(ctx context.Context) (Status, error) {
	st, err := n.lc.Status(ctx)
	if err != nil {
		return Status{BackendState: "tailscale unreachable: " + err.Error()}, nil
	}
	return StatusFromIPN(st), nil
}

func (n *liteNet) Peers(ctx context.Context) ([]Peer, error) {
	st, err := n.lc.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("tailscale unreachable: %w", err)
	}
	return PeersFromStatus(st, n.cfg.Hostname), nil
}

func (n *liteNet) Dial(ctx context.Context, addr string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", addr)
}

// Listen binds the sync port to the machine's Tailscale IP so it is reachable
// from the tailnet but not from the LAN.
func (n *liteNet) Listen(addr string) (net.Listener, error) {
	port := addr
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		port = addr[i+1:]
	}
	// TSDO_SYNC_BIND overrides the bind host (e.g. 0.0.0.0 for environments
	// where the Tailscale IP is not directly bindable, such as WSL mirrored
	// networking).
	if host := os.Getenv("TSDO_SYNC_BIND"); host != "" {
		return net.Listen("tcp", net.JoinHostPort(host, port))
	}
	st, err := n.lc.Status(context.Background())
	if err != nil {
		return nil, fmt.Errorf("tailscale unreachable: %w", err)
	}
	if st.Self == nil || len(st.Self.TailscaleIPs) == 0 {
		return nil, fmt.Errorf("no tailscale IP yet (is `tailscale up` done?)")
	}
	return net.Listen("tcp", net.JoinHostPort(st.Self.TailscaleIPs[0].String(), port))
}

func (n *liteNet) HTTPClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return n.Dial(ctx, addr)
		},
	}}
}

func (n *liteNet) WhoIs(ctx context.Context, remoteAddr string) (string, error) {
	who, err := n.lc.WhoIs(ctx, remoteAddr)
	if err != nil {
		return "", err
	}
	if who.Node != nil {
		return who.Node.Name, nil
	}
	return "", nil
}
