package netx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tailscale/tailcat"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"tsdo/internal/discovery"
	"tsdo/internal/group"
	"tsdo/internal/model"
)

const pairingPort = discovery.Port

type TailcatConfig struct {
	StateDir   string
	SyncPort   int
	DERPMapURL string
	Groups     *group.Store
	Discovery  discovery.MDNS
	LocalInfo  func() model.NodeInfo
	OnInfo     func(model.NodeInfo)
}

// The local daemon never waits for DERP on startup. Only group operations
// and the background engine start the listeners, with a bounded context.
type TailcatNet struct {
	cfg                                     TailcatConfig
	ctx                                     context.Context
	mu                                      sync.Mutex
	state                                   *diskState
	closed                                  bool
	syncHandler, pairHandler                http.Handler
	syncService, verifyService, pairService *service
	clients                                 map[string]*link
	probes                                  map[*tunnel]string
	gate                                    gate
	stop                                    context.CancelFunc
	windows                                 sync.WaitGroup
	seen                                    map[string]selection
	localInfo                               model.NodeInfo
	nextInfo                                time.Time
}

type service struct {
	server *tailcat.Server
	http   *http.Server
	addr   string
}

func NewTailcat(ctx context.Context, cfg TailcatConfig) *TailcatNet {
	if cfg.SyncPort == 0 {
		cfg.SyncPort = 8421
	}
	ctx, stop := context.WithCancel(ctx)
	n := &TailcatNet{ctx: ctx, stop: stop, seen: make(map[string]selection), cfg: cfg, clients: make(map[string]*link), gate: gate{groups: cfg.Groups}}
	if cfg.Groups != nil {
		cfg.Groups.OnDisconnect(n.disconnect)
		cfg.Groups.OnRebuild(n.rotateIdentity)
	}
	n.refreshInfoLocked()
	return n
}

func (n *TailcatNet) disconnect(member string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return
	}
	in := n.gate.disconnect(member)
	var out []*link
	for host, c := range n.clients {
		if member == "" || c.peer.MemberID == member {
			delete(n.clients, host)
			out = append(out, c)
		}
	}
	for probe, id := range n.probes {
		if member == "" || member == id {
			probe.interrupt()
		}
	}
	if member == "" {
		// A group boundary must close both directions before a new
		// administrator can listen. Do not leave retiring clients live.
		for _, c := range out {
			c.close()
		}
		n.closeServices()
		clear(n.seen)
		return
	}
	n.retire(in, out)
}

