package tui

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
	"tsdo/internal/reminder"
)

func inputFixture() app {
	return app{lists: []*model.Entity{{ID: "A", EntityVersion: "a", Fields: map[string]any{"name": "Inbox"}}, {ID: "B", EntityVersion: "b", Fields: map[string]any{"name": "Inbox"}}}, todos: []*model.Entity{
		{ID: "one", EntityVersion: "one-v", Assignment: "active", ListVersion: "a", Fields: map[string]any{"list_id": "A", "title": "first"}},
		{ID: "two", EntityVersion: "two-v", Assignment: "active", ListVersion: "a", Fields: map[string]any{"list_id": "A", "title": "second"}},
	}}
}

func inputKey(a app, key rune) app {
	m, _ := a.handleKey(tea.KeyPressMsg{Code: key, Text: string(key)})
	return m.(app)
}

func refresh(a app, lists, todos []*model.Entity) app {
	m, _ := a.Update(dataMsg{lists: lists, todos: todos})
	return m.(app)
}

func TestInputTUIIdentity(t *testing.T) {
	a := inputFixture()
	a = refresh(a, []*model.Entity{a.lists[1], a.lists[0]}, []*model.Entity{a.todos[1], a.todos[0]})
	if a.currentListID() != "A" || a.currentTodo() == nil || a.currentTodo().ID != "one" {
		t.Fatal("refresh followed row index")
	}
	a = refresh(a, a.lists, a.todos[:1])
	if a.currentTodo() != nil {
		t.Fatal("lost selection reassigned")
	}
	a = inputKey(a, 'j')
	if a.currentTodo() == nil || a.currentTodo().ID != "two" {
		t.Fatal("cannot select after loss")
	}
}

func TestInputTUIDraft(t *testing.T) {
	for _, key := range []rune{'a', 'e', 'd'} {
		a := inputKey(inputFixture(), key)
		if key != 'd' {
			a.input = []rune("draft")
		}
		a = refresh(a, a.lists[1:], nil)
		var m tea.Model
		var cmd tea.Cmd
		if key == 'd' {
			m, cmd = a.handleKey(tea.KeyPressMsg{Code: 'y', Text: "y"})
		} else {
			m, cmd = a.handleInputKey(tea.KeyPressMsg{}, "enter")
		}
		next := m.(app)
		if cmd != nil || next.mode != a.mode || string(next.input) != string(a.input) {
			t.Errorf("lost target submitted or discarded %c", key)
		}
	}
	a := inputKey(inputFixture(), 'e')
	if _, cmd := a.handleInputKey(tea.KeyPressMsg{}, "enter"); cmd != nil {
		t.Fatal("unchanged edit sent a request")
	}
}

func TestInputTUIFileAndFailure(t *testing.T) {
	prev := i18n.Current()
	t.Cleanup(func() { i18n.Init(string(prev)) })
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		for _, mode := range []rune{'e', 'a'} {
			var got map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if json.NewDecoder(r.Body).Decode(&got) != nil || len(r.Header.Get("X-Tsdo-Submission-ID")) != 32 {
					t.Error("incomplete request")
				}
				http.Error(w, "target_changed", 409)
			}))
			a := inputFixture()
			a.client = apiclient.New(server.URL)
			a = inputKey(a, mode)
			sample := "\ufefftext\r\nx\u2028\x00\n"
			file := filepath.Join(t.TempDir(), "text")
			if os.WriteFile(file, []byte(sample), 0600) != nil {
				t.Fatal("fixture")
			}
			for _, key := range []string{"ctrl+f", "ctrl+n"} {
				m, _ := a.handleInputKey(tea.KeyPressMsg{}, key)
				m, _ = m.(app).Update(tea.PasteMsg{Content: file})
				m, _ = m.(app).handleInputKey(tea.KeyPressMsg{}, "enter")
				a = m.(app)
				if a.draft.path != "" || !strings.Contains(a.View().Content, "\\ufeff") || !strings.Contains(a.View().Content, "\\r\\n") {
					t.Error("file preview lost escapes")
				}
			}
			m, cmd := a.handleInputKey(tea.KeyPressMsg{}, "enter")
			if cmd == nil || !m.(app).saving {
				t.Fatal("did not start sending")
			}
			if _, again := m.(app).handleInputKey(tea.KeyPressMsg{}, "enter"); again != nil {
				t.Fatal("concurrent submit")
			}
			result := cmd()
			server.Close()
			m, _ = m.(app).Update(result)
			a = m.(app)
			if string(a.input) != sample || a.draft.notes == nil || *a.draft.notes != sample || a.err == nil || a.err.Error() != i18n.T("api.target_changed") || got["title"] != strings.TrimSpace(sample) || got["notes"] != sample {
				t.Fatal("failed request changed input")
			}
			if _, again := a.handleInputKey(tea.KeyPressMsg{}, "enter"); again != nil {
				t.Fatal("stale input retried")
			}
		}
	}
}

