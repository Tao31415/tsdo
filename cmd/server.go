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
	"tsdo/internal/netx"
	"tsdo/internal/sync"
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

	nt := netx.New(netx.Config{
		StateDir: cfg.StateDir,
		Hostname: cfg.Hostname,
		SyncPort: cfg.SyncPort,
		Verbose:  cfg.Verbose,
		Logf:     logf,
	})
	engine := sync.New(c, nt, cfg.SyncPort, cfg.SyncInterval, logf)
	apiSrv := api.New(c, engine, buildinfo.Version, nt)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	apiSrv.SetShutdown(stop) // POST /shutdown (local only) for stop/update/uninstall

	logf("tsdo server node=%s hostname=%s state=%s transport=%s version=%s",
		c.NodeID(), cfg.Hostname, cfg.StateDir, netx.Transport, buildinfo.Version)
	logf("local api: %s  web: %s/web/", cfg.LocalURL(), cfg.LocalURL())

	localSrv := &http.Server{Handler: apiSrv.LocalMux()}
	go func() {
		if err := localSrv.Serve(localLn); err != nil && err != http.ErrServerClosed {
			logf("local api: %v", err)
		}
	}()

	if err := nt.Start(ctx); err != nil {
		logf("net start: %v", err)
	}
	infoCtx, infoCancel := context.WithTimeout(ctx, 2*time.Second)
	c.SetNodeInfo(netx.CurrentNodeInfo(infoCtx, nt, cfg.Hostname))
	infoCancel()
	engine.Start(ctx)

	go serveTailnet(ctx, nt, cfg, apiSrv.TailnetMux(), logf)

	<-ctx.Done()
	logf("shutting down")
	shCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	localSrv.Shutdown(shCtx)
	engine.Stop()
	nt.Close()
	return nil
}

// serveTailnet binds the sync listener on the tailnet. For tsnet the first
// Listen blocks until the node is authenticated, hence the retry loop: the
// local API（including /health auth_url）must stay available meanwhile.
func serveTailnet(ctx context.Context, nt netx.Net, cfg config.Config, h http.Handler, logf func(string, ...any)) {
	for {
		ln, err := nt.Listen(fmt.Sprintf(":%d", cfg.SyncPort))
		if err == nil {
			logf("tailnet api: :%d (mode=%s)", cfg.SyncPort, nt.Mode())
			srv := &http.Server{Handler: h}
			go func() {
				<-ctx.Done()
				shCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				srv.Shutdown(shCtx)
			}()
			if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
				logf("tailnet api: %v", err)
			}
			return
		}
		logf("tailnet listen: %v (retry in 5s)", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}
