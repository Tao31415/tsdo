package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func TestNearbyPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			w := group.Nearby{ID: strings.Repeat("a", 32), Request: strings.Repeat("b", 32), Code: "01234567", ExpiresAt: time.Now().Add(5 * time.Minute)}
			admin := group.Status{State: group.Active, Role: group.Admin, Members: []group.Member{{ID: "a"}}, Nearby: &w}
			applicant := group.Status{State: group.Independent, Nearby: &w}
			ids := []string{strings.Repeat("c", 32), w.ID}
			actions := make(chan string, 5)
			h := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&body) != nil {
					t.Error("unexpected request")
					return
				}
				actions <- r.URL.Path
				switch r.URL.Path {
				case "/group/nearby/browse":
					json.NewEncoder(rw).Encode(ids)
				case "/group/nearby/apply":
					if body["id"] != w.ID || body["confirm"] != true {
						t.Error("wrong selection")
					}
					json.NewEncoder(rw).Encode(applicant)
				case "/group/nearby/cancel":
					if body["id"] != w.ID || body["request"] != w.Request {
						t.Error("stale cancellation")
					}
					json.NewEncoder(rw).Encode(group.Status{State: group.Independent})
				case "/group/approve":
					if body["id"] != w.ID || body["request"] != w.Request || body["code"] != w.Code || body["confirm"] != true {
						t.Error("not bound to comparison")
					}
					approved := w
					approved.Approved = true
					view := admin
					view.Nearby = &approved
					json.NewEncoder(rw).Encode(view)
				default:
					t.Error("unexpected action")
				}
			}))
			defer h.Close()
			ui := app{client: apiclient.New(h.URL), width: 60, height: 18, mode: modeDevices, devices: devicePanel{view: group.Status{State: group.Independent}}}
			press := func(key string) {
				t.Helper()
				m, cmd := ui.handleDeviceKey(key, "")
				if cmd != nil {
					m, _ = m.Update(cmd())
				}
				ui = m.(app)
			}
			check := func(want ...string) {
				t.Helper()
				s := ui.View().Content
				if lipgloss.Width(s) > 60 || lipgloss.Height(s) > 18 {
					t.Fatal("overflow")
				}
				for _, text := range want {
					if !strings.Contains(s, text) {
						t.Errorf("missing %q", text)
					}
				}
			}
			machines := "machine information"
			if lang == "zh" {
				machines = "机器信息"
			}
			check(i18n.T("near.find"))
			press("n")
			check(ids[0][:12], ids[1][:12], machines)
			press("down")
			press("enter")
			check(w.Code, machines, "[z]")
			press("a")
			if ui.devices.approving {
				t.Fatal("applicant approval enabled")
			}
			press("z")
			check(i18n.T("near.closed"))
			ui.devices = devicePanel{view: admin}
			check(w.Code, machines, "[a]", "[z]")
			press("a")
			check("[y/N]")
			m, _ := ui.Update(eventMsg{typ: "group"})
			ui = m.(app)
			if !ui.devices.approving || ui.devices.busy {
				t.Fatal("confirmation overwritten by SSE")
			}
			press("y")
			check(i18n.T("near.approved"))
			for _, path := range []string{"/group/nearby/browse", "/group/nearby/apply", "/group/nearby/cancel", "/group/approve"} {
				select {
				case got := <-actions:
					if got != path {
						t.Fatal("wrong action")
					}
				default:
					t.Fatal("missing action")
				}
			}
		})
	}
}

func TestReplacementPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			target := strings.Repeat("a", 64)
			admin := group.Status{State: group.Active, Role: group.Admin, ID: "group", Version: 3, MemberID: "admin",
				Members: []group.Member{{ID: "admin", Role: group.Admin}, {ID: "aaaaaaaa1", Role: "member", Node: "one"}, {ID: target, Role: "member", Node: "two"}}}
			window := group.Nearby{ID: strings.Repeat("c", 32), Request: "request", Code: "12345678", ExpiresAt: time.Now().Add(time.Minute)}
			var posts []string
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					json.NewEncoder(w).Encode(admin)
					return
				}
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil || body["target"] != target || body["confirm"] != true {
					t.Error("wrong target")
				}
				posts = append(posts, r.URL.Path)
				switch r.URL.Path {
				case "/group/replace":
					if body["id"] != admin.ID || body["version"] != float64(admin.Version) {
						t.Error("wrong roster")
					}
					json.NewEncoder(w).Encode(group.Invitation{Token: "synthetic"})
				case "/group/approve-replacement":
					if body["id"] != window.ID || body["code"] != window.Code || body["request"] != window.Request {
						t.Error("wrong request")
					}
					json.NewEncoder(w).Encode(admin)
				default:
					t.Error("wrong endpoint")
				}
			}))
			defer h.Close()
			ui := app{client: apiclient.New(h.URL), width: 60, height: 18, mode: modeDevices}
			press := func(key string) {
				m, cmd := ui.handleDeviceKey(key, "")
				if cmd != nil {
					m, _ = m.Update(cmd())
				}
				ui = m.(app)
			}
			check := func(parts ...string) {
				t.Helper()
				body := ui.View().Content
				if lipgloss.Width(body) > 60 || lipgloss.Height(body) > 18 {
					t.Fatal("overflow")
				}
				for _, part := range parts {
					if !strings.Contains(body, part) {
						t.Fatalf("missing %q", part)
					}
				}
			}
			for _, near := range []bool{false, true} {
				ui.devices = devicePanel{view: admin}
				if near {
					ui.devices.view.Nearby = &window
				}
				press("b")
				if ui.devices.confirm || ui.devices.approving {
					t.Fatal("selected self")
				}
				press("down")
				press("down")
				check(target[:9])
				press("b")
				check(target[:9], "[y/N]")
				if near {
					check(window.Code)
				}
				m, _ := ui.Update(eventMsg{typ: "group"})
				ui = m.(app)
				if ui.devices.busy || ui.devices.replaceTarget != target {
					t.Fatal("selection changed while confirming")
				}
				if !near {
					press("n")
					if len(posts) != 0 || ui.devices.replaceTarget != "" {
						t.Fatal("issued on cancellation")
					}
					press("b")
				}
				press("y")
			}
			if len(posts) != 2 || posts[0] != "/group/replace" || posts[1] != "/group/approve-replacement" {
				t.Fatal("missing replacement actions")
			}
		})
	}
}
