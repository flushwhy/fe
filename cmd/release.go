package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/flushwhy/fe/internal/archivepkg"
	"github.com/flushwhy/fe/internal/build"
	"github.com/flushwhy/fe/internal/butler"
	"github.com/flushwhy/fe/internal/changelog"
	"github.com/flushwhy/fe/internal/config"
	"github.com/flushwhy/fe/internal/godot"
	"github.com/flushwhy/fe/internal/gumroad"
	"github.com/flushwhy/fe/internal/pack"
	"github.com/flushwhy/fe/internal/ui"
	"github.com/flushwhy/fe/internal/updaterepo"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var releaseCmd = &cobra.Command{
	Use:   "release",
	Short: "Build, package, and publish a project release.",
	Long: `Runs the release pipeline in order:
  1. fe build   — compile all configured platform targets
  2. fe pack    — optionally pack sprites into a spritesheet
  3. changelog  — optionally write Git-based release notes
  4. package    — optionally archive build artifacts as ZIP or tar.gz
  5. fe bmp     — push builds to itch.io via butler

Sprite packing is skipped with a warning when the configured sprite input is missing.
Use --changelog-output and --package-format to enable the optional stages.
Skip individual steps with --skip-build, --skip-pack, and --skip-bmp.
Use --gumroad to upload a stable version to its explicitly configured Gumroad product.
Use --update-repo to sign the artifacts into a TUF update repository for verified
self-updating applications (see docs/signed-update-repos.md).

CI example:
  export ITCHIO_USERNAME=myuser ITCHIO_GAME=mygame
  fe release --userversion v1.2.3 --package-format zip`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Read output-mode flags before loading configuration so even failures
		// during setup can be reported using the requested JSON format.
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		jsonOutput, _ := cmd.Flags().GetBool("json")
		writeJSONError := func(err error) error {
			if !dryRun || !jsonOutput {
				return err
			}
			envelope := map[string]any{
				"error": err.Error(),
				"sanity": []releaseSanityCheck{{
					Name:    "release",
					OK:      false,
					Message: err.Error(),
				}},
				"dry_run": true,
			}
			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")
			if encodeErr := encoder.Encode(envelope); encodeErr != nil {
				return fmt.Errorf("encode release JSON error response: %w (original error: %v)", encodeErr, err)
			}
			return err
		}

		cfg, err := loadProjectConfig()
		if err != nil {
			return writeJSONError(err)
		}

		skipBuild, _ := cmd.Flags().GetBool("skip-build")
		skipPack, _ := cmd.Flags().GetBool("skip-pack")
		skipBmp, _ := cmd.Flags().GetBool("skip-bmp")
		gumroadRequested, _ := cmd.Flags().GetBool("gumroad")
		updateRepoRequested, _ := cmd.Flags().GetBool("update-repo")
		channelSuffix, _ := cmd.Flags().GetString("channel-suffix")
		allowDirty, _ := cmd.Flags().GetBool("allow-dirty")
		allowUnpushed, _ := cmd.Flags().GetBool("allow-unpushed")
		gitState, gitErr := inspectReleaseGit()
		if gitErr != nil {
			return writeJSONError(gitErr)
		}
		changelogOutput, _ := cmd.Flags().GetString("changelog-output")
		packageFormat, _ := cmd.Flags().GetString("package-format")
		packageOutput, _ := cmd.Flags().GetString("package-output")
		if packageFormat != "" && packageFormat != "zip" && packageFormat != "tar.gz" {
			return writeJSONError(fmt.Errorf("unsupported package format %q (use zip or tar.gz)", packageFormat))
		}
		if packageFormat != "" {
			packageOutput, err = releasePackagePath(packageOutput, packageFormat, cfg.Release.Version)
			if err != nil {
				return writeJSONError(err)
			}
		}
		if jsonOutput && !dryRun {
			return fmt.Errorf("--json currently describes a non-executing release plan; combine it with --dry-run")
		}
		if dryRun {
			sanity, sanityErr := checkReleaseSanity(cfg)
			if !jsonOutput {
				for _, item := range sanity {
					status := "PASS"
					if !item.OK {
						status = "FAIL"
					}
					fmt.Fprintf(cmd.OutOrStdout(), "Release sanity %-5s %s: %s\n", status, item.Name, item.Message)
				}
			}
			if sanityErr != nil {
				sanity = append(sanity, releaseSanityCheck{Name: "release sanity", OK: false, Message: sanityErr.Error()})
				if !jsonOutput {
					return sanityErr
				}
			}
			gitPreflightErr := validateReleaseGit(gitState, allowDirty, allowUnpushed)
			if gitPreflightErr != nil {
				sanity = append(sanity, releaseSanityCheck{Name: "git preflight", OK: false, Message: gitPreflightErr.Error()})
			}
			for _, item := range sanity {
				if !item.OK {
					if jsonOutput {
						break
					}
					return fmt.Errorf("release sanity check failed: %s", item.Name)
				}
			}
			if jsonOutput {
				steps := []string{}
				if !skipBuild {
					steps = append(steps, "build")
				}
				if !skipPack {
					steps = append(steps, "pack")
				}
				if !skipBmp {
					steps = append(steps, "publish")
				}
				if changelogOutput != "" {
					steps = append(steps, "changelog")
				}
				if packageFormat != "" {
					steps = append(steps, "package")
				}
				if gumroadRequested {
					steps = append(steps, "gumroad")
				}
				if updateRepoRequested {
					steps = append(steps, "update-repository")
				}
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				if err := encoder.Encode(map[string]any{"version": cfg.Release.Version, "steps": steps, "git": gitState, "sanity": sanity, "dry_run": true}); err != nil {
					return err
				}
				for _, item := range sanity {
					if !item.OK {
						return fmt.Errorf("release sanity check failed: %s", item.Name)
					}
				}
				return nil
			}
			if hookErr := build.RunHooks(cfg.Hooks.PreRelease, true, nil); hookErr != nil {
				return hookErr
			}
			if !skipBuild {
				if hookErr := build.RunHooks(cfg.Hooks.PreBuild, true, nil); hookErr != nil {
					return hookErr
				}
				if hookErr := build.RunHooks(cfg.Hooks.PostBuild, true, nil); hookErr != nil {
					return hookErr
				}
			}
			printReleaseGitState(gitState)
			if hookErr := build.RunHooks(cfg.Hooks.PostRelease, true, nil); hookErr != nil {
				return hookErr
			}
			planErr := printReleasePlan(cfg, skipBuild, skipPack, skipBmp, gumroadRequested, updateRepoRequested, channelSuffix, changelogOutput, packageFormat, packageOutput)
			if gitErr := validateReleaseGit(gitState, allowDirty, allowUnpushed); gitErr != nil {
				fmt.Printf("Git preflight: %v\n", gitErr)
				return gitErr
			}
			return planErr
		}
		if err := validateReleaseGit(gitState, allowDirty, allowUnpushed); err != nil {
			return err
		}
		if updateRepoRequested {
			if cfg.Updates.Product == "" {
				return fmt.Errorf("update repository publishing requires updates.product in .fe.yaml")
			}
			if cfg.Release.Version == "" {
				return fmt.Errorf("update repository publishing requires --userversion")
			}
		}
		if gumroadRequested {
			if cfg.Release.Version == "" {
				return fmt.Errorf("Gumroad stable release requires --userversion")
			}
			if strings.TrimSpace(cfg.Gumroad.Stable[cfg.Release.Version]) == "" {
				return fmt.Errorf("no Gumroad stable product configured for version %q (set gumroad.stable.%s in .fe.yaml)", cfg.Release.Version, cfg.Release.Version)
			}
			if _, err := exec.LookPath("gumroad"); err != nil {
				return fmt.Errorf("Gumroad CLI not found; install it and authenticate with gumroad auth login")
			}
		}
		if gitState.IsRepo {
			fmt.Printf("Release commit: %s (%s)\n", gitState.Commit, gitState.Branch)
		}
		if project, projectErr := findGodotProject("."); projectErr == nil {
			restorePath, err := activateProjectGodotPath(project)
			if err != nil {
				return err
			}
			defer restorePath()
		}
		if err := runConfiguredPreflight(cfg, "release"); err != nil {
			return err
		}
		if err := build.RunHooks(cfg.Hooks.PreRelease, dryRun, nil); err != nil {
			return err
		}

		ui.Title("Release Pipeline")
		start := time.Now()
		totalSteps := 3
		if gumroadRequested {
			totalSteps++
		}
		if updateRepoRequested {
			totalSteps++
		}
		if changelogOutput != "" {
			totalSteps++
		}
		if packageFormat != "" {
			totalSteps++
		}
		stepNumber := 1

		// ── Step 1: Build/export ───────────────────────────────────────────
		ui.Step(stepNumber, totalSteps, "Build / export")
		stepNumber++
		if !skipBuild {
			if err := build.RunHooks(cfg.Hooks.PreBuild, false, nil); err != nil {
				return err
			}
			if _, statErr := os.Stat("project.godot"); statErr == nil {
				if err := godot.Export(".", cfg.Godot.Executable, cfg.Godot.OutputDir, "", exec.Command); err != nil {
					return &ui.CommandError{
						Message: "Godot export failed during the release",
						Cause:   err,
						Hint:    "check export_presets.cfg, install the required export templates, and run fe godot doctor",
					}
				}
			} else if len(cfg.Build.Targets) == 0 {
				ui.Warn("No build targets defined — skipping build step")
			} else {
				steps := make([]ui.StepTask, len(cfg.Build.Targets))
				for i, t := range cfg.Build.Targets {
					t := t
					steps[i] = ui.StepTask{
						Label: fmt.Sprintf("Building %s", t.Platform),
						Run:   func() error { return build.RunTarget(t, build.DefaultRunner) },
					}
				}
				if err := ui.RunSteps(steps); err != nil {
					return &ui.CommandError{
						Message: "release build step failed",
						Cause:   err,
						Hint:    "review the failed target and compiler output above; run fe doctor to check the toolchain",
					}
				}
			}
			if err := build.RunHooks(cfg.Hooks.PostBuild, false, nil); err != nil {
				return err
			}
		} else {
			ui.Dim("skipped")
		}

		// A missing build directory is often caused by an empty build.targets
		// configuration. Catch it before packing assets or attempting an upload.
		// When all destinations are skipped, no upload directory is required.
		if !skipBmp || gumroadRequested || updateRepoRequested {
			if err := validateReleaseBuildDir(cfg.Build.OutputDir); err != nil {
				return err
			}
		}

		// ── Step 2: Pack ──────────────────────────────────────────────────
		fmt.Println()
		ui.Step(stepNumber, totalSteps, "Pack sprites")
		stepNumber++
		if skipPack {
			ui.Dim("skipped")
		} else if !releaseSpriteInputsAvailable(cfg.Pack) {
			ui.Warn("No configured sprite input directory found — skipping sprite packing (software-only release). Add sprites or configure pack.input / pack.sheets in .fe.yaml if you want a spritesheet.")
		} else {
			err := ui.RunSpinner(fmt.Sprintf("Packing %s → %s", cfg.Pack.Input, cfg.Pack.Output), func() error {
				return pack.Run(cfg.Pack)
			})
			if err != nil {
				return &ui.CommandError{
					Message: "sprite packing failed; Fe stopped before publishing the release",
					Cause:   err,
					Hint:    "check pack.input and pack.sheets in .fe.yaml and verify the sprite files are readable",
				}
			}
		}

		if !skipBmp || packageFormat != "" || gumroadRequested || updateRepoRequested {
			commit := gitState.Commit
			if commit == "" {
				commit = strings.TrimSpace(os.Getenv("GITHUB_SHA"))
			}
			manifestPath, manifestPathErr := releaseManifestPath(cfg.Build.OutputDir)
			if manifestPathErr != nil {
				return writeJSONError(manifestPathErr)
			}
			if err := writeArtifactManifest(cfg.Build.OutputDir, manifestPath, cfg.Release.Version, commit); err != nil {
				return fmt.Errorf("create artifact manifest: %w", err)
			}
		}
		if gumroadRequested {
			if err := gumroad.CheckProduct(cfg.Release.Version, cfg.Build.OutputDir, cfg.Gumroad.Stable, exec.Command); err != nil {
				return &ui.CommandError{
					Message: "Gumroad release preflight failed",
					Cause:   err,
					Hint:    "verify the stable product mapping and Gumroad authentication; no Gumroad upload has been started",
				}
			}
		}

		if changelogOutput != "" {
			fmt.Println()
			ui.Step(stepNumber, totalSteps, "Generate changelog")
			stepNumber++
			if err := writeReleaseChangelog(changelogOutput); err != nil {
				return err
			}
			ui.OK("Wrote changelog to %s", changelogOutput)
		}

		if packageFormat != "" {
			fmt.Println()
			ui.Step(stepNumber, totalSteps, "Package build artifacts")
			stepNumber++
			if err := os.MkdirAll(filepath.Dir(packageOutput), 0755); err != nil {
				return fmt.Errorf("create package output directory: %w", err)
			}
			if err := archivepkg.Create(cfg.Build.OutputDir, packageOutput, packageFormat); err != nil {
				return &ui.CommandError{
					Message: "could not package release artifacts",
					Cause:   err,
					Hint:    "check the build output directory and package destination; publishing has not started",
				}
			}
			ui.OK("Created %s", packageOutput)
		}

		if updateRepoRequested {
			fmt.Println()
			ui.Step(stepNumber, totalSteps, "Sign update repository")
			stepNumber++
			repoCfg := updaterepo.Config{
				Product:      cfg.Updates.Product,
				Channel:      cfg.Updates.Channel,
				Version:      cfg.Release.Version,
				KeysDir:      cfg.Updates.Keys,
				ArtifactsDir: cfg.Build.OutputDir,
				OutputDir:    cfg.Updates.Output,
			}
			var result updaterepo.Result
			err := ui.RunSpinner(
				fmt.Sprintf("Signing build artifacts into %s", cfg.Updates.Output),
				func() error {
					var publishErr error
					result, publishErr = updaterepo.Publish(repoCfg, false)
					return publishErr
				},
			)
			if err != nil {
				return &ui.CommandError{
					Message: "could not sign the update repository",
					Cause:   err,
					Hint:    "run fe repo init once to create signing keys, then check updates.product in .fe.yaml; publishing to itch.io has not started",
				}
			}
			ui.OK("Signed %d targets into %s (targets v%d, snapshot v%d, timestamp v%d)",
				result.Targets, cfg.Updates.Output, result.Versions["targets"], result.Versions["snapshot"], result.Versions["timestamp"])
			if result.RootExpiring != "" {
				ui.Warn("%s", result.RootExpiring)
			}
		}

		// ── Final step: Push ──────────────────────────────────────────────
		fmt.Println()
		ui.Step(stepNumber, totalSteps, "Push to itch.io")
		if !skipBmp {
			if errs := cfg.Validate("bmp"); len(errs) > 0 {
				return &ui.CommandError{
					Message: "release publishing configuration is invalid",
					Details: errs,
					Hint:    "correct the itch.io and Butler settings in .fe.yaml, then run fe validate",
				}
			}
			logger := log.New(os.Stdout, "", 0)
			err := ui.RunSpinner(
				fmt.Sprintf("Pushing to %s/%s", cfg.Itchio.Username, cfg.Itchio.Game),
				func() error {
					return butler.Push(
						cfg.Itchio.Username,
						cfg.Itchio.Game,
						cfg.Build.OutputDir,
						cfg.Release.Version,
						exec.Command,
						logger,
						channelSuffix,
					)
				},
			)
			if err != nil {
				return &ui.CommandError{
					Message: "itch.io upload failed",
					Cause:   err,
					Hint:    "check Butler authentication, the itch.io username/game/channel settings, and the upload output above",
				}
			}
		} else {
			ui.Dim("skipped")
		}

		if gumroadRequested {
			fmt.Println()
			ui.Step(stepNumber+1, totalSteps, "Publish stable release to Gumroad")
			if err := ui.RunSpinner("Uploading stable release to Gumroad", func() error {
				return gumroad.Publish(cfg.Release.Version, cfg.Build.OutputDir, cfg.Gumroad.Stable, exec.Command)
			}); err != nil {
				return &ui.CommandError{
					Message: "Gumroad upload failed",
					Cause:   err,
					Hint:    "check Gumroad authentication, the configured stable product, and the upload output above",
				}
			}
		}

		fmt.Println()
		if err := build.RunHooks(cfg.Hooks.PostRelease, false, nil); err != nil {
			return err
		}
		ui.OK("Release complete")
		ui.Elapsed(start)
		return nil
	},
}

