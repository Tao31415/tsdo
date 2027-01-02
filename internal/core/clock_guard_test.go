package core

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"tsdo/internal/clock"
	"tsdo/internal/control"
	"tsdo/internal/model"
)

func guardOperation(source string, seq uint64, lead int64) model.Op {
	return model.Op{Node: source, Seq: seq, Kind: model.KindTodoCreate, Target: fmt.Sprintf("item-%s-%d", source, seq), HLC: model.HLC{Wall: time.Now().UnixMilli() + lead, Node: source}, Fields: map[string]any{"title": "sample"}}
}

func TestClockGuardGapRecheck(t *testing.T) {
	for _, rollback := range []bool{false, true} {
		t.Run(fmt.Sprint(rollback), func(t *testing.T) {
			dir := t.TempDir()
			var c *Core
			var second model.Op
			// Each bubble starts at the same instant. Advance the first one
			// only, so that the second observes a one-millisecond rollback.
			synctest.Test(t, func(t *testing.T) {
				if rollback {
					time.Sleep(time.Millisecond)
				}
				c = newTestCore(t, dir)
				second = guardOperation("src", 2, 300000)
				if r := c.ReceiveOps([]model.Op{second, guardOperation("src", 3, 0)}); r.Applied != 0 || r.Gaps["src"] != [2]uint64{1, 3} {
					t.Fatal("gap setup")
				}
			})
			synctest.Test(t, func(t *testing.T) {
				r := c.ReceiveOps([]model.Op{guardOperation("src", 1, 0)})
				if rollback {
					if r.Applied != 1 || c.Vector()["src"] != 1 || c.Log.LastSeq("src") != 1 || r.Gaps["src"] != [2]uint64{2, 3} {
						t.Fatal("drained a newly over-limit gap")
					}
					if ok, lead := c.Clock.BusinessReady(time.Now()); !ok || lead != 0 {
						t.Fatal("blocked clock was observed")
					}
					time.Sleep(time.Millisecond)
					if got := c.ReceiveOps([]model.Op{second}); got.Applied != 2 || len(got.Gaps) != 0 {
						t.Fatal("gap not drained after recovery")
					}
				} else if r.Applied != 3 {
					t.Fatal("inclusive boundary rejected")
				}
				if c.Vector()["src"] != 3 || len(c.Warnings()) != 0 {
					t.Fatal("completed gap still blocked")
				}
			})
		})
	}
}

func TestClockGuardConflictFirst(t *testing.T) {
	for _, mode := range []string{"batch", "persisted", "buffered", "skipped", "skipped legacy"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newTestCore(t, t.TempDir())
				seq := uint64(1)
				if mode == "buffered" {
					seq = 2
				}
				normal := guardOperation("src", seq, 0)
				future := guardOperation("src", seq, 300001)
				batch := []model.Op{guardOperation("other", 1, 0)}
				switch mode {
				case "batch":
					batch = append(batch, normal, future)
				case "persisted", "buffered":
					c.ReceiveOps([]model.Op{normal})
					batch = append(batch, future)
				default:
					if mode == "skipped legacy" {
						future.HLC.Node = ""
					}
					c.ReceiveOps([]model.Op{future})
					batch = append(batch, normal)
				}
				if got := c.ReceiveOps(batch); !got.Conflict || got.Applied != 0 || c.Vector()["other"] != 0 {
					t.Fatal("time filter hid a conflicting position")
				}
			})
		})
	}
}

func TestClockGuardSkipped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newTestCore(t, t.TempDir())
		first := guardOperation("src", 1, 300001)
		first.HLC.Node = ""
		for range 20 {
			c.ReceiveOps([]model.Op{guardOperation("src", 2, 300002), first})
		}
		if len(c.Warnings()) != 1 || len(c.Vector()) != 0 {
			t.Fatal("unbounded or missing skew summary")
		}
		first.HLC.Node = "src"
		first.ID = "src:1"
		time.Sleep(time.Millisecond)
		if got := c.ReceiveOps([]model.Op{first}); got.Applied != 1 || got.Conflict || len(c.Warnings()) != 0 {
			t.Fatal("normalized replay did not clear skew")
		}
	})
}

func TestClockGuardDurableRefusal(t *testing.T) {
	for _, cause := range []error{clock.ErrClockSkew, clock.ErrCounterExhausted} {
		t.Run(cause.Error(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir := t.TempDir()
				c := newTestCore(t, dir)
				h := model.HLC{Wall: time.Now().UnixMilli() + 300001}
				if cause == clock.ErrCounterExhausted {
					h.Wall -= 1
					h.Counter = math.MaxUint32 - 1
				}
				c.Clock.Observe(h)
				if cause == clock.ErrCounterExhausted {
					c.Clock.Observe(h)
					if last, err := c.Mutate(model.KindListCreate, "last", map[string]any{"name": "last"}); err != nil || last.HLC.Counter != math.MaxUint32 {
						t.Fatal("observation spent the last counter")
					}
				}
				before := c.Log.LastSeq(c.NodeID())
				fields := map[string]any{"name": "blocked"}
				digest, _ := control.RequestDigest(model.KindListCreate, "", "", fields)
				sub := Submission{Scope: c.Scope(), ID: strings.Repeat("a", 32), Digest: digest, Mutation: Mutation{Kind: model.KindListCreate, Target: "blocked", Fields: fields, Input: fields}}
				r, _, err := c.Submit(sub)
				if !errors.Is(err, cause) || r.Version != 1 || r.State != control.StateNotExecuted || c.Log.LastSeq(c.NodeID()) != before {
					t.Fatal("clock refusal lost its control result or spent a sequence")
				}
				time.Sleep(301 * time.Second)
				c = newTestCore(t, dir)
				if r, _, err = c.Submit(sub); !errors.Is(err, cause) || r.Version != 1 || c.Log.LastSeq(c.NodeID()) != before {
					t.Fatal("late copy executed after recovery")
				}
				if r, err = c.EndSubmission(sub); err != nil || r.Version != 2 || r.State != control.StateEnded {
					t.Fatal("cannot end original attempt")
				}
			})
		})
	}
}

func TestClockGuardBoundedEvidence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		c := newTestCore(t, dir)
		for i := range maxSkippedSources + 1 {
			c.ReceiveOps([]model.Op{guardOperation(fmt.Sprint(i), 1, 300001)})
		}
		if len(c.skipped) != maxSkippedSources || len(c.Warnings()) != 1 || len(c.pending) != 0 {
			t.Fatal("skips cached payloads or exceeded bound")
		}
		if r := c.ReceiveOps([]model.Op{guardOperation("0", 1, 0)}); r.Applied != 1 || r.Conflict {
			t.Fatal("evicted evidence treated as durable")
		}
		if r := c.ReceiveOps([]model.Op{guardOperation("1", 1, 0)}); !r.Conflict {
			t.Fatal("retained conflict undetected")
		}
		c = newTestCore(t, dir)
		if r := c.ReceiveOps([]model.Op{guardOperation("1", 1, 0)}); r.Applied != 1 || r.Conflict {
			t.Fatal("skip survived restart")
		}
	})
}
