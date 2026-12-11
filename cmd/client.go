package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"tsdo/internal/apiclient"
	"tsdo/internal/config"
	"tsdo/internal/model"
	"tsdo/internal/proc"
)

func ensureClient(cfg config.Config) (*apiclient.Client, error) {
	logf := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
	if err := proc.EnsureServer(cfg.StateDir, cfg.LocalURL(), spawnArgs(cfg), logf); err != nil {
		return nil, err
	}
	return apiclient.New(cfg.LocalURL()), nil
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

func findListByRef(cl *apiclient.Client, ref string) (*model.Entity, error) {
	lists, err := cl.GetLists()
	if err != nil {
		return nil, err
	}
	for _, l := range lists {
		if l.ID == ref {
			return l, nil
		}
	}
	for _, l := range lists {
		if strings.EqualFold(l.Str("name"), ref) {
			return l, nil
		}
	}
	return nil, fmt.Errorf("list %q not found", ref)
}

// ensureListByRef resolves a list by id or name, creating it by name when
// absent. Empty ref means "server default" (Inbox).
func ensureListByRef(cl *apiclient.Client, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	if l, err := findListByRef(cl, ref); err == nil {
		return l.ID, nil
	}
	created, err := cl.CreateList(ref)
	if err != nil {
		return "", err
	}
	return created.ID, nil
}

func resolveTodo(cl *apiclient.Client, ref string) (*model.Entity, error) {
	todos, err := cl.GetTodos("", true)
	if err != nil {
		return nil, err
	}
	for _, t := range todos {
		if t.ID == ref {
			return t, nil
		}
	}
	var matches []*model.Entity
	for _, t := range todos {
		if strings.HasPrefix(t.ID, ref) {
			matches = append(matches, t)
		}
	}
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("todo %q not found", ref)
	case 1:
		return matches[0], nil
	default:
		return nil, fmt.Errorf("id prefix %q is ambiguous (%d matches)", ref, len(matches))
	}
}
