//go:build s50 && arm64

package e2e_test

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/model"
)

// Only the old writer runs before conversion. Both live peers are original
// candidate bytes and must pair normally, with independent directories.
func TestS50LegacySync(t *testing.T) {
	old := os.Getenv("TSDO_S50_LEGACY")
	s50Require(t, filepath.IsAbs(old), "run test/testdata/s50.sh")
	a, b := s50CandidateReplica(t), s50CandidateReplica(t)
	b.relay = a.relay
	s50Require(t, a.port != b.port, "port reused")
	cmd := a.sandbox(t.Context(), false, filepath.Join(old, "driver"), "sync-blocked")
	cmd.Dir = filepath.Dir(a.dir)
	s50Require(t, cmd.Run() == nil, "old history writer")
	st, err := core.ReadState(filepath.Join(a.dir, "state.json"))
	s50Require(t, err == nil && st.Format == 1, "legacy state")
	a.legacy = st
	a.original = map[string][]byte{}
	for _, file := range []string{"state.json", "ops/blocked.jsonl", "ops/later.jsonl"} {
		a.original[file] = s50Read(t, filepath.Join(a.dir, file))
	}
	a.cli(t, "en", "y\n", true, "upgrade-format")
	a.checkOriginal(t, 2, false)
	c, err := core.Open(b.dir)
	s50Require(t, err == nil, "second replica")
	b.legacy.NodeID = c.NodeID()
	a.start(t, false)
	b.start(t, false)
	_, err = b.client.CreateList("reverse")
	s50Require(t, err == nil, "reverse write")
	for _, r := range []*s50Replica{a, b} {
		g, err := r.client.GetGroup()
		s50Require(t, err == nil && g.State == group.Independent, "implicit membership")
	}
	// A sync endpoint must not be available on either local service.
	for _, r := range []*s50Replica{a, b} {
		for _, route := range []string{"pull", "range", "push"} {
			resp, err := r.client.HC.Post(r.client.Base+"/sync/"+route, "application/json", strings.NewReader("{}"))
			s50Require(t, err == nil, "local route check")
			resp.Body.Close()
			s50Require(t, resp.StatusCode == 404 || resp.StatusCode == 405, "unexpected local sync route")
		}
	}
	s, err := b.client.GetOrigins("", "")
	s50Require(t, err == nil && len(s.Entries) == 1, "premature history")
	g, err := a.client.CreateGroup()
	s50Require(t, err == nil && g.ID != "", "group creation")
	inv, err := a.client.CreateInvitation()
	s50Require(t, err == nil, "invitation")
	joined, err := b.client.JoinGroup(inv.Token)
	s50Require(t, err == nil && !joined.AckPending && joined.ID == g.ID, "explicit join")

	for round := range 2 {
		if round != 0 {
			a.start(t, false)
			b.start(t, false)
		}
		for i, r := range []*s50Replica{a, b} {
			direction := []string{"push", "pull"}[i]
			expected := model.SyncDelay{Source: "blocked", Direction: direction, Reason: "size", From: 2, To: 3}
			deadline := time.Now().Add(35 * time.Second)
			for {
				status, err := r.client.GetSyncStatus()
				if err == nil && len(status.Peers) == 1 {
					p := status.Peers[0]
					if p.Online && p.LastErr == "" && len(p.Delays) == 1 && p.Delays[0] == expected {
						break
					}
				}
				if time.Now().After(deadline) {
					t.Fatalf("missing %s delay after round %d", direction, round)
				}
				time.Sleep(80 * time.Millisecond)
			}
			for _, lang := range []string{"en", "zh"} {
				out := r.cli(t, lang, "", true, "devices")
				s50Require(t, strings.Contains(out, "blocked 2–3") && strings.Contains(out, "8 MiB"), "missing CLI size delay")
			}
			groupState, err := r.client.GetGroup()
			s50Require(t, err == nil && groupState.ID == g.ID && groupState.Version == 2 && len(groupState.Members) == 2, "membership changed")
		}
		t.Logf("stopping receiver after start %d", round+1)
		b.stop(t, false)
		t.Logf("stopping sender after start %d", round+1)
		a.stop(t, false)
		a.checkOriginal(t, 2, true)
		src, err := core.Open(a.dir)
		s50Require(t, err == nil && src.Protection() == "", "source integrity")
		dst, err := core.Open(b.dir)
		s50Require(t, err == nil && dst.Protection() == "", "receiver integrity")
		x, y := src.Log.All(), dst.Log.All()
		node := b.legacy.NodeID
		s50Require(t, len(x) == 3 && len(y) == 3 && len(x["blocked"]) == 3 && len(y["blocked"]) == 1 &&
			len(x["later"]) == 9 && len(x[node]) == 1 && reflect.DeepEqual(x["later"], y["later"]) &&
			reflect.DeepEqual(x["blocked"][:1], y["blocked"]) && reflect.DeepEqual(x[node], y[node]), "history gap or changed operation")
		s50Require(t, dst.Vector()["blocked"] == 1 && dst.Vector()["later"] == 9 && src.Vector()[node] == 1, "false progress")
		data := s50Read(t, filepath.Join(b.dir, "ops", "blocked.jsonl"))
		s50Require(t, bytes.Count(data, []byte{'\n'}) == 1 && bytes.HasPrefix(a.original["ops/blocked.jsonl"], data), "partial or duplicate blocked row")
	}
}
