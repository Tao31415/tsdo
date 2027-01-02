package control

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testRequest() Request {
	return Request{
		ID:         "sub-1",
		Replica:    "replica-a",
		Generation: "gen-1",
		Digest:     "sha256:abc",
		CreatedAt:  time.Unix(1700000000, 0).UTC(),
		Plan:       Plan{Version: 1, Normalization: 1, Steps: []PlanStep{{Index: 1, Kind: "todo.update", Target: "todo-1", Fields: map[string]bool{"title": true}, Preconditions: map[string]string{"entity_version": "v0"}}}},
	}
}

func TestVersionJSONIsCanonicalDecimalString(t *testing.T) {
	data, err := json.Marshal(struct {
		Version Version `json:"version"`
	}{Version: 42})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"version":"42"}` {
		t.Fatalf("encoded version = %s", data)
	}
	var got struct {
		Version Version `json:"version"`
	}
	if err := json.Unmarshal([]byte(`{"version":"42"}`), &got); err != nil || got.Version != 42 {
		t.Fatalf("decoded version = %v, err = %v", got.Version, err)
	}
	for _, raw := range []string{`{"version":42}`, `{"version":""}`, `{"version":"01"}`, `{"version":"-1"}`} {
		if err := json.Unmarshal([]byte(raw), &got); err == nil {
			t.Fatalf("accepted non-canonical version %s", raw)
		}
	}
}

func TestStorePersistsEveryTransitionAndReplaysLatest(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	req := testRequest()
	req.Plan.Steps = append(req.Plan.Steps, PlanStep{Index: 2, Kind: "todo.delete", Target: "todo-1", Preconditions: map[string]string{"entity_version": "v1"}})
	got, err := st.Begin(req)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || got.State != StatePrepared {
		t.Fatalf("begin = %+v", got)
	}
	if _, err := st.MarkMaybeSent(req.ID, Attempt{ID: "attempt-1", At: req.CreatedAt.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RecordStep(req.ID, StepResult{Index: 1, Outcome: "accepted", AttemptID: "attempt-1", Kind: "todo.update", Operation: "origin:1", EntityID: "todo-1", EntityVersion: "v1", At: req.CreatedAt.Add(2 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.End(req.ID, EndIntent{Reason: "user-ended", At: req.CreatedAt.Add(3 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	if err := st.Clear(req.ID, ClearProof{Reason: "trusted-terminal", BaseVersion: 4, At: req.CreatedAt.Add(4 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	current, err := st.Lookup(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Version != 5 || current.State != StateCleared || !current.Cleared {
		t.Fatalf("current = %+v", current)
	}
	if len(current.Attempts) != 1 || len(current.Results) != 1 || current.End == nil {
		t.Fatalf("lost transition history = %+v", current)
	}

	reopened, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := reopened.Lookup(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Version != current.Version || replayed.Digest != req.Digest || len(replayed.Results) != 1 {
		t.Fatalf("replay = %+v, want %+v", replayed, current)
	}
}

func TestBeginIsIdempotentButDigestConflictIsRejected(t *testing.T) {
	st, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	first, err := st.Begin(testRequest())
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := st.Begin(testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if repeated.Version != first.Version || repeated.ID != first.ID {
		t.Fatalf("same request changed state: first=%+v repeated=%+v", first, repeated)
	}
	conflict := testRequest()
	conflict.Digest = "sha256:different"
	if _, err := st.Begin(conflict); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting request err = %v, want ErrConflict", err)
	}
	current, err := st.Lookup(first.ID)
	if err != nil || current.Version != first.Version {
		t.Fatalf("conflict changed record: %+v, err=%v", current, err)
	}
}

func TestMissingAndInvalidTransitionsDoNotCreateRecords(t *testing.T) {
	st, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.MarkMaybeSent("missing", Attempt{ID: "a", At: time.Unix(1700000000, 0).UTC()}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing mark err = %v", err)
	}
	if _, err := st.Begin(Request{ID: "", Digest: "x", Plan: Plan{Steps: []PlanStep{{Index: 1}}}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid begin err = %v", err)
	}
}

func TestCorruptControlRecordRefusesToOpen(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, logName), []byte(`{"version":"1","id":"broken"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, false); err == nil {
		t.Fatal("corrupt control record was accepted")
	}
}

