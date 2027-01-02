//go:build s15 || s30 || s39

package cmd

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The remote shell owns the temporary directory for the lifetime of the
// worker. No second login is needed to verify the upload or remove it.
// All arguments are internal: a byte count, a hex digest, a fixed scenario
// and its timeout. No paths or invitations come from the shell command.
const peerStage = `set -eu
umask 077
name="s${3#S}"
dir=$(mktemp -d "/tmp/tsdo-$name.XXXXXXXX")
bin="$dir/$name.test"
cleanup() {
    rm -f "$bin" && rmdir "$dir" && test ! -e "$dir" || exit 1
}
trap cleanup EXIT
trap "exit 1" HUP INT TERM
echo "\"$dir\""
head -c "$1" > "$bin"
sum=$(sha256sum < "$bin")
test "${sum%% *}" = "$2"
chmod 700 "$bin"
echo "\"${sum%% *}\""
"$bin" "-test.run=^Test$3$" "-test.timeout=$4" "-$name-worker"
`

func workerDir(scenario, dir string) bool {
	return regexp.MustCompile(`^/tmp/tsdo-` + strings.ToLower(scenario) + `\.[A-Za-z0-9]{8}$`).MatchString(dir)
}

func workerCommand(scenario string, size int64, digest string) string {
	return "sh -c '" + peerStage + "' worker " + strconv.FormatInt(size, 10) + " " + digest + " " + scenario + " " + peerTimeout(scenario).String()
}

// Reject a misconfigured path before sending any bytes to the peer.
func linuxWorker(f *os.File, scenario string) bool {
	info, err := buildinfo.Read(f)
	if err != nil || info.Path != "tsdo/cmd.test" {
		return false
	}
	settings := make(map[string]string)
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	tags := strings.Fields(strings.ReplaceAll(settings["-tags"], ",", " "))
	return settings["GOOS"] == "linux" && settings["GOARCH"] == "amd64" && slices.Contains(tags, strings.ToLower(scenario))
}

func uploadTestPeer(t *testing.T, scenario, path string) testPeer {
	t.Helper()
	if os.Getenv("TSDO_"+scenario+"_BIN") != "" {
		t.Fatal("choose either a local Linux worker or a preinstalled test binary")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal("cannot open the local Linux worker")
	}
	defer f.Close()
	if !linuxWorker(f, scenario) {
		t.Fatal("expected the matching cmd test binary for Linux amd64")
	}
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil || size == 0 {
		t.Fatal("cannot hash the local Linux worker")
	}
	digest := hex.EncodeToString(h.Sum(nil))
	ctx, cancel := context.WithTimeout(context.Background(), peerTimeout(scenario)+time.Minute)
	t.Cleanup(cancel)
	// ConnectTimeout alone does not bound a server-side identity check.
	ready := time.AfterFunc(25*time.Second, cancel)
	defer ready.Stop()
	cmd := testPeerSSH(t, ctx, scenario, workerCommand(scenario, size, digest))
	p, stdin := runTestPeer(t, cmd)
	dir := p.receive(t, "trusted SSH login and worker preparation")
	if !ready.Stop() || !workerDir(scenario, dir) {
		t.Fatal("unexpected worker directory or login timeout")
	}
	t.Logf("temporary worker directory %s", dir)
	if _, err := io.CopyN(stdin, io.NewSectionReader(f, 0, size), size); err != nil {
		t.Fatal("worker upload failed")
	}
	// Wait for the digest before writing any JSON. A byte-limited reader
	// may buffer data past the end of the file.
	if p.receive(t, "checking the Linux worker") != digest {
		t.Fatal("worker upload or checksum failed")
	}
	t.Log("Linux worker SHA-256 verified")
	return p
}

// Exercise the exact remote command with a synthetic worker and no SSH.
// A truncated upload must never execute, even if its prefix is executable.
func testWorkerLifecycle(t *testing.T, scenario string) {
	t.Helper()
	for _, tool := range []string{"sh", "head", "sha256sum", "mktemp"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("requires POSIX shell and Linux worker tools")
		}
	}
	worker := fmt.Sprintf(`#!/bin/sh
test "$1" = "-test.run=^Test%s$" && test "$2" = "-test.timeout=%s" && test "$3" = "-%s-worker" || exit 2
read -r control
echo "$control"
test "$control" = "\"ok\""
`, scenario, peerTimeout(scenario), strings.ToLower(scenario))
	sum := sha256.Sum256([]byte(worker))
	cmdline := workerCommand(scenario, int64(len(worker)), hex.EncodeToString(sum[:]))
	for _, tc := range []struct {
		name, image, control string
	}{
		{"success", worker, "ok"},
		{"worker-failure", worker, "fail"},
		{"checksum-mismatch", strings.Replace(worker, "ok", "no", 1), ""},
		{"truncated", worker[:len(worker)-1], ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "sh", "-c", cmdline)
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout, err := cmd.StdoutPipe()
			if err != nil || cmd.Start() != nil {
				t.Fatal("cannot start worker fixture")
			}
			defer func() {
				stdin.Close()
				if (cmd.Wait() == nil) != (tc.name == "success") {
					t.Error("wrong worker exit status")
				}
			}()
			peer := testPeer{json.NewDecoder(stdout), json.NewEncoder(stdin)}
			dir := peer.receive(t, "worker directory")
			if !workerDir(scenario, dir) {
				t.Fatal("unexpected worker directory")
			}
			t.Cleanup(func() {
				if _, err := os.Lstat(dir); !os.IsNotExist(err) {
					t.Error("temporary directory not removed")
				}
			})
			if _, err := io.WriteString(stdin, tc.image); err != nil {
				t.Fatal("cannot send test image")
			}
			if tc.control == "" {
				stdin.Close()
				var response string
				if peer.in.Decode(&response) != io.EOF {
					t.Fatal("unverified worker ran")
				}
				return
			}
			if peer.receive(t, "digest") != hex.EncodeToString(sum[:]) {
				t.Fatal("wrong checksum")
			}
			peer.send(t, tc.control)
			if peer.receive(t, "control") != tc.control {
				t.Fatal("control channel damaged")
			}
		})
	}
}
