//go:build s50public && (windows || linux) && amd64

package e2e_test

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tsdo/internal/candidate"
	"tsdo/internal/core"
	"tsdo/internal/proc"
	"tsdo/internal/testrelay"
)

// Use only with the verified development kit. The released program is a
// read-only control. No updater or external download is involved.
func TestS50Development(t *testing.T) {
	in := os.Getenv("TSDO_S50_INPUT")
	s50Require(t, filepath.IsAbs(in), "verified inputs missing")
	root, err := filepath.EvalSymlinks(t.TempDir())
	s50Require(t, err == nil, "test root")
	asset := candidate.AssetName()
	ext := filepath.Ext(asset)
	rc := filepath.Join(in, asset)
	d, err := candidate.Verify(s50Read(t, rc), s50Tag, asset)
	s50Require(t, err == nil && d.Commit == "5361f5f13c271d06c059d1c3b10f1856b55196a0", "wrong control")
	dev := s50Read(t, filepath.Join(in, "dev"+ext))
	relay := testrelay.New(t)
	var pair []*s50Replica
	var guards []func()
	for _, side := range []string{"full", "lite"} {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		s50Require(t, err == nil, "test port")
		port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
		r := &s50Replica{root: root, side: side, dir: filepath.Join(root, side, "state"), port: port, relay: relay, old: filepath.Join(in, side+ext)}
		r.exe = r.old
		s50Require(t, ln.Close() == nil && os.MkdirAll(filepath.Join(r.dir, "tsnet"), 0700) == nil, "fresh state")
		marker := filepath.Join(r.dir, "tsnet", "tailscaled.state")
		s50Require(t, os.WriteFile(marker, []byte("synthetic"), 0600) == nil, "synthetic marker")
		dirID, markerID := identity(t, r.dir), identity(t, marker)
		release := guardLogin(t, marker)
		guards = append(guards, func() {
			release()
			s50Require(t, dirID == identity(t, r.dir) && markerID == identity(t, marker) && string(s50Read(t, marker)) == "synthetic", "marker changed")
		})
		pair = append(pair, r)
	}
	a, b := pair[0], pair[1]
	s50Require(t, a.port != b.port, "port reuse")
	seedOld(t, filepath.Join(in, "writer"+ext), a, b)
	for _, r := range pair {
		r.exe = filepath.Join(root, r.side, "tsdo"+ext)
		s50Require(t, os.WriteFile(r.exe, dev, 0700) == nil && strings.Contains(r.cli(t, "en", "", true, "version"), "tsdo dev "), "development version")
		lock := filepath.Join(r.dir, "server.lock")
		for i, lang := range []string{"en", "zh"} {
			for _, exe := range []string{rc, r.exe} {
				_, e := os.Lstat(lock)
				s50Require(t, os.IsNotExist(e), "expected missing lock")
				ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
				c := r.command(ctx, exe, r.flags(lang, "doctor")...)
				out, err := c.CombinedOutput()
				cancel()
				if exe == rc && runtime.GOOS == "windows" {
					s50Require(t, err != nil && c.ProcessState != nil && c.ProcessState.ExitCode() == 1 && bytes.Contains(out, []byte([]string{"Inspection incomplete", "检查未完成"}[i])), "expected original Windows defect")
				} else {
					s50Require(t, err == nil && bytes.Contains(out, []byte("upgrade-format")) && bytes.Contains(out, []byte([]string{"log ok", "日志正常"}[i])), "first doctor")
				}
				_, e = os.Lstat(lock)
				s50Require(t, os.IsNotExist(e), "doctor created a lock")
				r.checkOriginal(t, 1, false)
			}
		}
		t.Logf("QA %s bilingual original control and development doctor verified", r.side)
		r.convert(t)
	}
	id := s50Pair(t, a, b)
	ready := func() {
		s50Merged(t, a, b, id, 7)
		requireLink(t, a, b)
	}
	ready()
	for _, r := range pair {
		r.stop(t, false)
	}
	checkMergedDisk(t, a, b, 7)
	for round := 1; round <= 6; round++ {
		for _, r := range pair {
			r.start(t)
		}
		// Deliberately no sync-status check or delay before stopping.
		s50Merged(t, a, b, id, 7)
		for _, r := range pair {
			begin := time.Now()
			if round <= 3 {
				r.stop(t, false)
			} else {
				lang := []string{"en", "zh"}[round%2]
				r.cli(t, lang, "", true, "stop")
				r.stop(t, true)
			}
			v, err := proc.InspectStopped(r.dir)
			s50Require(t, err == nil && v.Code() == 0 && v.State.NodeID == r.legacy.NodeID, "stopped lock or identity")
			t.Logf("QA early round %d %s ms %d", round, r.side, time.Since(begin).Milliseconds())
		}
		checkMergedDisk(t, a, b, 7)
	}
	for _, r := range pair {
		r.start(t)
	}
	ready()
	for _, r := range pair {
		r.cli(t, "en", "", true, "add", "restart-"+r.side, "--list", r.side)
	}
	s50Merged(t, a, b, id, 8)
	for _, r := range pair {
		r.stop(t, false)
		s50Require(t, core.Inspect(r.dir).Code() == 0 && bytes.Equal(dev, s50Read(t, r.exe)), "final inspection")
	}
	checkMergedDisk(t, a, b, 8)
	for _, check := range guards {
		check()
	}
	t.Log("QA both reconnected after early stops and histories reached 8/8")
}
