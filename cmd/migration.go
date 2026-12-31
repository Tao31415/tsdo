package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func runMigration(cmd *cobra.Command, cl *apiclient.Client, g group.Status, action string) error {
	out := cmd.OutOrStdout()
	m := g.Migration
	invalid := errors.New(i18n.T("api.group_migration"))
	switch action {
	case "open-migration":
		if !g.CanHostMigration || m != nil || g.Nearby != nil {
			return invalid
		}
		entry, err := cl.OpenMigration(g)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, i18n.T("migration.share"))
		fmt.Fprintln(out, i18n.T("migration.verifyBy", entry.ExpiresAt.Local().Format("15:04:05")))
		fmt.Fprintln(out, entry.Token)
		return nil
	case "migrate":
		if !g.CanMigrate || m != nil {
			return invalid
		}
		fmt.Fprintln(out, i18n.T("migration.input"))
		input, err := bufio.NewReader(io.LimitReader(cmd.InOrStdin(), 16386)).ReadString('\n')
		entry := strings.TrimSpace(input)
		if err != nil && err != io.EOF || entry == "" || len(entry) > 16384 {
			return invalid
		}
		next, err := cl.ApplyMigration(g, entry)
		if err != nil {
			return err
		}
		printMigration(out, next)
		return nil
	}
	step := strings.TrimSuffix(action, "-migration")
	if m == nil {
		return invalid
	}
	if step != "cancel" {
		approve := step == "approve"
		if m.Request == "" || approve && m.Approved || approve != g.CanHostMigration {
			return invalid
		}
		if !confirmDevice(cmd, apiclient.MigrationPrompt(m, approve)) {
			return nil
		}
	}
	next, err := cl.ChangeMigration(g, step)
	if err != nil {
		if step == "confirm" {
			if current, readErr := cl.GetGroup(); readErr == nil && current.MigrationPending {
				printGroup(out, current)
			}
		}
		return err
	}
	switch step {
	case "confirm":
		if next.State == group.Active {
			fmt.Fprintln(out, i18n.T("migration.done"))
		}
		printGroup(out, next)
	case "approve":
		printMigration(out, next)
	case "cancel":
		fmt.Fprintln(out, i18n.T("migration.closed"))
	}
	return nil
}

func printMigration(out io.Writer, g group.Status) {
	m := g.Migration
	if m == nil {
		if g.CanHostMigration && g.Nearby == nil {
			fmt.Fprintln(out, "  tsdo devices open-migration    "+i18n.T("migration.open"))
		} else if g.CanMigrate {
			fmt.Fprintln(out, "  tsdo devices migrate           "+i18n.T("migration.input"))
		}
		return
	}
	fmt.Fprintln(out, apiclient.MigrationDeadline(m))
	if m.Request != "" {
		fmt.Fprintln(out, apiclient.MigrationSelection(m))
	}
	switch {
	case m.Approved && g.CanHostMigration:
		fmt.Fprintln(out, i18n.T("migration.approved"))
	case m.Request == "":
		fmt.Fprintln(out, i18n.T("migration.wait"))
	case g.CanHostMigration && m.Replace != "":
		fmt.Fprintln(out, "  tsdo devices approve-migration "+m.Replace+"  "+i18n.T("migration.replace"))
	case g.CanHostMigration:
		fmt.Fprintln(out, "  tsdo devices approve-migration "+i18n.T("migration.approve"))
	default:
		hint := "migration.ready"
		if m.Approved {
			hint = "migration.received"
		}
		fmt.Fprintln(out, i18n.T(hint))
		fmt.Fprintln(out, "  tsdo devices confirm-migration "+i18n.T("migration.confirm"))
	}
	fmt.Fprintln(out, "  tsdo devices cancel-migration  "+i18n.T("migration.cancel"))
}
