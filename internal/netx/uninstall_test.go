package netx_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"

	"tailscale.com/types/key"
	"tsdo/cmd"
	"tsdo/internal/i18n"
	"tsdo/internal/testrelay"
)

// No periodic engine or live listener can deliver a receipt between the
// last observation and the command. Reopen the directory after each refusal.
func uninstallStopped(t *testing.T, r *replica, lang string, keep bool) error {
	t.Helper()
	r.closeLocal()
	r.engine.Stop()
	r.net.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal("no loopback port")
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	defer i18n.Init(string(i18n.Current()))
	root := cmd.NewRootCmd()
	root.SetIn(bytes.NewReader(nil))
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	args := []string{"uninstall", "--yes", "--lang", lang, "--state-dir", r.dir, "--local-port", port}
	if keep {
		args = append(args, "--keep-data")
	}
	root.SetArgs(args)
	return root.Execute()
}

// As in the T16 relay test, send one piece of mismatched evidence over a
// real verification connection. Sign the envelope with the synthetic relay
// identity so the recipient has to check the handoff itself.
func wrongReceipt(t *testing.T, a, b, relay *replica, kind string) {
	t.Helper()
	target := a.groups.Status().MemberID
	for _, peer := range relay.groups.Network().Peers {
		if peer.MemberID != target {
			continue
		}
		k := key.NewNode()
		client := tunnelClient(t, peer.Info.VerifyAddr, peer.Info.Port, k)
		challenge := request(t, client, "http://verify", "POST /verify/challenge", nil, http.StatusOK)
		p, err := relay.groups.Present(target, k.Public().UntypedHexString(), key.NewNode().Public().UntypedHexString(), string(challenge))
		if err != nil || len(p.Roster.Transfers) != 1 {
			t.Fatal("missing relay handoff")
		}
		x := &p.Roster.Transfers[0]
		switch kind {
		case "group":
			p.Roster.ID = strings.Repeat("1", 32)
		case "missing":
			x.Receipt = nil
		case "request":
			// Same group, version and successor, but a fully signed
			// decision for a different offer.
			x.ID = strings.Repeat("2", 32)
			x.Offer, x.Decision, x.Release, x.Receipt = nil, nil, nil, nil
			sign := func(r *replica, phase string) []byte {
				return signFixture(t, r, "handoff-"+phase, struct {
					Group  string
					Change any
				}{p.Roster.ID, x})
			}
			x.Offer = sign(a, "offer")
			x.Decision = sign(b, "decision")
			x.Release = sign(a, "release")
			x.Receipt = sign(b, "receipt")
		}
		p.Signature = signFixture(t, b, "roster", p.Roster)
		p.Proof = nil
		p.Proof = signFixture(t, relay, "verify-membership", p)
		if len(request(t, client, "http://verify", "POST /verify", p, http.StatusForbidden)) != 0 {
			t.Fatal("mismatched receipt disclosed data")
		}
		return
	}
	t.Fatal("relay has no recipient")
}

func TestTailcatUninstallHandoff(t *testing.T) {
	relay := testrelay.New(t)
	a, b, c := newReplica(t, relay), newReplica(t, relay), newReplica(t, relay)
	pair(t, a, b)
	joinSuccessionGroup(t, a, c)
	if _, err := a.CreateTodo("", "offline edit", "", 1, ""); err != nil {
		t.Fatal("cannot create control edit")
	}
	releaseTo(t, a, b)
	check := func(r *replica, lang string) *replica {
		t.Helper()
		before, view := r.core.Snapshot(), r.groups.Status()
		if err := uninstallStopped(t, r, lang, false); err == nil || !strings.Contains(err.Error(), "tsdo devices rebuild") {
			t.Error("missing continuation and rebuild guidance", view.Transfer.Phase, lang)
		}
		if err := uninstallStopped(t, r, lang, true); err != nil {
			t.Fatal("keep-data blocked by handoff")
		}
		reopened := restartReplicaAt(t, r, relay)
		if !reflect.DeepEqual(reopened.groups.Status(), view) || !reflect.DeepEqual(reopened.core.Snapshot(), before) || view.CanLeave() || view.CanInvite() {
			t.Fatal("refusal lost the handoff or changed authority")
		}
		return reopened
	}
	a = check(a, "zh")
	b = check(b, "en")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b.groups.OnAdvance(cancel)
	if a.net.VerifyMember(ctx, b.groups.Status().MemberID) || !b.groups.Status().CanInvite() {
		t.Fatal("expected a lost reply after committing succession")
	}
	verifyBetween(t, c, b)
	b.net.Close()
	successor, witness := b.groups.Status(), c.groups.Status()
	for _, kind := range []string{"group", "missing", "request"} {
		wrongReceipt(t, a, b, c, kind)
		if g := a.groups.Status(); g.Transfer == nil || g.Transfer.Phase != "released" {
			t.Fatal("mismatched evidence retired release", kind)
		}
		a = check(a, "en")
	}
	verifyBetween(t, a, c)
	if g := a.groups.Status(); !g.CanLeave() || g.Version != 4 || g.CanInvite() {
		t.Fatal("matching relayed receipt did not complete handoff")
	}
	if err := uninstallStopped(t, a, "zh", false); err != nil {
		t.Fatal("former administrator could not uninstall")
	}
	if _, err := os.Stat(a.dir); !os.IsNotExist(err) || !reflect.DeepEqual(b.groups.Status(), successor) || !reflect.DeepEqual(c.groups.Status(), witness) {
		t.Fatal("wrong directory or remote roster changed")
	}
}
