package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
)

func (a app) migrationKey(key string) (tea.Model, tea.Cmd) {
	d := &a.devices
	m := d.view.Migration
	if d.confirm {
		if key == "y" || key == "Y" {
			if _, fits := d.migrationView(a.width, a.height); !fits {
				return a, nil
			}
			d.confirm = false
			action := "confirm"
			if d.view.CanHostMigration {
				action = "approve"
			}
			return a, a.deviceCmd(action + "-migration")
		}
		d.confirm = false
		d.note = i18n.T("group.cancelled")
		return a, nil
	}
	switch key {
	case "a", "x":
		replacing := d.view.CanHostMigration && m.Replace != ""
		if (key == "x") != replacing {
			return a, nil
		}
		if m.Request != "" && (!m.Approved || !d.view.CanHostMigration) {
			d.confirm, d.err, d.note = true, nil, ""
		}
	case "z":
		return a, a.deviceCmd("cancel-migration")
	case "r":
		return a, a.deviceCmd("refresh")
	case "up", "k":
		d.inviteLine = max(0, d.inviteLine-1)
	case "down", "j":
		d.inviteLine++
	case "esc", "escape", "v", "q":
		d.invitation = ""
		a.mode = modeBrowse
	}
	return a, nil
}

func (d devicePanel) migrationView(width, height int) (tea.View, bool) {
	w := max(1, width-4)
	m := d.view.Migration
	lines := []string{titleStyle.Render(i18n.T("migration.title"))}
	help := i18n.T("tui.devices.scroll")
	fits := true
	switch {
	case d.joining:
		lines = append(lines, "", i18n.T("migration.input"), i18n.T("tui.devices.input", len(d.joinInput)))
		help = i18n.T("tui.devices.help")
	case d.confirm:
		lines = append(lines, apiclient.MigrationPrompt(m, d.view.CanHostMigration))
		fits = width >= 36 && lipgloss.Height(lipgloss.NewStyle().Width(w).Render(strings.Join(lines, "\n")))+3 <= height
		help = i18n.T("tui.devices.confirm")
		if !fits {
			lines = []string{i18n.T("group.rebuildResize")}
			help = "Esc"
		}
	default:
		lines = append(lines, "[z] "+i18n.T("migration.cancel"), apiclient.MigrationDeadline(m))
		switch {
		case m.Request == "" && d.invitation != "":
			lines = append(lines, i18n.T("migration.share"))
			rows := invitationLines(d.invitation, w)
			header := lipgloss.NewStyle().Width(w).Render(strings.Join(lines, "\n"))
			room := max(1, height-lipgloss.Height(header)-5)
			start := min(max(0, len(rows)-room), d.inviteLine)
			end := min(len(rows), start+room)
			lines = append(lines, rows[start:end]...)
			lines = append(lines, fmt.Sprintf("[%d-%d/%d]", start+1, end, len(rows)))
		case m.Request == "":
			lines = append(lines, i18n.T("migration.wait"))
		case m.Approved && d.view.CanHostMigration:
			lines = append(lines, i18n.T("migration.approved"))
		default:
			key, label, hint := "[a] ", "migration.confirm", "migration.ready"
			if d.view.CanHostMigration {
				label, hint = "migration.approve", "migration.review"
				if m.Replace != "" {
					key, label = "[x] ", "migration.replace"
				}
			} else if m.Approved {
				hint = "migration.received"
			}
			lines = append(lines, key+i18n.T(label), i18n.T(hint), apiclient.MigrationSelection(m))
		}
		if d.err != nil {
			lines = append(lines, errStyle.Render(d.err.Error()))
		} else if d.note != "" {
			lines = append(lines, d.note)
		}
	}
	body := panelStyle(width, height-1, true).MaxHeight(height - 1).Render(strings.Join(lines, "\n"))
	v := tea.NewView(body + "\n" + truncate(help, width))
	v.AltScreen = true
	return v, fits
}
