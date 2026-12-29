package cmd

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"tsdo/internal/api"
	"tsdo/internal/buildinfo"
	"tsdo/internal/config"
	"tsdo/internal/core"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/netx"
	"tsdo/internal/proc"
)

func newServerCmd() *cobra.Command {
	var (
		foreground bool
		daemon     bool
	)
	cmd := &cobra.Command{
		Use:   "server",
		Short: "run the sync server (the state owner; UI processes attach to it)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if daemon && foreground {
				return fmt.Errorf("--daemon and --foreground are mutually exclusive")
			}
			return runServer(resolveConfig())
		},
	}
	cmd.Flags().BoolVar(&foreground, "foreground", false, "explicitly run in the foreground (the default)")
	cmd.Flags().BoolVar(&daemon, "daemon", false, "indicate a detached child (logs are redirected by the parent)")
	return cmd
}

func runServer(cfg config.Config) error {
	if err := os.MkdirAll(cfg.StateDir, 0755); err != nil {
		return err
	}
	lease, err := proc.Acquire(cfg.StateDir)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T("cli.err.busy"), err)
	}
	defer lease.Close()
	if err := cfg.EnsureDirs(); err != nil {
		return err
	}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	logf := func(format string, args ...any) { log.Printf(format, args...) }

	c, err := core.Open(cfg.StateDir)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	localLn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.LocalPort))
	if err != nil {
		return fmt.Errorf("listen local api on :%d: %w (use --local-port)", cfg.LocalPort, err)
	}

	// Start only the loopback service. Neither the old login directory nor
	// system tailscaled participates in local edits or group creation.
	c.SetNodeInfo(netx.CurrentNodeInfo(cfg.Hostname))
	apiSrv := api.New(c, nil, buildinfo.Version, group.New(cfg.StateDir, c.NodeID()))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	apiSrv.SetShutdown(stop) // POST /shutdown (local only) for stop/update/uninstall

	logf("tsdo server transport=%s version=%s", netx.Transport, buildinfo.Version)
	logf("local api: %s  web: %s/web/", cfg.LocalURL(), cfg.LocalURL())

	localSrv := &http.Server{
		Handler:     apiSrv.LocalMux(lease.ID),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	go func() {
		if err := localSrv.Serve(localLn); err != nil && err != http.ErrServerClosed {
			logf("local api: %v", err)
		}
	}()

	<-ctx.Done()
	logf("shutting down")
	shCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return localSrv.Shutdown(shCtx)
}
