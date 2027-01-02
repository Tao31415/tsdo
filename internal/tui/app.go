package tui

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/mattn/go-runewidth"

	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
	appmodel "tsdo/internal/model"
)

type mode int

const (
	modeBrowse mode = iota
	modeAdd
	modeEdit
	modeFilter
	modeConfirmDelete
	modeAddList
	modeMove
	modeDevices
	modeHistory
)

var (
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	dimStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	liveStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	errStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	accentStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	selStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("4"))
	listSelStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10"))
	doneStyle    = lipgloss.NewStyle().Strikethrough(true).Foreground(lipgloss.Color("8"))
)

type app struct {
	history submissionPanel
	client  *apiclient.Client
	stream  *eventStream

	width, height int
	lists         []*appmodel.Entity
	todos         []*appmodel.Entity
	health        apiclient.Health
	syncSt        apiclient.SyncStatus
	nodes         apiclient.Nodes
	origins       []appmodel.OriginEntry
	showNodes     bool
	showOrigins   bool
	devices       devicePanel

	listIdx                 int
	cursor                  int
	mode                    mode
	input                   []rune
	filter                  string
	initialized, unassigned bool
	implicitInbox           bool
	pendingListID           string
	doneFilter              int
	draft                   draft
	saving                  bool
	revision                *atomic.Uint64
	applied                 uint64
	connected               bool
	status                  string
	err                     error
}

type dataMsg struct {
	revision uint64
	lists    []*appmodel.Entity
	todos    []*appmodel.Entity
	syncSt   apiclient.SyncStatus
	health   apiclient.Health
	nodes    apiclient.Nodes
	origins  []appmodel.OriginEntry
}

type errMsg struct{ err error }
type fetchErrMsg struct {
	revision uint64
	err      error
}
type eventMsg struct{ typ string }
type eventErrMsg struct{ err error }
type reconnectMsg struct{}
type tickMsg struct{}
type mutDoneMsg struct {
	draft     bool
	createdIn string
}
type listCreatedMsg struct{ id string }

func Run(client *apiclient.Client) error {
	a := app{
		client:   client,
		health:   apiclient.Health{Protection: client.Protection},
		stream:   newEventStream(client.EventURL()),
		revision: new(atomic.Uint64),
		status:   i18n.T("tui.status.loading"),
	}
	p := tea.NewProgram(a)
	_, err := p.Run()
	return err
}

func (a app) Init() tea.Cmd {
	return tea.Batch(a.fetchCmd(), waitEvent(a.stream), tickCmd())
}

func tickCmd() tea.Cmd {
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return tickMsg{} })
}

func waitEvent(s *eventStream) tea.Cmd {
	return func() tea.Msg {
		typ, err := s.Next()
		if err != nil {
			return eventErrMsg{err}
		}
		return eventMsg{typ}
	}
}

