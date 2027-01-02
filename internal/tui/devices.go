package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

const maxJoinInput = 16 * 1024

type devicePanel struct {
	rebuild, migrating             bool
	transferAction, transferTarget string
	targets                        []string
	selected                       int
	approving                      bool
	view                           group.Status
	confirm                        bool
	removeTarget                   string
	replaceTarget                  string
	joining                        bool
	joinInput                      []rune
	invitation                     string
	inviteLine                     int
	memberLine                     int
	removalIndex                   int // one-based, zero for the member list
	confirmationLine               int
	busy                           bool
	note                           string
	err                            error
}

type groupMsg struct {
	targets    []string
	view       group.Status
	note       string
	err        error
	invitation group.Invitation
}

func shortMemberID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func invitationLines(token string, width int) []string {
	if width < 1 {
		width = 1
	}
	lines := make([]string, 0, (len(token)+width-1)/width)
	for len(token) > width {
		lines = append(lines, token[:width])
		token = token[width:]
	}
	if token != "" {
		lines = append(lines, token)
	}
	return lines
}

func (a *app) deviceCmd(action string) tea.Cmd {
	a.devices.busy = true
	step, peer := a.devices.transferAction, a.devices.transferTarget
	cl, shown, token := a.client, a.devices.view, string(a.devices.joinInput)
	var target string
	var pause bool
	if action == "pause" {
		m := shown.Members[a.devices.memberLine]
		target, pause = m.ID, !m.Paused
	}
	if action == "pause-all" {
		target, pause = "all", !shown.PausedAll
	}
	if action == "apply-nearby" {
		target = a.devices.targets[a.devices.selected]
	}
	if action == "replace" || action == "approve-replacement" {
		target = a.devices.replaceTarget
	}
	if action == "remove" {
		target = a.devices.removeTarget
	}
	return func() tea.Msg {
		var m groupMsg
		switch action {
		case "transfer":
			m.view, m.err = cl.ChangeAdmin(shown, step, peer)
		case "pause", "pause-all":
			m.view, m.err = cl.SetPause(shown, target, pause)
			m.note = apiclient.PauseNotice(m.view, target)
		case "open-migration":
			m.invitation, m.err = cl.OpenMigration(shown)
			m.view, _ = cl.GetGroup()
		case "migrate":
			m.view, m.err = cl.ApplyMigration(shown, strings.TrimSpace(token))
		case "approve-migration", "confirm-migration", "cancel-migration":
			m.view, m.err = cl.ChangeMigration(shown, strings.TrimSuffix(action, "-migration"))
			if action == "confirm-migration" {
				m.note = i18n.T("migration.done")
			}
			if action == "cancel-migration" {
				m.note = i18n.T("migration.closed")
			}
		case "rebuild":
			m.view, m.err = cl.RebuildGroup(shown)
			m.note = i18n.T("group.rebuilt")
		case "leave":
			m.view, m.err = cl.LeaveGroup(shown)
			m.note = i18n.T("group.left")
		case "remove":
			m.view, m.err = cl.RemoveMember(shown, target)
			m.note = i18n.T("group.removed")
		case "browse":
			m.targets, m.err = cl.BrowseNearby()
			m.view = shown
			if len(m.targets) == 0 {
				m.targets = nil
				m.note = i18n.T("near.empty")
			}
		case "open-nearby":
			m.view, m.err = cl.OpenNearby(shown)
		case "apply-nearby":
			m.view, m.err = cl.ApplyNearby(target)
		case "approve-replacement":
			m.view, m.err = cl.ApproveReplacement(*shown.Nearby, shown.Nearby.Code, target)
		case "approve":
			m.view, m.err = cl.ApproveNearby(*shown.Nearby, shown.Nearby.Code)
		case "cancel-nearby":
			m.view, m.err = cl.CancelNearby(*shown.Nearby)
			m.note = i18n.T("near.closed")
		case "create":
			m.view, m.err = cl.CreateGroup()
			m.note = i18n.T("group.created")
		case "join":
			m.view, m.err = cl.JoinGroup(token)
			m.note = i18n.T("group.joined")
		case "recover":
			m.view, m.err = cl.RecoverJoin()
			m.note = i18n.T("group.recovered")
			if shown.MigrationPending {
				m.note = i18n.T("migration.done")
			} else if shown.AckPending {
				m.note = i18n.T("group.ackDone")
			}
		case "cancel-join":
			m.view, m.err = cl.CancelJoin(shown)
			m.note = i18n.T("group.joinCancelled")
			if shown.MigrationPending {
				m.note = i18n.T("migration.stopped")
			}
		case "invite", "replace":
			if action == "replace" {
				m.invitation, m.err = cl.CreateReplacement(shown, target)
				m.note = i18n.T("group.replacementIssued", apiclient.MemberLabel(shown, target))
			} else {
				m.invitation, m.err = cl.CreateInvitation()
				m.note = i18n.T("group.invited")
			}
			m.view, _ = cl.GetGroup()
		case "cancel-invite":
			m.err = cl.CancelInvitations()
			m.note = i18n.T("group.inviteCancelled")
			m.view, _ = cl.GetGroup()
		case "end":
			m.view, m.err = cl.EndGroup(shown)
			m.note = i18n.T("group.ended")
		default:
			m.view, m.err = cl.GetGroup()
		}
		if m.view.State == group.Removed {
			m.note = ""
		}
		if m.err != nil && action != "refresh" {
			m.view, _ = cl.GetGroup()
		}
		return m
	}
}