func releasePackagePath(output, format, version string) (string, error) {
	if output != "" {
		return output, nil
	}
	if version == "" {
		version = "dev"
	}
	directory, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join("dist", filepath.Base(directory)+"-"+version+archivepkg.FormatExtension(format)), nil
}

func writeReleaseChangelog(output string) error {
	from := ""
	if tag, err := exec.Command("git", "describe", "--tags", "--abbrev=0").Output(); err == nil {
		from = strings.TrimSpace(string(tag))
	}
	content, err := changelog.Generate(".", from, "HEAD")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return fmt.Errorf("create changelog directory: %w", err)
	}
	if err := os.WriteFile(output, []byte(content), 0644); err != nil {
		return fmt.Errorf("write changelog %q: %w", output, err)
	}
	return nil
}

// validateReleaseBuildDir prevents a release from reaching the itch.io push
// step when no build output was produced or supplied.
func validateReleaseBuildDir(directory string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("release cannot upload: build output directory %q is unavailable (%w); configure build.targets in .fe.yaml or provide prebuilt platform folders and set build.output_dir to their parent", directory, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return nil
		}
	}
	return fmt.Errorf("release cannot push to itch.io: build output directory %q contains no platform folders; configure build.targets in .fe.yaml or provide prebuilt platform folders", directory)
}