func TestReopenProtectsIncompleteOrEditedHistory(t *testing.T) {
	for _, tc := range []string{"missing newline", "missing final record", "duplicate version", "duplicate key", "rebound request", "reordered across IDs", "unknown field", "missing file", "symlink"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			s, err := Open(dir, true)
			if err != nil {
				t.Fatal(err)
			}
			r := testRequest()
			if _, err = s.Begin(r); err != nil {
				t.Fatal(err)
			}
			if _, err = s.MarkMaybeSent(r.ID, Attempt{ID: "attempt", At: r.CreatedAt}); err != nil {
				t.Fatal(err)
			}
			r.ID = "sub-2"
			if _, err = s.Begin(r); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(s.Path())
			if err != nil {
				t.Fatal(err)
			}
			parts := strings.Split(string(b), "\n")
			switch tc {
			case "missing newline":
				parts = parts[:len(parts)-1]
			case "missing final record":
				parts = append(parts[:2], "")
			case "duplicate version":
				parts[1] = parts[0]
			case "duplicate key":
				parts[0] = strings.Replace(parts[0], `"version":"1"`, `"version":"1","version":"1"`, 1)
			case "rebound request":
				parts[0] = strings.Replace(parts[0], "replica-a", "replica-b", 1)
			case "reordered across IDs":
				parts[1], parts[2] = parts[2], parts[1]
			case "unknown field":
				parts[0] = `{"other":null,` + parts[0][1:]
			case "missing file", "symlink":
				if err := os.Rename(s.Path(), s.Path()+".moved"); err != nil {
					t.Fatal(err)
				}
				if tc == "symlink" {
					if err := os.Symlink(s.Path()+".moved", s.Path()); err != nil {
						t.Skip("symlinks unavailable")
					}
				}
			}
			if tc != "missing file" && tc != "symlink" {
				if err := os.WriteFile(s.Path(), []byte(strings.Join(parts, "\n")), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Open(dir, true); err == nil {
				t.Error("unverified control history accepted")
			}
		})
	}
}