func (a app) fetchCmd() tea.Cmd {
	cl := a.client
	var rev uint64
	if a.revision != nil {
		rev = a.revision.Add(1)
	}
	return func() tea.Msg {
		snap, err := cl.Snapshot()
		if err != nil {
			return fetchErrMsg{rev, err}
		}
		st, err := cl.GetSyncStatus()
		if err != nil {
			st = apiclient.SyncStatus{}
		}
		h, err := cl.GetHealth()
		if err != nil {
			h = apiclient.Health{Protection: cl.Protection}
		}
		n, err := cl.GetNodes()
		if err != nil {
			n = apiclient.Nodes{}
		}
		originPage, err := cl.GetOrigins("", "")
		if err != nil {
			originPage = appmodel.OriginPage{}
		}
		return dataMsg{revision: rev, lists: snap.Lists, todos: snap.Todos, syncSt: st, health: h, nodes: n, origins: originPage.Entries}
	}
}

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case panelReply:
		return a.receivePanel(msg)
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return a, nil
	case dataMsg:
		if a.acceptRevision(msg.revision) {
			a.refreshData(msg)
		}
		return a, nil
	case fetchErrMsg:
		if a.acceptRevision(msg.revision) {
			a.err = msg.err
		}
		return a, nil
	case errMsg:
		a.err = msg.err
		return a, nil
	case draftErrMsg:
		a.err = msg.err
		a.saving = false
		if _, local := msg.err.(apiclient.LocalSizeError); local {
			// The draft can be corrected without a new selection. Leave
			// any block from a concurrent target change in place.
			return a, nil
		}
		a.draft.blocked = true
		return a, a.fetchCmd()
	case mutDoneMsg:
		if msg.draft {
			if msg.createdIn != "" {
				a.pendingListID = msg.createdIn
				a.unassigned = false
				a.implicitInbox = false
			}
			a.closeDraft()
		}
		return a, a.fetchCmd()
	case listCreatedMsg:
		a.closeDraft()
		a.unassigned = false
		a.listIdx = -1
		a.cursor = -1
		a.pendingListID = msg.id
		a.implicitInbox = false
		return a, a.fetchCmd()
	case groupMsg:
		a.devices.joining = false
		a.devices.joinInput = nil
		if a.devices.view.Nearby != nil && msg.view.Nearby == nil && msg.note == "" && msg.err == nil {
			msg.note = i18n.T("near.closed")
			if msg.view.Version > a.devices.view.Version {
				msg.note = i18n.T("group.joined")
			}
		}
		if note := apiclient.NearbyFailure(msg.view); note != "" && msg.err == nil && msg.targets == nil {
			msg.note = note
		}
		// Keep the selected identity across refreshes, never just its row.
		selected := msg.view.MemberID
		if a.devices.view.ID == msg.view.ID && a.devices.memberLine < len(a.devices.view.Members) {
			selected = a.devices.view.Members[a.devices.memberLine].ID
		}
		prev := a.devices
		a.devices = devicePanel{view: msg.view, note: msg.note, err: msg.err, targets: msg.targets}
		if prev.view.ID == msg.view.ID && prev.removalIndex > 0 && prev.removalIndex <= len(msg.view.Removals) {
			a.devices.removalIndex = prev.removalIndex
			last := len(msg.view.Removals[prev.removalIndex-1].Confirmations) - 1
			a.devices.confirmationLine = min(prev.confirmationLine, max(0, last))
		}
		for i, m := range msg.view.Members {
			if m.ID == selected {
				a.devices.memberLine = i
				break
			}
		}
		if m := msg.view.Migration; m != nil && m.Request == "" && prev.view.Migration != nil && m.ID == prev.view.Migration.ID {
			a.devices.invitation, a.devices.inviteLine = prev.invitation, prev.inviteLine
		}
		if msg.invitation.Token != "" {
			a.devices.invitation = msg.invitation.Token
		}
		return a, nil
	case eventMsg:
		a.connected = true
		// Never substitute another group while showing a confirmation.
		if (msg.typ == "group" || msg.typ == "snapshot") && a.mode == modeDevices && !a.devices.confirm && !a.devices.approving && !a.devices.joining && !a.devices.busy {
			cmd := a.deviceCmd("refresh")
			return a, tea.Batch(cmd, a.fetchCmd(), waitEvent(a.stream))
		}
		return a, tea.Batch(a.fetchCmd(), waitEvent(a.stream))
	case eventErrMsg:
		a.connected = false
		return a, tea.Tick(time.Second, func(time.Time) tea.Msg { return reconnectMsg{} })
	case reconnectMsg:
		return a, waitEvent(a.stream)
	case tickMsg:
		return a, tea.Batch(a.fetchCmd(), tickCmd())
	case tea.PasteMsg:
		if a.health.Protection != "" && a.mode != modeFilter {
			return a, nil
		}
		if a.mode == modeHistory {
			return a.panelKey("paste", msg.Content)
		}
		if !a.saving && a.draft.fileKey != "" {
			a.draft.path += msg.Content
			return a, nil
		}
		if !a.saving && (a.mode == modeAdd || a.mode == modeEdit || a.mode == modeAddList || a.mode == modeFilter) {
			a.input = append(a.input, []rune(msg.Content)...)
			return a, nil
		}
		if a.mode == modeDevices && a.devices.joining && !a.devices.busy {
			return a.handleDeviceKey("", strings.TrimSpace(msg.Content))
		}
	case tea.KeyPressMsg:
		return a.handleKey(msg)
	}
	return a, nil
}

