package group

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func rebuildForTest(s *Store, v Status) (Status, error) {
	return s.Rebuild(v.ID, v.Version, v.MemberID, v.RebuildRevision, true)
}

func TestRebuildSelection(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	joinForReplacement(t, a, b, issuer)
	ga, gb := a.Status(), b.Status()
	if ga.CanRebuild() || !gb.CanRebuild() {
		t.Fatal("unexpected rebuild eligibility")
	}
	if _, err := rebuildForTest(a, ga); err != ErrChanged {
		t.Fatal("administrator bypassed transfer")
	}
	if _, err := b.Rebuild(gb.ID, gb.Version, gb.MemberID, gb.RebuildRevision, false); err != ErrConfirm {
		t.Fatal("rebuild accepted without confirmation")
	}
	for _, change := range []func(*Status){
		func(v *Status) { v.ID = nonce() },
		func(v *Status) { v.Version++ },
		func(v *Status) { v.MemberID = ga.MemberID },
		func(v *Status) { v.RebuildRevision = "" },
	} {
		bad := gb
		change(&bad)
		if _, err := rebuildForTest(b, bad); err != ErrChanged {
			t.Fatal("stale selection accepted")
		}
	}
	if !reflect.DeepEqual(b.Status(), gb) || !reflect.DeepEqual(a.Status(), ga) {
		t.Fatal("rejection changed a roster")
	}
	transferAction(t, a, "start", gb.MemberID)
	acceptOffer(t, b, offer(t, a, b))
	offered := b.Status()
	if _, err := rebuildForTest(b, gb); err != ErrChanged {
		t.Fatal("stale prompt ignored new transfer")
	}
	transferAction(t, b, "accept", ga.MemberID)
	if _, err := rebuildForTest(b, offered); err != ErrChanged {
		t.Fatal("stale prompt ignored consent")
	}
	acceptOffer(t, a, offer(t, b, a))
	released := a.Status()
	if !released.CanRebuild() || released.CanLeave() || released.CanInvite() {
		t.Fatal("wrong rights after release")
	}
	late := offer(t, a, b)
	fresh, err := rebuildForTest(a, released)
	if err != nil || !fresh.CanInvite() || !fresh.Rebuilt || fresh.MemberID == ga.MemberID || fresh.ID == ga.ID {
		t.Fatal("could not start an isolated group", err)
	}
	local := readGroup(t, a)
	if local.Prior.Transfer == nil || !bytes.Equal(local.Prior.Transfer.Release, late.Transfer.Release) ||
		len(local.Results) > 0 || local.Transfer != nil || local.Sync != nil || a.syncInfo != nil {
		t.Fatal("release evidence lost or authorization retained")
	}
	// The already-issued release may still be delivered in the old group.
	if _, err := b.Accept(late, late.VerifyKey, late.Challenge); err != nil || !b.Status().CanInvite() || b.Status().ID != ga.ID {
		t.Fatal("old transfer could not finish independently", err)
	}
	reply, err := b.Present(ga.MemberID, late.VerifyKey, late.SyncKey, late.Nonce)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Accept(reply, reply.VerifyKey, reply.Challenge); err == nil || !reflect.DeepEqual(a.Status(), fresh) {
		t.Fatal("old receipt affected the new group")
	}
}

func TestRebuildDrainAndRestart(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	joinForReplacement(t, a, b, issuer)
	ga, gb := a.Status(), b.Status()
	if !gb.AckPending {
		t.Fatal("fixture missing old callback")
	}
	lease, done, err := b.BeginTransfer(t.Context(), ga.MemberID)
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan bool, 1)
	b.OnDisconnect(func(id string) {
		// The transport must be able to take the group lock while closing.
		closed <- id == "" && b.Status().State == Unavailable && len(b.Network().Peers) == 0 && lease.Err() != nil
	})
	result := make(chan error, 1)
	go func() { _, err := rebuildForTest(b, gb); result <- err }()
	select {
	case ok := <-closed:
		if !ok {
			t.Fatal("disconnect ran before revocation or after new publication")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("disconnect stalled")
	}
	if b.CommitTransfer(lease, func() { t.Error("late merge") }) {
		t.Fatal("revoked lease committed")
	}
	if _, _, err := b.BeginTransfer(t.Context(), ga.MemberID); err == nil || b.Status().State != Unavailable {
		t.Fatal("network reopened before drain")
	}
	done()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	g := b.Status()
	if !g.CanEnd() || g.AckPending || g.Version != 1 || !g.Rebuilt {
		t.Fatal("old callback carried into new group")
	}
	if _, err := b.ResumeJoin(); err == nil {
		t.Fatal("old acknowledgement resumed")
	}
	if _, err := rebuildForTest(b, gb); err != ErrChanged {
		t.Fatal("replayed confirmation")
	}
	reopened := New(b.dir, b.node)
	if reopened.ResumeRebuild() != nil || !reflect.DeepEqual(reopened.Status(), g) {
		t.Fatal("restart changed new membership")
	}
}