func TestPlanAndTerminalGuards(t *testing.T) {
	for _, tc := range []string{"gap", "unknown kind", "no plan", "clear before receipt", "step out of order", "send after end", "receipt after end", "uncertain clear"} {
		t.Run(tc, func(t *testing.T) {
			st, err := Open(t.TempDir(), false)
			if err != nil {
				t.Fatal(err)
			}
			r := testRequest()
			switch tc {
			case "gap":
				r.Plan.Steps[0].Index = 2
			case "unknown kind":
				r.Plan.Steps[0].Kind = "unknown"
			case "no plan":
				r.Plan = Plan{NoPlan: true}
			}
			_, err = st.Begin(r)
			switch tc {
			case "gap", "unknown kind", "no plan":
				if err == nil {
					t.Fatal("invalid plan accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc == "send after end" || tc == "receipt after end" {
				if _, err = st.End(r.ID, EndIntent{Reason: "user-ended", At: r.CreatedAt}); err != nil {
					t.Fatal(err)
				}
			}
			switch tc {
			case "send after end":
				_, err = st.MarkMaybeSent(r.ID, Attempt{ID: "late", At: r.CreatedAt})
			case "receipt after end":
				_, err = st.RecordStep(r.ID, StepResult{Index: 1, Outcome: "unknown", At: r.CreatedAt})
			case "step out of order":
				_, err = st.RecordStep(r.ID, StepResult{Index: 2, Outcome: "unknown", At: r.CreatedAt})
			default:
				if tc == "uncertain clear" {
					if _, err := st.RecordStep(r.ID, StepResult{Index: 1, Outcome: "unknown", At: r.CreatedAt}); err != nil {
						t.Fatal(err)
					}
				}
				err = st.Clear(r.ID, ClearProof{Reason: "trusted-terminal", At: r.CreatedAt})
			}
			if err == nil {
				t.Fatal("unsafe transition accepted")
			}
		})
	}
}

func startTestStore(t *testing.T) (*Store, Request) {
	t.Helper()
	s, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	r := testRequest()
	if _, err = s.Begin(r); err != nil {
		t.Fatal(err)
	}
	return s, r
}

func TestRetryEndAndLostResponses(t *testing.T) {
	for _, tc := range []string{"end first", "retry first", "result first", "completed", "partial"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			s, err := Open(dir, true)
			if err != nil {
				t.Fatal(err)
			}
			req := testRequest()
			if tc == "partial" {
				req.Plan.Steps = append(req.Plan.Steps, PlanStep{Index: 2, Kind: "todo.delete", Target: "todo-1", Preconditions: map[string]string{"entity_version": "v1"}})
			}
			r, err := s.Begin(req)
			if err != nil || r.Version != 1 || r.PlanDigest == "" {
				t.Fatal("missing durable plan")
			}
			at := req.CreatedAt
			id := req.ID
			check := func(r Record, err error, version Version) {
				t.Helper()
				if err != nil || r.Version != version {
					t.Fatalf("transition failed at version %d: %v", version, err)
				}
				reopened, err := Open(dir, true)
				if err != nil {
					t.Fatal("replay failed", err)
				}
				got, err := reopened.Lookup(id)
				if err != nil || !sameJSON(got, r) {
					t.Fatal("transition changed across restart")
				}
				s = reopened
			}
			send := Attempt{ID: "first", At: at}
			r, err = s.MarkMaybeSent(id, send)
			check(r, err, 2)
			r, err = s.MarkMaybeSent(id, send)
			check(r, err, 2)
			result := StepResult{Index: 1, Outcome: "not_executed", At: at, AttemptID: send.ID}
			r, err = s.RecordStep(id, result)
			check(r, err, 3)
			r, err = s.RecordStep(id, result)
			check(r, err, 3)
			r, err = s.Begin(req)
			check(r, err, 3)
			end := EndIntent{Reason: "user-ended", At: at}
			retry := Attempt{ID: "retry", At: at, Action: "retry", BaseVersion: 3}
			if tc == "end first" {
				r, err = s.End(id, end)
				check(r, err, 4)
				if _, err = s.MarkMaybeSent(id, retry); !errors.Is(err, ErrConflict) {
					t.Fatal("retry reopened ended submission")
				}
				return
			}
			stale := retry
			stale.BaseVersion--
			if _, err := s.MarkMaybeSent(id, stale); !errors.Is(err, ErrConflict) {
				t.Fatal("stale retry was accepted")
			}
			r, err = s.MarkMaybeSent(id, retry)
			check(r, err, 4)
			if err := s.Clear(id, ClearProof{Reason: "trusted-terminal", BaseVersion: 3, At: at}); err == nil {
				t.Fatal("old result cleared in-flight retry")
			}
			if tc == "retry first" {
				r, err = s.End(id, end)
				check(r, err, 5)
				result.AttemptID = retry.ID
				if _, err = s.RecordStep(id, result); !errors.Is(err, ErrConflict) {
					t.Fatal("end was overwritten")
				}
				return
			}
			r, err = s.MarkMaybeSent(id, Attempt{ID: "end", Action: "end", At: at, BaseVersion: 3})
			check(r, err, 5)
			result.AttemptID = retry.ID
			result.At = at.Add(-time.Hour)
			if tc != "result first" {
				result.Outcome = "completed"
				result.Kind = "todo.update"
				result.Operation = "origin:1"
				result.EntityID = "todo-1"
				result.EntityVersion = "v1"
			}
			r, err = s.RecordStep(id, result)
			check(r, err, 6)
			if !r.UpdatedAt.Equal(result.At) {
				t.Fatal("substituted synthetic time after clock rollback")
			}
			proof := ClearProof{Reason: "trusted-terminal", At: at, BaseVersion: 6}
			if tc != "completed" {
				if !r.EndPending || s.Clear(id, proof) == nil {
					t.Fatal("lost unconfirmed end")
				}
				retry.ID = "another"
				retry.BaseVersion = 6
				if _, err := s.MarkMaybeSent(id, retry); !errors.Is(err, ErrConflict) {
					t.Fatal("new execution overtook pending end")
				}
				r, err = s.End(id, end)
				check(r, err, 7)
				proof.BaseVersion = 7
			} else if r.EndPending {
				t.Fatal("verified completion did not settle pending end")
			}
			if err = s.Clear(id, proof); err != nil {
				t.Fatal(err)
			}
			if err = s.Clear(id, proof); err != nil {
				t.Fatal("identical cleanup was not idempotent")
			}
			r, err = s.Lookup(id)
			check(r, err, proof.BaseVersion+1)
			if !r.Cleared || !r.UpdatedAt.Equal(r.Results[len(r.Results)-1].At) && r.End == nil {
				t.Fatal("cleanup changed trusted result")
			}
			if _, err = s.MarkMaybeSent(id, retry); err == nil {
				t.Fatal("cleared submission became executable")
			}
		})
	}
}

