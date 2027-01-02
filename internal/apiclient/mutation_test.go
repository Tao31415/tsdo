package apiclient

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalBusinessEncodingAndBindings(t *testing.T) {
	var requests = make(chan []byte, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil || r.Method == "GET" {
			t.Error("attempted to reload the selected version")
		}
		requests <- b
		io.WriteString(w, `{"todo":{"id":"t","entity_version":"new"}}`)
	}))
	defer srv.Close()
	cl := New(srv.URL)
	const text = "\ufeff\r\n\x00<>&\u2028\u2029\\u2028\n"
	target := ListTarget{ID: "list", Version: "displayed"}
	if _, err := cl.CreateTodoIn(target, "item", text, 0, ""); err != nil {
		t.Fatal("encoding failed")
	}
	raw := <-requests
	if !bytes.Contains(raw, []byte("<>&\u2028\u2029")) || bytes.HasSuffix(raw, []byte("\n")) {
		t.Fatal("unnecessary escaping or trailing newline")
	}
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil || body["notes"] != text || body["list_id"] != "list" || body["list_version"] != "displayed" {
		t.Fatal("text or list version changed")
	}
	fields := map[string]any{"entity_version": "seen", "title": "new"}
	if _, err := cl.PatchTodo("t", fields); err != nil {
		t.Fatal("patch failed")
	}
	if !bytes.Equal(<-requests, []byte(`{"entity_version":"seen","title":"new"}`)) || fields["entity_version"] != "seen" {
		t.Fatal("patch target replaced")
	}
	if _, err := cl.CreateTodoIn(target, "\xff", "", 0, ""); err == nil || len(requests) != 0 {
		t.Fatal("invalid UTF-8 was sent")
	}
}