// A WireGuard shutdown drops even the TCP FIN. Revoke grants, interrupt HTTP
// and detach links immediately, then allow the stack to send its close packets
// before discarding the routes. Never hold up the roster change for this.
func (n *TailcatNet) retire(in []inbound, out []*link) {
	if len(in)+len(out) == 0 {
		return
	}
	for _, c := range out {
		c.sync.interrupt()
		c.verify.interrupt()
	}
	n.windows.Go(func() {
		select {
		case <-time.After(250 * time.Millisecond):
		case <-n.ctx.Done():
		}
		for _, c := range out {
			c.close()
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		for _, p := range in {
			if n.syncService != nil && n.syncService.server == p.server && !n.gate.allowed(p.key) {
				p.server.DisconnectClient(p.key)
			}
		}
	})
}

// Bind is called once before handing the transport to the engine or local API.
func (n *TailcatNet) Bind(syncMux, pairMux http.Handler) {
	n.syncHandler, n.pairHandler = syncMux, pairMux
}

func (n *TailcatNet) listen(ctx context.Context, d *diskState, k serviceKey, port uint16, allow func(key.NodePublic) bool, handler func(*tailcat.Server) http.Handler) (*service, error) {
	// With a persisted region Tailcat can start an entire network stack
	// without checking ctx. Don't start the next listener during shutdown.
	if ctx.Err() != nil || n.ctx.Err() != nil {
		return nil, errIdentity
	}
	srv := &tailcat.Server{Key: k.Key, PresharedKey: k.PSK, Region: d.Region, AllowClient: allow, Logf: logger.Discard}
	ln, err := srv.Listen(ctx, "tcp", fmt.Sprintf(":%d", port))
	if err != nil || ctx.Err() != nil || n.ctx.Err() != nil {
		srv.Close()
		return nil, errIdentity
	}
	h := &http.Server{Handler: handler(srv), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 30 * time.Second,
		MaxHeaderBytes: 16 << 10, ErrorLog: logger.StdLogger(logger.Discard),
		BaseContext: func(net.Listener) context.Context { return n.ctx }}
	if k.Key.Public() == d.Sync.Key.Public() || k.Key.Public() == d.Verify.Key.Public() {
		n.gate.track(h, srv, k.Key.Public() == d.Sync.Key.Public())
	}
	s := &service{server: srv, http: h, addr: string(srv.TailcatAddr())}
	go h.Serve(ln)
	return s, nil
}

func (n *TailcatNet) closeServices() {
	for _, s := range []*service{n.syncService, n.verifyService, n.pairService} {
		if s != nil {
			s.http.Close()
			s.server.Close()
		}
	}
	n.syncService, n.verifyService, n.pairService = nil, nil, nil
	n.refreshInfoLocked()
}

func (n *TailcatNet) ensure(ctx context.Context, pairing bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed || n.ctx.Err() != nil || n.cfg.SyncPort < 1 || n.cfg.SyncPort > 65535 {
		return errIdentity
	}
	if g := n.cfg.Groups.Status(); g.State == group.Unavailable || !pairing && g.State != group.Active {
		return group.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if n.state == nil {
		d, err := loadIdentity(ctx, n.cfg)
		if err != nil {
			return err
		}
		n.state = d
	}
	d := n.state
	if n.syncService == nil || n.verifyService == nil {
		// Retry only a missing listener. A single address can be recorded
		// locally but cannot bind the signed directory or authorize sync.
		var syncErr, verifyErr error
		if n.syncService == nil {
			n.syncService, syncErr = n.listen(ctx, d, d.Sync, d.Port, n.gate.allowed, func(s *tailcat.Server) http.Handler { return n.gate.syncHandler(s, n.syncHandler) })
		}
		if n.verifyService == nil {
			n.verifyService, verifyErr = n.listen(ctx, d, d.Verify, d.Port, func(key.NodePublic) bool { return n.cfg.Groups.Status().State == group.Active }, n.gate.verifyHandler)
		}
		if syncErr != nil || verifyErr != nil {
			n.refreshInfoLocked()
			return errIdentity
		}
		if err := n.cfg.Groups.SetSyncInfo(group.SyncInfo{SyncAddr: n.syncService.addr, VerifyAddr: n.verifyService.addr, Port: d.Port}); err != nil {
			n.closeServices()
			n.state = nil
			return errIdentity
		}
		n.refreshInfoLocked()
	}
	return n.ensureIssuer(ctx, d)
}

// Sample on startup, listener changes and background discovery cycles. No
// network or interface lookup ever runs while a local edit holds the Core lock.
func (n *TailcatNet) refreshInfoLocked() {
	if n.cfg.OnInfo == nil || n.cfg.LocalInfo == nil {
		return
	}
	// Shutdown still needs to clear tunnel addresses, but must not wait
	// for another interface scan. Cache only the local, pre-tunnel data.
	if n.ctx.Err() == nil {
		base := n.cfg.LocalInfo()
		base.Account = ""
		n.localInfo = base.Clone()
		n.nextInfo = time.Now().Add(5 * time.Second)
	}
	n.cfg.OnInfo(nodeInfoWithServices(n.localInfo, n.syncService, n.verifyService))
}

func (n *TailcatNet) ensureIssuer(ctx context.Context, d *diskState) error {
	if n.pairService == nil && n.cfg.Groups.CanServePairing() {
		pairService, err := n.listen(ctx, d, d.Pair, pairingPort, func(key.NodePublic) bool { return n.cfg.Groups.CanServePairing() }, func(*tailcat.Server) http.Handler { return n.pairHandler })
		if err != nil {
			return err
		}
		n.pairService = pairService
	}
	return nil
}

// Pairing starts the private endpoints for a local invitation or application.
// All failures crossing the API boundary are stable, non-secret error codes.
func (n *TailcatNet) Pairing(ctx context.Context) (string, error) {
	if err := n.ensure(ctx, true); err != nil {
		if errors.Is(err, group.ErrInviteOffline) {
			return "", group.ErrInviteOffline
		}
		return "", group.ErrUnavailable
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return "", group.ErrUnavailable
	}
	if n.pairService == nil {
		return "", nil
	}
	return "tailcat:" + n.pairService.addr, nil
}

func (n *TailcatNet) Close() error {
	n.stop()
	defer n.windows.Wait()
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return nil
	}
	n.closed = true
	for _, c := range n.clients {
		c.close()
	}
	clear(n.clients)
	n.closeServices()
	return nil
}

// Dial only through the selected WireGuard peer. No proxy, redirects, DNS
// fallback, or address supplied in the URL can change the destination.
type tunnel struct {
	client    *tailcat.Client
	transport *http.Transport
	cancel    context.CancelFunc
	stale     atomic.Bool
}

// A restarted listener has forgotten both its WireGuard peers and the
// short-lived sync grants. A previously started Tailcat client skips the
// initial handshake even on a new TCP dial. Discard the pair at the next
// discovery cycle, never replay the request or reset a healthy HTTP denial.
func (t *tunnel) roundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.transport.RoundTrip(req)
	if err != nil && !errors.Is(req.Context().Err(), context.Canceled) {
		t.stale.Store(true)
	}
	return resp, err
}

