package api

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
	"tsdo/internal/control"

	"tsdo/internal/core"
	"tsdo/internal/model"
)

func randBytes() []byte { var b [16]byte; rand.Read(b[:]); return b[:] }

func versionTestServer(t *testing.T) (*core.Core, *httptest.Server) {
	t.Helper()
	c, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(c, nil, "test", nil).LocalMux("test-instance"))
	t.Cleanup(srv.Close)
	return c, srv
}

func requestJSON(t *testing.T, client *http.Client, method, url string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if req.Header.Get(submissionHeader) == "" && method != "GET" && method != "HEAD" && (strings.Contains(url, "/lists") || strings.Contains(url, "/todos")) {
		req.Header.Set(submissionHeader, fmt.Sprintf("%x", randBytes()))
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return resp, out
}

func TestEntityVersionGuardsExistingTodoMutation(t *testing.T) {
	c, srv := versionTestServer(t)
	base := srv.URL + "/local/test-instance"
	resp, data := requestJSON(t, srv.Client(), http.MethodPost, base+"/todos", map[string]any{"title": "before"}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", resp.StatusCode, data)
	}
	var created struct {
		Todo *model.Entity `json:"todo"`
	}
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.Todo == nil || created.Todo.EntityVersion == "" {
		t.Fatalf("create response missing entity version: %s", data)
	}
	beforeSeq := c.Log.LastSeq(c.NodeID())
	resp, data = requestJSON(t, srv.Client(), http.MethodPatch, base+"/todos/"+created.Todo.ID,
		map[string]any{"title": "stale", "entity_version": "ev1-stale"}, nil)
	if resp.StatusCode != http.StatusConflict || strings.TrimSpace(string(data)) != "target_changed" {
		t.Fatalf("stale patch = %d %q", resp.StatusCode, data)
	}
	if c.Log.LastSeq(c.NodeID()) != beforeSeq || c.Store.GetTodo(created.Todo.ID).Str("title") != "before" {
		t.Fatal("stale patch changed business state")
	}
	resp, data = requestJSON(t, srv.Client(), http.MethodPatch, base+"/todos/"+created.Todo.ID,
		map[string]any{"title": "after", "entity_version": created.Todo.EntityVersion}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("correct patch = %d, body = %s", resp.StatusCode, data)
	}
	var updated struct {
		Todo *model.Entity `json:"todo"`
	}
	if err := json.Unmarshal(data, &updated); err != nil || updated.Todo == nil || updated.Todo.EntityVersion == created.Todo.EntityVersion || updated.Todo.Str("title") != "after" {
		t.Fatalf("updated response = %s, err=%v", data, err)
	}
}

func TestExistingWritesRequireVersionAndRestoreChecksTombstone(t *testing.T) {
	c, srv := versionTestServer(t)
	base := srv.URL + "/local/test-instance"
	resp, data := requestJSON(t, srv.Client(), http.MethodPost, base+"/todos", map[string]any{"title": "before"}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", resp.StatusCode, data)
	}
	var created struct {
		Todo *model.Entity `json:"todo"`
	}
	if err := json.Unmarshal(data, &created); err != nil || created.Todo == nil {
		t.Fatalf("create response = %s, err=%v", data, err)
	}
	before := c.Log.LastSeq(c.NodeID())
	resp, _ = requestJSON(t, srv.Client(), http.MethodPatch, base+"/todos/"+created.Todo.ID,
		map[string]any{"title": "missing"}, nil)
	if resp.StatusCode != http.StatusPreconditionRequired || c.Log.LastSeq(c.NodeID()) != before {
		t.Fatalf("missing version status=%d seq=%d/%d", resp.StatusCode, c.Log.LastSeq(c.NodeID()), before)
	}
	resp, data = requestJSON(t, srv.Client(), http.MethodDelete, base+"/todos/"+created.Todo.ID, nil,
		map[string]string{"If-Match": created.Todo.EntityVersion})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", resp.StatusCode, data)
	}
	deleted := c.Store.GetTodoAny(created.Todo.ID)
	if deleted == nil || deleted.EntityVersion == created.Todo.EntityVersion {
		t.Fatalf("missing changed tombstone: %+v", deleted)
	}
	before = c.Log.LastSeq(c.NodeID())
	resp, data = requestJSON(t, srv.Client(), http.MethodPost, base+"/todos/"+created.Todo.ID+"/restore",
		map[string]any{"entity_version": created.Todo.EntityVersion}, nil)
	if resp.StatusCode != http.StatusConflict || strings.TrimSpace(string(data)) != "target_changed" || c.Log.LastSeq(c.NodeID()) != before {
		t.Fatalf("stale restore status=%d body=%q seq=%d/%d", resp.StatusCode, data, c.Log.LastSeq(c.NodeID()), before)
	}
	resp, data = requestJSON(t, srv.Client(), http.MethodPost, base+"/todos/"+created.Todo.ID+"/restore",
		map[string]any{"entity_version": deleted.EntityVersion, "list_version": deleted.ListVersion, "delete_operation": fmt.Sprintf("%s:%d", c.NodeID(), before)}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restore status = %d, body = %s", resp.StatusCode, data)
	}
	if c.Store.GetTodo(created.Todo.ID) == nil {
		t.Fatal("restore did not make todo visible")
	}
}

