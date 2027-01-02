package tui

import (
	tea "charm.land/bubbletea/v2"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"tsdo/internal/api"
	"tsdo/internal/apiclient"
	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
	"tsdo/internal/reminder"
)

func TestSubmissionPanel(t *testing.T) {
	saved := i18n.Current()
	defer i18n.Init(string(saved))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		p := submissionPanel{view: "pending", serial: 7, pending: []reminder.Item{{Attempt: &reminder.Action{Kind: "send"}}}}
		p.row("one", "one")
		a := app{mode: modeHistory, history: p}
		next, _ := a.receivePanel(panelReply{panel: submissionPanel{view: "deleted", serial: 6}})
		if next.(app).history.view != "pending" {
			t.Fatal("stale response replaced selection")
		}
		next, _ = a.panelKey("x", "")
		v := next.(app).history.render(170, 20, "")
		if !strings.Contains(v.Content, i18n.T("sub.loss")) {
			t.Fatal("missing loss prompt")
		}
		a.history = submissionPanel{view: "history", serial: 9, detail: &apiclient.Progress{Record: control.Record{ID: "key", Plan: control.Plan{Version: 1, Normalization: 1, Steps: []control.PlanStep{{Kind: "todo.create"}}, Fields: map[string]bool{"notes": true}}, State: control.StateNotExecuted}}}
		next, _ = a.panelKey("r", "")
		if next.(app).history.inputs[0] != "notes" {
			t.Fatal("missing explicit field")
		}
		next, _ = next.(app).panelKey("paste", "\ufeffa\r\n")
		next, cmd := next.(app).panelKey("enter", "")
		if cmd != nil || next.(app).history.question != "" || next.(app).history.notice != i18n.T("sub.mismatch") {
			t.Fatal("digest mismatch did not stop retry")
		}
	}
}

func TestSubmissionTUIResume(t *testing.T) {
	dir := t.TempDir()
	c, err := core.Open(dir)
	if err != nil {
		t.Fatal("fixture")
	}
	c.Clock.Observe(model.HLC{Wall: time.Now().Add(time.Hour).UnixMilli()})
	h := httptest.NewServer(api.New(c, nil, "test", nil).LocalMux("old"))
	client := apiclient.New(h.URL + "/local/old")
	const notes = "\ufefftext\r\n"
	if _, err := client.CreateWithFields(map[string]any{"title": "original", "notes": notes}); err == nil {
		t.Fatal("expected clock refusal")
	}
	h.Close()
	c, err = core.Open(dir)
	if err != nil {
		t.Fatal("replay")
	}
	h = httptest.NewServer(api.New(c, nil, "test", nil).LocalMux("new"))
	defer h.Close()
	cl := apiclient.New(h.URL + "/local/new")
	cl.Reminders = &reminder.Store{Dir: filepath.Join(t.TempDir(), "pending"), ReplicaDir: dir}
	a := app{client: cl}
	m, cmd := a.loadPanel("history", nil, "")
	m, _ = m.(app).receivePanel(cmd().(panelReply))
	if len(m.(app).history.ids) != 1 {
		t.Fatal("lost history")
	}
	m, cmd = m.(app).panelKey("enter", "")
	m, _ = m.(app).receivePanel(cmd().(panelReply))
	path := filepath.Join(t.TempDir(), "sample.txt")
	if os.WriteFile(path, []byte(notes), 0600) != nil {
		t.Fatal("fixture file")
	}
	for _, key := range []struct{ k, v string }{{"r", ""}, {"ctrl+f", ""}, {"paste", path}, {"enter", ""}, {"paste", "original"}, {"enter", ""}} {
		m, cmd = m.(app).panelKey(key.k, key.v)
		if cmd != nil {
			t.Fatal("automatically retried before confirmation")
		}
	}
	if m.(app).history.question != "confirmRetry" {
		t.Fatal("missing confirmation")
	}
	_, cmd = m.(app).panelKey("y", "")
	reply := cmd().(panelReply)
	if reply.err != nil {
		t.Fatalf("retry failed %T", reply.err)
	}
	got := c.Store.Todos("", true)
	if len(got) != 1 || got[0].Str("notes") != notes {
		t.Fatal("raw field lost")
	}
}