func TestInputTUICorrectLocalSize(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "unexpected send", 500)
	}))
	defer server.Close()
	for _, key := range []rune{'a', 'e', 'A'} {
		a := inputKey(inputFixture(), key)
		a.client = apiclient.New(server.URL)
		a.client.Reminders = &reminder.Store{Dir: filepath.Join(t.TempDir(), "client")}
		a.input = []rune(strings.Repeat("x", 1<<20))
		m, cmd := a.submitDraft()
		if cmd == nil {
			t.Fatal("validation did not start")
		}
		m, _ = m.(app).Update(cmd())
		a = m.(app)
		if a.err == nil || !strings.Contains(a.err.Error(), "1 MiB") || a.saving || len(a.input) != 1<<20 {
			t.Fatal("missing size warning or draft")
		}
		if _, err := os.Stat(a.client.Reminders.Dir); !os.IsNotExist(err) || requests.Load() != 0 {
			t.Fatal("local refusal reached storage or network")
		}
		a.input = []rune("corrected")
		if _, cmd := a.submitDraft(); cmd == nil {
			t.Errorf("local validation locked draft %c", key)
		}
		// An error with identical text received after dispatch cannot
		// grant permission to send again.
		remote, _ := a.Update(draftErrMsg{errors.New(i18n.T("api.request_size"))})
		if _, cmd := remote.(app).submitDraft(); cmd != nil {
			t.Fatal("remote size response allowed a second write")
		}
		if key != 'A' {
			a.lists[0] = &model.Entity{ID: "A", EntityVersion: "changed"}
			if key == 'e' {
				a.todos[0] = &model.Entity{ID: "one", EntityVersion: "changed"}
			}
			if _, cmd := a.submitDraft(); cmd != nil {
				t.Fatal("correction ignored changed target")
			}
		}
	}
}

func TestInputTUIMoveAndVisibility(t *testing.T) {
	a := inputFixture()
	orphan := &model.Entity{ID: "orphan", Assignment: "missing", EntityVersion: "old", Fields: map[string]any{"title": "lost", "list_id": "not-here", "notes": "searchable"}}
	a.todos = append(a.todos, orphan)
	a = inputKey(a, 'u')
	if a.currentTodo() != orphan || a.listCounts()[""] != 1 {
		t.Fatal("missing orphan")
	}
	a.filter = "searchable"
	a = refresh(a, nil, a.todos)
	if a.currentTodo() != orphan || !a.unassigned {
		t.Fatal("unassigned view lost when no lists remain")
	}
	b := inputKey(a, 'a')
	b.input = []rune("draft")
	if _, cmd := b.handleInputKey(tea.KeyPressMsg{}, "enter"); cmd != nil {
		t.Fatal("added to virtual view")
	}
	a = refresh(a, inputFixture().lists, a.todos)
	a = inputKey(a, 'm')
	target := a.draft.list
	if target == nil {
		t.Fatal("no selection")
	}
	a = refresh(a, []*model.Entity{a.lists[1], a.lists[0]}, a.todos)
	if target != a.draft.list || !a.draftValid() {
		t.Fatal("destination changed on reorder")
	}
	late := orphan.Clone()
	late.Assignment = "active"
	a = refresh(a, a.lists, []*model.Entity{late})
	if _, cmd := a.handleInputKey(tea.KeyPressMsg{}, "enter"); cmd != nil {
		t.Fatal("original list arrived during move")
	}
}

func TestInputTUILateFetch(t *testing.T) {
	a := inputFixture()
	a.revision = new(atomic.Uint64)
	a.revision.Store(2)
	m, _ := a.Update(dataMsg{revision: 2, lists: a.lists, todos: a.todos})
	m, _ = m.(app).Update(dataMsg{revision: 1})
	if m.(app).currentTodo() == nil {
		t.Fatal("old response replaced current selection")
	}
	m, _ = m.(app).Update(fetchErrMsg{revision: 1, err: io.EOF})
	if m.(app).err != nil {
		t.Fatal("old error replaced current selection")
	}
}

func TestInputStreamDiscardsLargeSnapshot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "event: snapshot\ndata: "+strings.Repeat("x", 2<<20)+"\n\nevent: op\ndata: {}\n\n")
	}))
	defer srv.Close()
	stream := newEventStream(srv.URL)
	for _, want := range []string{"snapshot", "op"} {
		got, err := stream.Next()
		if err != nil || got != want {
			t.Fatalf("failed to read %s after large payload", want)
		}
	}
	if _, err := stream.Next(); err != io.EOF {
		t.Error("stream did not close")
	}
}