func (a app) handleKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if key == "ctrl+c" {
		return a, tea.Quit
	}
	if a.saving {
		return a, nil
	}
	if a.health.Protection != "" {
		// Protection can arrive after a draft or confirmation has opened.
		// Do not forward even navigation keys to a stale action prompt.
		switch a.mode {
		case modeHistory:
			p := a.history
			if key == "esc" || key == "escape" {
				return a.panelKey(key, "")
			}
			if p.view != "deleted" || p.question != "" || len(p.inputs) > 0 || p.deleted != nil {
				return a, nil
			}
			switch key {
			case "d", "enter", "left", "right", "[", "]", "g", "j", "k", "up", "down":
				return a.panelKey(key, "")
			}
			return a, nil
		case modeDevices:
			switch key {
			case "esc", "escape", "q", "v":
				a.mode = modeBrowse
			case "j", "down":
				if a.devices.memberLine+1 < len(a.devices.view.Members) {
					a.devices.memberLine++
				}
			case "k", "up":
				a.devices.memberLine = max(0, a.devices.memberLine-1)
			case "r":
				if !a.devices.busy {
					return a, a.deviceCmd("refresh")
				}
			}
			return a, nil
		case modeBrowse:
			switch key {
			case "b":
				return a.loadPanel("deleted", nil, "")
			case "q", "up", "k", "down", "j", "g", "G", "left", "h", "shift+tab", "right", "l", "tab", "u", "f", "/", "esc", "escape", "v", "n", "o":
			default:
				return a, nil
			}
		case modeFilter:
			// Local filtering never submits a change.
		default:
			if key == "esc" || key == "escape" {
				a.closeDraft()
			}
			return a, nil
		}
	}
	switch a.mode {
	case modeHistory:
		return a.panelKey(key, k.Text)
	case modeDevices:
		return a.handleDeviceKey(key, k.Text)
	case modeAdd, modeEdit, modeFilter, modeAddList, modeMove:
		return a.handleInputKey(k, key)
	case modeConfirmDelete:
		if key == "y" || key == "Y" {
			return a.submitDraft()
		}
		a.closeDraft()
		a.status = i18n.T("tui.status.deleteCancelled")
		return a, nil
	}
	if (a.showNodes || a.showOrigins) && key != "n" && key != "o" && key != "v" && key != "q" && key != "ctrl+r" {
		if key == "esc" || key == "escape" {
			a.showNodes, a.showOrigins = false, false
		}
		return a, nil
	}
	switch key {
	case "b":
		return a.loadPanel("history", nil, "")
	case "q":
		return a, tea.Quit
	case "up", "k":
		if a.cursor > 0 {
			a.cursor--
		}
	case "down", "j":
		if a.cursor < len(a.visibleTodos())-1 {
			a.cursor++
		}
	case "g":
		a.cursor = 0
	case "G":
		if n := len(a.visibleTodos()); n > 0 {
			a.cursor = n - 1
		}
	case "left", "h", "shift+tab":
		a.switchList(-1)
	case "right", "l", "tab":
		a.switchList(1)
	case "u":
		a.unassigned = true
		a.implicitInbox = false
		a.listIdx = -1
		a.selectFirst()
	case "f":
		old := a.currentTodo()
		a.doneFilter = (a.doneFilter + 1) % 3
		a.keepTodo(old)
	case " ", "space":
		return a.toggleCurrent()
	case "a":
		a.beginAdd()
	case "A":
		a.beginDraft(modeAddList, nil)
	case "e", "d", "m":
		if t := a.currentTodo(); t != nil {
			if key == "m" && len(a.lists) == 0 {
				a.status = i18n.T("input.selection")
				return a, nil
			}
			a.beginDraft(map[string]mode{"e": modeEdit, "d": modeConfirmDelete, "m": modeMove}[key], t)
			if key == "e" {
				a.input = []rune(t.Str("title"))
			}
			if key == "m" {
				a.chooseList(1)
			}
		}
	case "0", "1", "2", "3":
		if t := a.currentTodo(); t != nil {
			p := int(key[0] - '0')
			if p == t.Int("priority") {
				return a, nil
			}
			id := t.ID
			cl := a.client
			a.status = i18n.T("tui.status.priority", p)
			return a, func() tea.Msg {
				if _, err := cl.PatchTodo(id, todoFields(t, map[string]any{"priority": p})); err != nil {
					return errMsg{err}
				}
				return mutDoneMsg{}
			}
		}
	case "/":
		a.mode = modeFilter
		a.input = []rune(a.filter)
	case "esc", "escape":
		old := a.currentTodo()
		a.filter = ""
		a.keepTodo(old)
	case "v":
		a.mode = modeDevices
		a.devices = devicePanel{}
		cmd := a.deviceCmd("refresh")
		return a, cmd
	case "n":
		a.showNodes = !a.showNodes
		a.showOrigins = false
		return a, nil
	case "o":
		a.showOrigins = !a.showOrigins
		a.showNodes = false
		if a.showOrigins {
			return a, a.fetchCmd()
		}
		return a, nil
	case "ctrl+r":
		cl := a.client
		a.status = i18n.T("tui.status.sync")
		return a, func() tea.Msg {
			if err := cl.SyncNow(); err != nil {
				return errMsg{err}
			}
			return mutDoneMsg{}
		}
	}
	return a, nil
}

