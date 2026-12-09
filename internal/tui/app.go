package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/mattn/go-runewidth"

	"tsdo/internal/apiclient"
	appmodel "tsdo/internal/model"
)

type mode int

const (
	modeBrowse mode = iota
	modeAdd
	modeEdit
	modeFilter
	modeConfirmDelete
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
	client *apiclient.Client
	stream *eventStream

	width, height int
	lists         []*appmodel.Entity
	todos         []*appmodel.Entity
	health        apiclient.Health
	syncSt        apiclient.SyncStatus
	nodes         apiclient.Nodes
	showNodes     bool
	showBanner    bool

	listIdx int
	cursor  int
	mode    mode
	input   []rune
	filter  string
	editID  string
	delID   string
	delName string

	connected bool
	status    string
	err       error
}

type dataMsg struct {
	lists  []*appmodel.Entity
	todos  []*appmodel.Entity
	syncSt apiclient.SyncStatus
	health apiclient.Health
	nodes  apiclient.Nodes
}

type errMsg struct{ err error }
type eventMsg struct{ typ string }
type eventErrMsg struct{ err error }
type reconnectMsg struct{}
type tickMsg struct{}
type bannerTimeoutMsg struct{}
type mutDoneMsg struct{}

func Run(client *apiclient.Client) error {
	a := app{
		client:     client,
		stream:     newEventStream(client.EventURL()),
		status:     "loading …",
		showBanner: bannerEnabled(),
	}
	p := tea.NewProgram(a)
	_, err := p.Run()
	return err
}

func (a app) Init() tea.Cmd {
	return tea.Batch(a.fetchCmd(), waitEvent(a.stream), tickCmd(), bannerTimeoutCmd())
}

func tickCmd() tea.Cmd {
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return tickMsg{} })
}

func bannerTimeoutCmd() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return bannerTimeoutMsg{} })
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
	return func() tea.Msg {
		lists, err := cl.GetLists()
		if err != nil {
			return errMsg{err}
		}
		todos, err := cl.GetTodos("", true)
		if err != nil {
			return errMsg{err}
		}
		st, err := cl.GetSyncStatus()
		if err != nil {
			st = apiclient.SyncStatus{}
		}
		h, err := cl.GetHealth()
		if err != nil {
			h = apiclient.Health{}
		}
		n, err := cl.GetNodes()
		if err != nil {
			n = apiclient.Nodes{}
		}
		return dataMsg{lists: lists, todos: todos, syncSt: st, health: h, nodes: n}
	}
}

func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return a, nil
	case dataMsg:
		a.lists = msg.lists
		a.todos = msg.todos
		a.syncSt = msg.syncSt
		a.health = msg.health
		a.nodes = msg.nodes
		a.err = nil
		a.status = ""
		a.clamp()
		return a, nil
	case errMsg:
		a.err = msg.err
		return a, nil
	case mutDoneMsg:
		return a, a.fetchCmd()
	case eventMsg:
		a.connected = true
		return a, tea.Batch(a.fetchCmd(), waitEvent(a.stream))
	case eventErrMsg:
		a.connected = false
		return a, tea.Tick(time.Second, func(time.Time) tea.Msg { return reconnectMsg{} })
	case reconnectMsg:
		return a, waitEvent(a.stream)
	case tickMsg:
		return a, tea.Batch(a.fetchCmd(), tickCmd())
	case bannerTimeoutMsg:
		a.showBanner = false
		return a, nil
	case tea.KeyPressMsg:
		a.showBanner = false // any key dismisses the startup banner
		return a.handleKey(msg)
	}
	return a, nil
}

func (a app) handleKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if key == "ctrl+c" {
		return a, tea.Quit
	}
	switch a.mode {
	case modeAdd, modeEdit, modeFilter:
		return a.handleInputKey(k, key)
	case modeConfirmDelete:
		switch key {
		case "y", "Y":
			id := a.delID
			a.mode = modeBrowse
			a.delID = ""
			a.delName = ""
			if id == "" {
				return a, nil
			}
			cl := a.client
			return a, func() tea.Msg {
				if err := cl.DeleteTodo(id); err != nil {
					return errMsg{err}
				}
				return mutDoneMsg{}
			}
		default:
			a.mode = modeBrowse
			a.delID = ""
			a.delName = ""
			a.status = "delete cancelled"
		}
		return a, nil
	}

	switch key {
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
		if len(a.lists) > 0 {
			a.listIdx = (a.listIdx - 1 + len(a.lists)) % len(a.lists)
			a.cursor = 0
		}
	case "right", "l", "tab":
		if len(a.lists) > 0 {
			a.listIdx = (a.listIdx + 1) % len(a.lists)
			a.cursor = 0
		}
	case " ", "space":
		return a.toggleCurrent()
	case "a":
		a.mode = modeAdd
		a.input = nil
	case "e":
		if t := a.currentTodo(); t != nil {
			a.mode = modeEdit
			a.editID = t.ID
			a.input = []rune(t.Str("title"))
		}
	case "d":
		if t := a.currentTodo(); t != nil {
			a.mode = modeConfirmDelete
			a.delID = t.ID
			a.delName = t.Str("title")
		}
	case "0", "1", "2", "3":
		if t := a.currentTodo(); t != nil {
			p := int(key[0] - '0')
			id := t.ID
			cl := a.client
			a.status = fmt.Sprintf("priority P%d …", p)
			return a, func() tea.Msg {
				if _, err := cl.PatchTodo(id, map[string]any{"priority": p}); err != nil {
					return errMsg{err}
				}
				return mutDoneMsg{}
			}
		}
	case "/":
		a.mode = modeFilter
		a.input = []rune(a.filter)
	case "esc", "escape":
		a.filter = ""
		a.cursor = 0
	case "n":
		a.showNodes = !a.showNodes
		return a, nil
	case "ctrl+r":
		cl := a.client
		a.status = "sync requested"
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
		if _, err := cl.PatchTodo(id, map[string]any{"done": done}); err != nil {
			return errMsg{err}
		}
		return mutDoneMsg{}
	}
}

