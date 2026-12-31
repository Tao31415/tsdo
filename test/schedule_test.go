package e2e_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tsdo/internal/api"
	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/netx"
	syncer "tsdo/internal/sync"
)

// Use the sync HTTP boundary to count attempts in virtual time. Successful
// requests still run the normal pull/push handlers against a separate log.
type scheduleNet struct {
	peers []netx.Peer
	send  func(*http.Request) (*http.Response, error)
}

func (n *scheduleNet) Peers(context.Context) ([]netx.Peer, error) { return n.peers, nil }
func (n *scheduleNet) HTTPClient() *http.Client                   { return &http.Client{Transport: n} }
func (n *scheduleNet) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	return n.send(r)
}

func scheduleCore(t *testing.T) *core.Core {
	t.Helper()
	c, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal("cannot open isolated store")
	}
	return c
}

func TestOfflineBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		local, remote := scheduleCore(t), scheduleCore(t)
		net := &scheduleNet{peers: []netx.Peer{{Node: remote.NodeID(), URL: "http://peer"}}}
		mux := api.New(remote, syncer.New(remote, net, time.Second, nil), "test", nil).SyncMux()
		start := time.Now()
		var mu sync.Mutex
		var attempts []int
		var online bool
		net.send = func(r *http.Request) (*http.Response, error) {
			mu.Lock()
			defer mu.Unlock()
			attempts = append(attempts, int(time.Since(start)/time.Second))
			if !online {
				return nil, errors.New("disconnected")
			}
			out := httptest.NewRecorder()
			mux.ServeHTTP(out, r)
			return out.Result(), nil
		}
		engine := syncer.New(local, net, time.Second, nil)
		engine.Start(t.Context())
		defer engine.Stop()
		advance := func(seconds int) {
			time.Sleep(time.Duration(seconds) * time.Second)
			synctest.Wait()
		}
		advance(8)
		if !slices.Equal(attempts, []int{0, 1, 3, 7}) {
			t.Fatalf("unexpected retry seconds %v", attempts)
		}
		if _, err := local.Mutate(model.KindTodoCreate, "offline", map[string]any{"title": "offline"}); err != nil {
			t.Fatal("cannot edit offline")
		}
		advance(2)
		if len(attempts) != 4 {
			t.Fatal("edit bypassed backoff")
		}
		mu.Lock()
		online = true
		mu.Unlock()
		engine.SyncNow()
		synctest.Wait()
		if remote.Store.GetTodo("offline") == nil {
			t.Fatal("manual retry did not catch up")
		}
		mu.Lock()
		online = false
		attempts = nil
		mu.Unlock()
		advance(92)
		if !slices.Equal(attempts, []int{11, 12, 14, 18, 26, 42, 72, 102}) {
			t.Fatalf("unexpected reset or cap after successful contact: %v", attempts)
		}
	})
}

// Hold every outbound request at the transport boundary. A burst must
// neither bypass the peer limit nor lose the last edit while waiting.
func TestBoundedFanout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		local := scheduleCore(t)
		net := new(scheduleNet)
		remote := make(map[string]*core.Core)
		handlers := make(map[string]http.Handler)
		for range 9 {
			c := scheduleCore(t)
			host := c.NodeID()
			net.peers = append(net.peers, netx.Peer{Node: host, URL: "http://" + host})
			remote[host] = c
			handlers[host] = api.New(c, syncer.New(c, net, time.Hour, nil), "test", nil).SyncMux()
		}
		var hold chan struct{}
		started := make(chan string, 128)
		net.send = func(r *http.Request) (*http.Response, error) {
			if hold != nil {
				started <- r.URL.Host
				select {
				case <-hold:
				case <-r.Context().Done():
					return nil, r.Context().Err()
				}
			}
			out := httptest.NewRecorder()
			handlers[r.URL.Host].ServeHTTP(out, r)
			return out.Result(), nil
		}
		engine := syncer.New(local, net, time.Hour, nil)
		engine.Start(t.Context())
		defer engine.Stop()
		synctest.Wait()
		hold = make(chan struct{})
		for i := range 8 {
			if _, err := local.Mutate(model.KindTodoCreate, strconv.Itoa(i), map[string]any{"title": "burst"}); err != nil {
				t.Fatal("cannot edit during fanout")
			}
		}
		engine.SyncNow()
		synctest.Wait()
		if got := len(started); got != 4 {
			t.Fatalf("got %d simultaneous requests, want 4", got)
		}
		seen := map[string]bool{}
		for range 4 {
			host := <-started
			if seen[host] {
				t.Fatal("simultaneous requests for one member")
			}
			seen[host] = true
		}
		close(hold)
		synctest.Wait()
		for _, c := range remote {
			if len(c.Snapshot().Todos) != 8 || c.Vector()[local.NodeID()] != 8 {
				t.Fatal("queued writes did not arrive before the next periodic pull")
			}
		}
	})
}
