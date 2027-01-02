//go:build s50 && arm64

package e2e_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"tsdo/internal/candidate"
	"tsdo/internal/core"
	"tsdo/internal/proc"
)

// Both servers and both conversion commands run the same installed file.
// A format upgrade must stop just its selected writer. The other writer
// must still exclude replacement, even after the upgrade command exits.
func TestS50LegacySharedProgram(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			a, b := s50LegacyReplicas(t)
			manifest := filepath.Join(os.Getenv("TSDO_TEST_CANDIDATE"), candidate.Checksums)
			a.cli(t, lang, "", true, "register-install", "sample/project", manifest)
			record := filepath.Join(a.exe+".install", "record.json")
			before := s50Read(t, record)
			lock, err := os.Open(filepath.Join(a.exe+".install", "run.lock"))
			s50Require(t, err == nil, "run lock")
			defer lock.Close()
			exclusive := func(want bool) {
				t.Helper()
				err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
				if want {
					s50Require(t, err == nil && syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) == nil, "exclusive lease unavailable")
				} else {
					s50Require(t, err == syscall.EWOULDBLOCK, "replacement not excluded")
				}
			}
			exclusive(true)
			b.cli(t, lang, "y\n", true, "upgrade-format")
			b.start(t, false)
			exclusive(false)
			a.start(t, false)
			// The right program with the other replica's port is not a match.
			wrong := &s50Replica{root: a.root, side: a.side, dir: a.dir, exe: a.exe, port: b.port, relay: a.relay, audit: true}
			msg := wrong.cli(t, lang, "y\n", false, "upgrade-format")
			s50Require(t, strings.Contains(msg, "--local-port") && !strings.Contains(msg, "[y/N]"), "missing port mismatch before consent")
			h, err := a.client.GetHealth()
			s50Require(t, err == nil && h.Protection == "upgradeRequired", "wrong selection stopped or upgraded A")
			a.checkOriginal(t, 1, false)
			writeB := func(name string) {
				t.Helper()
				_, err := b.client.CreateList(name)
				s50Require(t, err == nil, "original B instance not writable")
			}
			a.confirmUpgrade(t, lang, false, func() {
				// The replacement service has the same port, directory and node.
				a.stop(t, false)
				a.start(t, false)
			}, "upgrade-format")
			h, err = a.client.GetHealth()
			s50Require(t, err == nil && h.Protection == "upgradeRequired", "old prompt stopped a new instance")
			a.checkOriginal(t, 1, false)
			a.confirmUpgrade(t, lang, true, func() { writeB("during") }, "upgrade-format")
			a.stop(t, true)
			a.checkOriginal(t, 2, false)
			bound, err := proc.Probe(t.Context(), a.dir, "http://127.0.0.1:"+a.port)
			s50Require(t, err == nil && bound == "", "A restarted automatically")
			exclusive(false)
			writeB("after")
			b.stop(t, false)
			exclusive(true)
			b.checkOriginal(t, 2, true)
			s50Require(t, bytes.Equal(before, s50Read(t, record)), "installation changed")
			for _, r := range []*s50Replica{a, b} {
				c, err := core.Open(r.dir)
				s50Require(t, err == nil && c.Protection() == "", "cannot reopen replica")
				v := c.Vector()
				want := uint64(3)
				if r == b {
					want = 5
				}
				s50Require(t, len(v) == 2 && v[a.legacy.NodeID] == 3 && v[b.legacy.NodeID] == want, "unexpected history after conversion")
				history, err := c.History()
				s50Require(t, err == nil && uint64(len(history)) == want-3, "unexpected submission history")
				if r == b {
					ops := c.Log.All()[b.legacy.NodeID]
					s50Require(t, len(ops) == 5 && ops[3].Fields["name"] == "during" && ops[4].Fields["name"] == "after", "changed B writes")
				}
			}
		})
	}
}

func s50LegacyReplicas(t *testing.T) (*s50Replica, *s50Replica) {
	t.Helper()
	old := os.Getenv("TSDO_S50_LEGACY")
	s50Require(t, filepath.IsAbs(old), "run test/testdata/s50.sh")
	a := s50CandidateReplica(t)
	b := &s50Replica{root: a.root, side: "lite", dir: filepath.Join(a.root, "lite", "state"),
		exe: a.exe, port: s50Port(t), relay: a.relay}
	s50Require(t, a.port != b.port, "port reused")
	seed := a.sandbox(t.Context(), false, filepath.Join(old, "driver"), "seed")
	s50Require(t, seed.Run() == nil, "legacy writers")
	for _, r := range []*s50Replica{a, b} {
		st, err := core.ReadState(filepath.Join(r.dir, "state.json"))
		s50Require(t, err == nil && st.Format == 1, "legacy state")
		r.legacy = st
		r.audit = true
	}
	for _, r := range []*s50Replica{a, b} {
		r.original = map[string][]byte{}
		for _, name := range []string{"state.json", "ops/" + a.legacy.NodeID + ".jsonl", "ops/" + b.legacy.NodeID + ".jsonl"} {
			r.original[name] = s50Read(t, filepath.Join(r.dir, name))
		}
	}
	return a, b
}