type tunnelConn struct {
	net.Conn
	unregister func() bool
}

func (c *tunnelConn) Close() error {
	c.unregister()
	return c.Conn.Close()
}

func newTunnel(addr string, k key.NodePrivate, port uint16) *tunnel {
	return newTunnelWithDialTimeout(addr, k, port, 5*time.Second)
}

func newTunnelWithDialTimeout(addr string, k key.NodePrivate, port uint16, dialTimeout time.Duration) *tunnel {
	c := &tailcat.Client{Server: tailcat.Addr(addr), Key: k, Logf: logger.Discard}
	lifetime, stop := context.WithCancel(context.Background())
	tr := &http.Transport{MaxConnsPerHost: 4, IdleConnTimeout: 25 * time.Second, ResponseHeaderTimeout: 8 * time.Second, MaxResponseHeaderBytes: 16 << 10,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			// http.Transport may detach a dial from the originating request.
			ctx, cancel := context.WithTimeout(ctx, dialTimeout)
			defer cancel()
			detach := context.AfterFunc(lifetime, cancel)
			defer detach()
			conn, err := c.DialTCPPort(ctx, port)
			if err != nil {
				return nil, &net.OpError{Op: "dial", Net: "tailcat", Err: errOffline}
			}
			// Also interrupt a verification request outside a transfer lease.
			return &tunnelConn{conn, context.AfterFunc(lifetime, func() { conn.Close() })}, nil
		}}
	return &tunnel{client: c, transport: tr, cancel: stop}
}

func (t *tunnel) interrupt() {
	t.cancel()
	t.transport.CloseIdleConnections()
}

