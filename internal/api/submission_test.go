package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tsdo/internal/apiclient"
	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/reminder"
)

func testSubmissionID(i int) string { return fmt.Sprintf("%032x", i) }

func TestSubmissionOversizeBeforeAcceptance(t *testing.T) {
	c, h := versionTestServer(t)
	base := h.URL + "/local/test-instance/submissions"
	for _, path := range []string{"", "/" + testSubmissionID(1) + "/retry", "/" + testSubmissionID(1) + "/end"} {
		// Use a streamed request so a Content-Length check alone cannot pass.
		body := strings.NewReader("{}" + strings.Repeat(" ", maxCompleteRequest-1))
		res, err := h.Client().Post(base+path, "application/json", io.NopCloser(body))
		if err != nil {
			t.Fatal("request failed")
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 400 || !bytes.Contains(data, []byte("2 MiB")) {
			t.Errorf("missing complete request limit on POST /submissions%s (HTTP %d)", path, res.StatusCode)
		}
	}
	if rows, err := c.History(); err != nil || len(rows) != 0 || c.Log.LastSeq(c.NodeID()) != 0 {
		t.Fatal("oversized request wrote a result")
	}

	// A retry may fit the envelope but exceed the business limit. Its
	// refusal must preserve the original version and retry eligibility.
	c.Clock.Observe(model.HLC{Wall: time.Now().Add(time.Hour).UnixMilli()})
	id := testSubmissionID(2)
	resp, _ := requestJSON(t, h.Client(), "POST", h.URL+"/local/test-instance/lists", map[string]string{"name": "sample"}, map[string]string{submissionHeader: id})
	if resp.StatusCode != 503 {
		t.Fatal("expected clock refusal")
	}
	prior := submissionRead(t, h, id)
	retry := subAction(prior)
	retry["fields"] = map[string]string{"name": strings.Repeat("x", maxBusinessPayload)}
	resp, data := requestJSON(t, h.Client(), "POST", base+"/"+id+"/retry", retry, nil)
	if resp.StatusCode != 400 || !bytes.Contains(data, []byte("1 MiB")) || control.Fingerprint(prior) != control.Fingerprint(submissionRead(t, h, id)) {
		t.Fatal("retry size error changed the original result or omitted the limit")
	}
}

func submissionRead(t *testing.T, h *httptest.Server, id string) control.Record {
	t.Helper()
	resp, b := requestJSON(t, h.Client(), "GET", h.URL+"/local/test-instance/submissions/"+id, nil, nil)
	var r control.Record
	if resp.StatusCode != 200 || json.Unmarshal(b, &r) != nil || r.ID != id || resp.Header.Get("Cache-Control") != "no-store" || bytes.Contains(b, []byte("content-marker")) {
		t.Fatalf("unverified submission read, HTTP %d", resp.StatusCode)
	}
	return r
}
func reopenSubmissions(t *testing.T, c *core.Core) (*core.Core, *httptest.Server) {
	t.Helper()
	next, err := core.Open(filepath.Dir(c.Log.Dir()))
	if err != nil {
		t.Fatalf("cannot replay %T", err)
	}
	h := httptest.NewServer(New(next, nil, "test", nil).LocalMux("test-instance"))
	t.Cleanup(h.Close)
	return next, h
}
func TestSubmissionLostResponseAndConflict(t *testing.T) {
	c, h := versionTestServer(t)
	id := testSubmissionID(1)
	headers := map[string]string{submissionHeader: id}
	send := func(name string) int {
		resp, _ := requestJSON(t, h.Client(), "POST", h.URL+"/local/test-instance/lists", map[string]any{"name": name}, headers)
		return resp.StatusCode
	}
	if send("content-marker") != 201 {
		t.Fatal("initial create failed")
	}
	h.Close()
	c, h = reopenSubmissions(t, c)
	if send(" content-marker ") != 201 || c.Log.LastSeq(c.NodeID()) != 1 {
		t.Fatal("lost reply repeated the business operation")
	}
	if send("different") != 409 {
		t.Fatal("same ID with a different digest accepted")
	}
	r := submissionRead(t, h, id)
	if r.Version != 1 || len(r.Results) != 1 || r.Results[0].Operation == "" || r.PlanDigest == "" {
		t.Fatal("receipt or plan missing after restart")
	}
	for _, v := range []any{c.Log.All(), c.Snapshot()} {
		raw, _ := json.Marshal(v)
		if bytes.Contains(raw, []byte(id)) || bytes.Contains(raw, []byte(r.Digest)) {
			t.Fatal("local receipt leaked into replicated data")
		}
	}
}
func subAction(r control.Record) map[string]any {
	return map[string]any{"replica": r.Replica, "generation": r.Generation, "digest": r.Digest, "version": r.Version, "plan_digest": r.PlanDigest, "confirm": true}
}
func TestSubmissionTwoWindows(t *testing.T) {
	for _, order := range []string{"end first", "retry first", "concurrent"} {
		t.Run(order, func(t *testing.T) {
			c, h := versionTestServer(t)
			id := testSubmissionID(2)
			c.Clock.Observe(model.HLC{Wall: time.Now().Add(2 * time.Hour).UnixMilli()})
			fields := map[string]any{"name": "content-marker"}
			send := func() int {
				resp, _ := requestJSON(t, h.Client(), "POST", h.URL+"/local/test-instance/lists", fields, map[string]string{submissionHeader: id})
				return resp.StatusCode
			}
			if send() != 503 {
				t.Fatal("expected clock refusal")
			}
			r := submissionRead(t, h, id)
			if r.Version != 1 || r.State != control.StateNotExecuted || c.Log.LastSeq(c.NodeID()) != 0 {
				t.Fatal("clock refusal lost progress")
			}
			base := h.URL + "/local/test-instance/submissions/" + id
			end := subAction(r)
			retry := subAction(r)
			retry["fields"] = fields
			do := func(action string, body any) int {
				res, _ := requestJSON(t, h.Client(), "POST", base+"/"+action, body, nil)
				return res.StatusCode
			}
			other := subAction(r)
			other["generation"] = "other"
			if do("end", other) != 409 {
				t.Fatal("stale generation ended current request")
			}
			switch order {
			case "end first":
				if do("end", end) != 200 || do("retry", retry) != 409 {
					t.Fatal("end allowed retry")
				}
			case "retry first":
				if do("retry", retry) != 503 || do("retry", retry) != 409 || do("end", end) != 200 {
					t.Fatal("stale retry consumed a version or end lost priority")
				}
			case "concurrent":
				var wg sync.WaitGroup
				wg.Go(func() { do("retry", retry) })
				wg.Go(func() { do("end", end) })
				wg.Wait()
			}
			h.Close()
			c, h = reopenSubmissions(t, c)
			got := submissionRead(t, h, id)
			if got.State != control.StateEnded || got.Version < 2 || got.Version > 3 || order == "retry first" && got.Version != 3 || order == "end first" && got.Version != 2 {
				t.Fatal("invalid terminal version")
			}
			if send() != 409 || c.Log.LastSeq(c.NodeID()) != 0 {
				t.Fatal("late request executed after restart")
			}
		})
	}
}
func TestSubmissionPermanentRefusal(t *testing.T) {
	c, h := versionTestServer(t)
	id := testSubmissionID(3)
	fixtureWrite(t, c, model.KindListCreate, "occupied", map[string]any{"name": "occupied"})
	post := func() int {
		resp, _ := requestJSON(t, h.Client(), http.MethodPost, h.URL+"/local/test-instance/todos", map[string]any{"title": "content-marker", "new_list": "occupied"}, map[string]string{submissionHeader: id})
		return resp.StatusCode
	}
	if post() != 409 {
		t.Fatal("list conflict was accepted")
	}
	fixtureWrite(t, c, model.KindListDelete, "occupied", nil)
	if post() != 409 {
		t.Fatal("late request escaped permanent refusal")
	}
	r := submissionRead(t, h, id)
	if r.State != control.StateRejected || r.Version != 0 || !r.Plan.NoPlan || len(c.Store.Todos("", true)) != 0 {
		t.Fatal("invalid refusal")
	}
	for _, path := range []string{"/submissions/" + id, "/submissions/history", "/deleted/todos", "/submissions/context"} {
		for _, method := range []string{"GET", "HEAD"} {
			resp, _ := requestJSON(t, h.Client(), method, h.URL+path, nil, nil)
			if resp.StatusCode != 412 {
				t.Fatal("unbound route")
			}
		}
	}
	resp, raw := requestJSON(t, h.Client(), "POST", h.URL+"/local/test-instance/submissions/"+id+"/end", subAction(r), nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), control.StateRejected) {
		t.Fatal("end overwrote refusal")
	}
}

