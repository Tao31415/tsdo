package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"tsdo/internal/buildinfo"
	"tsdo/internal/core"
	"tsdo/internal/i18n"
	"tsdo/internal/opstore"
	"tsdo/internal/persist"
	"tsdo/internal/proc"
	"tsdo/internal/update"
)

func confirmReplica(cmd *cobra.Command, s proc.Selection, key string) error {
	fmt.Fprintf(cmd.OutOrStdout(), "%s  %q  %s\n", i18n.T("cli.stateDir"), s.Dir, s.Base)
	fmt.Fprint(cmd.OutOrStdout(), i18n.T(key))
	answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "yes", "y", "是":
		return nil
	}
	return errors.New(i18n.T("cli.maintenance.cancel"))
}

func holdCurrent() (func(), error) {
	path, err := update.RunningPath()
	if err != nil {
		return nil, err
	}
	release, e := update.HoldProgram(path, buildinfo.Descriptor)
	if e != nil {
		return nil, e
	}
	if _, e = update.RunningPath(); e != nil {
		release()
		return nil, e
	}
	return release, nil
}

func printMaintenance(cmd *cobra.Command, dir string) error {
	phase, err := proc.MaintenanceStatus(dir)
	fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.maintenance."+phase))
	if err == nil && phase != "off" {
		cfg := resolveConfig()
		if sel, e := proc.Select(cmd.Context(), dir, cfg.LocalURL()); e == nil {
			st, _ := core.ReadState(filepath.Join(dir, "state.json"))
			if !sel.Matches(st) {
				fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.err.state"))
			}
		}
	}
	return err
}

func newMaintenanceCmd() *cobra.Command {
	root := &cobra.Command{Use: "maintenance", Short: "inspect or maintain one offline replica"}
	root.AddCommand(newRecoverSubmissionsCmd(), newResetSubmissionsCmd())
	root.AddCommand(&cobra.Command{Use: "accept-history", Args: cobra.NoArgs, Short: "accept reviewed append-only changes to a prepared conversion", RunE: func(cmd *cobra.Command, args []string) error { return upgradeReplica(cmd, false, true) }})
	for _, name := range []string{"status", "enter", "recover", "exit"} {
		root.AddCommand(&cobra.Command{Use: name, Args: cobra.NoArgs, Short: name + " maintenance for --state-dir and --local-port",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg := resolveConfig()
				if name == "status" {
					return printMaintenance(cmd, cfg.StateDir)
				}
				release, err := holdCurrent()
				if err != nil {
					return err
				}
				defer release()
				ctx := cmd.Context()
				sel, err := proc.Select(ctx, cfg.StateDir, cfg.LocalURL())
				if err != nil {
					return err
				}
				switch name {
				case "enter":
					if sel.Phase == "" {
						if err = confirmReplica(cmd, sel, "cli.maintenance.confirm"); err != nil {
							return err
						}
					}
					err = sel.Enter(ctx)
				case "recover":
					if err = confirmReplica(cmd, sel, "cli.maintenance.recover"); err != nil {
						return err
					}
					err = sel.Recover(ctx)
				case "exit":
					err = sel.Exit(ctx)
				}
				if err != nil {
					_ = printMaintenance(cmd, cfg.StateDir)
					return err
				}
				return printMaintenance(cmd, cfg.StateDir)
			}})
	}
	return root
}

func newRecoverSubmissionsCmd() *cobra.Command {
	return &cobra.Command{Use: "recover-submissions", Short: "finish a verified interrupted submission under active maintenance", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		release, err := holdCurrent()
		if err != nil {
			return err
		}
		defer release()
		cfg := resolveConfig()
		sel, err := proc.Select(cmd.Context(), cfg.StateDir, cfg.LocalURL())
		if err != nil || sel.Phase != "active" || sel.Running() {
			return errors.New(i18n.T("cli.err.maintenance"))
		}
		st, err := core.ReadState(filepath.Join(sel.Dir, "state.json"))
		if err != nil || !sel.Matches(st) {
			return errors.New(i18n.T("cli.err.state"))
		}
		r, err := core.ReviewRecovery(sel.Dir)
		if err != nil {
			return errors.New(i18n.T("cli.err.control"))
		}
		fmt.Fprintln(cmd.OutOrStdout(), r.ID, i18n.T("sub."+r.Outcome))
		if err = confirmReplica(cmd, sel, "cli.maintenance.intent"); err != nil {
			return err
		}
		return sel.RunStopped(cmd.Context(), false, func() error {
			now, e := core.ReviewRecovery(sel.Dir)
			if e != nil || now.Stamp != r.Stamp || now.Finish() != nil || core.Inspect(sel.Dir).Code() != 0 {
				return errors.New(i18n.T("cli.err.control"))
			}
			return printMaintenance(cmd, sel.Dir)
		})
	}}
}

func newResetSubmissionsCmd() *cobra.Command {
	var resume bool
	command := &cobra.Command{Use: "reset-submissions", Short: "retire a damaged submission generation under active maintenance", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		fail := func() error { return errors.New(i18n.T("cli.maintenance.resetBlocked")) }
		if cmd.Flags().Changed("resume") && !resume {
			return fail()
		}
		release, err := holdCurrent()
		if err != nil {
			return err
		}
		defer release()
		program, e := update.RunningPath()
		if e != nil {
			return fail()
		}
		exe, e := persist.Identity(program)
		if e != nil {
			return fail()
		}
		cfg := resolveConfig()
		sel, e := proc.Select(cmd.Context(), cfg.StateDir, cfg.LocalURL())
		if e != nil || sel.Phase != "active" || sel.Running() {
			return errors.New(i18n.T("cli.err.maintenance"))
		}
		st, e := core.ReadState(filepath.Join(sel.Dir, "state.json"))
		if e != nil || !sel.BoundTo(st) {
			return fail()
		}
		review, e := core.ReviewReset(sel.Dir, sel.MaintenanceID, resume)
		if e != nil {
			return fail()
		}
		out := cmd.OutOrStdout()
		fmt.Fprintln(out, i18n.T("sub.gap", review.Prior.Gap.Generation, review.Prior.Gap.After))
		displayHistory(cmd, opstore.History{}, review.Prior.History)
		if !resume {
			if err := confirmReplica(cmd, sel, "cli.maintenance.reset"); err != nil {
				return err
			}
		}
		return sel.RunStopped(cmd.Context(), false, func() error {
			validate := func() error {
				if _, e := update.RunningPath(); e != nil {
					return fail()
				}
				if now, e := persist.Identity(program); e != nil || now != exe {
					return fail()
				}
				return sel.CheckMaintenance()
			}
			if review.RunChecked(sel.Dir, sel.MaintenanceID, validate) != nil {
				return fail()
			}
			fmt.Fprintln(out, i18n.T("cli.maintenance.resetDone"))
			return printMaintenance(cmd, sel.Dir)
		})
	}}
	command.Flags().BoolVar(&resume, "resume", false, "resume only the previously authorized generation change")
	f := command.Flags().Lookup("resume")
	f.Value = &singleBool{selectionValue: f.Value}
	return command
}
