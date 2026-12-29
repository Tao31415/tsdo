package netx_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/group"
	"tsdo/internal/model"
	syncer "tsdo/internal/sync"
	"tsdo/internal/testrelay"
)

func setPause(t *testing.T, r *replica, target string, paused bool) group.Status {
	t.Helper()
	v, err := r.SetPause(r.groups.Status(), target, paused)
	if err != nil || v.State != group.Active {
		t.Fatal("could not change pause", err)
	}
	return v
}

func TestTailcatPauseExistingConnection(t *testing.T) {
	relay := testrelay.New(t)
	var requests atomic.Int32
	a := newReplica(t, relay, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			next.ServeHTTP(w, r)
		})
	})
	b := newReplica(t, relay)
	pair(t, a, b)
	peers, err := b.net.Peers(t.Context())
	if err != nil || len(peers) != 1 {
		t.Fatal("missing peer")
	}
	if _, err := a.CreateTodo("", "before", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateTodo("", "pending", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	client, base := b.net.HTTPClient(), peers[0].URL
	pull := syncer.PullRequest{Node: b.core.NodeID()}
	push := syncer.PushRequest{Node: b.core.NodeID(), Ops: b.core.Log.All()[b.core.NodeID()]}
	history := syncer.RangeRequest{Node: a.core.NodeID(), From: 1, To: 2}
	request(t, client, base, "POST /sync/pull", pull, 200)
	before := a.core.Snapshot()
	peer := b.groups.Status().MemberID
	setPause(t, a, peer, true)
	for _, tc := range []struct {
		path string
		body any
	}{
		{"pull", pull}, {"push", push}, {"range", history},
	} {
		if len(request(t, client, base, "POST /sync/"+tc.path, tc.body, 403)) != 0 {
			t.Fatal("denial leaked data")
		}
	}
	if requests.Load() != 1 || !reflect.DeepEqual(before, a.core.Snapshot()) {
		t.Fatal("accepted a transfer on an existing connection")
	}
	if a.SyncNow() == nil {
		t.Fatal("only peer paused but manual sync succeeded")
	}
	setPause(t, a, peer, false)
	request(t, client, base, "POST /sync/range", history, 200)
	request(t, client, base, "POST /sync/push", push, 200)
	if len(a.core.Snapshot().Todos) != 2 {
		t.Fatal("resumed push not applied")
	}
	setPause(t, b, "all", true)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/sync/pull", nil)
	if resp, err := client.Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("cached outgoing authorization bypassed pause")
	}
	if requests.Load() != 3 {
		t.Fatal("sent a request during local pause")
	}
}

