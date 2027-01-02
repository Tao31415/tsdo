//go:build s50 && arm64

package e2e_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/candidate"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/proc"
	"tsdo/internal/testrelay"
)

const s50Tag = "v0.2.0-rc.1"

// Block access even if the caller ignores the error. Old servers have no
// outbound network permission, including system tailscaled. New servers can
// reach only loopback. Do not change the host's network or trust store.
const s50Profile = `(version 1)
(allow default)
(deny network*)
(allow network-bind network-inbound (local ip "localhost:*"))
`

type s50Replica struct {
	root, side, dir, exe, port, relay string
	audit                             bool
	legacy                            core.State
	original                          map[string][]byte
	client                            *apiclient.Client
	server                            *exec.Cmd
	diagnostic                        bytes.Buffer
	done                              chan error
}

func s50Require(t *testing.T, ok bool, step string) {
	t.Helper()
	if !ok {
		t.Fatal(step)
	}
}

func s50Read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	s50Require(t, err == nil, "fixture read")
	return b
}

func (r *s50Replica) sandbox(ctx context.Context, online bool, program string, args ...string) *exec.Cmd {
	return r.sandboxWithRules(ctx, online, "", program, args...)
}

func (r *s50Replica) sandboxWithRules(ctx context.Context, online bool, rules, program string, args ...string) *exec.Cmd {
	profile := s50Profile
	if r.audit {
		// Fail the process even when a library ignores the access error.
		// The explicit loopback exception below is still needed by clients.
		profile += `(deny file-read* file-write* (subpath (param "A")) (subpath (param "B")) (with send-signal SIGKILL))
(deny network-outbound
  (remote ip "*:*")
  (remote unix-socket (regex #"/[^/]*tailscale[^/]*$"))
  (with send-signal SIGKILL))
`
	} else {
		profile += `(deny file-read-data file-write* (subpath (param "A")) (subpath (param "B")))
`
	}
	if online {
		profile += `(allow network-bind network-inbound (local ip "*:*"))
(allow network-outbound (remote ip "localhost:*"))`
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/sandbox-exec", append([]string{
		"-D", "A=" + filepath.Join(r.root, "full", "state", "tsnet"),
		"-D", "B=" + filepath.Join(r.root, "lite", "state", "tsnet"),
		"-p", profile + "\n" + rules, program}, args...)...)
	cmd.Dir = r.root
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + r.root, "USER=sample", "TSDO_HOSTNAME=sample-" + r.side,
		"TSDO_SYNC_BIND=127.0.0.1", "TSDO_TAILCAT_DERP_MAP_URL=" + r.relay, "TSDO_SYNC_INTERVAL=350ms",
		"TSDO_STATE_DIR=" + r.dir, "TSDO_LOCAL_PORT=" + r.port, "TSDO_REMINDER_DIR=" + filepath.Join(r.root, "client"),
		"TSDO_TEST_CANDIDATE=" + os.Getenv("TSDO_TEST_CANDIDATE")}
	return cmd
}

func (r *s50Replica) cli(t *testing.T, lang, input string, success bool, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	flags := []string{"--state-dir", r.dir, "--local-port", r.port, "--lang", lang}
	cmd := r.sandbox(ctx, true, r.exe, append(flags, args...)...)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.CombinedOutput()
	var failed *exec.ExitError
	s50Require(t, success && err == nil || !success && errors.As(err, &failed) && failed.ExitCode() > 0, "unexpected CLI result: "+args[0])
	return string(out)
}

func (r *s50Replica) start(t *testing.T, old bool) {
	t.Helper()
	r.startWithRules(t, old, "")
}

func (r *s50Replica) startWithRules(t *testing.T, old bool, rules string) {
	t.Helper()
	want := s50Tag
	if old {
		want = "v0.1.4"
	}
	r.startVersion(t, want, rules)
}