func TestSubmissionPanelNavigation(t *testing.T) {
	prev := i18n.Current()
	defer i18n.Init(string(prev))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			scope := control.Scope{Replica: strings.Repeat("a", 64), Generation: strings.Repeat("b", 32)}
			var changed atomic.Bool
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/submissions/context":
					json.NewEncoder(w).Encode(scope)
				case "/submissions/history":
					page := control.Page[control.Summary]{}
					switch r.URL.Query().Get("cursor") {
					case "":
						page.Next = "page+2"
						for i := 0; i < 20; i++ {
							page.Entries = append(page.Entries, control.Summary{ID: fmt.Sprintf("%032x", i), Generation: scope.Generation, Version: 1, State: control.StateEnded, UpdatedAt: time.Unix(100, 0)})
						}
					case "page+2":
						if changed.Load() {
							http.Error(w, "submission_view_changed", 409)
							return
						}
						page.Entries = []control.Summary{{ID: fmt.Sprintf("%032x", 20), State: control.StateEnded, Generation: scope.Generation, Version: 1}}
					default:
						t.Error("unexpected cursor")
					}
					json.NewEncoder(w).Encode(page)
				default:
					t.Error("unexpected request")
					w.WriteHeader(404)
				}
			}))
			defer h.Close()
			cl := apiclient.New(h.URL)
			store := reminder.Store{Dir: filepath.Join(t.TempDir(), "pending")}
			cl.Reminders = &store
			a := app{client: cl, width: 60, height: 18}
			apply := func(m tea.Model, cmd tea.Cmd) {
				t.Helper()
				a = m.(app)
				for cmd != nil {
					m, cmd = a.receivePanel(cmd().(panelReply))
					a = m.(app)
				}
			}
			press := func(k string) { t.Helper(); apply(a.panelKey(k, "")) }
			apply(a.loadPanel("history", nil, ""))
			if len(a.history.ids) != 20 || !slices.IsSorted(a.history.ids) {
				t.Fatal("unstable tie order")
			}
			press("]")
			if len(a.history.ids) != 1 || !strings.Contains(a.history.render(100, 18, "").Content, i18n.T("sub.when")) || a.history.next != "" {
				t.Fatal("unknown time missing")
			}
			press("[")
			changed.Store(true)
			press("right")
			if len(a.history.ids) != 0 || a.history.notice != i18n.T("sub.refresh") {
				t.Fatal("stale page remained actionable")
			}
			press("g")
			if len(a.history.ids) != 20 || len(a.history.stack) != 0 {
				t.Fatal("refresh did not reset page")
			}
			b := reminder.Binding{Scope: scope, ID: reminder.NewID(), Digest: strings.Repeat("d", 64)}
			b.Generation = reminder.NewID()
			item, err := store.Prepare(b, "end", 1)
			if err != nil {
				t.Fatal("pending fixture")
			}
			press("p")
			press("e")
			if a.history.question != "" || a.history.notice != i18n.T("sub.other") {
				t.Fatal("end allowed on different generation")
			}
			press("enter")
			if a.history.view != "pending" {
				t.Fatal("followed foreign ID")
			}
			press("x")
			text := strings.ReplaceAll(a.history.render(60, 18, "").Content, "\n", "")
			if !strings.Contains(text, i18n.T("sub.loss")) {
				t.Error("clipped loss warning")
			}
			a.width = 30
			press("y")
			if a.history.question != "loss" {
				t.Fatal("confirmation accepted while warning clipped")
			}
			a.width = 60
			press("n")
			if xs, _ := store.List(); len(xs) != 1 {
				t.Fatal("cancel lost reminder")
			}
			press("m")
			if len(a.history.pending) != 0 {
				t.Error("mute left active reminder")
			}
			press("a")
			if len(a.history.pending) != 1 || !a.history.pending[0].Muted {
				t.Fatal("muted item unavailable")
			}
			press("x")
			if _, err := store.Mark(item); err != nil {
				t.Fatal("mark")
			}
			press("y")
			if xs, _ := store.List(); len(xs) != 1 || xs[0].Action().Phase != control.StateMaybeSent {
				t.Fatal("stale confirmation cleared changed action")
			}
			press("g")
			press("x")
			press("y")
			if xs, _ := store.List(); len(xs) != 0 {
				t.Fatal("fresh confirmation did not clear")
			}
		})
	}
}

