package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func TestRebuildPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		i18n.Init(lang)
		for _, kind := range []string{"lost", "released", "conflict"} {
			t.Run(lang+"/"+kind, func(t *testing.T) {
				me, peer := strings.Repeat("a", 64), strings.Repeat("b", 64)
				g := group.Status{State: group.Active, ID: strings.Repeat("c", 32), Version: 5, MemberID: me, Role: "member",
					Members: []group.Member{{ID: me, Role: "member"}, {ID: peer, Role: group.Admin}}, RebuildRevision: strings.Repeat("f", 64)}
				if kind == "conflict" {
					g.Role, g.SuccessionConflict = group.Admin, true
				}
				if kind == "released" {
					g.Transfer = &group.AdminTransfer{ID: "transfer", Peer: peer, Phase: "released"}
				}
				calls := make(chan bool, 2)
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body map[string]any
					if r.Method != "POST" || r.URL.Path != "/group/rebuild" || json.NewDecoder(r.Body).Decode(&body) != nil ||
						body["id"] != g.ID || body["version"] != float64(g.Version) || body["member_id"] != me ||
						body["rebuild_revision"] != g.RebuildRevision || body["confirm"] != true {
						t.Error("wrong confirmation target")
					}
					calls <- true
					json.NewEncoder(w).Encode(g)
				}))
				defer srv.Close()
				ui := app{client: apiclient.New(srv.URL), mode: modeDevices, width: 60, height: 18, devices: devicePanel{view: g}}
				press := func(key string) {
					m, cmd := ui.handleDeviceKey(key, "")
					if cmd != nil {
						m, _ = m.Update(cmd())
					}
					ui = m.(app)
				}
				if !strings.Contains(ui.View().Content, "[w]") {
					t.Fatal("no rebuild action")
				}
				press("w")
				body := ui.View().Content
				words := map[string][]string{
					"zh": {"旧组仍存在", "仍可能", "迟到的交接", "未同步修改"},
					"en": {"old group still exists", "may still sync", "delayed handoff", "unsynced edits"},
				}[lang]
				// Remove frame edges and styling across wrapped lines.
				plain := regexp.MustCompile(`\x1b\[[0-9;]*m|│|\s`).ReplaceAllString(body, "")
				for _, part := range append(words, "[y/N]", g.ID) {
					if !strings.Contains(plain, strings.ReplaceAll(part, " ", "")) {
						t.Fatal("missing confirmation detail", part)
					}
				}
				if lipgloss.Width(body) > 60 || lipgloss.Height(body) > 18 {
					t.Fatal("confirmation overflow")
				}
				ui.height = 7
				press("y")
				if len(calls) > 0 || !ui.devices.confirm || !strings.Contains(ui.View().Content, "Esc") {
					t.Fatal("clipped notice allowed confirmation")
				}
				ui.height = 18
				press("esc")
				if len(calls) != 0 || ui.devices.rebuild || ui.devices.confirm {
					t.Fatal("escape did not cancel")
				}
				press("w")
				press("y")
				if len(calls) != 1 {
					t.Fatal("confirmation did not submit once")
				}
			})
		}
	}
}