func TestSubmissionInterruption(t *testing.T) {
	for _, scenario := range []string{"resume", "end", "destination changed", "original list arrived", "moved before original arrived", "external restore", "one live executor"} {
		t.Run(scenario, func(t *testing.T) {
			c, h := versionTestServer(t)
			id := testSubmissionID(5)
			fixtureWrite(t, c, model.KindTodoCreate, "item", map[string]any{"title": "item", "list_id": "missing", "done": true})
			version := fixtureWrite(t, c, model.KindTodoDelete, "item", nil)
			_, del := c.TodoDetail("item")
			fields := map[string]any{"new_list": "content-marker", "assignment": "missing", "entity_version": version, "delete_operation": del}
			base := h.URL + "/local/test-instance"
			post := func() int {
				res, _ := requestJSON(t, h.Client(), "POST", base+"/todos/item/restore", fields, map[string]string{submissionHeader: id})
				return res.StatusCode
			}
			moved := scenario == "moved before original arrived" || scenario == "external restore"
			stopAt := model.KindListCreate
			if moved {
				stopAt = model.KindTodoUpdate
			}
			c.OnLocalOp = func(op model.Op) {
				if op.Kind != stopAt {
					return
				}
				p, err := c.Progress(id)
				if err != nil || !p.Running || p.Completed() == 0 || p.Complete() {
					t.Error("missing intermediate result")
					return
				}
				if scenario == "end" {
					res, _ := requestJSON(t, h.Client(), "POST", base+"/submissions/"+id+"/end", subAction(p.Record), nil)
					if res.StatusCode != 200 {
						t.Error("end could not interleave")
					}
				} else if scenario == "one live executor" {
					body := subAction(p.Record)
					body["fields"] = fields
					res, _ := requestJSON(t, h.Client(), "POST", base+"/submissions/"+id+"/retry", body, nil)
					if res.StatusCode != 409 || post() != 409 {
						t.Error("two executors admitted")
					}
				} else {
					c.Clock.Observe(model.HLC{Wall: time.Now().Add(time.Hour).UnixMilli()})
				}
			}
			result := post()
			if scenario == "one live executor" {
				if result != 200 || c.Log.LastSeq(c.NodeID()) != 5 {
					t.Fatal("interleaved continuation")
				}
				return
			}
			if scenario == "end" {
				if result != 409 || c.Log.LastSeq(c.NodeID()) != 3 || submissionRead(t, h, id).State != control.StateEnded {
					t.Fatal("end failed to stop remaining steps")
				}
				return
			}
			if result != 503 {
				t.Fatalf("interruption status %d", result)
			}
			h.Close()
			c, h = reopenSubmissions(t, c)
			base = h.URL + "/local/test-instance"
			r := submissionRead(t, h, id)
			if r.State != control.StateNotExecuted || r.Completed() != r.Results[len(r.Results)-1].Index-1 || r.Completed() == 0 || c.Store.GetTodo("item") != nil || post() != 503 {
				t.Fatal("partial result changed on restart")
			}
			dest := c.Store.Lists()[0].ID
			switch scenario {
			case "original list arrived", "moved before original arrived":
				fixtureWrite(t, c, model.KindListCreate, "missing", map[string]any{"name": "original"})
			case "destination changed":
				fixtureWrite(t, c, model.KindListUpdate, dest, map[string]any{"name": "other"})
			case "external restore":
				fixtureWrite(t, c, model.KindTodoRestore, "item", nil)
			}
			body := subAction(r)
			body["fields"] = fields
			retry := func() int {
				resp, _ := requestJSON(t, h.Client(), "POST", base+"/submissions/"+id+"/retry", body, nil)
				return resp.StatusCode
			}
			fields["new_list"] = "different"
			if retry() != 409 {
				t.Fatal("input mismatch was accepted")
			}
			fields["new_list"] = "content-marker"
			if scenario != "resume" && scenario != "moved before original arrived" {
				if retry() != 409 || submissionRead(t, h, id).Version != r.Version {
					t.Fatal("rebound authorization")
				}
				return
			}
			if got := retry(); got != 200 {
				t.Fatalf("retry failed %d", got)
			}
			e := c.Store.GetTodo("item")
			if e == nil || e.Str("list_id") != dest || !e.Bool("done") || retry() != 409 {
				t.Fatal("wrong destination or stale retry")
			}
			h.Close()
			c, h = reopenSubmissions(t, c)
			if got := submissionRead(t, h, id); !got.Complete() || got.Completed() != 3 || got.Version != 4 {
				t.Fatal("replay lost partial receipts")
			}
		})
	}
}

