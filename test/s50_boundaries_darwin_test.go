//go:build s50 && arm64

package e2e_test

import (
	"bufio"
	"bytes"
	"context"
	jsonv2 "encoding/json/v2"
	"io"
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

	"tsdo/internal/apiclient"
	"tsdo/internal/control"
	"tsdo/internal/model"
	"tsdo/internal/reminder"
)

// Drive the unmodified candidate through the bound loopback API. Legal
// trailing whitespace changes wire size without changing the business digest.
func TestS50RequestLimits(t *testing.T) {
	r, retry := s50ClientReplica(t)
	r.start(t, false)
	scope, err := r.client.Scope()
	s50Require(t, err == nil, "submission context")
	business := filepath.Join(r.dir, "ops", r.legacy.NodeID+".jsonl")
	journal := filepath.Join(r.dir, "submissions.jsonl")
	send := func(path, typedID string, raw []byte, want int, limit string) http.Header {
		t.Helper()
		ops, prior := s50Read(t, business), s50Read(t, journal)
		req, e := http.NewRequestWithContext(t.Context(), "POST", r.client.Base+path, bytes.NewReader(raw))
		s50Require(t, e == nil, "create request")
		req.Header.Set("Content-Type", "application/json")
		if typedID != "" {
			req.Header.Set("X-Tsdo-Submission-ID", typedID)
		}
		res, e := r.client.HC.Do(req)
		s50Require(t, e == nil, "bound request")
		defer res.Body.Close()
		msg, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode != want {
			t.Fatalf("%d bytes: HTTP %d, want %d", len(raw), res.StatusCode, want)
		}
		if limit != "" {
			s50Require(t, bytes.Contains(msg, []byte(limit)) && res.Header.Get("X-Tsdo-Result") == "", "missing size refusal")
			s50Require(t, bytes.Equal(ops, s50Read(t, business)) && bytes.Equal(prior, s50Read(t, journal)), "oversize advanced history")
		}
		return res.Header
	}
	encode := func(body map[string]any) []byte {
		t.Helper()
		raw, e := jsonv2.Marshal(body)
		s50Require(t, e == nil && len(raw) < 2<<20, "size fixture")
		return raw
	}
	pair := func(path, typedID, id string, body map[string]any, status int, state string) {
		t.Helper()
		raw := encode(body)
		raw = append(raw, bytes.Repeat([]byte{' '}, (2<<20)+1-len(raw))...)
		send(path, typedID, raw, 400, "2 MiB")
		h := send(path, typedID, raw[:2<<20], status, "")
		s50Require(t, h.Get("X-Tsdo-Submission-ID") == id && h.Get("X-Tsdo-Result") == state, "wrong exact-size receipt")
	}

	id := reminder.NewID()
	pair("/lists", id, id, map[string]any{"name": "typed"}, 201, control.StateCompleted)
	fields := map[string]any{"name": "envelope"}
	digest, err := control.RequestDigest(model.KindListCreate, "", "", fields)
	s50Require(t, err == nil, "list digest")
	id = reminder.NewID()
	body := map[string]any{"id": id, "replica": scope.Replica, "generation": scope.Generation, "digest": digest,
		"kind": model.KindListCreate, "fields": fields, "confirm": true}
	pair("/submissions", "", id, body, 201, control.StateCompleted)

	id = reminder.NewID()
	body = map[string]any{"replica": scope.Replica, "generation": scope.Generation, "digest": digest, "version": "0", "confirm": true}
	pair("/submissions/"+id+"/end", "", id, body, 200, control.StateEnded)

	p, err := r.client.Submission(retry)
	s50Require(t, err == nil && p.CanRetry(), "original progress")
	fields, err = apiclient.ResumeFields(p.Record, map[string]string{"title": "resume-example", "notes": s50Notes, "priority": "0", "due": "2090-01-01"})
	s50Require(t, err == nil, "original input")
	body["digest"], body["plan_digest"], body["version"], body["fields"] = p.Digest, p.PlanDigest, p.Version, fields
	path := "/submissions/" + retry + "/retry"
	fields["notes"] = strings.Repeat("x", 1<<20)
	send(path, "", encode(body), 400, "1 MiB")
	fields["notes"] = s50Notes
	pair(path, "", retry, body, 200, control.StateCompleted)
	r.stop(t, false)
	r.start(t, false)
	r.verifyRetry(t, retry)
	page, err := r.client.History("")
	s50Require(t, err == nil && len(page.Entries) == 7, "unexpected submissions after reopen")
	snap, err := r.client.Snapshot()
	s50Require(t, err == nil && len(snap.Lists) == 3 && len(snap.Todos) == 1, "unexpected business changes")
	r.stop(t, false)
}