func (a app) handleDeviceKey(key, text string) (tea.Model, tea.Cmd) {
	d := &a.devices
	if d.busy {
		return a, nil
	}
	if d.view.Migration != nil {
		return a.migrationKey(key)
	}
	if d.transferAction != "" {
		var cmd tea.Cmd
		if key == "y" || key == "Y" {
			cmd = a.deviceCmd("transfer")
		} else {
			d.note = i18n.T("group.cancelled")
		}
		d.transferAction, d.transferTarget, d.confirm = "", "", false
		return a, cmd
	}
	if d.targets != nil || (d.view.Nearby != nil && d.invitation == "") {
		return a.nearbyKey(key)
	}
	if d.removalIndex > 0 {
		switch key {
		case "esc", "escape", "q", "h":
			d.removalIndex = 0
		case "left", "right":
			if key == "left" {
				d.removalIndex = max(1, d.removalIndex-1)
			} else {
				d.removalIndex = min(len(d.view.Removals), d.removalIndex+1)
			}
			d.confirmationLine = 0
		case "up", "k":
			d.confirmationLine = max(0, d.confirmationLine-1)
		case "down", "j":
			last := len(d.view.Removals[d.removalIndex-1].Confirmations) - 1
			d.confirmationLine = min(max(0, last), d.confirmationLine+1)
		case "r":
			cmd := a.deviceCmd("refresh")
			return a, cmd
		}
		return a, nil
	}
	if d.joining {
		switch key {
		case "esc", "escape":
			d.joining, d.migrating = false, false
			d.joinInput = nil
			d.note = i18n.T("group.cancelled")
			return a, nil
		case "enter", "return":
			if len(d.joinInput) == 0 {
				d.note = i18n.T("api.group_invitation")
				return a, nil
			}
			if d.migrating {
				return a, a.deviceCmd("migrate")
			}
			return a, a.deviceCmd("join")
		case "backspace", "delete":
			if len(d.joinInput) > 0 {
				d.joinInput = d.joinInput[:len(d.joinInput)-1]
			}
			return a, nil
		default:
			input := text
			if input == "" && len(key) == 1 && key[0] >= 0x20 {
				input = key
			}
			if input != "" && len(d.joinInput) < maxJoinInput {
				runes := []rune(input)
				if room := maxJoinInput - len(d.joinInput); len(runes) > room {
					runes = runes[:room]
				}
				d.joinInput = append(d.joinInput, runes...)
			}
			return a, nil
		}
	}
	if d.invitation != "" {
		switch key {
		case "up", "k":
			if d.inviteLine > 0 {
				d.inviteLine--
			}
			return a, nil
		case "down", "j":
			d.inviteLine++
			return a, nil
		}
	}
	if d.confirm {
		d.confirm = false
		if key == "y" || key == "Y" {
			action := "end"
			if d.rebuild {
				if _, fits := d.rebuildPrompt(a.width, a.height); !fits {
					d.confirm = true
					return a, nil
				}
				action = "rebuild"
			} else if d.view.PendingJoin != "" {
				action = "cancel-join"
			} else if d.replaceTarget != "" {
				action = "replace"
			} else if d.removeTarget != "" {
				action = "remove"
			} else if d.view.CanLeave() {
				action = "leave"
			}
			cmd := a.deviceCmd(action)
			d.removeTarget, d.replaceTarget, d.rebuild = "", "", false
			return a, cmd
		}
		d.removeTarget, d.replaceTarget, d.rebuild = "", "", false
		d.note = i18n.T("group.cancelled")
		return a, nil
	}
	switch key {
	case "up", "k":
		d.memberLine = max(0, d.memberLine-1)
	case "down", "j":
		if d.view.State == group.Active {
			d.memberLine = min(d.memberLine+1, max(0, len(d.view.Members)-1))
		} else if d.view.CanPair() && key == "j" {
			d.joining = true
			d.err = nil
			d.joinInput = nil
			d.note = ""
		}
	case "p", "g":
		if d.view.State != group.Active || d.invitation != "" || d.err != nil {
			return a, nil
		}
		if key == "g" {
			return a, a.deviceCmd("pause-all")
		}
		if d.memberLine < len(d.view.Members) && d.view.Members[d.memberLine].ID != d.view.MemberID {
			return a, a.deviceCmd("pause")
		}
	case "h":
		if d.invitation == "" && d.err == nil && len(d.view.Removals) > 0 {
			d.removalIndex, d.confirmationLine = len(d.view.Removals), 0
		}
	case "v", "q", "esc", "escape":
		a.mode = modeBrowse
	case "r":
		cmd := a.deviceCmd("refresh")
		return a, cmd
	case "n":
		if d.view.CanInvite() && d.view.Nearby == nil {
			return a, a.deviceCmd("open-nearby")
		}
		if d.view.CanPair() {
			return a, a.deviceCmd("browse")
		}
	case "u":
		if d.view.PendingJoin != "" || d.view.AckPending {
			cmd := a.deviceCmd("recover")
			return a, cmd
		}
	case "c":
		if d.view.State == group.Independent && d.view.PendingJoin == "" {
			cmd := a.deviceCmd("create")
			return a, cmd
		}
	case "e":
		if d.view.CanEnd() {
			d.confirm = true
			d.note = ""
		}
	case "m":
		if d.invitation == "" && d.err == nil {
			if d.view.CanHostMigration {
				return a, a.deviceCmd("open-migration")
			}
			if d.view.CanMigrate {
				d.migrating, d.joining, d.joinInput, d.note = true, true, nil, ""
			}
		}
	case "w":
		if d.view.CanRebuild() && d.err == nil && d.invitation == "" {
			d.rebuild, d.confirm, d.note = true, true, ""
		}
	case "l":
		if d.view.CanLeave() && d.err == nil {
			d.confirm = true
			d.note = ""
		}
	case "t", "f":
		if d.err != nil || d.invitation != "" {
			return a, nil
		}
		if x := d.view.Transfer; x != nil {
			step := "accept"
			if key == "f" {
				step = "decline"
			} else if x.Phase == "preparing" {
				step = "cancel"
			}
			if d.view.CanTransfer(step, x.Peer, x.ID) {
				d.transferAction, d.transferTarget = step, x.Peer
			}
		} else if key == "t" && d.view.CanRemoveAt(d.memberLine) {
			d.transferAction, d.transferTarget = "start", d.view.Members[d.memberLine].ID
		}
		d.confirm = d.transferAction != ""
		d.note = ""
	case "d", "b":
		if d.invitation == "" && d.err == nil && d.view.CanRemoveAt(d.memberLine) {
			if key == "b" {
				d.replaceTarget = d.view.Members[d.memberLine].ID
			} else {
				d.removeTarget = d.view.Members[d.memberLine].ID
			}
			d.confirm = true
			d.note = ""
		}
	case "i":
		if d.view.CanInvite() {
			return a, a.deviceCmd("invite")
		}
	case "x":
		if d.view.PendingJoin != "" {
			d.confirm, d.note, d.err = true, "", nil
		} else if d.view.CanInvite() {
			return a, a.deviceCmd("cancel-invite")
		}
	}
	return a, nil
}