func TestNoOpPatchDoesNotAppend(t *testing.T) {
	c, srv := versionTestServer(t)
	base := srv.URL + "/local/test-instance"
	resp, data := requestJSON(t, srv.Client(), http.MethodPost, base+"/todos", map[string]any{"title": "same"}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", resp.StatusCode, data)
	}
	var created struct {
		Todo *model.Entity `json:"todo"`
	}
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	seq := c.Log.LastSeq(c.NodeID())
	resp, data = requestJSON(t, srv.Client(), http.MethodPatch, base+"/todos/"+created.Todo.ID,
		map[string]any{"title": "same", "entity_version": created.Todo.EntityVersion}, nil)
	if resp.StatusCode != http.StatusOK || c.Log.LastSeq(c.NodeID()) != seq {
		t.Fatalf("no-op patch status=%d seq=%d/%d body=%s", resp.StatusCode, c.Log.LastSeq(c.NodeID()), seq, data)
	}
}

func TestNormalizeDueRejectsNonZeroFraction(t *testing.T) {
	for _, input := range []string{"2026-12-20T00:00:00.000000001Z", "2026-12-20T00:00:00.0000000001Z", "2026-12-20T00:00:00.1+00:00", "2026-12-20T00:00:00,000Z"} {
		if got, ok := normalizeDue(input); ok || got != "" {
			t.Fatalf("normalizeDue(%q) = %q, %v, want rejection", input, got, ok)
		}
	}
	for _, input := range []string{"2026-12-20T00:00:00.000Z", "2026-12-20T00:00:00.000000000Z", "2026-12-20T00:00:00Z"} {
		if _, ok := normalizeDue(input); !ok {
			t.Fatalf("normalizeDue(%q) rejected zero fraction", input)
		}
	}
}

func TestLocalJSONRejectsInvalidUTF8AndTwoMiBPayloads(t *testing.T) {
	_, srv := versionTestServer(t)
	base := srv.URL + "/local/test-instance/todos"
	invalid := []byte(`{"title":"`)
	invalid = append(invalid, 0xff, '"', '}')
	resp, data := requestRaw(t, srv.Client(), http.MethodPost, base, invalid, "application/json")
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(data), "invalid") {
		t.Fatalf("invalid UTF-8 = %d %q", resp.StatusCode, data)
	}
	large := append([]byte(`{"title":"`), bytes.Repeat([]byte("x"), 2<<20)...)
	large = append(large, []byte(`"}`)...)
	resp, data = requestRaw(t, srv.Client(), http.MethodPost, base, large, "application/json")
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(data), "oversized") {
		t.Fatalf("oversized request = %d %q", resp.StatusCode, data)
	}
}

