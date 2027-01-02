package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"tsdo/internal/apiclient"
	"tsdo/internal/control"
	"tsdo/internal/i18n"
	"tsdo/internal/reminder"
)

func askAction(cmd *cobra.Command, key string) error {
	fmt.Fprint(cmd.OutOrStdout(), i18n.T("sub."+key))
	line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if !strings.EqualFold(strings.TrimSpace(line), "y") {
		return errors.New(i18n.T("input.cancel"))
	}
	return nil
}
func timestamp(t time.Time) string {
	if t.IsZero() {
		return i18n.T("sub.when")
	}
	return i18n.DisplayTime(t.UTC().Format(time.RFC3339))
}
func pageCommand(use, key string, run func(*cobra.Command, *apiclient.Client, string) (string, error)) *cobra.Command {
	cmd := &cobra.Command{Use: use, Short: key, Args: cobra.NoArgs}
	var cursors []string
	cmd.Flags().StringArrayVar(&cursors, "cursor", nil, "continue the displayed page")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(cursors) > 1 || len(cursors) == 1 && cursors[0] == "" {
			return errors.New(i18n.T("sub.refresh"))
		}
		cl, err := ensureClient(resolveConfig())
		if err != nil {
			return err
		}
		next, err := run(cmd, cl, strings.Join(cursors, ""))
		if err == nil && next != "" {
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("sub.next"), "--cursor", next)
		}
		return err
	}
	return cmd
}
func newDeletedCmd() *cobra.Command {
	return pageCommand("deleted", "show deleted todos", func(cmd *cobra.Command, cl *apiclient.Client, cursor string) (string, error) {
		p, err := cl.Deleted(cursor)
		if err != nil {
			return "", err
		}
		w := cmd.OutOrStdout()
		fmt.Fprintln(w, i18n.T("sub.deleted"))
		for _, d := range p.Entries {
			at := time.Time{}
			if d.DeletedAt != nil {
				at = time.UnixMilli(*d.DeletedAt)
			}
			fmt.Fprintln(w, safeText(d.ID), timestamp(at), safeText(d.ListID), d.Assignment, apiclient.PreviewText(d.Title, false))
		}
		return p.Next, nil
	})
}
func newShowCmd() *cobra.Command {
	return &cobra.Command{Use: "show <full-todo-id>", Short: "inspect one todo, including a deleted todo", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		cl, err := ensureClient(resolveConfig())
		if err != nil {
			return err
		}
		d, err := cl.GetTodo(args[0])
		if err != nil {
			return err
		}
		w := cmd.OutOrStdout()
		fmt.Fprintln(w, i18n.T("sub.current"), safeText(d.Todo.ID), d.Todo.Assignment, d.Todo.EntityVersion, safeText(d.Deletion))
		for _, k := range slices.Sorted(maps.Keys(d.Todo.Fields)) {
			fmt.Fprintln(w, safeText(k), safeText(fmt.Sprint(d.Todo.Fields[k])))
		}
		if d.Todo.Incomplete || d.Todo.Bool("deleted") && d.Deletion == "" {
			fmt.Fprintln(w, i18n.T("input.incomplete"))
		}
		return nil
	}}
}

func submissionState(state string) string {
	if state == control.StateUnknown {
		return i18n.T("sub.unverified")
	}
	return i18n.T("sub." + state)
}

func printProgress(cmd *cobra.Command, r control.Record) {
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "%s  %s  v%d  %d/%d  %s  %s\n", r.ID, r.Generation, r.Version, r.Completed(), len(r.Plan.Steps), submissionState(r.State), timestamp(r.UpdatedAt))
	for _, step := range r.Plan.Steps {
		fmt.Fprintln(w, step.Index, step.Kind, safeText(step.Target), step.Selection, safeText(step.ListID))
	}
	for _, z := range r.Results {
		fmt.Fprintln(w, z.Index, i18n.T("sub."+z.Outcome), z.Reason, safeText(z.Operation), safeText(z.EntityID), z.EntityVersion, safeText(z.ListID))
	}
	if !r.Terminal() && r.State != control.StateUnknown {
		fmt.Fprintln(w, i18n.T("sub.required"), strings.Join(slices.Sorted(maps.Keys(r.Plan.Fields)), ", "))
	}
}

func writeHistory(w io.Writer, entries []control.Summary) {
	fmt.Fprintln(w, i18n.T("sub.history"))
	for _, s := range entries {
		state := submissionState(s.State)
		if s.ReadOnly {
			state += " · " + i18n.T("sub.retired")
		}
		if s.Running {
			state += " · " + i18n.T("sub.live")
		}
		fmt.Fprintf(w, "%s  %s  v%d  %s  %d/%d  %s  %s\n", s.ID, s.Generation, s.Version, s.Kind, s.Completed, s.Total, state, timestamp(s.UpdatedAt))
	}
}

