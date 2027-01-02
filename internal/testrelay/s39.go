//go:build s39

package testrelay

import (
	"expvar"
	"testing"
)

// NewMetered returns the number of packets actually sent to clients by
// this test DERP. Never publish the metrics or inspect client addresses.
func NewMetered(t testing.TB, allow func() bool) (url string, sent func() int64) {
	t.Helper()
	url, relay := newWithGate(t, allow)
	stats, ok := relay.ExpVar(false).(interface{ Get(string) expvar.Var })
	if !ok {
		t.Fatal("test DERP metrics unavailable")
	}
	packets, ok := stats.Get("packets_sent").(*expvar.Int)
	if !ok {
		t.Fatal("test DERP packet counter unavailable")
	}
	return url, packets.Value
}
