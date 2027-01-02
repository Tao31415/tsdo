package netx

import (
	"context"
	"net/http"
	"testing"

	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/testrelay"
)

// Stop at actual boundaries in listener startup, independent of how long
// the host takes to enumerate its interfaces. The transport lifetime and
// the caller's context may end independently.
func TestTailcatStartupCancellation(t *testing.T) {
	for _, phase := range []string{"before-listeners", "before-pairing"} {
		t.Run(phase, func(t *testing.T) {
			dir := t.TempDir()
			g := group.New(dir, "local")
			if _, err := g.Create(); err != nil || !g.CanServePairing() {
				t.Fatal("create administrator")
			}
			lifetime, stop := context.WithCancel(t.Context())
			defer stop()
			request, cancel := context.WithCancel(t.Context())
			defer cancel()
			if phase == "before-listeners" {
				// The new transport identity has just been saved.
				g.SetWriteGuard(func() (func(bool), error) {
					return func(bool) { stop() }, nil
				})
			}
			n := NewTailcat(lifetime, TailcatConfig{
				StateDir: dir, Groups: g, DERPMapURL: testrelay.New(t),
				LocalInfo: func() model.NodeInfo { return model.NodeInfo{} },
				OnInfo: func(info model.NodeInfo) {
					if phase == "before-pairing" && info.SyncIP != "" && info.VerifyIP != "" {
						cancel()
					}
				},
			})
			defer n.Close()
			n.Bind(http.NotFoundHandler(), http.NotFoundHandler())
			_, err := n.Peers(request)
			if lifetime.Err() == nil && request.Err() == nil {
				t.Fatal("startup boundary not reached")
			}
			if err == nil || n.pairService != nil {
				t.Fatal("continued to pairing after cancellation")
			}
			if phase == "before-listeners" {
				if n.syncService != nil || n.verifyService != nil {
					t.Fatal("started a listener after shutdown")
				}
				return
			}
			// Canceling one discovery must not disable a later live request.
			if _, err := n.Peers(t.Context()); err != nil || n.pairService == nil {
				t.Fatal("could not complete startup on the next discovery")
			}
		})
	}
}

// Local interface enumeration can block. Closing the transport must clear
// both tunnel addresses without a fresh lookup or losing local origin data.
func TestTailcatShutdownInfo(t *testing.T) {
	dir := t.TempDir()
	g := group.New(dir, "local")
	if _, err := g.Create(); err != nil {
		t.Fatal("create administrator")
	}
	reads := 0
	var last model.NodeInfo
	n := NewTailcat(t.Context(), TailcatConfig{
		StateDir: dir, Groups: g, DERPMapURL: testrelay.New(t),
		LocalInfo: func() model.NodeInfo {
			reads++
			return model.NodeInfo{Hostname: "sample", IPs: []string{"192.168.1.3"}, Account: "old"}
		},
		OnInfo: func(info model.NodeInfo) { last = info },
	})
	defer n.Close()
	n.Bind(http.NotFoundHandler(), http.NotFoundHandler())
	if _, err := n.Peers(t.Context()); err != nil || last.SyncIP == "" || last.VerifyIP == "" {
		t.Fatal("listeners not ready")
	}
	before := reads
	n.Close()
	if reads != before {
		t.Fatal("shutdown repeated local interface lookup")
	}
	if last.Hostname != "sample" || last.Account != "" || len(last.IPs) != 1 || last.IPs[0] != "192.168.1.3" || last.SyncIP != "" || last.VerifyIP != "" {
		t.Fatal("incorrect local info after shutdown")
	}
}