func (a app) toggleCurrent() (tea.Model, tea.Cmd) {
	t := a.currentTodo()
	if t == nil {
		return a, nil
	}
	id := t.ID
	done := !t.Bool("done")
	cl := a.client
	return a, func() tea.Msg {
		if _, err := cl.PatchTodo(id, todoFields(t, map[string]any{"done": done})); err != nil {
			return errMsg{err}
		}
		return mutDoneMsg{}
	}
}

func (a app) offlineHint() string {
	switch a.health.Protection {
	case "":
		return ""
	case "upgradeRequired":
		return i18n.T("tui.upgrade")
	default:
		return i18n.T("tui.offline")
	}
}

func (a app) View() tea.View {
	width := a.width
	if width <= 0 {
		width = 100
	}
	height := a.height
	if height <= 0 {
		height = 32
	}

	if a.mode == modeHistory {
		return a.history.render(width, height, a.offlineHint())
	}
	if a.mode == modeDevices {
		if hint := a.offlineHint(); hint != "" {
			return a.devices.offlineView(width, height, a.nodes, hint)
		}
		return a.devices.render(width, height, a.syncSt, a.nodes)
	}

	// Header and footer are fixed bands; the middle panel area takes the
	// remaining height. This keeps the whole view inside the terminal.
	var header strings.Builder
	peersOnline := a.syncSt.Online()
	conn := dimStyle.Render(i18n.T("tui.conn.offline"))
	if a.connected {
		conn = liveStyle.Render(i18n.T("tui.conn.live"))
	}
	host := a.nodes.Self.Hostname
	if host == "" {
		host = a.health.Net.Hostname
	}
	if host == "" {
		host = i18n.T("tui.local")
	}
	header.WriteString(fmt.Sprintf("%s  %s%s  %s%d/%d  %s\n",
		titleStyle.Render("tsdo"), i18n.T("tui.field.host"), host,
		i18n.T("tui.field.peers"), peersOnline, len(a.syncSt.Peers), conn))
	if line := a.selfLine(); line != "" {
		header.WriteString(dimStyle.Render(truncate(line, width)) + "\n")
	}
	if a.syncSt.HasConflict() {
		header.WriteString(errStyle.Render(truncate(i18n.T("api.source_conflict"), width)) + "\n")
	} else if line := a.peerLine(); line != "" {
		header.WriteString(dimStyle.Render(truncate(i18n.T("tui.field.peers")+" "+line, width)) + "\n")
	}
	pending := 0
	for _, t := range a.todos {
		if t.Incomplete {
			pending++
		}
	}
	if pending > 0 {
		header.WriteString(dimStyle.Render(truncate(i18n.T("input.pending", pending), width)))
	}
	header.WriteString("\n")

	help, hint := a.inputHelp()
	statusText := i18n.T("tui.field.state", a.health.Net.State, a.health.Net.Hostname)
	switch {
	case a.err != nil:
		statusText = a.err.Error()
	case hint != "":
		statusText = hint
	case a.status != "":
		statusText = a.status
	}
	if a.health.Protection != "" {
		help = i18n.T("cli.offline")
		statusText = a.offlineHint()
	}
	var footer strings.Builder
	if extra := a.selectionLine(); extra != "" {
		footer.WriteString(truncate(extra, width) + "\n")
	}
	footer.WriteString(truncate(help, width) + "\n")
	footer.WriteString(truncate(statusText, width) + "\n")

	headerLines := strings.Count(header.String(), "\n")
	footerLines := strings.Count(footer.String(), "\n")
	bodyH := height - headerLines - footerLines
	if bodyH < 3 {
		bodyH = 3
	}

	var body string
	if a.showOrigins {
		body = a.originsPanel(width, bodyH)
	} else if a.showNodes {
		body = a.nodesPanel(width, bodyH)
	} else {
		leftW := (width - 2) / 4
		leftW = max(10, min(28, leftW))
		rightW := width - 2 - leftW
		if rightW < 10 {
			rightW = 10
			leftW = max(6, width-2-rightW)
		}
		leftStyle := panelStyle(leftW, bodyH, false)
		rightStyle := panelStyle(rightW, bodyH, true)
		leftContentW := leftW - leftStyle.GetHorizontalFrameSize()
		rightContentW := rightW - rightStyle.GetHorizontalFrameSize()
		contentH := bodyH - leftStyle.GetVerticalFrameSize()
		if contentH < 1 {
			contentH = 1
		}

		visible := a.visibleTodos()
		leftLines := make([]string, 0, contentH)
		rightLines := make([]string, 0, contentH)
		selectedList := a.listIdx
		if a.unassigned {
			selectedList = len(a.lists)
		}
		firstList := max(0, selectedList-contentH+1)
		firstRow := max(0, a.cursor-contentH+1)
		counts := a.listCounts()
		for i := 0; i < contentH; i++ {
			var left, right string
			idx := firstList + i
			if idx <= len(a.lists) {
				label, count := i18n.T("input.unassigned"), counts[""]
				if idx < len(a.lists) {
					l := a.lists[idx]
					label, count = plain(i18n.DisplayListName(l.Str("name"))), counts[l.ID]
				}
				mark := "  "
				if idx == selectedList {
					mark = "> "
				}
				txt := truncate(fmt.Sprintf("%s%d %s", mark, count, label), leftContentW)
				left = txt
				if idx == selectedList {
					left = listSelStyle.Render(padRight(txt, leftContentW))
				}
			}
			if firstRow+i < len(visible) {
				t := visible[firstRow+i]
				line := todoLine(t)
				if origin := a.originHost(t.ID); origin != "" {
					line += " ~" + origin
				}
				line = truncate(line, rightContentW)
				switch {
				case firstRow+i == a.cursor:
					right = selStyle.Render(padRight(line, rightContentW))
				case t.Bool("done"):
					right = doneStyle.Render(line)
				default:
					right = line
				}
			} else if i == 0 && len(visible) == 0 {
				right = dimStyle.Render(truncate(i18n.T("tui.empty.hint"), rightContentW))
			}
			leftLines = append(leftLines, left)
			rightLines = append(rightLines, right)
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			leftStyle.Render(strings.Join(leftLines, "\n")),
			rightStyle.Render(strings.Join(rightLines, "\n")),
		)
	}

	v := tea.NewView(header.String() + body + "\n" + strings.TrimSuffix(footer.String(), "\n"))
	v.AltScreen = true
	return v
}