func (a app) handleInputKey(k tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "escape":
		a.mode = modeBrowse
		a.input = nil
		a.editID = ""
		return a, nil
	case "enter":
		text := strings.TrimSpace(string(a.input))
		cl := a.client
		switch a.mode {
		case modeAdd:
			a.mode = modeBrowse
			a.input = nil
			if text == "" {
				return a, nil
			}
			listID := a.currentListID()
			return a, func() tea.Msg {
				if _, err := cl.CreateTodo(listID, text, "", 2, ""); err != nil {
					return errMsg{err}
				}
				return mutDoneMsg{}
			}
		case modeEdit:
			id := a.editID
			a.mode = modeBrowse
			a.editID = ""
			a.input = nil
			if text == "" || id == "" {
				return a, nil
			}
			return a, func() tea.Msg {
				if _, err := cl.PatchTodo(id, map[string]any{"title": text}); err != nil {
					return errMsg{err}
				}
				return mutDoneMsg{}
			}
		case modeFilter:
			a.filter = text
			a.mode = modeBrowse
			a.input = nil
			a.cursor = 0
			return a, nil
		}
		return a, nil
	case "backspace":
		if len(a.input) > 0 {
			a.input = a.input[:len(a.input)-1]
		}
		return a, nil
	case "ctrl+u":
		a.input = nil
		return a, nil
	}
	if k.Text != "" {
		a.input = append(a.input, []rune(k.Text)...)
	}
	return a, nil
}

func (a app) currentListID() string {
	if len(a.lists) == 0 || a.listIdx >= len(a.lists) {
		return ""
	}
	return a.lists[a.listIdx].ID
}

