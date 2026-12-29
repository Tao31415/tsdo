package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/spf13/cobra"

	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/opstore"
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

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "validate the local operation log (read-only)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s: %s\n", i18n.T("cli.stateDir"), cfg.StateDir)
			statePath := filepath.Join(cfg.StateDir, "state.json")
			if data, err := os.ReadFile(statePath); err == nil {
				var st struct {
					NodeID string `json:"node_id"`
				}
				if json.Unmarshal(data, &st) != nil || !opstore.ValidNode(st.NodeID) {
					return fmt.Errorf("%s", i18n.T("cli.err.state"))
				}
				fmt.Fprintf(out, "%s: %s\n", i18n.T("cli.field.node"), st.NodeID)
				if group.New(cfg.StateDir, st.NodeID).Status().State == group.Unavailable {
					fmt.Fprintln(out, i18n.T("cli.err.group"))
				}
			} else {
				fmt.Fprintln(out, i18n.T("cli.stateMissing"))
			}
			lg, err := opstore.Open(filepath.Join(cfg.StateDir, "ops"), false)
			if err != nil {
				return err
			}
			all := lg.All()
			total := 0
			for _, n := range lg.Nodes() {
				cnt := len(all[n])
				total += cnt
				fmt.Fprintf(out, "node %-20s %6d ops\n", n, cnt)
			}
			fmt.Fprintln(out, i18n.T("cli.opsSummary", total, len(all)))
			if gaps := lg.SeqGaps(); len(gaps) > 0 {
				fmt.Fprintln(out, i18n.T("cli.seqGaps"))
				for n, gs := range gaps {
					fmt.Fprintf(out, "  %s: %v\n", n, gs)
				}
			}
			warnings := lg.Warnings()
			if len(warnings) > 0 {
				fmt.Fprintf(out, "%s\n", i18n.T("cli.warningsN", len(warnings)))
				for _, w := range warnings {
					fmt.Fprintf(out, "  - %s\n", w)
				}
			} else {
				fmt.Fprintln(out, i18n.T("cli.logOk"))
			}
			return nil
		},
	}
}
