package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func TestHandoffPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		for _, step := range []string{"start", "accept", "decline", "cancel"} {
			t.Run(lang+"/"+step, func(t *testing.T) {
				admin, peer := strings.Repeat("a", 64), strings.Repeat("b", 64)
				g := group.Status{State: group.Active, Role: group.Admin, ID: "test", Version: 2, MemberID: admin, Members: []group.Member{{ID: admin, Role: group.Admin, Node: "a"}, {ID: peer, Role: "member", Node: "b"}}}
				request, key, target := "", "t", peer
				if step != "start" {
					request = "current"
					g.Transfer = &group.AdminTransfer{ID: request, Phase: "preparing", Peer: peer}
					if step != "cancel" {
						g.Transfer.Phase, g.Transfer.Peer = "offered", admin
						g.MemberID, g.Role, target = peer, "member", admin
						if step == "decline" {
							key = "f"
						}
					}
				}
				calls := make(chan bool, 2)
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var data map[string]any
					if r.URL.Path != "/group/transfer" || json.NewDecoder(r.Body).Decode(&data) != nil || data["action"] != step || data["target"] != target || data["request"] != request || data["confirm"] != true {
						t.Error("unbound request")
					}
					calls <- true
					json.NewEncoder(w).Encode(g)
				}))
				defer srv.Close()
				ui := app{client: apiclient.New(srv.URL), width: 60, height: 18, mode: modeDevices, devices: devicePanel{view: g, memberLine: 1}}
				press := func(k string) {
					m, cmd := ui.handleDeviceKey(k, "")
					if cmd != nil {
						m, _ = m.Update(cmd())
					}
					ui = m.(app)
				}
				press(key)
				body := ui.View().Content
				if !strings.Contains(body, target[:8]) || !strings.Contains(body, "[y/N]") || lipgloss.Width(body) > 60 || lipgloss.Height(body) > 18 {
					t.Fatal("missing target, confirmation or overflow")
				}
				press("n")
				if len(calls) != 0 {
					t.Fatal("canceled but sent")
				}
				press(key)
				press("y")
				if len(calls) != 1 {
					t.Fatal("missing decision")
				}
			})
		}
	}
}

func TestSuccessionPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		for _, kind := range []string{"pending", "conflict"} {
			t.Run(lang+"/"+kind, func(t *testing.T) {
				id, peer := strings.Repeat("a", 64), strings.Repeat("b", 64)
				g := group.Status{State: group.Active, Role: group.Admin, ID: strings.Repeat("c", 32), Version: 7, MemberID: id,
					SuccessionConflict: kind == "conflict", SuccessionPending: kind == "pending",
					Members: []group.Member{{ID: id, Role: group.Admin, Node: "a"}, {ID: peer, Role: "member", Node: "b", SuccessionPending: kind == "pending"}}}
				ui := app{width: 60, height: 18, mode: modeDevices, devices: devicePanel{view: g, memberLine: 1}}
				body := ui.View().Content
				want := map[string]map[string]string{"zh": {"conflict": "手动重建组", "pending": "正在向组内设备补齐"}, "en": {"conflict": "rebuild", "pending": "Missing handoff"}}[lang][kind]
				if !strings.Contains(body, want) || strings.Contains(body, "[i]") || strings.Contains(body, "[t]") ||
					strings.Contains(body, "[n]") || strings.Contains(body, i18n.T("group.waiting")) ||
					lipgloss.Width(body) > 60 || lipgloss.Height(body) > 18 {
					t.Fatal("missing, clipped or misleading device status")
				}
				for _, k := range []string{"i", "t", "d", "b"} {
					m, cmd := ui.handleDeviceKey(k, "")
					if cmd != nil || m.(app).devices.confirm {
						t.Fatal("blocked management shortcut", k)
					}
				}
				g.SuccessionConflict, g.SuccessionPending, g.Members[1].SuccessionPending = false, false, false
				ui.devices.view = g
				if body := ui.View().Content; !strings.Contains(body, "[i]") || strings.Contains(body, want) {
					t.Fatal("stale hold")
				}
			})
		}
	}
}
