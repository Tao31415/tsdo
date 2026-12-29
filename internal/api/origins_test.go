package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"tsdo/internal/core"
	"tsdo/internal/model"
)

func TestOriginHistoryLocalOnly(t *testing.T) {
	c, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.SetNodeInfo(model.NodeInfo{Hostname: "before", Account: "test@example.invalid", IPs: []string{"192.0.2.1:1234"}})
	if _, err := c.Mutate(model.KindTodoCreate, "one", map[string]any{"title": "private title"}); err != nil {
		t.Fatal(err)
	}
	c.SetNodeInfo(model.NodeInfo{Hostname: "after", VerifyIP: "fd7a::1"})
	if _, err := c.Mutate(model.KindTodoCreate, "two", nil); err != nil {
		t.Fatal(err)
	}
	a := New(c, nil, "test", nil)
	local := a.LocalMux("test")
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/local/test/origins?target=one", 200},
		{"/local/test/origins?before=bad", 400},
		{"/local/test/origins?target=one&before=" + c.NodeID() + ":2", 400},
		{"/local/test/origins?target=one&target=two", 400},
		{"/local/test/origins?target=%zz", 400},
		{"/local/test/origins?typo=one", 400},
		{"/local/old/origins", 412},
		{"/origins", 412},
	} {
		res := httptest.NewRecorder()
		local.ServeHTTP(res, httptest.NewRequest("GET", tc.path, nil))
		if res.Code != tc.status {
			t.Errorf("%s returned %d, want %d", tc.path, res.Code, tc.status)
		} else if tc.status == http.StatusOK {
			var page struct {
				Entries []model.NodeInfo `json:"entries"`
			}
			raw := res.Body.Bytes()
			if json.Unmarshal(raw, &page) != nil || len(page.Entries) != 1 || page.Entries[0].Hostname != "before" ||
				page.Entries[0].Account != "test@example.invalid" || page.Entries[0].VerifyIP != "" ||
				bytes.Contains(raw, []byte("private title")) || bytes.Contains(raw, []byte("fields")) || res.Header().Get("Cache-Control") != "no-store" {
				t.Error("origin view must show only metadata at the selected change")
			}
		}
	}
}
