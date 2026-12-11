package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/spf13/cobra"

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
		Short: "show node, tailscale and sync status",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			h, err := cl.GetHealth()
			if err != nil {
				return err
			}
			st, _ := cl.GetSyncStatus()
			online := 0
			for _, p := range st.Peers {
				if p.Online {
					online++
				}
			}
			fmt.Printf("%s:     %s\n", i18n.T("cli.field.node"), h.Node)
			fmt.Printf("%s:  %s\n", i18n.T("cli.field.version"), h.Version)
			fmt.Printf("%s:      mode=%s state=%s hostname=%s ips=%v\n",
				i18n.T("cli.field.net"), h.Net.Mode, h.Net.State, h.Net.Hostname, h.Net.IPs)
			fmt.Printf("%s: %s\n", i18n.T("cli.field.peers"), i18n.T("cli.peersOnline", online, len(st.Peers), st.Interval))
			fmt.Printf("%s: %s\n", i18n.T("cli.field.tz"), time.Local.String())
			for _, p := range st.Peers {
				status := i18n.T("cli.peer.offline")
				if p.Online {
					status = i18n.T("cli.peer.online")
				}
				line := fmt.Sprintf("  %-24s %-8s last_ok=%s", p.Hostname, status, p.LastOK)
				if p.RTTUS > 0 || p.RTTMS > 0 {
					rtt := fmt.Sprintf("%dµs", p.RTTUS)
					if p.RTTMS > 0 || p.RTTUS >= 1000 {
						ms := p.RTTMS
						if ms == 0 {
							ms = p.RTTUS / 1000
						}
						rtt = fmt.Sprintf("%dms", ms)
					}
					line += "  rtt=" + rtt
				}
				if p.LastErr != "" {
					line += "  err=" + p.LastErr
				}
				fmt.Println(line)
			}
			if h.Net.AuthURL != "" {
				fmt.Printf("%s:    %s\n", i18n.T("cli.field.login"), h.Net.AuthURL)
			}
			if len(h.Warnings) > 0 {
				fmt.Printf("%s: %d\n", i18n.T("cli.field.warnings"), len(h.Warnings))
				for _, w := range h.Warnings {
					fmt.Printf("  - %s\n", w)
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
			fmt.Println(i18n.T("cli.syncTriggered"))
			return nil
		},
	}
}

func newLoginCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "log in this device to the tailnet (prints the auth URL)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			cl, err := ensureClient(cfg)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			lastState, lastURL := "", ""
			fmt.Println(i18n.T("cli.login.wait"))
			for {
				h, err := cl.GetHealth()
				if err == nil {
					if h.Net.State != lastState {
						fmt.Printf("%s\n", i18n.T("cli.login.state", h.Net.State))
						lastState = h.Net.State
					}
					if h.Net.AuthURL != "" && h.Net.AuthURL != lastURL {
						fmt.Print(i18n.T("cli.login.open", h.Net.AuthURL))
						lastURL = h.Net.AuthURL
					}
					if h.Net.State == "Running" {
						fmt.Println(i18n.T("cli.login.ok", h.Node, h.Net.Hostname, h.Net.IPs))
						return nil
					}
				}
				select {
				case <-ctx.Done():
					return fmt.Errorf("%s", i18n.T("cli.login.aborted"))
				case <-time.After(2 * time.Second):
				}
			}
		},
	}
}

func newWebCmd() *cobra.Command {
	var noOpen bool
	cmd := &cobra.Command{
		Use:   "web",
		Short: "open the web UI in a browser (also reachable from the tailnet)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			if _, err := ensureClient(cfg); err != nil {
				return err
			}
			url := cfg.LocalURL() + "/web/"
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
			fmt.Printf("%s: %s\n", i18n.T("cli.stateDir"), cfg.StateDir)
			statePath := filepath.Join(cfg.StateDir, "state.json")
			if data, err := os.ReadFile(statePath); err == nil {
				fmt.Printf("state.json:\n%s\n", data)
			} else {
				fmt.Println(i18n.T("cli.stateMissing"))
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
				fmt.Printf("node %-20s %6d ops\n", n, cnt)
			}
			fmt.Println(i18n.T("cli.opsSummary", total, len(all)))
			if gaps := lg.SeqGaps(); len(gaps) > 0 {
				fmt.Println(i18n.T("cli.seqGaps"))
				for n, gs := range gaps {
					fmt.Printf("  %s: %v\n", n, gs)
				}
			}
			warnings := lg.Warnings()
			if len(warnings) > 0 {
				fmt.Printf("%s\n", i18n.T("cli.warningsN", len(warnings)))
				for _, w := range warnings {
					fmt.Printf("  - %s\n", w)
				}
			} else {
				fmt.Println(i18n.T("cli.logOk"))
			}
			return nil
		},
	}
}
