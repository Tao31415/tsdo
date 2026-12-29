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
