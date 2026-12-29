package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func newDevicesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "devices [create|join|end]",
		Short: "add a device or manage the local device group",
		RunE: func(cmd *cobra.Command, args []string) error {
			action := ""
			if len(args) == 1 {
				action = args[0]
			}
			if len(args) > 1 || (action != "" && action != "create" && action != "join" && action != "end") {
				return errors.New(i18n.T("group.usage"))
			}
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if action == "create" {
				g, err := cl.CreateGroup()
				if err != nil {
					return err
				}
				fmt.Fprintln(out, i18n.T("group.created"))
				printGroup(out, g)
				return nil
			}
			g, err := cl.GetGroup()
			if err != nil {
				return err
			}
			if g.State == group.Unavailable {
				return errors.New(i18n.T("cli.err.group"))
			}
			switch action {
			case "end":
				if !g.CanEnd() {
					return errors.New(i18n.T("api.group_changed"))
				}
				fmt.Fprint(out, i18n.T("group.confirm", g.ID))
				answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				switch strings.ToLower(strings.TrimSpace(answer)) {
				case "y", "yes", "是":
					if _, err = cl.EndGroup(g); err != nil {
						return err
					}
					fmt.Fprintln(out, i18n.T("group.ended"))
				default:
					fmt.Fprintln(out, i18n.T("group.cancelled"))
				}
			case "join":
				return errors.New(i18n.T("group.pairing"))
			default:
				fmt.Fprintln(out, i18n.T("group.title"))
				printGroup(out, g)
				if g.State == group.Independent {
					fmt.Fprintln(out, "  tsdo devices create  "+i18n.T("group.create"))
					fmt.Fprintln(out, "  tsdo devices join    "+i18n.T("group.join"))
				} else if g.CanEnd() {
					fmt.Fprintln(out, "  tsdo devices end     "+i18n.T("group.end"))
				}
			}
			return nil
		},
	}
}

func printGroup(w io.Writer, g group.Status) {
	switch g.State {
	case group.Independent:
		fmt.Fprintln(w, i18n.T("group.independent"))
		if g.PreviousGroup {
			fmt.Fprintln(w, i18n.T("group.previous"))
		}
	case group.Active:
		fmt.Fprintln(w, i18n.T("group.roster", g.ID, g.Version))
		fmt.Fprintln(w, i18n.T("group.admin", len(g.Members), shortID(g.MemberID)))
	default:
		fmt.Fprintln(w, i18n.T("cli.err.group"))
		return
	}
	fmt.Fprintln(w, i18n.T("group.pairing"))
}