func newSubmissionsCmd() *cobra.Command {
	cmd := pageCommand("submissions", "list submission history", func(cmd *cobra.Command, cl *apiclient.Client, cursor string) (string, error) {
		p, err := cl.History(cursor)
		if err != nil {
			return "", err
		}
		writeHistory(cmd.OutOrStdout(), p.Entries)
		for _, g := range p.Gaps {
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("sub.gap", g.Generation, g.After))
		}
		return p.Next, nil
	})
	for _, action := range []string{"show", "end", "retry"} {
		sub := &cobra.Command{Use: action + " <full-submission-id>", Short: action + " a submission", Args: cobra.ExactArgs(1)}
		var generations []string
		sub.Flags().StringArrayVar(&generations, "generation", nil, "select the exact submission generation")
		inputs := map[string]*textInput{}
		if action == "retry" {
			for _, field := range []string{"title", "notes", "list", "due", "priority", "done", "order"} {
				f := new(textInput)
				f.register(sub, field, "", "original "+field, true)
				inputs[field] = f
			}
		}
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			id, generation, qualified := strings.Cut(args[0], "@")
			if len(generations) > 1 || len(generations) == 1 && qualified {
				return errors.New(i18n.T("sub.generation"))
			}
			if len(generations) == 1 {
				generation = generations[0]
				qualified = true
			}
			if qualified && !control.IsHex(generation, 32) {
				return errors.New(i18n.T("sub.generation"))
			}
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			p, err := cl.SubmissionAt(id, generation)
			if err != nil {
				return err
			}
			printProgress(cmd, p.Record)
			if p.ReadOnly {
				fmt.Fprintln(cmd.OutOrStdout(), i18n.T("sub.retired"))
				if action != "show" {
					return errors.New(i18n.T("sub.retired"))
				}
			}
			if p.Running {
				fmt.Fprintln(cmd.OutOrStdout(), i18n.T("sub.live"))
			}
			if action == "show" {
				return nil
			}
			var r control.Record
			if action == "end" {
				if err = askAction(cmd, "confirmEnd"); err != nil {
					return err
				}
				r, err = cl.End(p.Record)
			} else {
				if !p.CanRetry() {
					return errors.New(i18n.T("sub.changed"))
				}
				in := map[string]string{}
				for _, k := range slices.Sorted(maps.Keys(inputs)) {
					f := inputs[k]
					if !f.supplied() {
						continue
					}
					if err = f.read(); err != nil {
						return err
					}
					key := k
					if k == "list" {
						key = "new_list"
						if p.Plan.Fields["name"] {
							key = "name"
						}
					}
					in[key] = f.raw
					fmt.Fprintln(cmd.OutOrStdout(), i18n.T("sub."+key), apiclient.PreviewText(f.raw, k == "list" || k == "title"))
				}
				if _, err = apiclient.ResumeFields(p.Record, in); err != nil {
					return err
				}
				if err = askAction(cmd, "confirmRetry"); err != nil {
					return err
				}
				r, err = cl.Retry(p, in)
			}
			if err == nil {
				printProgress(cmd, r)
			}
			return err
		}
		cmd.AddCommand(sub)
	}
	return cmd
}

func newPendingCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "pending", Short: "inspect this user's local reminders offline", Args: cobra.NoArgs}
	cmd.Flags().Bool("all", false, "include muted reminders")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		store := reminder.ForReplica("")
		rows, err := store.List()
		if err != nil {
			return errors.New(i18n.T("sub.offline"))
		}
		all, _ := cmd.Flags().GetBool("all")
		w := cmd.OutOrStdout()
		fmt.Fprintln(w, i18n.T("sub.pending"), i18n.T("sub.own"))
		for _, x := range rows {
			if !all && x.Muted {
				continue
			}
			printPending(cmd, x)
		}
		return nil
	}
	for _, action := range []string{"mute", "unmute", "forget", "end"} {
		cmd.AddCommand(&cobra.Command{Use: action + " <local-action-id>", Short: action + " by the current local action ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			store := reminder.ForReplica("")
			rows, err := store.List()
			if err != nil {
				return errors.New(i18n.T("sub.offline"))
			}
			for _, x := range rows {
				if x.Action().Local != args[0] {
					continue
				}
				printPending(cmd, x)
				switch action {
				case "end":
					cl, err := ensureClient(resolveConfig())
					if err != nil {
						return err
					}
					scope, err := cl.Scope()
					if err != nil {
						return err
					}
					if scope != x.Scope {
						fmt.Fprintln(cmd.OutOrStdout(), i18n.T("sub.other"))
						return errors.New(i18n.T("sub.changed"))
					}
					if err = askAction(cmd, "confirmEnd"); err != nil {
						return err
					}
					r, err := cl.EndPending(x)
					if err == nil {
						printProgress(cmd, r)
					}
					return err
				case "forget":
					if err = askAction(cmd, "loss"); err != nil {
						return err
					}
					err = store.Forget(x)
				default:
					err = store.Mute(x, action == "mute")
				}
				if err != nil {
					return errors.New(i18n.T("sub.changed"))
				}
				return nil
			}
			return errors.New(i18n.T("sub.changed"))
		}})
	}
	return cmd
}
func printPending(cmd *cobra.Command, x reminder.Item) {
	w := cmd.OutOrStdout()
	fmt.Fprintln(w, x.ID, x.Generation)
	for _, a := range []*reminder.Action{x.Attempt, x.End} {
		if a != nil {
			fmt.Fprintln(w, a.Local, i18n.T("sub."+a.Kind), i18n.T("sub."+a.Phase), a.Base)
		}
	}
	if x.Muted {
		fmt.Fprintln(w, i18n.T("sub.muted"))
	}
}
