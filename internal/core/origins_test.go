package core

import (
	"testing"

	"tsdo/internal/model"
)

func TestOriginsPreservePerOperationSnapshotsAndCursor(t *testing.T) {
	c := newTestCore(t, t.TempDir())
	c.SetNodeInfo(model.NodeInfo{Hostname: "old-host", Account: "old@example.invalid", IPs: []string{"192.0.2.1:8421"}})
	first, err := c.Mutate(model.KindTodoCreate, "same", nil)
	if err != nil {
		t.Fatal(err)
	}
	c.SetNodeInfo(model.NodeInfo{Hostname: "new-host", VerifyIP: "fd7a::1", Candidates: []string{"203.0.113.9:42"}})
	second, err := c.Mutate(model.KindTodoUpdate, "same", map[string]any{"title": "new"})
	if err != nil {
		t.Fatal(err)
	}
	page, ok := c.Origins("same", "")
	if !ok || len(page.Entries) != 2 || page.Entries[0].ID != second.ID || page.Entries[0].Hostname != "new-host" ||
		page.Entries[0].VerifyIP != "fd7a::1" || page.Entries[0].Account != "" ||
		page.Entries[1].ID != first.ID || page.Entries[1].Hostname != "old-host" ||
		page.Entries[1].Account != "old@example.invalid" {
		t.Fatalf("per-operation origin snapshots changed: %+v", page)
	}
	older, ok := c.Origins("same", second.ID)
	if !ok || len(older.Entries) != 1 || older.Entries[0].ID != first.ID {
		t.Fatalf("cursor did not select older history: %+v", older)
	}
	if _, ok := c.Origins("other", second.ID); ok {
		t.Fatal("cursor from another target was accepted")
	}
}
