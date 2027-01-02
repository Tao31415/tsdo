package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tsdo/internal/persist"
)

func TestRecoveryControl(t *testing.T) {
	for _, kind := range []string{"end", "refusal"} {
		for _, where := range []string{"prior-head", "prior-head-and-line", "replaced", "initial", "witness", "appended", "stable", "damaged", "extra", "partial", "wrong-owner", "head-only", "mismatch"} {
			t.Run(kind+"/"+where, func(t *testing.T) {
				dir := t.TempDir()
				scope := Scope{strings.Repeat("a", 64), strings.Repeat("b", 32)}
				s, err := Open(dir, true)
				if err != nil {
					t.Fatal(err)
				}
				// Keep a real prefix to ensure recovery cannot reset an existing log.
				request := func(i int) Request {
					return Request{ID: fmt.Sprintf("%032x", i), Digest: strings.Repeat("c", 64), Replica: scope.Replica, Generation: scope.Generation, Plan: Plan{NoPlan: true}, CreatedAt: time.Unix(123, 0).UTC()}
				}
				d := Decision{Request: request(1), End: &EndIntent{Reason: "user-ended", At: time.Unix(130, 0).UTC()}}
				if _, err = s.Decide(d, nil); err != nil {
					t.Fatal(err)
				}
				d.Request = request(2)
				if kind == "refusal" {
					d.End = nil
					d.Rejected = "target_changed"
				}
				e := entry{ID: d.Request.ID, Decision: &d, Version: 1, Sequence: 2}
				if kind == "refusal" {
					e.Version = 0
				}
				line, _ := json.Marshal(e)
				line = append(line, '\n')
				p := intent{Before: s.head, After: s.head.next(line), Event: e}
				b, _ := persist.Encode(p)
				write := func(name string, b []byte) {
					if os.WriteFile(filepath.Join(dir, name), b, 0600) != nil {
						t.Fatal("fixture")
					}
				}
				write(intentName, b)
				if where != "prior-head" && where != "prior-head-and-line" {
					write(headName, b)
				}
				orig, _ := os.ReadFile(s.Path())
				switch where {
				case "appended", "stable", "prior-head-and-line":
					write(logName, append(orig, line...))
					if where == "stable" {
						head, _ := json.Marshal(p.After)
						write(headName, head)
					}
				case "damaged":
					write(intentName, []byte("{"))
				case "extra":
					write(logName, append(append(orig, line...), line...))
				case "partial":
					write(logName, append(orig, line[:12]...))
				case "wrong-owner":
					scope.Generation = strings.Repeat("d", 32)
				case "head-only":
					os.Remove(filepath.Join(dir, intentName))
				case "mismatch":
					write(headName, []byte("{}"))
				}
				if _, err = Open(dir, true); err == nil {
					t.Fatal("automatic repair")
				}
				r, err := ReviewRecovery(dir, scope, nil, nil)
				switch where {
				case "replaced":
					if err != nil {
						t.Fatal("initial review")
					}
					if os.Rename(filepath.Join(dir, intentName), filepath.Join(dir, "saved")) != nil {
						t.Fatal("fixture")
					}
					write(intentName, b)
					if r.Finish() == nil {
						t.Fatal("replaced intent inherited authorization")
					}
				case "prior-head", "initial", "witness", "appended", "stable":
					if err != nil || r.Finish() != nil {
						t.Fatal("controlled recovery")
					}
					restored, err := Open(dir, false)
					if err != nil {
						t.Fatal("replay")
					}
					got, e2 := restored.Lookup(e.ID)
					if e2 != nil || got.Version != e.Version || kind == "end" && !got.End.At.Equal(d.End.At) || kind == "refusal" && got.State != StateRejected {
						t.Fatal("wrong outcome")
					}
					current, _ := os.ReadFile(s.Path())
					if !bytes.Equal(current, append(orig, line...)) {
						t.Fatal("not exactly one append")
					}
				default:
					if err == nil {
						t.Fatal("untrusted intent")
					}
				}
			})
		}
	}
}
