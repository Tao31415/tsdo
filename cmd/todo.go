package cmd

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"tsdo/internal/i18n"
)

func newAddCmd() *cobra.Command {
	var (
		listRef  string
		notes    string
		priority int
		due      string
	)
	cmd := &cobra.Command{
		Use:   "add <title>",
		Short: "add a todo",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if priority < 0 || priority > 3 {
				return fmt.Errorf("%s", i18n.T("cli.err.priority"))
			}
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			listID, err := ensureListByRef(cl, listRef)
			if err != nil {
				return err
			}
			title := strings.Join(args, " ")
			t, err := cl.CreateTodo(listID, title, notes, priority, due)
			if err != nil {
				return err
			}
			fmt.Println(i18n.T("cli.added", shortID(t.ID), t.Str("title")))
			return nil
		},
	}
	cmd.Flags().StringVarP(&listRef, "list", "l", "", "list id or name (created if missing; default Inbox)")
	cmd.Flags().StringVarP(&notes, "notes", "n", "", "notes")
	cmd.Flags().IntVarP(&priority, "priority", "p", 2, "priority 0 (highest) .. 3")
	cmd.Flags().StringVarP(&due, "due", "d", "", "due date YYYY-MM-DD (UTC midnight) or RFC3339; stored in UTC")
	return cmd
}

func newLsCmd() *cobra.Command {
	var (
		listRef string
		all     bool
	)
	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list-todos"},
		Short:   "list todos",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			var listID string
			if listRef != "" {
				l, err := findListByRef(cl, listRef)
				if err != nil {
					return err
				}
				listID = l.ID
			}
			lists, err := cl.GetLists()
			if err != nil {
				return err
			}
			names := map[string]string{}
			for _, l := range lists {
				names[l.ID] = i18n.DisplayListName(l.Str("name"))
			}
			todos, err := cl.GetTodos(listID, true)
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tDONE\tPRI\tDUE\tLIST\tTITLE")
			count := 0
			for _, t := range todos {
				if t.Bool("done") && !all {
					continue
				}
				count++
				done := "[ ]"
				if t.Bool("done") {
					done = "[x]"
				}
				fmt.Fprintf(w, "%s\t%s\tP%d\t%s\t%s\t%s\n",
					shortID(t.ID), done, t.Int("priority"), i18n.DisplayTime(t.Str("due")),
					names[t.Str("list_id")], t.Str("title"))
			}
			w.Flush()
			if count == 0 {
				fmt.Println(i18n.T("cli.noTodos"))
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&listRef, "list", "l", "", "filter by list id or name")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "include completed todos")
	return cmd
}

func newDoneCmd() *cobra.Command {
	var undo bool
	cmd := &cobra.Command{
		Use:   "done <id>",
		Short: "mark a todo done (or undone with --undo)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			t, err := resolveTodo(cl, args[0])
			if err != nil {
				return err
			}
			if _, err := cl.PatchTodo(t.ID, map[string]any{"done": !undo}); err != nil {
				return err
			}
			verb := i18n.T("cli.done")
			if undo {
				verb = i18n.T("cli.undone")
			}
			fmt.Println(i18n.T("cli.doneLine", verb, shortID(t.ID), t.Str("title")))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&undo, "undo", "u", false, "mark as not done")
	return cmd
}

