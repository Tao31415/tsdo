package netx_test

import (
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	syncer "tsdo/internal/sync"
	"tsdo/internal/testrelay"
)

// Only A dials. Otherwise B's fresh outbound connection after a restart
// can hide a permanently stale tunnel from A to B.
func TestTailcatReconnectOneWay(t *testing.T) {
	relay := testrelay.New(t)
	var mu sync.Mutex
	pulls := map[string]int{}
	a := newReplica(t, relay)
	b := newReplica(t, relay, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/sync/pull" {
				mu.Lock()
				pulls[r.RemoteAddr]++
				mu.Unlock()
			}
			next.ServeHTTP(w, r)
		})
	})
	pair(t, a, b)
	engine := syncer.New(a.core, a.net, 500*time.Millisecond, nil)
	engine.Start(t.Context())
	defer engine.Stop()
	waitFor(t, "two pulls over one authorized connection", func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, count := range pulls {
			if count >= 2 {
				return true
			}
		}
		return false
	})
	if _, err := a.CreateTodo("", "before", "", 1, ""); err != nil {
		t.Fatal("initial edit failed")
	}
	waitFor(t, "initial push", func() bool { return len(b.core.Snapshot().Todos) == 1 })
	t.Log("authorized connection reused")
	b.closeLocal()
	b.net.Close()
	if _, err := a.CreateTodo("", "while offline", "", 1, ""); err != nil {
		t.Fatal("offline edit failed")
	}
	waitFor(t, "unavailable peer", func() bool {
		s := engine.Status()
		return len(s.Peers) == 1 && s.Peers[0].LastErr == "peer_unavailable"
	})
	b = newReplicaAt(t, b.dir, relay)
	if _, err := b.CreateTodo("", "after restart", "", 2, ""); err != nil {
		t.Fatal("restart edit failed")
	}
	if p, err := b.net.Peers(t.Context()); err != nil || len(p) != 1 {
		t.Fatal("peer listeners unavailable")
	}
	for deadline := time.Now().Add(30 * time.Second); ; {
		left, right := a.core.Snapshot(), b.core.Snapshot()
		if len(left.Todos) == 3 && reflect.DeepEqual(left.Vector, right.Vector) && reflect.DeepEqual(left.Todos, right.Todos) && reflect.DeepEqual(left.Lists, right.Lists) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("original sender failed to reconnect to a restarted listener")
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Log("original sender reconnected without a reverse dial")
}
