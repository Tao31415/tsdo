//go:build s50 && arm64

package e2e_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/model"
	"tsdo/internal/reminder"
)

// A fresh journal creates its first pending checkpoint by link and replaces
// it by rename. Deny unlink of just that destination, or of the intent after
// the stable checkpoint. No edits to either journal or the candidate.
func TestS50TerminalRecovery(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		for _, action := range []string{"reject", "end"} {
			for _, fault := range []string{"head", "pending"} {
				t.Run(lang+"/"+action+"/"+fault, func(t *testing.T) {
					r := s50CandidateReplica(t)
					c, err := core.Open(r.dir)
					s50Require(t, err == nil, "empty replica")
					r.legacy.NodeID = c.NodeID()
					path := func(suffix string) string { return filepath.Join(r.dir, "submissions."+suffix) }
					rules := "(deny file-write-unlink (literal " + strconv.Quote(path(fault)) + "))"
					r.startWithRules(t, false, rules)
					scope, err := r.client.Scope()
					s50Require(t, err == nil, "healthy initial scope")
					id := reminder.NewID()
					kind, route := model.KindListCreate, "/lists"
					fields := map[string]any{"name": "never-create"}
					state, version := control.StateEnded, control.Version(1)
					if action == "reject" {
						kind, route = model.KindTodoCreate, "/todos"
						fields = map[string]any{"title": "never-create", "list_id": "absent", "list_version": "unavailable"}
						state, version = control.StateRejected, 0
					}
					digest, err := control.RequestDigest(kind, "", "", fields)
					s50Require(t, err == nil, "original digest")
					post := func(end bool, status int, result string) {
						t.Helper()
						target, data := route, fields
						if end {
							target = "/submissions/" + id + "/end"
							data = map[string]any{"replica": scope.Replica, "generation": scope.Generation, "digest": digest, "version": "0", "confirm": true}
						}
						raw, err := json.Marshal(data)
						s50Require(t, err == nil, "encode request")
						req, err := http.NewRequestWithContext(t.Context(), "POST", r.client.Base+target, bytes.NewReader(raw))
						s50Require(t, err == nil, "bound request")
						req.Header.Set("Content-Type", "application/json")
						if !end {
							req.Header.Set("X-Tsdo-Submission-ID", id)
						}
						resp, err := r.client.HC.Do(req)
						s50Require(t, err == nil, "terminal request")
						defer resp.Body.Close()
						msg, err := io.ReadAll(resp.Body)
						if err != nil || resp.StatusCode != status || resp.Header.Get("X-Tsdo-Result") != result {
							t.Fatalf("unexpected terminal response HTTP %d, want %d", resp.StatusCode, status)
						}
						if status == 503 {
							s50Require(t, strings.TrimSpace(string(msg)) == "write_unverified", "premature terminal evidence")
						}
					}
					post(action == "end", 503, "")
					read := func(suffix string) []byte { return s50Read(t, path(suffix)) }
					line, head, intent, first := read("jsonl"), read("head"), read("pending"), read("first")
					s50Require(t, bytes.Count(line, []byte{'\n'}) == 1 && bytes.HasSuffix(line, []byte{'\n'}) &&
						bytes.Contains(line, []byte(id)) && bytes.Contains(intent, []byte(id)) &&
						!bytes.Contains(line, []byte("never-create")) && !bytes.Contains(intent, []byte("never-create")), "wrong durable boundary")
					s50Require(t, bytes.Equal(head, intent) == (fault == "head"), "wrong checkpoint phase")
					s50Require(t, r.server.Process.Kill() == nil && <-r.done != nil, "stop protected process")
					r.server, r.client = nil, nil
					r.start(t, false)
					health, err := r.client.GetHealth()
					s50Require(t, err == nil && health.Protection == "control" && health.Net.State == "offline", "ordinary startup granted writes")
					r.cli(t, lang, "", false, "add", "blocked")
					r.stop(t, false)
					review, err := core.ReviewRecovery(r.dir)
					s50Require(t, err == nil && review.ID == id && review.Outcome == state, "wrong recoverable result")
					r.cli(t, lang, "y\n", false, "maintenance", "recover-submissions")
					r.cli(t, lang, "y\n", true, "maintenance", "enter")
					r.cli(t, lang, "n\n", false, "maintenance", "recover-submissions")
					r.cli(t, lang, "", false, "maintenance", "exit")
					s50Require(t, bytes.Equal(intent, read("pending")) && bytes.Equal(head, read("head")) && bytes.Equal(line, read("jsonl")), "unapproved recovery")
					r.cli(t, lang, "y\n", true, "maintenance", "recover-submissions")
					r.cli(t, lang, "", true, "maintenance", "exit")
					_, err = os.Lstat(path("pending"))
					s50Require(t, os.IsNotExist(err) && bytes.Equal(head, read("head")) == (fault == "pending"), "unexpected checkpoint repair")
					r.start(t, false)
					item, err := r.client.Submission(id)
					s50Require(t, err == nil && item.State == state && item.Version == version && item.Plan.NoPlan &&
						item.Generation == scope.Generation && item.Digest == digest && !item.CanRetry(), "wrong recovered binding")
					r.cli(t, lang, "", true, "submissions", "show", id)
					post(false, 409, state)
					post(true, 200, state)
					if action == "reject" {
						fields["title"] = "different"
					} else {
						fields["name"] = "different"
					}
					post(false, 409, "")
					r.stop(t, false)
					c, err = core.Open(r.dir)
					s50Require(t, err == nil && len(c.Vector()) == 0 && bytes.Equal(line, read("jsonl")) &&
						bytes.Equal(first, read("first")), "late request created or replaced history")
				})
			}
		}
	}
}