func (r *s50Replica) confirmUpgrade(t *testing.T, lang string, success bool, action func(), args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd, in, rd := r.upgradePrompt(t, ctx, lang, args...)
	action()
	_, err := io.WriteString(in, "yes\n")
	s50Require(t, err == nil && in.Close() == nil, "confirm selected upgrade")
	rest, err := io.ReadAll(rd)
	s50Require(t, err == nil, "read upgrade result")
	err = cmd.Wait()
	if !success {
		s50Require(t, ctx.Err() == nil && err != nil && cmd.ProcessState.ExitCode() == 1, "stale upgrade confirmation accepted")
		return
	}
	s50Require(t, err == nil, "selected upgrade failed")
	msg := "Service remains stopped"
	if lang == "zh" {
		msg = "服务仍已停止"
	}
	s50Require(t, bytes.Contains(rest, []byte(msg)), "missing shutdown notice")
}

// The replica grant survives a change of compatible executable. The
// installation still needs its own exact manifest. These two local builds
// share source and protocol, so this cannot predict future compatibility.
func TestS50LegacyCompatibleResume(t *testing.T) {
	const nextTag = "v0.2.0-rc.2"
	old := os.Getenv("TSDO_S50_LEGACY")
	s50Require(t, filepath.IsAbs(old), "run test/testdata/s50.sh")
	dist := filepath.Join(old, "successor")
	asset := candidate.AssetName()
	next := s50Read(t, filepath.Join(dist, asset))
	desc, err := candidate.Verify(next, nextTag, asset)
	s50Require(t, err == nil, "unverified successor descriptor")
	manifest := filepath.Join(dist, candidate.Checksums)
	sums, err := candidate.Manifest(s50Read(t, manifest))
	s50Require(t, err == nil && candidate.Sum(next) == sums[asset], "successor checksum")
	for _, lang := range []string{"en", "zh"} {
		for _, phase := range []string{"prepared", "sealed", "identity-switched"} {
			t.Run(lang+"/"+phase, func(t *testing.T) {
				r, _ := s50LegacyReplicas(t)
				original := s50Read(t, r.exe)
				current, err := candidate.Verify(original, s50Tag, asset)
				s50Require(t, err == nil && !bytes.Equal(original, next) && current.Commit == desc.Commit &&
					desc.Supports(current.Capabilities) && candidate.Compare(desc.Tag, current.Tag) > 0, "incompatible program fixture")
				switch phase {
				case "prepared":
					r.interruptConversion(t, lang, "unlink", "upgrade/phase.json", false, "upgrade-format")
				case "sealed":
					r.interruptConversion(t, lang, "unlink", "state.json", false, "upgrade-format")
				case "identity-switched":
					r.interruptConversion(t, lang, "create", "upgrade/complete.json", false, "upgrade-format")
				}
				first, err := core.ReviewFormat(r.dir, true)
				s50Require(t, err == nil && first.Phase == phase, "wrong first program phase")
				before := r.conversionFiles(t)
				firstExe := r.exe
				r.exe = filepath.Join(r.root, "newer")
				s50Require(t, os.WriteFile(r.exe, next, 0700) == nil, "successor fixture")
				wrong := filepath.Join(os.Getenv("TSDO_TEST_CANDIDATE"), candidate.Checksums)
				r.cli(t, lang, "", false, "register-install", "sample/project", wrong)
				_, err = os.Lstat(r.exe + ".install")
				s50Require(t, os.IsNotExist(err), "wrong installation manifest accepted")
				r.cli(t, lang, "", true, "register-install", "sample/project", manifest)
				record := filepath.Join(r.exe+".install", "record.json")
				installed := s50Read(t, record)
				s50Require(t, strings.Contains(r.cli(t, lang, "", true, "version"), "tsdo "+nextTag), "wrong running successor")
				r.cli(t, lang, "yes\n", false, "upgrade-format")
				s50Require(t, reflect.DeepEqual(before, r.conversionFiles(t)), "successor reauthorized the conversion")
				r.cli(t, lang, "", true, "upgrade-format", "--resume")
				r.checkStopped(t)
				r.checkOriginal(t, 2, false)
				last, err := core.ReviewFormat(r.dir, true)
				s50Require(t, err == nil && last.Phase == "active" && last.ID == first.ID && first.Head == last.Head &&
					first.Generation == last.Generation && last.Boundary() == first.Boundary(), "successor lost original grant")
				s50Require(t, bytes.Equal(installed, s50Read(t, record)) && bytes.Equal(original, s50Read(t, firstExe)) &&
					bytes.Equal(next, s50Read(t, r.exe)), "replica authorization changed installation")
			})
		}
	}
}
