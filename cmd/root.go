package cmd

import (
	"errors"
	"strings"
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

type selectionValue interface {
	String() string
	Type() string
	Set(string) error
}

type selectionFlag struct {
	selectionValue
	count int
}

func (s *selectionFlag) Set(v string) error {
	s.count++
	return s.selectionValue.Set(v)
}

func NewRootCmd() *cobra.Command {
	var dir, port selectionFlag
	root := &cobra.Command{
		Use:   "tsdo",
		Short: "local-first todo list",
		Long: "Manage todos offline. Use `tsdo devices` to view or create a personal device group.\n" +
			"Run `tsdo` without arguments to open the TUI, or use subcommands for scripting.",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			i18n.Init(resolveConfig().Lang)
			strict := cmd.Name() == "upgrade-format" || cmd.Parent() != nil && cmd.Parent().Name() == "maintenance"
			if strict && (dir.count != 1 || port.count != 1) {
				return errors.New(i18n.T("cli.maintenance.select"))
			}
			if strict || cmd.Name() == "update" || cmd.Name() == "uninstall" {
				if dir.count > 1 || port.count > 1 || dir.count == 1 && strings.TrimSpace(flagStateDir) == "" || port.count == 1 && (flagLocalPort < 1 || flagLocalPort > 65535) {
					return errors.New(i18n.T("cli.err.replica"))
				}
			}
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

	for name, counter := range map[string]*selectionFlag{"state-dir": &dir, "local-port": &port} {
		flag := pf.Lookup(name)
		counter.selectionValue = flag.Value
		flag.Value = counter
	}
	root.AddCommand(
		newServerCmd(),
		newDevicesCmd(),
		newOriginsCmd(),
		newSubmissionsCmd(), newPendingCmd(), newDeletedCmd(), newShowCmd(),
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
		newDoctorCmd(), newMaintenanceCmd(), newUpgradeCmd(),
		newVersionCmd(),
		newInfoCmd(),
		newStopCmd(),
		newUpdateCmd(), newRegisterCmd(),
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
