package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"tsdo/internal/api"
	"tsdo/internal/buildinfo"
	"tsdo/internal/config"
	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/discovery"
	"tsdo/internal/group"
	"tsdo/internal/i18n"
	"tsdo/internal/model"
	"tsdo/internal/netx"
	"tsdo/internal/opstore"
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
	release, err := holdCurrent()
	if err != nil {
		return err
	}
	defer release()
	return serveReplicaWithInfo(cfg, func() model.NodeInfo { return netx.CurrentNodeInfo(cfg.Hostname) }, netx.NewTailcat)
}

type networkFactory func(context.Context, netx.TailcatConfig) *netx.TailcatNet

func serveReplicaWithInfo(cfg config.Config, localInfo func() model.NodeInfo, newNetwork networkFactory) error {
	if core.MaintenanceBlocked(cfg.StateDir) {
		return errors.New(i18n.T("cli.err.maintenance"))
	}
	if err := os.MkdirAll(cfg.StateDir, 0755); err != nil {
		return err
	}
	lease, err := proc.Acquire(cfg.StateDir)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T("cli.err.busy"), err)
	}
	defer lease.Close()
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	logf := func(format string, args ...any) { log.Printf(format, args...) }

	localLn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.LocalPort))
	if err != nil {
		return fmt.Errorf("listen local api on :%d: %w (use --local-port)", cfg.LocalPort, err)
	}

	defer localLn.Close()
	c, err := core.OpenService(cfg.StateDir)
	if errors.Is(err, control.ErrProtected) {
		return errors.New(i18n.T("cli.err.control"))
	}
	if errors.Is(err, core.ErrUpgradeRequired) {
		return errors.New(i18n.T("cli.err.upgradeRequired"))
	}
	if errors.Is(err, opstore.ErrProtected) {
		return errors.New(i18n.T("cli.err.history"))
	}
	if errors.Is(err, core.ErrInvalidState) {
		return errors.New(i18n.T("cli.err.state"))
	}
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	groups := group.New(cfg.StateDir, c.NodeID())
	groups.SetWriteGuard(c.ReserveWrite)
	if reason := c.Protection(); reason != "" {
		logf("offline: %s", i18n.T("cli.err."+reason))
		return serveLocal(ctx, stop, localLn, api.New(c, nil, buildinfo.Version, groups), lease.ID, logf)
	}
	if err := cfg.EnsureDirs(); err != nil {
		return err
	}
	// Start the local API and two application-owned Tailcat services. Neither
	// the old login directory nor system tailscaled participates in local edits
	// or group creation.

	online, disconnect := context.WithCancel(ctx)
	defer disconnect()
	network := newNetwork(online, netx.TailcatConfig{StateDir: cfg.StateDir, SyncPort: cfg.SyncPort, DERPMapURL: cfg.DERPMapURL, Groups: groups, Discovery: discovery.MDNS{Interface: cfg.DiscoveryInterface}, LocalInfo: localInfo, OnInfo: c.SetNodeInfo})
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
		groups.RunExpiry(online)
	}()
	engine.Start(online)
	networkDone := make(chan struct{})
	go func() {
		defer close(networkDone)
		select {
		case <-c.Offline():
		case <-online.Done():
		}
		// Cancel in-flight requests before draining workers. Do not hold the
		// membership or core mutex while closing tunnels and listeners.
		disconnect()
		engine.Stop()
		network.Close()
		<-expiryDone
	}()
	defer func() { disconnect(); <-networkDone }()

	logf("tsdo server transport=%s version=%s", netx.Transport, buildinfo.Version)
	logf("local api: %s  web: %s/web/", cfg.LocalURL(), cfg.LocalURL())

	return serveLocal(ctx, stop, localLn, apiSrv, lease.ID, logf)
}

func serveLocal(ctx context.Context, stop context.CancelFunc, localLn net.Listener, apiSrv *api.API, instance string, logf func(string, ...any)) error {
	apiSrv.SetShutdown(stop)
	localSrv := &http.Server{
		Handler:     apiSrv.LocalMux(instance),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	closeUnstartedOnShutdown(localSrv)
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

// net/http can wait over five seconds for the first request on a new
// connection, longer than our shutdown budget. Drop only those connections
// during shutdown. Once a request is active, let Shutdown drain it normally.
func closeUnstartedOnShutdown(srv *http.Server) {
	var mu sync.Mutex
	pending := make(map[net.Conn]struct{})
	srv.ConnState = func(c net.Conn, state http.ConnState) {
		mu.Lock()
		if state != http.StateNew {
			delete(pending, c)
		} else if pending != nil {
			pending[c] = struct{}{}
		} else {
			// Accept raced with listener shutdown.
			mu.Unlock()
			_ = c.Close()
			return
		}
		mu.Unlock()
	}
	srv.RegisterOnShutdown(func() {
		mu.Lock()
		closing := pending
		pending = nil
		mu.Unlock()
		for c := range closing {
			_ = c.Close()
		}
	})
}
