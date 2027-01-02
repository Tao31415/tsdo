package cmd

import (
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
)

func newAddCmd() *cobra.Command  { return todoInputCmd(false) }
func newEditCmd() *cobra.Command { return todoInputCmd(true) }

func todoInputCmd(edit bool) *cobra.Command {
	var title, notes, list textInput
	var due string
	var priority int
	cmd := &cobra.Command{Use: "add [title]", Short: "add a todo"}
	if edit {
		cmd.Use = "edit <id>"
		cmd.Short = "edit a todo"
		cmd.Args = cobra.ExactArgs(1)
	}
	title.register(cmd, "title", "t", "new title", edit)
	notes.register(cmd, "notes", "n", "notes", true)
	list.register(cmd, "list", "l", "full list ID or name (create if absent, empty selects Inbox)", true)
	cmd.Flags().IntVarP(&priority, "priority", "p", 2, "priority 0 (highest) .. 3")
	cmd.Flags().StringVarP(&due, "due", "d", "", "YYYY-MM-DD or whole-second RFC3339 (UTC); empty clears")
	previewFlags(cmd)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if !edit && len(args) > 0 {
			title.direct = []string{strings.Join(args, " ")}
		}
		for _, i := range []*textInput{&title, &notes, &list} {
			if err := i.read(); err != nil {
				return err
			}
		}
		fields := map[string]any{}
		if !edit && !title.supplied() {
			return errors.New(i18n.T("input.missing", i18n.T("input.title")))
		}
		if title.supplied() {
			trimmed := strings.TrimSpace(title.raw)
			if trimmed == "" {
				return errors.New(i18n.T("cli.err.titleEmpty"))
			}
			fields["title"] = trimmed
		}
		if notes.supplied() {
			fields["notes"] = notes.raw
		}
		if cmd.Flags().Changed("priority") {
			if priority < 0 || priority > 3 {
				return errors.New(i18n.T("cli.err.priority"))
			}
			fields["priority"] = priority
		}
		if cmd.Flags().Changed("due") {
			normalized, ok := model.NormalizeDue(due)
			if !ok {
				return errors.New(i18n.T("api.invalid_due"))
			}
			fields["due"] = normalized
		}
		if len(fields) == 0 && !list.supplied() {
			return errors.New(i18n.T("cli.err.nothing"))
		}
		cl, err := ensureClient(resolveConfig())
		if err != nil {
			return err
		}
		b := apiclient.BoundTarget{Kind: model.KindTodoCreate, Fields: fields}
		var shown *model.Entity
		if edit {
			s, err := cl.Snapshot()
			if err != nil {
				return err
			}
			shown, err = matchTodo(s.Todos, args[0])
			if err != nil {
				return err
			}
			b.Kind, b.ID = model.KindTodoUpdate, shown.ID
			// Do not rewrite unchanged legacy whitespace or absent optional fields.
			if title.raw == shown.Str("title") || fields["title"] == shown.Str("title") {
				delete(fields, "title")
			}
			if notes.raw == shown.Str("notes") {
				delete(fields, "notes")
			}
			if fields["due"] == shown.Str("due") {
				delete(fields, "due")
			}
			if fields["priority"] == shown.Int("priority") {
				delete(fields, "priority")
			}
			if list.supplied() {
				target, err := selectFrom(s.Lists, list.raw)
				if err != nil {
					return err
				}
				if target.ID == "" || target.ID != shown.Str("list_id") {
					bindList(&b, target, list.raw)
				}
			}
			if len(fields) == 0 {
				if cmd.Flags().Changed("expect-digest") {
					return errors.New(i18n.T("input.digest"))
				}
				fmt.Fprintln(cmd.OutOrStdout(), i18n.T("input.same"))
				return nil
			}
			fields["entity_version"] = shown.EntityVersion
			fields["assignment"] = shown.Assignment
		} else {
			target, err := selectListByRef(cl, list.raw)
			if err != nil {
				return err
			}
			bindList(&b, target, list.raw)
		}
		if ok, err := review(cmd, b, &title, &notes, &list); !ok {
			return err
		}
		var result *model.Entity
		verb := "cli.added"
		if edit {
			result, err = cl.PatchTodo(b.ID, fields)
			verb = "cli.updated"
		} else {
			result, err = cl.CreateWithFields(fields)
		}
		if err != nil {
			return targetError(err, b.ID)
		}
		fmt.Fprintln(cmd.OutOrStdout(), i18n.T(verb, result.ID, safeText(result.Str("title"))))
		return nil
	}
	return cmd
}

func targetError(err error, id string) error {
	if id == "" {
		return err
	}
	return fmt.Errorf("%s · %w", i18n.T("input.target", id), err)
}

