package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"tsdo/internal/control"
	"tsdo/internal/model"
	"tsdo/internal/persist"
)

func legacyFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{"node_id":"old","created_at":"2020-01-01T00:00:00.123456789Z"}`), 0600) != nil || os.Mkdir(filepath.Join(dir, "ops"), 0700) != nil {
		t.Fatal("fixture")
	}
	addLegacy(t, dir, "old", 1)
	addLegacy(t, dir, "remote", 1)
	return dir
}
func addLegacy(t *testing.T, dir, node string, seq uint64) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, "ops", node+".jsonl"), os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		t.Fatal(err)
	}
	op := model.Op{Node: node, Seq: seq, Kind: model.KindTodoCreate, Target: fmt.Sprintf("%s-%d", node, seq), HLC: model.HLC{Wall: 1}, Fields: map[string]any{"title": "item"}}
	if json.NewEncoder(f).Encode(op) != nil || f.Close() != nil {
		t.Fatal("fixture")
	}
}
func TestConversionMatrix(t *testing.T) {
	for _, phase := range []string{"prepared", "sealed", "identity-switched", "active"} {
		for _, switched := range []bool{false, true} {
			for _, complete := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%v/%v", phase, switched, complete), func(t *testing.T) {
					dir := legacyFixture(t)
					v, err := ReviewFormat(dir, false)
					if err != nil {
						t.Fatal("initial review")
					}
					if err = v.prepare(dir); err != nil {
						t.Fatal("prepare")
					}
					if _, err := Open(dir); err == nil {
						t.Fatal("prepared writer")
					}
					p, err := ReviewFormat(dir, true)
					if err != nil {
						t.Fatal("prepared review")
					}
					if switched {
						if persist.WriteRecord(filepath.Join(dir, "conversion.first"), p.result(), false) != nil {
							t.Fatal("seal fixture")
						}
						if err = os.Rename(filepath.Join(dir, "upgrade", "next.json"), filepath.Join(dir, "state.json")); err != nil {
							t.Fatal(err)
						}
					}
					if complete {
						if err = p.finishRecord(dir); err != nil {
							t.Fatal("completion fixture")
						}
					}
					if err = p.setPhase(dir, phase); err != nil {
						t.Fatal("phase fixture")
					}
					expected := phase == "prepared" && !switched && !complete || phase == "sealed" && !complete || phase == "identity-switched" && switched || phase == "active" && switched && complete
					r, err := ReviewFormat(dir, true)
					if !expected {
						if err == nil {
							t.Fatal("accepted contradictory phase")
						}
						if _, err = Open(dir); err == nil {
							t.Fatal("conflict allowed writer")
						}
						return
					}
					if err != nil || r.Run(dir) != nil {
						t.Fatal("failed legitimate resume")
					}
					c, err := Open(dir)
					if err != nil || c.NodeID() != "old" || c.state.CreatedAt.Nanosecond() != 123456789 || c.Vector()["old"] != 1 || c.Scope().Generation != p.Generation {
						t.Fatal("replica continuity")
					}
					q, err := ReviewFormat(dir, true)
					if err != nil || q.Run(dir) != nil || q.Generation != p.Generation {
						t.Fatal("resume not idempotent")
					}
				})
			}
		}
	}
}

func TestConversionHistory(t *testing.T) {
	for _, kind := range []string{"local", "remote", "new", "repeat", "mixed", "rewrite", "replace", "gap", "receipt", "missing", "short", "empty", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			dir := legacyFixture(t)
			v, err := ReviewFormat(dir, false)
			if err != nil || v.prepare(dir) != nil {
				t.Fatal("prepare")
			}
			path := filepath.Join(dir, "ops", "old.jsonl")
			data, _ := os.ReadFile(path)
			switch kind {
			case "local":
				addLegacy(t, dir, "old", 2)
			case "remote":
				addLegacy(t, dir, "remote", 2)
			case "new":
				addLegacy(t, dir, "another", 1)
			case "repeat":
				os.WriteFile(path, append(data, data...), 0600)
			case "mixed":
				addLegacy(t, dir, "old", 2)
				addLegacy(t, dir, "remote", 2)
				addLegacy(t, dir, "another", 1)
			case "rewrite":
				os.WriteFile(path, append([]byte(" "), data...), 0600)
			case "replace":
				os.Rename(path, path+".orig")
				os.WriteFile(path, data, 0600)
				os.Rename(path+".orig", filepath.Join(dir, "saved"))
			case "gap":
				addLegacy(t, dir, "old", 3)
			case "receipt":
				os.WriteFile(path, bytes.Replace(data, []byte("{"), []byte(`{"local_receipt":{},`), 1), 0600)
			case "missing":
				os.Remove(path)
			case "short":
				os.Truncate(path, 0)
			case "empty":
				os.WriteFile(path, append(data, '\n'), 0600)
			case "unknown":
				os.WriteFile(filepath.Join(dir, "ops", "foreign"), data, 0600)
			}
			if _, err := ReviewFormat(dir, true); err == nil {
				t.Fatal("resume silently changed evidence")
			}
			a, err := ReviewAdjustment(dir)
			switch kind {
			case "local", "remote", "new", "repeat", "mixed":
				if err != nil || a.Accept(dir, "maintenance-test") != nil {
					t.Fatal("eligible append refused")
				}
				r, err := ReviewFormat(dir, true)
				if err != nil || r.Phase != "prepared" || r.Run(dir) != nil {
					t.Fatal("explicit resume")
				}
				c, err := Open(dir)
				if err != nil {
					t.Fatal("reopen")
				}
				n := uint64(1)
				if kind == "local" || kind == "mixed" {
					n++
				}
				if c.Vector()["old"] != n {
					t.Fatal("wrong boundary")
				}
				if _, err := ReviewAdjustment(dir); err == nil {
					t.Fatal("active allowed adjustment")
				}
				if _, err = c.EndSubmission(Submission{Scope: c.Scope(), ID: fmt.Sprintf("%032d", 1), Digest: control.Sum([]byte("test"))}); err != nil {
					t.Fatal("first decision")
				}
				if _, err = Open(dir); err != nil {
					t.Fatal("control replay")
				}
			default:
				if err == nil {
					t.Fatal("unsafe adjustment")
				}
			}
		})
	}
}

func TestConversionSealed(t *testing.T) {
	for _, phase := range []string{"prepared", "sealed", "identity-switched", "active"} {
		t.Run(phase, func(t *testing.T) {
			dir := legacyFixture(t)
			v, err := ReviewFormat(dir, false)
			if err != nil || v.prepare(dir) != nil {
				t.Fatal("prepare")
			}
			r, err := ReviewFormat(dir, true)
			if err != nil {
				t.Fatal("prepared")
			}
			if phase == "prepared" {
				for n := uint64(2); n <= 4; n++ {
					addLegacy(t, dir, "old", n)
					a, err := ReviewAdjustment(dir)
					if err != nil {
						t.Fatal("adjustment")
					}
					if n == 2 {
						addLegacy(t, dir, "remote", 2)
						if a.Accept(dir, "review") == nil {
							t.Fatal("added after consent")
						}
						a, err = ReviewAdjustment(dir)
						if err != nil {
							t.Fatal("new review")
						}
					}
					if a.Accept(dir, "review") != nil {
						t.Fatal("accept")
					}
				}
				r, err = ReviewFormat(dir, true)
				if err != nil || len(r.Changes) != 3 || r.Boundary() != 4 || r.Run(dir) != nil {
					t.Fatal("chain")
				}
				return
			}
			if phase == "active" {
				if r.Run(dir) != nil {
					t.Fatal("finish")
				}
			} else {
				if r.setPhase(dir, "sealed") != nil {
					t.Fatal("seal")
				}
				if phase == "identity-switched" {
					if persist.WriteRecord(filepath.Join(dir, "conversion.first"), r.result(), false) != nil || os.Rename(conversionPath(dir, "next.json"), filepath.Join(dir, "state.json")) != nil || r.setPhase(dir, phase) != nil {
						t.Fatal("switch")
					}
				}
			}
			addLegacy(t, dir, "old", 2)
			if _, err := ReviewAdjustment(dir); err == nil {
				t.Fatal("accepted after seal")
			}
			if _, err := ReviewFormat(dir, true); err == nil {
				t.Fatal("expanded cut")
			}
			if _, err := Open(dir); err == nil {
				t.Fatal("unreceipted local suffix")
			}
		})
	}
}

func TestConversionLoss(t *testing.T) {
	for _, name := range []string{"upgrade", "upgrade/phase.json", "upgrade/authorization.json", "upgrade/complete.json", "upgrade/submissions.head", "upgrade/submissions.jsonl", "conversion.first", "state.json", "ops/remote.jsonl"} {
		t.Run(name, func(t *testing.T) {
			dir := legacyFixture(t)
			r, err := ReviewFormat(dir, false)
			if err != nil || r.Run(dir) != nil {
				t.Fatal("upgrade")
			}
			path := filepath.Join(dir, name)
			if os.Rename(path, filepath.Join(dir, "saved")) != nil {
				t.Fatal("fixture")
			}
			if _, err := Open(dir); err == nil {
				t.Fatal("lost evidence accepted")
			}
			if _, err := ReviewFormat(dir, false); err == nil {
				t.Fatal("reinitialized conversion")
			}
		})
	}
}
