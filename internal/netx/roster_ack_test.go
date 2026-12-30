package netx_test

import (
	"encoding/json"
	"reflect"
	"sync"
	"testing"
	"time"

	"tsdo/internal/group"
	syncer "tsdo/internal/sync"
	"tsdo/internal/testrelay"
)

// The periodic engines are stopped. Only the selected pair can exchange
// presentations, so a direct A-B connection cannot satisfy the relay test.
func verifyBetween(t *testing.T, from, to *replica) {
	t.Helper()
	peers, err := from.net.Peers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range peers {
		if p.MemberID == to.groups.Status().MemberID && from.net.VerifyPeer(t.Context(), p) {
			return
		}
	}
	t.Fatal("roster exchange failed")
}

func TestTailcatRosterAckRelay(t *testing.T) {
	relay := testrelay.New(t)
	a, b := newReplica(t, relay), newReplica(t, relay)
	c, d := newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	for _, peer := range []*replica{c, d} {
		inv, err := a.CreateInvitation()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := peer.JoinGroup(inv.Token); err != nil {
			t.Fatal(err)
		}
	}
	verifyBetween(t, b, a)
	setPause(t, b, "all", true)
	bID, cID, dID := b.groups.Status().MemberID, c.groups.Status().MemberID, d.groups.Status().MemberID
	if _, err := a.RemoveMember(a.groups.Status(), cID); err != nil {
		t.Fatal(err)
	}
	check := func(bVersion, dVersion uint64) {
		t.Helper()
		g, err := a.GetGroup()
		want := []group.Confirmation{{MemberID: bID, Version: bVersion}, {MemberID: dID, Version: dVersion}}
		if err != nil || g.Version != 5 || len(g.Removals) != 1 || g.Removals[0].Version != 5 ||
			g.Removals[0].MemberID != cID || !reflect.DeepEqual(g.Removals[0].Confirmations, want) ||
			g.Members[1].Unconfirmed != (bVersion == 0) || g.Members[2].Unconfirmed != (dVersion == 0) {
			t.Fatalf("wrong confirmation set, want B v%d and D v%d", bVersion, dVersion)
		}
	}
	check(0, 0)
	verifyBetween(t, d, a)
	check(0, 5)
	verifyBetween(t, d, b)
	check(0, 5)
	if g, err := b.GetGroup(); err != nil || g.Version != 5 || !g.PausedAll || len(g.Removals) != 0 || len(b.groups.Network().Peers) != 2 {
		t.Fatal("paused member did not apply removal or received admin-only status")
	}
	b.net.Close()
	c.net.Close()
	for range 2 {
		verifyBetween(t, d, a)
		check(5, 5)
	}
}

// Present a fully authenticated v4 and pull a real edit while the
// disconnect callback has not returned. Neither can stand in for an ack.
func TestTailcatContactIsNotConfirmation(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	inv, err := a.CreateInvitation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.JoinGroup(inv.Token); err != nil {
		t.Fatal(err)
	}
	verifyBetween(t, b, a)
	if _, err := a.CreateTodo("", "approved", "", 1, ""); err != nil {
		t.Fatal(err)
	}
	cID := c.groups.Status().MemberID
	if _, err := a.RemoveMember(a.groups.Status(), cID); err != nil {
		t.Fatal(err)
	}
	// B has never connected to C. Block only the final execution step.
	disconnecting, release := make(chan struct{}), make(chan struct{})
	b.groups.OnDisconnect(func(id string) {
		if id == cID {
			close(disconnecting)
			<-release
		}
	})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	peers, err := a.net.Peers(t.Context())
	if err != nil || len(peers) != 1 {
		t.Fatal("no surviving member")
	}
	result := make(chan bool, 1)
	go func() { result <- a.net.VerifyPeer(t.Context(), peers[0]) }()
	select {
	case <-disconnecting:
	case <-time.After(5 * time.Second):
		t.Fatal("removal did not reach disconnect")
	}
	if b.groups.Status().Version != 4 {
		t.Fatal("disconnect before durable adoption")
	}
	back, err := b.net.Peers(t.Context())
	if err != nil || len(back) != 1 {
		t.Fatal("member did not restrict access")
	}
	var response syncer.PullResponse
	body := request(t, b.net.HTTPClient(), back[0].URL, "POST /sync/pull", syncer.PullRequest{Node: b.core.NodeID()}, 200)
	if json.Unmarshal(body, &response) != nil || len(response.Ops) == 0 {
		t.Fatal("missing authorized edits")
	}
	if g, err := a.GetGroup(); err != nil || !g.Members[1].Unconfirmed || g.Removals[0].Confirmations[0].Version != 0 {
		t.Fatal("verification or successful transfer counted as execution")
	}
	unblock()
	if !<-result || a.groups.Status().Removals[0].Confirmations[0].Version != 4 {
		t.Fatal("missing post-disconnect receipt")
	}
}
