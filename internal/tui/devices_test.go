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
			check(i18n.T("group.created"))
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