func TestLocalJSONBusinessAndCompleteLimits(t *testing.T) {
	newServer := func(t *testing.T) (*core.Core, *httptest.Server, string) {
		t.Helper()
		c, srv := versionTestServer(t)
		return c, srv, srv.URL + "/local/test-instance/todos"
	}
	t.Run("one MiB exact accepted", func(t *testing.T) {
		c, srv, url := newServer(t)
		defer srv.Close()
		const overhead = len(`{"title":""}`)
		body := []byte(`{"title":"` + strings.Repeat("x", (1<<20)-overhead) + `"}`)
		resp, data := requestRaw(t, srv.Client(), http.MethodPost, url, body, "application/json")
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("exact 1 MiB status=%d body=%s", resp.StatusCode, data)
		}
		if lists, todos := c.Store.Counts(); lists != 1 || todos != 1 {
			t.Fatalf("accepted request counts=%d/%d", lists, todos)
		}
	})
	t.Run("one MiB plus one rejected before Inbox", func(t *testing.T) {
		c, srv, url := newServer(t)
		defer srv.Close()
		const overhead = len(`{"title":""}`)
		body := []byte(`{"title":"` + strings.Repeat("x", (1<<20)-overhead+1) + `"}`)
		resp, data := requestRaw(t, srv.Client(), http.MethodPost, url, body, "application/json")
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(data), "1 MiB") {
			t.Fatalf("oversized business status=%d body=%s", resp.StatusCode, data)
		}
		if lists, todos := c.Store.Counts(); lists != 0 || todos != 0 {
			t.Fatalf("rejected request changed counts=%d/%d", lists, todos)
		}
	})
	t.Run("complete request limit", func(t *testing.T) {
		c, srv, url := newServer(t)
		defer srv.Close()
		body := append([]byte(`{"title":"ok"}`), bytes.Repeat([]byte(" "), maxCompleteRequest+1)...)
		resp, _ := requestRaw(t, srv.Client(), http.MethodPost, url, body, "application/json")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("oversized complete status=%d", resp.StatusCode)
		}
		if lists, todos := c.Store.Counts(); lists != 0 || todos != 0 {
			t.Fatalf("complete-limit request changed counts=%d/%d", lists, todos)
		}
	})
}

func TestLocalJSONWhitespaceAndUnicode(t *testing.T) {
	// Each input exercises the creation path with no pre-existing Inbox.
	for _, raw := range []string{
		"\r\n{\"title\":\"crlf\"}\r\n",
		"{\"title\":\"bom \uFEFF inside\"}\n",
		"{\"title\":\"line\u2028separator\"}",
	} {
		_, srv := versionTestServer(t)
		url := srv.URL + "/local/test-instance/todos"
		resp, data := requestRaw(t, srv.Client(), http.MethodPost, url, []byte(raw), "application/json")
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("unicode/whitespace status=%d body=%s raw=%q", resp.StatusCode, data, raw)
		}
	}
	_, srv := versionTestServer(t)
	url := srv.URL + "/local/test-instance/todos"
	invalid := append(append([]byte(`{"title":"nul`), 0), []byte(`"}`)...)
	resp, _ := requestRaw(t, srv.Client(), http.MethodPost, url, invalid, "application/json")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("raw NUL status=%d", resp.StatusCode)
	}
}

func requestRaw(t *testing.T, client *http.Client, method, url string, data []byte, contentType string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	if req.Header.Get(submissionHeader) == "" && method != "GET" && method != "HEAD" && (strings.Contains(url, "/lists") || strings.Contains(url, "/todos")) {
		req.Header.Set(submissionHeader, fmt.Sprintf("%x", randBytes()))
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return resp, out
}

func fixtureWrite(t *testing.T, c *core.Core, kind model.OpKind, id string, fields map[string]any) string {
	t.Helper()
	op, err := c.Mutate(kind, id, fields)
	if err != nil {
		t.Fatal(err)
	}
	version, err := c.EntityVersion(op.EntityKind(), id)
	if err != nil {
		t.Fatal(err)
	}
	return version
}

func assertNoWrite(t *testing.T, c *core.Core) func() { return expectControlOnly(t, c, "") }

// Assert that the sole new evidence is the expected durable decision.
// Invalid input must still leave both logs completely untouched.
func expectControlOnly(t *testing.T, c *core.Core, state string) func() {
	t.Helper()
	before := c.Log.All()
	view := c.Snapshot()
	previous, err := c.Control.Records()
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		now, err := c.Control.Records()
		if state != "" {
			if len(now) != len(previous)+1 {
				t.Fatal("expected exactly one new control result")
			}
			old := map[string]control.Record{}
			for _, r := range previous {
				old[r.ID] = r
			}
			for _, r := range now {
				if a, ok := old[r.ID]; ok {
					if !reflect.DeepEqual(a, r) {
						t.Fatal("prior decision changed")
					}
					delete(old, r.ID)
					continue
				}
				if r.State != state || r.Completed() != 0 || state == control.StateRejected && r.Version != 0 || state != control.StateRejected && r.Version != 1 {
					t.Fatal("unexpected decision")
				}
			}
			if len(old) != 0 {
				t.Fatal("prior decision lost")
			}
			previous = now
		}
		if err != nil || !reflect.DeepEqual(previous, now) || !reflect.DeepEqual(before, c.Log.All()) || !reflect.DeepEqual(view, c.Snapshot()) {
			t.Fatal("business history, projection or submission records changed")
		}
	}
}

