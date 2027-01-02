package tui

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/mattn/go-runewidth"
	"tsdo/internal/apiclient"
	"tsdo/internal/control"
	"tsdo/internal/i18n"
	"tsdo/internal/reminder"
)

type submissionPanel struct {
	view             string
	stack            []string
	next             string
	rows             []string
	ids              []string
	generations      []string
	selected         int
	pending          []reminder.Item
	showMuted        bool
	scope            control.Scope
	detail           *apiclient.Progress
	deleted          *apiclient.TodoDetail
	destination      int
	options          []apiclient.ListTarget
	labels           []string
	serial           uint64
	busy             bool
	notice, question string
	inputs           []string
	field            int
	file             bool
	text             string
	values           map[string]string
}

type panelReply struct {
	panel   submissionPanel
	err     error
	written bool
}

func (p *submissionPanel) row(id, label string) {
	p.ids = append(p.ids, id)
	p.rows = append(p.rows, plain(label))
}

func (a app) loadPanel(view string, stack []string, id string) (tea.Model, tea.Cmd) {
	cl := a.client
	p := submissionPanel{view: view, stack: stack, serial: a.history.serial + 1, destination: -1}
	p.showMuted = view == "pending" && a.history.showMuted
	a.mode = modeHistory
	a.history = p
	a.history.busy = true
	return a, func() tea.Msg {
		var err error
		cursor := ""
		if len(stack) > 0 {
			cursor = stack[len(stack)-1]
		}
		switch {
		case view == "pending":
			p.pending, err = cl.Pending()
			p.scope, _ = cl.Scope()
			if !p.showMuted {
				p.pending = slices.DeleteFunc(p.pending, func(x reminder.Item) bool { return x.Muted })
			}
			for _, x := range p.pending {
				action := x.Action()
				label := i18n.T("sub."+action.Kind) + " · " + i18n.T("sub."+action.Phase)
				if x.Muted {
					label += " · " + i18n.T("sub.muted")
				}
				if x.End != nil && x.Attempt != nil {
					label += " + " + i18n.T("sub."+x.Attempt.Kind)
				}
				if x.Scope != p.scope {
					label = i18n.T("sub.other") + " · " + label
				}
				p.row(x.ID, x.ID+" "+label+" "+x.Generation)
			}
		case id != "" && view == "history":
			var progress apiclient.Progress
			id, generation, qualified := strings.Cut(id, "@")
			if qualified && !control.IsHex(generation, 32) {
				return panelReply{panel: p, err: errors.New(i18n.T("sub.generation"))}
			}
			progress, err = cl.SubmissionAt(id, generation)
			if err == nil {
				p.detail = &progress
			}
		case id != "":
			d, e := cl.GetTodo(id)
			if e != nil {
				return panelReply{panel: p, err: e}
			}
			if !d.Todo.Bool("deleted") {
				p.notice = i18n.T("input.visible")
				break
			}
			p.deleted = &d
			if d.Todo.Assignment != "active" {
				var s apiclient.Snapshot
				s, err = cl.Snapshot()
				for _, l := range s.Lists {
					p.options = append(p.options, apiclient.ListTarget{ID: l.ID, Version: l.EntityVersion})
					p.labels = append(p.labels, l.ID+" "+plain(l.Str("name")))
				}
			}
		case view == "deleted":
			page, e := cl.Deleted(cursor)
			err, p.next = e, page.Next
			for _, x := range page.Entries {
				stamp := i18n.T("sub.when")
				if x.DeletedAt != nil {
					stamp = time.UnixMilli(*x.DeletedAt).Format("2006-01-02 15:04")
				}
				p.row(x.ID, x.ID+" "+stamp+" "+x.Assignment+" "+x.Title)
			}
		default:
			page, e := cl.History(cursor)
			err, p.next = e, page.Next
			for _, x := range page.Entries {
				label := i18n.T("sub." + x.State)
				if x.State == control.StateUnknown {
					label = i18n.T("sub.unverified")
				}
				if x.ReadOnly {
					label = i18n.T("sub.retired") + " · " + label
				}
				p.generations = append(p.generations, x.Generation)
				if x.Running {
					label = i18n.T("sub.live")
				}
				stamp := i18n.T("sub.when")
				if !x.UpdatedAt.IsZero() {
					stamp = x.UpdatedAt.Local().Format("01-02 15:04")
				}
				p.row(x.ID, fmt.Sprintf("%s %s %d/%d v%d %s %s", x.ID, label, x.Completed, x.Total, x.Version, stamp, x.Kind)+" "+x.Generation)
			}
			for _, g := range page.Gaps {
				p.row("", i18n.T("sub.gap", g.Generation, g.After))
			}
		}
		return panelReply{panel: p, err: err}
	}
}
func (a app) receivePanel(msg panelReply) (tea.Model, tea.Cmd) {
	if a.mode != modeHistory || a.history.serial != msg.panel.serial {
		return a, nil
	}
	if msg.err != nil {
		a.history.busy = false
		a.history.notice = msg.err.Error()
		a.history.question = ""
		return a, nil
	}
	if msg.written {
		return a.loadPanel(msg.panel.view, nil, "")
	}
	a.history = msg.panel
	return a, nil
}

