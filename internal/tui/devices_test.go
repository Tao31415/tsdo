package tui

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tsdo/internal/api"
	"tsdo/internal/apiclient"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func TestDevicePanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			dir := t.TempDir()
			c, err := core.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(api.New(c, nil, "test", group.New(dir, c.NodeID())).LocalMux("test"))
			defer srv.Close()
			cl := apiclient.New(srv.URL + "/local/test")
			var ui tea.Model = app{client: cl, width: 60, height: 18}
			key := func(k rune) {
				var cmd tea.Cmd
				ui, cmd = ui.Update(tea.KeyPressMsg{Code: k, Text: string(k)})
				if cmd != nil {
					ui, _ = ui.Update(cmd())
				}
			}
			check := func(text string) {
				t.Helper()
				v := ui.View().Content
				if !strings.Contains(v, text) || lipgloss.Width(v) > 60 || lipgloss.Height(v) > 18 {
					t.Fatalf("expected %q in 60x18 panel", text)
				}
			}
			key('v')
			check(i18n.T("group.title"))
			check(i18n.T("group.create"))
			key('j')
			check(i18n.T("group.pairing"))
			key('c')
			ui, _ = ui.Update(tea.PasteMsg{Content: "test"})
			check(i18n.T("tui.devices.input", 5))
			ui, _ = ui.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
			check(i18n.T("group.cancelled"))
			key('c')
			check(i18n.T("group.created"))
			key('i')
			if lang == "en" {
				check("Invitation created.")
			} else {
				check("邀请已创建")
			}
			key('e')
			key('n')
			check(i18n.T("group.cancelled"))
			key('e')
			key('y')
			check(i18n.T("group.ended"))

			// A second local client can replace the group mid-dialog.
			key('c')
			key('e')
			old, err := cl.GetGroup()
			if err != nil {
				t.Fatal(err)
			}
			if _, err = cl.EndGroup(old); err != nil {
				t.Fatal(err)
			}
			replacement, err := cl.CreateGroup()
			if err != nil {
				t.Fatal(err)
			}
			key('y')
			check(i18n.T("api.group_changed"))
			key('r')
			check(replacement.ID)
		})
	}
}

func TestDeviceRecoveryPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			newPeer := func() (*group.Store, *apiclient.Client) {
				dir := t.TempDir()
				c, err := core.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				store := group.New(dir, c.NodeID())
				srv := httptest.NewServer(api.New(c, nil, "test", store).LocalMux("test"))
				t.Cleanup(srv.Close)
				return store, apiclient.New(srv.URL + "/local/test")
			}
			issuer, a := newPeer()
			joiner, b := newPeer()
			if _, err := a.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			inv, err := a.CreateInvitation()
			if err != nil {
				t.Fatal(err)
			}
			attempt, err := joiner.PrepareJoin(inv.Token)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := issuer.RedeemInvitation(inv.Token, attempt.Request()); err != nil {
				t.Fatal(err)
			}
			joiner.Release(attempt)
			var ui tea.Model = app{client: b, width: 60, height: 18}
			key := func(k rune, want string) {
				t.Helper()
				var cmd tea.Cmd
				ui, cmd = ui.Update(tea.KeyPressMsg{Code: k, Text: string(k)})
				if cmd != nil {
					ui, _ = ui.Update(cmd())
				}
				content := ui.View().Content
				if lipgloss.Width(content) > 60 || lipgloss.Height(content) > 18 ||
					!strings.Contains(content, i18n.T(want)) || strings.Contains(content, inv.Token) {
					t.Fatalf("invalid 60x18 recovery panel for %s", want)
				}
			}
			key('v', "group.recover")
			key('c', "group.recover")
			key('x', "tui.devices.confirm")
			key('n', "group.recover")
			key('u', "group.recovered")
			if joiner.Status().MemberID != attempt.Request().MemberID || issuer.Status().Version != 2 {
				t.Fatal("recovery changed the registration")
			}
		})
	}
}

func TestSameNameDevicePanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	g := group.Status{State: group.Active, Role: "member", MemberID: "22222222", Version: 3, ID: strings.Repeat("a", 32),
		Members: []group.Member{
			{ID: "11111111", Node: "admin", Role: group.Admin},
			{ID: "22222222", Node: "local", Role: "member"},
			{ID: "33333333", Node: "silent", Role: "member"},
		},
	}
	nodes := apiclient.Nodes{
		Self:  apiclient.NodeInfo{Node: "local", Hostname: "same-host"},
		Nodes: []apiclient.NodeInfo{{Node: "admin", Hostname: "same-host"}, {Node: "local", Hostname: "same-host"}, {Node: "legacy", Hostname: "same-host"}},
	}
	st := apiclient.SyncStatus{Peers: []apiclient.PeerStatus{
		{MemberID: "11111111", Node: "admin", LastErr: "peer_unavailable"},
		{MemberID: "33333333", Node: "silent", Online: true},
	}}
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			ui := app{mode: modeDevices, width: 60, height: 18, nodes: nodes, syncSt: st, devices: devicePanel{view: g}}
			view := ui.View().Content
			for _, part := range []string{"11111111", "22222222", "33333333", "silent", i18n.T("group.members"), i18n.T("group.sync", 1, 2)} {
				if !strings.Contains(view, part) {
					t.Fatalf("missing member detail %q", part)
				}
			}
			if strings.Count(view, "same-host") != 2 || strings.Contains(view, "legacy") || strings.Contains(view, "[i]") ||
				lipgloss.Height(view) > 18 || lipgloss.Width(view) > 60 {
				t.Fatal("members mistaken for origins or panel too large")
			}
			history := ui.nodesPanel(60, 12)
			if !strings.Contains(history, "legacy") || strings.Contains(history, "silent") {
				t.Fatal("historical sources should not follow the roster")
			}
			ui.syncSt.Peers[0].LastErr = "source_conflict"
			if !strings.Contains(ui.View().Content, i18n.T("group.conflictKeep")) || !strings.Contains(ui.View().Content, i18n.T("group.conflictJoin")) {
				t.Fatal("missing conflict guidance")
			}
			ui.syncSt.Peers[0].LastErr = "peer_unavailable"
			for i := 0; i < 8; i++ {
				ui.devices.view.Members = append(ui.devices.view.Members, group.Member{ID: "extra", Node: "other", Role: "member"})
			}
			ui.devices.view.Members[10].ID = "last-one"
			for range 11 {
				m, cmd := ui.handleDeviceKey("down", "")
				if cmd != nil {
					t.Fatal("scroll triggered action")
				}
				ui = m.(app)
			}
			if !strings.Contains(ui.View().Content, "last-one") {
				t.Fatal("last member unreachable")
			}
		})
	}
}

func TestPausePanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			newLocal := func() *apiclient.Client {
				dir := t.TempDir()
				c, err := core.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				srv := httptest.NewServer(api.New(c, nil, "test", group.New(dir, c.NodeID())).LocalMux("test"))
				t.Cleanup(srv.Close)
				return apiclient.New(srv.URL + "/local/test")
			}
			admin, b, c := newLocal(), newLocal(), newLocal()
			if _, err := admin.CreateGroup(); err != nil {
				t.Fatal(err)
			}
			for _, cl := range []*apiclient.Client{b, c} {
				inv, err := admin.CreateInvitation()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := cl.JoinGroup(inv.Token); err != nil {
					t.Fatal(err)
				}
			}
			var ui tea.Model = app{client: admin, width: 60, height: 18}
			key := func(k rune, expected string) {
				t.Helper()
				var cmd tea.Cmd
				ui, cmd = ui.Update(tea.KeyPressMsg{Code: k, Text: string(k)})
				if cmd != nil {
					ui, _ = ui.Update(cmd())
				}
				content := ui.View().Content
				if !strings.Contains(content, i18n.T(expected)) || lipgloss.Height(content) > 18 || lipgloss.Width(content) > 60 {
					t.Fatalf("missing or clipped %s in 60x18", expected)
				}
			}
			key('v', "group.pauseAll")
			key('p', "group.self")
			key('j', "group.pause")
			key('j', "group.pause")
			key('p', "group.paused")
			key('g', "group.pausedAll")
			key('g', "group.paused")
			if g, err := admin.GetGroup(); err != nil || !g.Members[2].Paused || g.Members[1].Paused || g.PausedAll {
				t.Fatal("wrong selection after refresh")
			}
			key('g', "group.resume")
			key('p', "group.pauseHeld")
			key('g', "group.pauseAll")
			if g, err := admin.GetGroup(); err != nil || g.Members[2].Paused || g.PausedAll {
				t.Fatal("settings not cleared")
			}
			key('d', "tui.devices.confirm")
			shown, _ := admin.GetGroup()
			if !strings.Contains(ui.View().Content, shown.Members[2].ID[:8]) {
				t.Fatal("confirmation omitted selected identity")
			}
			key('n', "group.cancelled")
			key('d', "tui.devices.confirm")
			if _, err := admin.RemoveMember(shown, shown.Members[1].ID); err != nil {
				t.Fatal(err)
			}
			key('y', "api.group_changed")
			if v, err := admin.GetGroup(); err != nil || v.Version != 4 || v.Members[1].ID != shown.Members[2].ID {
				t.Fatal("old confirmation applied to a new roster")
			}
			key('r', "group.members")
			key('d', "tui.devices.confirm")
			key('y', "group.removed")
			if v, err := admin.GetGroup(); err != nil || v.Version != 5 || !v.CanEnd() {
				t.Fatal("failed to remove the intended member")
			}
			ui = app{client: c, width: 60, height: 18}
			key('v', "group.leave")
			key('d', "group.leave")
			key('l', "tui.devices.confirm")
			key('n', "group.cancelled")
			key('l', "tui.devices.confirm")
			key('y', "group.independent")
		})
	}
}

func TestRosterAckPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			g := group.Status{State: group.Active, ID: "synthetic", MemberID: "local-id", Role: group.Admin, Version: 8,
				Members: []group.Member{{ID: "local-id", Role: group.Admin}, {ID: "11111111a", Role: "member"}, {ID: "22222222", Role: "member"}},
				Removals: []group.RemovalProgress{
					{Version: 6, MemberID: "11111111c", Confirmations: []group.Confirmation{{MemberID: "11111111a", Version: 8}, {MemberID: "22222222"}}},
					{Version: 7, MemberID: "11111111d"},
				}}
			ui := app{mode: modeDevices, width: 60, height: 18, devices: devicePanel{view: g}}
			check := func(want ...string) {
				t.Helper()
				content := ui.View().Content
				if lipgloss.Width(content) > 60 || lipgloss.Height(content) > 18 {
					t.Fatal("panel exceeds 60x18")
				}
				for _, part := range want {
					if !strings.Contains(content, part) {
						t.Fatalf("missing %q in confirmation panel", part)
					}
				}
			}
			key := func(k string) {
				t.Helper()
				m, cmd := ui.handleDeviceKey(k, "")
				if cmd != nil {
					t.Fatal("unexpected action in read-only view")
				}
				ui = m.(app)
			}
			check("[h]", i18n.T("ack.title"))
			key("h")
			check(i18n.T("ack.event", "11111111d", 7), i18n.T("ack.none"))
			key("left")
			check(i18n.T("ack.event", "11111111c", 6), "11111111a", i18n.T("ack.received", 8), "22222222", i18n.T("ack.waiting"))
			key("d")
			key("g")
			if ui.devices.confirm {
				t.Fatal("opened an action from the confirmation list")
			}
			key("down")
			g.Removals[0].Confirmations[1].Version = 8
			m, _ := ui.Update(groupMsg{view: g})
			ui = m.(app)
			check("1/2", "22222222")
			if strings.Count(ui.View().Content, i18n.T("ack.received", 8)) != 2 {
				t.Fatal("stale progress after refresh")
			}
			for range 15 {
				ui.devices.view.Removals[0].Confirmations = append(ui.devices.view.Removals[0].Confirmations, group.Confirmation{MemberID: "more-ids"})
			}
			ui.devices.view.Removals[0].Confirmations[16].MemberID = "last-one"
			for range 18 {
				key("j")
			}
			check("last-one", i18n.T("ack.event", "11111111c", 6))
			key("right")
			check("2/2", i18n.T("ack.none"))
			key("esc")
			check(i18n.T("group.members"))
		})
	}
}

func TestRejoinPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			for _, g := range []group.Status{
				{State: group.Independent, PreviousGroup: true, Left: true},
				{State: group.Removed, AckPending: true},
			} {
				view := func(g group.Status) app {
					return app{width: 60, height: 18, mode: modeDevices, devices: devicePanel{view: g}}
				}
				press := func(ui app, k string) app {
					t.Helper()
					m, _ := ui.handleDeviceKey(k, "")
					if v := m.View().Content; lipgloss.Height(v) > 18 || lipgloss.Width(v) > 60 {
						t.Fatal("panel overflow")
					}
					return m.(app)
				}
				ui := view(g)
				for _, label := range []string{"group.rejoin", "near.find"} {
					if !strings.Contains(ui.View().Content, i18n.T(label)) {
						t.Fatal("missing", label)
					}
				}
				ui = press(ui, "j")
				away := "while apart"
				if lang == "zh" {
					away = "离组期间"
				}
				if !strings.Contains(ui.View().Content, away) || !strings.Contains(ui.View().Content, i18n.T("tui.devices.input", 0)) {
					t.Fatal("missing merge warning or paste controls")
				}
				ui = press(ui, "esc")
				if ui.devices.joining || !strings.Contains(ui.View().Content, i18n.T("group.cancelled")) {
					t.Fatal("could not cancel rejoin")
				}
				g.RejoinBlocked = true
				ui = press(view(g), "j")
				if ui.devices.joining || strings.Contains(ui.View().Content, i18n.T("group.rejoin")) {
					t.Fatal("rejoin offered after conflict")
				}
			}
		})
	}
}

func TestAdministratorExitPanel(t *testing.T) {
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			g := group.Status{State: group.Active, Role: group.Admin, ID: strings.Repeat("a", 32), Version: 2,
				MemberID: "aaaaaaaa", Members: []group.Member{{ID: "aaaaaaaa", Role: group.Admin}, {ID: "bbbbbbbb", Role: "member"}}}
			ui := app{mode: modeDevices, width: 60, height: 18, devices: devicePanel{view: g, memberLine: 1}}
			body := ui.View().Content
			hint := i18n.T("group.leaveAdmin")
			if hint == "group.leaveAdmin" || !strings.Contains(body, hint) || !strings.Contains(body, "[t]") ||
				!strings.Contains(body, i18n.T("group.waiting")) || !strings.Contains(body, "bbbbbbbb") ||
				strings.Contains(body, "[l]") || strings.Contains(body, "[e]") || lipgloss.Width(body) > 60 || lipgloss.Height(body) > 18 {
				t.Error("offline roster needs transfer guidance without exit controls")
			}
			for _, key := range []string{"e", "l"} {
				m, cmd := ui.handleDeviceKey(key, "")
				if cmd != nil || m.(app).devices.confirm {
					t.Fatal("administrator could bypass transfer")
				}
			}
			ui.devices.view.Members = g.Members[:1]
			ui.devices.memberLine = 0
			body = ui.View().Content
			if strings.Contains(body, hint) || !strings.Contains(body, "[e] "+i18n.T("group.end")) {
				t.Fatal("single administrator cannot end the group")
			}
		})
	}
}

func TestOrdinaryInvitationWarnings(t *testing.T) {
	// The warning wraps across bordered rows. Ignore the terminal frame,
	// colour codes and whitespace, but compare all of the warning text.
	frame := regexp.MustCompile(`\x1b\[[0-9;]*m|[│[:space:]]`)
	compact := func(s string) string { return frame.ReplaceAllString(s, "") }
	defer i18n.Init(string(i18n.Current()))
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			g := group.Status{State: group.Active, Role: group.Admin, ID: strings.Repeat("a", 32), MemberID: "aaaaaaaa",
				Version: 1, Members: []group.Member{{ID: "aaaaaaaa", Role: group.Admin}}}
			for _, panel := range []devicePanel{
				{view: g, invitation: "synthetic", note: i18n.T("group.invited")},
				{view: group.Status{State: group.Independent}, joining: true},
			} {
				ui := app{mode: modeDevices, width: 60, height: 18, devices: panel}
				body := ui.View().Content
				notice := strings.Index(compact(body), compact(i18n.T("group.mergeWarning")))
				after := "synthetic"
				if panel.joining {
					after = i18n.T("group.invitePrompt")
				}
				if notice < 0 || strings.Index(compact(body), compact(after)) <= notice || lipgloss.Width(body) > 60 || lipgloss.Height(body) > 18 {
					t.Errorf("missing or misplaced merge warning, importing=%t", panel.joining)
				}
			}
		})
	}
}