func TestSubmissionPagingAndEnvelope(t *testing.T) {
	c, h := versionTestServer(t)
	base := h.URL + "/local/test-instance"
	scope := c.Scope()
	for i := range 21 {
		id := testSubmissionID(i + 1)
		fields := map[string]any{"name": "content-marker"}
		digest, _ := control.RequestDigest(model.KindListCreate, "", "", fields)
		payload := map[string]any{"id": id, "kind": "list.create", "fields": fields, "replica": scope.Replica, "generation": scope.Generation, "digest": digest, "confirm": true}
		resp, _ := requestJSON(t, h.Client(), "POST", base+"/submissions", payload, nil)
		if resp.StatusCode != 201 || c.Log.LastSeq(c.NodeID()) != uint64(3*i+1) {
			t.Fatalf("single request did not execute: %d", resp.StatusCode)
		}
		fixtureWrite(t, c, model.KindTodoCreate, id, map[string]any{"title": "removed", "notes": "content-marker"})
		fixtureWrite(t, c, model.KindTodoDelete, id, nil)
	}
	for _, path := range []string{"/deleted/todos", "/submissions/history"} {
		read := func(q string, want int, count int) string {
			t.Helper()
			resp, data := requestJSON(t, h.Client(), "GET", base+path+q, nil, nil)
			var p control.Page[map[string]any]
			if resp.StatusCode != want || want == 200 && (json.Unmarshal(data, &p) != nil || len(p.Entries) != count || bytes.Contains(data, []byte("content-marker"))) {
				t.Fatalf("page status %d, count %d", resp.StatusCode, len(p.Entries))
			}
			return p.Next
		}
		next := read("", 200, 20)
		for _, query := range []string{"?cursor=", "?cursor=a&cursor=b", "?other=bad", "?cursor=" + next + "x"} {
			read(query, 400, 0)
		}
		fixtureWrite(t, c, model.KindTodoUpdate, testSubmissionID(1), map[string]any{"notes": "other"})
		if next == "" || read("?cursor="+next, 200, 1) != "" {
			t.Fatal("unrelated edit invalidated cursor")
		}
		if path == "/deleted/todos" {
			fixtureWrite(t, c, model.KindTodoUpdate, testSubmissionID(1), map[string]any{"title": "other"})
		} else {
			requestJSON(t, h.Client(), "POST", base+"/lists", map[string]any{"name": "new"}, map[string]string{submissionHeader: testSubmissionID(50)})
		}
		read("?cursor="+next, 409, 0)
	}
}