func (p *submissionPanel) startFields(keys []string) {
	p.values = map[string]string{}
	p.inputs = keys
	p.field = 0
	p.file = false
	p.text = ""
}
func (a app) panelKey(key, text string) (tea.Model, tea.Cmd) {
	p := &a.history
	if key == "esc" || key == "escape" {
		if p.file {
			p.file = false
			p.text = ""
			return a, nil
		}
		if p.question != "" || len(p.inputs) > 0 {
			p.question = ""
			p.startFields(nil)
			return a, nil
		}
		if p.detail != nil || p.deleted != nil {
			return a.loadPanel(p.view, p.stack, "")
		}
		a.mode = modeBrowse
		a.history = submissionPanel{serial: p.serial + 1}
		return a, a.fetchCmd()
	}
	if p.busy {
		return a, nil
	}
	if p.question != "" {
		if key != "y" && key != "Y" {
			p.question = ""
			return a, nil
		}
		if p.question == "loss" && p.lossSummary(a.width, a.height) == nil {
			return a, nil
		}
		return a.panelAction()
	}
	if p.field < len(p.inputs) {
		switch key {
		case "ctrl+f":
			p.file = !p.file
			p.text = ""
		case "ctrl+u":
			p.text = ""
		case "backspace":
			if x := []rune(p.text); len(x) > 0 {
				p.text = string(x[:len(x)-1])
			}
		case "enter":
			k := p.inputs[p.field]
			value := p.text
			if p.file {
				raw, err := apiclient.ReadUTF8File(value)
				if err != nil {
					p.notice = err.Error()
					return a, nil
				}
				value = raw
			}
			p.values[k] = value
			p.file = false
			p.text = ""
			p.field++
			if p.field == len(p.inputs) {
				if p.detail != nil {
					if _, err := apiclient.ResumeFields(p.detail.Record, p.values); err != nil {
						p.notice = err.Error()
						p.field = 0
						return a, nil
					}
					p.notice = ""
					p.question = "confirmRetry"
				} else if p.deleted != nil {
					if strings.TrimSpace(value) == "" {
						p.field = 0
						return a, nil
					}
					p.question = "confirmRestore"
				} else {
					return a.loadPanel("history", nil, value)
				}
			}
		default:
			p.text += text
		}
		return a, nil
	}
	if d := p.detail; d != nil {
		switch key {
		case "e":
			if !d.ReadOnly && !d.Terminal() {
				p.question = "confirmEnd"
			}
		case "r":
			if d.CanRetry() {
				p.startFields(slices.Sorted(maps.Keys(d.Plan.Fields)))
				if len(p.inputs) == 0 {
					p.notice = ""
					p.question = "confirmRetry"
				}
			} else {
				p.notice = i18n.T("sub.changed")
			}
		case "g":
			return a.loadPanel(p.view, p.stack, d.ID+"@"+d.Generation)
		}
		return a, nil
	}
	if d := p.deleted; d != nil {
		if d.Deletion == "" {
			p.notice = i18n.T("input.incomplete")
			return a, nil
		}
		switch key {
		case "tab":
			if len(p.options) > 0 {
				p.destination = (p.destination + 1) % len(p.options)
				p.startFields(nil)
			}
		case "n":
			if d.Todo.Assignment != "active" {
				p.destination = -1
				p.startFields([]string{"new_list"})
			}
		case "r":
			if d.Todo.Assignment == "active" || p.destination >= 0 {
				p.question = "confirmRestore"
			} else {
				p.notice = i18n.T("sub.choose")
			}
		}
		return a, nil
	}
	switch key {
	case "a":
		if p.view == "pending" {
			p.showMuted = !p.showMuted
			return a.loadPanel(p.view, nil, "")
		}
	case "h", "p", "d":
		return a.loadPanel(map[string]string{"h": "history", "p": "pending", "d": "deleted"}[key], nil, "")
	case "/":
		p.startFields([]string{"lookup"})
	case "g":
		return a.loadPanel(p.view, nil, "")
	case "]", "right":
		if p.next != "" {
			return a.loadPanel(p.view, append(slices.Clone(p.stack), p.next), "")
		}
	case "[", "left":
		if n := len(p.stack); n > 0 {
			return a.loadPanel(p.view, p.stack[:n-1], "")
		}
	case "up", "k":
		if p.selected > 0 {
			p.selected--
		}
	case "down", "j":
		if p.selected+1 < len(p.ids) {
			p.selected++
		}
	case "enter":
		if p.selected < len(p.ids) {
			if p.view == "pending" {
				if p.pending[p.selected].Scope != p.scope {
					p.notice = i18n.T("sub.other")
					return a, nil
				}
				return a.loadPanel("history", nil, p.ids[p.selected]+"@"+p.pending[p.selected].Generation)
			}
			if p.view == "history" {
				if p.selected >= len(p.generations) {
					p.notice = p.rows[p.selected]
					return a, nil
				}
				return a.loadPanel(p.view, p.stack, p.ids[p.selected]+"@"+p.generations[p.selected])
			}
			return a.loadPanel(p.view, p.stack, p.ids[p.selected])
		}
	case "x", "e", "m":
		if p.view == "pending" && p.selected < len(p.pending) {
			if key == "m" {
				x := p.pending[p.selected]
				if a.client.Reminders.Mute(x, !x.Muted) != nil {
					p.notice = i18n.T("sub.changed")
					return a, nil
				}
				return a.loadPanel(p.view, nil, "")
			}
			if key == "e" && p.pending[p.selected].Scope != p.scope {
				p.notice = i18n.T("sub.other")
				return a, nil
			}
			if key == "x" {
				p.question = "loss"
			} else {
				p.question = "confirmEnd"
			}
		}
	}
	return a, nil
}
func (a app) panelAction() (tea.Model, tea.Cmd) {
	p, cl := a.history, a.client
	a.history.busy = true
	a.history.question = ""
	return a, func() tea.Msg {
		var err error
		switch p.question {
		case "loss":
			if err = cl.Reminders.Forget(p.pending[p.selected]); err != nil {
				if errors.Is(err, reminder.ErrChanged) {
					err = errors.New(i18n.T("sub.changed"))
				} else {
					err = errors.New(i18n.T("sub.offline"))
				}
			}
		case "confirmRetry":
			_, err = cl.Retry(*p.detail, p.values)
		case "confirmEnd":
			if p.detail != nil {
				_, err = cl.End(p.detail.Record)
			} else {
				_, err = cl.EndPending(p.pending[p.selected])
			}
		case "confirmRestore":
			t := p.deleted.Todo
			fields := map[string]any{"entity_version": t.EntityVersion, "delete_operation": p.deleted.Deletion, "assignment": t.Assignment}
			if t.Assignment == "active" {
				fields["list_version"] = t.ListVersion
			} else if p.destination >= 0 {
				p.options[p.destination].Bind(fields)
			} else {
				fields["new_list"] = p.values["new_list"]
			}
			_, err = cl.RestoreFields(t.ID, fields)
		}
		return panelReply{panel: p, err: err, written: true}
	}
}