func TestTargetChangedPrecedesMutation(t *testing.T) {
	for _, action := range []string{"edit", "complete", "priority", "delete", "restore", "rename list", "delete list", "move todo", "move destination", "add to list", "deleted todo", "deleted list", "deleted destination", "stale no-op", "restore after edit", "original list disappeared"} {
		t.Run(action, func(t *testing.T) {
			c, srv := versionTestServer(t)
			from := fixtureWrite(t, c, model.KindListCreate, "src", map[string]any{"name": "Source"})
			dest := fixtureWrite(t, c, model.KindListCreate, "dst", map[string]any{"name": "Target"})
			v := fixtureWrite(t, c, model.KindTodoCreate, "t", map[string]any{"title": "old", "list_id": "src"})
			method, path := "PATCH", "/todos/t"
			body := map[string]any{"entity_version": v}
			switch action {
			case "edit", "complete", "priority", "delete", "move todo", "stale no-op":
				fixtureWrite(t, c, model.KindTodoUpdate, "t", map[string]any{"title": "changed"})
				switch action {
				case "edit":
					body["title"] = "requested"
				case "complete":
					body["done"] = true
				case "priority":
					body["priority"] = 0
				case "delete":
					method = "DELETE"
				case "move todo":
					body["list_id"], body["list_version"], body["assignment"] = "dst", dest, "active"
				case "stale no-op":
					body["title"] = "changed"
				}
			case "restore", "restore after edit":
				method, path = "POST", "/todos/t/restore"
				del := fixtureWrite(t, c, model.KindTodoDelete, "t", nil)
				if action == "restore after edit" {
					body["entity_version"] = del
					fixtureWrite(t, c, model.KindTodoUpdate, "t", map[string]any{"notes": "late"})
				}
			case "rename list", "delete list", "deleted list":
				path, body["entity_version"] = "/lists/src", from
				if action == "deleted list" {
					fixtureWrite(t, c, model.KindListDelete, "src", nil)
				} else {
					fixtureWrite(t, c, model.KindListUpdate, "src", map[string]any{"order": 3})
				}
				if action == "delete list" {
					method = "DELETE"
				} else {
					body["name"] = "new"
				}
			case "move destination", "deleted destination", "add to list", "original list disappeared":
				if action == "original list disappeared" {
					fixtureWrite(t, c, model.KindListDelete, "src", nil)
				} else if action == "deleted destination" {
					fixtureWrite(t, c, model.KindListDelete, "dst", nil)
				} else {
					fixtureWrite(t, c, model.KindListUpdate, "dst", map[string]any{"name": "other"})
				}
				body["list_id"], body["list_version"] = "dst", dest
				if action == "add to list" {
					delete(body, "entity_version")
					method, path, body["title"] = "POST", "/todos", "added"
				} else {
					body["assignment"] = "active"
				}
			case "deleted todo":
				fixtureWrite(t, c, model.KindTodoDelete, "t", nil)
				body["title"] = "hidden"
			}
			check := expectControlOnly(t, c, control.StateRejected)
			resp, data := requestJSON(t, srv.Client(), method, srv.URL+"/local/test-instance"+path, body, nil)
			if resp.StatusCode != 409 || strings.TrimSpace(string(data)) != "target_changed" {
				t.Errorf("got HTTP %d, want 409 target_changed", resp.StatusCode)
			}
			check()
		})
	}
}