// Never let a clipped warning stand in for informed confirmation.
func (d devicePanel) rebuildPrompt(width, height int) (tea.View, bool) {
	text := titleStyle.Render(i18n.T("group.rebuild")) + "\n\n" + i18n.T("group.confirmRebuild", d.view.ID)
	wrapped := lipgloss.NewStyle().Width(max(1, width-4)).Render(text)
	fits := width >= 36 && lipgloss.Height(wrapped)+3 <= height
	help := i18n.T("tui.devices.confirm")
	if !fits {
		text, help = i18n.T("group.rebuildResize"), "Esc"
	}
	body := panelStyle(width, height-1, true).MaxHeight(height - 1).Render(text)
	v := tea.NewView(body + "\n" + truncate(help, width))
	v.AltScreen = true
	return v, fits
}

func (d devicePanel) render(width, height int, st apiclient.SyncStatus, nodes apiclient.Nodes) tea.View {
	if d.migrating || d.view.Migration != nil {
		view, _ := d.migrationView(width, height)
		return view
	}
	if d.rebuild {
		view, _ := d.rebuildPrompt(width, height)
		return view
	}
	if d.targets != nil || (d.view.Nearby != nil && d.invitation == "") {
		return d.nearbyView(width, height)
	}
	if d.removalIndex > 0 {
		return d.confirmationsView(width, height)
	}
	online := st.Online()
	g := d.view
	lines := []string{titleStyle.Render(i18n.T("group.title"))}
	if g.State != group.Active {
		lines = append(lines, "")
	}
	switch {
	case d.joining && g.CanPair():
		lines = append(lines, apiclient.JoinLabel(g), i18n.T("group.pairing"), "", i18n.T("group.mergeWarning"), "",
			i18n.T("group.invitePrompt"), i18n.T("tui.devices.input", len(d.joinInput)))
	case g.PendingJoin != "":
		resume, discard, prompt := "group.recover", "group.cancelJoin", "group.confirmCancelJoin"
		if g.MigrationPending {
			resume, discard, prompt = "migration.resume", "migration.cancel", "migration.cancelPending"
			lines = append(lines, i18n.T("migration.pending"), "")
		} else {
			lines = append(lines, i18n.T("group.pending", shortMemberID(g.PendingJoin)), "")
		}
		if d.confirm {
			lines = append(lines, accentStyle.Render(i18n.T(prompt)))
		} else {
			lines = append(lines, "[u] "+i18n.T(resume), "[x] "+i18n.T(discard))
		}
	case g.State == group.Independent:
		lines = append(lines, i18n.T("group.independent"))
		if g.MigrationResidual != "" {
			lines = append(lines, i18n.T("migration.residual", g.MigrationResidual))
		} else if g.CanMigrate {
			lines = append(lines, i18n.T("migration.detached"))
		} else if g.Left && !g.RejoinBlocked {
			lines = append(lines, i18n.T("group.leftHelp"))
		} else if g.PreviousGroup && !g.Left {
			lines = append(lines, i18n.T("group.previous"))
		}
		lines = append(lines, "", "[c] "+i18n.T("group.create"))
	case g.State == group.Active:
		lines = append(lines, i18n.T("group.roster", g.ID, g.Version))
		if x := g.Transfer; x != nil {
			lines = append(lines, i18n.T("transfer."+x.Phase, apiclient.MemberLabel(g, x.Peer)))
			if !d.confirm && !g.SuccessionPending && !g.SuccessionConflict {
				switch x.Phase {
				case "preparing":
					lines = append(lines, "[t] "+i18n.T("transfer.cancel"))
				case "offered":
					lines = append(lines, "[t] "+i18n.T("transfer.accept")+" · [f] "+i18n.T("transfer.decline"))
				}
			}
		} else if g.CanInvite() {
			lines = append(lines, i18n.T("group.role.admin", len(g.Members), shortMemberID(g.MemberID)), "[i] "+i18n.T("group.inviteAction")+" · [x] "+i18n.T("group.cancelInviteAction"))
			if d.invitation == "" && !d.confirm {
				lines = append(lines, "[n] "+i18n.T("near.open"))
			}
			if d.invitation != "" {
				lines = append(lines, i18n.T("group.mergeWarning"), accentStyle.Render(d.note))
				width := max(1, width-4)
				tokenLines := invitationLines(d.invitation, width)
				header := lipgloss.NewStyle().Width(width).Render(strings.Join(lines, "\n"))
				pageSize := max(1, height-lipgloss.Height(header)-6)
				start := min(d.inviteLine, max(0, len(tokenLines)-pageSize))
				end := min(len(tokenLines), start+pageSize)
				lines = append(lines, "")
				lines = append(lines, tokenLines[start:end]...)
				if len(tokenLines) > pageSize {
					lines = append(lines, fmt.Sprintf("[%d-%d/%d]", start+1, end, len(tokenLines)))
				}
			}
			if g.CanEnd() {
				if d.confirm {
					lines = append(lines, accentStyle.Render(i18n.T("group.confirm", g.ID)))
				} else {
					lines = append(lines, "[e] "+i18n.T("group.end"))
				}
			}
		} else {
			lines = append(lines, i18n.T("group.role."+g.Role, len(g.Members), shortMemberID(g.MemberID)))
		}
	case g.State == group.Removed:
		lines = append(lines, i18n.T("group.removedState"), i18n.T("group.removedHelp"))
	case !d.busy && d.err == nil:
		lines = append(lines, errStyle.Render(i18n.T("cli.err.group")))
	}
	if g.RejoinBlocked {
		lines = append(lines, errStyle.Render(i18n.T("api.source_conflict")))
	} else if g.SuccessionConflict {
		lines = append(lines, errStyle.Render(i18n.T("api.group_succession_conflict")))
	} else if g.SuccessionPending {
		lines = append(lines, errStyle.Render(i18n.T("api.group_succession_pending")))
	} else if g.CanPair() && !d.joining && !d.confirm {
		lines = append(lines, "[j] "+apiclient.JoinLabel(g), "[n] "+i18n.T("near.find"))
	}
	if !d.confirm && d.err == nil && d.invitation == "" {
		if g.CanHostMigration {
			lines = append(lines, "[m] "+i18n.T("migration.open"))
		}
		if g.CanMigrate {
			lines = append(lines, "[m] "+i18n.T("migration.title"))
		}
	}
	if g.CanRebuild() && !d.confirm && d.err == nil && d.invitation == "" {
		lines = append(lines, "[w] "+i18n.T("group.rebuild"))
	}
	if g.CanLeave() && !d.joining {
		if d.confirm {
			lines = append(lines, accentStyle.Render(i18n.T("group.confirmLeave", g.ID)))
		} else {
			lines = append(lines, "[l] "+i18n.T("group.leave"))
		}
	}
	if g.AckPending && !d.joining {
		lines = append(lines, apiclient.AckNotice(g), "[u] "+i18n.T("group.retryAck"))
	}
	if d.err != nil {
		lines = append(lines, "", errStyle.Render(d.err.Error()))
	}
	if !d.confirm && !d.joining && d.err == nil && g.State != "" && g.State != group.Unavailable && d.invitation == "" && d.note != i18n.T("group.pairing") {
		if g.State == group.Active && len(g.Members) > 1 {
			if g.PausedAll {
				lines = append(lines, accentStyle.Render(i18n.T("group.pausedAll")))
			} else {
				lines = append(lines, i18n.T("group.sync", online, len(g.Members)-1))
			}
			if st.HasConflict() {
				lines = append(lines, errStyle.Render(i18n.T("group.conflictKeep")), i18n.T("group.conflictJoin"))
			} else if st.MembershipUnconfirmed && g.CanLeave() && !g.SuccessionPending {
				lines = append(lines, i18n.T("group.unconfirmed"))
			} else if online == 0 && !g.SyncPaused() && !g.SuccessionPending && !g.SuccessionConflict {
				lines = append(lines, dimStyle.Render(i18n.T("group.waiting")))
			}
			if g.CanInvite() {
				lines = append(lines, dimStyle.Render(i18n.T("group.leaveAdmin")))
			}
		} else {
			if g.PausedAll {
				lines = append(lines, accentStyle.Render(i18n.T("group.pausedAll")))
			} else if g.State != group.Removed && !g.PreviousGroup {
				lines = append(lines, "", dimStyle.Render(i18n.T("group.pairing")))
			}
		}
	}
	if d.busy {
		lines = append(lines, "", i18n.T("tui.status.loading"))
	} else if d.note != "" && d.err == nil && d.invitation == "" {
		lines = append(lines, accentStyle.Render(d.note))
	}
	help := i18n.T("tui.devices.help")
	if g.State == group.Active && !d.confirm && d.invitation == "" && d.err == nil && !d.busy {
		// Account for wrapped header and status text, leaving room for the frame.
		rows := st.MemberLines(g, nodes)
		global := "group.pauseAll"
		if g.PausedAll {
			global = "group.resumeAll"
		}
		controls := "[g] " + i18n.T(global)
		if d.memberLine < len(g.Members) && g.Members[d.memberLine].ID != g.MemberID {
			action := "group.pause"
			if g.Members[d.memberLine].Paused {
				action = "group.resume"
			}
			controls += " · [p] " + i18n.T(action)
		}
		if g.CanRemoveAt(d.memberLine) {
			controls += " · [t] " + i18n.T("transfer.start") + " · [b] " + i18n.T("group.replace") + " · [d] " + i18n.T("group.remove")
		}
		if d.memberLine >= 0 && d.memberLine < len(g.Members) {
			for _, p := range st.Peers {
				if p.MemberID == g.Members[d.memberLine].ID && p.Online && len(p.Delays) > 0 {
					lines = append(lines, truncate(p.DelayLines()[0], max(1, width-4)))
					break
				}
			}
		}
		lines = append(lines, controls)
		help = i18n.T("tui.devices.pauseHelp")
		w := max(1, width-4)
		body := lipgloss.NewStyle().Width(w).Render(strings.Join(lines, "\n"))
		if height-lipgloss.Height(body) >= 6+min(3, len(rows)) {
			lines = append(lines, dimStyle.Render(truncate(i18n.T("group.pauseHelp"), w)))
			body = lipgloss.NewStyle().Width(w).Render(strings.Join(lines, "\n"))
		}
		room := max(1, height-4-lipgloss.Height(body))
		first := min(max(0, d.memberLine-room+1), max(0, len(rows)-room))
		last := min(len(rows), first+room)
		label := i18n.T("group.members")
		if len(g.Removals) > 0 {
			label += "  [h] " + i18n.T("ack.title")
		}
		if room < len(rows) {
			label += fmt.Sprintf("  %d–%d/%d", first+1, last, len(rows))
		}
		lines = append(lines, titleStyle.Render(label))
		for i, row := range rows[first:last] {
			if i+first == d.memberLine {
				lines = append(lines, accentStyle.Render(truncate("› "+row, w)))
			} else {
				lines = append(lines, truncate("  "+row, w))
			}
		}
	}
	if d.invitation != "" {
		help = i18n.T("tui.devices.inviteHelp")
	}
	if d.confirm {
		if d.transferAction != "" {
			lines = append(lines, accentStyle.Render(i18n.T("transfer.confirm."+d.transferAction, apiclient.MemberLabel(g, d.transferTarget))))
		}
		if d.replaceTarget != "" {
			lines = append(lines, i18n.T("group.mergeWarning"), accentStyle.Render(i18n.T("group.confirmReplace", apiclient.MemberLabel(g, d.replaceTarget))))
		}
		if d.removeTarget != "" {
			lines = append(lines, accentStyle.Render(i18n.T("group.confirmRemove", apiclient.MemberLabel(g, d.removeTarget))))
		}
		help = i18n.T("tui.devices.confirm")
	}
	body := panelStyle(width, height-1, true).MaxHeight(height - 1).Render(strings.Join(lines, "\n"))
	v := tea.NewView(body + "\n" + truncate(help, width))
	v.AltScreen = true
	return v
}