func newLsCmd() *cobra.Command {
	var listRef string
	var all, unassigned bool
	cmd := &cobra.Command{
		Use: "ls", Aliases: []string{"list-todos"}, Short: "list todos", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if unassigned && cmd.Flags().Changed("list") {
				return errors.New(i18n.T("input.filter"))
			}
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			snap, err := cl.Snapshot()
			if err != nil {
				return err
			}
			var listID string
			if listRef != "" {
				l, err := matchList(snap.Lists, listRef)
				if err != nil {
					return err
				}
				listID = l.ID
			}
			names := map[string]string{}
			for _, l := range snap.Lists {
				names[l.ID] = safeText(i18n.DisplayListName(l.Str("name")))
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tDONE\tPRI\tDUE\tLIST\tTITLE")
			count := 0
			for _, t := range snap.Todos {
				if t.Bool("done") && !all || listID != "" && t.Str("list_id") != listID || unassigned && (t.Assignment == "active" || t.Incomplete) {
					continue
				}
				name := names[t.Str("list_id")]
				if t.Assignment != "active" {
					name = assignmentLabel(t)
				}
				done := "[ ]"
				if t.Bool("done") {
					done = "[x]"
				}
				if t.Incomplete {
					done = i18n.T("input.incomplete")
				}
				fmt.Fprintf(w, "%s\t%s\tP%d\t%s\t%s\t%s\n", t.ID, done, t.Int("priority"), safeText(i18n.DisplayTime(t.Str("due"))), name, safeText(t.Str("title")))
				count++
			}
			if err := w.Flush(); err != nil {
				return err
			}
			if count == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.noTodos"))
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&listRef, "list", "l", "", "filter by full list ID or name")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "include completed todos")
	cmd.Flags().BoolVar(&unassigned, "unassigned", false, "only todos without an active list")
	return cmd
}

func newDoneCmd() *cobra.Command {
	var undo bool
	cmd := &cobra.Command{
		Use: "done <id>", Short: "mark a todo done (or undone with --undo)", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			t, err := resolveTodo(cl, args[0])
			if err != nil {
				return err
			}
			if t.Bool("done") == !undo {
				if cmd.Flags().Changed("expect-digest") {
					return errors.New(i18n.T("input.digest"))
				}
				fmt.Fprintln(cmd.OutOrStdout(), i18n.T("input.same"))
				return nil
			}
			fields := map[string]any{"done": !undo, "entity_version": t.EntityVersion, "assignment": t.Assignment}
			if ok, err := review(cmd, apiclient.BoundTarget{ID: t.ID, Kind: model.KindTodoUpdate, Fields: fields}); !ok {
				return err
			}
			if _, err = cl.PatchTodo(t.ID, fields); err != nil {
				return targetError(err, t.ID)
			}
			verb := "cli.done"
			if undo {
				verb = "cli.undone"
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.doneLine", i18n.T(verb), t.ID, safeText(t.Str("title"))))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&undo, "undo", "u", false, "mark as not done")
	previewFlags(cmd)
	return cmd
}

func newRmCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use: "rm <id>", Short: "delete a todo", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			t, err := resolveTodo(cl, args[0])
			if err != nil {
				return err
			}
			b := apiclient.BoundTarget{ID: t.ID, Kind: model.KindTodoDelete, Fields: map[string]any{"entity_version": t.EntityVersion, "assignment": t.Assignment}}
			if ok, err := review(cmd, b); !ok {
				return err
			}
			if err = cl.DeleteShown(t); err != nil {
				return targetError(err, t.ID)
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.deleted", t.ID, safeText(t.Str("title"))))
			return nil
		},
	}
	previewFlags(cmd)
	return cmd
}

