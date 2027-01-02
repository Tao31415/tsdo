package netx_test

import (
	"fmt"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/opstore"
	"tsdo/internal/testrelay"
)

// Only the receiver runs a cycle. A range must traverse the verified
// listener and the reverse write must use the same authorized peer.
func TestTailcatProgressWhileClockBlocked(t *testing.T) {
	relay := testrelay.New(t)
	dir := t.TempDir()
	if _, err := core.Open(dir); err != nil {
		t.Fatal("replica fixture")
	}
	lg, err := opstore.Open(filepath.Join(dir, "ops"), false)
	if err != nil {
		t.Fatal("history fixture")
	}
	for i := range 501 {
		seq := uint64(i + 1)
		node, at := "ahead", time.Now().Add(time.Hour).UnixMilli()
		if i == 500 {
			node, seq, at = "later", 1, time.Now().UnixMilli()
		}
		op := model.Op{Node: node, Seq: seq, Kind: model.KindTodoCreate, Target: fmt.Sprint("row", i), HLC: model.HLC{Node: node, Wall: at}, Fields: map[string]any{"title": "sample"}}
		if lg.Append(op) != nil {
			t.Fatal("seed legacy history")
		}
	}
	var reads atomic.Int32
	a := newReplicaAt(t, dir, relay, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/sync/range" {
				reads.Add(1)
			}
			next.ServeHTTP(w, r)
		})
	})
	b := newReplica(t, relay)
	if _, err := b.CreateList("from receiver"); err != nil {
		t.Fatal("reverse history")
	}
	pair(t, a, b)
	b.engine.Start(t.Context())
	waitFor(t, "range and reverse transfer", func() bool {
		s, err := b.GetSyncStatus()
		return err == nil && len(s.Peers) == 1 && s.Peers[0].Online && len(s.Peers[0].Delays) == 1 && b.core.Vector()["later"] == 1 && a.core.Vector()[b.core.NodeID()] == 1
	})
	st, err := b.GetSyncStatus()
	if err != nil || len(st.Peers) != 1 || len(st.Peers[0].Delays) != 1 || b.core.Vector()["ahead"] != 0 || reads.Load() != 1 || st.Peers[0].LastErr != "" {
		t.Fatal("unexpected transfer or reachability")
	}
	delay := st.Peers[0].Delays[0]
	if delay.Source != "ahead" || delay.From != 1 || delay.To != 500 || delay.Reason != "clock_skew" {
		t.Fatal("missing verified delay range")
	}
}
