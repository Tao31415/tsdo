package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
)

// The selected entities are from the snapshot at the start of the action.
// A later dataMsg replaces the view but never mutates either entity.
type draft struct {
	defaultInbox  bool
	todo          *model.Entity
	list          *model.Entity
	createInbox   bool
	blocked       bool
	fileKey, path string
	notes         *string
}

type draftErrMsg struct{ err error }

func (a *app) beginDraft(m mode, t *model.Entity) {
	a.mode = m
	a.draft = draft{todo: t}
	a.err = nil
	a.status = ""
	a.input = nil
}

func (a *app) closeDraft() {
	a.beginDraft(modeBrowse, nil)
	a.saving = false
}

func (a *app) beginAdd() {
	a.beginDraft(modeAdd, nil)
	if a.currentListID() != "" {
		a.draft.list = a.lists[a.listIdx]
		a.draft.defaultInbox = a.implicitInbox
	} else if len(a.lists) == 0 && !a.unassigned {
		a.draft.createInbox = true
	} else {
		a.draft.blocked = true
	}
}

func (d draft) label() string {
	if d.createInbox {
		return i18n.T("input.inbox")
	}
	if d.list == nil {
		return i18n.T("input.selection")
	}
	return d.list.ID + " · " + plain(i18n.DisplayListName(d.list.Str("name")))
}

func (a *app) chooseList(delta int) {
	a.err = nil
	if len(a.lists) == 0 {
		if a.mode == modeAdd {
			a.draft = draft{createInbox: true, notes: a.draft.notes}
			a.unassigned = false
		}
		return
	}
	i := -1
	if a.draft.list != nil {
		i = a.indexOf(a.draft.list.ID)
	}
	if i < 0 && delta < 0 {
		i = 0
	}
	i = (i + delta + len(a.lists)) % len(a.lists)
	a.draft.list = a.lists[i]
	a.draft.createInbox = false
	a.draft.defaultInbox = false
	a.draft.blocked = false
	if a.mode == modeAdd {
		a.listIdx = i
		a.implicitInbox = false
		a.unassigned = false
		a.cursor = -1
	}
}

func (a app) draftValid() bool {
	d := a.draft
	if d.blocked {
		return false
	}
	if t := d.todo; t != nil {
		selected := a.currentTodo()
		if selected == nil || selected.ID != t.ID || selected.EntityVersion != t.EntityVersion || selected.Assignment != t.Assignment || selected.ListVersion != t.ListVersion {
			return false
		}
	}
	if a.mode == modeAdd || a.mode == modeMove {
		if d.createInbox {
			target, err := apiclient.DefaultList(a.lists)
			return err == nil && target.Version == ""
		}
		if d.list == nil {
			return false
		}
		if d.defaultInbox {
			target, err := apiclient.DefaultList(a.lists)
			if err != nil || target.Version != d.list.EntityVersion {
				return false
			}
		}
		i := a.indexOf(d.list.ID)
		return i >= 0 && a.lists[i].EntityVersion == d.list.EntityVersion
	}
	return true
}

func todoFields(t *model.Entity, fields map[string]any) map[string]any {
	fields["entity_version"] = t.EntityVersion
	if t.Assignment != "" {
		fields["assignment"] = t.Assignment
	}
	return fields
}

