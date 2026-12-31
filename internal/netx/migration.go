package netx

import (
	"context"
	"net/http"
	"time"

	"github.com/tailscale/tailcat"
	"tailscale.com/types/key"
	"tsdo/internal/group"
)

// MigrationClient reaches a freshly opened verification listener. Both
// ends may still be connecting to DERP. Allow one longer dial, leaving
// room for the reply inside the local client's ten-second request limit.
// Never replay the application or extend the signed deadlines.
func (n *TailcatNet) MigrationClient(addr string) (*http.Client, func()) {
	t := newTunnelWithDialTimeout(addr, key.NewNode(), pairingPort, 9*time.Second)
	return &http.Client{Transport: t.transport, Timeout: 9500 * time.Millisecond, CheckRedirect: noRedirect}, t.close
}

// Unlike a nearby window this listener has a fresh private endpoint, is
// never advertised and has no routes for delivery, enrollment or sync.
func (n *TailcatNet) OpenMigration(ctx context.Context, shown group.Status, handler http.Handler, changed func()) (group.Invitation, error) {
	if !shown.CanHostMigration || shown.Nearby != nil || shown.Migration != nil {
		return group.Invitation{}, group.ErrMigration
	}
	issuer, err := n.Pairing(ctx)
	if err != nil {
		return group.Invitation{}, err
	}
	n.mu.Lock()
	d := n.state
	n.mu.Unlock()
	if d == nil || ctx.Err() != nil {
		return group.Invitation{}, group.ErrUnavailable
	}
	s, err := n.listen(ctx, d, newServiceKey(), pairingPort, func(key.NodePublic) bool { return true },
		func(*tailcat.Server) http.Handler { return handler })
	if err != nil {
		return group.Invitation{}, group.ErrInviteOffline
	}
	entry, done, err := n.cfg.Groups.OpenMigration(shown, s.addr, issuer)
	if err != nil {
		s.http.Close()
		s.server.Close()
		return group.Invitation{}, err
	}
	stop := func() {
		n.cfg.Groups.ExpireMigration(done)
		// Allow a withdrawal reply to finish before dropping the tunnel.
		shutdown, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		s.http.Shutdown(shutdown)
		s.server.Close()
		changed()
	}
	if ctx.Err() != nil || !n.RunNearby(func(ctx context.Context) {
		defer stop()
		timer := time.NewTimer(n.cfg.Groups.MigrationRemaining(done))
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-timer.C:
				delay := n.cfg.Groups.MigrationRemaining(done)
				if delay <= 0 {
					return
				}
				timer.Reset(delay)
			}
		}
	}) {
		stop()
		return group.Invitation{}, group.ErrUnavailable
	}
	return entry, nil
}