// The test sender is built separately. Add pipe barriers only outside the
// two durable transactions, leaving their bodies and the HTTP path intact.
// The competing CLI and the server run the unmodified verified candidate.
func s50PausedSender(t *testing.T) string {
	t.Helper()
	src, err := filepath.Abs("../internal/apiclient/submission.go")
	s50Require(t, err == nil, "client source")
	original := string(s50Read(t, src))
	const mark = "item, err = c.Reminders.Mark(item)"
	s50Require(t, strings.Count(original, mark) == 1, "unexpected mark call site")
	barrier := func(stage string) string {
		return `if err == nil {
			fmt.Println("` + stage + `")
			var proceed string
			if _, e := fmt.Scanln(&proceed); e != nil || proceed != "continue" {
				return item, subError("storage")
			}
		}`
	}
	source := strings.Replace(original, mark, barrier("prepared")+"\n"+mark+"\n"+barrier("marked"), 1)
	tmp := t.TempDir()
	replacement, overlay, program := filepath.Join(tmp, "submission.go"), filepath.Join(tmp, "overlay.json"), filepath.Join(tmp, "sender")
	meta, err := jsonv2.Marshal(map[string]any{"Replace": map[string]string{src: replacement}})
	s50Require(t, err == nil && os.WriteFile(replacement, []byte(source), 0600) == nil && os.WriteFile(overlay, meta, 0600) == nil, "sender overlay")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-overlay", overlay, "-o", program, "..")
	s50Require(t, cmd.Run() == nil, "build paused sender")
	return program
}

func TestS50Send(t *testing.T) {
	program := s50PausedSender(t)
	for _, lang := range []string{"en", "zh"} {
		for _, order := range []string{"clear-first", "mark-first", "kill-prepared", "kill-marked"} {
			t.Run(lang+"/"+order, func(t *testing.T) {
				r, _ := s50ClientReplica(t)
				r.start(t, false)
				dst, err := url.Parse("http://127.0.0.1:" + r.port)
				s50Require(t, err == nil, "sender destination")
				var writes atomic.Int32
				proxy := httputil.NewSingleHostReverseProxy(dst)
				h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					if req.Method != "GET" {
						writes.Add(1)
					}
					proxy.ServeHTTP(w, req)
				}))
				defer h.Close()
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				port := strconv.Itoa(h.Listener.Addr().(*net.TCPAddr).Port)
				cmd := r.sandbox(ctx, true, program, "--lang", lang, "--local-port", port, "add", "sender-marker")
				in, err := cmd.StdinPipe()
				s50Require(t, err == nil, "sender input")
				out, err := cmd.StdoutPipe()
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				s50Require(t, err == nil && cmd.Start() == nil, "start paused sender")
				defer func() {
					in.Close()
					if cmd.ProcessState == nil {
						cancel()
						_ = cmd.Wait()
					}
				}()
				reader := bufio.NewReader(out)
				wait := func(stage string) {
					t.Helper()
					line, e := reader.ReadString('\n')
					s50Require(t, e == nil && line == stage+"\n" && writes.Load() == 0, "sender barrier "+stage)
				}
				resume := func() {
					t.Helper()
					_, e := io.WriteString(in, "continue\n")
					s50Require(t, e == nil, "release sender")
				}
				prepared, marked, warning, changed := "Preparing to send", "Possibly sent", "Clearing does not cancel", "Binding or progress changed"
				if lang == "zh" {
					prepared, marked, warning, changed = "准备发送", "可能已发出", "清理不能取消", "绑定或进度已变化"
				}
				wait("prepared")
				item := r.reminders(t, 1)[0]
				local := item.Action().Local
				s50Require(t, item.Action().Phase == control.StatePrepared, "premature send mark")
				var prompt pendingPrompt
				if order == "clear-first" {
					msg := r.cli(t, lang, "y\n", true, "pending", "forget", local)
					s50Require(t, strings.Contains(msg, prepared), "missing preparation status")
					r.reminders(t, 0)
				} else if order == "mark-first" {
					prompt = r.holdPending(t, lang, "forget", item)
					s50Require(t, strings.Contains(prompt.text, prepared), "missing original status")
				}
				if order != "kill-prepared" {
					resume()
				}
				if order == "mark-first" || order == "kill-marked" {
					wait("marked")
					x := r.reminders(t, 1)[0]
					s50Require(t, x.Binding == item.Binding && x.Action().Local == local && x.Action().Phase == control.StateMaybeSent, "mark not durable")
				}
				if order == "mark-first" {
					prompt.expectStale()
					r.reminders(t, 1)
					msg := r.cli(t, lang, "y\n", true, "pending", "forget", local)
					s50Require(t, strings.Contains(msg, marked) && strings.Contains(msg, warning), "missing delivery risk")
					r.reminders(t, 0)
					resume()
				}
				killed := strings.HasPrefix(order, "kill-")
				if killed {
					s50Require(t, cmd.Process.Kill() == nil, "interrupt sender")
				}
				in.Close()
				_, _ = io.Copy(io.Discard, reader)
				err = cmd.Wait()
				s50Require(t, ctx.Err() == nil, "sender timeout")
				if killed {
					s50Require(t, err != nil && cmd.ProcessState.ExitCode() < 0, "sender not interrupted")
					r.stop(t, false)
					r.start(t, false)
					r.cli(t, lang, "", false, "submissions", "show", item.ID)
					state := prepared
					if order == "kill-marked" {
						state = marked
					}
					msg := r.cli(t, lang, "", true, "pending")
					s50Require(t, strings.Contains(msg, state) && strings.Contains(msg, local), "lost reminder after restart")
					r.reminders(t, 1)
				} else {
					r.reminders(t, 0)
					if order == "clear-first" {
						s50Require(t, err != nil && strings.Contains(stderr.String(), changed), "cleared sender did not stop")
					} else {
						s50Require(t, err == nil, "marked request did not arrive")
					}
				}
				want := 0
				if order == "mark-first" {
					want = 1
					p, e := r.client.Submission(item.ID)
					s50Require(t, e == nil && p.Complete() && p.Digest == item.Digest, "unrelated result")
				}
				page, e := r.client.History("")
				s50Require(t, e == nil && int(writes.Load()) == want && len(page.Entries) == 4+want, "wrong number of sends or results")
				r.stop(t, false)
			})
		}
	}
}