func (r *s50Replica) startVersion(t *testing.T, want, rules string) {
	t.Helper()
	s50Require(t, r.server == nil, "overlapping process")
	old := want == "v0.1.4"
	r.server = r.sandboxWithRules(t.Context(), !old, rules, r.exe, "server", "--foreground")
	r.diagnostic.Reset()
	r.server.Stderr = &r.diagnostic
	s50Require(t, r.server.Start() == nil, "start server")
	done := make(chan error, 1)
	r.done = done
	go func(cmd *exec.Cmd) { done <- cmd.Wait() }(r.server)
	t.Cleanup(func() {
		if r.done == done && r.server != nil {
			_ = r.server.Process.Kill()
			<-done
			r.server = nil
		}
	})
	base := "http://127.0.0.1:" + r.port
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	for {
		select {
		case <-done:
			r.server = nil
			t.Fatal("server exited before readiness")
		case <-ctx.Done():
			t.Fatal("server readiness")
		case <-time.After(25 * time.Millisecond):
		}
		bound := base
		if !old {
			var err error
			bound, err = proc.Probe(ctx, r.dir, base)
			if err != nil || bound == "" {
				continue
			}
		}
		cl := apiclient.New(bound)
		h, err := cl.GetHealth()
		if err != nil {
			continue
		}
		s50Require(t, h.OK && h.Node == r.legacy.NodeID && h.Version == want, "wrong replica or build")
		r.client = cl
		return
	}
}

func (r *s50Replica) stop(t *testing.T, alreadyStopped bool) {
	t.Helper()
	if !alreadyStopped {
		s50Require(t, r.server.Process.Signal(syscall.SIGTERM) == nil, "signal fixture")
	}
	select {
	case err := <-r.done:
		r.server = nil
		r.client = nil
		if err != nil {
			// Keep diagnostics restricted to process status and Go source
			// locations. Never emit request bodies, identities or addresses.
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				frames := regexp.MustCompile(`[a-zA-Z0-9_]+[.]go:[0-9]+`).FindAllString(r.diagnostic.String(), 10)
				var markers []string
				for _, marker := range []string{"panic:", "shutting down", "context deadline exceeded", "context canceled", "closed network connection", "broken pipe", "permission denied"} {
					if bytes.Contains(r.diagnostic.Bytes(), []byte(marker)) {
						markers = append(markers, marker)
					}
				}
				t.Fatalf("server did not exit cleanly (exit=%d, markers=%q, frames=%v)", exit.ExitCode(), markers, frames)
			}
			t.Fatal("server wait failed")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server still running")
	}
}

func (r *s50Replica) editLegacy(t *testing.T) {
	t.Helper()
	r.start(t, true)
	for _, row := range []struct{ method, prefix, body string }{
		{"PATCH", "keep-", `{"title":"unsynced-` + r.side + `","done":true}`},
		{"DELETE", "remove-", ""},
	} {
		req, err := http.NewRequestWithContext(t.Context(), row.method, r.client.Base+"/todos/"+row.prefix+r.side, strings.NewReader(row.body))
		s50Require(t, err == nil, "legacy request")
		req.Header.Set("Content-Type", "application/json")
		resp, err := r.client.HC.Do(req)
		s50Require(t, err == nil, "legacy API")
		resp.Body.Close()
		s50Require(t, resp.StatusCode == 200, "legacy edit or deletion")
	}
	r.stop(t, false)
}

func (r *s50Replica) checkOriginal(t *testing.T, format int, extended bool) {
	t.Helper()
	st, err := core.ReadState(filepath.Join(r.dir, "state.json"))
	s50Require(t, err == nil && st.Format == format && st.NodeID == r.legacy.NodeID && st.CreatedAt.Equal(r.legacy.CreatedAt), "node or creation time changed")
	for name, b := range r.original {
		if name == "state.json" && format != 1 {
			continue
		}
		now := s50Read(t, filepath.Join(r.dir, name))
		s50Require(t, bytes.Equal(now, b) || extended && strings.HasPrefix(name, "ops/") && bytes.HasPrefix(now, b), "historical bytes changed")
	}
}