func (a app) visibleTodos() []*appmodel.Entity {
	id := a.currentListID()
	f := strings.ToLower(a.filter)
	out := make([]*appmodel.Entity, 0, len(a.todos))
	for _, t := range a.todos {
		if id != "" && t.Str("list_id") != id {
			continue
		}
		if f != "" && !strings.Contains(strings.ToLower(t.Str("title")+" "+t.Str("notes")), f) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (a app) currentTodo() *appmodel.Entity {
	v := a.visibleTodos()
	if a.cursor >= 0 && a.cursor < len(v) {
		return v[a.cursor]
	}
	return nil
}

func (a *app) clamp() {
	if len(a.lists) == 0 {
		a.listIdx = 0
	} else if a.listIdx >= len(a.lists) {
		a.listIdx = len(a.lists) - 1
	}
	if n := len(a.visibleTodos()); a.cursor >= n {
		a.cursor = n - 1
	}
	if a.cursor < 0 {
		a.cursor = 0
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

	var b strings.Builder
	bannerLines := 0
	if a.showBanner && width >= bannerWidth {
		for _, line := range strings.Split(banner, "\n") {
			b.WriteString(accentStyle.Render(line) + "\n")
		}
		b.WriteString("\n")
		bannerLines = 7
	}

	peersOnline := 0
	for _, p := range a.syncSt.Peers {
		if p.Online {
			peersOnline++
		}
	}
	conn := dimStyle.Render("○ offline")
	if a.connected {
		conn = liveStyle.Render("● live")
	}
	host := a.nodes.Self.Hostname
	if host == "" {
		host = a.health.Net.Hostname
	}
	if host == "" {
		host = "local"
	}
	b.WriteString(fmt.Sprintf("%s  host:%s  peers:%d/%d  %s\n",
		titleStyle.Render("tsdo"), host, peersOnline, len(a.syncSt.Peers), conn))
	if line := a.selfLine(); line != "" {
		b.WriteString(dimStyle.Render(truncate(line, width)) + "\n")
	}
	if line := a.peerLine(); line != "" {
		b.WriteString(dimStyle.Render(truncate("peers: "+line, width)) + "\n")
	}
	b.WriteString("\n")

	if a.showNodes {
		return a.nodesView(width, height-7-bannerLines)
	}

	leftW := width / 4
	if leftW < 16 {
		leftW = 16
	}
	if leftW > 28 {
		leftW = 28
	}
	rightW := width - leftW - 2
	if rightW < 10 {
		rightW = 10
	}
	bodyH := height - 7 - bannerLines
	if bodyH < 3 {
		bodyH = 3
	}

	visible := a.visibleTodos()
	a.clamp()
	for i := 0; i < bodyH; i++ {
		var left string
		if i < len(a.lists) {
			l := a.lists[i]
			mark := "  "
			if i == a.listIdx {
				mark = "> "
			}
			open := 0
			for _, t := range a.todos {
				if t.Str("list_id") == l.ID && !t.Bool("done") {
					open++
				}
			}
			txt := fmt.Sprintf("%s%s (%d)", mark, l.Str("name"), open)
			padded := padRight(truncate(txt, leftW), leftW)
			if i == a.listIdx {
				left = listSelStyle.Render(padded)
			} else {
				left = padded
			}
		} else {
			left = padRight("", leftW)
		}

		var right string
		if i < len(visible) {
			t := visible[i]
			line := todoLine(t)
			if host := a.originHost(t.ID); host != "" {
				line += " ~" + host
			}
			padded := padRight(truncate(line, rightW), rightW)
			switch {
			case i == a.cursor:
				right = selStyle.Render(padded)
			case t.Bool("done"):
				right = doneStyle.Render(padded)
			default:
				right = padded
			}
		} else if i == 0 && len(visible) == 0 {
			right = dimStyle.Render(padRight("按 a 添加待办", rightW))
		} else {
			right = padRight("", rightW)
		}
		b.WriteString(left + "  " + right + "\n")
	}

	switch a.mode {
	case modeAdd:
		b.WriteString("\n" + accentStyle.Render("new todo> ") + string(a.input) + "▌")
	case modeEdit:
		b.WriteString("\n" + accentStyle.Render("edit> ") + string(a.input) + "▌")
	case modeFilter:
		b.WriteString("\n" + accentStyle.Render("filter> ") + string(a.input) + "▌")
	case modeConfirmDelete:
		b.WriteString("\n" + errStyle.Render(fmt.Sprintf("delete %q? y/n", a.delName)))
	default:
		b.WriteString("\n" + dimStyle.Render("j/k move · space done · a add · e edit · d del · 0-3 prio · h/l list · / filter · n nodes · ctrl+r sync · q quit"))
	}
	b.WriteString("\n")
	switch {
	case a.err != nil:
		b.WriteString(errStyle.Render(a.err.Error()))
	case a.status != "":
		b.WriteString(dimStyle.Render(a.status))
	default:
		b.WriteString(dimStyle.Render(fmt.Sprintf("state:%s host:%s", a.health.Net.State, a.health.Net.Hostname)))
	}

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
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
	parts := []string{}
	for _, p := range a.syncSt.Peers {
		label := p.Hostname
		if !p.Online {
			label += "!"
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
	return strings.Join(parts, " · ")
}

func (a app) originHost(id string) string {
	node := a.nodes.Targets[id]
	if node == "" {
		return ""
	}
	for _, n := range a.nodes.Nodes {
		if n.Node == node {
			if n.Hostname != "" {
				return n.Hostname
			}
			break
		}
	}
	if len(node) > 8 {
		return node[:8]
	}
	return node
}

func (a app) nodesView(width, h int) tea.View {
	var b strings.Builder
	b.WriteString(titleStyle.Render("known machines") + "\n")
	b.WriteString(dimStyle.Render("origin metadata from synced op log") + "\n\n")
	type rttPair struct{ ms, us int64 }
	rttByHost := map[string]rttPair{}
	for _, p := range a.syncSt.Peers {
		rttByHost[p.Hostname] = rttPair{p.RTTMS, p.RTTUS}
	}
	rows := []string{}
	for _, n := range a.nodes.Nodes {
		ip := ""
		if len(n.IPs) > 0 {
			ip = n.IPs[0]
		}
		node := n.Node
		if len(node) > 8 {
			node = node[:8]
		}
		rtt := ""
		if v := rttByHost[n.Hostname]; v.ms > 0 || v.us > 0 {
			rtt = rttLabel(v.ms, v.us)
		}
		rows = append(rows, fmt.Sprintf("%-9s %-16s %-22s %-8s %-12s %-8s %s",
			node, n.Hostname, n.Account, n.Platform, n.Username, rtt, ip))
	}
	if len(rows) == 0 {
		rows = append(rows, "(no ops yet)")
	}
	for i := 0; i < h && i < len(rows); i++ {
		b.WriteString(truncate(rows[i], width) + "\n")
	}
	b.WriteString("\n" + dimStyle.Render("n close · q quit"))
	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

func todoLine(t *appmodel.Entity) string {
	box := "[ ]"
	if t.Bool("done") {
		box = "[x]"
	}
	line := fmt.Sprintf("%s P%d %s", box, t.Int("priority"), t.Str("title"))
	if due := t.Str("due"); due != "" {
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