// Keep the selected removal visible while paging through its witnesses.
func (d devicePanel) confirmationsView(width, height int) tea.View {
	w := max(1, width-4)
	event := d.view.Removals[d.removalIndex-1]
	title, rows := apiclient.RemovalLines(d.view, event)
	lines := []string{
		titleStyle.Render(i18n.T("ack.title") + fmt.Sprintf("  %d/%d", d.removalIndex, len(d.view.Removals))),
		truncate(title, w),
		dimStyle.Render(truncate(i18n.T("ack.hint"), w)),
		"",
	}
	room := max(1, height-3-len(lines))
	first := max(0, d.confirmationLine-room+1)
	for i := first; i < min(len(rows), first+room); i++ {
		if i == d.confirmationLine && len(event.Confirmations) > 0 {
			lines = append(lines, accentStyle.Render(truncate("› "+rows[i], w)))
		} else {
			lines = append(lines, truncate("  "+rows[i], w))
		}
	}
	body := panelStyle(width, height-1, true).MaxHeight(height - 1).Render(strings.Join(lines, "\n"))
	v := tea.NewView(body + "\n" + truncate(i18n.T("tui.ack.help"), width))
	v.AltScreen = true
	return v
}

// A stale roster is useful for inspection. Never reuse an invitation,
// approval prompt, live peer indicator or action menu after protection.
func (d devicePanel) offlineView(width, height int, nodes apiclient.Nodes, hint string) tea.View {
	lines := []string{i18n.T("group.title"), i18n.T("cli.offline")}
	switch {
	case d.busy:
		lines = append(lines, i18n.T("tui.status.loading"))
	case d.err != nil:
		lines = append(lines, i18n.T("cli.err.group"))
	case d.view.State == group.Active:
		rows := (apiclient.SyncStatus{}).MemberLines(d.view, nodes)
		room := max(1, height-len(lines)-2)
		start := max(0, d.memberLine-room+1)
		for i := start; i < min(len(rows), start+room); i++ {
			mark := "  "
			if i == d.memberLine {
				mark = "› "
			}
			lines = append(lines, mark+rows[i])
		}
	case d.view.State == group.Independent:
		lines = append(lines, i18n.T("group.independent"))
	case d.view.State == group.Removed:
		lines = append(lines, i18n.T("group.removedState"))
	default:
		lines = append(lines, i18n.T("cli.err.group"))
	}
	lines = append(lines, i18n.T("tui.devices.scroll"), hint)
	for i, s := range lines {
		lines[i] = truncate(s, max(1, width-1))
	}
	v := tea.NewView(strings.Join(lines[max(0, len(lines)-max(1, height)):], "\n"))
	v.AltScreen = true
	return v
}