// Only B dials. An incoming verification from A cannot mask a broken
// verification-only cycle on B. Neither side may open the data path.
func TestTailcatPauseRosterOnly(t *testing.T) {
	relay := testrelay.New(t)
	var sent atomic.Bool
	watch := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sent.Store(true)
			next.ServeHTTP(w, r)
		})
	}
	a, b, c := newReplica(t, relay, watch), newReplica(t, relay, watch), newReplica(t, relay, watch)
	pair(t, a, b)
	setPause(t, a, "all", true)
	setPause(t, b, "all", true)
	if _, err := a.CreateTodo("", "private", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if g, err := c.JoinGroup(inv.Token); err != nil || g.PausedAll {
		t.Fatal("issuer pause transferred to C", err)
	}
	b.engine.Start(t.Context())
	waitFor(t, "outbound verification while both paused", func() bool { return b.groups.Status().Version == 3 })
	if _, err := b.CreateTodo("", "local", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	if !a.groups.Status().PausedAll || !b.groups.Status().PausedAll || b.SyncNow() == nil {
		t.Fatal("roster adoption changed a pause")
	}
	b.engine.Stop()
	if sent.Load() || len(b.core.Snapshot().Todos) != 1 || len(a.core.Snapshot().Todos) != 1 || len(c.core.Vector()) != 0 {
		t.Fatal("verification exchanged operations")
	}
}

func TestTailcatPauseInFlight(t *testing.T)  { testInterruptedPull(t, false) }
func TestTailcatRemoveInFlight(t *testing.T) { testInterruptedPull(t, true) }

func testInterruptedPull(t *testing.T, remove bool) {
	relay := testrelay.New(t)
	started, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	a := newReplica(t, relay, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/sync/pull" && !held.Swap(true) {
				result := httptest.NewRecorder()
				next.ServeHTTP(result, r)
				close(started)
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				w.WriteHeader(result.Code)
				w.Write(result.Body.Bytes())
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	b := newReplica(t, relay)
	pair(t, a, b)
	if _, err := a.core.Mutate(model.KindTodoCreate, "held", map[string]any{"title": "held"}); err != nil {
		t.Fatal(err)
	}
	b.engine.Start(t.Context())
	select {
	case <-started:
	case <-time.After(8 * time.Second):
		t.Fatal("no initial pull")
	}
	// The pending pull must be cancelled without waiting for the remote
	// handler. Its response cannot be merged once pause returns.
	b.HC.Timeout = 3 * time.Second
	if remove {
		// A is the administrator. Revoke B while A is still preparing its
		// response. The server context must cancel before the body is sent.
		if _, err := a.RemoveMember(a.groups.Status(), b.groups.Status().MemberID); err != nil {
			t.Fatal(err)
		}
		close(release)
		b.engine.Stop()
		if len(b.core.Vector()) != 0 {
			t.Fatal("delivered an interrupted response")
		}
		return
	}
	setPause(t, b, "all", true)
	close(release)
	if len(b.core.Vector()) != 0 {
		t.Fatal("applied an interrupted pull")
	}
	setPause(t, b, "all", false)
	waitFor(t, "resume without waiting for the hour tick", func() bool { return b.core.Store.GetTodo("held") != nil })
}

func TestTailcatPauseInterruptedPush(t *testing.T)  { testInterruptedPush(t, false) }
func TestTailcatRemoveInterruptedPush(t *testing.T) { testInterruptedPush(t, true) }

func testInterruptedPush(t *testing.T, remove bool) {
	relay := testrelay.New(t)
	started := make(chan struct{})
	a := newReplica(t, relay, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/sync/push" {
				close(started)
			}
			next.ServeHTTP(w, r)
		})
	})
	b := newReplica(t, relay)
	pair(t, a, b)
	if _, err := b.CreateTodo("", "pending fragment", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	peers, err := b.net.Peers(t.Context())
	if err != nil || len(peers) != 1 {
		t.Fatal("missing peer")
	}
	body, _ := json.Marshal(syncer.PushRequest{Node: b.core.NodeID(), Ops: b.core.Log.All()[b.core.NodeID()]})
	reader, writer := io.Pipe()
	defer writer.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, peers[0].URL+"/sync/push", reader)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan int, 1)
	go func() {
		resp, err := b.net.HTTPClient().Do(req)
		if err != nil {
			result <- 0
			return
		}
		resp.Body.Close()
		result <- resp.StatusCode
	}()
	if _, err := writer.Write(body[:len(body)-1]); err != nil {
		t.Fatal("initial write failed")
	}
	select {
	case <-started:
	case <-time.After(6 * time.Second):
		t.Fatal("push did not start")
	}
	a.HC.Timeout = 3 * time.Second
	if remove {
		if _, err := a.RemoveMember(a.groups.Status(), b.groups.Status().MemberID); err != nil {
			t.Fatal(err)
		}
	} else {
		setPause(t, a, "all", true)
		setPause(t, a, "all", false)
	}
	_, _ = writer.Write(body[len(body)-1:])
	writer.Close()
	select {
	case code := <-result:
		if code >= 200 && code < 300 {
			t.Fatal("resumed a pre-pause request")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stalled transfer not interrupted")
	}
	if len(a.core.Vector()) != 0 {
		t.Fatal("accepted old body after resume")
	}
	if remove {
		return
	}
	request(t, b.net.HTTPClient(), peers[0].URL, "POST /sync/pull", syncer.PullRequest{Node: b.core.NodeID()}, 200)
}
