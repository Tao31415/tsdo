package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/core"
	"tsdo/internal/group"
)

// Use real HTTP round trips and reopen both state directories. Only the
// clock, callback delivery and an explicit local storage fault are controlled.
type deliveryPeer struct {
	*apiclient.Client
	server       *httptest.Server
	dir, addr    string
	generation   int
	clock        *atomic.Int64
	drop         atomic.Int32
	missingProof atomic.Pointer[string]
}

const (
	dropRedemption = iota + 1
	dropFetch
	dropAckRequest
	dropAckResponse
	breakProof
)

func deliveryPeers(t *testing.T) (*deliveryPeer, *deliveryPeer) {
	var clock atomic.Int64
	clock.Store(time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC).UnixNano())
	peer := func() *deliveryPeer {
		p := &deliveryPeer{dir: t.TempDir(), clock: &clock}
		p.start(t)
		t.Cleanup(p.stop)
		return p
	}
	a, b := peer(), peer()
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	return a, b
}

func (p *deliveryPeer) stop() {
	if p.server != nil {
		p.server.Close()
		p.server = nil
	}
}

func (p *deliveryPeer) start(t *testing.T) {
	t.Helper()
	p.stop()
	c, err := core.Open(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	g := group.NewWithClock(p.dir, c.NodeID(), func() time.Time {
		return time.Unix(0, p.clock.Load()).UTC()
	})
	p.generation++
	id := "instance-" + strconv.Itoa(p.generation)
	h := New(c, nil, "test", g).LocalMux(id)
	p.server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fault := p.drop.Load()
		path := strings.TrimPrefix(r.URL.Path, "/local/"+id)
		if fault == breakProof && path == "/group/redeem" {
			buffer := httptest.NewRecorder()
			h.ServeHTTP(buffer, r)
			key := *p.missingProof.Load()
			if buffer.Code != http.StatusOK || os.Rename(key, key+".offline") != nil {
				t.Error("failed to take the proof offline after issuer commit")
			}
			p.drop.Store(0)
			w.WriteHeader(buffer.Code)
			_, _ = w.Write(buffer.Body.Bytes())
			return
		}
		if fault == dropAckRequest && path == "/group/result" {
			p.drop.Store(0)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if fault == dropRedemption && path == "/group/redeem" ||
			(fault == dropFetch || fault == dropAckResponse) && path == "/group/result" {
			buffer := httptest.NewRecorder()
			h.ServeHTTP(buffer, r)
			if (fault == dropAckResponse && buffer.Code == 204) || (fault != dropAckResponse && buffer.Code == 200) {
				p.drop.Store(0)
				// The commit completed. Deliver headers and truncate the body.
				w.Header().Set("Content-Length", "128")
				w.WriteHeader(http.StatusOK)
				return
			}
			t.Error("expected a successful callback before losing the response")
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		h.ServeHTTP(w, r)
	}))
	if p.addr != "" {
		p.server.Listener.Close()
		p.server.Listener, err = net.Listen("tcp", p.addr)
		if err != nil {
			t.Fatal(err)
		}
	}
	p.addr = p.server.Listener.Addr().String()
	p.server.Start()
	p.Client = apiclient.New(p.server.URL + "/local/" + id)
}

