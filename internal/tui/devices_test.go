package tui

import (
	"net/http/httptest"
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
		})
	}
}