func TestIncompleteRestoreAndInvalidAssignment(t *testing.T) {
	for _, scenario := range []string{"missing create", "no title", "lost list", "duplicate delete clock", "not a deletion", "already visible", "wrong deletion"} {
		t.Run(scenario, func(t *testing.T) {
			c, srv := versionTestServer(t)
			fixtureWrite(t, c, model.KindListCreate, "l", map[string]any{"name": "list"})
			kind := model.KindTodoCreate
			if scenario == "missing create" {
				kind = model.KindTodoUpdate
			}
			fields := map[string]any{"title": "text", "list_id": "l"}
			if scenario == "no title" {
				delete(fields, "title")
			}
			v := fixtureWrite(t, c, kind, "t", fields)
			switch scenario {
			case "already visible":
			case "not a deletion":
				v = fixtureWrite(t, c, model.KindTodoUpdate, "t", map[string]any{"deleted": true})
			case "duplicate delete clock":
				op := model.Op{Node: "peer", Seq: 1, Target: "t", Kind: model.KindTodoDelete, HLC: model.HLC{Wall: time.Now().UnixMilli() + 10000}}
				next := op
				next.Seq++
				if c.ReceiveOps([]model.Op{op, next}).Applied != 2 {
					t.Fatal("fixture failed")
				}
				v = c.Store.GetTodoAny("t").EntityVersion
			default:
				v = fixtureWrite(t, c, model.KindTodoDelete, "t", nil)
			}
			if scenario == "lost list" {
				fixtureWrite(t, c, model.KindListDelete, "l", nil)
			}
			body := map[string]any{"entity_version": v}
			if scenario == "wrong deletion" {
				body["delete_operation"] = "different:1"
			}
			check := expectControlOnly(t, c, control.StateRejected)
			resp, _ := requestJSON(t, srv.Client(), "POST", srv.URL+"/local/test-instance/todos/t/restore", body, nil)
			if resp.StatusCode != 409 {
				t.Errorf("unexpected restore status %d", resp.StatusCode)
			}
			check()
		})
	}
}

