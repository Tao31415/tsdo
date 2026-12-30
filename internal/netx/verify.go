package netx

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/tailscale/tailcat"
	"tailscale.com/types/key"
	"tsdo/internal/group"
)

type challenge struct {
	nonce string
	until time.Time
}

type grant struct {
	member, revision string
	until            time.Time
}

// The verification service has no reference to the Core or the sync mux.
// A grant is in-memory, keyed by the authenticated sync client, and scoped
// to one exact trusted roster. Re-read that roster even on existing TCP flows.
type gate struct {
	groups      *group.Store
	mu          sync.Mutex
	pending     map[key.NodePublic]challenge
	grants      map[string]grant
	connections map[net.Conn]inbound
}

type authenticatedPeer struct{}

// RequestPeer is set only by the sync listener, never from a request header.
func RequestPeer(r *http.Request) Peer {
	peer, _ := r.Context().Value(authenticatedPeer{}).(Peer)
	return peer
}

func (g *gate) allowed(k key.NodePublic) bool { return g.peer(k).MemberID != "" }

func (g *gate) peer(k key.NodePublic) Peer {
	g.mu.Lock()
	auth, ok := g.grants[k.UntypedHexString()]
	g.mu.Unlock()
	if !ok || !time.Now().Before(auth.until) {
		return Peer{}
	}
	n := g.groups.Network()
	if auth.revision != n.Revision {
		return Peer{}
	}
	for _, p := range n.Peers {
		if p.MemberID == auth.member {
			return Peer{MemberID: p.MemberID, Node: p.Node}
		}
	}
	return Peer{}
}

func remoteKey(s *tailcat.Server, r *http.Request) (key.NodePublic, bool) {
	a, err := net.ResolveTCPAddr("tcp", r.RemoteAddr)
	if err != nil {
		return key.NodePublic{}, false
	}
	return s.PeerKey(a)
}

func (g *gate) syncHandler(s *tailcat.Server, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k, ok := remoteKey(s, r)
		peer := g.peer(k)
		if !ok || peer.MemberID == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// A cached grant only identifies the direct peer. Recheck local
		// policy on every HTTP request, before reading even a push body.
		ctx, done, err := g.groups.BeginTransfer(r.Context(), peer.MemberID)
		if err != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		defer done()
		// Cancelling the context alone cannot unblock a stalled body or
		// response. Interrupt only this request and disallow TCP reuse.
		interrupted := make(chan struct{})
		stop := context.AfterFunc(ctx, func() {
			defer close(interrupted)
			controller := http.NewResponseController(w)
			_ = controller.SetReadDeadline(time.Now())
			_ = controller.SetWriteDeadline(time.Now())
		})
		defer func() {
			if !stop() {
				<-interrupted
			}
		}()
		ctx = context.WithValue(ctx, authenticatedPeer{}, peer)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (g *gate) begin(k key.NodePublic) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending == nil {
		g.pending = map[key.NodePublic]challenge{}
	}
	now := time.Now()
	for id, c := range g.pending {
		if !now.Before(c.until) {
			delete(g.pending, id)
		}
	}
	if len(g.pending) >= 128 {
		return ""
	}
	var id [16]byte
	rand.Read(id[:])
	nonce := hex.EncodeToString(id[:])
	g.pending[k] = challenge{nonce, now.Add(30 * time.Second)}
	return nonce
}

func (g *gate) consume(k key.NodePublic) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	c := g.pending[k]
	delete(g.pending, k)
	if time.Now().After(c.until) {
		return ""
	}
	return c.nonce
}

func (g *gate) grant(r *http.Request, p group.Presentation, revision string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.groups.Network().Revision != revision {
		return false
	}
	if c, ok := r.Context().Value(verifiedConn{}).(net.Conn); ok {
		g.connections[c] = inbound{member: p.From}
	}
	if g.grants == nil {
		g.grants = map[string]grant{}
	}
	now := time.Now()
	for k, v := range g.grants {
		if v.revision != revision || !now.Before(v.until) {
			delete(g.grants, k)
			continue
		}
		if k == p.SyncKey && v.member != p.From {
			return false
		}
		if v.member == p.From {
			delete(g.grants, k)
		}
	}
	g.grants[p.SyncKey] = grant{member: p.From, revision: revision, until: now.Add(time.Minute)}
	return true
}

func (g *gate) verifyHandler(s *tailcat.Server) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /verify/challenge", func(w http.ResponseWriter, r *http.Request) {
		k, ok := remoteKey(s, r)
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		c := g.begin(k)
		if c == "" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, c)
	})
	mux.HandleFunc("POST /verify", func(w http.ResponseWriter, r *http.Request) {
		k, ok := remoteKey(s, r)
		var p group.Presentation
		if !ok || !decodePresentation(r.Body, &p) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		rev, err := g.groups.Accept(p, k.UntypedHexString(), g.consume(k))
		if x, ok := err.(*group.Removal); ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusGone)
			json.NewEncoder(w).Encode(x)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		reply, err := g.groups.Present(p.From, p.VerifyKey, p.SyncKey, p.Nonce)
		if err != nil || rev != "" && !g.grant(r, p, rev) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(reply)
	})
	return mux
}