func newRestoreCmd() *cobra.Command {
	var list textInput
	cmd := &cobra.Command{
		Use: "restore <full-id>", Short: "restore a deleted todo (by full ID)", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			detail, err := cl.GetTodo(args[0])
			if err != nil {
				return err
			}
			t := detail.Todo
			if !t.Bool("deleted") {
				return targetError(errors.New(i18n.T("input.visible")), t.ID)
			}
			if detail.Deletion == "" {
				return targetError(errors.New(i18n.T("input.incomplete")), t.ID)
			}
			if err := list.read(); err != nil {
				return err
			}
			if (t.ListVersion == "") == (!list.supplied()) {
				return targetError(errors.New(i18n.T("sub.choose")), t.ID)
			}
			b := apiclient.BoundTarget{ID: t.ID, Kind: model.KindTodoRestore, Fields: map[string]any{"entity_version": t.EntityVersion, "delete_operation": detail.Deletion, "list_version": t.ListVersion}}
			if list.supplied() {
				if strings.TrimSpace(list.raw) == "" {
					return errors.New(i18n.T("sub.choose"))
				}
				target, err := selectListByRef(cl, list.raw)
				if err != nil {
					return err
				}
				delete(b.Fields, "list_version")
				b.Fields["assignment"] = t.Assignment
				bindList(&b, target, list.raw)
			}
			if preview, _ := cmd.Flags().GetBool("preview"); preview {
				fmt.Fprintln(cmd.OutOrStdout(), apiclient.PreviewText(t.Str("title"), false), apiclient.PreviewText(t.Str("notes"), false), t.Str("list_id"))
			}
			if ok, err := review(cmd, b, &list); !ok {
				return err
			}
			restored, err := cl.RestoreFields(t.ID, b.Fields)
			if err != nil {
				return targetError(err, t.ID)
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.restored", t.ID, safeText(restored.Str("title"))))
			return nil
		},
	}
	list.register(cmd, "list", "l", "destination for a deleted or missing list", true)
	previewFlags(cmd)
	return cmd
}

func newListCmd() *cobra.Command {
	list := &cobra.Command{Use: "list", Aliases: []string{"lists"}, Short: "manage lists"}
	list.AddCommand(
		&cobra.Command{Use: "ls", Short: "show lists", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			snap, err := cl.Snapshot()
			if err != nil {
				return err
			}
			open := map[string]int{}
			for _, t := range snap.Todos {
				if !t.Bool("done") && !t.Incomplete {
					if t.Assignment == "active" {
						open[t.Str("list_id")]++
					} else {
						open[""]++
					}
				}
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tOPEN\tNAME")
			for _, l := range snap.Lists {
				fmt.Fprintf(w, "%s\t%d\t%s\n", l.ID, open[l.ID], safeText(i18n.DisplayListName(l.Str("name"))))
			}
			fmt.Fprintf(w, "—\t%d\t%s\n", open[""], i18n.T("input.unassigned"))
			return w.Flush()
		}},
		listNameCmd(false), listNameCmd(true),
		&cobra.Command{Use: "rm <id|name>", Short: "delete a list (todos keep their list_id)", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			l, err := findListByRef(cl, args[0])
			if err != nil {
				return err
			}
			if err = cl.DeleteListAt(apiclient.ListTarget{ID: l.ID, Version: l.EntityVersion}); err != nil {
				return targetError(err, l.ID)
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.deletedList", safeText(l.Str("name"))))
			return nil
		}},
	)
	return list
}

func listNameCmd(rename bool) *cobra.Command {
	var name textInput
	cmd := &cobra.Command{Use: "create [name]", Short: "create a list", Args: cobra.MaximumNArgs(1)}
	if rename {
		cmd.Use = "rename <id|name> [new name]"
		cmd.Short = "rename a list"
		cmd.Args = cobra.RangeArgs(1, 2)
	}
	name.register(cmd, "list", "", "", false)
	previewFlags(cmd)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if rename {
			name.direct = args[1:]
		} else {
			name.direct = args
		}
		if err := name.read(); err != nil {
			return err
		}
		value := strings.TrimSpace(name.raw)
		if value == "" {
			return errors.New(i18n.T("input.missing", i18n.T("input.name")))
		}
		cl, err := ensureClient(resolveConfig())
		if err != nil {
			return err
		}
		b := apiclient.BoundTarget{Kind: model.KindListCreate, Fields: map[string]any{"name": value}}
		var original *model.Entity
		if rename {
			original, err = findListByRef(cl, args[0])
			if err != nil {
				return err
			}
			b.Kind, b.ID = model.KindListUpdate, original.ID
			b.Fields["entity_version"] = original.EntityVersion
			if original.Str("name") == value || original.Str("name") == name.raw {
				if cmd.Flags().Changed("expect-digest") {
					return errors.New(i18n.T("input.digest"))
				}
				fmt.Fprintln(cmd.OutOrStdout(), i18n.T("input.same"))
				return nil
			}
		}
		if ok, err := review(cmd, b, &name); !ok {
			return err
		}
		if rename {
			l, err := cl.RenameListAt(apiclient.ListTarget{ID: b.ID, Version: original.EntityVersion}, value)
			if err != nil {
				return targetError(err, b.ID)
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.renamed", safeText(original.Str("name")), safeText(l.Str("name"))))
		} else {
			l, err := cl.CreateList(value)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.createdList", l.ID, safeText(l.Str("name"))))
		}
		return nil
	}
	return cmd
}