func TestSubmissionProofs(t *testing.T) {
	for _, fault := range []string{"lost journal", "lost business", "changed business", "missing receipt", "pending", "copied"} {
		t.Run(fault, func(t *testing.T) {
			c, h := versionTestServer(t)
			resp, _ := requestJSON(t, h.Client(), "POST", h.URL+"/local/test-instance/lists", map[string]any{"name": "content-marker"}, map[string]string{submissionHeader: testSubmissionID(1)})
			if resp.StatusCode != 201 {
				t.Fatal("setup")
			}
			h.Close()
			dir := filepath.Dir(c.Log.Dir())
			path := filepath.Join(c.Log.Dir(), c.NodeID()+".jsonl")
			data, err := os.ReadFile(path)
			if err != nil || !bytes.Contains(data, []byte("local_receipt")) {
				t.Fatal("receipt missing from business row")
			}
			if b, err := os.ReadFile(c.Control.Path()); err != nil || bytes.Contains(b, []byte("content-marker")) {
				t.Fatal("plaintext in journal")
			}
			switch fault {
			case "lost journal":
				if os.Remove(c.Control.Path()) != nil || os.Remove(filepath.Join(dir, "submissions.head")) != nil {
					t.Fatal("remove failed")
				}
			case "lost business":
				err = os.Remove(path)
			case "changed business":
				err = os.WriteFile(path, bytes.Replace(data, []byte("content-marker"), []byte("content-change"), 1), 0600)
			case "missing receipt":
				b, _, ok := bytes.Cut(data, []byte(`,"local_receipt":`))
				if !ok {
					t.Fatal("bad row")
				}
				err = os.WriteFile(path, append(b, '}', '\n'), 0600)
			case "pending":
				err = os.WriteFile(filepath.Join(dir, "submissions.pending"), []byte("{"), 0600)
			case "copied":
				dest := t.TempDir()
				err = os.CopyFS(dest, os.DirFS(dir))
				dir = dest
			}
			if err != nil {
				t.Fatal("failed to make isolated fixture")
			}
			if _, err = core.Open(dir); err == nil {
				t.Fatal("unverified replica became writable")
			}
		})
	}
}

