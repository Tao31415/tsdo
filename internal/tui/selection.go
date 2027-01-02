package tui

import (
	"fmt"
	"strconv"
	"strings"

	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
)

func plain(s string) string { q := strconv.Quote(s); return q[1 : len(q)-1] }

func assignmentHint(t *model.Entity) string {
	switch t.Assignment {
	case "deleted":
		return i18n.T("input.deleted")
	case "missing":
		return i18n.T("input.missingList")
	case "empty":
		return i18n.T("input.empty")
	}
	return ""
}

func (a *app) acceptRevision(n uint64) bool {
	if n != 0 && (n <= a.applied || a.revision != nil && n < a.revision.Load()) {
		return false
	}
	a.applied = n
	return true
}

func (a app) currentListID() string {
	if a.unassigned || a.listIdx < 0 || a.listIdx >= len(a.lists) {
		return ""
	}
	return a.lists[a.listIdx].ID
}

func (a app) indexOf(id string) int {
	for i, l := range a.lists {
		if l.ID == id {
			return i
		}
	}
	return -1
}

func (a app) visibleTodos() []*model.Entity {
	id := a.currentListID()
	f := strings.ToLower(a.filter)
	var out []*model.Entity
	for _, t := range a.todos {
		if a.unassigned {
			if t.Assignment == "active" || t.Incomplete {
				continue
			}
		} else if id == "" || t.Str("list_id") != id {
			continue
		}
		if a.doneFilter == 1 && t.Bool("done") || a.doneFilter == 2 && !t.Bool("done") {
			continue
		}
		if f != "" && !strings.Contains(strings.ToLower(t.Str("title")+" "+t.Str("notes")), f) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (a app) currentTodo() *model.Entity {
	v := a.visibleTodos()
	if a.cursor < 0 || a.cursor >= len(v) || v[a.cursor].Incomplete {
		return nil
	}
	return v[a.cursor]
}

func (a *app) selectFirst() {
	a.cursor = -1
	if len(a.visibleTodos()) > 0 {
		a.cursor = 0
	}
}
func (a *app) keepTodo(prev *model.Entity) {
	a.cursor = -1
	if prev == nil {
		return
	}
	for i, t := range a.visibleTodos() {
		if t.ID == prev.ID {
			a.cursor = i
			return
		}
	}
}

func (a *app) switchList(delta int) {
	n := len(a.lists) + 1
	idx := a.listIdx
	if a.unassigned {
		idx = n - 1
	}
	if idx < 0 && delta < 0 {
		idx = 0
	}
	a.listIdx = (idx + delta + n) % n
	a.unassigned = a.listIdx == n-1
	a.implicitInbox = false
	if a.unassigned {
		a.listIdx = -1
	}
	a.selectFirst()
	a.status = ""
}

func (a app) listCounts() map[string]int {
	counts := map[string]int{}
	for _, t := range a.todos {
		if t.Bool("done") || t.Incomplete {
			continue
		}
		if t.Assignment == "active" {
			counts[t.Str("list_id")]++
		} else {
			counts[""]++
		}
	}
	return counts
}

func (a *app) refreshData(msg dataMsg) {
	oldList, oldTodo := a.currentListID(), a.currentTodo()
	initial := !a.initialized && len(a.lists) == 0 && !a.unassigned
	a.initialized = true
	a.lists, a.todos = msg.lists, msg.todos
	// An instance that entered protection cannot resume writing. A failed
	// health read (or a late snapshot) must not re-enable controls.
	if a.health.Protection != "" && msg.health.Protection == "" {
		msg.health.Protection = a.health.Protection
	}
	a.syncSt, a.health, a.nodes, a.origins = msg.syncSt, msg.health, msg.nodes, msg.origins
	if a.mode == modeBrowse {
		a.status = ""
		a.err = nil
	}
	a.listIdx = a.indexOf(oldList)
	switch {
	case a.pendingListID != "":
		a.listIdx = a.indexOf(a.pendingListID)
		a.pendingListID = ""
		a.selectFirst()
	case initial:
		target, err := apiclient.DefaultList(a.lists)
		if err != nil {
			a.status = i18n.T("api.list_ambiguous")
		} else if len(a.lists) > 0 {
			if len(a.lists) == 1 {
				a.listIdx = 0
			}
			for i, l := range a.lists {
				if target.Version != "" && target.Version == l.EntityVersion {
					a.implicitInbox = true
					a.listIdx = i
				}
			}
		} else if len(a.todos) > 0 {
			a.unassigned = true
		}
		a.selectFirst()
	default:
		if a.implicitInbox {
			target, err := apiclient.DefaultList(a.lists)
			if err != nil || a.listIdx < 0 || target.Version != a.lists[a.listIdx].EntityVersion {
				a.listIdx = -1
				a.implicitInbox = false
				a.status = i18n.T("input.pick")
			}
		}
		a.keepTodo(oldTodo)
	}
	if a.mode == modeAdd || a.mode == modeEdit || a.mode == modeMove || a.mode == modeConfirmDelete {
		if !a.draftValid() {
			a.draft.blocked = true
		}
	}
}

func (a app) selectionLine() string {
	if a.draft.fileKey != "" {
		return i18n.T("input.ready")
	}
	if a.mode == modeEdit || a.mode == modeConfirmDelete || a.mode == modeMove {
		return i18n.T("input.target", a.draft.todo.ID)
	}
	if a.mode == modeAdd {
		return i18n.T("input.target", a.draft.label())
	}
	if a.mode == modeBrowse {
		label := i18n.T("input.selection")
		if len(a.lists) > 0 {
			label = i18n.T("input.pick")
		}
		if a.unassigned {
			label = i18n.T("input.unassigned")
		} else if id := a.currentListID(); id != "" {
			label = id + " · " + plain(i18n.DisplayListName(a.lists[a.listIdx].Str("name")))
		}
		if a.doneFilter > 0 {
			label = i18n.T(fmt.Sprintf("input.filter%d", a.doneFilter)) + " · " + label
		}
		return label
	}
	return ""
}
