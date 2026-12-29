package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"tsdo/internal/apiclient"
	"tsdo/internal/i18n"
)

// Include deleted targets and list operations, which are absent from the
// current todo list. Only an unambiguous prefix selects a history.
func originTarget(cl *apiclient.Client, ref string) (string, error) {
	nodes, err := cl.GetNodes()
	if err != nil {
		return "", err
	}
	if _, ok := nodes.Targets[ref]; ok {
		return ref, nil
	}
	var found string
	for id := range nodes.Targets {
		if strings.HasPrefix(id, ref) {
			if found != "" {
				return "", errors.New(i18n.T("origin.ambiguous"))
			}
			found = id
		}
	}
	if found == "" {
		return "", errors.New(i18n.T("origin.missing"))
	}
	return found, nil
}

func newOriginsCmd() *cobra.Command {
	var before string
	cmd := &cobra.Command{
		Use:   "origins [todo-or-list-id]",
		Short: "inspect operation origins, newest first",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, err := ensureClient(resolveConfig())
			if err != nil {
				return err
			}
			var target string
			if len(args) > 0 {
				target, err = originTarget(cl, args[0])
				if err != nil {
					return err
				}
			}
			page, err := cl.GetOrigins(target, before)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintln(out, i18n.T("tui.nodes.title"))
			if len(page.Entries) == 0 {
				fmt.Fprintln(out, i18n.T("tui.nodes.empty"))
			}
			for _, e := range page.Entries {
				fmt.Fprintln(out)
				for i, line := range apiclient.OriginLines(e) {
					if i > 0 {
						line = "  " + line
					}
					fmt.Fprintln(out, line)
				}
			}
			if page.Next != "" {
				fmt.Fprintln(out, i18n.T("origin.older", page.Next))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&before, "before", "", "show older entries before this operation ID (node:seq)")
	return cmd
}