func TestInputTUIInboxChanges(t *testing.T) {
	lists := inputFixture().lists
	a := refresh(app{}, lists[:1], nil)
	if !a.implicitInbox || a.currentListID() != "A" {
		t.Fatal("unique default not selected")
	}
	a = inputKey(a, 'a')
	a.input = []rune("draft")
	a = refresh(a, lists, nil)
	if _, cmd := a.handleInputKey(tea.KeyPressMsg{}, "enter"); cmd != nil || string(a.input) != "draft" {
		t.Fatal("implicit changed selection submitted")
	}
	m, _ := a.handleInputKey(tea.KeyPressMsg{}, "tab")
	a = m.(app)
	if a.draft.list == nil || a.draft.defaultInbox || !a.draftValid() {
		t.Fatal("explicit selection not bound")
	}
	original := a.draft.list.ID
	a = refresh(a, []*model.Entity{lists[1], lists[0]}, nil)
	if !a.draftValid() || a.draft.list.ID != original {
		t.Fatal("explicit selection became ambiguous")
	}
}

func TestInputTUIEmptyFirstAdd(t *testing.T) {
	a := refresh(app{}, nil, nil)
	a = inputKey(a, 'a')
	if !a.draftValid() {
		t.Fatal("new Inbox unavailable")
	}
	m, _ := a.Update(mutDoneMsg{draft: true, createdIn: "A"})
	a = refresh(m.(app), inputFixture().lists, inputFixture().todos)
	if a.currentListID() != "A" {
		t.Fatal("new todo not discoverable")
	}
}

func TestOfflineProtectionPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"zh", "en"} {
		i18n.Init(lang)
		a := inputFixture()
		a.health.Protection = "upgradeRequired"
		a.width, a.height = 80, 22
		if !strings.Contains(a.View().Content, "upgrade-format") {
			t.Fatal("missing upgrade guidance")
		}
		for _, key := range "aAedm 0123" {
			next, action := a.handleKey(tea.KeyPressMsg{Code: key, Text: string(key)})
			if action != nil || next.(app).mode != modeBrowse {
				t.Fatal("read-only edit")
			}
		}
		a.health.Protection = "history"
		if !strings.Contains(a.View().Content, "doctor") {
			t.Fatal("missing recovery guidance")
		}
	}
}

func TestOfflineHistoryAndOpenDraft(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		a := inputFixture()
		a.width, a.height = 96, 18
		a.mode = modeHistory
		a.history = submissionPanel{view: "deleted", destination: -1}
		a.health.Protection = "upgradeRequired"
		if v := a.View().Content; !strings.Contains(v, "upgrade-format") || strings.Contains(v, i18n.T("sub.help")) {
			t.Error("protected history advertises pending or submission actions")
		}
		a.history.deleted = &apiclient.TodoDetail{Todo: a.todos[0], Deletion: "original"}
		if v := a.View().Content; !strings.Contains(v, "upgrade-format") || strings.Contains(v, i18n.T("sub.restore")) {
			t.Error("protected details advertise restore")
		}
		a.health.Protection = "history"
		if !strings.Contains(a.View().Content, "doctor") {
			t.Error("offline detail lost recovery guidance")
		}
		for _, key := range []rune{'r', 'n', 'p', 'h', 'y'} {
			next, action := a.handleKey(tea.KeyPressMsg{Code: key, Text: string(key)})
			if action != nil || next.(app).history.question != "" {
				t.Error("protected panel issued an action")
			}
		}
		// A service can enter protection while the user is confirming a draft.
		for _, m := range []mode{modeConfirmDelete, modeEdit, modeAdd, modeMove, modeAddList} {
			a = inputFixture()
			a.beginDraft(m, a.todos[0])
			a.input = []rune("kept in memory")
			a.health.Protection = "history"
			key := tea.KeyPressMsg{Code: tea.KeyEnter}
			if m == modeConfirmDelete {
				key = tea.KeyPressMsg{Code: 'y', Text: "y"}
			}
			next, action := a.handleKey(key)
			if action != nil || next.(app).mode != m || string(next.(app).input) != string(a.input) {
				t.Error("protected draft advanced")
			}
			next, action = a.handleKey(tea.KeyPressMsg{Code: tea.KeyEsc})
			if action != nil || next.(app).mode != modeBrowse {
				t.Error("protected draft cannot be dismissed")
			}
		}
	}
}

func TestOfflineDevicesAndPendingConfirmation(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		a := inputFixture()
		a.health.Protection = "history"
		a.mode = modeDevices
		a.devices.view.State = "independent"
		a.refreshData(dataMsg{lists: a.lists, todos: a.todos})
		if view := a.View().Content; !strings.Contains(view, "doctor") || strings.Contains(view, "[j]") || strings.Contains(view, "[c]") {
			t.Error("stale group actions displayed")
		}
		next, cmd := a.handleKey(tea.KeyPressMsg{Code: 'j', Text: "j"})
		if cmd != nil || next.(app).devices.joining {
			t.Error("navigation started pairing")
		}
		a.mode = modeHistory
		a.history = submissionPanel{view: "deleted", question: "confirmRestore"}
		next, cmd = a.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd != nil || next.(app).history.question != "confirmRestore" {
			t.Error("late key reached old confirmation")
		}
	}
}
