//go:build s50 && arm64

package e2e_test

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tsdo/internal/api"
	"tsdo/internal/apiclient"
	"tsdo/internal/candidate"
	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/reminder"
	"tsdo/internal/testrelay"
)

const s50Notes = "\ufeffsample\r\nline\rfinal\n"

func s50Port(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	s50Require(t, err == nil, "reserve loopback port")
	defer ln.Close()
	return strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
}

func s50ClientReplica(t *testing.T) (*s50Replica, string) {
	t.Helper()
	return s50ReplicaWithHistory(t, 0)
}

func s50CandidateReplica(t *testing.T) *s50Replica {
	t.Helper()
	dist := os.Getenv("TSDO_TEST_CANDIDATE")
	s50Require(t, filepath.IsAbs(dist), "specify an isolated candidate")
	asset := candidate.AssetName()
	program := s50Read(t, filepath.Join(dist, asset))
	sums, err := candidate.Manifest(s50Read(t, filepath.Join(dist, candidate.Checksums)))
	s50Require(t, err == nil && candidate.Sum(program) == sums[asset], "candidate checksum")
	_, err = candidate.Verify(program, s50Tag, asset)
	s50Require(t, err == nil, "candidate metadata")
	root, err := filepath.EvalSymlinks(t.TempDir())
	s50Require(t, err == nil, "fixture directory")
	r := &s50Replica{root: root, side: "full", dir: filepath.Join(root, "full", "state"),
		exe: filepath.Join(root, "tsdo"), port: s50Port(t), relay: testrelay.New(t)}
	s50Require(t, os.MkdirAll(r.dir, 0700) == nil && os.WriteFile(r.exe, program, 0700) == nil, "isolated executable")
	return r
}

// Seed a real durable refusal without changing the host clock. Only the
// fixture observes a future time. The candidate reopens the original files.
func s50ReplicaWithHistory(t *testing.T, extra int) (*s50Replica, string) {
	t.Helper()
	r := s50CandidateReplica(t)
	s50Require(t, os.WriteFile(filepath.Join(r.root, "notes.txt"), []byte(s50Notes), 0600) == nil, "raw notes")
	c, err := core.Open(r.dir)
	s50Require(t, err == nil, "seed replica")
	r.legacy.NodeID = c.NodeID()
	h := httptest.NewServer(api.New(c, nil, "fixture", nil).LocalMux("seed"))
	defer h.Close()
	cl := apiclient.New(h.URL + "/local/seed")
	list, err := cl.CreateList("Inbox")
	s50Require(t, err == nil, "seed list")
	todo, err := cl.CreateTodo(list.ID, "removed", "", 2, "")
	s50Require(t, err == nil && cl.DeleteShown(todo) == nil, "seed deleted entry")
	for i := range extra {
		_, err := cl.CreateList("seed-" + strconv.Itoa(i))
		s50Require(t, err == nil, "seed history")
	}
	c.Clock.Observe(model.HLC{Wall: time.Now().Add(time.Hour).UnixMilli()})
	_, err = cl.CreateWithFields(map[string]any{"title": " \u0085resume-example ", "notes": s50Notes, "priority": 0,
		"due": "2090-01-01", "list_id": list.ID, "list_version": list.EntityVersion})
	s50Require(t, err != nil, "premature execution")
	history, err := cl.History("")
	s50Require(t, err == nil && len(history.Entries) == min(20, 4+extra), "seed progress")
	for _, row := range history.Entries {
		if row.State == control.StateNotExecuted && row.Version == 1 && row.Completed == 0 {
			return r, row.ID
		}
	}
	t.Fatal("missing durable refusal")
	return nil, ""
}

func (r *s50Replica) ledger() reminder.Store {
	return reminder.Store{Dir: filepath.Join(r.root, "client"), ReplicaDir: r.dir}
}

func (r *s50Replica) reminders(t *testing.T, count int) []reminder.Item {
	t.Helper()
	items, err := r.ledger().List()
	if err != nil || len(items) != count {
		t.Fatalf("CLI/TUI pending count %d want %d (read error=%t)", len(items), count, err != nil)
	}
	return items
}