func TestReplayPolicyAndReceiptBinding(t *testing.T) {
	s, r := startTestStore(t)
	v, _ := s.Lookup(r.ID)
	v.Plan.Steps[0].Fields["title"] = false
	v.Plan.Steps[0].Preconditions["entity_version"] = "other"
	v.Plan.Steps[0].Target = "other"
	for _, change := range []func(*Request){
		func(r *Request) { r.Replica = "b" },
		func(r *Request) { r.Generation = "two" },
		func(r *Request) { r.Plan.Steps[0].Target = "other" },
		func(r *Request) { r.Plan.Steps[0].Preconditions["entity_version"] = "other" },
		func(r *Request) { r.Plan.Steps[0].Fields["title"] = false },
	} {
		other := testRequest()
		change(&other)
		if _, err := s.Begin(other); !errors.Is(err, ErrConflict) {
			t.Fatal("rebound ID")
		}
	}
	step := StepResult{Index: 1, At: r.CreatedAt, Outcome: "completed", Operation: "a:1", Kind: "todo.update", EntityID: "todo-1", EntityVersion: "v1"}
	for _, change := range []func(*StepResult){
		func(x *StepResult) { x.Operation = "" },
		func(x *StepResult) { x.Kind = "todo.delete" },
		func(x *StepResult) { x.EntityID = "other" },
		func(x *StepResult) { x.EntityVersion = "" },
		func(x *StepResult) { x.AttemptID = "stale" },
	} {
		bad := step
		change(&bad)
		if _, err := s.RecordStep(r.ID, bad); err == nil {
			t.Fatal("invalid receipt accepted")
		}
	}
	for i := 0; i < 2; i++ {
		got, err := s.RecordStep(r.ID, step)
		if err != nil || got.Version != 2 || len(got.Results) != 1 || !sameJSON(r.Plan, got.Plan) {
			t.Fatal("duplicate receipt or mutable plan")
		}
	}
	r.ID = "other"
	if _, err := s.Begin(r); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordStep(r.ID, step); !errors.Is(err, ErrConflict) {
		t.Fatal("two submissions claimed the same operation")
	}
}

func TestRefusalAndPendingProtection(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	q := testRequest()
	r, err := s.Reject(q)
	if err != nil || r.Version != 0 || r.State != StateRejected || !r.Plan.NoPlan {
		t.Fatal("refusal consumed a positive version or stored an accepted plan")
	}
	s, err = Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Begin(q); err != nil || !sameJSON(r, got) {
		t.Fatal("late request executed")
	}
	if got, err := s.End(q.ID, EndIntent{At: q.CreatedAt, Reason: "user-ended"}); err != nil || !sameJSON(r, got) {
		t.Fatal("refusal replaced by end")
	}
	if _, err := s.RecordStep(q.ID, StepResult{Index: 1, Outcome: "unknown", At: q.CreatedAt}); err == nil {
		t.Fatal("refused request gained a result")
	}
	q.Digest = "other"
	if _, err := s.Begin(q); !errors.Is(err, ErrConflict) {
		t.Fatal("refusal lost digest")
	}
	if err := os.WriteFile(filepath.Join(dir, intentName), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, true); !errors.Is(err, ErrProtected) {
		t.Fatal("guessed a pending result")
	}
	if _, err := s.Begin(testRequest()); !errors.Is(err, ErrProtected) {
		t.Fatal("live handle ignored pending intent")
	}
}

func TestExclusiveWriterAndDirectoryBinding(t *testing.T) {
	for _, path := range []string{"", "   "} {
		if _, err := Open(path, false); err == nil {
			t.Fatal("empty path accepted")
		}
	}
	dir := t.TempDir()
	a, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	for i, s := range []*Store{a, b} {
		go func() {
			<-start
			req := testRequest()
			if i == 1 {
				req.ID = "other"
			}
			_, err := s.Begin(req)
			done <- err
		}()
	}
	close(start)
	x, y := <-done, <-done
	if (x == nil) == (y == nil) {
		t.Fatal("expected exactly one owner of first commit")
	}
	s, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	records, err := s.Records()
	if err != nil || len(records) != 1 {
		t.Fatal("two writers left inconsistent history")
	}
	if err := os.Rename(dir, dir+".moved"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Rename(dir+".moved", dir) })
	if _, err := s.Begin(testRequest()); !errors.Is(err, ErrProtected) {
		t.Fatal("writer followed replaced directory")
	}
}