func TestStrictBodyBeforeInbox(t *testing.T) {
	for name, raw := range map[string]string{
		"unknown": `{"title":"x","other":1}`, "duplicate": `{"title":"x","ti\u0074le":"y"}`,
		"case alias": `{"Title":"x"}`, "surrogate": `{"title":"\ud800"}`, "null list": `{"title":"x","list_id":null}`,
		"null priority": `{"title":"x","priority":null}`, "null notes": `{"title":"x","notes":null}`,
		"fractional priority": `{"title":"x","priority":2.1}`, "trailing": `{"title":"x"} {}`, "raw invalid": "{\"title\":\"\xff\"}",
		"bad due":          `{"title":"x","due":"2026-02-01T00:00:00.0000000001Z"}`,
		"orphan condition": `{"title":"x","entity_version":"unused"}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, srv := versionTestServer(t)
			check := assertNoWrite(t, c)
			resp, _ := requestRaw(t, srv.Client(), "POST", srv.URL+"/local/test-instance/todos", []byte(raw), "application/json")
			if resp.StatusCode != 400 {
				t.Errorf("bad request status %d", resp.StatusCode)
			}
			check()
		})
	}
}

func TestNormalizedBusinessBytes(t *testing.T) {
	for _, test := range []string{"escaped", "trimmed", "with version", "expanded due", "raw at limit", "raw over limit", "notes"} {
		t.Run(test, func(t *testing.T) {
			c, srv := versionTestServer(t)
			url := srv.URL + "/local/test-instance/todos"
			method, want := "POST", 201
			body := map[string]any{"title": "x"}
			const notes = "\uFEFF\r\nline\r\x00\n\u2028\u2029<>&\\u2028\n"
			switch test {
			case "escaped":
				body["notes"] = strings.Repeat("&\u2028", 100000)
			case "trimmed":
				body["title"] = strings.Repeat(" ", 1<<20) + "\uFEFFtitle\u0085"
			case "with version":
				v := fixtureWrite(t, c, model.KindTodoCreate, "t", map[string]any{"title": "before"})
				method, url, want = "PATCH", url+"/t", 200
				body["title"], body["entity_version"] = strings.Repeat("x", maxBusinessPayload-len(`{"title":""}`)), v
			case "expanded due":
				body["due"] = "2026-01-01"
				body["title"] = strings.Repeat("x", maxBusinessPayload-len(`{"title":"","due":"2026-01-01"}`))
				want = 400
			case "notes":
				body["notes"] = notes
			}
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(test, "raw ") {
				raw = append(raw, bytes.Repeat([]byte(" "), maxCompleteRequest-len(raw))...)
				if test == "raw over limit" {
					raw = append(raw, ' ')
					want = 400
				}
			}
			check := assertNoWrite(t, c)
			resp, _ := requestRaw(t, srv.Client(), method, url, raw, "application/json")
			if resp.StatusCode != want {
				t.Errorf("got HTTP %d, want %d", resp.StatusCode, want)
			}
			if want == 400 {
				check()
				return
			}
			if resp.StatusCode == want {
				got := c.Store.Todos("", true)[0]
				if test == "notes" && got.Str("notes") != notes || test == "trimmed" && got.Str("title") != "\uFEFFtitle" || test == "escaped" && got.Str("notes") != body["notes"] {
					t.Error("changed text")
				}
			}
		})
	}
}

func TestListConditionsAndNoOp(t *testing.T) {
	c, srv := versionTestServer(t)
	base := srv.URL + "/local/test-instance"
	ver := fixtureWrite(t, c, model.KindListCreate, "l", map[string]any{"name": "Inbox", "order": 0})
	v := fixtureWrite(t, c, model.KindTodoCreate, "t", map[string]any{"title": "hello", "priority": 2, "list_id": "l"})
	for _, tc := range []struct {
		name, method, path string
		body               map[string]any
		status             int
	}{
		{"default needs version", "POST", "/todos", map[string]any{"title": "text"}, 428},
		{"explicit needs version", "POST", "/todos", map[string]any{"title": "text", "list_id": "l"}, 428},
		{"new name exists", "POST", "/todos", map[string]any{"title": "text", "new_list": "inbox"}, 409},
		{"missing move target version", "PATCH", "/todos/t", map[string]any{"entity_version": v, "list_id": "l", "assignment": "active"}, 428},
		{"missing assignment", "PATCH", "/todos/t", map[string]any{"entity_version": v, "list_id": "l", "list_version": ver}, 428},
		{"same list", "PATCH", "/todos/t", map[string]any{"entity_version": v, "list_id": "l", "assignment": "active", "list_version": ver}, 200},
		{"empty means Inbox", "PATCH", "/todos/t", map[string]any{"entity_version": v, "list_id": "", "assignment": "active", "list_version": ver}, 200},
		{"same list name", "PATCH", "/lists/l", map[string]any{"entity_version": ver, "name": " Inbox ", "order": 0}, 200},
		{"null title", "PATCH", "/todos/t", map[string]any{"entity_version": v, "title": nil}, 400},
		{"numeric title", "PATCH", "/todos/t", map[string]any{"entity_version": v, "title": 3}, 400},
		{"string priority", "PATCH", "/todos/t", map[string]any{"entity_version": v, "priority": "2"}, 400},
		{"fractional priority", "PATCH", "/todos/t", map[string]any{"entity_version": v, "priority": 2.5}, 400},
		{"string done", "PATCH", "/todos/t", map[string]any{"entity_version": v, "done": "false"}, 400},
		{"invalid move", "PATCH", "/todos/t", map[string]any{"entity_version": v, "new_list": "Other", "assignment": "active", "due": "2099-02-30"}, 400},
		{"stale before create", "PATCH", "/todos/t", map[string]any{"entity_version": "older", "new_list": "Other", "assignment": "active"}, 409},
		{"unknown list field", "PATCH", "/lists/l", map[string]any{"entity_version": ver, "deleted": true, "name": "updated"}, 400},
		{"delete with patch", "DELETE", "/todos/t", map[string]any{"entity_version": v, "title": "text"}, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := expectControlOnly(t, c, map[int]string{409: control.StateRejected, 200: control.StateUnchanged}[tc.status])
			resp, _ := requestJSON(t, srv.Client(), tc.method, base+tc.path, tc.body, nil)
			if resp.StatusCode != tc.status {
				t.Errorf("HTTP %d, want %d", resp.StatusCode, tc.status)
			}
			check()
		})
	}
	other := fixtureWrite(t, c, model.KindListCreate, "other", map[string]any{"name": "inbox"})
	check := expectControlOnly(t, c, control.StateRejected)
	resp, _ := requestJSON(t, srv.Client(), "POST", base+"/todos", map[string]any{"title": "x", "list_version": ver}, nil)
	if resp.StatusCode != 409 {
		t.Fatal("ambiguous implicit selection")
	}
	check()
	resp, _ = requestJSON(t, srv.Client(), "POST", base+"/todos", map[string]any{"title": "x", "list_id": "l", "list_version": ver}, nil)
	if resp.StatusCode != 201 {
		t.Fatal("unrelated change blocked explicit target")
	}
	resp, _ = requestJSON(t, srv.Client(), "PATCH", base+"/todos/t", map[string]any{"entity_version": v, "list_id": "other", "assignment": "active", "list_version": other}, nil)
	if resp.StatusCode != 200 || c.Store.GetTodo("t").Str("list_id") != "other" {
		t.Fatal("valid move refused")
	}
}

func TestMutationResponseUsesCommittedSnapshot(t *testing.T) {
	c, srv := versionTestServer(t)
	v := fixtureWrite(t, c, model.KindTodoCreate, "t", map[string]any{"title": "a", "notes": "same"})
	var first *model.Entity
	c.OnLocalOp = func(op model.Op) {
		if op.Fields["title"] != "b" {
			return
		}
		first = c.Store.GetTodo("t")
		if _, ok := op.Fields["notes"]; ok {
			t.Error("same-value field received an unrelated clock")
		}
		fixtureWrite(t, c, model.KindTodoDelete, "t", nil)
	}
	resp, data := requestJSON(t, srv.Client(), "PATCH", srv.URL+"/local/test-instance/todos/t", map[string]any{"title": "b", "notes": "same", "entity_version": v}, nil)
	var reply struct{ Todo *model.Entity }
	if resp.StatusCode != 200 || json.Unmarshal(data, &reply) != nil || reply.Todo == nil || first == nil || reply.Todo.EntityVersion != first.EntityVersion || reply.Todo.Str("title") != "b" || c.Store.GetTodo("t") != nil {
		t.Fatal("later writer replaced the committed response")
	}
}

func TestDeletedDetailIsInstanceBound(t *testing.T) {
	c, srv := versionTestServer(t)
	base := srv.URL + "/local/test-instance"
	fixtureWrite(t, c, model.KindListCreate, "l", map[string]any{"name": "list"})
	v := fixtureWrite(t, c, model.KindTodoCreate, "todo-full", map[string]any{"title": "item", "list_id": "l"})
	resp, data := requestJSON(t, srv.Client(), "DELETE", base+"/todos/todo-full", map[string]any{"entity_version": v}, nil)
	var del struct {
		Version   string `json:"entity_version"`
		Operation string `json:"delete_operation"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(data, &del) != nil || del.Version == v || del.Version == "" || del.Operation == "" {
		t.Fatal("missing deletion binding")
	}
	for _, path := range []string{"/todos/todo-full", "/local/old/todos/todo-full"} {
		resp, _ = requestJSON(t, srv.Client(), "GET", srv.URL+path, nil, nil)
		if resp.StatusCode != 412 {
			t.Fatal("unpinned detail exposed")
		}
	}
	resp, data = requestJSON(t, srv.Client(), "GET", base+"/todos?include_deleted=1&include_done=1", nil, nil)
	if resp.StatusCode != 200 || bytes.Contains(data, []byte("todo-full")) {
		t.Fatal("ordinary list exposed tombstone")
	}
	resp, _ = requestJSON(t, srv.Client(), "GET", base+"/todos/todo", nil, nil)
	if resp.StatusCode != 404 {
		t.Fatal("short reference matched")
	}
	resp, data = requestJSON(t, srv.Client(), "GET", base+"/todos/todo-full", nil, nil)
	var got struct {
		Todo      *model.Entity
		Operation string `json:"delete_operation"`
	}
	if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-store" || json.Unmarshal(data, &got) != nil || got.Todo == nil || got.Todo.EntityVersion != del.Version || got.Operation != del.Operation {
		t.Fatal("missing exact detail")
	}
}