func TestSubmissionPanelRetired(t *testing.T) {
	original := i18n.Current()
	defer i18n.Init(string(original))
	id, gen := strings.Repeat("a", 32), strings.Repeat("e", 32)
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/submissions/history":
				json.NewEncoder(w).Encode(control.Page[control.Summary]{Entries: []control.Summary{{ID: id, Generation: gen, State: control.StateUnknown, ReadOnly: true}}, Gaps: []control.Gap{{Generation: gen, After: 1}}})
			case r.URL.Path == "/submissions/"+id && r.URL.Query().Get("generation") == gen:
				json.NewEncoder(w).Encode(apiclient.Progress{Record: control.Record{Digest: strings.Repeat("d", 64), ID: id, Generation: gen, State: control.StateUnknown}, ReadOnly: true})
			default:
				t.Error("wrong generation or unexpected request")
				w.WriteHeader(400)
			}
		}))
		a := app{client: apiclient.New(h.URL)}
		next, cmd := a.loadPanel("history", nil, "")
		next, _ = next.(app).receivePanel(cmd().(panelReply))
		a = next.(app)
		if len(a.history.rows) != 2 || !strings.Contains(a.history.rows[0], i18n.T("sub.retired")) || !strings.Contains(a.history.rows[1], gen) {
			t.Fatal("missing gap or generation")
		}
		next, cmd = a.panelKey("enter", "")
		next, _ = next.(app).receivePanel(cmd().(panelReply))
		a = next.(app)
		if a.history.detail == nil || !a.history.detail.ReadOnly || !strings.Contains(a.history.render(90, 18, "").Content, i18n.T("sub.unverified")) {
			t.Fatal("missing retired detail")
		}
		for _, key := range []string{"e", "r"} {
			next, cmd = a.panelKey(key, "")
			if cmd != nil || next.(app).history.question != "" {
				t.Fatal("old submission action")
			}
		}
		h.Close()
	}
}

func TestSubmissionLossShowsBothActions(t *testing.T) {
	prev := i18n.Current()
	defer i18n.Init(string(prev))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		x := reminder.Item{
			Binding: reminder.Binding{ID: strings.Repeat("1", 32), Scope: control.Scope{Generation: strings.Repeat("2", 32)}},
			Attempt: &reminder.Action{Kind: "retry", Phase: "maybe_sent"},
			End:     &reminder.Action{Kind: "end", Phase: "prepared"},
		}
		p := submissionPanel{view: "pending", pending: []reminder.Item{x}, question: "loss"}
		shown := p.render(44, 18, "").Content
		for _, want := range []string{x.ID, x.Generation, i18n.T("sub.maybe_sent"), i18n.T("sub.prepared")} {
			if !strings.Contains(shown, want) {
				t.Errorf("%s: incomplete action summary", lang)
			}
		}
		a := app{mode: modeHistory, history: p, width: 140, height: 4}
		if _, cmd := a.panelKey("y", ""); cmd != nil {
			t.Errorf("%s: confirmed without complete action summary", lang)
		}
	}
}
