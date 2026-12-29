package group

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPauseDuringReceipt(t *testing.T) {
	a, b := New(t.TempDir(), "admin"), New(t.TempDir(), "member")
	if _, err := a.Create(); err != nil {
		t.Fatal(err)
	}
	inv, err := a.IssueInvitation("http://127.0.0.1:8420/local/instance")
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := b.PrepareJoin(inv.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release(attempt)
	result, err := a.RedeemInvitation(inv.Token, attempt.Request())
	if err != nil {
		t.Fatal(err)
	}
	g, err := b.CommitJoin(attempt, result)
	if err != nil {
		t.Fatal(err)
	}
	admin := g.Members[0].ID
	update := func(id string, paused bool) Status {
		t.Helper()
		v, err := b.SetPause(g.ID, g.Version, id, paused)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	update(admin, true)
	update("all", true)
	if v, err := b.FinishAck(attempt); err != nil || v.AckPending || !v.PausedAll || !v.Members[0].Paused {
		t.Fatal("receipt discarded pause", err)
	}
	if a.Status().SyncPaused() {
		t.Fatal("preference escaped the replica")
	}
	update(admin, false)
	reopened := New(b.dir, b.node)
	if v := reopened.Status(); !v.PausedAll || v.Members[0].Paused {
		t.Fatal("empty per-device list did not survive restart")
	}
	update("all", false)
	update(admin, true)
	if _, err := b.SetPause(g.ID, g.Version-1, "all", false); !errors.Is(err, ErrChanged) {
		t.Fatal("stale roster accepted")
	}
	recordPath := filepath.Join(b.dir, recordName)
	data, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	// Change a local preference without changing the signed membership.
	altered := bytes.Replace(data, []byte(`"pause":{`), []byte(`"pause":{"all":true,`), 1)
	if bytes.Equal(data, altered) || os.WriteFile(recordPath, altered, 0600) != nil {
		t.Fatal("could not alter test record")
	}
	if reopened.Status().State != Unavailable {
		t.Fatal("damaged setting silently ignored")
	}
}
