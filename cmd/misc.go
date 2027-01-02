package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/spf13/cobra"

	"errors"
	"tsdo/internal/apiclient"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/proc"
	"tsdo/internal/tui"
)

func runTUI() error {
	cfg := resolveConfig()
	i18n.Init(cfg.Lang)
	cl, err := ensureClient(cfg)
	if err != nil {
		return err
	}
	return tui.Run(cl)
}

func newTUICmd() *cobra.Command {
	return &cobra.Command{
		Use:     "tui",
		Aliases: []string{"ui"},
		Short:   "open the terminal UI",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTUI()
		},
	}
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "show local node and device group status",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			out := cmd.OutOrStdout()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			h, err := cl.GetHealth()
			if err != nil {
				return err
			}
			if h.Protection != "" {
				fmt.Fprintln(out, i18n.T("cli.offline"), i18n.T("cli.err."+h.Protection))
			}
			g, err := cl.GetGroup()
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s:     %s\n", i18n.T("cli.field.node"), h.Node)
			fmt.Fprintf(out, "%s:  %s\n", i18n.T("cli.field.version"), h.Version)
			fmt.Fprintf(out, "%s: %s\n", i18n.T("cli.field.hostname"), h.Net.Hostname)
			fmt.Fprintf(out, "%s: %s\n", i18n.T("cli.field.tz"), time.Local.String())
			if err := printDevices(out, cl, g); err != nil {
				return err
			}
			if len(h.Warnings) > 0 {
				fmt.Fprintf(out, "%s: %d\n", i18n.T("cli.field.warnings"), len(h.Warnings))
				for _, w := range h.Warnings {
					fmt.Fprintf(out, "  - %s\n", w)
				}
			}
			return nil
		},
	}
}

func newSyncCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "sync",
		Short: "trigger an immediate sync cycle",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			if err := cl.SyncNow(); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.syncTriggered"))
			return nil
		},
	}
}

func newWebCmd() *cobra.Command {
	var noOpen bool
	cmd := &cobra.Command{
		Use:   "web",
		Short: "open the local web UI in a browser",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			url := cl.Base + "/web/"
			fmt.Println(url)
			if !noOpen {
				if err := openBrowser(url); err != nil {
					fmt.Fprintf(os.Stderr, "%s\n", i18n.T("cli.browser.fail", err))
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "print the URL only")
	return cmd
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

type integrityError struct{ error }

func ExitCode(err error) int {
	var confirmed integrityError
	if errors.As(err, &confirmed) {
		return 2
	}
	if err != nil {
		return 1
	}
	return 0
}

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{Use: "doctor", Args: cobra.NoArgs, Short: "check local integrity without writing (0 healthy, 1 incomplete, 2 damaged)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			out := cmd.OutOrStdout()
			if bound, e := proc.Probe(cmd.Context(), cfg.StateDir, cfg.LocalURL()); e != nil {
				return errors.New(i18n.T("cli.err.check"))
			} else if bound != "" {
				h, e := apiclient.New(bound).GetHealth()
				if e != nil || !h.OK {
					return errors.New(i18n.T("cli.err.check"))
				}
				fmt.Fprintln(out, i18n.T("cli.maintenance.online", time.Now().UTC().Format(time.RFC3339)))
				if h.Protection != "" {
					problem := errors.New(i18n.T("cli.err." + h.Protection))
					if h.Protection == "check" {
						return problem
					}
					if h.Protection != "upgradeRequired" {
						return integrityError{problem}
					}
					fmt.Fprintln(out, problem)
				}
				return nil
			}
			if phase, e := proc.MaintenanceStatus(cfg.StateDir); phase != "off" || e != nil {
				fmt.Fprintln(out, i18n.T("cli.maintenance."+phase))
			}
			v, err := proc.InspectStopped(cfg.StateDir)
			if err != nil {
				return errors.New(i18n.T("cli.err.check"))
			}
			switch v.Reason() {
			case "upgradeRequired":
				fmt.Fprintln(out, i18n.T("cli.err.upgradeRequired"))
			case "conversion":
				printConversionPhase(cmd, v.ConversionPhase)
			}
			if v.State.Format != 0 && group.New(cfg.StateDir, v.State.NodeID).Status().State == group.Unavailable {
				fmt.Fprintln(out, i18n.T("cli.err.group"))
			}
			if v.Log != nil {
				all := v.Log.All()
				count := 0
				for _, ops := range all {
					count += len(ops)
				}
				fmt.Fprintln(out, i18n.T("cli.opsSummary", count, len(all)))
				if n := len(v.Log.Warnings()); n > 0 {
					fmt.Fprintln(out, i18n.T("cli.warningsN", n))
				}
			}
			if v.Incomplete {
				fmt.Fprintln(out, i18n.T("cli.err.check"))
			}
			if v.Integrity != nil {
				return integrityError{errors.New(i18n.T("cli.err." + v.Reason()))}
			}
			if v.Incomplete {
				return errors.New(i18n.T("cli.err.check"))
			}
			fmt.Fprintln(out, i18n.T("cli.logOk"))
			return nil
		}}
}