// Let the genuine CLI reach its send boundary and then break the local
// connection. In one case the server has committed, in the other it never
// receives the POST. Do not substitute the client's ledger or identity.
func (r *s50Replica) loseReply(t *testing.T, lang string, deliver bool) reminder.Item {
	t.Helper()
	dst, err := url.Parse("http://127.0.0.1:" + r.port)
	s50Require(t, err == nil, "loopback origin")
	proxy := httputil.NewSingleHostReverseProxy(dst)
	var writes atomic.Int32
	var marked, committed atomic.Bool
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == "GET" {
			proxy.ServeHTTP(w, req)
			return
		}
		writes.Add(1)
		rows, e := r.ledger().List()
		if e == nil && len(rows) == 1 && rows[0].ID == req.Header.Get("X-Tsdo-Submission-ID") && rows[0].Action().Phase == control.StateMaybeSent {
			marked.Store(true)
		}
		if deliver {
			out := httptest.NewRecorder()
			proxy.ServeHTTP(out, req)
			committed.Store(out.Code == 201)
		}
		panic(http.ErrAbortHandler)
	}))
	defer h.Close()
	orig := r.port
	r.port = strconv.Itoa(h.Listener.Addr().(*net.TCPAddr).Port)
	out := r.cli(t, lang, "", false, "add", "reply-marker")
	r.port = orig
	item := r.reminders(t, 1)[0]
	s50Require(t, writes.Load() == 1 && marked.Load() && committed.Load() == deliver && strings.Contains(out, item.ID), "uncertain CLI write")
	raw := s50Read(t, filepath.Join(r.ledger().Dir, "pending.json"))
	s50Require(t, !bytes.Contains(raw, []byte("reply-marker")) && !bytes.Contains(raw, []byte(r.dir)), "client ledger contains payload")
	return item
}

// A prompt is a synchronization point between independent CLI processes.
func (r *s50Replica) holdPending(t *testing.T, lang, action string, x reminder.Item) pendingPrompt {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	cmd := r.sandbox(ctx, true, r.exe, "--lang", lang, "pending", action, x.Action().Local)
	in, err := cmd.StdinPipe()
	s50Require(t, err == nil, "prompt input")
	out, err := cmd.StdoutPipe()
	s50Require(t, err == nil && cmd.Start() == nil, "prompt process")
	t.Cleanup(func() {
		cancel()
		in.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	})
	prompt, err := bufio.NewReader(out).ReadString(']')
	s50Require(t, err == nil && strings.Contains(prompt, x.ID) && strings.HasSuffix(prompt, "[y/N]"), "missing pending prompt")
	return pendingPrompt{prompt, func() {
		t.Helper()
		_, err := in.Write([]byte("y\n"))
		s50Require(t, err == nil, "answer stale prompt")
		_ = in.Close()
		err = cmd.Wait()
		s50Require(t, ctx.Err() == nil && err != nil && cmd.ProcessState.ExitCode() > 0, "stale confirmation accepted")
	}}
}

type pendingPrompt struct {
	text        string
	expectStale func()
}

func (r *s50Replica) staleEnd(t *testing.T, lang string, x reminder.Item) {
	t.Helper()
	prompt := r.holdPending(t, lang, "end", x)
	r.cli(t, lang, "y\n", true, "pending", "forget", x.Action().Local)
	r.reminders(t, 0)
	prompt.expectStale()
	r.reminders(t, 0)
	page, err := r.client.History("")
	s50Require(t, err == nil && len(page.Entries) == 4, "stale confirmation wrote a control result")
}

func TestS50Shared(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			r, retry := s50ClientReplica(t)
			r.start(t, false)
			x := r.loseReply(t, lang, false)
			r.cli(t, lang, "", false, "submissions", "show", x.ID)
			r.reminders(t, 1)
			r.staleEnd(t, lang, x)
			x = r.loseReply(t, lang, false)
			r.driver(t, lang, "tty-shared", x.ID)
			r.reminders(t, 0)
			page, err := r.client.History("")
			s50Require(t, err == nil && len(page.Entries) == 4, "stale TUI end sent")
			x = r.loseReply(t, lang, true)
			r.stop(t, false)
			local := x.Action().Local
			r.cli(t, lang, "", true, "pending", "mute", local)
			s50Require(t, !strings.Contains(r.cli(t, lang, "", true, "pending"), x.ID) && strings.Contains(r.cli(t, lang, "", true, "pending", "--all"), x.ID), "offline mute")
			r.cli(t, lang, "", true, "pending", "unmute", local)
			prev := r.port
			r.port = s50Port(t)
			s50Require(t, prev != r.port, "same port")
			r.start(t, false)
			s50Require(t, strings.Contains(r.cli(t, lang, "", true, "submissions", "show", x.ID+"@"+x.Generation), "1/1"), "lost reply after port change")
			r.reminders(t, 0)
			r.driver(t, lang, "tty-retry", retry)
			r.verifyRetry(t, retry)
			r.stop(t, false)
		})
	}
}

