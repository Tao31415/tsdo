//go:build !lite

package netx

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"tailscale.com/tsnet"
)

// Transport and Variant describe this build for `tsdo version` / `info`.
const (
	Transport = "tsnet"
	Variant   = "full"
)

// New returns the embedded-tsnet transport: tsdo runs its own Tailscale node
// inside the process. No system tailscaled, no root, no separate login tool;
// first run prints an auth URL (or set TS_AUTHKEY).
func New(cfg Config) Net {
	logf := cfg.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	n := &tsnetNet{cfg: cfg, stop: make(chan struct{})}
	n.srv = &tsnet.Server{
		Dir:      filepath.Join(cfg.StateDir, "tsnet"),
		Hostname: cfg.Hostname,
		UserLogf: func(format string, args ...any) {
			logf("[tsnet] %s", strings.TrimSpace(fmt.Sprintf(format, args...)))
		},
	}
	if cfg.Verbose {
		n.srv.Logf = func(format string, args ...any) {
			logf("[tsnet-debug] "+format, args...)
		}
	}
	return n
}

type tsnetNet struct {
	cfg  Config
	srv  *tsnet.Server
	stop chan struct{}
	once sync.Once
}

func (n *tsnetNet) Mode() string { return "tsnet" }

func (n *tsnetNet) Start(ctx context.Context) error {
	if err := n.srv.Start(); err != nil {
		return err
	}
	go func() {
		for {
			upCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			_, err := n.srv.Up(upCtx)
			cancel()
			if err == nil {
				return
			}
			select {
			case <-n.stop:
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
	return nil
}

func (n *tsnetNet) Close() error {
	n.once.Do(func() { close(n.stop) })
	return n.srv.Close()
}

func (n *tsnetNet) Status(ctx context.Context) (Status, error) {
	lc, err := n.srv.LocalClient()
	if err != nil {
		return Status{BackendState: "starting"}, nil
	}
	st, err := lc.Status(ctx)
	if err != nil {
		return Status{BackendState: "starting"}, nil
	}
	return StatusFromIPN(st), nil
}

func (n *tsnetNet) Peers(ctx context.Context) ([]Peer, error) {
	lc, err := n.srv.LocalClient()
	if err != nil {
		return nil, err
	}
	st, err := lc.Status(ctx)
	if err != nil {
		return nil, err
	}
	return PeersFromStatus(st, n.cfg.Hostname), nil
}

func (n *tsnetNet) Dial(ctx context.Context, addr string) (net.Conn, error) {
	return n.srv.Dial(ctx, "tcp", addr)
}

func (n *tsnetNet) Listen(addr string) (net.Listener, error) {
	return n.srv.Listen("tcp", addr)
}

func (n *tsnetNet) HTTPClient() *http.Client { return n.srv.HTTPClient() }

func (n *tsnetNet) WhoIs(ctx context.Context, remoteAddr string) (string, error) {
	lc, err := n.srv.LocalClient()
	if err != nil {
		return "", err
	}
	who, err := lc.WhoIs(ctx, remoteAddr)
	if err != nil {
		return "", err
	}
	if who.Node != nil {
		return who.Node.Name, nil
	}
	return "", nil
}
