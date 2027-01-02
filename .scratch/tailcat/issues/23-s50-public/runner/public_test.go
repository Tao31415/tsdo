//go:build s50public && (windows || linux) && amd64

// Only the test package is built with this overlay. Child processes are
// original releases except for the explicitly offline history writer.
package e2e_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/candidate"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/model"
	"tsdo/internal/persist"
	"tsdo/internal/proc"
	"tsdo/internal/testrelay"
)

const s50Tag = "v0.2.0-rc.1"

type s50Replica struct {
	root, side, dir, exe, old, port, relay string
	legacy                                 core.State
	original                               map[string][]byte
	client                                 *apiclient.Client
	server                                 *exec.Cmd
	done                                   chan error
	member                                 string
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

func identity(t *testing.T, name string) string {
	t.Helper()
	id, err := persist.Identity(name)
	s50Require(t, err == nil && id != "", "file identity")
	return id
}

func (r *s50Replica) command(ctx context.Context, program string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, program, args...)
	c.Dir = r.root
	c.Env = []string{"HOME=" + r.root, "USERPROFILE=" + r.root, "LOCALAPPDATA=" + r.root, "APPDATA=" + r.root,
		"TMP=" + r.root, "TEMP=" + r.root, "TMPDIR=" + r.root, "XDG_CONFIG_HOME=" + r.root,
		"USER=sample", "USERNAME=sample", "TSDO_HOSTNAME=sample-" + r.side,
		"TSDO_TAILCAT_DERP_MAP_URL=" + r.relay, "TSDO_MDNS_INTERFACE=s50-disabled",
		"TSDO_SYNC_INTERVAL=350ms", "TSDO_STATE_DIR=" + r.dir, "TSDO_LOCAL_PORT=" + r.port,
		"TSDO_REMINDER_DIR=" + filepath.Join(r.root, r.side, "reminders")}
	if runtime.GOOS == "windows" {
		c.Env = append(c.Env, "SystemRoot="+os.Getenv("SystemRoot"))
	}
	return c
}

func (r *s50Replica) flags(lang string, args ...string) []string {
	return append([]string{"--state-dir", r.dir, "--local-port", r.port, "--lang", lang}, args...)
}
func (r *s50Replica) cli(t *testing.T, lang, input string, success bool, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	c := r.command(ctx, r.exe, r.flags(lang, args...)...)
	c.Stdin = strings.NewReader(input)
	b, err := c.CombinedOutput()
	var exit *exec.ExitError
	if success && err != nil {
		if c.ProcessState != nil {
			t.Logf("CLI %s failed exit %d", args[0], c.ProcessState.ExitCode())
		}
		for _, k := range []string{"Inspection incomplete", "Operation not permitted", "Access is denied", "unknown flag", "upgrade-format", "shutting down", "log ok", "unable", "verify", "port", "timeout", "not running", "permission", "busy", "cannot", "version", "connection refused", "directory", "history", "maintenance", "protected", "check", "failed", "stopped", "conflict", "identity", "conversion", "refused", "format"} {
			if bytes.Contains(b, []byte(k)) {
				t.Log("CLI marker " + k)
			}
		}
	}
	s50Require(t, ctx.Err() == nil && (success && err == nil || !success && errors.As(err, &exit) && exit.ExitCode() > 0), r.side+" unexpected CLI result: "+args[0])
	return string(b)
}

func (r *s50Replica) start(t *testing.T) {
	t.Helper()
	s50Require(t, r.server == nil, "overlapping service")
	r.server = r.command(t.Context(), r.exe, r.flags("en", "server", "--foreground")...)
	s50Require(t, r.server.Start() == nil, "start service")
	done := make(chan error, 1)
	r.done = done
	go func(c *exec.Cmd) { done <- c.Wait() }(r.server)
	t.Cleanup(func() {
		if r.server != nil && r.done == done {
			_ = r.server.Process.Kill()
			<-done
			r.server = nil
		}
	})
	base := "http://127.0.0.1:" + r.port
	ctx, cancel := context.WithTimeout(t.Context(), 24*time.Second)
	defer cancel()
	for {
		select {
		case <-done:
			r.server = nil
			t.Fatal("early service exit")
		case <-ctx.Done():
			t.Fatal("service readiness")
		case <-time.After(45 * time.Millisecond):
		}
		bound, e := proc.Probe(ctx, r.dir, base)
		if e != nil || bound == "" {
			continue
		}
		cl := apiclient.New(bound)
		h, e := cl.GetHealth()
		s50Require(t, e == nil && h.OK && h.Node == r.legacy.NodeID && h.Version == s50Tag, "wrong service or version")
		r.client = cl
		return
	}
}

