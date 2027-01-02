//go:build s15 || s30 || s39

package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
)

// Test coordination uses a private pipe. Never include its contents in
// test output. All product traffic goes through the real Tailcat transport.
type testPeer struct {
	in  *json.Decoder
	out *json.Encoder
}

func (p testPeer) send(t *testing.T, v any) {
	t.Helper()
	if p.out.Encode(v) != nil {
		t.Fatal("test control channel closed")
	}
}

func (p testPeer) receive(t *testing.T, stage string) string {
	t.Helper()
	var s string
	if p.in.Decode(&s) != nil || s == "" {
		t.Fatalf("test peer did not complete %s", stage)
	}
	return s
}

func peerTimeout(scenario string) time.Duration {
	switch scenario {
	case "S15", "S30":
		return 2 * time.Minute
	case "S39":
		// Real network transitions are performed by the operator.
		return 12 * time.Minute
	default:
		panic("unknown test scenario")
	}
}

func startTestPeer(t *testing.T, scenario string, local bool) testPeer {
	t.Helper()
	timeout := peerTimeout(scenario)
	if path := os.Getenv("TSDO_" + scenario + "_WORKER"); !local && path != "" {
		return uploadTestPeer(t, scenario, path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout+30*time.Second)
	t.Cleanup(cancel)
	name := strings.ToLower(scenario)
	args := []string{"-test.run=^Test" + scenario + "$", "-test.timeout=" + timeout.String(), "-" + name + "-worker"}
	var cmd *exec.Cmd
	if local {
		cmd = exec.CommandContext(ctx, os.Args[0], args...)
	} else {
		bin := os.Getenv("TSDO_" + scenario + "_BIN")
		// SSH joins the remote command into a shell string. Only allow the
		// temporary path documented in the runbook, never a shell command.
		if !regexp.MustCompile(`^/tmp/tsdo-` + name + `\.[a-zA-Z0-9]+/` + name + `\.test$`).MatchString(bin) {
			t.Fatal("set the SSH alias and temporary binary for the trusted test host")
		}
		args[0] = "'" + args[0] + "'" // keep the regexp literal in the remote shell
		cmd = testPeerSSH(t, ctx, scenario, append([]string{bin}, args...)...)
	}
	p, _ := runTestPeer(t, cmd)
	return p
}

func testPeerSSH(t *testing.T, ctx context.Context, scenario string, args ...string) *exec.Cmd {
	t.Helper()
	host := os.Getenv("TSDO_" + scenario + "_SSH")
	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._@-]*$`).MatchString(host) {
		t.Fatal("set the SSH alias for the trusted test host")
	}
	return exec.CommandContext(ctx, "ssh", append([]string{"-T", "-oBatchMode=yes", "-oStrictHostKeyChecking=yes",
		"-oClearAllForwardings=yes", "-oConnectTimeout=8", host}, args...)...)
}

func runTestPeer(t *testing.T, cmd *exec.Cmd) (testPeer, io.Writer) {
	t.Helper()
	in, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal("cannot open peer output")
	}
	out, err := cmd.StdinPipe()
	if err != nil || cmd.Start() != nil {
		t.Fatal("cannot start peer")
	}
	t.Cleanup(func() {
		out.Close()
		io.Copy(io.Discard, in)
		if cmd.Wait() != nil && !t.Failed() {
			t.Error("peer did not stop cleanly")
		}
	})
	return testPeer{json.NewDecoder(in), json.NewEncoder(out)}, out
}

func peerDigest(values ...any) string {
	b, err := json.Marshal(values)
	if err != nil {
		panic("invalid peer comparison")
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func waitPeerListeners(t *testing.T, c *apiclient.Client) {
	t.Helper()
	// Group creation wakes the background engine. Separate slow initial
	// relay selection from the bounded request to open a nearby window.
	deadline := time.Now().Add(30 * time.Second)
	for {
		nodes, err := c.GetNodes()
		if err == nil && nodes.Self.SyncIP != "" && nodes.Self.VerifyIP != "" {
			if nodes.Self.Hostname != "test-device" {
				t.Fatal("unexpected administrator hostname")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("permanent Tailcat listeners did not start")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func useTestAdapter(t *testing.T, adapter string, local bool) {
	t.Helper()
	n, err := net.InterfaceByName(adapter)
	if err != nil || n.Flags&net.FlagUp == 0 || (n.Flags&net.FlagLoopback != 0) != local ||
		!local && n.Flags&net.FlagMulticast == 0 {
		t.Fatal("choose an active multicast adapter of the requested kind")
	}
	t.Setenv("TSDO_MDNS_INTERFACE", adapter)
}