func TestIllegalTransitionWithMatchingCheckpoint(t *testing.T) {
	// Recompute the outer evidence on purpose: replay must still validate
	// the event itself, not only the bytes or adjacent version numbers.
	for _, tc := range []string{"repeat begin", "version jump", "mixed event", "early cleanup", "wrong receipt", "wrong sequence", "lost plan", "two refusals"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			req := testRequest()
			a := entry{Sequence: 1, ID: req.ID, Version: 1, Begin: &req}
			b := entry{Sequence: 2, ID: req.ID, Version: 2, Attempt: &Attempt{ID: "one", At: req.CreatedAt}}
			switch tc {
			case "repeat begin":
				b.Begin, b.Attempt = &req, nil
			case "version jump":
				b.Version = 3
			case "mixed event":
				b.End = &EndIntent{Reason: "user-ended", At: req.CreatedAt}
			case "early cleanup":
				b.Attempt = nil
				b.Clear = &ClearProof{At: req.CreatedAt, Reason: "trusted-terminal", BaseVersion: 1}
			case "wrong receipt":
				b.Attempt = nil
				b.Result = &StepResult{Index: 1, Kind: "todo.delete", Outcome: "accepted", At: req.CreatedAt, Operation: "o:1", EntityID: "todo-1", EntityVersion: "v1"}
			case "wrong sequence":
				b.Sequence = 3
			case "lost plan":
				req.Plan = Plan{NoPlan: true}
			case "two refusals":
				req.Plan = Plan{NoPlan: true}
				a.Rejected, a.Version = true, 0
				b = a
				b.Sequence = 2
			}
			var data []byte
			var head checkpoint
			for _, e := range []entry{a, b} {
				line, err := json.Marshal(e)
				if err != nil {
					t.Fatal(err)
				}
				line = append(line, '\n')
				head = head.next(line)
				data = append(data, line...)
			}
			encoded, err := json.Marshal(head)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, logName), data, 0600); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, headName), encoded, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err = Open(dir, false); !errors.Is(err, ErrProtected) {
				t.Fatal("trusted invalid event with matching digest")
			}
		})
	}
}

func TestVersionRangeAndEscapes(t *testing.T) {
	var v Version
	for _, bad := range []string{`"18446744073709551616"`, `"00"`, `"1e1"`, `"1.0"`, `"+1"`, `null`, `"\u0031"`, `" 1"`} {
		if err := json.Unmarshal([]byte(bad), &v); err == nil {
			t.Fatal("invalid decimal version accepted")
		}
	}
	for _, good := range []string{`"0"`, `"9007199254740993"`, `"18446744073709551615"`} {
		if err := json.Unmarshal([]byte(good), &v); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(v)
		if err != nil || string(data) != good {
			t.Fatal("lost version precision")
		}
	}
}

func TestSubmissionPriorHeadReadOnly(t *testing.T) {
	dir := t.TempDir()
	q := testRequest()
	line, err := json.Marshal(entry{Sequence: 1, ID: q.ID, Version: 1, Begin: &q})
	if err != nil {
		t.Fatal("fixture")
	}
	line = append(line, '\n')
	head := checkpoint{}.next(line)
	data, _ := json.Marshal(head)
	if os.WriteFile(filepath.Join(dir, logName), line, 0600) != nil || os.WriteFile(filepath.Join(dir, headName), data, 0600) != nil {
		t.Fatal("fixture")
	}
	s, err := Open(dir, true)
	if err != nil {
		t.Fatal("valid earlier checkpoint rejected")
	}
	first := filepath.Join(dir, firstName)
	if _, err := os.Lstat(first); !os.IsNotExist(err) {
		t.Fatal("open modified earlier journal")
	}
	if _, err = s.MarkMaybeSent(q.ID, Attempt{ID: "attempt", At: q.CreatedAt}); err != nil {
		t.Fatal("append")
	}
	if b, err := os.ReadFile(first); err != nil || string(b) != head.Digest {
		t.Fatal("did not bind original first row")
	}
	if _, err = Open(dir, false); err != nil {
		t.Fatal("cannot replay upgraded journal")
	}
}