func TestConcurrentMutationHasOneWinner(t *testing.T) {
	c, srv := versionTestServer(t)
	v := fixtureWrite(t, c, model.KindTodoCreate, "t", map[string]any{"title": "before"})
	start := make(chan struct{})
	status := make(chan int, 8)
	for i := range cap(status) {
		go func() {
			data, _ := json.Marshal(map[string]any{"entity_version": v, "title": fmt.Sprintf("write %d", i)})
			req, _ := http.NewRequest("PATCH", srv.URL+"/local/test-instance/todos/t", bytes.NewReader(data))
			req.Header.Set(submissionHeader, testSubmissionID(i))
			<-start
			resp, err := srv.Client().Do(req)
			if err != nil {
				status <- 0
				return
			}
			resp.Body.Close()
			status <- resp.StatusCode
		}()
	}
	close(start)
	counts := map[int]int{}
	for range cap(status) {
		counts[<-status]++
	}
	if counts[200] != 1 || counts[409] != cap(status)-1 || c.Log.LastSeq(c.NodeID()) != 2 {
		t.Fatalf("unexpected write outcomes: %v", counts)
	}
}

func TestOldUndoCannotRestoreNewDeletion(t *testing.T) {
	c, srv := versionTestServer(t)
	url := srv.URL + "/local/test-instance/todos/t"
	fixtureWrite(t, c, model.KindListCreate, "l", map[string]any{"name": "one"})
	version := fixtureWrite(t, c, model.KindTodoCreate, "t", map[string]any{"title": "original", "list_id": "l"})
	remove := func(version string) map[string]any {
		t.Helper()
		resp, data := requestJSON(t, srv.Client(), "DELETE", url, map[string]any{"entity_version": version}, nil)
		var reply map[string]any
		if resp.StatusCode != 200 || json.Unmarshal(data, &reply) != nil {
			t.Fatal("delete failed")
		}
		return map[string]any{"entity_version": reply["entity_version"], "list_version": reply["list_version"], "delete_operation": reply["delete_operation"]}
	}
	first := remove(version)
	resp, _ := requestJSON(t, srv.Client(), "POST", url+"/restore", first, nil)
	if resp.StatusCode != 200 {
		t.Fatal("direct undo failed")
	}
	second := remove(c.Store.GetTodo("t").EntityVersion)
	check := expectControlOnly(t, c, control.StateRejected)
	for _, stale := range []map[string]any{first, {"entity_version": second["entity_version"], "delete_operation": first["delete_operation"]}} {
		resp, _ := requestJSON(t, srv.Client(), "POST", url+"/restore", stale, nil)
		if resp.StatusCode != 409 {
			t.Error("stale deletion reused")
		}
		check()
	}
	resp, _ = requestJSON(t, srv.Client(), "POST", url+"/restore", second, nil)
	if resp.StatusCode != 200 {
		t.Fatal("fresh undo failed")
	}
}