// The prompt is the last point before consent. Keep stdin open until the
// caller has performed the intervening operation or interrupted the process.
func (r *s50Replica) upgradePrompt(t *testing.T, ctx context.Context, lang string, args ...string) (*exec.Cmd, io.WriteCloser, *bufio.Reader) {
	t.Helper()
	flags := []string{"--state-dir", r.dir, "--local-port", r.port, "--lang", lang}
	cmd := r.sandbox(ctx, true, r.exe, append(flags, args...)...)
	in, err := cmd.StdinPipe()
	s50Require(t, err == nil, "confirmation input")
	out, err := cmd.StdoutPipe()
	s50Require(t, err == nil && cmd.Start() == nil, "confirmation process")
	t.Cleanup(func() {
		_ = in.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	})
	rd := bufio.NewReader(out)
	for {
		part, err := rd.ReadString(']')
		s50Require(t, err == nil, "confirmation prompt unavailable")
		if strings.HasSuffix(part, "[y/N]") {
			return cmd, in, rd
		}
	}
}

func (r *s50Replica) interruptPrompt(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd, _, _ := r.upgradePrompt(t, ctx, "en", "upgrade-format")
	killed := cmd.Process.Kill()
	err := cmd.Wait()
	s50Require(t, ctx.Err() == nil && killed == nil && err != nil, "confirmation was not interrupted")
	h, err := r.client.GetHealth()
	s50Require(t, err == nil && h.Protection == "upgradeRequired", "lost original service after interruption")
	_, err = os.Lstat(filepath.Join(r.dir, "upgrade"))
	s50Require(t, os.IsNotExist(err), "published without consent")
	r.checkOriginal(t, 1, false)
}

// Verify the v0.1.4 reader itself refuses the structured node ID.
func (r *s50Replica) rejectDowngrade(t *testing.T) {
	t.Helper()
	name := "tsdo"
	if r.side == "lite" {
		name += "-lite"
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	// The historical program stats tsnet in its directory setup.
	// Retain the original data denial, with stricter checks only on new code.
	legacy := *r
	legacy.audit = false
	cmd := legacy.sandbox(ctx, false, filepath.Join(os.Getenv("TSDO_S50_LEGACY"), name), "server", "--foreground")
	out, err := cmd.CombinedOutput()
	s50Require(t, ctx.Err() == nil && err != nil && bytes.Contains(out, []byte("parse state.json")), "old reader accepted converted identity")
	r.checkOriginal(t, 2, false)
}

func (r *s50Replica) convert(t *testing.T) {
	t.Helper()
	r.checkOriginal(t, 1, false)
	r.start(t, false)
	h, err := r.client.GetHealth()
	s50Require(t, err == nil && h.Net.State == "offline" && h.Protection == "upgradeRequired", "legacy service writable")
	s, err := r.client.Snapshot()
	s50Require(t, err == nil && len(s.Lists) == 2 && len(s.Todos) == 3, "legacy view")
	_, err = r.client.CreateGroup()
	s50Require(t, err != nil, "legacy service created group")
	for _, lang := range []string{"en", "zh"} {
		msg := "Offline, read-only"
		if lang == "zh" {
			msg = "离网只读"
		}
		out := r.cli(t, lang, "", true, "ls", "--all")
		s50Require(t, strings.Contains(out, msg) && strings.Contains(out, "unsynced-"+r.side), "read-only listing")
		out = r.cli(t, lang, "", false, "add", "blocked")
		s50Require(t, strings.Contains(out, "upgrade-format"), "blocked write guidance")
		r.cli(t, lang, "no\n", false, "upgrade-format")
		r.checkOriginal(t, 1, false)
		_, err = os.Lstat(filepath.Join(r.dir, "upgrade"))
		s50Require(t, os.IsNotExist(err), "published after decline")
	}
	r.interruptPrompt(t)
	lang, notice := "en", "Service remains stopped"
	if r.side == "lite" {
		lang, notice = "zh", "服务仍已停止"
	}
	s50Require(t, strings.Contains(r.cli(t, lang, "yes\n", true, "upgrade-format"), notice), "missing stop confirmation")
	r.stop(t, true)
	r.checkOriginal(t, 2, false)
	r.cli(t, lang, "", true, "upgrade-format", "--resume")
	r.rejectDowngrade(t)
	r.start(t, false)
	g, err := r.client.GetGroup()
	s50Require(t, err == nil && g.State == group.Independent && len(g.Members) == 0, "unexpected membership")
	r.cli(t, lang, "", true, "add", "offline-"+r.side, "--list", r.side)
	s, err = r.client.Snapshot()
	s50Require(t, err == nil && len(s.Todos) == 4, "offline write")
	r.checkOriginal(t, 2, true)
}

func s50Pair(t *testing.T, a, b *s50Replica) string {
	t.Helper()
	created, err := a.client.CreateGroup()
	s50Require(t, err == nil && created.ID != "", "create group")
	inv, err := a.client.CreateInvitation()
	s50Require(t, err == nil, "issue invitation")
	for _, r := range []*s50Replica{a, b} {
		s, err := r.client.Snapshot()
		s50Require(t, err == nil && len(s.Todos) == 4, "merged before authorization")
	}
	joined, err := b.client.JoinGroup(inv.Token)
	s50Require(t, err == nil && !joined.AckPending && joined.ID == created.ID, "explicit join")
	return created.ID
}

func s50Merged(t *testing.T, a, b *s50Replica, id string) {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for {
		x, ex := a.client.GetOrigins("", "")
		y, ey := b.client.GetOrigins("", "")
		if ex == nil && ey == nil && len(x.Entries) == 12 && reflect.DeepEqual(x, y) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("operation histories did not converge")
		}
		time.Sleep(80 * time.Millisecond)
	}
	for _, r := range []*s50Replica{a, b} {
		g, err := r.client.GetGroup()
		s50Require(t, err == nil && g.ID == id && g.State == group.Active && g.Version == 2 && len(g.Members) == 2, "wrong roster")
		snap, err := r.client.Snapshot()
		s50Require(t, err == nil && len(snap.Todos) == 4 && len(snap.Lists) == 2, "visible merged history")
		d, err := r.client.Deleted("")
		s50Require(t, err == nil && len(d.Entries) == 2, "deletions lost")
		for _, src := range []*s50Replica{a, b} {
			keep, added, deleted := false, false, false
			for _, v := range snap.Todos {
				if v.Str("list_id") != "list-"+src.side {
					continue
				}
				if v.ID == "keep-"+src.side && v.Str("title") == "unsynced-"+src.side && v.Bool("done") && v.Str("notes") == "old\r\n" {
					keep = true
				}
				if v.Str("title") == "offline-"+src.side {
					added = true
				}
			}
			for _, v := range d.Entries {
				if v.ID == "remove-"+src.side && v.ListID == "list-"+src.side {
					deleted = true
				}
			}
			s50Require(t, keep && added && deleted, "merged fields or original assignment")
		}
	}
}