// Each invocation runs a new browser process with the same private profile.
// A separate profile and a different loopback port must each start empty.
func (r *s50Replica) driver(t *testing.T, lang, phase, id string) {
	t.Helper()
	runtime, file := "node", "s50web.cjs"
	if strings.HasPrefix(phase, "tty-") {
		runtime, file = "python3", "s50tty.py"
	}
	path, err := filepath.Abs(filepath.Join("testdata", file))
	s50Require(t, err == nil, "driver location")
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	sandbox := r.sandbox(ctx, true, r.exe, "--lang", lang)
	args := []string{path, phase, lang, id}
	if runtime == "python3" {
		args = append(args, sandbox.Args...)
	}
	cmd := exec.CommandContext(ctx, runtime, args...)
	cmd.Dir = r.root
	cmd.Env = append(sandbox.Env, "TSDO_PLAYWRIGHT_CORE="+os.Getenv("TSDO_PLAYWRIGHT_CORE"),
		"PLAYWRIGHT_BROWSERS_PATH="+os.Getenv("PLAYWRIGHT_BROWSERS_PATH"))
	output, err := cmd.Output()
	if err != nil {
		// Driver diagnostics are limited to hard-coded step labels.
		step := strings.TrimSpace(string(output))
		if len(step) > 64 || strings.Trim(step, "abcdefghijklmnopqrstuvwxyz-0123456789") != "" {
			step = "driver"
		}
		t.Fatalf("%s: %s (timeout=%t)", phase, step, ctx.Err() != nil)
	}
}

func TestS50Browser(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			r, retry := s50ClientReplica(t)
			r.start(t, false)
			r.driver(t, lang, "race", retry)
			r.driver(t, lang, "unreachable", retry)
			r.driver(t, lang, "lost", retry)
			r.reminders(t, 0)
			page, err := r.client.History("")
			s50Require(t, err == nil && len(page.Entries) == 5, "browser send count")
			lost := page.Entries[0].ID
			out := r.cli(t, lang, "", true, "submissions", "show", lost)
			s50Require(t, strings.Contains(out, "1/1") && !strings.Contains(out, "lost-browser-reply"), "cross-client lookup")
			first, dir, node, base := r.port, r.dir, r.legacy.NodeID, r.client.Base
			r.stop(t, false)
			r.dir = filepath.Join(r.root, "lite", "state")
			s50Require(t, os.MkdirAll(r.dir, 0700) == nil, "second replica directory")
			c, err := core.Open(r.dir)
			s50Require(t, err == nil, "second replica")
			r.legacy.NodeID = c.NodeID()
			r.start(t, false)
			r.driver(t, lang, "foreign", lost)
			r.stop(t, false)
			r.dir, r.legacy.NodeID, r.port = dir, node, s50Port(t)
			s50Require(t, first != r.port, "new origin")
			r.start(t, false)
			r.driver(t, lang, "newport", lost)
			r.stop(t, false)
			r.port = first
			r.start(t, false)
			s50Require(t, base != r.client.Base, "instance not renewed")
			r.driver(t, lang, "independent", lost)
			r.driver(t, lang, "restart", lost)
			r.driver(t, lang, "unresolved", retry)
			r.reminders(t, 0)
			progress, err := r.client.Submission(retry)
			s50Require(t, err == nil && progress.Version == 1 && progress.CanRetry(), "unexpected server progress")
			r.driver(t, lang, "resume", retry)
			r.verifyRetry(t, retry)
			r.driver(t, lang, "reconcile", retry)
			r.stop(t, false)
			r.start(t, false)
			r.verifyRetry(t, retry)
			snap, err := r.client.Snapshot()
			s50Require(t, err == nil && len(snap.Todos) == 2, "unexpected browser effects after restart")
			r.stop(t, false)
		})
	}
}

