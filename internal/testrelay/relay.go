// Package testrelay provides a real DERP and STUN pair on loopback for
// integration tests. It is never imported by the application.
package testrelay

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"tailscale.com/derp/derpserver"
	"tailscale.com/net/stun/stuntest"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"tailscale.com/types/nettype"
)

var mapID atomic.Uint64

func New(t testing.TB) string {
	t.Helper()
	return NewWithGate(t, nil)
}

// NewWithConnectHook runs before each new DERP connection is accepted.
// Existing connections, STUN and the map server remain available.
func NewWithConnectHook(t testing.TB, before func()) string {
	t.Helper()
	return NewWithGate(t, func() bool {
		if before != nil {
			before()
		}
		return true
	})
}

// NewWithGate rejects new DERP sessions while allow returns false. Stop
// both ends before closing the gate to exclude existing direct paths.
func NewWithGate(t testing.TB, allow func() bool) string {
	t.Helper()
	url, _ := newWithGate(t, allow)
	return url
}

func newWithGate(t testing.TB, allow func() bool) (string, *derpserver.Server) {
	t.Helper()
	const host = "127.0.0.1"
	stun, stop := stuntest.ServeWithPacketListener(t, nettype.Std{})
	t.Cleanup(stop)
	relay := derpserver.New(key.NewNode(), logger.Discard)
	t.Cleanup(func() { relay.Close() })
	handler := derpserver.Handler(relay)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if allow != nil && !allow() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	server.Config.ErrorLog = logger.StdLogger(logger.Discard)
	server.StartTLS()
	t.Cleanup(server.Close)
	dm := tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{1: {
		RegionID: 1, RegionCode: "test", Nodes: []*tailcfg.DERPNode{{
			Name: "test1", RegionID: 1, HostName: host, IPv4: host, IPv6: "none",
			DERPPort: server.Listener.Addr().(*net.TCPAddr).Port, STUNPort: stun.Port,
			InsecureForTests: true, STUNTestIP: host,
		}},
	}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(dm)
	}))
	t.Cleanup(srv.Close)
	// Tailcat caches maps by URL for an hour. A recycled loopback port
	// must not point a new fixture at a previous fixture's closed relay.
	return fmt.Sprintf("%s/derp/%d", srv.URL, mapID.Add(1)), relay
}
