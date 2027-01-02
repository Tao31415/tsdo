package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/spf13/cobra"

	"tsdo/internal/control"
	"tsdo/internal/core"
	"tsdo/internal/i18n"
	"tsdo/internal/opstore"
	"tsdo/internal/persist"
	"tsdo/internal/proc"
	"tsdo/internal/update"
)

func displayHistory(cmd *cobra.Command, before, after opstore.History) {
	names := make([]string, 0, len(after.Sources))
	for k := range after.Sources {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, node := range names {
		a, b := before.Sources[node], after.Sources[node]
		fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.upgrade.source", node, a.Seq, b.Seq, b.Seq-a.Seq, b.Duplicates-a.Duplicates))
	}
}

func printConversionPhase(cmd *cobra.Command, phase string) {
	if phase != "" {
		fmt.Fprintln(cmd.OutOrStdout(), i18n.T("cli.upgrade.phase", phase))
	}
}

func newUpgradeCmd() *cobra.Command {
	var resume bool
	cmd := &cobra.Command{Use: "upgrade-format", Short: "authorize one legacy replica format upgrade or resume it", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("resume") && !resume {
				return errors.New(i18n.T("cli.err.conversion"))
			}
			return upgradeReplica(cmd, resume, false)
		}}
	cmd.Flags().BoolVar(&resume, "resume", false, "resume only the original prepared conversion")
	f := cmd.Flags().Lookup("resume")
	f.Value = &singleBool{selectionValue: f.Value}
	return cmd
}

type singleBool struct {
	selectionValue
	seen bool
}

func (b *singleBool) Set(value string) error {
	if b.seen {
		return errors.New("duplicate option")
	}
	b.seen = true
	return b.selectionValue.Set(value)
}

func upgradeReplica(cmd *cobra.Command, resume, accept bool) error {
	cfg := resolveConfig()
	out := cmd.OutOrStdout()
	ctx := cmd.Context()
	release, err := holdCurrent()
	if err != nil {
		return err
	}
	defer release()
	path, err := update.RunningPath()
	if err != nil {
		return err
	}
	exe, err := persist.Identity(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(path + ".install"); os.IsNotExist(err) {
		fmt.Fprintln(out, i18n.T("cli.upgrade.manual"))
	}
	sel, err := proc.Select(ctx, cfg.StateDir, cfg.LocalURL())
	if err != nil {
		return err
	}
	dir := sel.Dir
	st, err := core.ReadState(filepath.Join(dir, "state.json"))
	if err != nil || !sel.Matches(st) {
		return errors.New(i18n.T("cli.err.state"))
	}
	if sel.Phase != "" && (sel.Phase != "active" || sel.Running()) || accept && sel.Phase != "active" {
		return errors.New(i18n.T("cli.err.maintenance"))
	}
	fail := func() error {
		if phase, e := core.FormatStatus(dir); e == nil {
			printConversionPhase(cmd, phase)
		}
		return errors.New(i18n.T("cli.err.conversion"))
	}
	var action func() error
	var review func() bool
	if accept {
		a, e := core.ReviewAdjustment(dir)
		if e != nil {
			return fail()
		}
		displayHistory(cmd, a.Previous.History, a.Current)
		printConversionPhase(cmd, a.Previous.Phase)
		fmt.Fprintln(out, i18n.T("cli.upgrade.cut", a.Previous.Node, a.Previous.Boundary(), a.Current.Sources[a.Previous.Node].Seq))
		if err = confirmReplica(cmd, sel, "cli.upgrade.accept"); err != nil {
			return err
		}
		review = func() bool {
			now, e := core.ReviewAdjustment(dir)
			return e == nil && control.Fingerprint(now) == control.Fingerprint(a)
		}
		action = func() error { return a.Accept(dir, sel.MaintenanceID) }
	} else {
		r, e := core.ReviewFormat(dir, resume)
		if e != nil {
			return fail()
		}
		printConversionPhase(cmd, r.Phase)
		if r.Phase == "active" {
			return nil
		}
		displayHistory(cmd, opstore.History{}, r.History)
		fmt.Fprintln(out, i18n.T("cli.upgrade.format", r.Node, r.Created, r.Boundary()))
		if !resume {
			if err = confirmReplica(cmd, sel, "cli.upgrade.confirm"); err != nil {
				return err
			}
		}
		review = func() bool {
			now, e := core.ReviewFormat(dir, resume)
			return e == nil && control.Fingerprint(now) == control.Fingerprint(r)
		}
		action = func() error { return r.Run(dir) }
	}
	valid := func() bool {
		now, e := persist.Identity(path)
		_, check := update.RunningPath()
		return e == nil && check == nil && now == exe && review()
	}
	if !valid() {
		return fail()
	}
	err = sel.RunStopped(ctx, !accept, func() error {
		if !valid() {
			return core.ErrConversion
		}
		return action()
	})
	if err != nil {
		return fail()
	}
	if accept {
		fmt.Fprintln(out, i18n.T("cli.upgrade.accepted"))
	} else {
		fmt.Fprintln(out, i18n.T("cli.upgrade.done"))
	}
	return printMaintenance(cmd, dir)
}