func TestConditionalHeaders(t *testing.T) {
	c, srv := versionTestServer(t)
	v := fixtureWrite(t, c, model.KindListCreate, "l", map[string]any{"name": "old"})
	endpoint := srv.URL + "/local/test-instance/lists/l"
	for _, value := range []string{"*", `"unterminated`, "other", v + ", " + v} {
		check := assertNoWrite(t, c)
		resp, _ := requestJSON(t, srv.Client(), "PATCH", endpoint, map[string]any{"name": "new", "entity_version": v}, map[string]string{"If-Match": value})
		if resp.StatusCode != 400 {
			t.Errorf("conflicting header returned %d", resp.StatusCode)
		}
		check()
	}
	resp, _ := requestJSON(t, srv.Client(), "PATCH", endpoint, map[string]any{"name": "new"}, map[string]string{"If-Match": `"` + v + `"`})
	if resp.StatusCode != 200 || c.Store.GetList("l").Str("name") != "new" {
		t.Fatal("valid quoted version rejected")
	}
}

func TestClockAdmissionBeforeListCreation(t *testing.T) {
	for _, reason := range []string{"clock_skew", "clock_exhausted"} {
		t.Run(reason, func(t *testing.T) {
			c, srv := versionTestServer(t)
			h := model.HLC{Wall: time.Now().Add(time.Minute).UnixMilli(), Counter: math.MaxUint32 - 1, Node: "peer"}
			if reason == "clock_skew" {
				h.Wall += 600000
			}
			c.Clock.Observe(h)
			check := expectControlOnly(t, c, control.StateNotExecuted)
			resp, data := requestJSON(t, srv.Client(), "POST", srv.URL+"/local/test-instance/todos", map[string]any{"title": "new"}, nil)
			if resp.StatusCode != 503 || !strings.HasPrefix(string(data), reason) {
				t.Fatal("missing clock refusal")
			}
			check()
			if reason == "clock_exhausted" {
				resp, _ = requestJSON(t, srv.Client(), "POST", srv.URL+"/local/test-instance/lists", map[string]any{"name": "new"}, nil)
				if resp.StatusCode != 201 || c.Log.LastSeq(c.NodeID()) != 1 {
					t.Fatal("last single operation was lost")
				}
			}
		})
	}
}
