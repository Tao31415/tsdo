//go:build s50public && linux && amd64

package e2e_test

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"tsdo/internal/candidate"
	"tsdo/internal/core"
	"tsdo/internal/testrelay"
)

// Focused shutdown control, no public downloads and no update claims.
// Compare stopping after the old history becomes visible against stopping
// after a new successful sync in both directions. Use new roots per case.
func TestS50ReopenStop(t *testing.T) {
	for _, connected := range []bool{false, true} {
		label := "history"
		if connected {
			label = "sync"
		}
		t.Run(label, func(t *testing.T) {
			in := os.Getenv("TSDO_S50_INPUT")
			s50Require(t, filepath.IsAbs(in), "verified inputs missing")
			program := s50Read(t, filepath.Join(in, candidate.AssetName()))
			s50Require(t, candidate.Sum(program) == "fce7f69e34fc2eead2508f53eb4758bd6f7ecd5b1efba76cd41648de5912080f", "linux pin")
			root := t.TempDir()
			relay := testrelay.New(t)
			var pair []*s50Replica
			for _, side := range []string{"full", "lite"} {
				ln, e := net.Listen("tcp4", "127.0.0.1:0")
				s50Require(t, e == nil, "reserve port")
				r := &s50Replica{root: root, side: side, dir: filepath.Join(root, side, "state"), port: strconv.Itoa(ln.Addr().(*net.TCPAddr).Port), relay: relay, old: filepath.Join(in, side)}
				r.exe = r.old
				s50Require(t, ln.Close() == nil && os.MkdirAll(r.dir, 0700) == nil, "fresh state")
				pair = append(pair, r)
			}
			a, b := pair[0], pair[1]
			seedOld(t, filepath.Join(in, "writer"), a, b)
			for _, r := range pair {
				r.exe = filepath.Join(root, r.side, "tsdo")
				s50Require(t, os.WriteFile(r.exe, program, 0700) == nil, "private rc1")
				r.convert(t)
			}
			id := s50Pair(t, a, b)
			s50Merged(t, a, b, id, 7)
			requireLink(t, a, b)
			for _, r := range pair {
				r.stop(t, false)
			}
			for i := 1; i <= 4; i++ {
				for _, r := range pair {
					r.start(t)
				}
				s50Merged(t, a, b, id, 7)
				if connected {
					requireLink(t, a, b)
				}
				t.Logf("case %s round %d", label, i)
				for _, r := range pair {
					r.stop(t, false)
				}
				checkMergedDisk(t, a, b, 7)
				for _, r := range pair {
					s50Require(t, core.Inspect(r.dir).Code() == 0, "offline inspection")
				}
			}
		})
	}
}