// TestS50Legacy uses two native legacy processes. Only the release HTTP
// transport and the stop callback in the separately compiled v0.1.4 updater
// driver are substituted. Both old processes must already have exited.
// Run with test/testdata/s50.sh, never against an installed application.
func TestS50Legacy(t *testing.T) {
	old, dist := os.Getenv("TSDO_S50_LEGACY"), os.Getenv("TSDO_TEST_CANDIDATE")
	if old == "" || dist == "" {
		t.Fatal("run test/testdata/s50.sh with an isolated candidate")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	s50Require(t, err == nil, "temporary root")
	asset := candidate.AssetName()
	program := s50Read(t, filepath.Join(dist, asset))
	sums, err := candidate.Manifest(s50Read(t, filepath.Join(dist, candidate.Checksums)))
	s50Require(t, err == nil && candidate.Sum(program) == sums[asset], "unverified candidate")
	_, err = candidate.Verify(program, s50Tag, asset)
	s50Require(t, err == nil, "wrong candidate")
	relay := testrelay.New(t)
	var replicas []*s50Replica
	for i, side := range []string{"full", "lite"} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		s50Require(t, err == nil, "local port")
		port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
		ln.Close()
		r := &s50Replica{root: root, dir: filepath.Join(root, side, "state"), exe: filepath.Join(root, side, "tsdo"), side: side, port: port, relay: relay}
		replicas = append(replicas, r)
		dir := filepath.Join(r.dir, "tsnet")
		s50Require(t, os.MkdirAll(dir, 0700) == nil, "legacy directory")
		marker := filepath.Join(dir, "tailscaled.state")
		s50Require(t, os.WriteFile(marker, []byte("synthetic"), 0600) == nil, "canary")
		s50Require(t, string(s50Read(t, marker)) == "synthetic", "unreadable positive control")
		for _, online := range []bool{false, true} {
			cmd := r.sandbox(t.Context(), online, "/bin/cat", marker)
			var exit *exec.ExitError
			out, err := cmd.CombinedOutput()
			s50Require(t, errors.As(err, &exit) && exit.ExitCode() == 1 && bytes.Contains(out, []byte("Operation not permitted")), "canary was not sandboxed")
		}
		file := []string{"tsdo", "tsdo-lite"}[i]
		s50Require(t, os.WriteFile(r.exe, s50Read(t, filepath.Join(old, file)), 0700) == nil, "copy old program")
		out := r.cli(t, "en", "", true, "version")
		s50Require(t, strings.Contains(out, "tsdo v0.1.4") && strings.Contains(out, "variant: "+side), "wrong legacy program")
	}
	a, b := replicas[0], replicas[1]
	s50Require(t, a.port != b.port, "port reused")
	driver := func(mode string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := a.sandbox(ctx, false, filepath.Join(old, "driver"), mode)
		s50Require(t, cmd.Run() == nil, "legacy driver "+mode)
	}
	driver("seed")
	for _, r := range replicas {
		st, err := core.ReadState(filepath.Join(r.dir, "state.json"))
		s50Require(t, err == nil && st.Format == 1, "legacy identity")
		r.legacy = st
		r.editLegacy(t)
	}
	for _, r := range replicas {
		r.original = map[string][]byte{}
		for _, name := range []string{"state.json", "tsnet/tailscaled.state", "ops/" + a.legacy.NodeID + ".jsonl", "ops/" + b.legacy.NodeID + ".jsonl"} {
			r.original[name] = s50Read(t, filepath.Join(r.dir, name))
		}
		for _, src := range replicas {
			name := "ops/" + src.legacy.NodeID + ".jsonl"
			count := 3
			if src == r {
				count = 5
			}
			s50Require(t, bytes.Count(r.original[name], []byte{'\n'}) == count, "unsynced history setup")
		}
	}
	for _, mode := range []string{"check", "damaged", "lite"} {
		driver(mode)
		for i, r := range replicas {
			s50Require(t, bytes.Equal(s50Read(t, r.exe), s50Read(t, filepath.Join(old, []string{"tsdo", "tsdo-lite"}[i]))), "changed old program before authorized replacement")
			r.checkOriginal(t, 1, false)
		}
	}
	// Separately exercise both historical CLI variants, including the
	// executable self-replacement path, with only HTTP responses substituted.
	for i, r := range replicas {
		probe := r.exe + "-cli"
		saved := s50Read(t, filepath.Join(old, []string{"driver", "driver-lite"}[i]))
		s50Require(t, os.WriteFile(probe, saved, 0700) == nil, "CLI probe")
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		cmd := r.sandbox(ctx, false, probe, "update", "--version", s50Tag)
		cmd.Env = append(cmd.Env, "TSDO_UPDATE_REPO=sample/project")
		out, err := cmd.CombinedOutput()
		cancel()
		if i == 0 {
			s50Require(t, err == nil && bytes.Equal(s50Read(t, probe), program), "legacy CLI self replacement")
		} else {
			s50Require(t, err != nil && bytes.Contains(out, []byte("has no asset")) && bytes.Contains(out, []byte(asset+"-lite")) && bytes.Equal(s50Read(t, probe), saved), "legacy CLI missing lite")
		}
		r.checkOriginal(t, 1, false)
	}
	driver("full")
	s50Require(t, bytes.Equal(s50Read(t, a.exe), program), "in-place upgrade failed")
	s50Require(t, bytes.Equal(s50Read(t, b.exe), s50Read(t, filepath.Join(old, "tsdo-lite"))), "lite changed automatically")
	// Manual reinstall is a separate choice, after local package verification.
	s50Require(t, os.WriteFile(b.exe+".new", program, 0700) == nil && os.Rename(b.exe+".new", b.exe) == nil, "manual reinstall")
	for _, r := range replicas {
		s50Require(t, bytes.Equal(s50Read(t, r.exe), program), "unexpected installed bytes")
		r.audit = true
		r.auditControls(t)
		r.convert(t)
	}
	// Crash after the offline edit was acknowledged. Reopening must not
	// resend it, forget its receipt or enroll the replica.
	for _, r := range replicas {
		s50Require(t, r.server.Process.Kill() == nil, "interrupt offline service")
		err := <-r.done
		r.server = nil
		var exit *exec.ExitError
		s50Require(t, errors.As(err, &exit) && exit.ProcessState.Sys().(syscall.WaitStatus).Signal() == syscall.SIGKILL, "expected hard stop")
		r.start(t, false)
		g, err := r.client.GetGroup()
		s50Require(t, err == nil && g.State == group.Independent, "automatic membership on restart")
	}
	id := s50Pair(t, a, b)
	s50Merged(t, a, b, id)
	for _, r := range replicas {
		r.stop(t, false)
	}
	for _, r := range replicas {
		r.start(t, false)
	}
	s50Merged(t, a, b, id)
	var merged map[string][]model.Op
	for _, r := range replicas {
		r.stop(t, false)
		r.checkOriginal(t, 2, true)
		c, err := core.Open(r.dir)
		s50Require(t, err == nil && c.Protection() == "" && c.NodeID() == r.legacy.NodeID, "restart integrity")
		got := c.Log.All()
		s50Require(t, len(got) == 2 && (merged == nil || reflect.DeepEqual(got, merged)), "operation content changed across peers")
		merged = got
		history, err := c.History()
		s50Require(t, err == nil && len(history) == 1 && history[0].Completed() == 1, "missing or replicated receipt")
		for i, src := range replicas {
			node := src.legacy.NodeID
			ops := got[node]
			s50Require(t, len(ops) == 6 && c.Vector()[node] == 6, "missing operation")
			for j, op := range ops {
				s50Require(t, op.Node == node && op.Seq == uint64(j+1) && op.ID == node+":"+strconv.Itoa(j+1), "origin continuity")
				if j < 3 {
					s50Require(t, op.Account == src.side+"@example.invalid" && len(op.IPs) == 1 && op.IPs[0] == []string{"192.0.2.1", "192.0.2.2"}[i], "legacy origin lost")
				}
			}
			s50Require(t, ops[3].Kind == model.KindTodoUpdate && ops[4].Kind == model.KindTodoDelete && ops[5].Kind == model.KindTodoCreate && ops[5].Account == "", "invalid operation boundaries")
			data := s50Read(t, filepath.Join(r.dir, "ops", node+".jsonl"))
			want := 0
			if src == r {
				want = 1
			}
			s50Require(t, bytes.Count(data, []byte(`"local_receipt"`)) == want && bytes.Count(data, []byte{'\n'}) == 6, "duplicated history or leaked receipt")
		}
	}
}

