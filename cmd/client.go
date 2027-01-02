package cmd

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"tsdo/internal/apiclient"
	"tsdo/internal/config"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
	"tsdo/internal/proc"
	"tsdo/internal/reminder"
	"tsdo/internal/update"
)

func ensureClient(cfg config.Config) (*apiclient.Client, error) {
	logf := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
	release, err := holdCurrent()
	if err != nil {
		return nil, err
	}
	defer release()
	bound, err := proc.EnsureServer(cfg.StateDir, cfg.LocalURL(), spawnArgs(cfg), update.RunningPath, logf)
	if err != nil {
		return nil, err
	}
	client := apiclient.New(bound)
	if h, e := client.GetHealth(); e == nil && h.Protection != "" {
		client.Protection = h.Protection
		fmt.Fprintln(os.Stderr, i18n.T("cli.offline"), i18n.T("cli.err."+h.Protection))
	}
	storage := reminder.ForReplica(cfg.StateDir)
	client.Reminders = &storage
	return client, nil
}

func spawnArgs(cfg config.Config) []string {
	args := []string{
		"server", "--daemon",
		"--state-dir", cfg.StateDir,
		"--hostname", cfg.Hostname,
		"--local-port", strconv.Itoa(cfg.LocalPort),
		"--sync-port", strconv.Itoa(cfg.SyncPort),
		"--sync-interval", cfg.SyncInterval.String(),
	}
	if cfg.Lang != "" {
		args = append(args, "--lang", cfg.Lang)
	}
	return args
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

var errListNotFound = errors.New("list not found")
var errListAmbiguous = errors.New("list name is ambiguous")

// Match failures carry the actual choices without leaking a file path or
// relying on an English error string for control flow.
type selectionError struct {
	cause   error
	message string
}

func (e *selectionError) Error() string { return e.message }
func (e *selectionError) Unwrap() error { return e.cause }

func findListByRef(cl *apiclient.Client, ref string) (*model.Entity, error) {
	lists, err := cl.GetLists()
	if err != nil {
		return nil, err
	}
	return matchList(lists, ref)
}

func matchList(lists []*model.Entity, ref string) (*model.Entity, error) {
	ref = strings.TrimSpace(ref)
	var matches []*model.Entity
	for _, l := range lists {
		if ref != "" && l.ID == ref {
			return l, nil
		}
		if ref != "" && strings.EqualFold(l.Str("name"), ref) {
			matches = append(matches, l)
		}
	}
	if len(matches) == 1 && matches[0].Str("name") == ref {
		return matches[0], nil
	}
	if len(matches) > 0 {
		return nil, &selectionError{errListAmbiguous, apiclient.ListChoices(matches)}
	}
	return nil, &selectionError{errListNotFound, i18n.T("input.listMissing", apiclient.PreviewText(ref, false))}
}

// Never turn a stale generated ID into a new name. An explicitly requested
// name still uses the existing create-if-absent contract of add and edit.
var listIDPattern = regexp.MustCompile("^[0-9a-fA-F]{25}$")

func selectListByRef(cl *apiclient.Client, ref string) (apiclient.ListTarget, error) {
	lists, err := cl.GetLists()
	if err != nil {
		return apiclient.ListTarget{}, err
	}
	return selectFrom(lists, ref)
}

func selectFrom(lists []*model.Entity, ref string) (apiclient.ListTarget, error) {
	if ref == "" {
		return apiclient.DefaultList(lists)
	}
	ref = strings.TrimSpace(ref)
	l, err := matchList(lists, ref)
	if errors.Is(err, errListNotFound) && ref != "" && !listIDPattern.MatchString(ref) {
		return apiclient.ListTarget{NewName: ref}, nil
	}
	if err != nil {
		return apiclient.ListTarget{}, err
	}
	return apiclient.ListTarget{ID: l.ID, Version: l.EntityVersion}, nil
}

func resolveTodo(cl *apiclient.Client, ref string) (*model.Entity, error) {
	todos, err := cl.GetTodos("", true)
	if err != nil {
		return nil, err
	}
	return matchTodo(todos, ref)
}

func matchTodo(todos []*model.Entity, ref string) (*model.Entity, error) {
	var matches []*model.Entity
	for _, t := range todos {
		if ref != "" && t.ID == ref {
			if t.Incomplete {
				return nil, errors.New(i18n.T("input.incomplete"))
			}
			return t, nil
		}
		if ref != "" && strings.HasPrefix(t.ID, ref) {
			matches = append(matches, t)
		}
	}
	switch len(matches) {
	case 0:
		return nil, errors.New(i18n.T("api.todo_not_found"))
	case 1:
		if matches[0].Incomplete {
			return nil, errors.New(i18n.T("input.incomplete"))
		}
		return matches[0], nil
	}
	ids := make([]string, 0, len(matches))
	for _, t := range matches {
		ids = append(ids, t.ID)
	}
	return nil, errors.New(i18n.T("input.todoAmbiguous", strings.Join(ids, ", ")))
}
