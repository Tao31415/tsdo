package netx

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"

	"tsdo/internal/discovery"
	"tsdo/internal/group"
)

type selection struct {
	entry discovery.Entry
	until time.Time
}

func (n *TailcatNet) Browse(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()
	entries, err := n.cfg.Discovery.Browse(ctx)
	if err != nil {
		return nil, group.ErrDiscovery
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	clear(n.seen)
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		id := e.ID()
		n.seen[id] = selection{e, time.Now().Add(group.WindowTTL)}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

// RunNearby ties the poller and short-lived listener to daemon shutdown.
func (n *TailcatNet) RunNearby(fn func(context.Context)) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed || n.ctx.Err() != nil {
		return false
	}
	n.windows.Go(func() { fn(n.ctx) })
	return true
}

// This disposable listener is public by design. It has its own fresh
// WireGuard identity, no shared secret to disclose and no route to the
// private pairing, verification, sync or loopback muxes. Only the client
// whose actual WireGuard key was compared may receive an approved proposal.
func (n *TailcatNet) OpenNearby(ctx context.Context, shown group.Status, serve func(string, http.ResponseWriter, *http.Request), changed func()) error {
	if !shown.CanInvite() {
		return group.ErrNotAdmin
	}
	if shown.Nearby != nil {
		return group.ErrWindowBusy
	}
	if ctx.Err() != nil {
		return group.ErrWindow
	}
	issuer, err := n.Pairing(ctx)
	if err != nil {
		return err
	}
	n.mu.Lock()
	region := n.state.Region
	n.mu.Unlock()
	if ctx.Err() != nil {
		return group.ErrWindow
	}
	if region == nil || region.RegionID <= 0 || region.RegionID > 65535 {
		return group.ErrDiscovery
	}
	srv := &tailcat.Server{Region: region, DisablePresharedKey: true, Logf: logger.Discard}
	ln, err := srv.Listen(ctx, "tcp", fmt.Sprintf(":%d", discovery.Port))
	if err != nil {
		srv.Close()
		return group.ErrInviteOffline
	}
	ci, err := tailcat.ParseAddr(srv.TailcatAddr())
	if err != nil {
		srv.Close()
		return group.ErrDiscovery
	}
	e := discovery.Entry{Server: ci.ServerPublic.Raw32(), Disco: ci.ServerDiscoPublic.Raw32(), Region: uint16(region.RegionID)}
	id := e.ID()
	done, err := n.cfg.Groups.OpenWindow(id, issuer, shown)
	if err != nil {
		srv.Close()
		return err
	}
	// Starting listeners and acquiring the group lock can outlast the
	// opening request. Never advertise a canceled reservation. A successful
	// window, however, must outlive its initiating HTTP request.
	if ctx.Err() != nil {
		n.cfg.Groups.ExpireWindow(id)
		srv.Close()
		return group.ErrWindow
	}
	stop, err := n.cfg.Discovery.Publish(e)
	if err != nil {
		n.cfg.Groups.ExpireWindow(id)
		srv.Close()
		return group.ErrDiscovery
	}
	h := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, ok := remoteKey(srv, r)
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		serve(peer.UntypedHexString(), w, r)
	}), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 4096,
		ErrorLog: logger.StdLogger(logger.Discard), BaseContext: func(net.Listener) context.Context { return n.ctx }}
	closeWindow := func() {
		stop()
		n.cfg.Groups.ExpireWindow(id)
		h.Close()
		srv.Close()
		changed()
	}
	if ctx.Err() != nil {
		closeWindow()
		return group.ErrWindow
	}
	if !n.RunNearby(func(ctx context.Context) {
		defer closeWindow()
		go h.Serve(ln)
		select {
		case <-ctx.Done():
		case <-time.After(group.WindowTTL):
		case <-done:
		}
	}) {
		closeWindow()
		return group.ErrUnavailable
	}
	return nil
}

// Only a fresh local browse can supply a destination. Never accept an
// address, relay URL or a private endpoint from a UI or an mDNS packet.
func (n *TailcatNet) NearbyClient(ctx context.Context, id string) (*http.Client, string, func(), error) {
	n.mu.Lock()
	choice, ok := n.seen[id]
	n.mu.Unlock()
	if !ok || !time.Now().Before(choice.until) {
		return nil, "", nil, group.ErrWindow
	}
	if _, err := n.Pairing(ctx); err != nil {
		return nil, "", nil, err
	}
	e := choice.entry
	ci := tailcat.ConnInfo{RegionID: tailcfg.DERPRegionID(e.Region)}
	if ci.ServerPublic.UnmarshalBinary(e.Server[:]) != nil || ci.ServerDiscoPublic.UnmarshalBinary(e.Disco[:]) != nil {
		return nil, "", nil, group.ErrWindow
	}
	n.mu.Lock()
	home := n.state.Region
	n.mu.Unlock()
	if home.RegionID == ci.RegionID {
		ci.Region = []*tailcfg.DERPRegion{home}
	} else {
		var opts []any
		if n.cfg.DERPMapURL != "" {
			opts = append(opts, tailcat.DERPMapURL(n.cfg.DERPMapURL))
		}
		if ci.Expand(ctx, opts...) != nil || len(ci.Region) != 1 {
			return nil, "", nil, group.ErrInviteOffline
		}
	}
	ci.RegionID = 0
	k := key.NewNode()
	t := newTunnel(string(ci.Addr()), k, discovery.Port)
	return &http.Client{Transport: &windowTransport{t.transport, ci.Region}, Timeout: 5 * time.Second, CheckRedirect: noRedirect}, k.Public().UntypedHexString(), t.close, nil
}

type windowTransport struct {
	*http.Transport
	region []*tailcfg.DERPRegion
}

// Accept the issuer only on the same independently resolved relay as
// the selected public window. No caller-supplied DERP hosts or ports.
func (n *TailcatNet) NearbyIssuer(client *http.Client, issuer string) bool {
	tr, ok := client.Transport.(*windowTransport)
	if !ok || tr == nil {
		return false
	}
	addr, ok := strings.CutPrefix(issuer, "tailcat:")
	if !ok {
		return false
	}
	ci, err := tailcat.ParseAddr(tailcat.Addr(addr))
	if err != nil || len(ci.Region) != 1 || ci.PresharedKey.IsZero() || ci.RegionID != 0 || len(ci.Region[0].Nodes) == 0 {
		return false
	}
	// Initial region selection may shuffle otherwise identical relay nodes.
	if ci.Addr() != tailcat.Addr(addr) || len(ci.Region[0].Nodes) != len(tr.region[0].Nodes) {
		return false
	}
	canonical := func(r *tailcfg.DERPRegion) []tailcat.Addr {
		nodes := make([]tailcat.Addr, 0, len(r.Nodes))
		for _, node := range r.Nodes {
			single := *r
			single.Nodes = []*tailcfg.DERPNode{node}
			info := tailcat.ConnInfo{Region: []*tailcfg.DERPRegion{&single}}
			nodes = append(nodes, info.Addr())
		}
		slices.Sort(nodes)
		return nodes
	}
	return slices.Equal(canonical(ci.Region[0]), canonical(tr.region[0]))
}