func (t *tunnel) close() {
	t.interrupt()
	t.client.Close()
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// The short-lived pairing client is never reused for group verification.
func (n *TailcatNet) PairClient(addr string) (*http.Client, func()) {
	t := newTunnel(addr, key.NewNode(), pairingPort)
	return &http.Client{Transport: t.transport, Timeout: 6 * time.Second, CheckRedirect: noRedirect}, t.close
}

var errOffline = errors.New("peer unavailable")

type link struct {
	peer         group.SyncPeer
	verify, sync *tunnel
	mu           sync.Mutex
	revision     string
	until        time.Time
}

func (l *link) close() { l.verify.close(); l.sync.close() }

func (n *TailcatNet) Peers(ctx context.Context) ([]Peer, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	n.mu.Lock()
	if !n.closed && time.Now().After(n.nextInfo) {
		n.refreshInfoLocked()
	}
	n.mu.Unlock()
	if n.cfg.Groups.Status().State != group.Active {
		return nil, nil
	}
	if err := n.ensure(ctx, false); err != nil {
		return nil, errOffline
	}
	n.mu.Lock()
	snapshot := n.cfg.Groups.Network()
	defer n.mu.Unlock()
	if n.closed {
		return nil, errOffline
	}
	var out []Peer
	active := map[string]bool{}
	for _, p := range snapshot.Peers {
		host := "peer-" + p.MemberID
		active[host] = true
		if old := n.clients[host]; old != nil && (old.peer != p || old.sync.stale.Load() || old.verify.stale.Load()) {
			old.close()
			delete(n.clients, host)
		}
		if n.clients[host] == nil {
			keys, ok := n.state.Clients[p.MemberID]
			if !ok {
				keys = clientKeys{Verify: key.NewNode(), Sync: key.NewNode()}
				n.state.Clients[p.MemberID] = keys
				if n.cfg.saveIdentity(n.state) != nil {
					delete(n.state.Clients, p.MemberID)
					return nil, errIdentity
				}
			}
			n.clients[host] = &link{peer: p, verify: newTunnel(p.Info.VerifyAddr, keys.Verify, p.Info.Port), sync: newTunnel(p.Info.SyncAddr, keys.Sync, p.Info.Port)}
		}
		out = append(out, Peer{MemberID: p.MemberID, Node: p.Node, URL: "http://" + host})
	}
	for host, c := range n.clients {
		if !active[host] {
			n.retire(nil, []*link{c})
			delete(n.clients, host)
		}
	}
	return out, nil
}

// Verification is deliberately independent of the data transfer lease.
// Even two globally paused replicas can exchange newer signed rosters.
func (n *TailcatNet) VerifyPeer(ctx context.Context, p Peer) bool {
	n.mu.Lock()
	c := n.clients["peer-"+p.MemberID]
	n.mu.Unlock()
	if c != nil {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return c.authorize(ctx, n.cfg.Groups, true)
	}
	return false
}

// VerifyMember bypasses cached sync grants. It uses the signed verification
// exchange even when application data is paused.
func (n *TailcatNet) VerifyMember(ctx context.Context, id string) bool {
	if _, err := n.Peers(ctx); err != nil {
		return false
	}
	n.mu.Lock()
	current := n.clients["peer-"+id]
	if current == nil {
		n.mu.Unlock()
		return false
	}
	// Long-lived connections may still be waiting for a peer that restarted.
	// Use a fresh verification transport for a human decision, retaining the
	// existing sync key so its grant is unaffected.
	p := current.peer
	probe := &link{peer: p, verify: newTunnel(p.Info.VerifyAddr, key.NewNode(), p.Info.Port), sync: current.sync}
	if n.probes == nil {
		n.probes = make(map[*tunnel]string)
	}
	n.probes[probe.verify] = id
	n.mu.Unlock()
	ok := probe.authorize(ctx, n.cfg.Groups, true)
	n.mu.Lock()
	delete(n.probes, probe.verify)
	// A restarted peer can answer the fresh probe while the old tunnel
	// is still waiting on a dead connection. Send the next handoff step
	// over the verified path. Never revive a removed or replaced link.
	retire := probe.verify
	if ok && n.clients["peer-"+id] == current {
		n.clients["peer-"+id] = probe
		retire = current.verify
	}
	n.mu.Unlock()
	retire.close()
	return ok
}

func (n *TailcatNet) SyncGroup() *group.Store { return n.cfg.Groups }

func (n *TailcatNet) HTTPClient() *http.Client {
	return &http.Client{Transport: n, CheckRedirect: noRedirect, Timeout: 10 * time.Second}
}

func (n *TailcatNet) RoundTrip(req *http.Request) (*http.Response, error) {
	n.mu.Lock()
	c := n.clients[req.URL.Host]
	n.mu.Unlock()
	if c == nil || req.URL.Scheme != "http" || !c.authorize(req.Context(), n.cfg.Groups, false) {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, errOffline
	}
	resp, err := c.sync.roundTrip(req)
	if err != nil || resp.StatusCode == http.StatusForbidden {
		c.mu.Lock()
		c.until = time.Time{}
		c.mu.Unlock()
		if err != nil {
			return nil, errOffline
		}
	}
	return resp, nil
}

// Ready means at least one signed destination is configured. It does not
// claim a live connection or a completed synchronization.
func (n *TailcatNet) Ready() bool { return len(n.cfg.Groups.Network().Peers) > 0 }