// Change the latest result in place. The number of submissions, order,
// last row on page one, and the entire business log must remain unchanged.
func TestS50Progress(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			r, id := s50ReplicaWithHistory(t, 17)
			r.start(t, false)
			first, err := r.client.History("")
			s50Require(t, err == nil && first.Next != "" && len(first.Entries) == 20 && first.Entries[0].ID == id && first.Entries[0].Version == 1, "original page")
			last, err := r.client.History(first.Next)
			s50Require(t, err == nil && len(last.Entries) == 1 && last.Next == "", "original last page")
			ops := filepath.Join(r.dir, "ops", r.legacy.NodeID+".jsonl")
			before := s50Read(t, ops)
			r.driver(t, lang, "progress", id)
			warning := "Refresh from page one"
			if lang == "zh" {
				warning = "从首页刷新"
			}
			msg := r.cli(t, lang, "", false, "submissions", "--cursor", first.Next)
			s50Require(t, strings.Contains(msg, warning), "old cursor still accepted")
			page, err := r.client.History("")
			s50Require(t, err == nil && len(page.Entries) == 20 && page.Next != "" && page.Next != first.Next, "missing fresh page")
			row := page.Entries[0]
			s50Require(t, row.ID == id && row.Generation == first.Entries[0].Generation && row.Version == 2 && row.State == control.StateEnded, "updated result")
			for i := 1; i < 20; i++ {
				s50Require(t, first.Entries[i] == page.Entries[i], "unrelated result moved")
			}
			tail, err := r.client.History(page.Next)
			s50Require(t, err == nil && len(tail.Entries) == 1 && tail.Entries[0] == last.Entries[0] && tail.Next == "", "changed last page")
			r.stop(t, false)
			s50Require(t, bytes.Equal(before, s50Read(t, ops)), "ending changed business history")
		})
	}
}