// Positive controls use the same sandbox and disposable paths as the
// candidate. Check the signal, not just a failing exit status.
func (r *s50Replica) auditControls(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	marker := filepath.Join(r.dir, "tsnet", "tailscaled.state")
	sock := filepath.Join(r.root, "tailscaled.sock")
	ln, err := net.Listen("unix", sock)
	s50Require(t, err == nil, "isolated control socket")
	defer ln.Close()
	accepted := make(chan bool, 1)
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			conn.Close()
		}
		accepted <- err == nil
	}()
	controls := [][]string{{"/bin/cat", marker}, {"/usr/bin/stat", marker}, {"/usr/bin/nc", "-w", "1", "-U", sock}}
	for _, args := range controls {
		s50Require(t, exec.CommandContext(ctx, args[0], args[1:]...).Run() == nil, "invalid audit control "+filepath.Base(args[0]))
		cmd := r.sandbox(ctx, true, args[0], args[1:]...)
		var exit *exec.ExitError
		err := cmd.Run()
		s50Require(t, ctx.Err() == nil && errors.As(err, &exit) && exit.ProcessState.Sys().(syscall.WaitStatus).Signal() == syscall.SIGKILL, "sandbox missed access attempt by "+filepath.Base(args[0]))
	}
	select {
	case ok := <-accepted:
		s50Require(t, ok, "socket control not reached")
	case <-ctx.Done():
		t.Fatal("socket control timeout")
	}
}