func decodePresentation(r io.Reader, p *group.Presentation) bool {
	return decodeCanonical(r, p, 1<<20)
}

func decodeCanonical(r io.Reader, p any, limit int64) bool {
	data, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil || int64(len(data)) >= limit || json.Unmarshal(data, p) != nil {
		return false
	}
	canonical, _ := json.Marshal(p)
	return bytes.Equal(bytes.TrimSpace(data), canonical)
}

func (l *link) authorize(ctx context.Context, groups *group.Store, verifyOnly bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := groups.Network()
	if n.Revision == "" || ctx.Err() != nil {
		return false
	}
	found := false
	for _, p := range n.Peers {
		if p == l.peer {
			found = true
			break
		}
	}
	if !found || (!verifyOnly && n.Paused[l.peer.MemberID]) {
		return false
	}
	if !verifyOnly && n.HandoffPeer != l.peer.MemberID && n.Revision == l.revision && time.Now().Before(l.until) {
		return true
	}
	// A peer with a newer signed roster can return it on the first
	// exchange. Prove membership again, now against the same revision.
	for range 2 {
		proof, err := l.exchange(ctx, groups)
		if err != nil {
			return false
		}
		if proof != "" {
			l.revision = proof
			l.until = time.Now().Add(30 * time.Second)
			current := groups.Network()
			return current.Revision == proof && (verifyOnly || !current.Paused[l.peer.MemberID])
		}
	}
	return false
}

func (l *link) exchange(ctx context.Context, groups *group.Store) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://verify/verify/challenge", nil)
	resp, err := l.verify.transport.RoundTrip(req)
	if err != nil {
		return "", errOffline
	}
	nonce, err := io.ReadAll(io.LimitReader(resp.Body, 33))
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || len(nonce) != 32 {
		return "", errOffline
	}
	verifyKey := l.verify.client.Key.Public().UntypedHexString()
	syncKey := l.sync.client.Key.Public().UntypedHexString()
	p, err := groups.Present(l.peer.MemberID, verifyKey, syncKey, string(nonce))
	if err != nil {
		return "", err
	}
	data, _ := json.Marshal(p)
	req, _ = http.NewRequestWithContext(ctx, http.MethodPost, "http://verify/verify", bytes.NewReader(data))
	resp, err = l.verify.transport.RoundTrip(req)
	if err != nil {
		return "", errOffline
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusGone {
		var x group.Removal
		if decodeCanonical(resp.Body, &x, 1<<20) {
			if err := groups.AcceptRemoval(x); err != nil {
				return "", err
			}
		}
		return "", errOffline
	}
	var answer group.Presentation
	if resp.StatusCode != 200 || !decodePresentation(resp.Body, &answer) || answer.From != l.peer.MemberID || answer.SyncKey != syncKey {
		return "", errOffline
	}
	rev, err := groups.Accept(answer, verifyKey, p.Nonce)
	if err != nil || !bytes.Equal(answer.Signature, p.Signature) {
		return "", err
	}
	return rev, nil
}

// Keep idle TCP connections identifiable even after grants expire. The
// verification listener can accept a fresh challenge for a removal proof.
type verifiedConn struct{}
type inbound struct {
	member string
	server *tailcat.Server
	key    key.NodePublic
}

func (g *gate) track(h *http.Server, srv *tailcat.Server, data bool) {
	g.mu.Lock()
	if g.connections == nil {
		g.connections = make(map[net.Conn]inbound)
	}
	g.mu.Unlock()
	h.ConnContext = func(ctx context.Context, c net.Conn) context.Context {
		if !data {
			return context.WithValue(ctx, verifiedConn{}, c)
		}
		k, ok := srv.PeerKey(c.RemoteAddr())
		g.mu.Lock()
		auth, granted := g.grants[k.UntypedHexString()]
		if ok && granted {
			g.connections[c] = inbound{auth.member, srv, k}
		}
		g.mu.Unlock()
		if !ok || !granted {
			c.Close()
		}
		return ctx
	}
	h.ConnState = func(c net.Conn, state http.ConnState) {
		if state == http.StateClosed || state == http.StateHijacked {
			g.mu.Lock()
			delete(g.connections, c)
			g.mu.Unlock()
		}
	}
}

func (g *gate) disconnect(member string) []inbound {
	g.mu.Lock()
	for k, auth := range g.grants {
		if member == "" || member == auth.member {
			delete(g.grants, k)
		}
	}
	if member == "" {
		clear(g.pending)
	}
	closing := make(map[net.Conn]inbound)
	for c, peer := range g.connections {
		if member == "" || member == peer.member {
			closing[c] = peer
			delete(g.connections, c)
		}
	}
	g.mu.Unlock()
	var dropped []inbound
	for c, peer := range closing {
		c.Close()
		if peer.server != nil {
			dropped = append(dropped, peer)
		}
	}
	return dropped
}
