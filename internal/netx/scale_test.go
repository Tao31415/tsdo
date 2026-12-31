//go:build s49

package netx_test

import (
	"net/http"
	"net/http/httptrace"
	"sync"
	"testing"
	"time"

	"tsdo/internal/netx"
	syncer "tsdo/internal/sync"
	"tsdo/internal/testrelay"
)

// Pass all requests to Tailcat unchanged, recording only aggregate use of
// the transport and the time between a failed call and its next attempt.
type trafficMeter struct {
	*netx.TailcatNet
	mu           sync.Mutex
	active, peak int
	reused       bool
	attempts     map[string]*retrySample
}

type retrySample struct {
	end   time.Time
	waits []time.Duration
}

func (m *trafficMeter) HTTPClient() *http.Client {
	client := m.TailcatNet.HTTPClient()
	client.Transport = m
	return client
}

func (m *trafficMeter) RoundTrip(req *http.Request) (*http.Response, error) {
	m.mu.Lock()
	m.active++
	m.peak = max(m.peak, m.active)
	if prev := m.attempts[req.URL.Host]; prev != nil {
		prev.waits = append(prev.waits, time.Since(prev.end))
	}
	m.mu.Unlock()
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		if info.Reused {
			m.mu.Lock()
			m.reused = true
			m.mu.Unlock()
		}
	}}
	res, err := m.TailcatNet.RoundTrip(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	m.mu.Lock()
	m.active--
	if err != nil {
		if m.attempts[req.URL.Host] == nil {
			m.attempts[req.URL.Host] = &retrySample{}
		}
		m.attempts[req.URL.Host].end = time.Now()
	} else {
		delete(m.attempts, req.URL.Host)
	}
	m.mu.Unlock()
	return res, err
}

// Only the administrator calls out. Four peers go away before the first
// pull. Neither reverse traffic nor a roster change can reset the timer.
func TestS49RetryTraffic(t *testing.T) {
	relay := testrelay.New(t)
	a := newReplica(t, relay)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal("cannot create test group")
	}
	var online []*replica
	for i := range 9 {
		b := newReplica(t, relay)
		inv, err := a.CreateInvitation()
		if err != nil {
			t.Fatal("cannot issue test invitation")
		}
		if g, err := b.JoinGroup(inv.Token); err != nil || g.AckPending {
			t.Fatal("test join failed")
		}
		if i < 4 {
			b.closeLocal()
			b.net.Close()
		} else {
			online = append(online, b)
		}
	}
	m := &trafficMeter{TailcatNet: a.net, attempts: make(map[string]*retrySample)}
	engine := syncer.New(a.core, m, time.Second, nil)
	engine.Start(t.Context())
	defer engine.Stop()
	waitFor(t, "all offline first attempts", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.attempts) == 4
	})
	for range 8 {
		if _, err := a.CreateTodo("", "burst", "", 1, ""); err != nil {
			t.Fatal("local write failed")
		}
	}
	waitFor(t, "online recipients during retries", func() bool {
		for _, r := range online {
			if len(r.core.Snapshot().Todos) != 8 {
				return false
			}
		}
		return true
	})
	for deadline := time.Now().Add(45 * time.Second); ; {
		m.mu.Lock()
		complete := len(m.attempts) == 4
		for _, p := range m.attempts {
			complete = complete && len(p.waits) >= 2
		}
		m.mu.Unlock()
		if complete {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("offline retries did not continue")
		}
		time.Sleep(100 * time.Millisecond)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.reused || m.peak != 4 {
		t.Fatalf("reuse=%t peak=%d", m.reused, m.peak)
	}
	var low, high [2]time.Duration
	for _, p := range m.attempts {
		for i, wait := range p.waits[:2] {
			if wait < time.Duration(i+1)*time.Second {
				t.Fatal("premature automatic retry")
			}
			if low[i] == 0 || low[i] > wait {
				low[i] = wait
			}
			high[i] = max(high[i], wait)
		}
	}
	t.Logf("peak=%d reuse=%t, four retry waits after failure 1: %v to %v, after failure 2: %v to %v", m.peak, m.reused, low[0], high[0], low[1], high[1])
}
