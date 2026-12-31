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
	"tsdo/internal/discovery"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
	"tsdo/internal/netx"
	"tsdo/internal/proc"
	syncer "tsdo/internal/sync"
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
	return serveReplicaWithInfo(cfg, func() model.NodeInfo { return netx.CurrentNodeInfo(cfg.Hostname) })
}

func serveReplicaWithInfo(cfg config.Config, localInfo func() model.NodeInfo) error {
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

	// Start the local API and two application-owned Tailcat services. Neither
	// the old login directory nor system tailscaled participates in local edits
	// or group creation.
	groups := group.New(cfg.StateDir, c.NodeID())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	network := netx.NewTailcat(ctx, netx.TailcatConfig{StateDir: cfg.StateDir, SyncPort: cfg.SyncPort, DERPMapURL: cfg.DERPMapURL, Groups: groups, Discovery: discovery.MDNS{Interface: cfg.DiscoveryInterface}, LocalInfo: localInfo, OnInfo: c.SetNodeInfo})
	defer network.Close()
	// Only the directory writer may complete a previously confirmed rebuild.
	// Damaged or unwritable membership must never disable local editing.
	if err := groups.ResumeRebuild(); err != nil {
		logf("group recovery: %v", err)
	}
	engine := syncer.New(c, network, cfg.SyncInterval, logf)
	apiSrv := api.New(c, engine, buildinfo.Version, groups)
	apiSrv.SetPairing(network)
	network.Bind(apiSrv.SyncMux(), apiSrv.PairingMux())
	expiryDone := make(chan struct{})
	go func() {
		defer close(expiryDone)
		groups.RunExpiry(ctx)
	}()
	defer func() {
		engine.Stop()
		stop()
		<-expiryDone
	}()
	engine.Start(ctx)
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