func (r *s50Replica) verifyRetry(t *testing.T, id string) {
	t.Helper()
	x, err := r.client.Submission(id)
	s50Require(t, err == nil && x.Version == 2 && x.Complete() && x.Completed() == 1, "retry progress")
	z, ok := x.LastSuccess()
	s50Require(t, ok, "retry receipt")
	d, err := r.client.GetTodo(z.EntityID)
	s50Require(t, err == nil && d.Todo.Str("title") == "resume-example" && d.Todo.Str("notes") == s50Notes &&
		d.Todo.Int("priority") == 0 && d.Todo.Str("due") == "2090-01-01T00:00:00Z", "cross-client field preservation")
	r.reminders(t, 0)
}

// Deny one append in the actual candidate, then kill the isolated service
// with its intent outstanding. This is an OS error plus process termination,
// not a power loss or a claim that the kernel interrupted a particular fsync.
func TestS50Interrupted(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		for _, fault := range []string{"business", "control", "head"} {
			t.Run(lang+"/"+fault, func(t *testing.T) {
				r, _ := s50ClientReplica(t)
				business := filepath.Join(r.dir, "ops", r.legacy.NodeID+".jsonl")
				journal := filepath.Join(r.dir, "submissions.jsonl")
				pending := filepath.Join(r.dir, "submissions.pending")
				before, prior := s50Read(t, business), s50Read(t, journal)
				expected, lines := control.StateCompleted, 1
				denied := journal
				if fault == "business" {
					denied, expected, lines = business, control.StateNotFound, 0
				}
				r.start(t, false)
				initial, e := r.client.GetHealth()
				s50Require(t, e == nil && initial.Protection == "", "fault affected startup")
				original, err := os.Stat(denied)
				s50Require(t, err == nil && os.Geteuid() != 0 && os.Chmod(denied, 0400) == nil, "need an unprivileged test user")
				r.cli(t, lang, "", false, "add", "interrupted-example")
				item := r.reminders(t, 1)[0]
				intent := s50Read(t, pending)
				s50Require(t, bytes.Contains(intent, []byte(item.ID)) && !bytes.Contains(intent, []byte("interrupted-example")), "wrong intent")
				s50Require(t, bytes.Equal(prior, s50Read(t, journal)), "control advanced despite fault")
				data := s50Read(t, business)
				s50Require(t, bytes.HasPrefix(data, before) && bytes.Count(data[len(before):], []byte{'\n'}) == lines, "wrong business boundary")
				s50Require(t, r.server.Process.Kill() == nil && <-r.done != nil, "interrupt protected server")
				r.server, r.client = nil, nil
				s50Require(t, os.Chmod(denied, original.Mode().Perm()) == nil, "restore fixture permission")
				r.start(t, false)
				h, err := r.client.GetHealth()
				s50Require(t, err == nil && h.Protection == "control" && h.Net.State == "offline", "interrupted replica became writable")
				r.cli(t, lang, "", true, "deleted")
				r.cli(t, lang, "", false, "add", "blocked")
				if fault == "control" {
					r.driver(t, lang, "tty-protected", "")
					r.driver(t, lang, "protected", "")
				}
				r.stop(t, false)
				s50Require(t, bytes.Equal(data, s50Read(t, business)) && bytes.Equal(prior, s50Read(t, journal)) && bytes.Equal(intent, s50Read(t, pending)), "ordinary open changed evidence")
				review, err := core.ReviewRecovery(r.dir)
				s50Require(t, err == nil && review.ID == item.ID && review.Outcome == expected, "wrong recovery verdict")
				r.cli(t, lang, "y\n", false, "maintenance", "recover-submissions")
				r.cli(t, lang, "y\n", true, "maintenance", "enter")
				r.cli(t, lang, "n\n", false, "maintenance", "recover-submissions")
				s50Require(t, bytes.Equal(intent, s50Read(t, pending)), "repaired after decline")
				var appended []byte
				if fault == "head" {
					appended = r.interruptRecovery(t, lang, prior, intent)
				}
				r.cli(t, lang, "y\n", true, "maintenance", "recover-submissions")
				if fault == "head" {
					s50Require(t, bytes.Equal(appended, s50Read(t, journal)), "repeated control append")
					_, err := os.Lstat(pending)
					s50Require(t, os.IsNotExist(err) && !bytes.Equal(intent, s50Read(t, filepath.Join(r.dir, "submissions.head"))), "unfinished checkpoint")
				}
				r.cli(t, lang, "", true, "maintenance", "exit")
				s50Require(t, bytes.Equal(data, s50Read(t, business)), "maintenance replayed a write")
				after := s50Read(t, journal)
				s50Require(t, bytes.HasPrefix(after, prior) && bytes.Count(after[len(prior):], []byte{'\n'}) == 1, "expected one control result")
				r.start(t, false)
				p, err := r.client.Submission(item.ID)
				s50Require(t, err == nil && p.State == expected && p.Version == 1 && p.Digest == item.Digest && p.Generation == item.Generation, "recovered binding")
				r.cli(t, lang, "", true, "submissions", "show", item.ID)
				if fault == "business" {
					r.reminders(t, 1)
					r.cli(t, lang, "y\n", true, "submissions", "end", item.ID)
				}
				r.reminders(t, 0)
				s, err := r.client.Snapshot()
				s50Require(t, err == nil && len(s.Todos) == lines, "unexpected count after recovery")
				r.stop(t, false)
				s50Require(t, bytes.Equal(data, s50Read(t, business)), "unexpected replay")
			})
		}
	}
}