// Deliberately damage only the test checkpoint. The first-line witness
// survives. Later business rows attest to individual steps, not whole
// submissions. The refused last attempt has no business row at all.
func TestS50Retired(t *testing.T) {
	const extra = 258
	const count = extra + 4
	const pages = (count + 19) / 20
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			r, refused := s50ReplicaWithHistory(t, extra)
			r.start(t, false)
			old, err := r.client.Scope()
			s50Require(t, err == nil, "old scope")
			previous := map[string]control.Summary{}
			visit := func(check func(control.Summary), after bool) {
				t.Helper()
				next := ""
				for page := 1; ; page++ {
					rows, err := r.client.History(next)
					s50Require(t, err == nil && page <= pages && len(rows.Entries) == min(20, count-20*(page-1)), "page length or loop")
					if after {
						s50Require(t, len(rows.Gaps) == 1 && rows.Gaps[0].Generation == old.Generation && rows.Gaps[0].After == 1, "wrong retired gap")
					} else {
						s50Require(t, len(rows.Gaps) == 0, "premature gap")
					}
					for _, row := range rows.Entries {
						check(row)
					}
					if rows.Next == "" {
						s50Require(t, page == pages, "short history")
						break
					}
					next = rows.Next
				}
			}
			var id string
			visit(func(row control.Summary) {
				s50Require(t, row.Generation == old.Generation && !row.ReadOnly && previous[row.ID].ID == "", "duplicate before retirement")
				if row.ID == refused {
					s50Require(t, row.State == control.StateNotExecuted, "seed refusal")
				} else if id == "" {
					id = row.ID
				}
				previous[row.ID] = row
			}, false)
			r.stop(t, false)
			ops := filepath.Join(r.dir, "ops", r.legacy.NodeID+".jsonl")
			state, head, journal := filepath.Join(r.dir, "state.json"), filepath.Join(r.dir, "submissions.head"), filepath.Join(r.dir, "submissions.jsonl")
			original := s50Read(t, ops)
			identity := s50Read(t, state)
			prior := s50Read(t, journal)
			s50Require(t, bytes.Count(original, []byte{10}) == extra+3 && len(previous) == extra+4, "incomplete fixture")
			s50Require(t, os.WriteFile(head, []byte("{"), 0600) == nil, "damage isolated head")
			r.cli(t, lang, "y\n", true, "maintenance", "enter")
			r.cli(t, lang, "y\n", false, "maintenance", "recover-submissions")
			r.cli(t, lang, "n\n", false, "maintenance", "reset-submissions")
			_, err = os.Lstat(filepath.Join(r.dir, "generations.json"))
			s50Require(t, os.IsNotExist(err), "declined reset published")
			out := r.cli(t, lang, "y\n", true, "maintenance", "reset-submissions")
			s50Require(t, strings.Contains(out, old.Generation), "reset did not name old generation")
			r.cli(t, lang, "", true, "maintenance", "exit")
			r.start(t, false)
			current, err := r.client.Scope()
			s50Require(t, err == nil && current.Replica == old.Replica && current.Generation != old.Generation, "wrong generation")
			// The new generation may independently receive the same ID.
			store := r.ledger()
			r.client.Reminders = &store
			result, err := r.client.End(control.Record{ID: id, Replica: current.Replica, Generation: current.Generation, Digest: control.Sum([]byte("new-end"))})
			s50Require(t, err == nil && result.State == control.StateEnded, "new generation binding")
			r.stop(t, false)
			r.start(t, false)
			complete, unknown, ended := 0, 0, 0
			visit(func(row control.Summary) {
				if !row.ReadOnly {
					s50Require(t, row.Generation == current.Generation && row.State == control.StateEnded && row.ID == id, "wrong active result")
					ended++
					return
				}
				was, ok := previous[row.ID]
				s50Require(t, ok && row.Generation == old.Generation && row.Version == was.Version && row.Completed == 1 && row.Completed == was.Completed &&
					row.Total == was.Total && row.Kind == was.Kind && row.UpdatedAt.Equal(was.UpdatedAt), "missing or changed historical step")
				delete(previous, row.ID)
				switch row.State {
				case control.StateCompleted:
					complete++
				case control.StateUnknown:
					unknown++
				default:
					t.Fatal("invalid retired outcome")
				}
			}, true)
			s50Require(t, len(previous) == 1 && previous[refused].ID == refused && complete == 1 && unknown == extra+2 && ended == 1, "lost or invented history")
			key := id + "@" + old.Generation
			readonly, missing, choose := "Retired generation", "Overall result unknown", "ID@generation"
			if lang == "zh" {
				readonly, missing, choose = "永久只读", "整体结果未知", "ID@代次"
			}
			for _, action := range []string{"show", "retry", "end"} {
				out := r.cli(t, lang, "y\n", action == "show", "submissions", action, key)
				s50Require(t, strings.Contains(out, readonly) && strings.Contains(out, missing) && !strings.Contains(out, "[y/N]"), "retired result executable")
			}
			out = r.cli(t, lang, "", false, "submissions", "show", refused+"@"+old.Generation)
			s50Require(t, strings.Contains(out, missing), "missing result claimed absent")
			out = r.cli(t, lang, "", false, "submissions", "show", id)
			s50Require(t, strings.Contains(out, choose), "ambiguous generation chosen")
			r.driver(t, lang, "tty-retired", key)
			r.driver(t, lang, "retired", key)
			r.reminders(t, 0)
			r.stop(t, false)
			s50Require(t, bytes.Equal(original, s50Read(t, ops)) && bytes.Equal(identity, s50Read(t, state)) && bytes.Equal(prior, s50Read(t, journal)) && string(s50Read(t, head)) == "{", "rewritten originals")
		})
	}
}