// releaseSpriteInputsAvailable reports whether any configured sprite input
// directory exists. Sprite assets are optional for software-only releases.
func releaseSpriteInputsAvailable(cfg config.PackConfig) bool {
	if len(cfg.Sheets) == 0 {
		input := cfg.Input
		if input == "" {
			input = "assets/sprites"
		}
		info, err := os.Stat(input)
		return err == nil && info.IsDir()
	}

	root := cfg.Input
	if root == "" {
		root = "assets/sprites"
	}
	for name, sheet := range cfg.Sheets {
		input := sheet.Input
		if input == "" {
			input = filepath.Join(root, name)
		}
		info, err := os.Stat(input)
		if err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

func printReleasePlan(cfg *config.Config, skipBuild, skipPack, skipBmp, gumroadRequested, updateRepoRequested bool, channelSuffix, changelogOutput, packageFormat, packageOutput string) error {
	fmt.Println("Release dry run — no builds, exports, packing, changelog generation, packaging, or uploads will be performed.")
	fmt.Println()
	problems := 0
	if skipBuild {
		fmt.Println("1. Build/export: skipped by --skip-build")
	} else if _, err := os.Stat("project.godot"); err == nil {
		presets, err := godot.ReadPresets(filepath.Join(".", "export_presets.cfg"))
		if err != nil {
			fmt.Printf("1. Build/export: cannot inspect Godot presets: %v\n", err)
			problems++
		} else {
			fmt.Printf("1. Build/export: %d Godot preset(s) from export_presets.cfg\n", len(presets))
			for _, preset := range presets {
				projectDir, _ := filepath.Abs(".")
				output, err := godot.ExpectedOutputPath(projectDir, cfg.Godot.OutputDir, preset)
				if err != nil {
					fmt.Printf("   - %s (%s): unsupported platform\n", preset.Name, preset.Platform)
					problems++
					continue
				}
				fmt.Printf("   - %s -> %s\n", preset.Name, output)
			}
		}
	} else if len(cfg.Build.Targets) == 0 {
		fmt.Println("1. Build: no targets configured (will be skipped)")
	} else {
		fmt.Printf("1. Build: %d configured target(s)\n", len(cfg.Build.Targets))
		for _, target := range cfg.Build.Targets {
			if target.Cmd == "" {
				fmt.Printf("   - %s: missing command\n", target.Platform)
				problems++
			} else {
				fmt.Printf("   - %s: %s\n", target.Platform, target.Cmd)
			}
		}
	}

	if skipPack {
		fmt.Println("2. Sprite packing: skipped by --skip-pack")
	} else if releaseSpriteInputsAvailable(cfg.Pack) {
		fmt.Printf("2. Sprite packing: %s -> %s\n", cfg.Pack.Input, cfg.Pack.Output)
	} else {
		fmt.Println("2. Sprite packing: skipped (no configured sprite input directory)")
	}

	if changelogOutput != "" {
		fmt.Printf("Changelog: %s\n", changelogOutput)
	}
	if packageFormat != "" {
		fmt.Printf("Package: %s -> %s\n", packageFormat, packageOutput)
	}

	if !skipBmp || packageFormat != "" || gumroadRequested {
		fmt.Printf("Artifact manifest: %s\n", filepath.Join(cfg.Build.OutputDir, "artifact-manifest.json"))
	}
	if skipBmp {
		fmt.Println("itch.io upload: skipped by --skip-bmp")
	} else {
		fmt.Printf("itch.io upload: %s/%s from %s\n", cfg.Itchio.Username, cfg.Itchio.Game, cfg.Build.OutputDir)
		if cfg.Itchio.Username == "" {
			fmt.Println("   - missing ITCHIO_USERNAME / itchio.username")
			problems++
		}
		if cfg.Itchio.Game == "" {
			fmt.Println("   - missing ITCHIO_GAME / itchio.game")
			problems++
		}
		if cfg.Release.Version == "" {
			fmt.Println("   - version not set; Butler will use its default version behavior")
		} else {
			fmt.Printf("   - version: %s\n", cfg.Release.Version)
		}
		if channelSuffix != "" {
			fmt.Printf("   - channel suffix: %s\n", channelSuffix)
		}
		if _, err := os.Stat(cfg.Build.OutputDir); err != nil {
			fmt.Printf("   - build directory not currently available: %s\n", cfg.Build.OutputDir)
		}
	}
	if updateRepoRequested {
		fmt.Printf("Update repository: product %s, channel %s -> %s\n", cfg.Updates.Product, cfg.Updates.Channel, cfg.Updates.Output)
		if cfg.Updates.Product == "" {
			fmt.Println("   - missing updates.product (set it in .fe.yaml)")
			problems++
		}
		if cfg.Release.Version == "" {
			fmt.Println("   - missing release version (set --userversion)")
			problems++
		}
		if _, err := os.Stat(cfg.Updates.Keys); err != nil {
			fmt.Printf("   - signing keys not found; run fe repo init first (%s)\n", cfg.Updates.Keys)
			problems++
		}
	}
	if gumroadRequested {
		productID := cfg.Gumroad.Stable[cfg.Release.Version]
		if cfg.Release.Version == "" {
			fmt.Println("Gumroad stable upload: missing release version (set --userversion)")
			problems++
		} else if productID == "" {
			fmt.Printf("Gumroad stable upload: no product configured for version %s (set gumroad.stable.%s)\n", cfg.Release.Version, cfg.Release.Version)
			problems++
		} else {
			fmt.Printf("Gumroad stable upload: product %s for version %s\n", productID, cfg.Release.Version)
			fmt.Println("   - files will be read from the artifact manifest after build/package steps")
		}
	}
	if problems > 0 {
		return fmt.Errorf("dry run found %d issue(s) to review", problems)
	}
	return nil
}

func init() {
	rootCmd.AddCommand(releaseCmd)
	releaseCmd.Flags().Bool("dry-run", false, "show the release plan without running commands or publishing")
	releaseCmd.Flags().Bool("json", false, "emit a machine-readable release plan (requires --dry-run)")
	releaseCmd.Flags().Bool("allow-dirty", false, "allow a release from a dirty Git working tree")
	releaseCmd.Flags().Bool("allow-unpushed", false, "allow a release when the commit is not verified on a remote")
	releaseCmd.Flags().Bool("skip-build", false, "skip the build step")
	releaseCmd.Flags().Bool("skip-pack", false, "skip the sprite pack step")
	releaseCmd.Flags().Bool("skip-bmp", false, "skip the itch.io push step")
	releaseCmd.Flags().Bool("gumroad", false, "also upload this stable version to its configured Gumroad product")
	releaseCmd.Flags().Bool("update-repo", false, "also sign the build artifacts into a TUF update repository")
	releaseCmd.Flags().String("changelog-output", "", "write Git-based release notes to this Markdown file")
	releaseCmd.Flags().String("package-format", "", "also package build artifacts as zip or tar.gz")
	releaseCmd.Flags().String("package-output", "", "package output path (defaults to dist/<project>-<version>.<format>)")
	releaseCmd.Flags().String("userversion", "", "version string for itch.io channel")
	releaseCmd.Flags().String("channel-suffix", "", "append a suffix to itch.io platform channels (for example rolling)")
	viper.BindPFlag("release.version", releaseCmd.Flags().Lookup("userversion"))
}

// releaseManifestPath resolves the fixed manifest name beneath the configured
// output directory. Cleaning and checking containment keeps configuration paths
// from escaping the selected artifact root.
func releaseManifestPath(outputDir string) (string, error) {
	if strings.TrimSpace(outputDir) == "" {
		outputDir = "."
	}
	root, err := filepath.Abs(filepath.Clean(outputDir))
	if err != nil {
		return "", fmt.Errorf("resolve release output directory %q: %w", outputDir, err)
	}
	manifest := filepath.Join(root, "artifact-manifest.json")
	rel, err := filepath.Rel(root, manifest)
	if err != nil || rel != "artifact-manifest.json" {
		return "", fmt.Errorf("artifact manifest path escapes release output directory %q", outputDir)
	}
	return manifest, nil
}

type releaseSanityCheck struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// checkReleaseSanity validates a generated artifact manifest without changing
// files or creating a tag. A missing manifest/tag is reported as not-yet-ready.
func checkReleaseSanity(cfg *config.Config) ([]releaseSanityCheck, error) {
	checks := make([]releaseSanityCheck, 0)
	version := strings.TrimSpace(cfg.Release.Version)
	if version == "" {
		checks = append(checks, releaseSanityCheck{Name: "release.version", OK: false, Message: "not configured; set release.version or pass --userversion"})
		return checks, fmt.Errorf("release sanity check requires release.version")
	}
	manifestPath, manifestPathErr := releaseManifestPath(cfg.Build.OutputDir)
	if manifestPathErr != nil {
		return checks, manifestPathErr
	}
	data, err := os.ReadFile(manifestPath)
	if errors.Is(err, os.ErrNotExist) {
		checks = append(checks, releaseSanityCheck{Name: "artifact manifest", OK: true, Message: "not generated yet; checksums will be verified when artifact-manifest.json exists"})
	} else if err != nil {
		return checks, fmt.Errorf("read artifact manifest %q: %w", manifestPath, err)
	} else {
		var manifest artifactManifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			return checks, fmt.Errorf("decode artifact manifest %q: %w", manifestPath, err)
		}
		if manifest.Version != "" && manifest.Version != version {
			checks = append(checks, releaseSanityCheck{Name: "artifact manifest version", OK: false, Message: fmt.Sprintf("manifest has version %q but release.version is %q", manifest.Version, version)})
		} else {
			checks = append(checks, releaseSanityCheck{Name: "artifact manifest version", OK: true, Message: version})
		}
		root := cfg.Build.OutputDir
		if root == "" {
			root = "."
		}
		rootAbs, rootErr := filepath.Abs(root)
		if rootErr != nil {
			return checks, fmt.Errorf("resolve artifact root %q: %w", root, rootErr)
		}
		rootAbs, rootErr = filepath.EvalSymlinks(rootAbs)
		if rootErr != nil {
			return checks, fmt.Errorf("resolve artifact root %q: %w", root, rootErr)
		}
		for _, artifact := range manifest.Artifacts {
			name := "checksum: " + artifact.Path
			if filepath.IsAbs(artifact.Path) {
				checks = append(checks, releaseSanityCheck{Name: name, OK: false, Message: "absolute artifact paths are not allowed"})
				continue
			}
			targetAbs, resolveErr := gumroad.ResolveArtifactPath(rootAbs, artifact.Path)
			if resolveErr != nil {
				checks = append(checks, releaseSanityCheck{Name: name, OK: false, Message: resolveErr.Error()})
				continue
			}
			info, statErr := os.Stat(targetAbs)
			if statErr != nil {
				checks = append(checks, releaseSanityCheck{Name: name, OK: false, Message: statErr.Error()})
				continue
			}
			if info.Size() == 0 {
				checks = append(checks, releaseSanityCheck{Name: name, OK: false, Message: "artifact is empty (zero bytes)"})
				continue
			}
			file, openErr := os.Open(targetAbs)
			if openErr != nil {
				checks = append(checks, releaseSanityCheck{Name: name, OK: false, Message: openErr.Error()})
				continue
			}
			hash := sha256.New()
			_, copyErr := io.Copy(hash, file)
			closeErr := file.Close()
			if copyErr == nil {
				copyErr = closeErr
			}
			if copyErr != nil {
				checks = append(checks, releaseSanityCheck{Name: name, OK: false, Message: copyErr.Error()})
				continue
			}
			actual := hex.EncodeToString(hash.Sum(nil))
			sizeOK := info.Size() == artifact.Size
			hashOK := strings.EqualFold(actual, artifact.SHA256)
			message := "SHA-256 and size verified"
			if !sizeOK {
				message = fmt.Sprintf("size mismatch (manifest %d bytes, actual %d bytes)", artifact.Size, info.Size())
			}
			if !hashOK {
				message = fmt.Sprintf("SHA-256 mismatch (manifest %s, actual %s)", artifact.SHA256, actual)
			}
			checks = append(checks, releaseSanityCheck{Name: name, OK: sizeOK && hashOK, Message: message})
		}
		manifestRel := filepath.ToSlash(manifestPath)
		if repoRoot, rootErr := exec.Command("git", "rev-parse", "--show-toplevel").Output(); rootErr == nil {
			manifestAbs, absErr := filepath.Abs(manifestPath)
			if absErr == nil {
				if rel, relErr := filepath.Rel(strings.TrimSpace(string(repoRoot)), manifestAbs); relErr == nil {
					manifestRel = filepath.ToSlash(rel)
				}
			}
		}
		if tagList, tagErr := exec.Command("git", "tag", "--sort=-version:refname").Output(); tagErr == nil {
			for _, tag := range strings.Fields(string(tagList)) {
				if !isPreviousReleaseTag(tag, version) {
					continue
				}
				commit, commitErr := exec.Command("git", "rev-parse", "--verify", "--end-of-options", tag+"^{commit}").Output()
				if commitErr != nil {
					continue
				}
				previousData, showErr := exec.Command("git", "show", strings.TrimSpace(string(commit))+":"+manifestRel).Output()
				if showErr != nil {
					continue
				}
				var previous artifactManifest
				if json.Unmarshal(previousData, &previous) != nil {
					continue
				}
				previousSizes := map[string]int64{}
				for _, item := range previous.Artifacts {
					previousSizes[item.Path] = item.Size
				}
				for _, item := range manifest.Artifacts {
					if oldSize, ok := previousSizes[item.Path]; ok {
						delta := item.Size - oldSize
						sign := "+"
						if delta < 0 {
							sign = ""
						}
						checks = append(checks, releaseSanityCheck{Name: "artifact size: " + item.Path, OK: true, Message: fmt.Sprintf("%s vs %s: %s%d bytes", tag, version, sign, delta)})
					}
				}
				break
			}
		}
	}
	tags, tagErr := exec.Command("git", "tag", "--list").Output()
	if tagErr != nil {
		checks = append(checks, releaseSanityCheck{Name: "git tag", OK: true, Message: "Git tags unavailable outside a repository"})
	} else {
		found := false
		for _, tag := range strings.Fields(string(tags)) {
			if tag == version || tag == "v"+version {
				found = true
				break
			}
		}
		message := "no matching tag yet; it can be created after the release is prepared"
		tagOK := true
		if found {
			message = "matching release tag exists"
			tagName := version
			if !containsString(strings.Fields(string(tags)), tagName) {
				tagName = "v" + version
			}
			tagCommit, tagCommitErr := exec.Command("git", "rev-parse", "--verify", "--end-of-options", tagName+"^{commit}").Output()
			headCommit, headCommitErr := exec.Command("git", "rev-parse", "HEAD").Output()
			if tagCommitErr == nil && headCommitErr == nil && strings.TrimSpace(string(tagCommit)) != strings.TrimSpace(string(headCommit)) {
				tagOK = false
				message = fmt.Sprintf("tag %s points to a different commit than HEAD; do not reuse a published version", tagName)
			}
		}
		checks = append(checks, releaseSanityCheck{Name: "git tag", OK: tagOK, Message: message})
	}
	return checks, nil
}

func parseReleaseVersion(value string) ([3]int, bool, bool) {
	var parts [3]int
	value = strings.TrimPrefix(strings.TrimSpace(value), "fe-v")
	value = strings.TrimPrefix(value, "v")
	value = strings.SplitN(value, "+", 2)[0]
	preRelease := strings.Contains(value, "-")
	value = strings.SplitN(value, "-", 2)[0]
	segments := strings.Split(value, ".")
	if len(segments) != 3 {
		return parts, preRelease, false
	}
	for i, segment := range segments {
		if segment == "" {
			return parts, preRelease, false
		}
		for _, r := range segment {
			if r < '0' || r > '9' {
				return parts, preRelease, false
			}
		}
		n, err := strconv.Atoi(segment)
		if err != nil {
			return parts, preRelease, false
		}
		parts[i] = n
	}
	return parts, preRelease, true
}

func isPreviousReleaseTag(tag, version string) bool {
	candidate, candidatePre, candidateOK := parseReleaseVersion(tag)
	current, _, currentOK := parseReleaseVersion(version)
	if !candidateOK || !currentOK || candidatePre {
		return false
	}
	for i := range candidate {
		if candidate[i] < current[i] {
			return true
		}
		if candidate[i] > current[i] {
			return false
		}
	}
	// Equal versions are the current release (or newer than its prerelease).
	return false
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