// Use the same layout for rendering and accepting confirmation. An
// unconfirmed end can coexist with a retry that may already be in flight.
func (p submissionPanel) lossSummary(width, height int) []string {
	if width < 35 || p.selected < 0 || p.selected >= len(p.pending) {
		return nil
	}
	x := p.pending[p.selected]
	lines := []string{i18n.T("sub.pending"), x.Generation, x.ID}
	for _, action := range []*reminder.Action{x.Attempt, x.End} {
		if action != nil {
			label := i18n.T("sub."+action.Kind) + " · " + i18n.T("sub."+action.Phase)
			lines = append(lines, strings.Split(runewidth.Wrap(label, width-1), "\n")...)
		}
	}
	warning := runewidth.Wrap(i18n.T("sub.loss"), width-1)
	if len(lines)+1+strings.Count(warning, "\n") > height {
		return nil
	}
	return lines
}

func (p submissionPanel) render(width, height int, offline string) tea.View {
	lines := []string{i18n.T("sub."+p.view) + " · " + strconv.Itoa(len(p.stack)+1)}
	help := i18n.T("sub.help")
	if d := p.detail; d != nil {
		state := i18n.T("sub." + d.State)
		if d.State == control.StateUnknown {
			state = i18n.T("sub.unverified")
		}
		lines = append(lines, d.ID, d.Generation, fmt.Sprintf("%s · v%d · %d/%d", state, d.Version, d.Completed(), len(d.Plan.Steps)))
		for _, step := range d.Plan.Steps {
			lines = append(lines, step.Kind+" "+plain(step.Target)+" "+plain(step.ListID))
		}
		for _, z := range d.Results {
			if z.Operation != "" {
				lines = append(lines, plain(z.Operation)+" "+plain(z.EntityID))
			}
		}
		help = i18n.T("sub.detail")
		if d.ReadOnly {
			help = i18n.T("sub.retired") + " · Esc"
		}
		if d.Running {
			lines = append(lines, i18n.T("sub.live"))
		}
	} else if d := p.deleted; d != nil {
		t := d.Todo
		lines = append(lines, plain(t.ID)+" "+plain(d.Deletion), apiclient.PreviewText(t.Str("title"), false), apiclient.PreviewText(t.Str("notes"), false), fmt.Sprintf("P%d · %t · %s", t.Int("priority"), t.Bool("done"), plain(t.Str("due"))), t.Assignment+" "+plain(t.Str("list_id")))
		if p.destination >= 0 {
			lines = append(lines, p.labels[p.destination])
		}
		help = i18n.T("sub.restore")
	} else {
		if p.view == "pending" {
			lines = append(lines, i18n.T("sub.own"), i18n.T("sub.local"))
			if p.showMuted {
				lines[0] += " · " + i18n.T("sub.muted")
			}
		}
		if p.view == "history" && p.selected < len(p.generations) {
			lines = append(lines, p.generations[p.selected])
		}
		n := max(1, height-len(lines)-5)
		start := max(0, p.selected-n+1)
		for i := start; i < min(len(p.rows), start+n); i++ {
			marker := "  "
			if i == p.selected {
				marker = "> "
			}
			lines = append(lines, marker+p.rows[i])
		}
		if !p.busy && len(p.rows) == 0 {
			lines = append(lines, i18n.T("sub.empty"))
		}
	}
	for _, k := range p.inputs[:p.field] {
		lines = append(lines, i18n.T("sub."+k)+" "+apiclient.PreviewText(p.values[k], k == "name" || k == "title" || k == "new_list"))
	}
	if p.field < len(p.inputs) {
		field := p.inputs[p.field]
		if p.file {
			field = "file"
		}
		lines = append(lines, i18n.T("sub."+field)+" "+apiclient.PreviewText(p.text, false)+"▌")
		help = i18n.T("sub.field")
	}
	if p.notice != "" {
		lines = append(lines, plain(p.notice))
	}
	if p.question != "" {
		help = i18n.T("sub." + p.question)
	}
	if p.busy {
		help = i18n.T("tui.status.loading")
	}
	if p.question == "loss" {
		if summary := p.lossSummary(width, height); summary != nil {
			lines = summary
		} else {
			help = i18n.T("sub.resize")
		}
	}
	if offline != "" {
		help = offline + " · Esc"
		if p.view == "deleted" && p.deleted == nil && p.question == "" && len(p.inputs) == 0 {
			help = offline + " · " + i18n.T("sub.browseDeleted")
		}
	}
	lines = append(lines, strings.Split(runewidth.Wrap(help, max(1, width-1)), "\n")...)
	if len(lines) > height {
		lines = lines[len(lines)-height:]
	}
	for i, l := range lines {
		lines[i] = truncate(l, max(1, width-1))
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}
