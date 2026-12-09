package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/netx"
)

const maxOpsPerRound = 500

// Engine replicates the op log between tailnet peers:
//   - immediate fanout push after every local mutation
//   - periodic anti-entropy pull (vector clock diff, both directions)
type Engine struct {
	core     *core.Core
	net      netx.Net
	port     int
	interval time.Duration
	logf     func(string, ...any)

	mu      sync.Mutex
	httpc   *http.Client
	peers   map[string]*peerState
	ctx     context.Context
	cancel  context.CancelFunc
	kick    chan struct{}
	started bool
	wg      sync.WaitGroup
}

type peerState struct {
	hostname string
	lastOK   time.Time
	lastErr  string
	rtt      time.Duration // round-trip time of the last successful pull
}

func New(c *core.Core, n netx.Net, port int, interval time.Duration, logf func(string, ...any)) *Engine {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if interval <= 0 {
		interval = 5 * time.Second
	}
	return &Engine{
		core:     c,
		net:      n,
		port:     port,
		interval: interval,
		logf:     logf,
		peers:    map[string]*peerState{},
		kick:     make(chan struct{}, 1),
	}
}

func (e *Engine) Start(ctx context.Context) {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return
	}
	e.started = true
	e.ctx, e.cancel = context.WithCancel(ctx)
	hc := e.net.HTTPClient()
	if hc == nil {
		hc = &http.Client{}
	}
	hcCopy := *hc
	hcCopy.Timeout = 10 * time.Second
	e.httpc = &hcCopy
	e.mu.Unlock()

	e.core.OnLocalOp = e.OnLocalOp
	e.wg.Add(1)
	go e.loop()
}

func (e *Engine) Stop() {
	e.mu.Lock()
	cancel := e.cancel
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	e.wg.Wait()
}

func (e *Engine) loop() {
	defer e.wg.Done()
	t := time.NewTicker(e.interval)
	defer t.Stop()
	e.cycle()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-t.C:
			e.cycle()
		case <-e.kick:
			e.cycle()
		}
	}
}

// SyncNow schedules an immediate anti-entropy cycle.
func (e *Engine) SyncNow() {
	select {
	case e.kick <- struct{}{}:
	default:
	}
}

func (e *Engine) cycle() {
	peers, err := e.net.Peers(e.ctx)
	if err != nil {
		e.logf("peer discovery: %v", err)
		return
	}
	vc := e.core.Vector()
	for _, p := range peers {
		e.syncPeer(p, vc)
	}
}

func peerAddr(p netx.Peer, port int) []string {
	// TSDO_PEER_PORT lets two nodes on one host (e.g. Windows + WSL mirrored
	// networking, which cannot share a listening port) dial different ports.
	if v := os.Getenv("TSDO_PEER_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n < 65536 {
			port = n
		}
	}
	urlFor := func(host string) string {
		return "http://" + net.JoinHostPort(host, strconv.Itoa(port))
	}
	// TSDO_PEER_HOST overrides discovery with a fixed host (e.g. 127.0.0.1
	// when WSL mirrored networking forwards the other side's port locally).
	if host := os.Getenv("TSDO_PEER_HOST"); host != "" {
		return []string{urlFor(host)}
	}
	var addrs []string
	if host := strings.TrimSuffix(p.DNSName, "."); host != "" {
		addrs = append(addrs, urlFor(host))
	}
	for _, ip := range p.IPs {
		addrs = append(addrs, urlFor(ip))
	}
	if len(addrs) == 0 {
		addrs = append(addrs, urlFor(p.Hostname))
	}
	return addrs
}

// syncPeer pulls what we miss, then pushes what the peer misses.
func (e *Engine) syncPeer(p netx.Peer, vc model.VectorClock) {
	addrs := peerAddr(p, e.port)
	var lastErr error
	for _, addr := range addrs {
		if err := e.syncPeerAddr(p, addr, vc); err != nil {
			e.logf("sync %s via %s: %v", p.Hostname, addr, err)
			lastErr = err
			continue
		}
		e.setPeer(p.Hostname, nil)
		return
	}
	e.setPeer(p.Hostname, lastErr)
}

