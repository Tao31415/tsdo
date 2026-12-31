package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func TestMigrationPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		for _, host := range []bool{false, true} {
			step := "confirm"
			v := group.Status{State: group.Active, Role: "member", CanMigrate: !host, CanHostMigration: host}
			if host {
				step = "approve"
				v.Role = group.Admin
			}
			m := &group.MigrationStatus{ID: "window", Request: "request", Member: strings.Repeat("a", 64), Source: strings.Repeat("b", 32), Target: strings.Repeat("c", 32)}
			calls := make(chan string, 3)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var q map[string]any
				if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&q) != nil || q["id"] != "window" || q["request"] != "request" ||
					(r.URL.Path != "/group/migration/cancel" && q["confirm"] != true) {
					t.Error("wrong selection")
				}
				calls <- r.URL.Path
				json.NewEncoder(w).Encode(v)
			}))
			appUI := app{client: apiclient.New(server.URL), mode: modeDevices, width: 60, height: 18, devices: devicePanel{view: v}}
			press := func(key, text string) {
				model, cmd := appUI.handleDeviceKey(key, text)
				if cmd != nil {
					model, _ = model.Update(cmd())
				}
				appUI = model.(app)
			}
			if !strings.Contains(appUI.View().Content, "[m]") {
				t.Fatal("no entry")
			}
			if !host {
				press("m", "")
				press("", "test-only-private-input")
				if strings.Contains(appUI.View().Content, "test-only-private-input") {
					t.Fatal("echoed input")
				}
				press("esc", "")
				if appUI.devices.joinInput != nil || appUI.devices.migrating {
					t.Fatal("input not cleared")
				}
			}
			appUI.devices.view.Migration = m
			m.Approved, m.ExpiresAt = true, time.Now().Add(group.InvitationTTL)
			if !strings.Contains(appUI.View().Content, apiclient.MigrationDeadline(m)) {
				t.Fatal("missing grant deadline")
			}
			if host {
				press("a", "")
				if appUI.devices.confirm || len(calls) != 0 {
					t.Fatal("second approval enabled")
				}
				m.Approved = false
			} else if !strings.Contains(appUI.View().Content, "[a]") {
				t.Fatal("approved applicant cannot confirm")
			}
			press("a", "")
			content := appUI.View().Content
			clean := regexp.MustCompile("\x1b\\[[0-9;]*m|│|\\s")
			plain := clean.ReplaceAllString(content, "")
			if lipgloss.Width(content) > 60 || lipgloss.Height(content) > 18 ||
				!strings.Contains(plain, clean.ReplaceAllString(apiclient.MigrationPrompt(m, host), "")) {
				t.Fatal("clipped migration warning", lang, step)
			}
			appUI.height = 8
			press("y", "")
			if len(calls) != 0 || !appUI.devices.confirm {
				t.Fatal("confirmed with clipped warning")
			}
			press("esc", "")
			if len(calls) != 0 || appUI.devices.confirm {
				t.Fatal("escape submitted")
			}
			appUI.height = 18
			press("a", "")
			press("y", "")
			if len(calls) != 1 || <-calls != "/group/migration/"+step {
				t.Fatal("wrong confirmation")
			}
			appUI.devices.view.Migration = m
			press("z", "")
			if len(calls) != 1 || <-calls != "/group/migration/cancel" {
				t.Fatal("wrong cancellation")
			}
			server.Close()
		}
	}
}

func TestMigrationRecoveryPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		id := strings.Repeat("d", 64)
		old := group.Status{State: group.Independent, MigrationPending: true, PendingJoin: id, PreviousGroup: true}
		left := group.Status{State: group.Independent, CanMigrate: true, Left: true, PreviousGroup: true, MigrationResidual: id}
		requests := make(chan string, 4)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || r.Method != "POST" || body["confirm"] != true {
				t.Error("wrong action")
			}
			requests <- r.URL.Path
			if r.URL.Path == "/group/join/cancel" {
				if body["pending_join"] != id {
					t.Error("wrong application")
				}
			} else if body["replace"] != id || body["request"] != "request" || body["id"] != "window" {
				t.Error("target omitted")
			}
			json.NewEncoder(w).Encode(left)
		}))
		ui := app{client: apiclient.New(srv.URL), mode: modeDevices, width: 60, height: 18, devices: devicePanel{view: old}}
		press := func(k string) {
			m, cmd := ui.handleDeviceKey(k, "")
			if cmd != nil {
				m, _ = m.Update(cmd())
			}
			ui = m.(app)
		}
		clean := regexp.MustCompile("\x1b\\[[0-9;]*m|│|\\s")
		expect := func(parts ...string) {
			t.Helper()
			view := ui.View().Content
			if lipgloss.Width(view) > ui.width || lipgloss.Height(view) > ui.height {
				t.Fatal("panel overflow", lang)
			}
			for i, part := range parts {
				if !strings.Contains(clean.ReplaceAllString(view, ""), clean.ReplaceAllString(part, "")) {
					t.Fatal("missing recovery prompt", lang, i)
				}
			}
		}
		expect(i18n.T("migration.pending"), "[u]", i18n.T("migration.resume"), "[x]")
		press("x")
		expect(i18n.T("migration.cancelPending"))
		press("esc")
		if len(requests) != 0 {
			t.Fatal("escape submitted cancellation")
		}
		press("x")
		press("y")
		if len(requests) != 1 || <-requests != "/group/join/cancel" {
			t.Fatal("wrong cancellation")
		}
		expect(i18n.T("migration.residual", id), "[m]")
		for _, host := range []bool{true, false} {
			m := &group.MigrationStatus{ID: "window", Request: "request", Source: strings.Repeat("a", 32), Target: strings.Repeat("b", 32), Member: strings.Repeat("c", 64), Replace: id}
			ui.devices = devicePanel{view: group.Status{CanHostMigration: host, CanMigrate: !host, Migration: m}}
			step := "confirm"
			if host {
				step = "approve"
				expect("[x]", i18n.T("migration.replace"), id)
				press("a")
				if ui.devices.confirm {
					t.Fatal("ordinary approval accepted")
				}
				press("x")
			} else {
				press("a")
			}
			expect(apiclient.MigrationPrompt(m, host))
			press("y")
			if len(requests) != 1 || <-requests != "/group/migration/"+step {
				t.Fatal("missing explicit selection")
			}
		}
		srv.Close()
	}
}
