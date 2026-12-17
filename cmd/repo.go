package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/flushwhy/fe/internal/ui"
	"github.com/flushwhy/fe/internal/updaterepo"
	"github.com/spf13/cobra"
)

var repoCmd = &cobra.Command{
	Use:   "repo",
	Short: "Build a signed TUF update repository from build artifacts.",
	Long: `Publishes the files in <os>-<arch> build subdirectories as a signed TUF
update repository: a static directory of metadata and target files that any
HTTPS file host can serve and any TUF client can verify.

The repository lets deployed applications receive verified updates from any
static file host — no update service required. The publishing keys live in
the configured keys directory; keep the root key offline and back it up,
because losing it cannot be repaired in-band.

Examples:
  fe repo init
  fe repo publish --version 1.2.3
  fe repo publish --version 1.2.3 --dir builds --output update-repo --dry-run`,
}

var repoInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Create the signing keys for a new update repository.",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := loadProjectConfig()
		if err != nil {
			return err
		}
		keysDir, _ := cmd.Flags().GetString("keys")
		if keysDir == "" {
			keysDir = cfg.Updates.Keys
		}
		if err := updaterepo.Init(keysDir); err != nil {
			return err
		}
		ui.Title("Update Repository Keys")
		ui.OK("Created signing keys in %s", keysDir)
		for _, file := range []string{"root.pem", "targets.pem", "snapshot.pem", "timestamp.pem"} {
			ui.Dim("  %s", filepath.Join(keysDir, file))
		}
		ui.Warn("Back up the root key and keep it offline. Losing it cannot be repaired in-band; the product needs a separately provisioned recovery path.")
		return nil
	},
}

var repoPublishCmd = &cobra.Command{
	Use:   "publish",
	Short: "Sign build artifacts into the update repository.",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := loadProjectConfig()
		if err != nil {
			return err
		}
		version, _ := cmd.Flags().GetString("version")
		if version == "" {
			version = cfg.Butler.Userversion
		}
		directory, _ := cmd.Flags().GetString("dir")
		if directory == "" {
			directory = cfg.Butler.Directory
		}
		keysDir, _ := cmd.Flags().GetString("keys")
		if keysDir == "" {
			keysDir = cfg.Updates.Keys
		}
		outputDir, _ := cmd.Flags().GetString("output")
		if outputDir == "" {
			outputDir = cfg.Updates.Output
		}
		if cfg.Updates.Product == "" {
			return &ui.CommandError{
				Message: "updates.product is not configured",
				Hint:    "set updates.product in .fe.yaml to the product name update clients query for",
			}
		}
		if version == "" {
			return &ui.CommandError{
				Message: "no version given for the update repository",
				Hint:    "pass --version or set butler.userversion / FE_USERVERSION",
			}
		}
		if _, err := os.Stat(directory); err != nil {
			return fmt.Errorf("read artifacts directory: %w", err)
		}

		cfgUpdates := updaterepo.Config{
			Product:      cfg.Updates.Product,
			Channel:      cfg.Updates.Channel,
			Version:      version,
			KeysDir:      keysDir,
			ArtifactsDir: directory,
			OutputDir:    outputDir,
		}
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		result, err := updaterepo.Publish(cfgUpdates, dryRun)
		if err != nil {
			return err
		}

		ui.Title("Signed Update Repository")
		if dryRun {
			ui.Warn("Dry run complete — nothing was written")
			return nil
		}
		ui.OK("Signed %d targets into %s", result.Targets, outputDir)
		ui.Dim("Product: %s  Channel: %s  Version: %s", cfgUpdates.Product, cfgUpdates.Channel, version)
		for _, role := range []string{"root", "targets", "snapshot", "timestamp"} {
			ui.Dim("  %-9s version %d", role, result.Versions[role])
		}
		ui.Dim("Serve the directory over HTTPS: metadata_url points at metadata/, targets_url at targets/.")
		if result.RootExpiring != "" {
			ui.Warn("%s", result.RootExpiring)
		}
		return nil
	},
}

func init() {
	repoCmd.AddCommand(repoInitCmd, repoPublishCmd)
	rootCmd.AddCommand(repoCmd)
	repoInitCmd.Flags().String("keys", "", "signing key directory (defaults to updates.keys)")
	repoPublishCmd.Flags().String("version", "", "release version (defaults to butler.userversion)")
	repoPublishCmd.Flags().String("dir", "", "artifact directory with <os>-<arch> subdirectories (defaults to butler.directory)")
	repoPublishCmd.Flags().String("keys", "", "signing key directory (defaults to updates.keys)")
	repoPublishCmd.Flags().String("output", "", "repository output directory (defaults to updates.output)")
	repoPublishCmd.Flags().Bool("dry-run", false, "validate inputs and show the plan without writing")
}