func TestSubmissionCrossClientResume(t *testing.T) {
	c, h := versionTestServer(t)
	c.Clock.Observe(model.HLC{Wall: time.Now().Add(time.Hour).UnixMilli()})
	key := testSubmissionID(91)
	fields := map[string]any{"title": " \ufefftext ", "notes": "a\r\nb\n", "due": "2090-01-01", "priority": 0, "new_list": "content-marker"}
	resp, _ := requestJSON(t, h.Client(), "POST", h.URL+"/local/test-instance/todos", fields, map[string]string{submissionHeader: key})
	if resp.StatusCode != 503 {
		t.Fatal("clock response")
	}
	h.Close()
	c, h = reopenSubmissions(t, c)
	cl := apiclient.New(h.URL + "/local/test-instance")
	s := reminder.Store{Dir: filepath.Join(t.TempDir(), "client"), ReplicaDir: filepath.Dir(c.Log.Dir())}
	cl.Reminders = &s
	progress, err := cl.Submission(key)
	if err != nil || !progress.CanRetry() {
		t.Fatal("retry eligibility lost")
	}
	values := map[string]string{"title": "\ufefftext", "notes": "a\nb\n", "due": "2090-01-01T08:00:00+08:00", "priority": "0", "new_list": "content-marker"}
	if _, err = cl.Retry(progress, values); err == nil {
		t.Fatal("altered line endings accepted")
	}
	if _, err = os.Stat(s.Dir); !os.IsNotExist(err) {
		t.Fatal("wrote reminder before input verification")
	}
	values["notes"] = "a\r\nb\n"
	done, err := cl.Retry(progress, values)
	if err != nil || !done.Complete() || done.Version != 3 || done.Completed() != 2 {
		t.Fatalf("retry result %T, v%d", err, done.Version)
	}
	if xs, err := s.List(); err != nil || len(xs) != 0 {
		t.Fatal("terminal retry not cleared")
	}
	rows := c.Store.Todos("", true)
	if len(rows) != 1 || rows[0].Str("notes") != values["notes"] || rows[0].Str("title") != values["title"] || rows[0].Int("priority") != 0 {
		t.Fatal("retry changed payload")
	}
	h.Close()
	c, h = reopenSubmissions(t, c)
	if r := submissionRead(t, h, key); r.Version != 3 || !r.Complete() || c.Log.LastSeq(c.NodeID()) != 2 {
		t.Fatal("lost plan or receipts")
	}
}

func TestSubmissionNoAnonymousWrites(t *testing.T) {
	c, h := versionTestServer(t)
	check := assertNoWrite(t, c)
	resp, err := h.Client().Post(h.URL+"/local/test-instance/lists", "application/json", strings.NewReader(`{"name":"test"}`))
	if err != nil {
		t.Fatal("post failed")
	}
	resp.Body.Close()
	if resp.StatusCode != 428 {
		t.Fatal("anonymous write accepted")
	}
	check()
}