// After the business row is durable, recovery first appends the control
// result and then replaces the pending checkpoint. Deny only the latter
// to the recovery process. No reconstruction or editing of either log.
func (r *s50Replica) interruptRecovery(t *testing.T, lang string, prior, intent []byte) []byte {
	t.Helper()
	head := filepath.Join(r.dir, "submissions.head")
	rules := "(deny file-write* (literal " + strconv.Quote(head) + "))"
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := r.sandboxWithRules(ctx, true, rules, r.exe, "--lang", lang, "--state-dir", r.dir, "--local-port", r.port, "maintenance", "recover-submissions")
	cmd.Stdin = strings.NewReader("y\n")
	err := cmd.Run()
	s50Require(t, ctx.Err() == nil && err != nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() > 0, "checkpoint replacement not blocked")
	check := func() []byte {
		t.Helper()
		journal := s50Read(t, filepath.Join(r.dir, "submissions.jsonl"))
		s50Require(t, bytes.HasPrefix(journal, prior) && bytes.Count(journal[len(prior):], []byte{'\n'}) == 1, "missing appended control row")
		s50Require(t, bytes.Equal(intent, s50Read(t, head)) && bytes.Equal(intent, s50Read(t, filepath.Join(r.dir, "submissions.pending"))), "pending checkpoint changed")
		return journal
	}
	appended := check()
	r.cli(t, lang, "", false, "maintenance", "exit")
	r.cli(t, lang, "n\n", false, "maintenance", "recover-submissions")
	s50Require(t, bytes.Equal(appended, check()), "declined recovery modified evidence")
	return appended
}

func TestS50Limits(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			r, _ := s50ClientReplica(t)
			r.start(t, false)
			// All clients implicitly select the sole Inbox. Its version is a
			// condition, not part of the normalized business byte budget.
			const envelope = `{"notes":"","title":"size"}`
			notes := strings.Repeat("&", (1<<20)-len(envelope))
			for _, x := range []struct{ name, text string }{{"invalid.txt", "\xff"}, {"large.txt", notes + "&"}, {"exact.txt", notes}} {
				s50Require(t, os.WriteFile(filepath.Join(r.root, x.name), []byte(x.text), 0600) == nil, "size fixture")
			}
			r.driver(t, lang, "tty-limits", "")
			r.reminders(t, 0)
			out := r.cli(t, lang, "y\n", false, "add", "size", "--notes-file", "large.txt")
			s50Require(t, strings.Contains(out, "1 MiB"), "missing size warning")
			h, err := r.client.History("")
			s50Require(t, err == nil && len(h.Entries) == 5, "unexpected TUI or CLI progress")
			r.reminders(t, 0)
			r.cli(t, lang, "y\n", true, "add", "size", "--notes-file", "exact.txt")
			r.driver(t, lang, "limits", "")
			snap, err := r.client.Snapshot()
			s50Require(t, err == nil && len(snap.Todos) == 3, "size boundary count")
			for _, todo := range snap.Todos {
				s50Require(t, todo.Str("title") == "size" && todo.Str("notes") == notes, "changed boundary payload")
			}
			h, err = r.client.History("")
			s50Require(t, err == nil && len(h.Entries) == 7, "rejected input created control record")
			r.reminders(t, 0)
			for i := range 14 {
				_, err := r.client.CreateList("page" + strconv.Itoa(i))
				s50Require(t, err == nil, "history entry")
			}
			r.driver(t, lang, "paging", "")
			r.stop(t, false)
		})
	}
}

