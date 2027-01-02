package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tsdo/internal/control"
	"tsdo/internal/model"
	"tsdo/internal/store"
)

func TestMaintenanceBusinessRecovery(t *testing.T) {
	for _, tc := range []string{"absent", "written", "rewritten", "additional", "partial", "foreign", "missing-intent", "missing-head"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			c, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = c.Mutate(model.KindListCreate, "one", map[string]any{"name": "original"}); err != nil {
				t.Fatal(err)
			}
			input := map[string]any{"name": "new"}
			m := Mutation{Kind: model.KindListCreate, Target: "two", Input: input, Fields: input}
			s := Submission{ID: strings.Repeat("a", 32), Scope: c.Scope(), Digest: control.Sum([]byte("digest")), Mutation: m}
			p, err := c.makePlan(m)
			if err != nil {
				t.Fatal(err)
			}
			op := model.Op{ID: fmt.Sprintf("%s:2", c.NodeID()), Node: c.NodeID(), Seq: 2, Kind: m.Kind, Target: m.Target, Fields: input, HLC: model.HLC{Node: c.NodeID(), Wall: 2}}
			v := store.Project(nil, op).EntityVersion
			d := control.Decision{Request: s.request(p), PlanDigest: control.Fingerprint(p), Result: &control.StepResult{At: time.Now().UTC(), Index: 1, Outcome: control.StateCompleted, Kind: string(op.Kind), EntityID: m.Target, Operation: op.ID, OperationDigest: control.Fingerprint(op), EntityVersion: v, ListID: m.Target, ListVersion: v}}
			_, err = c.Control.Decide(d, func(receipt []byte, _ func() error) error {
				if tc == "written" {
					return c.Log.AppendWithReceipt(op, receipt, func() error { return errors.New("simulated interruption") })
				}
				return errors.New("before append")
			})
			if err == nil {
				t.Fatal("interruption")
			}
			path := filepath.Join(dir, "ops", c.NodeID()+".jsonl")
			switch tc {
			case "rewritten":
				b, _ := os.ReadFile(path)
				os.WriteFile(path, []byte(strings.ReplaceAll(string(b), "original", "modified")), 0600)
			case "additional":
				addLegacy(t, dir, c.NodeID(), 2)
			case "partial":
				f, _ := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
				f.WriteString("{")
				f.Close()
			case "foreign":
				os.Rename(path, path+".orig")
				b, _ := os.ReadFile(path + ".orig")
				os.WriteFile(path, b, 0600)
			case "missing-intent":
				os.Remove(filepath.Join(dir, "submissions.pending"))
			case "missing-head":
				os.Remove(filepath.Join(dir, "submissions.head"))
			}
			if _, err = Open(dir); err == nil {
				t.Fatal("startup repaired pending")
			}
			r, err := ReviewRecovery(dir)
			if tc != "absent" && tc != "written" {
				if err == nil {
					t.Fatal("unsafe repair")
				}
				return
			}
			if err != nil || r.Finish() != nil {
				t.Fatal("recovery refused")
			}
			c, err = Open(dir)
			if err != nil {
				t.Fatal("reopen")
			}
			got, err := c.Progress(s.ID)
			if err != nil || got.Version != 1 || got.PlanDigest != d.PlanDigest {
				t.Fatal("lost binding")
			}
			if tc == "written" {
				if !got.Complete() || c.Vector()[c.NodeID()] != 2 {
					t.Fatal("lost success")
				}
			} else {
				if got.State != control.StateNotFound || c.Vector()[c.NodeID()] != 1 {
					t.Fatal("false nonexecution")
				}
				if _, _, err = c.Submit(s); !errors.Is(err, ErrProgress) {
					t.Fatal("late request executed")
				}
				s.Version, s.PlanDigest, s.Retry = got.Version, got.PlanDigest, true
				if next, _, err := c.Submit(s); err != nil || next.Version != 2 || !next.Complete() {
					t.Fatal("explicit retry")
				}
			}
		})
	}
}
