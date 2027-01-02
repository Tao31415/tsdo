//go:build s15

package cmd

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/testrelay"
)

var (
	s15Remote = flag.Bool("s15-remote", false, "use a trusted peer on a separate network")
	s15Worker = flag.Bool("s15-worker", false, "private migration peer")
)

// Run both real daemons on loopback by default. In remote mode only
// coordination, the initial fixture invitation and one migration entry
// cross the SSH pipe. Neither the grant nor any todo is copied through it.
func TestS15(t *testing.T) {
	old := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(old) })
	if *s15Worker {
		s15Applicant(t, testPeer{json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)})
		return
	}
	relay := ""
	if !*s15Remote {
		relay = testrelay.New(t)
	}
	a, _, stopA := startReplica(t, t.TempDir(), relay, time.Second, 8521)
	b, _, _ := startReplica(t, t.TempDir(), relay, time.Second, 8421)
	// Only synthetic origins, before either listener is up.
	if _, err := b.CreateTodo("", "B", "", 1, ""); err != nil {
		t.Fatal("cannot seed B")
	}
	if _, err := a.CreateGroup(); err != nil {
		t.Fatal("cannot start old group")
	}
	waitPeerListeners(t, a)
	if _, err := a.SetPause(s15Group(t, a), "all", true); err != nil {
		t.Fatal("cannot isolate old history")
	}
	oldB := addMember(t, a, b)
	rebuilt, err := b.RebuildGroup(oldB)
	if err != nil || rebuilt.ID == oldB.ID || rebuilt.Version != 1 {
		t.Fatal("cannot rebuild B")
	}
	waitPeerListeners(t, b)
	p := startTestPeer(t, "S15", !*s15Remote)
	setup, err := a.CreateInvitation()
	if err != nil {
		t.Fatal("cannot create old group fixture")
	}
	p.send(t, struct{ Relay, Setup string }{relay, setup.Token})
	previous := p.receive(t, "joining the old group")
	oldGroup := s15Group(t, a)
	if len(oldGroup.Members) != 3 || previous != peerDigest(oldGroup.ID, oldGroup.Members[2].ID) || len(snapshot(t, a).Todos) != 0 {
		t.Fatal("unexpected fixture membership or history")
	}
	stopA()
	before := snapshot(t, b)
	entry, err := b.OpenMigration(rebuilt)
	if err != nil {
		t.Fatal("cannot open private window")
	}
	p.send(t, entry.Token)
	proof := p.receive(t, "private verification")
	review := s15Group(t, b)
	m := review.Migration
	if m == nil || m.Request == "" || m.Member != oldGroup.Members[2].ID || m.Target != rebuilt.ID || m.Source != oldB.ID ||
		proof != peerDigest(m) || m.Approved || !m.ExpiresAt.Equal(entry.ExpiresAt) {
		t.Fatal("verification screens disagree")
	}
	signed, err := b.ChangeMigration(review, "approve")
	if err != nil || signed.Migration == nil || !signed.Migration.Approved || signed.Version != 1 || len(signed.Members) != 1 {
		t.Fatal("unexpected approval result")
	}
	if p.receive(t, "receiving the signed grant") != peerDigest(signed.Migration) {
		t.Fatal("applicant received another grant or deadline")
	}
	if !reflect.DeepEqual(before.Vector, snapshot(t, b).Vector) || len(before.Todos) != 1 || len(snapshot(t, b).Todos) != 1 {
		t.Fatal("premature exchange at B")
	}
	p.send(t, "confirm")
	if p.receive(t, "confirming and merging") != s15Converged(t, b, group.Admin) {
		t.Fatal("roster or histories differ")
	}
	t.Log("verified one entry, matching grant deadline, one admission and identical two-origin histories")
}

func s15Group(t *testing.T, c *apiclient.Client) group.Status {
	t.Helper()
	g, err := c.GetGroup()
	if err != nil || g.Nearby != nil {
		t.Fatal("unavailable group or unexpected discovery")
	}
	return g
}

func s15Applicant(t *testing.T, p testPeer) {
	var setup struct{ Relay, Setup string }
	if p.in.Decode(&setup) != nil {
		t.Fatal("missing setup")
	}
	c, _, _ := startReplica(t, t.TempDir(), setup.Relay, time.Second, 8621)
	if _, err := c.CreateTodo("", "C", "", 1, ""); err != nil {
		t.Fatal("cannot seed C")
	}
	old, err := c.JoinGroup(setup.Setup)
	if err != nil || old.Version != 3 || old.AckPending {
		t.Fatal("cannot join old fixture")
	}
	p.send(t, peerDigest(old.ID, old.MemberID))
	before := snapshot(t, c)
	shown, err := c.ApplyMigration(old, p.receive(t, "receiving private entry"))
	if err != nil || shown.Migration == nil || shown.Migration.Approved || shown.ID != old.ID {
		t.Fatal("cannot verify")
	}
	p.send(t, peerDigest(shown.Migration))
	deadline := time.Now().Add(25 * time.Second)
	for {
		g := s15Group(t, c)
		if g.Migration == nil || time.Now().After(deadline) {
			t.Fatal("grant unavailable")
		}
		if g.Migration.Approved {
			if g.ID != old.ID || !reflect.DeepEqual(snapshot(t, c).Vector, before.Vector) || len(before.Todos) != 1 || len(snapshot(t, c).Todos) != 1 {
				t.Fatal("premature exchange at C")
			}
			p.send(t, peerDigest(g.Migration))
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if p.receive(t, "approval comparison") != "confirm" {
		t.Fatal("no consent")
	}
	g, err := c.ChangeMigration(shown, "confirm")
	if err != nil || g.ID != shown.Migration.Target || g.MemberID == old.MemberID || g.Role != "member" {
		t.Fatal("failed cutover")
	}
	p.send(t, s15Converged(t, c, "member"))
}

func s15Converged(t *testing.T, c *apiclient.Client, role string) string {
	t.Helper()
	for end := time.Now().Add(35 * time.Second); time.Now().Before(end); time.Sleep(150 * time.Millisecond) {
		g, s := s15Group(t, c), snapshot(t, c)
		if g.State != group.Active || g.Role != role || g.Version != 2 || len(g.Members) != 2 || g.Migration != nil || g.AckPending || g.PendingJoin != "" || len(s.Todos) != 2 || len(s.Vector) != 2 {
			continue
		}
		titles := []string{s.Todos[0].Str("title"), s.Todos[1].Str("title")}
		slices.Sort(titles)
		if !slices.Equal(titles, []string{"B", "C"}) {
			t.Fatal("unexpected histories")
		}
		return peerDigest(g.ID, g.Version, g.Members, s.Vector, s.Lists, s.Todos)
	}
	t.Fatal("rosters and histories did not converge")
	return ""
}

func TestS15WorkerLifecycle(t *testing.T) { testWorkerLifecycle(t, "S15") }