func TestSubmissionRefusalWithoutBusinessRows(t *testing.T) {
	for _, loss := range []string{"none", "head", "log", "both", "first", "changed first"} {
		t.Run(loss, func(t *testing.T) {
			c, h := versionTestServer(t)
			id := testSubmissionID(81)
			fields := map[string]any{"title": "item", "list_id": "absent", "list_version": "unavailable"}
			resp, _ := requestJSON(t, h.Client(), "POST", h.URL+"/local/test-instance/todos", fields, map[string]string{submissionHeader: id})
			if resp.StatusCode != 409 || len(c.Log.Vector()) != 0 {
				t.Fatalf("expected refusal without a business row, got HTTP %d", resp.StatusCode)
			}
			if r := submissionRead(t, h, id); r.State != control.StateRejected || r.Version != 0 {
				t.Fatal("missing durable refusal")
			}
			h.Close()
			dir := filepath.Dir(c.Log.Dir())
			remove := func(name string) {
				t.Helper()
				if os.Remove(filepath.Join(dir, name)) != nil {
					t.Fatal("missing fixture evidence")
				}
			}
			switch loss {
			case "none":
				next, server := reopenSubmissions(t, c)
				fixtureWrite(t, next, model.KindListCreate, "absent", map[string]any{"name": "arrived"})
				if submissionRead(t, server, id).State != control.StateRejected {
					t.Fatal("replay changed the decision")
				}
				return
			case "head":
				remove("submissions.head")
			case "log":
				remove("submissions.jsonl")
			case "both":
				remove("submissions.head")
				remove("submissions.jsonl")
			case "first":
				remove("submissions.first")
			case "changed first":
				if os.WriteFile(filepath.Join(dir, "submissions.first"), []byte("invalid"), 0600) != nil {
					t.Fatal("fixture write")
				}
			}
			if _, err := c.History(); err == nil {
				t.Error("live handle ignored lost evidence")
			}
			if _, err := control.Open(dir, false); err == nil {
				t.Error("read-only check treated lost refusal as empty")
			}
			if _, err := core.Open(dir); err == nil {
				t.Error("writable restart lost durable refusal")
			}
			if _, err := os.Stat(filepath.Join(dir, "submissions.head")); (loss == "head" || loss == "both") && !os.IsNotExist(err) {
				t.Error("silently recreated evidence")
			}
		})
	}
}

// Exercise the same projection as GET without accepting invalid journal
// timestamps or authorizing historical generations on the active replica.
func TestSubmissionHistoryProjection(t *testing.T) {
	c, _ := versionTestServer(t)
	a := New(c, nil, "test", nil)
	a.LocalMux("history-instance")
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	var records []core.Progress
	for i := 22; i >= 1; i-- {
		record := control.Record{ID: testSubmissionID(i), Generation: "b", State: control.StateNotExecuted, Version: 2, UpdatedAt: now}
		switch i {
		case 1, 2:
			record.UpdatedAt = time.Time{}
		case 3:
			record.UpdatedAt = now.Add(-time.Second)
			record.Results = []control.StepResult{{At: now.Add(time.Hour)}, {At: record.UpdatedAt}}
		case 22:
			record.Generation = "a"
		}
		records = append(records, core.Progress{Record: record})
	}
	read := func(cursor string, status int) control.Page[control.Summary] {
		t.Helper()
		u := "/submissions/history"
		if cursor != "" {
			u += "?cursor=" + cursor
		}
		out := httptest.NewRecorder()
		a.historyPage(out, httptest.NewRequest("GET", u, nil), records)
		var p control.Page[control.Summary]
		if out.Code != status || status == 200 && json.Unmarshal(out.Body.Bytes(), &p) != nil || status == 409 && strings.TrimSpace(out.Body.String()) != "submission_view_changed" {
			t.Fatalf("unexpected history response %d", out.Code)
		}
		return p
	}
	first := read("", 200)
	if len(first.Entries) != 20 || first.Next == "" || first.Entries[0].ID != testSubmissionID(22) || first.Entries[19].ID != testSubmissionID(3) {
		t.Fatal("generation or latest-result ordering")
	}
	for i := 1; i < 19; i++ {
		if first.Entries[i].ID != testSubmissionID(i+3) {
			t.Fatal("unstable full-ID tie break")
		}
	}
	last := read(first.Next, 200)
	if last.Next != "" || len(last.Entries) != 2 || last.Entries[0].ID != testSubmissionID(1) || last.Entries[1].ID != testSubmissionID(2) || !last.Entries[0].UpdatedAt.IsZero() {
		t.Fatal("unknown-time section lost")
	}
	records[0].Running = true
	read(first.Next, 409)
	records[0].Running = false
	records[1].Version++
	read(first.Next, 409)
	records[1].Version--
	records[1].Results = []control.StepResult{{Outcome: control.StateCompleted}}
	read(first.Next, 409)
}
