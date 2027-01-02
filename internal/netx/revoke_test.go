package netx_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"tailscale.com/types/key"
	"tsdo/internal/group"
	syncer "tsdo/internal/sync"
	"tsdo/internal/testrelay"
)

func TestTailcatRemoveIdleAndRedial(t *testing.T) {
	relay := testrelay.New(t)
	a, b := newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	if _, err := a.CreateTodo("", "private", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	before := a.core.Snapshot()
	target := b.groups.Network().Peers[0]
	vk, sk := key.NewNode(), key.NewNode()
	verify := tunnelClient(t, target.Info.VerifyAddr, target.Info.Port, vk)
	verifyOnce := func(want int) []byte {
		n := string(request(t, verify, "http://verify", "POST /verify/challenge", nil, 200))
		p, err := b.groups.Present(target.MemberID, vk.Public().UntypedHexString(), sk.Public().UntypedHexString(), n)
		if err != nil {
			t.Fatal(err)
		}
		return request(t, verify, "http://verify", "POST /verify", p, want)
	}
	verifyOnce(200)
	cl := tunnelClient(t, target.Info.SyncAddr, target.Info.Port, sk)
	started := time.Now()
	conn, err := cl.Transport.(*http.Transport).DialContext(t.Context(), "tcp", "sync")
	if err != nil {
		// The verifier completed above. Keep diagnostics for the separate sync
		// channel without logging peer addresses, credentials or raw errors.
		category := "transport"
		var ne net.Error
		switch {
		case errors.Is(err, context.Canceled):
			category = "cancelled"
		case errors.Is(err, context.DeadlineExceeded):
			category = "deadline"
		case errors.As(err, &ne) && ne.Timeout():
			category = "timeout"
		case errors.Is(err, net.ErrClosed):
			category = "closed"
		}
		t.Fatalf("authorized dial failed after verification: sync %s (%s)", category, time.Since(started).Round(time.Millisecond))
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	body, _ := json.Marshal(syncer.PullRequest{Node: b.core.NodeID()})
	req, _ := http.NewRequest("POST", "http://sync/sync/pull", bytes.NewReader(body))
	if err := req.Write(conn); err != nil {
		t.Fatal("write first pull")
	}
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, req)
	if err != nil || resp.StatusCode != 200 || resp.Close {
		t.Fatal("expected reusable sync connection")
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	// Establish a cached grant and a second idle TCP connection in reverse.
	peers, err := a.net.Peers(t.Context())
	if err != nil || len(peers) != 1 {
		t.Fatal("missing reverse peer")
	}
	request(t, a.net.HTTPClient(), peers[0].URL, "POST /sync/pull", syncer.PullRequest{Node: a.core.NodeID()}, 200)
	old := a.groups.Status()
	if _, err = a.RemoveMember(old, b.groups.Status().MemberID); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err = reader.ReadByte()
	var timeout net.Error
	if err == nil || errors.As(err, &timeout) && timeout.Timeout() {
		t.Fatal("idle connection was not closed")
	}
	if st, err := a.GetSyncStatus(); err != nil || len(st.Peers) != 0 {
		t.Fatal("stale peer after removal")
	}
	if _, err := a.groups.Present(b.groups.Status().MemberID, vk.Public().UntypedHexString(), sk.Public().UntypedHexString(), strings.Repeat("0", 32)); err == nil {
		t.Fatal("current directory available to former member")
	}
	req, _ = http.NewRequestWithContext(t.Context(), "POST", peers[0].URL+"/sync/pull", bytes.NewReader(body))
	if resp, err := a.net.HTTPClient().Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("outgoing grant survived removal")
	}
	wire := verifyOnce(http.StatusGone)
	var x group.Removal
	if json.Unmarshal(wire, &x) != nil || x.MemberID != b.groups.Status().MemberID || x.Version != 3 {
		t.Fatal("missing removal proof")
	}
	canonical, _ := json.Marshal(x)
	if !bytes.Equal(canonical, bytes.TrimSpace(wire)) {
		t.Fatal("unexpected data attached to removal")
	}
	noSyncGrant(t, target.Info, sk)
	for _, field := range []string{"empty", "member", "proof", "version", "joined", "signature", "node"} {
		bad := x
		switch field {
		case "empty":
			bad = group.Removal{}
		case "member":
			bad.MemberID = old.MemberID
		case "proof":
			bad.Proof = old.MemberID
		case "version":
			bad.Version++
		case "joined":
			bad.Joined--
		case "signature":
			bad.Signature = nil
		case "node":
			bad.Node = a.core.NodeID()
		}
		if b.groups.AcceptRemoval(bad) == nil || b.groups.Status().State != group.Active {
			t.Fatal("invalid removal accepted", field)
		}
	}
	if err = b.groups.AcceptRemoval(x); err != nil || b.net.Ready() || !reflect.DeepEqual(a.core.Snapshot(), before) {
		t.Fatal("incorrect removal or data changed", err)
	}
}

func TestTailcatRemovedReceipt(t *testing.T) {
	relay := testrelay.New(t)
	a := newReplica(t, relay, func(h http.Handler) http.Handler { return h }, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/group/redeem" {
				saved := httptest.NewRecorder()
				h.ServeHTTP(saved, r)
				w.WriteHeader(saved.Code)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	b := newReplica(t, relay)
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal(err)
	}
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.JoinGroup(inv.Token); err == nil {
		t.Fatal("expected lost receipt")
	}
	admin := a.groups.Status()
	if _, err = a.RemoveMember(admin, b.groups.Status().PendingJoin); err != nil {
		t.Fatal(err)
	}
	if v, err := b.RecoverJoin(); err != nil || v.State != group.Removed || v.AckPending || b.net.Ready() {
		t.Fatal("old receipt reauthorized a removed member", err)
	}
	if _, err := b.RecoverJoin(); err == nil || !a.groups.Status().CanEnd() {
		t.Fatal("ack left receipt or modified roster")
	}
}

// A remaining member can adopt a relayed removal during
// its own outbound pull. The old response must never reach the local log.
func TestTailcatRemoveDuringPull(t *testing.T) {
	relay := testrelay.New(t)
	started, cancelled := make(chan struct{}), make(chan struct{})
	c := newReplica(t, relay, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/sync/pull" {
				// net/http watches for the client's FIN after reading the body.
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					return
				}
				close(started)
				<-r.Context().Done()
				close(cancelled)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	a, b := newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.JoinGroup(inv.Token); err != nil {
		t.Fatal(err)
	}
	peers, err := b.net.Peers(t.Context())
	if err != nil || len(peers) != 1 {
		t.Fatal("missing administrator")
	}
	if !b.net.VerifyPeer(t.Context(), peers[0]) {
		t.Fatal("could not adopt v3")
	}
	// D learns v5 from A and then brings it to B. B has only v3 and
	// has never met D. Neither A nor C can supply the new roster to B.
	d := newReplica(t, relay)
	inv, err = a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.JoinGroup(inv.Token); err != nil {
		t.Fatal(err)
	}
	if _, err = a.RemoveMember(a.groups.Status(), c.groups.Status().MemberID); err != nil {
		t.Fatal(err)
	}
	dp, err := d.net.Peers(t.Context())
	if err != nil || len(dp) != 3 || !d.net.VerifyPeer(t.Context(), dp[0]) || d.groups.Status().Version != 5 {
		t.Fatal("could not receive removal on D")
	}
	a.net.Close()
	b.engine.Start(t.Context())
	select {
	case <-started:
	case <-time.After(6 * time.Second):
		t.Fatal("no pending pull")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if !d.net.VerifyPeer(ctx, dp[1]) || b.groups.Status().Version != 5 {
		t.Fatal("B did not adopt removal")
	}
	select {
	case <-cancelled:
	case <-ctx.Done():
		t.Fatal("outbound transfer to C did not stop")
	}
	if len(b.core.Vector()) != 0 || len(b.groups.Network().Peers) != 2 {
		t.Fatal("incorrect roster or received data")
	}
}