func newEditCmd() *cobra.Command {
	var (
		title    string
		notes    string
		due      string
		priority int
		listRef  string
	)
	cmd := &cobra.Command{
		Use:   "edit <id>",
		Short: "edit a todo",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fields := map[string]any{}
			fl := cmd.Flags()
			if fl.Changed("title") {
				if strings.TrimSpace(title) == "" {
					return fmt.Errorf("%s", i18n.T("cli.err.titleEmpty"))
				}
				fields["title"] = title
			}
			if fl.Changed("notes") {
				fields["notes"] = notes
			}
			if fl.Changed("due") {
				fields["due"] = due
			}
			if fl.Changed("priority") {
				if priority < 0 || priority > 3 {
					return fmt.Errorf("%s", i18n.T("cli.err.priority"))
				}
				fields["priority"] = priority
			}
			if len(fields) == 0 && !fl.Changed("list") {
				return fmt.Errorf("%s", i18n.T("cli.err.nothing"))
			}
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			t, err := resolveTodo(cl, args[0])
			if err != nil {
				return err
			}
			if fl.Changed("list") {
				listID, err := ensureListByRef(cl, listRef)
				if err != nil {
					return err
				}
				fields["list_id"] = listID
			}
			updated, err := cl.PatchTodo(t.ID, fields)
			if err != nil {
				return err
			}
			fmt.Println(i18n.T("cli.updated", shortID(updated.ID), updated.Str("title")))
			return nil
		},
	}
	cmd.Flags().StringVarP(&title, "title", "t", "", "new title")
	cmd.Flags().StringVarP(&notes, "notes", "n", "", "new notes")
	cmd.Flags().StringVarP(&due, "due", "d", "", "new due date YYYY-MM-DD (UTC midnight) or RFC3339; empty clears")
	cmd.Flags().IntVarP(&priority, "priority", "p", 2, "new priority 0..3")
	cmd.Flags().StringVarP(&listRef, "list", "l", "", "move to list id or name")
	return cmd
}

func newRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "delete a todo",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			t, err := resolveTodo(cl, args[0])
			if err != nil {
				return err
			}
			if err := cl.DeleteTodo(t.ID); err != nil {
				return err
			}
			fmt.Println(i18n.T("cli.deleted", shortID(t.ID), t.Str("title")))
			return nil
		},
	}
}

func newRestoreCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restore <id>",
		Short: "restore a deleted todo (by full id)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			t, err := cl.RestoreTodo(args[0])
			if err != nil {
				return err
			}
			title := ""
			if t != nil {
				title = t.Str("title")
			}
			fmt.Println(i18n.T("cli.restored", shortID(args[0]), title))
			return nil
		},
	}
}

func newListCmd() *cobra.Command {
	list := &cobra.Command{
		Use:     "list",
		Aliases: []string{"lists"},
		Short:   "manage lists",
	}
	list.AddCommand(
		&cobra.Command{
			Use:   "ls",
			Short: "show lists",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg := resolveConfig()
				cl, err := ensureClient(cfg)
				if err != nil {
					return err
				}
				lists, err := cl.GetLists()
				if err != nil {
					return err
				}
				todos, _ := cl.GetTodos("", true)
				open := map[string]int{}
				for _, t := range todos {
					if !t.Bool("done") {
						open[t.Str("list_id")]++
					}
				}
				w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
				fmt.Fprintln(w, "ID\tOPEN\tNAME")
				for _, l := range lists {
					fmt.Fprintf(w, "%s\t%d\t%s\n", shortID(l.ID), open[l.ID], i18n.DisplayListName(l.Str("name")))
				}
				w.Flush()
				if len(lists) == 0 {
					fmt.Println(i18n.T("cli.noLists"))
				}
				return nil
			},
		},
		&cobra.Command{
			Use:   "create <name>",
			Short: "create a list",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg := resolveConfig()
				cl, err := ensureClient(cfg)
				if err != nil {
					return err
				}
				l, err := cl.CreateList(args[0])
				if err != nil {
					return err
				}
				fmt.Println(i18n.T("cli.createdList", shortID(l.ID), l.Str("name")))
				return nil
			},
		},
		&cobra.Command{
			Use:   "rename <id|name> <new name>",
			Short: "rename a list",
			Args:  cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg := resolveConfig()
				cl, err := ensureClient(cfg)
				if err != nil {
					return err
				}
				l, err := findListByRef(cl, args[0])
				if err != nil {
					return err
				}
				renamed, err := cl.RenameList(l.ID, args[1])
				if err != nil {
					return err
				}
				fmt.Println(i18n.T("cli.renamed", l.Str("name"), renamed.Str("name")))
				return nil
			},
		},
		&cobra.Command{
			Use:   "rm <id|name>",
			Short: "delete a list (todos keep their list_id)",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg := resolveConfig()
				cl, err := ensureClient(cfg)
				if err != nil {
					return err
				}
				l, err := findListByRef(cl, args[0])
				if err != nil {
					return err
				}
				if err := cl.DeleteList(l.ID); err != nil {
					return err
				}
				fmt.Println(i18n.T("cli.deletedList", l.Str("name")))
				return nil
			},
		},
	)
	return list
}