func (r *s50Replica) vacant(t *testing.T) {
	t.Helper()
	ln, e := net.Listen("tcp4", "127.0.0.1:"+r.port)
	s50Require(t, r.server == nil && e == nil && ln.Close() == nil, "test port not released")
}

func (r *s50Replica) stop(t *testing.T, alreadyStopped bool) {
	t.Helper()
	if !alreadyStopped {
		began := time.Now()
		err := proc.Stop(r.dir, "http://127.0.0.1:"+r.port, true, 10*time.Second)
		if err != nil {
			class := "other"
			for _, k := range []string{"did not stop", "Shutdown failed", "not running", "verify", "in use", "timeout", "busy", "replica", "stopTimeout", "notRunningAt", "stopFailed", "无法核实", "超时", "停服失败", "未在"} {
				if strings.Contains(err.Error(), k) {
					class = k
					break
				}
			}
			t.Logf("stop rejected side %s elapsed %d ms class %s", r.side, time.Since(began).Milliseconds(), class)
			base := "http://127.0.0.1:" + r.port
			bound, err := proc.Probe(t.Context(), r.dir, base)
			t.Logf("probe after rejection error %t running %t", err != nil, bound != "")
			select {
			case e := <-r.done:
				r.server = nil
				t.Logf("observed process exit clean %t", e == nil)
			case <-time.After(4 * time.Second):
				t.Log("still waiting for process")
			}
			t.Fatal("stop bound instance")
		}
	}
	select {
	case e := <-r.done:
		r.server = nil
		r.client = nil
		s50Require(t, e == nil, "service exit")
	case <-time.After(15 * time.Second):
		t.Fatal("shutdown timeout")
	}
	r.vacant(t)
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
	cmd := r.command(ctx, r.exe, append(flags, args...)...)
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

func (r *s50Replica) rejectDowngrade(t *testing.T) {
	t.Helper()
	// The old core rejects the structured identity before transport startup.
	r.checkOriginal(t, 2, false)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	cmd := r.command(ctx, r.old, r.flags("en", "server", "--foreground")...)
	out, err := cmd.CombinedOutput()
	s50Require(t, ctx.Err() == nil && err != nil && bytes.Contains(out, []byte("parse state.json")), "old reader accepted converted identity")
	r.checkOriginal(t, 2, false)
	r.vacant(t)
}
func (r *s50Replica) convert(t *testing.T) {
	t.Helper()
	r.checkOriginal(t, 1, false)
	r.start(t)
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
	r.start(t)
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

// On-disk equality on a restart cannot establish that either listener
// has reconnected. Require new in-process sync acknowledgements from
// the other member. Never send the stop request again after an error.
func linked(r, peer *s50Replica) bool {
	st, e := r.client.GetSyncStatus()
	if e != nil || len(st.Peers) != 1 {
		return false
	}
	p := st.Peers[0]
	return p.Online && p.LastOK != "" && p.MemberID == peer.member && p.Node == peer.legacy.NodeID
}
func requireLink(t *testing.T, a, b *s50Replica) {
	t.Helper()
	end := time.Now().Add(55 * time.Second)
	for !linked(a, b) || !linked(b, a) {
		s50Require(t, time.Now().Before(end), "members did not reconnect")
		time.Sleep(80 * time.Millisecond)
	}
	t.Log("both current processes report successful sync with original members")
}

func s50Merged(t *testing.T, a, b *s50Replica, id string, n int) {
	t.Helper()
	deadline := time.Now().Add(55 * time.Second)
	for {
		x, ex := a.client.GetOrigins("", "")
		y, ey := b.client.GetOrigins("", "")
		if ex == nil && ey == nil && len(x.Entries) == 2*n && reflect.DeepEqual(x, y) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("operation histories did not converge")
		}
		time.Sleep(80 * time.Millisecond)
	}
	for _, r := range []*s50Replica{a, b} {
		g, err := r.client.GetGroup()
		s50Require(t, err == nil && g.ID == id && g.State == group.Active && g.Version == 2 && len(g.Members) == 2 && !g.AckPending, "wrong roster")
		for _, peer := range []*s50Replica{a, b} {
			role := "member"
			if peer == a {
				role = group.Admin
			}
			found := false
			for _, m := range g.Members {
				if m.Node != peer.legacy.NodeID {
					continue
				}
				s50Require(t, !found && m.ID != "" && m.Role == role && !m.Paused && !m.Unconfirmed && !m.SuccessionPending, "invalid membership")
				if peer.member == "" {
					peer.member = m.ID
				}
				s50Require(t, peer.member == m.ID && (peer != r || g.MemberID == m.ID && g.Role == role), "member changed")
				found = true
			}
			s50Require(t, found, "missing original member")
		}
		s50Require(t, a.member != b.member, "duplicate member")
		snap, err := r.client.Snapshot()
		s50Require(t, err == nil && len(snap.Todos) == 4+2*(n-7) && len(snap.Lists) == 2, "visible merged history")
		d, err := r.client.Deleted("")
		s50Require(t, err == nil && len(d.Entries) == 2, "deletions lost")
		for _, src := range []*s50Replica{a, b} {
			keep, added, deleted := false, false, false
			restart := n == 7
			for _, v := range snap.Todos {
				if v.Str("list_id") != "list-"+src.side {
					continue
				}
				if v.ID == "keep-"+src.side && v.Str("title") == "unsynced-"+src.side && v.Bool("done") && v.Int("priority") == 1 && v.Str("notes") == "old\r\n" {
					keep = true
				}
				if v.Str("title") == "restart-"+src.side {
					restart = true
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
			s50Require(t, keep && added && deleted && restart, "merged fields or original assignment")
		}
	}
}

// Seed with the actual old Core and LocalMux, then use the two original
// CLIs for independent edits. Prevent even an unexpected daemon spawn
// from opening its required log while the transport-free writer runs.
func seedOld(t *testing.T, writer string, a, b *s50Replica) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	defer cancel()
	c := a.command(ctx, writer, a.port, b.port)
	c.Env = append(c.Env, "TSDO_S50_WRITER=disposable")
	in, e := c.StdinPipe()
	s50Require(t, e == nil && c.Start() == nil, "start history writer")
	defer func() {
		if c.ProcessState == nil {
			in.Close()
			_ = c.Process.Kill()
			_ = c.Wait()
		}
	}()
	for _, r := range []*s50Replica{a, b} {
		cl := apiclient.New("http://127.0.0.1:" + r.port)
		for {
			h, err := cl.GetHealth()
			if err == nil {
				state, err := core.ReadState(filepath.Join(r.dir, "state.json"))
				s50Require(t, err == nil && state.Format == 1 && h.OK && h.Version == "v0.1.4" && h.Node == state.NodeID && h.Net.Mode == "none" && h.Net.State == "disabled", "old source binding")
				r.legacy = state
				break
			}
			s50Require(t, ctx.Err() == nil, "old API unavailable")
			time.Sleep(60 * time.Millisecond)
		}
		guard := filepath.Join(r.dir, "logs")
		s50Require(t, os.WriteFile(guard, []byte("no legacy daemon"), 0600) == nil, "block legacy spawn")
		r.cli(t, "en", "", true, "edit", "keep-"+r.side, "--title", "unsynced-"+r.side)
		r.cli(t, "en", "", true, "done", "keep-"+r.side)
		r.cli(t, "en", "", true, "rm", "remove-"+r.side)
		listing := r.cli(t, "en", "", true, "ls", "--all")
		s50Require(t, strings.Contains(listing, "unsynced-"+r.side) && !strings.Contains(listing, "remove-"+r.side), "legacy edits")
		s50Require(t, os.Remove(guard) == nil, "release spawn guard")
	}
	s50Require(t, in.Close() == nil && c.Wait() == nil && ctx.Err() == nil, "writer shutdown")
	s50Require(t, a.legacy.NodeID != b.legacy.NodeID, "need distinct legacy nodes")
	for _, r := range []*s50Replica{a, b} {
		r.vacant(t)
		r.original = map[string][]byte{"state.json": s50Read(t, filepath.Join(r.dir, "state.json"))}
		for _, src := range []*s50Replica{a, b} {
			key := "ops/" + src.legacy.NodeID + ".jsonl"
			data := s50Read(t, filepath.Join(r.dir, key))
			want := 3
			if src == r {
				want = 6
			}
			s50Require(t, bytes.Count(data, []byte{'\n'}) == want && !bytes.Contains(data, []byte("local_receipt")), "old history setup")
			r.original[key] = data
		}
	}
	for _, src := range []*s50Replica{a, b} {
		key := "ops/" + src.legacy.NodeID + ".jsonl"
		s50Require(t, bytes.HasPrefix(a.original[key], b.original[key]) || bytes.HasPrefix(b.original[key], a.original[key]), "old common prefix")
	}
	t.Log("old full and lite CLI edit done rm verified 6/3 and 3/6 stopped")
}

func (r *s50Replica) update(t *testing.T, check bool, asset string, program []byte) {
	t.Helper()
	r.vacant(t)
	ctx, cancel := context.WithTimeout(t.Context(), 360*time.Second)
	defer cancel()
	args := r.flags("en", "update", "--version", s50Tag)
	if check {
		args = append(args, "--check")
	}
	c := r.command(ctx, r.exe, args...)
	c.Env = append(c.Env, "TSDO_UPDATE_REPO=Tao31415/tsdo")
	if r.side == "full" && !check {
		raw := os.Getenv("HTTPS_PROXY")
		proxy, e := url.Parse(raw)
		s50Require(t, e == nil && proxy.Scheme == "http" && proxy.User == nil && proxy.Port() != "" && (net.ParseIP(proxy.Hostname()).IsLoopback() || proxy.Hostname() == "localhost"), "local HTTPS route required")
		direct := "localhost,127.0.0.1,::1,api.github.com"
		c.Env = append(c.Env, "HTTPS_PROXY="+raw, "NO_PROXY="+direct)
	}
	before := identity(t, r.exe)
	saved := s50Read(t, r.exe)
	out, err := c.CombinedOutput()
	s50Require(t, c.ProcessState != nil && ctx.Err() == nil, "legacy update timeout or launch failure")
	code := c.ProcessState.ExitCode()
	if code != 0 {
		for _, m := range []string{"403", "404", "429", "502", "503", "timeout", "refused", "reset", "certificate", "no such host", "denied", "handshake", "no asset", "proxyconnect", "rate limit", "checksum mismatch", "being used", "sharing violation", "invalid argument", "not a valid", "EOF"} {
			if strings.Contains(string(out), m) {
				t.Log("old update diagnostic " + m)
			}
		}
	}
	after := identity(t, r.exe)
	current := s50Read(t, r.exe)
	if r.side == "lite" {
		missing := strings.TrimSuffix(asset, ".exe") + "-lite" + filepath.Ext(asset)
		s50Require(t, err != nil && code == 1 && bytes.Contains(out, []byte("release "+s50Tag+" has no asset "+strconv.Quote(missing))) && before == after && bytes.Equal(current, saved), "missing same-name lite not confirmed")
		t.Log("public lite exit 1 exact missing name original retained")
	} else if check {
		s50Require(t, err == nil && code == 0 && bytes.Contains(out, []byte(s50Tag)) && bytes.Contains(out, []byte(asset)) && bytes.Contains(out, []byte("update available")) && before == after && bytes.Equal(current, saved), "legacy full check")
		t.Log("public full check exit 0 no replacement")
	} else {
		s50Require(t, err == nil && code == 0 && before != after && bytes.Equal(current, program), "full executable not replaced by approved bytes")
		s50Require(t, bytes.Contains(out, []byte("checksum ok ("+candidate.Sum(program)[:16]+")")) && !bytes.Contains(out, []byte("warning:")) && bytes.Contains(out, []byte(s50Tag)), "updater did not confirm checksum")
		t.Log("public full exit 0 checksum ok in place file changed bytes match")
	}
	r.vacant(t)
}

func checkMergedDisk(t *testing.T, a, b *s50Replica, n int) {
	t.Helper()
	var merged map[string][]model.Op
	for _, r := range []*s50Replica{a, b} {
		r.checkOriginal(t, 2, true)
		c, e := core.Open(r.dir)
		s50Require(t, e == nil && c.Protection() == "" && c.NodeID() == r.legacy.NodeID, "reopen converted replica")
		history, e := c.History()
		s50Require(t, e == nil && len(history) == n-6 && history[0].Completed() == 1 && history[len(history)-1].Completed() == 1, "local receipt")
		got := c.Log.All()
		s50Require(t, len(got) == 2 && (merged == nil || reflect.DeepEqual(got, merged)), "operation content differs")
		merged = got
		for i, src := range []*s50Replica{a, b} {
			node := src.legacy.NodeID
			ops := got[node]
			s50Require(t, len(ops) == n && c.Vector()[node] == uint64(n), "sequence end")
			rows := bytes.Split(bytes.TrimSuffix(src.original["ops/"+node+".jsonl"], []byte{'\n'}), []byte{'\n'})
			for j, op := range ops {
				s50Require(t, op.Node == node && op.Seq == uint64(j+1) && op.ID == node+":"+strconv.Itoa(j+1), "origin continuity")
				if j < 6 {
					var old model.Op
					s50Require(t, json.Unmarshal(rows[j], &old) == nil && reflect.DeepEqual(old, op), "original operation changed")
					s50Require(t, op.Hostname == src.side && op.Account == src.side+"@example.invalid" && len(op.IPs) == 1 && op.IPs[0] == []string{"192.0.2.1", "192.0.2.2"}[i], "old origin fields")
				}
			}
			s50Require(t, ops[3].Kind == model.KindTodoUpdate && ops[4].Kind == model.KindTodoUpdate && ops[5].Kind == model.KindTodoDelete && ops[6].Kind == model.KindTodoCreate && ops[6].Account == "", "wrong operation boundary")
			data := s50Read(t, filepath.Join(r.dir, "ops", node+".jsonl"))
			receipts := 0
			if r == src {
				receipts = n - 6
			}
			s50Require(t, bytes.Count(data, []byte(`"local_receipt"`)) == receipts && bytes.Count(data, []byte{'\n'}) == n, "receipt leaked or duplicated")
		}
	}
}

// Keep the initial Windows doctor defect visible and separate from
// the actual installation, format upgrade and post-start diagnostics.
func (r *s50Replica) checkDoctor(t *testing.T) {
	t.Helper()
	lock := filepath.Join(r.dir, "server.lock")
	_, missing := os.Lstat(lock)
	s50Require(t, os.IsNotExist(missing), "unexpected initial lock")
	state := core.Inspect(r.dir)
	s50Require(t, state.Code() == 0 && state.Reason() == "upgradeRequired", "legacy inspection")
	_, idErr := persist.Identity(lock)
	_, checkErr := proc.InspectStopped(r.dir)
	win := runtime.GOOS == "windows"
	if win {
		s50Require(t, errors.Is(idErr, persist.ErrChanged) && checkErr != nil, "missing lock behavior changed")
	} else {
		s50Require(t, os.IsNotExist(idErr) && checkErr == nil, "absent lock should be accepted")
	}
	languages := []string{"en", "zh"}
	for i, lang := range languages {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		cmd := r.command(ctx, r.exe, r.flags(lang, "doctor")...)
		out, e := cmd.CombinedOutput()
		cancel()
		if win {
			s50Require(t, e != nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 1 && bytes.Contains(out, []byte([]string{"Inspection incomplete", "检查未完成"}[i])), "unexpected first doctor result")
			t.Log("DEFECT " + r.side + " " + lang + " first doctor exit 1 absent lock classified changed")
		} else {
			s50Require(t, e == nil && bytes.Contains(out, []byte("upgrade-format")) && bytes.Contains(out, []byte([]string{"log ok", "日志正常"}[i])), "legacy doctor")
		}
		r.checkOriginal(t, 1, false)
		_, e = os.Lstat(lock)
		s50Require(t, os.IsNotExist(e), "doctor created lock")
	}
	r.start(t)
	h, e := r.client.GetHealth()
	s50Require(t, e == nil && h.Net.State == "offline" && h.Protection == "upgradeRequired", "unexpected first start")
	for _, lang := range languages {
		out := r.cli(t, lang, "", true, "doctor")
		s50Require(t, strings.Contains(out, "upgrade-format"), "missing online legacy notice")
	}
	r.stop(t, false)
	_, e = proc.InspectStopped(r.dir)
	s50Require(t, e == nil && identity(t, lock) != "", "inspection after normal service stop")
	for i, lang := range languages {
		out := r.cli(t, lang, "", true, "doctor")
		s50Require(t, strings.Contains(out, "upgrade-format") && strings.Contains(out, []string{"log ok", "日志正常"}[i]), "missing stopped legacy notice")
		r.checkOriginal(t, 1, false)
	}
	t.Log(r.side + " read only online and stopped doctor both languages exit 0")
}

func TestS50Public(t *testing.T) {
	in := os.Getenv("TSDO_S50_INPUT")
	s50Require(t, filepath.IsAbs(in), "verified input directory missing")
	root, e := filepath.EvalSymlinks(t.TempDir())
	s50Require(t, e == nil, "test root")
	asset := candidate.AssetName()
	suffix := filepath.Ext(asset)
	read := func(name string) []byte { return s50Read(t, filepath.Join(in, name)) }
	pins := map[string][3]string{
		"tsdo-windows-x86_64.exe": {"702a5287115e9d4a979cf032ea9473d6929ec95acfd40941ad7c908eff1abed4", "bc89a871da98c8f0b0644a953d152273d6613ef03a929d58497ba8975362499f", "85352e3fa59c75c06642bd729f4c070fb9c55b68d7b7115d7ff2d30b0f7ac9ca"},
		"tsdo-linux-x86_64":       {"beade4de61856495ab4d7264efb23121c1f7880c54ec107d052f939952a30441", "a199177a33a5130e14e727f190951da44e6b2f4fa04b789596fce8ec613e1352", "fce7f69e34fc2eead2508f53eb4758bd6f7ecd5b1efba76cd41648de5912080f"},
	}
	manifest, program := read("checksums.txt"), read(asset)
	sums, e := candidate.Manifest(manifest)
	s50Require(t, e == nil && candidate.Sum(manifest) == "998acdf8666387119baf448f45e4de65453830e7a1ac8d3db68ef2cebf99063b" && candidate.Sum(program) == sums[asset] && sums[asset] == pins[asset][2], "original release digest")
	desc, e := candidate.Verify(program, s50Tag, asset)
	s50Require(t, e == nil && desc.Commit == "5361f5f13c271d06c059d1c3b10f1856b55196a0", "candidate commit")
	relay := testrelay.New(t)
	var pair []*s50Replica
	var checks []func()
	for i, side := range []string{"full", "lite"} {
		ln, e := net.Listen("tcp4", "127.0.0.1:0")
		s50Require(t, e == nil, "test port")
		port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
		s50Require(t, ln.Close() == nil, "release port")
		r := &s50Replica{root: root, side: side, dir: filepath.Join(root, side, "state"), port: port, relay: relay,
			exe: filepath.Join(root, side, "tsdo"+suffix), old: filepath.Join(in, side+suffix)}
		pair = append(pair, r)
		login := filepath.Join(r.dir, "tsnet")
		path := filepath.Join(login, "tailscaled.state")
		s50Require(t, os.MkdirAll(login, 0700) == nil && os.WriteFile(path, []byte("synthetic"), 0600) == nil, "synthetic login")
		dirID, loginID, markerID := identity(t, r.dir), identity(t, login), identity(t, path)
		original, err := os.Lstat(login)
		s50Require(t, err == nil && string(s50Read(t, path)) == "synthetic", "login control")
		release := guardLogin(t, path)
		checks = append(checks, func() {
			release()
			s50Require(t, dirID == identity(t, r.dir) && r.port == port && loginID == identity(t, login) && markerID == identity(t, path), "state directory port or canary replaced")
			fi, e := os.Lstat(login)
			s50Require(t, e == nil && fi.ModTime().Equal(original.ModTime()) && fi.Mode() == original.Mode(), "login directory modified")
			ls, e := os.ReadDir(login)
			s50Require(t, e == nil && len(ls) == 1 && ls[0].Name() == "tailscaled.state" && string(s50Read(t, path)) == "synthetic", "login files changed")
		})
		old := s50Read(t, r.old)
		s50Require(t, candidate.Sum(old) == pins[asset][i] && os.WriteFile(r.exe, old, 0700) == nil && identity(t, r.exe) != identity(t, r.old), "legacy pin or private copy")
		version := r.cli(t, "en", "", true, "version")
		s50Require(t, strings.Contains(version, "tsdo v0.1.4") && strings.Contains(version, "variant: "+side), "old executable variant")
	}
	a, b := pair[0], pair[1]
	s50Require(t, a.port != b.port, "port reuse")
	oldLite := b.exe
	liteID := identity(t, oldLite)
	t.Log("original full lite rc1 checksums descriptor and marker controls verified")
	seedOld(t, filepath.Join(in, "writer"+suffix), a, b)
	for _, step := range []struct {
		r     *s50Replica
		check bool
	}{{b, false}, {a, true}, {a, false}} {
		step.r.update(t, step.check, asset, program)
		for _, r := range pair {
			r.checkOriginal(t, 1, false)
		}
	}
	install := filepath.Join(root, "lite", "current")
	s50Require(t, os.Mkdir(install, 0700) == nil, "separate install location")
	b.exe = filepath.Join(install, "tsdo"+suffix)
	s50Require(t, os.WriteFile(b.exe, program, 0700) == nil, "install verified program")
	for _, other := range []string{oldLite, a.exe, filepath.Join(in, asset)} {
		s50Require(t, identity(t, other) != identity(t, b.exe), "aliased installation")
	}
	for _, r := range pair {
		s50Require(t, bytes.Equal(s50Read(t, r.exe), program) && strings.Contains(r.cli(t, "en", "", true, "version"), s50Tag), "installed program version")
		r.checkDoctor(t)
	}
	t.Log("lite installed separately versions and post-stop bilingual doctor verified")
	for _, r := range pair {
		r.convert(t)
		t.Log(r.side + " read only refused interrupted converted downgrade refused offline write")
	}
	for _, r := range pair {
		s50Require(t, r.server.Process.Kill() == nil, "forced exit")
		err := <-r.done
		r.server = nil
		var exit *exec.ExitError
		s50Require(t, errors.As(err, &exit) && !exit.Success(), "expected interrupted process")
		r.vacant(t)
		r.start(t)
		g, err := r.client.GetGroup()
		s50Require(t, err == nil && g.State == group.Independent && len(g.Members) == 0, "automatic enrollment")
		x, err := r.client.GetOrigins("", "")
		s50Require(t, err == nil && len(x.Entries) == 10, "unexpected pre-pair history")
		r.checkOriginal(t, 2, true)
	}
	t.Log("forced reopens still independent 10 operations per replica")
	id := s50Pair(t, a, b)
	for round := 0; round < 2; round++ {
		if round == 1 {
			for _, r := range pair {
				r.start(t)
			}
		}
		s50Merged(t, a, b, id, 7)
		requireLink(t, a, b)
		for _, r := range pair {
			r.stop(t, false)
		}
		checkMergedDisk(t, a, b, 7)
		t.Logf("round %d roster v2 two members two lists visible 4 deleted 2 sequences 7/7 one private receipt each", round+1)
	}
	// Prove both directions still work after stopping both processes.
	for _, r := range pair {
		r.start(t)
	}
	s50Merged(t, a, b, id, 7)
	requireLink(t, a, b)
	for _, r := range pair {
		r.cli(t, "en", "", true, "add", "restart-"+r.side, "--list", r.side)
	}
	s50Merged(t, a, b, id, 8)
	for _, r := range pair {
		r.stop(t, false)
	}
	checkMergedDisk(t, a, b, 8)
	t.Log("post-restart bidirectional writes verified 8/8 visible 6 deleted 2 receipts 2 each")
	ls, err := os.ReadDir(install)
	s50Require(t, err == nil && len(ls) == 1 && ls[0].Name() == filepath.Base(b.exe), "extra name in separate installation")
	s50Require(t, identity(t, oldLite) == liteID && bytes.Equal(s50Read(t, oldLite), s50Read(t, b.old)), "old lite lost")
	for _, r := range pair {
		s50Require(t, bytes.Equal(s50Read(t, r.exe), program), "installed bytes changed")
		r.vacant(t)
	}
	for _, check := range checks {
		check()
	}
	t.Log("original paths ports login markers and programs preserved services stopped")
}