func TestRebuildCrashRecovery(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	joinForReplacement(t, a, b, issuer)
	old := readGroup(t, b)
	// Stop at the exact on-disk commit between disconnect and creation.
	intent := old.detach(b.node)
	if err := b.write(intent, false); err != nil {
		t.Fatal(err)
	}
	s := New(b.dir, b.node)
	if s.Status().State != Unavailable || s.CanServePairing() || len(s.Network().Peers) != 0 {
		t.Fatal("read-only probe granted authority")
	}
	if _, err := s.Create(); err == nil {
		t.Fatal("creation bypassed the pending intent")
	}
	if s.ResumeRebuild() != nil || s.Status().ID != intent.Roster.ID || !s.Status().CanEnd() {
		t.Fatal("could not complete confirmed rebuild")
	}
	next := readGroup(t, s)
	data, _ := json.Marshal(next)
	if !bytes.Equal(next.proofSeed, old.proofSeed) || bytes.Equal(next.MemberSeed, old.MemberSeed) ||
		bytes.Contains(data, []byte(old.Delivery.Issuer)) || bytes.Contains(data, []byte(old.Sync[old.Roster.Admin].SyncAddr)) ||
		bytes.Contains(data, []byte(old.Sync[old.Roster.Admin].VerifyAddr)) {
		t.Fatal("wrong identity or old credentials retained")
	}
	next.Prior.History.Roster.Version++
	if s.write(next, false) != nil || s.Status().State != Unavailable || s.ResumeRebuild() != ErrUnavailable {
		t.Fatal("corrupt prior history was trusted")
	}
}

func TestRebuildOneGeneration(t *testing.T) {
	now := time.Now().UTC()
	a, b, issuer, _ := pairingFixture(t, &now)
	c := testReplica(t, "c", &now)
	joinForReplacement(t, a, b, issuer)
	joinForReplacement(t, a, c, issuer)
	ga := a.Status()
	completeTransfer(t, a, c)
	gc := c.Status()
	if _, err := c.Remove(gc.ID, gc.Version, ga.MemberID, true); err != nil {
		t.Fatal(err)
	}
	acceptOffer(t, b, offer(t, c, b))
	gb := b.Status()
	for _, id := range []string{"all", gc.MemberID} {
		if _, err := b.SetPause(gb.ID, gb.Version, id, true); err != nil {
			t.Fatal(err)
		}
	}
	first, err := rebuildForTest(b, b.Status())
	if err != nil || !first.PausedAll || !first.CanEnd() || first.LastRemoval != 0 || len(first.Removals) != 0 {
		t.Fatal("old roster active or pause lost", err)
	}
	record := readGroup(t, b)
	h := record.Prior.History.Roster
	if h.ID != ga.ID || h.Version != 5 || h.removal(ga.MemberID) == nil || len(h.Transfers) != 1 ||
		len(record.Pause.Proofs) != 1 || record.Pause.Proofs[0] != keyID(readGroup(t, c).proofSeed) {
		t.Fatal("did not retain trusted history and local preferences")
	}
	if err := b.SetSyncInfo(SyncInfo{testEndpoint(), testEndpoint(), 8421}); err != nil {
		t.Fatal(err)
	}
	d := testReplica(t, "d", &now)
	joinForReplacement(t, b, d, issuer)
	completeTransfer(t, b, d)
	second, err := rebuildForTest(b, b.Status())
	if err != nil || !second.CanEnd() || second.ID == first.ID {
		t.Fatal("second rebuild failed", err)
	}
	record = readGroup(t, b)
	data, _ := json.Marshal(record)
	if record.Prior.History.Roster.ID != first.ID || bytes.Contains(data, []byte(ga.ID)) {
		t.Fatal("retained more than the direct predecessor")
	}
}
