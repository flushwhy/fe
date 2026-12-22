package cmd

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/flushwhy/fe/internal/build"
	"github.com/flushwhy/fe/internal/config"
	"github.com/flushwhy/fe/internal/ui"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var buildCmd = &cobra.Command{
	Use:   "build",
	Short: "Build all configured targets or select one by name/platform.",
	Long: `Runs the build commands defined in .fe.yaml build.targets.

Example .fe.yaml:
  build:
    targets:
      - name: linux-release
        platform: linux-x64
        cmd: "gcc -o builds/linux-x64/game src/main.c"
      - name: windows-release
        platform: windows-x64
        cmd: "x86_64-w64-mingw32-gcc -o builds/windows-x64/game.exe src/main.c"

Use --target to select a named target, --platform to build every target for
one platform, or --list-targets to inspect the configured targets. Existing
platform-only configurations remain supported.

When no build targets are configured, Fe detects a supported build system from
project-root files and runs its conventional build command. Define build.targets
in .fe.yaml to pin the build behavior explicitly.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadProjectConfig()
		if err != nil {
			return err
		}

		target, _ := cmd.Flags().GetString("target")
		platform, _ := cmd.Flags().GetString("platform")
		listTargets, _ := cmd.Flags().GetBool("list-targets")
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		noCache, _ := cmd.Flags().GetBool("no-cache")
		jsonOutput, _ := cmd.Flags().GetBool("json")
		if listTargets {
			if len(cfg.Build.Targets) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No build targets configured.")
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%-24s %-20s %s\n", "NAME", "PLATFORM", "OUTPUT")
			for _, t := range cfg.Build.Targets {
				name := t.Name
				if name == "" {
					name = "(unnamed)"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%-24s %-20s %s\n", name, t.Platform, t.Output)
			}
			return nil
		}

		containerBuild, _ := cmd.Flags().GetBool("container")
		if containerBuild {
			if target != "" || platform != "" {
				return fmt.Errorf("--target and --platform cannot be used with --container")
			}
			if dryRun {
				if err := build.RunHooks(cfg.Hooks.PreBuild, true, nil); err != nil {
					return err
				}
				return build.RunHooks(cfg.Hooks.PostBuild, true, nil)
			}
			if err := runConfiguredPreflight(cfg, "build"); err != nil {
				return err
			}
			if err := build.RunHooks(cfg.Hooks.PreBuild, false, nil); err != nil {
				return err
			}
			runtimeName, _ := cmd.Flags().GetString("runtime")
			if err := build.RunContainer(cfg.Build.Container, runtimeName); err != nil {
				return &ui.CommandError{
					Message: "container build failed",
					Cause:   err,
					Hint:    "check that Docker or Podman is running and review the container output above",
				}
			}
			return build.RunHooks(cfg.Hooks.PostBuild, false, nil)
		}

		if project, projectErr := findGodotProject("."); projectErr == nil {
			restorePath, err := activateProjectGodotPath(project)
			if err != nil {
				return err
			}
			defer restorePath()
		}

		// A requested target must continue through the configured-target selector;
		// convention detection must never hide a missing named target.
		if target != "" || platform != "" {
			if _, err := selectBuildTargets(cfg.Build.Targets, target, platform); err != nil {
				return err
			}
		}

		// Configured targets (or a container command) are explicit build
		// configuration. Only an otherwise unconfigured build uses conventions.
		if shouldDetectBuild(cfg, target, platform) {
			detected, detectErr := build.DetectBuildCommand(".")
			if detectErr != nil {
				return detectErr
			}
			if detected == nil {
				return &ui.CommandError{Message: "no build command configured or detected", Hint: "add build.targets to .fe.yaml or a supported build manifest to the project root"}
			}
			return runDetectedBuild(cmd, cfg, detected, dryRun, jsonOutput)
		}

		if errs := cfg.Validate("build"); len(errs) > 0 {
			return &ui.CommandError{
				Message: "build configuration is invalid",
				Details: errs,
				Hint:    "correct the build settings in .fe.yaml, then run fe validate",
			}
		}

		selected, err := selectBuildTargets(cfg.Build.Targets, target, platform)
		if err != nil {
			return err
		}
		if jsonOutput && !dryRun {
			return fmt.Errorf("--json currently describes a non-executing plan; combine it with --dry-run")
		}
		if dryRun && jsonOutput {
			type targetPlan struct {
				Name     string   `json:"name"`
				Platform string   `json:"platform"`
				Command  []string `json:"command"`
				Dir      string   `json:"dir"`
				Output   string   `json:"output,omitempty"`
				Inputs   []string `json:"inputs,omitempty"`
				Cache    bool     `json:"cache_enabled"`
			}
			plans := make([]targetPlan, 0)
			for _, item := range selected {
				argv, splitErr := build.SplitCommand(item.Cmd)
				if splitErr != nil {
					return splitErr
				}
				dir := item.Dir
				if dir == "" {
					dir = "."
				}
				plans = append(plans, targetPlan{Name: item.Name, Platform: item.Platform, Command: argv, Dir: dir, Output: item.Output, Inputs: item.Inputs, Cache: !noCache && len(item.Inputs) > 0})
			}
			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")
			return encoder.Encode(map[string]any{"targets": plans, "dry_run": true, "build_source": "config", "detected_command": ""})
		}
		if dryRun {
			if err := build.RunHooks(cfg.Hooks.PreBuild, true, nil); err != nil {
				return err
			}
			if err := build.Run(cfg.Build, build.Options{Target: target, Platform: platform, DryRun: true, NoCache: noCache}, nil); err != nil {
				return err
			}
			return build.RunHooks(cfg.Hooks.PostBuild, true, nil)
		}
		// Validate configuration and selection before running user-configured checks.
		if err := runConfiguredPreflight(cfg, "build"); err != nil {
			return err
		}

		if err := build.RunHooks(cfg.Hooks.PreBuild, false, nil); err != nil {
			return err
		}
		start := time.Now()
		if err := build.Run(cfg.Build, build.Options{Target: target, Platform: platform, NoCache: noCache}, nil); err != nil {
			return &ui.CommandError{Message: "one or more build targets failed", Cause: err, Hint: "review the failed target and compiler output above; run fe doctor to check common toolchain issues"}
		}

		if err := build.RunHooks(cfg.Hooks.PostBuild, false, nil); err != nil {
			return err
		}
		ui.Elapsed(start)
		return nil
	},
}

func shouldDetectBuild(cfg *config.Config, target, platform string) bool {
	if cfg == nil || target != "" || platform != "" {
		return false
	}
	return len(cfg.Build.Targets) == 0 && strings.TrimSpace(cfg.Build.Container.Command) == ""
}

func runDetectedBuild(cmd *cobra.Command, cfg *config.Config, detected *build.Detection, dryRun, jsonOutput bool) error {
	argv := append([]string{detected.Command}, detected.Args...)
	commandText := strings.Join(argv, " ")
	if jsonOutput && !dryRun {
		return fmt.Errorf("--json currently describes a non-executing plan; combine it with --dry-run")
	}
	if len(detected.Matches) > 1 {
		others := strings.Join(detected.Matches[1:], ", ")
		message := fmt.Sprintf("Other root build files also match: %s. Setting build: in .fe.yaml pins the build command.", others)
		if jsonOutput {
			fmt.Fprintln(cmd.ErrOrStderr(), message)
		} else {
			fmt.Fprintln(cmd.OutOrStdout(), message)
		}
	}
	message := fmt.Sprintf("Detected %s -> %s", detected.File, commandText)
	if jsonOutput {
		fmt.Fprintln(cmd.ErrOrStderr(), message)
	} else {
		fmt.Fprintln(cmd.OutOrStdout(), message)
	}
	if jsonOutput {
		encoder := json.NewEncoder(cmd.OutOrStdout())
		encoder.SetIndent("", "  ")
		return encoder.Encode(map[string]any{
			"targets": []any{}, "dry_run": true,
			"build_source": "detected", "detected_command": commandText,
		})
	}
	if dryRun {
		if err := build.RunHooks(cfg.Hooks.PreBuild, true, nil); err != nil {
			return err
		}
		if err := build.RunHooks(cfg.Hooks.PostBuild, true, nil); err != nil {
			return err
		}
		return nil
	}
	if err := runConfiguredPreflight(cfg, "build"); err != nil {
		return err
	}
	if err := build.RunHooks(cfg.Hooks.PreBuild, false, nil); err != nil {
		return err
	}
	start := time.Now()
	process := exec.Command(argv[0], argv[1:]...)
	process.Stdout, process.Stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()
	if err := process.Run(); err != nil {
		return &ui.CommandError{Message: "detected build command failed", Cause: err, Hint: "review the compiler output and verify the detected build tool is installed"}
	}
	if err := build.RunHooks(cfg.Hooks.PostBuild, false, nil); err != nil {
		return err
	}
	ui.Elapsed(start)
	return nil
}

func selectBuildTargets(configured []config.BuildTarget, target, platform string) ([]config.BuildTarget, error) {
	if target != "" && platform != "" {
		return nil, fmt.Errorf("--target and --platform cannot be used together")
	}
	if target != "" {
		selected := build.FilterByName(configured, target)
		if len(selected) == 0 {
			return nil, fmt.Errorf("no build target named %q; use --list-targets to see named targets", target)
		}
		if len(selected) > 1 {
			return nil, fmt.Errorf("build target name %q is not unique", target)
		}
		return selected, nil
	}
	if platform != "" {
		selected := build.FilterByPlatform(configured, platform)
		if len(selected) == 0 {
			return nil, fmt.Errorf("no target found for platform %q", platform)
		}
		return selected, nil
	}
	return configured, nil
}

func init() {
	rootCmd.AddCommand(buildCmd)
	buildCmd.Flags().String("target", "", "build one named target from build.targets")
	buildCmd.Flags().String("platform", "", "build all targets for this platform (e.g. linux-x64)")
	buildCmd.Flags().Bool("list-targets", false, "list configured build targets without running them")
	buildCmd.Flags().Bool("dry-run", false, "show build plan without executing targets")
	buildCmd.Flags().Bool("no-cache", false, "disable the declared-input build cache")
	buildCmd.Flags().Bool("json", false, "emit a machine-readable build plan (requires --dry-run)")
	buildCmd.Flags().Bool("container", false, "build in a temporary container")
	buildCmd.Flags().String("runtime", "docker", "container runtime to use: docker or podman")
	viper.BindPFlag("build.target", buildCmd.Flags().Lookup("target"))
	viper.BindPFlag("build.platform", buildCmd.Flags().Lookup("platform"))
	viper.BindPFlag("build.container.runtime", buildCmd.Flags().Lookup("runtime"))
}