func (e *Engine) syncPeerAddr(p netx.Peer, addr string, vc model.VectorClock) error {
	var pull PullResponse
	start := time.Now()
	if err := e.post(addr+"/sync/pull", PullRequest{Node: e.core.NodeID(), Vector: vc}, &pull); err != nil {
		return err
	}
	e.setPeerRTT(p.Hostname, time.Since(start))
	e.core.ReceiveOps(pull.Ops)

	remoteVC := pull.Vector
	for i := 0; i < 40; i++ {
		ops, truncated := e.core.Log.OpsSince(remoteVC, maxOpsPerRound)
		if len(ops) == 0 {
			return nil
		}
		var push PushResponse
		if err := e.post(addr+"/sync/push", PushRequest{Node: e.core.NodeID(), Ops: ops}, &push); err != nil {
			return err
		}
		if g, ok := push.Gaps[e.core.NodeID()]; ok && g[1] >= g[0] {
			refill := e.core.Log.Range(e.core.NodeID(), g[0], g[1], maxOpsPerRound)
			if len(refill) > 0 {
				var r PushResponse
				if err := e.post(addr+"/sync/push", PushRequest{Node: e.core.NodeID(), Ops: refill}, &r); err != nil {
					return err
				}
				remoteVC = r.Vector
				continue
			}
		}
		remoteVC = push.Vector
		if !truncated {
			return nil
		}
	}
	return nil
}

// OnLocalOp is the fanout hook invoked by core after a local mutation.
func (e *Engine) OnLocalOp(op model.Op) {
	e.mu.Lock()
	ctx := e.ctx
	e.mu.Unlock()
	if ctx == nil {
		return
	}
	go func() {
		peers, err := e.net.Peers(ctx)
		if err != nil {
			return
		}
		for _, p := range peers {
			go e.pushOne(ctx, p, op)
		}
	}()
}

func (e *Engine) pushOne(ctx context.Context, p netx.Peer, op model.Op) {
	var lastErr error
	for _, addr := range peerAddr(p, e.port) {
		var resp PushResponse
		if err := e.post(addr+"/sync/push", PushRequest{Node: e.core.NodeID(), Ops: []model.Op{op}}, &resp); err != nil {
			lastErr = err
			continue
		}
		if g, ok := resp.Gaps[e.core.NodeID()]; ok && g[1] >= g[0] {
			refill := e.core.Log.Range(e.core.NodeID(), g[0], g[1], maxOpsPerRound)
			if len(refill) > 0 {
				_ = e.post(addr+"/sync/push", PushRequest{Node: e.core.NodeID(), Ops: refill}, &resp)
			}
		}
		e.setPeer(p.Hostname, nil)
		return
	}
	e.setPeer(p.Hostname, lastErr)
	e.logf("push %s -> %s failed: %v", op.ID, p.Hostname, lastErr)
}

func (e *Engine) setPeer(hostname string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.peers[hostname]
	if st == nil {
		st = &peerState{hostname: hostname}
		e.peers[hostname] = st
	}
	if err != nil {
		st.lastErr = err.Error()
		return
	}
	st.lastOK = time.Now()
	st.lastErr = ""
}

func (e *Engine) setPeerRTT(hostname string, rtt time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := e.peers[hostname]
	if st == nil {
		st = &peerState{hostname: hostname}
		e.peers[hostname] = st
	}
	st.rtt = rtt
}

func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := Status{Node: e.core.NodeID(), Interval: e.interval.String()}
	for _, ps := range e.peers {
		online := !ps.lastOK.IsZero() && time.Since(ps.lastOK) < 3*e.interval
		last := ""
		if !ps.lastOK.IsZero() {
			last = ps.lastOK.Format(time.RFC3339)
		}
		st.Peers = append(st.Peers, PeerStatus{
			Hostname: ps.hostname,
			Online:   online,
			LastOK:   last,
			LastErr:  ps.lastErr,
			RTTMS:    ps.rtt.Milliseconds(),
			RTTUS:    ps.rtt.Microseconds(),
		})
	}
	sort.Slice(st.Peers, func(i, j int) bool { return st.Peers[i].Hostname < st.Peers[j].Hostname })
	return st
}

// StatusView satisfies the api.Syncer interface without leaking the concrete
// Status type into the API package.
func (e *Engine) StatusView() any { return e.Status() }

func (e *Engine) post(url string, body any, out any) error {
	e.mu.Lock()
	hc := e.httpc
	ctx := e.ctx
	e.mu.Unlock()
	if hc == nil || ctx == nil {
		return fmt.Errorf("sync engine not started")
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s: %s", url, strings.TrimSpace(string(b)))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