func (p *deliveryPeer) status(t *testing.T) group.Status {
	t.Helper()
	g, err := p.GetGroup()
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func (p *deliveryPeer) invite(t *testing.T) string {
	t.Helper()
	inv, err := p.CreateInvitation()
	if err != nil || inv.Token == "" {
		t.Fatal("could not issue invitation")
	}
	return inv.Token
}

func (p *deliveryPeer) post(t *testing.T, path string, body any, want int) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := p.HC.Post(p.Base+"/group/"+path, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal("group request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("%s returned %d, want %d", path, resp.StatusCode, want)
	}
}

func interruptJoin(t *testing.T, a, b *deliveryPeer) (group.Status, group.Status) {
	t.Helper()
	token := a.invite(t)
	// Separate issue time from the start of the 24-hour result window.
	a.clock.Add(int64(4 * time.Minute))
	a.drop.Store(dropRedemption)
	if _, err := b.JoinGroup(token); err == nil || a.drop.Load() != 0 {
		t.Fatal("did not lose the initial successful redemption")
	}
	admin, pending := a.status(t), b.status(t)
	if admin.Version != 2 || len(admin.Members) != 2 || pending.State != group.Independent ||
		pending.PendingJoin != admin.Members[1].ID || pending.Role != "" || pending.MemberID != "" {
		t.Fatal("expected exactly one registration and a pending application")
	}
	if _, err := b.JoinGroup(token); err == nil {
		t.Fatal("a second join replaced a pending request")
	}
	if _, err := b.CreateGroup(); err == nil {
		t.Fatal("creation replaced an unresolved request")
	}
	for _, p := range []*deliveryPeer{a, b} {
		data, err := os.ReadFile(filepath.Join(p.dir, "group.json"))
		if err != nil || bytes.Contains(data, []byte(token)) {
			t.Fatal("missing record or persisted bearer invitation")
		}
		for _, path := range []string{"/group", "/health", "/sync/status", "/todos"} {
			resp, err := p.HC.Get(p.Base + path)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil || bytes.Contains(body, []byte(token)) || bytes.Contains(body, []byte(a.Base)) ||
				bytes.Contains(body, []byte("member_seed")) || bytes.Contains(body, []byte("results")) {
				t.Fatalf("delivery material leaked via %s", path)
			}
		}
	}
	a.post(t, "result", map[string]string{"invitation": token}, 400)
	a.post(t, "result/challenge", map[string]string{"invitation": token}, 400)
	return admin, pending
}

func TestRecoveryAfterLostResponse(t *testing.T) {
	a, b := deliveryPeers(t)
	for _, p := range []*deliveryPeer{a, b} {
		if _, err := p.CreateTodo("", "local", "", 2, ""); err != nil {
			t.Fatal(err)
		}
	}
	admin, pending := interruptJoin(t, a, b)
	a.stop()
	b.start(t)
	if _, err := b.RecoverJoin(); err == nil || !reflect.DeepEqual(pending, b.status(t)) {
		t.Fatal("lost pending application while the issuer was offline")
	}
	if _, err := b.CreateTodo("", "offline", "", 2, ""); err != nil {
		t.Fatal(err)
	}
	a.clock.Add(int64(6 * time.Minute))
	a.start(t)
	// A different administrator on the old port cannot complete or cancel it.
	dir := a.dir
	a.dir = t.TempDir()
	a.start(t)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RecoverJoin(); err == nil || !reflect.DeepEqual(pending, b.status(t)) {
		t.Fatal("wrong issuer affected the pending request")
	}
	a.dir = dir
	a.start(t)
	a.drop.Store(dropFetch)
	if _, err := b.RecoverJoin(); err == nil || a.drop.Load() != 0 || !reflect.DeepEqual(pending, b.status(t)) {
		t.Fatal("lost fetch prevented retry")
	}
	a.start(t)
	b.start(t)
	a.clock.Add(int64(group.ResultTTL - 6*time.Minute - time.Nanosecond))
	outcomes := make(chan error, 8)
	for range cap(outcomes) {
		go func() { _, err := b.RecoverJoin(); outcomes <- err }()
	}
	successes := 0
	for range cap(outcomes) {
		if <-outcomes == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("completed %d concurrent local recoveries", successes)
	}
	a.start(t)
	b.start(t)
	g := b.status(t)
	if g.Role != "member" || g.MemberID != pending.PendingJoin || g.AckPending || g.PendingJoin != "" ||
		g.Version != admin.Version || !reflect.DeepEqual(g.Members, admin.Members) || !reflect.DeepEqual(admin, a.status(t)) {
		t.Fatal("recovery changed the roster or failed to save the original identity")
	}
	if _, err := b.RecoverJoin(); err == nil || b.SyncNow() == nil {
		t.Fatal("confirmed recovery was repeatable or granted sync")
	}
	for p, n := range map[*deliveryPeer]int{a: 1, b: 2} {
		todos, err := p.GetTodos("", true)
		if err != nil || len(todos) != n {
			t.Fatal("joining changed local history")
		}
	}
}

func TestRecoveryAtDeadline(t *testing.T) {
	a, b := deliveryPeers(t)
	admin, pending := interruptJoin(t, a, b)
	a.clock.Add(int64(23 * time.Hour))
	a.drop.Store(dropFetch)
	if _, err := b.RecoverJoin(); err == nil || a.drop.Load() != 0 {
		t.Fatal("result not available before expiry")
	}
	a.start(t)
	b.start(t)
	a.clock.Add(int64(time.Hour))
	for range 2 {
		resp, err := b.HC.Post(b.Base+"/group/recover", "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		msg, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 409 || strings.TrimSpace(string(msg)) != "group_result_gone" {
			t.Fatal("missing expired-result guidance")
		}
		if !reflect.DeepEqual(admin, a.status(t)) || !reflect.DeepEqual(pending, b.status(t)) {
			t.Fatal("expiry changed registration or granted membership")
		}
		a.start(t)
		a.clock.Add(int64(time.Hour))
	}
	b.post(t, "join/cancel", map[string]any{"pending_join": pending.PendingJoin, "confirm": false}, 409)
	b.post(t, "join/cancel", map[string]any{"pending_join": "another", "confirm": true}, 409)
	a.stop()
	if v, err := b.CancelJoin(pending); err != nil || v.PendingJoin != "" || v.State != group.Independent {
		t.Fatal("could not discard the confirmed local attempt offline")
	}
	a.start(t)
	b.start(t)
	if _, err := b.CancelJoin(pending); err == nil || !reflect.DeepEqual(admin, a.status(t)) {
		t.Fatal("discard changed the issuer's record")
	}
	if _, err := b.JoinGroup(a.invite(t)); err == nil || b.status(t).PendingJoin != "" || !reflect.DeepEqual(admin, a.status(t)) {
		t.Fatal("ordinary invitation duplicated a residual registration")
	}
}

func TestRecoveryAfterLostAck(t *testing.T) {
	for _, fault := range []int32{dropAckRequest, dropAckResponse} {
		a, b := deliveryPeers(t)
		a.drop.Store(fault)
		v, err := b.JoinGroup(a.invite(t))
		if err != nil || !v.AckPending || v.State != group.Active || a.drop.Load() != 0 {
			t.Fatal("lost acknowledgment should never undo local membership")
		}
		admin := a.status(t)
		a.start(t)
		b.start(t)
		got, err := b.RecoverJoin()
		v.AckPending = false
		if err != nil || !reflect.DeepEqual(got, v) || !reflect.DeepEqual(admin, a.status(t)) {
			t.Fatal("acknowledgment retry changed membership")
		}
	}
}

func TestIssuerRestartBeforeRedemption(t *testing.T) {
	a, b := deliveryPeers(t)
	old := a.invite(t)
	a.start(t)
	if _, err := b.JoinGroup(old); err == nil || b.status(t).PendingJoin != "" || a.status(t).Version != 1 {
		t.Fatal("stale instance accepted or left an ambiguous attempt")
	}
	if g, err := b.JoinGroup(a.invite(t)); err != nil || g.AckPending || g.Version != 2 {
		t.Fatal("new invitation failed after a definitive rejection")
	}
}

func TestRecoveryAfterLocalStorageFault(t *testing.T) {
	a, b := deliveryPeers(t)
	path := filepath.Join(b.dir, "group", "replica.key")
	a.missingProof.Store(&path)
	a.drop.Store(breakProof)
	if _, err := b.JoinGroup(a.invite(t)); err == nil || b.status(t).State != group.Unavailable {
		t.Fatal("missing local proof must not publish or acknowledge membership")
	}
	admin := a.status(t)
	if admin.Version != 2 || len(admin.Members) != 2 {
		t.Fatal("missing issuer registration")
	}
	if _, err := b.CreateTodo("", "offline", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	b.stop()
	if err := os.Rename(path+".offline", path); err != nil {
		t.Fatal(err)
	}
	a.start(t)
	b.start(t)
	if b.status(t).PendingJoin == "" {
		t.Fatal("storage failure lost the pending application")
	}
	view, err := b.RecoverJoin()
	if err != nil || view.MemberID != admin.Members[1].ID || view.AckPending || !reflect.DeepEqual(admin, a.status(t)) {
		t.Fatal("receipt was lost or acknowledged before the local commit")
	}
}

func TestRemovedRecoveryAfterRestart(t *testing.T) {
	for _, ackOnly := range []bool{false, true} {
		a, b := deliveryPeers(t)
		if ackOnly {
			a.drop.Store(dropAckRequest)
			if v, err := b.JoinGroup(a.invite(t)); err != nil || !v.AckPending {
				t.Fatal("ack was not lost")
			}
		} else {
			interruptJoin(t, a, b)
		}
		admin := a.status(t)
		removed, err := a.RemoveMember(admin, admin.Members[1].ID)
		if err != nil || removed.Version != 3 {
			t.Fatal("removal failed", err)
		}
		a.clock.Add(int64(6 * time.Minute))
		a.start(t)
		b.start(t)
		v, err := b.RecoverJoin()
		if err != nil || v.State != group.Removed || v.AckPending || v.Version != 3 || len(v.Members) != 0 {
			t.Fatal("old receipt reactivated membership", err)
		}
		b.start(t)
		if _, err := b.RecoverJoin(); err == nil || !reflect.DeepEqual(v, b.status(t)) || !reflect.DeepEqual(removed, a.status(t)) {
			t.Fatal("receipt was not consumed exactly once")
		}
		if _, err := b.CreateTodo("", "retained", "", 1, ""); err != nil {
			t.Fatal(err)
		}
		if g, err := b.LeaveGroup(v); err != nil || !g.Left {
			t.Fatal("could not leave after recovery", err)
		}
	}
}

func TestRejoinReceiptAfterRestart(t *testing.T) {
	for _, path := range []string{"recover", "cancel", "removed-again", "expired"} {
		t.Run(path, func(t *testing.T) {
			a, b := deliveryPeers(t)
			old, err := b.JoinGroup(a.invite(t))
			if err != nil {
				t.Fatal(err)
			}
			left, err := b.LeaveGroup(old)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = a.RemoveMember(a.status(t), old.MemberID); err != nil {
				t.Fatal(err)
			}
			a.drop.Store(dropRedemption)
			invite := a.invite(t)
			if _, err = b.JoinGroup(invite); err == nil || a.drop.Load() != 0 {
				t.Fatal("successful rejoin receipt was not lost")
			}
			a.start(t)
			b.start(t)
			admin, pending := a.status(t), b.status(t)
			if admin.Version != 4 || len(admin.Members) != 2 || !pending.PreviousGroup || pending.PendingJoin != admin.Members[1].ID || pending.MemberID != "" || pending.CanPair() || pending.PendingJoin == old.MemberID {
				t.Fatal("lost rejoin receipt restored access or affiliation was lost")
			}
			if _, err = b.CreateGroup(); err == nil {
				t.Fatal("overwrote pending affiliation")
			}
			if _, err = b.CreateTodo("", "during interruption", "", 1, ""); err != nil {
				t.Fatal(err)
			}
			if path == "cancel" || path == "expired" {
				if path == "expired" {
					a.clock.Add(int64(group.ResultTTL))
					if _, err = b.RecoverJoin(); err == nil {
						t.Fatal("expired receipt was recovered")
					}
				}
				if v, err := b.CancelJoin(pending); err != nil || !reflect.DeepEqual(v, left) {
					t.Fatal("cancel discarded the original affiliation", err)
				}
				b.start(t)
				if !reflect.DeepEqual(b.status(t), left) || !reflect.DeepEqual(a.status(t), admin) {
					t.Fatal("cancel changed registration")
				}
				if _, err := b.JoinGroup(a.invite(t)); err == nil {
					t.Fatal("cancel allowed a duplicate registration")
				}
				other, _ := deliveryPeers(t)
				if _, err := b.JoinGroup(other.invite(t)); err == nil || other.status(t).Version != 1 {
					t.Fatal("cancel enabled cross-group history merge")
				}
				if _, err := a.RemoveMember(admin, pending.PendingJoin); err != nil {
					t.Fatal(err)
				}
				if v, err := b.JoinGroup(a.invite(t)); err != nil || v.Version != 6 || v.MemberID == pending.PendingJoin || v.MemberID == old.MemberID {
					t.Fatal("could not retry after administrator cleared the residual registration", err)
				}
				return
			}
			want := group.Active
			if path == "removed-again" {
				admin, err = a.RemoveMember(admin, pending.PendingJoin)
				if err != nil {
					t.Fatal(err)
				}
				want = group.Removed
			}
			a.clock.Add(int64(6 * time.Minute))
			recovered, err := b.RecoverJoin()
			if err != nil || recovered.State != want || recovered.AckPending || recovered.MemberID != pending.PendingJoin || recovered.Version != admin.Version || !reflect.DeepEqual(admin, a.status(t)) {
				t.Fatal("recovery duplicated registration or ignored removal", err)
			}
			b.start(t)
			if _, err := b.RecoverJoin(); err == nil || !reflect.DeepEqual(b.status(t), recovered) {
				t.Fatal("reused receipt")
			}
		})
	}
}

func TestReplacementRecovery(t *testing.T) {
	for _, path := range []string{"recover", "cancel", "removed", "stale"} {
		t.Run(path, func(t *testing.T) {
			a, b := deliveryPeers(t)
			old, err := b.JoinGroup(a.invite(t))
			if err != nil {
				t.Fatal(err)
			}
			left, err := b.LeaveGroup(old)
			if err != nil {
				t.Fatal(err)
			}
			admin := a.status(t)
			issue := func() string {
				t.Helper()
				g := a.status(t)
				inv, err := a.CreateReplacement(g, g.Members[1].ID)
				if err != nil {
					t.Fatal(err)
				}
				return inv.Token
			}
			body := map[string]any{"id": admin.ID, "version": admin.Version, "target": old.MemberID, "confirm": false}
			a.post(t, "replace", body, http.StatusConflict)
			body["confirm"] = true
			a.post(t, "invite", body, http.StatusBadRequest)
			delete(body, "target")
			a.post(t, "replace", body, http.StatusBadRequest)
			token := issue()
			if path == "stale" {
				v, err := a.RemoveMember(admin, old.MemberID)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := b.JoinGroup(token); err == nil || !reflect.DeepEqual(a.status(t), v) || !reflect.DeepEqual(b.status(t), left) {
					t.Fatal("removed target turned into an ordinary invitation")
				}
				return
			}
			a.drop.Store(dropRedemption)
			if _, err := b.JoinGroup(token); err == nil || a.drop.Load() != 0 {
				t.Fatal("failed to interrupt committed replacement")
			}
			a.start(t)
			b.start(t)
			current, pending := a.status(t), b.status(t)
			if current.Version != 3 || len(current.Members) != 2 || current.Members[1].ID != pending.PendingJoin || !pending.PreviousGroup || pending.PendingJoin == old.MemberID {
				t.Fatal("lost replacement application")
			}
			if path == "cancel" {
				if v, err := b.CancelJoin(pending); err != nil || !reflect.DeepEqual(v, left) {
					t.Fatal("lost original departure", err)
				}
				if _, err := b.JoinGroup(a.invite(t)); err == nil {
					t.Fatal("ordinary invitation covered a residual registration")
				}
				if v, err := b.JoinGroup(issue()); err != nil || v.Version != 4 || len(v.Members) != 2 || v.MemberID == pending.PendingJoin {
					t.Fatal("could not explicitly replace the residual registration", err)
				}
				return
			}
			want := group.Active
			if path == "removed" {
				current, err = a.RemoveMember(current, pending.PendingJoin)
				if err != nil {
					t.Fatal(err)
				}
				want = group.Removed
			}
			a.clock.Add(int64(6 * time.Minute))
			a.drop.Store(dropFetch)
			if _, err := b.RecoverJoin(); err == nil || a.drop.Load() != 0 || !reflect.DeepEqual(b.status(t), pending) {
				t.Fatal("truncated fetch changed the application")
			}
			v, err := b.RecoverJoin()
			if err != nil || v.State != want || v.AckPending || v.MemberID != pending.PendingJoin || v.Version != current.Version || !reflect.DeepEqual(a.status(t), current) {
				t.Fatal("recovery changed the roster or restored access", err)
			}
			if _, err := b.RecoverJoin(); err == nil {
				t.Fatal("duplicate recovery")
			}
		})
	}
}
