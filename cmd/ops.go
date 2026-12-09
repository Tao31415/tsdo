package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"tsdo/internal/apiclient"
	"tsdo/internal/buildinfo"
	"tsdo/internal/config"
	"tsdo/internal/netx"
	"tsdo/internal/proc"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print version and build information",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println(buildinfo.Short())
			fmt.Printf("transport: %s  variant: %s\n", netx.Transport, netx.Variant)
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
			fmt.Printf("transport: %s  variant: %s\n", netx.Transport, netx.Variant)
			fmt.Printf("binary:    %s\n", exe)
			fmt.Printf("state dir: %s\n", cfg.StateDir)
			fmt.Printf("  state:   %s\n", filepath.Join(cfg.StateDir, "state.json"))
			fmt.Printf("  ops:     %s\n", filepath.Join(cfg.StateDir, "ops"))
			fmt.Printf("  logs:    %s\n", filepath.Join(cfg.StateDir, "logs"))
			fmt.Printf("  tsnet:   %s\n", filepath.Join(cfg.StateDir, "tsnet"))
			fmt.Printf("hostname:  %s\n", cfg.Hostname)
			fmt.Printf("local:     %s\n", cfg.LocalURL())
			fmt.Printf("sync:      port=%d interval=%s\n", cfg.SyncPort, cfg.SyncInterval)
			if data, err := os.ReadFile(filepath.Join(cfg.StateDir, "state.json")); err == nil {
				var st struct {
					NodeID string `json:"node_id"`
				}
				if json.Unmarshal(data, &st) == nil {
					fmt.Printf("node:      %s\n", st.NodeID)
				}
			}
			if proc.Healthy(cfg.LocalURL()) {
				fmt.Println("server:    running")
			} else {
				fmt.Println("server:    not running (starts automatically on first command)")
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
			fmt.Println("server stopped")
			return nil
		},
	}
}

// stopServer asks the daemon at cfg.LocalURL() to exit. When strict is false
// it only warns on failure, for update/uninstall best-effort cleanup.
func stopServer(cfg config.Config, strict bool, wait time.Duration) error {
	url := cfg.LocalURL()
	if !proc.Healthy(url) {
		if strict {
			return fmt.Errorf("tsdo server is not running at %s", url)
		}
		return nil
	}
	if err := apiclient.New(url).Shutdown(); err != nil {
		if strict {
			return err
		}
		fmt.Fprintf(os.Stderr, "warning: could not stop server: %v\n", err)
		return nil
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if !proc.Healthy(url) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	if strict {
		return fmt.Errorf("server did not stop within %s", wait)
	}
	fmt.Fprintf(os.Stderr, "warning: server did not stop within %s\n", wait)
	return nil
}

func newUninstallCmd() *cobra.Command {
	var yes, keepData bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "stop the server and remove local tsdo data",
		Long: "Stops the local server and deletes the state directory. The binary is\n" +
			"not deleted automatically; its path is printed at the end.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := resolveConfig()
			if !yes {
				fmt.Printf("Remove tsdo state at %s? [y/N] ", cfg.StateDir)
				answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				switch strings.ToLower(strings.TrimSpace(answer)) {
				case "y", "yes":
				default:
					fmt.Println("aborted")
					return nil
				}
			}
			if err := stopServer(cfg, false, 5*time.Second); err != nil {
				return err
			}
			if !keepData {
				if err := os.RemoveAll(cfg.StateDir); err != nil {
					return fmt.Errorf("remove state dir: %w", err)
				}
				fmt.Printf("removed data: %s\n", cfg.StateDir)
			} else {
				fmt.Printf("kept data: %s\n", cfg.StateDir)
			}
			exe, _ := os.Executable()
			fmt.Printf("delete the binary manually if you no longer need it: %s\n", exe)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "do not ask for confirmation")
	cmd.Flags().BoolVar(&keepData, "keep-data", false, "keep the state directory")
	return cmd
}
