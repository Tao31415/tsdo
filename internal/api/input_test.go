package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"tsdo/internal/control"
	"tsdo/internal/model"
)

func TestInputSnapshotAndContext(t *testing.T) {
	c, srv := versionTestServer(t)
	base := srv.URL + "/local/test-instance"
	for _, path := range []string{"/snapshot", "/lists/l"} {
		for _, method := range []string{"GET", "HEAD"} {
			resp, _ := requestJSON(t, srv.Client(), method, srv.URL+path, nil, nil)
			if resp.StatusCode != 412 {
				t.Fatal("bare route exposed")
			}
		}
	}
	v := fixtureWrite(t, c, model.KindTodoCreate, "t", map[string]any{"title": "x", "list_id": "l"})
	fixtureWrite(t, c, model.KindListCreate, "l", map[string]any{"name": "x"})
	check := expectControlOnly(t, c, control.StateRejected)
	for _, method := range []string{"PATCH", "DELETE"} {
		body := map[string]any{"assignment": "missing", "entity_version": v}
		if method == "PATCH" {
			body["title"] = "changed"
		}
		resp, _ := requestJSON(t, srv.Client(), method, base+"/todos/t", body, nil)
		if resp.StatusCode != 409 {
			t.Fatalf("stale assignment %d", resp.StatusCode)
		}
		check()
	}
	fixtureWrite(t, c, model.KindListDelete, "l", nil)
	fixtureWrite(t, c, model.KindTodoUpdate, "pending", map[string]any{"title": "late"})
	resp, raw := requestJSON(t, srv.Client(), "GET", base+"/snapshot", nil, nil)
	var s struct {
		Lists, Todos []*model.Entity
		Replica      string
	}
	if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-store" || json.Unmarshal(raw, &s) != nil || len(s.Lists) != 0 || len(s.Todos) != 2 || s.Replica == "" {
		t.Fatal("bad snapshot")
	}
	for _, todo := range s.Todos {
		if todo.ID == "t" && (todo.Assignment != "deleted" || todo.EntityVersion != v) || todo.ID == "pending" && !todo.Incomplete {
			t.Fatal("assignment or incomplete projection")
		}
	}
	resp, raw = requestJSON(t, srv.Client(), "GET", base+"/lists/l", nil, nil)
	var detail struct{ List *model.Entity }
	if resp.StatusCode != 200 || json.Unmarshal(raw, &detail) != nil || detail.List == nil || !detail.List.Bool("deleted") {
		t.Fatal("deleted list missing")
	}
	if _, _, err := c.MutateIfVersion(model.KindTodoUpdate, "pending", map[string]any{"title": "overwrite"}, c.Store.GetTodo("pending").EntityVersion); err == nil {
		t.Fatal("edited incomplete item")
	}
	fixtureWrite(t, c, model.KindTodoCreate, "pending", map[string]any{"title": "arrived"})
	if c.Store.GetTodo("pending").Incomplete {
		t.Fatal("late create did not complete item")
	}
}

func TestInputBoundUndo(t *testing.T) {
	c, srv := versionTestServer(t)
	base := srv.URL + "/local/test-instance"
	fixtureWrite(t, c, model.KindListCreate, "l", map[string]any{"name": "x"})
	version := fixtureWrite(t, c, model.KindTodoCreate, "t", map[string]any{"title": "x", "list_id": "l"})
	key := strings.Repeat("1", 32)
	resp, raw := requestJSON(t, srv.Client(), "DELETE", base+"/todos/t", map[string]any{"entity_version": version}, map[string]string{submissionHeader: key})
	var result map[string]any
	if resp.StatusCode != 200 || json.Unmarshal(raw, &result) != nil || result["submission_id"] != key || result["replica"] == nil || result["undo"] == nil {
		t.Fatal("undo binding missing")
	}
	body := map[string]any{"entity_version": result["entity_version"], "list_version": result["list_version"], "delete_operation": result["delete_operation"]}
	good := map[string]string{submissionHeader: strings.Repeat("2", 32), "X-Tsdo-Delete-ID": key, "X-Tsdo-Undo": result["undo"].(string)}
	check := assertNoWrite(t, c)
	for _, field := range []string{submissionHeader, "X-Tsdo-Delete-ID", "X-Tsdo-Undo"} {
		old := good[field]
		good[field] = strings.Repeat("3", 32)
		if field == submissionHeader {
			good[field] = key
		}
		resp, _ = requestJSON(t, srv.Client(), "POST", base+"/todos/t/restore", body, good)
		if resp.StatusCode != http.StatusConflict {
			t.Fatal("wrong undo binding accepted")
		}
		good[field] = old
	}
	check()
	resp, _ = requestJSON(t, srv.Client(), "POST", base+"/todos/t/restore", body, good)
	if resp.StatusCode != 200 {
		t.Fatal("correct undo rejected")
	}
	fixtureWrite(t, c, model.KindTodoDelete, "t", nil)
	check = assertNoWrite(t, c)
	resp, _ = requestJSON(t, srv.Client(), "POST", base+"/todos/t/restore", body, good)
	if resp.StatusCode != 409 {
		t.Fatal("old undo accepted")
	}
	check()
}
