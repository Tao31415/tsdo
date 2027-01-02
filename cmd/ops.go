package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"tsdo/internal/buildinfo"
	"tsdo/internal/config"
	"tsdo/internal/core"
	"tsdo/internal/i18n"
	"tsdo/internal/netx"
	"tsdo/internal/proc"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print version and build information",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println(buildinfo.Short())
			fmt.Printf("transport: %s\n", netx.Transport)
			fmt.Printf("go:        %s\n", runtime.Version())
			return nil
		},
	}
}

func newInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info",
		Short: "show local configuration and paths (works without a server)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			exe, _ := os.Executable()
			fmt.Println(buildinfo.Short())
			fmt.Printf("transport: %s\n", netx.Transport)
			fmt.Printf("%s:    %s\n", i18n.T("cli.field.binary"), exe)
			fmt.Printf("%s: %s\n", i18n.T("cli.field.stateDir"), cfg.StateDir)
			fmt.Printf("  state:   %s\n", filepath.Join(cfg.StateDir, "state.json"))
			fmt.Printf("  ops:     %s\n", filepath.Join(cfg.StateDir, "ops"))
			fmt.Printf("  logs:    %s\n", filepath.Join(cfg.StateDir, "logs"))
			fmt.Printf("  group:   %s\n", filepath.Join(cfg.StateDir, "group"))
			fmt.Printf("hostname:  %s\n", cfg.Hostname)
			fmt.Printf("local:     %s\n", cfg.LocalURL())
			fmt.Printf("sync:      port=%d interval=%s\n", cfg.SyncPort, cfg.SyncInterval)
			fmt.Printf("%s: %s\n", i18n.T("cli.field.tz"), time.Local.String())
			st, stateErr := core.ReadState(filepath.Join(cfg.StateDir, "state.json"))
			if stateErr == nil {
				fmt.Printf("node:      %s\n", st.NodeID)
			}
			// A prepared or sealed replica can still have a format 1 identity.
			// Report the recorded phase without opening or repairing the logs.
			phase, phaseErr := core.FormatStatus(cfg.StateDir)
			switch {
			case phaseErr != nil:
				fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.err.conversion"))
			case phase != "":
				printConversionPhase(cmd, phase)
				if phase != "active" {
					fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.err.conversion"))
				}
			case stateErr == nil && st.Format == 1:
				fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.err.upgradeRequired"))
			}
			if core.MaintenanceBlocked(cfg.StateDir) {
				return printMaintenance(cmd, cfg.StateDir)
			}
			bound, err := proc.Probe(context.Background(), cfg.StateDir, cfg.LocalURL())
			if err != nil {
				return err
			}
			if bound != "" {
				fmt.Printf("server:    %s\n", i18n.T("cli.server.running"))
			} else {
				fmt.Printf("server:    %s\n", i18n.T("cli.server.notRunning"))
			}
			return nil
		},
	}
}

func newStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "stop the local tsdo server gracefully",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := stopServer(resolveConfig(), true, 5*time.Second); err != nil {
				return err
			}
			fmt.Println(i18n.T("cli.server.stopped"))
			return nil
		},
	}
}

// An absent service is acceptable for update and uninstall. An ambiguous
// result or a failed shutdown always aborts the operation.
func stopServer(cfg config.Config, required bool, wait time.Duration) error {
	return proc.Stop(cfg.StateDir, cfg.LocalURL(), required, wait)
}

func newUninstallCmd() *cobra.Command {
	var yes, keepData bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Args:  cobra.NoArgs,
		Short: "stop the server and remove local tsdo data",
		Long: `Stop the selected replica. Use --keep-data to keep its history and group status.
Deleting a member leaves the group locally. The remote roster stays unchanged.
Administrators must transfer control or explicitly end a single-device group.
Unresolved submissions require separate confirmation even with --yes.
External reminders stay in place. Review them with tsdo pending --all.
The command prints the binary path for manual removal.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			target, err := proc.PrepareUninstall(cmd.Context(), cfg.StateDir, cfg.LocalURL(), keepData)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			input := bufio.NewReader(cmd.InOrStdin())
			confirmed := func(prompt string) bool {
				fmt.Fprint(out, prompt)
				answer, _ := input.ReadString('\n')
				switch strings.ToLower(strings.TrimSpace(answer)) {
				case "y", "yes", "是":
					return true
				}
				return false
			}
			loss := target.Loss()
			if !keepData {
				fmt.Fprintln(out, i18n.T("cli.uninstall.loss"))
				fmt.Fprintln(out, i18n.T("cli.uninstall.external"))
				for _, gap := range loss.Gaps {
					fmt.Fprintln(out, i18n.T("sub.gap", gap.Generation, gap.After))
				}
				if loss.RetryOnly > 0 {
					fmt.Fprintln(out, i18n.T("cli.uninstall.retry", loss.RetryOnly))
				}
				if len(loss.Server) > 0 {
					fmt.Fprintln(out, i18n.T("cli.uninstall.server"))
					for _, r := range loss.Server {
						label := i18n.T("sub." + r.State)
						if r.State == "unknown" {
							label = i18n.T("sub.unverified")
						}
						fmt.Fprintf(out, "%s  %s  v%d  %d/%d  %s\n", r.ID, r.Generation, r.Version, r.Completed, r.Total, label)
					}
				}
				if len(loss.Client) > 0 {
					fmt.Fprintln(out, i18n.T("cli.uninstall.client"))
					for _, x := range loss.Client {
						printPending(cmd, x)
					}
				}
				if loss.Unavailable {
					fmt.Fprintln(out, i18n.T("cli.uninstall.unavailable"))
				}
			}
			if !yes {
				prompt := "cli.uninstall.prompt"
				if keepData {
					prompt = "cli.uninstall.keepPrompt"
				}
				if !confirmed(i18n.T(prompt, cfg.StateDir)) {
					fmt.Fprintln(out, i18n.T("cli.uninstall.aborted"))
					return nil
				}
			}
			if loss.NeedsConfirmation() {
				if !confirmed(i18n.T("cli.uninstall.giveUp")) {
					fmt.Fprintln(out, i18n.T("cli.uninstall.aborted"))
					if yes {
						return errors.New(i18n.T("cli.uninstall.required"))
					}
					return nil
				}
				target.ConfirmLoss()
			}
			if err := target.Run(5 * time.Second); err != nil {
				return err
			}
			if !keepData {
				fmt.Fprintln(out, i18n.T("cli.uninstall.removed", cfg.StateDir))
			} else {
				fmt.Fprintln(out, i18n.T("cli.uninstall.kept", cfg.StateDir))
			}
			exe, _ := os.Executable()
			fmt.Fprintln(out, i18n.T("cli.uninstall.binHint", exe))
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "skip only the ordinary prompt, never the separate loss confirmation")
	cmd.Flags().BoolVar(&keepData, "keep-data", false, "keep the state directory")
	return cmd
}
