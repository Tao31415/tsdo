package cmd

import (
	"time"

	"github.com/spf13/cobra"

	"tsdo/internal/config"
	"tsdo/internal/i18n"
)

var (
	flagStateDir  string
	flagHostname  string
	flagLocalPort int
	flagSyncPort  int
	flagInterval  time.Duration
	flagVerbose   bool
	flagLang      string
)

func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "tsdo",
		Short: "local-first todo list",
		Long: "Manage todos offline. Use `tsdo devices` to view or create a personal device group.\n" +
			"Run `tsdo` without arguments to open the TUI, or use subcommands for scripting.",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			i18n.Init(resolveConfig().Lang)
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTUI()
		},
	}
	pf := root.PersistentFlags()
	pf.StringVar(&flagStateDir, "state-dir", "", "state directory (default: <user config dir>/tsdo)")
	pf.StringVar(&flagHostname, "hostname", "", "device hostname (default: tsdo-<machine>)")
	pf.IntVar(&flagLocalPort, "local-port", 0, "local API port (default 8420)")
	pf.IntVar(&flagSyncPort, "sync-port", 0, "initial Tailcat service port (saved on first setup, default 8421)")
	pf.DurationVar(&flagInterval, "sync-interval", 0, "anti-entropy sync interval (default 5s)")
	pf.BoolVarP(&flagVerbose, "verbose", "v", false, "verbose logging")
	pf.StringVar(&flagLang, "lang", "", "output language: en or zh (default: detected from locale)")

	root.AddCommand(
		newServerCmd(),
		newDevicesCmd(),
		newOriginsCmd(),
		newAddCmd(),
		newLsCmd(),
		newDoneCmd(),
		newEditCmd(),
		newRmCmd(),
		newRestoreCmd(),
		newListCmd(),
		newTUICmd(),
		newWebCmd(),
		newStatusCmd(),
		newSyncCmd(),
		newDoctorCmd(),
		newVersionCmd(),
		newInfoCmd(),
		newStopCmd(),
		newUpdateCmd(),
		newUninstallCmd(),
	)
	return root
}

func resolveConfig() config.Config {
	cfg := config.Default()
	if flagStateDir != "" {
		cfg.StateDir = flagStateDir
	}
	if flagHostname != "" {
		cfg.Hostname = flagHostname
	}
	if flagLocalPort > 0 {
		cfg.LocalPort = flagLocalPort
	}
	if flagSyncPort > 0 {
		cfg.SyncPort = flagSyncPort
	}
	if flagInterval > 0 {
		cfg.SyncInterval = flagInterval
	}
	cfg.Verbose = flagVerbose
	if flagLang != "" {
		cfg.Lang = flagLang
	}
	return cfg
}