func (a app) submitDraft() (tea.Model, tea.Cmd) {
	raw := string(a.input)
	text := strings.TrimSpace(raw)
	if a.mode == modeFilter {
		prev := a.currentTodo()
		a.filter = text
		a.closeDraft()
		a.keepTodo(prev)
		return a, nil
	}
	if !a.draftValid() {
		a.draft.blocked = true
		return a, nil
	}
	cl, d := a.client, a.draft
	fields := map[string]any{}
	if d.notes != nil {
		fields["notes"] = *d.notes
	}
	if a.mode == modeAdd || a.mode == modeEdit || a.mode == modeAddList {
		if text == "" {
			a.err = errors.New(i18n.T("cli.err.titleEmpty"))
			return a, nil
		}
	}
	if d.list != nil {
		if !d.defaultInbox {
			fields["list_id"] = d.list.ID
		}
		fields["list_version"] = d.list.EntityVersion
	}
	var save tea.Cmd
	switch a.mode {
	case modeAddList:
		save = func() tea.Msg {
			list, err := cl.CreateList(text)
			if err != nil {
				return draftErrMsg{err}
			}
			return listCreatedMsg{id: list.ID}
		}
	case modeAdd:
		fields["title"] = text
		save = func() tea.Msg {
			created, err := cl.CreateWithFields(fields)
			if err != nil {
				return draftErrMsg{err}
			}
			if d.createInbox && created != nil {
				return mutDoneMsg{draft: true, createdIn: created.Str("list_id")}
			}
			return mutDoneMsg{draft: true}
		}
	case modeConfirmDelete:
		save = func() tea.Msg {
			if err := cl.DeleteShown(d.todo); err != nil {
				return draftErrMsg{err}
			}
			return mutDoneMsg{draft: true}
		}
	case modeMove, modeEdit:
		if a.mode == modeEdit {
			if raw != d.todo.Str("title") && text != d.todo.Str("title") {
				fields["title"] = text
			}
			if d.notes != nil && *d.notes == d.todo.Str("notes") {
				delete(fields, "notes")
			}
		}
		if len(fields) == 0 || a.mode == modeMove && d.list.ID == d.todo.Str("list_id") {
			a.closeDraft()
			a.status = i18n.T("input.same")
			return a, nil
		}
		save = func() tea.Msg {
			if _, err := cl.PatchTodo(d.todo.ID, todoFields(d.todo, fields)); err != nil {
				return draftErrMsg{err}
			}
			return mutDoneMsg{draft: true}
		}
	}
	a.saving = true
	a.err = nil
	return a, save
}

func (a app) handleInputKey(k tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	if a.saving {
		return a, nil
	}
	if a.draft.fileKey != "" {
		switch key {
		case "esc", "escape":
			a.draft.fileKey, a.draft.path = "", ""
		case "backspace":
			runes := []rune(a.draft.path)
			if len(runes) > 0 {
				a.draft.path = string(runes[:len(runes)-1])
			}
		case "ctrl+u":
			a.draft.path = ""
		case "enter":
			value, err := apiclient.ReadUTF8File(a.draft.path)
			a.draft.path = ""
			a.err = err
			if err == nil {
				if a.draft.fileKey == "notes" {
					a.draft.notes = &value
				} else {
					a.input = []rune(value)
				}
				a.draft.fileKey = ""
			}
		default:
			a.draft.path += k.Text
		}
		return a, nil
	}
	switch key {
	case "esc", "escape":
		a.closeDraft()
	case "enter":
		return a.submitDraft()
	case "tab", "shift+tab":
		if a.mode == modeAdd || a.mode == modeMove {
			delta := 1
			if key == "shift+tab" {
				delta = -1
			}
			a.chooseList(delta)
		}
	case "ctrl+f":
		if a.mode == modeAddList {
			a.draft.fileKey = "list"
		} else if a.mode == modeEdit || a.mode == modeAdd {
			a.draft.fileKey = "title"
		}
	case "ctrl+n":
		if a.mode == modeAdd || a.mode == modeEdit {
			a.draft.fileKey = "notes"
		}
	case "backspace":
		if len(a.input) > 0 {
			a.input = a.input[:len(a.input)-1]
		}
	case "ctrl+u":
		a.input = nil
	default:
		if k.Text != "" && a.mode != modeMove {
			a.input = append(a.input, []rune(k.Text)...)
		}
	}
	return a, nil
}

func (a app) inputHelp() (string, string) {
	d := a.draft
	if d.fileKey != "" {
		return i18n.T("input.path", i18n.T("input."+d.fileKey)) + plain(d.path) + "▌", ""
	}
	help := i18n.T("tui.help.browse")
	hint := ""
	switch a.mode {
	case modeAdd, modeEdit, modeAddList:
		key := map[mode]string{modeAdd: "add", modeEdit: "edit", modeAddList: "addList"}[a.mode]
		help = i18n.T("tui.prompt."+key) + apiclient.PreviewText(string(a.input), true) + "▌"
		hint = i18n.T("input.files")
		if a.mode == modeAddList {
			hint = i18n.T("input.fileList")
		}
		if d.notes != nil {
			hint = i18n.T("input.notes") + " " + apiclient.PreviewText(*d.notes, false)
		}
	case modeConfirmDelete:
		help = i18n.T("tui.prompt.delete", plain(d.todo.Str("title")))
	case modeMove:
		help = i18n.T("input.move", d.label())
	case modeFilter:
		help = i18n.T("tui.prompt.filter") + plain(string(a.input)) + "▌"
	}
	if d.blocked {
		hint = i18n.T("input.editChanged")
		if a.mode == modeAdd || a.mode == modeMove {
			hint = i18n.T("input.changed")
		}
	}
	if a.saving {
		hint = i18n.T("input.saving")
	}
	return help, hint
}
