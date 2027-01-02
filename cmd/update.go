package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"tsdo/internal/buildinfo"
	"tsdo/internal/i18n"
	"tsdo/internal/update"
)

func newUpdateCmd() *cobra.Command {
	var check, force, resume, adopt, refetch bool
	var originals []string
	var tags []string
	cmd := &cobra.Command{
		Use: "update", Args: cobra.NoArgs,
		Short: "check for and install a verified full release",
		Long:  "Check a stable release or select a complete vX.Y.Z-rc.N tag. Checks do not download or verify binaries.\n检查正式版或指定完整的候选标签。仅检查不会下载或校验程序。",
		RunE: func(cmd *cobra.Command, args []string) error {
			var original, tag string
			if len(originals) > 1 || len(originals) == 1 && (originals[0] == "" || !resume) {
				return errors.New(i18n.T("cli.update.selection"))
			}
			if len(originals) == 1 {
				original = originals[0]
			}
			if len(tags) > 1 || len(tags) == 1 && tags[0] == "" {
				return errors.New(i18n.T("cli.update.selection"))
			}
			if len(tags) == 1 {
				tag = tags[0]
			}
			source, set := os.LookupEnv("TSDO_UPDATE_REPO")
			if set && source == "" && !resume {
				return errors.New(i18n.T("cli.update.selection"))
			}
			cfg := resolveConfig()
			out := cmd.OutOrStdout()
			if !check && (!cmd.Flags().Changed("state-dir") || !cmd.Flags().Changed("local-port") || flagStateDir == "" || flagLocalPort < 1 || flagLocalPort > 65535) {
				return errors.New(i18n.T("cli.update.explicit"))
			}
			dir, err := filepath.Abs(cfg.StateDir)
			if err != nil {
				return err
			}
			input := bufio.NewReader(cmd.InOrStdin())
			ask := func(k string, args ...any) bool {
				fmt.Fprint(out, i18n.T("cli.update."+k, args...))
				line, _ := input.ReadString('\n')
				switch strings.ToLower(strings.TrimSpace(line)) {
				case "y", "yes", "是":
					return true
				}
				return false
			}
			res, err := update.Run(cmd.Context(), update.Options{
				Repo: buildinfo.Repo, Source: source, Current: buildinfo.Version, Tag: tag,
				Force: force, CheckOnly: check, StateDir: dir, Base: cfg.LocalURL(),
				Adopt: adopt, Resume: resume, Original: original, Refetch: refetch,
				ConfirmAdoption: func() bool { return ask("adopt") },
				ChangeSource:    func(old, next string) bool { return ask("confirmSource", old, next) },
				Logf:            func(format string, args ...any) { fmt.Fprintf(out, format+"\n", args...) },
			})
			if err != nil {
				return err
			}
			if check {
				fmt.Fprintln(out, i18n.T("cli.update.target", res.Tag, res.Asset))
				key := "same"
				switch {
				case !res.Known:
					key = "unknown"
				case res.Available:
					key = "available"
				case res.Direction < 0:
					key = "lower"
				}
				fmt.Fprintln(out, i18n.T("cli.update."+key))
				if !res.Managed {
					fmt.Fprintln(out, i18n.T("cli.update.manual"))
				} else {
					fmt.Fprintln(out, i18n.T("cli.update.managed"))
				}
				fmt.Fprintln(out, i18n.T("cli.update.unverified"))
				return nil
			}
			if res.CleanupOnly {
				fmt.Fprintln(out, i18n.T("cli.update.cleaned", res.Tag))
			} else {
				fmt.Fprintln(out, i18n.T("cli.update.updated", res.Tag))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&adopt, "manage", false, "convert a verified, stopped full installation to managed updates")
	cmd.Flags().BoolVar(&refetch, "refetch", false, "allow --resume to fetch a missing or damaged copy from its original source")
	cmd.Flags().BoolVar(&resume, "resume", false, "resume the saved transition offline with the same stopped replica")
	cmd.Flags().StringArrayVar(&originals, "original", nil, "matching original program for --resume when the private copy is missing")
	cmd.Flags().BoolVar(&check, "check", false, "inspect metadata only")
	cmd.Flags().BoolVar(&force, "force", false, "permit an explicitly pinned reinstall or same-generation downgrade")
	cmd.Flags().StringArrayVar(&tags, "version", nil, "latest, vX.Y.Z or vX.Y.Z-rc.N")
	return cmd
}

func newRegisterCmd() *cobra.Command {
	return &cobra.Command{Use: "register-install", Hidden: true, Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		dest, err := update.RunningPath()
		if err != nil {
			return err
		}
		return update.RegisterNew(dest, args[0], buildinfo.Descriptor, args[1])
	}}
}