func panelStyle(w, h int, highlight bool) lipgloss.Style {
	s := lipgloss.NewStyle().
		Width(w).Height(h).
		Padding(0, 1).
		Border(lipgloss.RoundedBorder())
	if highlight {
		return s.BorderForeground(lipgloss.Color("12"))
	}
	return s.BorderForeground(lipgloss.Color("240"))
}

func rttLabel(ms, us int64) string {
	if ms <= 0 && us <= 0 {
		return ""
	}
	if ms > 0 || us >= 1000 {
		v := ms
		if v == 0 {
			v = us / 1000
		}
		return fmt.Sprintf("%dms", v)
	}
	return fmt.Sprintf("%dµs", us)
}

func (a app) peerLine() string {
	if a.syncSt.PausedAll {
		return i18n.T("group.pausedAll")
	}
	parts := []string{}
	for _, p := range a.syncSt.Peers {
		label := p.Node
		if p.Paused {
			parts = append(parts, label+" "+i18n.T("group.paused"))
			continue
		}
		if !p.Online {
			label += "!"
		} else if lines := p.DelayLines(); len(lines) > 0 {
			label += " " + i18n.T("sync.pending") + " · " + lines[0]
		}
		if rtt := rttLabel(p.RTTMS, p.RTTUS); rtt != "" {
			label += " " + rtt
		}
		parts = append(parts, label)
	}
	return strings.Join(parts, " · ")
}

func (a app) selfLine() string {
	s := a.nodes.Self
	parts := []string{}
	if len(s.IPs) > 0 {
		parts = append(parts, s.IPs[0])
	}
	if s.Hostname != "" {
		parts = append(parts, s.Hostname)
	}
	if s.Account != "" {
		parts = append(parts, s.Account)
	}
	if s.Platform != "" {
		parts = append(parts, s.Platform)
	}
	if s.Username != "" {
		parts = append(parts, "user:"+s.Username)
	}
	if s.SyncIP != "" {
		parts = append(parts, i18n.T("tui.origin.sync")+":"+s.SyncIP)
	}
	if s.VerifyIP != "" {
		parts = append(parts, i18n.T("tui.origin.verify")+":"+s.VerifyIP)
	}
	if len(s.Candidates) > 0 {
		parts = append(parts, i18n.T("tui.origin.candidates")+":"+strings.Join(s.Candidates, ","))
	}
	return strings.Join(parts, " · ")
}

