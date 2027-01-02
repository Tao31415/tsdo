// This file is added to the cmd tests only by TestS39Switch.
package cmd

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"os"
	"os/exec"
	"testing"
	"time"

	"tailscale.com/wgengine/magicsock"
	"tsdo/internal/testrelay"
)

func TestS39LoopbackSwitch(t *testing.T) {
	old := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(old) })
	r := &s39Replica{dir: t.TempDir(), name: "A"}
	var sent func() int64
	if *s39Worker {
		r.name = "B"
		r.peer = testPeer{json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)}
		r.relay = r.peer.receive(t, "local relay setup")
		if !(s39Run{Mode: "loopback", Relay: r.relay}).valid() {
			t.Fatal("expected a loopback test relay")
		}
	} else {
		r.relay, sent = testrelay.NewMetered(t, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 280*time.Second)
		t.Cleanup(cancel)
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestS39LoopbackSwitch$", "-test.timeout=270s", "-s39-worker")
		r.peer, _ = runTestPeer(t, cmd)
		r.peer.send(t, r.relay)
	}
	r.pair(t)
	original := r.network
	for _, path := range []string{"direct", "relay", "direct"} {
		var meter func() int64
		if path == "relay" {
			meter = sent
		}
		magicsock.S39DropUDP.Store(path == "relay")
		r.agree(t, "UDP gate applied", path)
		r.path(t, path, meter)
		if r.network != original || (path == "relay" && magicsock.S39Drops.Load() == 0) {
			t.Fatal("service restarted or no UDP traffic was dropped")
		}
		r.agree(t, "switch verified", path)
	}
}
