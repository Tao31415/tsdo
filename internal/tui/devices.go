package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

type devicePanel struct {
	view    group.Status
	confirm bool
	busy    bool
	note    string
	err     error
}

type groupMsg struct {
	view group.Status
	note string
	err  error
}

func (a *app) deviceCmd(action string) tea.Cmd {
	a.devices.busy = true
	cl, shown := a.client, a.devices.view
	return func() tea.Msg {
		var m groupMsg
		switch action {
		case "create":
			m.view, m.err = cl.CreateGroup()
			m.note = i18n.T("group.created")
		case "end":
			m.view, m.err = cl.EndGroup(shown)
			m.note = i18n.T("group.ended")
		default:
			m.view, m.err = cl.GetGroup()
		}
		return m
	}
}

func (a app) handleDeviceKey(key string) (tea.Model, tea.Cmd) {
	d := &a.devices
	if d.busy {
		return a, nil
	}
	if d.confirm {
		d.confirm = false
		if key == "y" || key == "Y" {
			cmd := a.deviceCmd("end")
			return a, cmd
		}
		d.note = i18n.T("group.cancelled")
		return a, nil
	}
	switch key {
	case "v", "q", "esc", "escape":
		a.mode = modeBrowse
	case "r":
		cmd := a.deviceCmd("refresh")
		return a, cmd
	case "c":
		if d.view.State == group.Independent {
			cmd := a.deviceCmd("create")
			return a, cmd
		}
	case "j":
		if d.view.State == group.Independent {
			d.note = i18n.T("group.pairing")
		}
	case "e":
		if d.view.CanEnd() {
			d.confirm = true
			d.note = ""
		}
	}
	return a, nil
}

func (d devicePanel) render(width, height int) tea.View {
	g := d.view
	lines := []string{titleStyle.Render(i18n.T("group.title")), ""}
	switch {
	case d.err != nil:
		lines = append(lines, errStyle.Render(d.err.Error()))
	case g.State == group.Independent:
		lines = append(lines, i18n.T("group.independent"))
		if g.PreviousGroup {
			lines = append(lines, i18n.T("group.previous"))
		}
		lines = append(lines, "", "[c] "+i18n.T("group.create"), "[j] "+i18n.T("group.join"))
	case g.CanEnd():
		lines = append(lines, i18n.T("group.roster", g.ID, g.Version), i18n.T("group.admin", len(g.Members), g.MemberID[:min(8, len(g.MemberID))]), "")
		if d.confirm {
			lines = append(lines, accentStyle.Render(i18n.T("group.confirm", g.ID)))
		} else {
			lines = append(lines, "[e] "+i18n.T("group.end"))
		}
	case !d.busy:
		lines = append(lines, errStyle.Render(i18n.T("cli.err.group")))
	}
	if !d.confirm && d.err == nil && g.State != "" && g.State != group.Unavailable && d.note != i18n.T("group.pairing") {
		lines = append(lines, "", dimStyle.Render(i18n.T("group.pairing")))
	}
	if d.busy {
		lines = append(lines, "", i18n.T("tui.status.loading"))
	} else if d.note != "" && d.err == nil {
		lines = append(lines, "", accentStyle.Render(d.note))
	}
	help := i18n.T("tui.devices.help")
	if d.confirm {
		help = i18n.T("tui.devices.confirm")
	}
	body := panelStyle(width, height-1, true).MaxHeight(height - 1).Render(strings.Join(lines, "\n"))
	v := tea.NewView(body + "\n" + truncate(help, width))
	v.AltScreen = true
	return v
}