func (a app) originHost(id string) string {
	node := a.nodes.Targets[id]
	if node == "" {
		return ""
	}
	return a.nodes.Label(node)
}

func (a app) originsPanel(width, h int) string {
	style := panelStyle(width, h, false)
	contentW := width - style.GetHorizontalFrameSize()
	contentH := h - style.GetVerticalFrameSize()
	if contentH < 1 {
		contentH = 1
	}
	lines := []string{titleStyle.Render(truncate(i18n.T("tui.nodes.title"), contentW)),
		dimStyle.Render(truncate(i18n.T("origin.help"), contentW)), ""}
	for _, entry := range a.origins {
		for _, line := range apiclient.OriginLines(entry) {
			lines = append(lines, truncate(line, contentW))
			if len(lines) >= contentH {
				break
			}
		}
		if len(lines) >= contentH {
			break
		}
		lines = append(lines, "")
	}
	if len(a.origins) == 0 {
		lines = append(lines, i18n.T("tui.nodes.empty"))
	}
	if len(lines) > contentH {
		lines = lines[:contentH]
	}
	for len(lines) < contentH {
		lines = append(lines, "")
	}
	return style.Render(strings.Join(lines, "\n"))
}

func (a app) nodesPanel(width, h int) string {
	style := panelStyle(width, h, false)
	contentW := width - style.GetHorizontalFrameSize()
	contentH := h - style.GetVerticalFrameSize()
	if contentH < 1 {
		contentH = 1
	}

	lines := []string{
		titleStyle.Render(truncate(i18n.T("tui.nodes.title"), contentW)),
		dimStyle.Render(truncate(i18n.T("tui.nodes.subtitle"), contentW)),
		"",
	}
	type rttPair struct{ ms, us int64 }
	rttByNode := map[string]rttPair{}
	for _, p := range a.syncSt.Peers {
		rttByNode[p.Node] = rttPair{p.RTTMS, p.RTTUS}
	}
	for _, n := range a.nodes.Nodes {
		node := n.Node
		if len(node) > 8 {
			node = node[:8]
		}
		rtt := ""
		if v := rttByNode[n.Node]; v.ms > 0 || v.us > 0 {
			rtt = rttLabel(v.ms, v.us)
		}
		row := fmt.Sprintf("%-9s %-16s %-22s %-8s %-12s %-8s",
			node, n.Hostname, n.Account, n.Platform, n.Username, rtt)
		lines = append(lines, truncate(row, contentW))
		for _, detail := range originDetails(n) {
			lines = append(lines, "  "+truncate(detail, max(1, contentW-2)))
		}
	}
	if len(a.nodes.Nodes) == 0 {
		lines = append(lines, i18n.T("tui.nodes.empty"))
	}
	if len(lines) > contentH {
		lines = lines[:contentH]
	}
	for len(lines) < contentH {
		lines = append(lines, "")
	}
	return style.Render(strings.Join(lines, "\n"))
}

func originDetails(n apiclient.NodeInfo) []string {
	var details []string
	if len(n.IPs) > 0 {
		details = append(details, strings.Join(n.IPs, ","))
	}
	if n.SyncIP != "" {
		details = append(details, i18n.T("tui.origin.sync")+": "+n.SyncIP)
	}
	if n.VerifyIP != "" {
		details = append(details, i18n.T("tui.origin.verify")+": "+n.VerifyIP)
	}
	if len(n.Candidates) > 0 {
		details = append(details, i18n.T("tui.origin.candidates")+": "+strings.Join(n.Candidates, ","))
	}
	return details
}

func todoLine(t *appmodel.Entity) string {
	box := "[ ]"
	if t.Bool("done") {
		box = "[x]"
	}
	if t.Incomplete {
		box = i18n.T("input.incomplete")
	}
	if reason := assignmentHint(t); reason != "" {
		box += " " + reason
	}
	line := fmt.Sprintf("%s P%d %s", box, t.Int("priority"), plain(t.Str("title")))
	if due := i18n.DisplayTime(t.Str("due")); due != "" {
		line += "  (" + due + ")"
	}
	return line
}

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= w {
		return s
	}
	if w <= 2 {
		return runewidth.Truncate(s, w, "")
	}
	return runewidth.Truncate(s, w, "…")
}

func padRight(s string, w int) string {
	return runewidth.FillRight(s, w)
}