// Leave a local connection open without a request, as a client may do
// when it speculatively dials. A subsequent, fresh bound request places
// the server past the earlier accept before either kind of shutdown.
func TestS50LocalShutdown(t *testing.T) {
	for _, mode := range []string{"signal", "en", "zh"} {
		t.Run(mode, func(t *testing.T) {
			r, id := s50ClientReplica(t)
			r.start(t, false)
			conn, err := net.DialTimeout("tcp", "127.0.0.1:"+r.port, 2*time.Second)
			s50Require(t, err == nil, "open unused connection")
			defer conn.Close()
			probe := apiclient.New(r.client.Base)
			probe.HC.Transport = &http.Transport{DisableKeepAlives: true}
			h, err := probe.GetHealth()
			s50Require(t, err == nil && h.Node == r.legacy.NodeID, "fresh bound request")
			if mode != "signal" {
				r.cli(t, mode, "", true, "stop")
			}
			r.stop(t, mode != "signal")
			r.start(t, false)
			history, err := r.client.History("")
			s50Require(t, err == nil && len(history.Entries) == 4, "history after shutdown")
			for _, row := range history.Entries {
				if row.ID == id && row.State == control.StateNotExecuted && row.Version == 1 {
					r.stop(t, false)
					return
				}
			}
			t.Fatal("lost original submission after restart")
		})
	}
}

// Use only disposable children. A refusal must not stop even the selected
// service. The ordinary --yes flag cannot answer a loss question.
func TestS50Uninstall(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			r, _ := s50ClientReplica(t)
			r.start(t, false)
			x := r.loseReply(t, lang, false)
			r.cli(t, lang, "", true, "pending", "mute", x.Action().Local)
			out := r.cli(t, lang, "", false, "uninstall", "--yes")
			s50Require(t, strings.Contains(out, x.ID) && strings.Contains(out, "[y/N]"), "muted loss ignored")
			nested := filepath.Join(r.dir, "child")
			s50Require(t, os.Mkdir(nested, 0700) == nil, "nested replica")
			child, err := core.Open(nested)
			s50Require(t, err == nil, "child fixture")
			out = r.cli(t, lang, "y\n", false, "uninstall", "--yes")
			s50Require(t, strings.Contains(out, "--keep-data") && !strings.Contains(out, "[y/N]"), "unverified child was removable")
			h, err := r.client.GetHealth()
			s50Require(t, err == nil && h.Node == r.legacy.NodeID, "scope failure stopped server")
			r.cli(t, lang, "", true, "uninstall", "--yes", "--keep-data")
			r.stop(t, true)
			sibling := filepath.Join(r.root, "sibling")
			s50Require(t, os.Rename(nested, sibling) == nil, "sibling fixture")
			r.cli(t, lang, "y\n", true, "uninstall", "--yes")
			_, err = os.Stat(r.dir)
			s50Require(t, os.IsNotExist(err), "selected fixture still present")
			st, err := core.ReadState(filepath.Join(sibling, "state.json"))
			s50Require(t, err == nil && st.NodeID == child.NodeID(), "sibling changed")
			r.cli(t, lang, "y\n", true, "pending", "forget", x.Action().Local)
			r.reminders(t, 0)
			_, err = os.Stat(r.dir)
			s50Require(t, os.IsNotExist(err), "offline cleanup recreated deleted replica")
		})
	}
}
