package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"tsdo/internal/buildinfo"
	"tsdo/internal/netx"
	"tsdo/internal/update"
)

func newUpdateCmd() *cobra.Command {
	var check, force bool
	var tag string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "check for and install a newer tsdo release",
		Long: "Downloads the matching binary from GitHub releases and verifies it with\n" +
			"checksums.txt when available. Override the repository with TSDO_UPDATE_REPO.",
		RunE: func(cmd *cobra.Command, args []string) error {
			repo := os.Getenv("TSDO_UPDATE_REPO")
			if repo == "" {
				repo = buildinfo.Repo
			}
			cfg := resolveConfig()
			res, err := update.Run(cmd.Context(), update.Options{
				Repo:      repo,
				Current:   buildinfo.Version,
				Variant:   netx.Variant,
				Tag:       tag,
				Force:     force,
				CheckOnly: check,
				BeforeSwap: func() error {
					return stopServer(cfg, false, 5*time.Second)
				},
				Logf: func(format string, args ...any) {
					fmt.Fprintf(os.Stderr, format+"\n", args...)
				},
			})
			if err != nil {
				return err
			}
			if check {
				fmt.Printf("latest:   %s\n", res.Tag)
				fmt.Printf("asset:    %s\n", res.Asset)
				if res.Available {
					fmt.Println("update available")
				} else {
					fmt.Printf("tsdo %s is up to date\n", buildinfo.Version)
				}
				return nil
			}
			if !res.Installed {
				fmt.Printf("tsdo %s is up to date (latest %s)\n", buildinfo.Version, res.Tag)
				return nil
			}
			fmt.Printf("updated to %s; the new version starts on your next command\n", res.Tag)
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only check for a newer release")
	cmd.Flags().BoolVar(&force, "force", false, "install even if the current version is newer")
	cmd.Flags().StringVar(&tag, "version", "", "install a specific release tag (e.g. v1.2.3)")
	return cmd
}
