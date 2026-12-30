package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
)

func (a app) nearbyKey(key string) (tea.Model, tea.Cmd) {
	d := &a.devices
	if len(d.targets) > 0 {
		switch key {
		case "esc", "escape", "q", "v":
			d.targets = nil
		case "up", "k":
			d.selected = max(0, d.selected-1)
		case "down", "j":
			d.selected = min(len(d.targets)-1, d.selected+1)
		case "enter", "return":
			return a, a.deviceCmd("apply-nearby")
		case "r":
			return a, a.deviceCmd("browse")
		}
		return a, nil
	}
	if d.approving {
		d.approving = false
		if key == "y" || key == "Y" {
			if d.replaceTarget != "" {
				return a, a.deviceCmd("approve-replacement")
			}
			return a, a.deviceCmd("approve")
		}
		return a, a.deviceCmd("cancel-nearby")
	}
	w := d.view.Nearby
	canApprove := d.view.CanInvite() && w != nil && w.Code != "" && !w.Approved
	switch key {
	case "up", "k", "down", "j":
		if canApprove && len(d.view.Members) > 1 {
			step := 1
			if key == "up" || key == "k" {
				step = -1
			}
			for i := d.memberLine + step; i >= 0 && i < len(d.view.Members); i += step {
				if d.view.CanRemoveAt(i) {
					d.memberLine = i
					break
				}
			}
		}
	case "b":
		if canApprove && d.view.CanRemoveAt(d.memberLine) {
			d.replaceTarget = d.view.Members[d.memberLine].ID
			d.approving = true
		}
	case "a":
		if canApprove {
			d.approving = true
		}
	case "z":
		return a, a.deviceCmd("cancel-nearby")
	case "r":
		return a, a.deviceCmd("refresh")
	case "v", "q", "esc", "escape":
		a.mode = modeBrowse
	case "i":
		if d.view.CanInvite() {
			return a, a.deviceCmd("invite")
		}
	case "x":
		if d.view.CanInvite() {
			return a, a.deviceCmd("cancel-invite")
		}
	}
	return a, nil
}

// Put the code, full merge scope and actions before the member list, even
// on small terminals. Confirmation is tied to the displayed request.
func (d devicePanel) nearbyView(width, height int) tea.View {
	w := d.view.Nearby
	lines := []string{titleStyle.Render(i18n.T("group.title"))}
	help := i18n.T("tui.devices.help")
	if len(d.targets) > 0 {
		lines = append(lines, i18n.T("near.choose"), "", i18n.T("group.mergeWarning"), "")
		room := max(1, height-14)
		first := max(0, d.selected-room+1)
		for i := first; i < min(len(d.targets), first+room); i++ {
			row := fmt.Sprintf("  %d/%d   %s", i+1, len(d.targets), d.targets[i][:12])
			if i == d.selected {
				row = accentStyle.Render("›" + row[1:])
			}
			lines = append(lines, row)
		}
		help = i18n.T("near.help")
	} else if w != nil {
		lines = append(lines, i18n.T("near.window", w.ID[:12], w.ExpiresAt.Local().Format("15:04:05")), "")
		switch {
		case w.Approved:
			lines = append(lines, i18n.T("near.approved"))
		case w.Code == "":
			lines = append(lines, i18n.T("near.wait"))
		default:
			lines = append(lines, accentStyle.Render(i18n.T("near.code", w.Code)), i18n.T("near.compare"))
			if !d.view.CanInvite() {
				lines = append(lines, i18n.T("near.pending"))
			}
		}
		lines = append(lines, i18n.T("group.mergeWarning"), "")
		if d.approving {
			prompt := i18n.T("near.confirm")
			if d.replaceTarget != "" {
				prompt = i18n.T("near.confirmReplace", apiclient.MemberLabel(d.view, d.replaceTarget))
			}
			lines = append(lines, accentStyle.Render(prompt))
			help = i18n.T("tui.devices.confirm")
		} else {
			if d.view.CanInvite() && w.Code != "" && !w.Approved {
				lines = append(lines, "[a] "+i18n.T("near.approve"))
				if len(d.view.Members) > 1 {
					lines = append(lines, i18n.T("near.chooseMember"))
					if d.view.CanRemoveAt(d.memberLine) {
						m := d.view.Members[d.memberLine]
						index := 1
						for i := 0; i < d.memberLine; i++ {
							if d.view.CanRemoveAt(i) {
								index++
							}
						}
						row := fmt.Sprintf("› %d/%d  %s · %s", index, len(d.view.Members)-1, apiclient.MemberLabel(d.view, m.ID), m.Node)
						lines = append(lines, accentStyle.Render(truncate(row, width-4)))
					}
				}
			}
			lines = append(lines, "[z] "+i18n.T("near.cancel"))
		}
	}
	if d.busy {
		lines = append(lines, i18n.T("tui.status.loading"))
	}
	if d.err != nil {
		lines = append(lines, errStyle.Render(d.err.Error()))
	}
	body := panelStyle(width, height-1, true).MaxHeight(height - 1).Render(strings.Join(lines, "\n"))
	v := tea.NewView(body + "\n" + truncate(help, width))
	v.AltScreen = true
	return v
}
