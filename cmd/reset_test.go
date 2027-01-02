package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
	"tsdo/internal/proc"
)

func TestResetSubmissionsCommand(t *testing.T) {
	old := i18n.Current()
	defer i18n.Init(string(old))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			cfg, c, _, binding := lossFixture(t)
			cfg.Lang = lang
			dir := cfg.StateDir
			id := binding.ID
			if _, err := c.EndSubmission(core.Submission{Scope: c.Scope(), ID: strings.Repeat("5", 32), Digest: binding.Digest}); err != nil {
				t.Fatal("initial end")
			}
			f := map[string]any{"name": "first"}
			s := core.Submission{Scope: c.Scope(), ID: id, Digest: binding.Digest, Mutation: core.Mutation{Kind: model.KindListCreate, Target: "first", Fields: f, Input: f}}
			if _, _, err := c.Submit(s); err != nil {
				t.Fatal("initial write")
			}
			head := filepath.Join(dir, "submissions.head")
			if os.WriteFile(head, []byte("{"), 0600) != nil {
				t.Fatal("damage fixture")
			}
			if _, err := maintenance(cfg, "reset-submissions"); err == nil {
				t.Fatal("reset outside maintenance")
			}
			if _, err := maintenance(cfg, "enter"); err != nil {
				t.Fatal("enter")
			}
			for _, args := range [][]string{{}, {"--yes"}, {"--resume"}, {"--resume=false"}, {"--resume", "--resume"}} {
				if _, err := offlineCommand(cfg, strings.NewReader("no\n"), append([]string{"maintenance", "reset-submissions"}, args...)...); err == nil {
					t.Fatal("unconfirmed reset")
				}
			}
			if _, err := offlineCommand(cfg, beforeConfirmation(func() { os.WriteFile(head, []byte("{{"), 0600) }), "maintenance", "reset-submissions"); err == nil {
				t.Fatal("inherited old consent")
			}
			if _, err := os.Stat(filepath.Join(dir, "generations.json")); !os.IsNotExist(err) {
				t.Fatal("premature intent")
			}
			out, err := maintenance(cfg, "reset-submissions")
			if err != nil || !strings.Contains(out, i18n.T("cli.maintenance.reset")) || !strings.Contains(out, binding.Generation) || !strings.Contains(out, i18n.T("cli.maintenance.resetDone")) {
				t.Fatal("missing confirmation or activation")
			}
			if _, err := core.Open(dir); err == nil {
				t.Fatal("reset released maintenance")
			}
			if _, err := offlineCommand(cfg, strings.NewReader(""), "maintenance", "reset-submissions", "--resume"); err != nil {
				t.Fatal("lost completion")
			}
			if _, err := maintenance(cfg, "exit"); err != nil {
				t.Fatal("exit")
			}
			cl, live, stop := startLocal(t, dir)
			defer stop()
			live.Lang = lang
			current, e := cl.Scope()
			if e != nil || current.Generation == binding.Generation || current.Replica != binding.Replica {
				t.Fatal("scope")
			}
			payload := map[string]any{"name": "new"}
			digest, _ := control.RequestDigest(model.KindListCreate, "", "", payload)
			request := func(method, path string, body any, want int) {
				t.Helper()
				var input io.Reader
				if body != nil {
					b, _ := json.Marshal(body)
					input = bytes.NewReader(b)
				}
				req, _ := http.NewRequest(method, cl.Base+path, input)
				if method == "POST" {
					req.Header.Set("Content-Type", "application/json")
					if path == "/lists" {
						req.Header.Set("X-Tsdo-Submission-ID", id)
					}
				}
				res, e := http.DefaultClient.Do(req)
				if e != nil {
					t.Fatal("request")
				}
				defer res.Body.Close()
				data, _ := io.ReadAll(res.Body)
				if res.StatusCode != want {
					t.Fatalf("unexpected status %d wanted %d", res.StatusCode, want)
				}
				if method == "GET" && (bytes.Contains(data, []byte(`"name":"first"`)) || res.Header.Get("Cache-Control") != "no-store") {
					t.Fatal("history confidentiality")
				}
			}
			send := map[string]any{"id": id, "replica": current.Replica, "generation": binding.Generation, "digest": digest, "kind": "list.create", "fields": payload, "confirm": true}
			request("POST", "/submissions", send, 409)
			request("POST", "/lists", payload, 409)
			send["generation"] = current.Generation
			request("POST", "/submissions", send, 201)
			path := "/submissions/" + id
			request("GET", path, nil, 409)
			request("GET", path+"?generation="+binding.Generation, nil, 200)
			for _, suffix := range []string{"?generation=", "?generation=short", "?generation=" + binding.Generation + "&generation=" + current.Generation, "?extra=1"} {
				request("GET", path+suffix, nil, 400)
			}
			request("GET", "/submissions/"+strings.Repeat("1", 32)+"?generation="+binding.Generation, nil, 409)
			request("GET", "/submissions/"+strings.Repeat("1", 32)+"?generation="+current.Generation, nil, 404)
			for _, method := range []string{"end", "retry"} {
				request("POST", path+"/"+method, map[string]any{"replica": binding.Replica, "generation": binding.Generation, "digest": binding.Digest, "version": "1", "confirm": true}, 409)
			}
			hist, e := cl.History("")
			if e != nil || len(hist.Entries) != 3 || len(hist.Gaps) != 1 || hist.Gaps[0].Generation != binding.Generation || hist.Gaps[0].After != 1 {
				t.Fatal("history")
			}
			p, e := cl.SubmissionAt(id, binding.Generation)
			if e != nil || !p.ReadOnly || p.CanRetry() || p.Completed() != 1 || p.State != control.StateUnknown {
				t.Fatal("old progress")
			}
			if _, e = cl.End(p.Record); e == nil {
				t.Fatal("go client ended retired record")
			}
			check := func(fail bool, args ...string) string {
				t.Helper()
				out, e := offlineCommand(live, strings.NewReader("y\n"), append([]string{"submissions"}, args...)...)
				if (e != nil) != fail {
					t.Fatal("unexpected CLI result")
				}
				return out
			}
			if !strings.Contains(check(false), i18n.T("sub.gap", binding.Generation, 1)) {
				t.Fatal("missing gap")
			}
			check(true, "show", id)
			check(true, "show", id, "--generation=")
			check(true, "show", id, "--generation", binding.Generation, "--generation", binding.Generation)
			check(true, "end", id, "--generation", binding.Generation)
			check(true, "retry", id+"@"+binding.Generation)
			if !strings.Contains(check(false, "show", id, "--generation", binding.Generation), i18n.T("sub.retired")) || strings.Contains(check(false, "show", id+"@"+current.Generation), i18n.T("sub.retired")) {
				t.Fatal("wrong detail")
			}
			check(false, "show", id+"@"+binding.Generation)
			check(false)
			stop()
			uninstall, e := proc.PrepareUninstall(context.Background(), dir, live.LocalURL(), false)
			if e != nil || len(uninstall.Loss().Server) != 1 || len(uninstall.Loss().Gaps) != 1 || !uninstall.Loss().NeedsConfirmation() {
				t.Fatal("retired loss not counted")
			}
			if out, e := uninstallCLI(t, live, lang, "", "--yes"); e == nil || !strings.Contains(out, binding.Generation) {
				t.Fatal("ordinary yes waived loss")
			}
			if _, e = uninstallCLI(t, live, lang, "y\n", "--yes"); e != nil {
				t.Fatal("confirmed deletion refused")
			}
			if _, e = os.Lstat(dir); !os.IsNotExist(e) {
				t.Fatal("isolated replica still present")
			}
		})
	}
}
