package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/flushwhy/fe/internal/config"
	"github.com/flushwhy/fe/internal/preflight"
	"github.com/flushwhy/fe/internal/ui"
	"github.com/spf13/cobra"
)

var preflightFix bool
var preflightDryRun bool
var preflightJSON bool

var preflightCmd = &cobra.Command{
	Use:   "preflight",
	Short: "Inspect project toolchains and run configured pre-build checks.",
	Long: `Detects Python and Lua projects, checks for their runtimes, and runs
commands configured under preflight.checks in .fe.yaml.

Checks are read-only by default. Missing tools are reported with installation
guidance; Fe never installs software automatically.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if preflightJSON && preflightFix {
			return fmt.Errorf("--json cannot be combined with --fix; run the repair separately")
		}
		cfg, err := loadProjectConfig()
		if err != nil {
			return err
		}
		if project, projectErr := findGodotProject("."); projectErr == nil {
			restorePath, err := activateProjectGodotPath(project)
			if err != nil {
				return err
			}
			defer restorePath()
		}
		return runPreflightWithFix(cmd, cfg, "all")
	},
}

func runPreflight(cfg *config.Config, stage string) error {
	return runPreflightWithFix(nil, cfg, stage)
}

func runPreflightWithFix(cmd *cobra.Command, cfg *config.Config, stage string) error {
	results, err := preflight.Run(cfg.Preflight, stage, ".")
	if err != nil {
		return err
	}
	if cmd != nil {
		results = append(results, preflight.Portability(cfg, ".")...)
	}
	if cmd != nil && preflightFix {
		for _, r := range results {
			if !r.OK && r.Fix != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "Suggested safe action for %s: %s\n", r.Name, r.Fix)
			}
		}
		if preflightDryRun {
			fmt.Fprintln(cmd.OutOrStdout(), "Dry run: no commands executed and no files changed.")
		}
	}
	if cmd != nil && preflightJSON {
		encoder := json.NewEncoder(cmd.OutOrStdout())
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(map[string]any{"checks": results}); err != nil {
			return fmt.Errorf("write preflight JSON: %w", err)
		}
		for _, result := range results {
			if !result.OK {
				return &ui.CommandError{Message: "preflight found portability or toolchain issues", Hint: "inspect the JSON checks and apply their fixes"}
			}
		}
		return nil
	}
	if len(results) == 0 {
		fmt.Println("No applicable preflight checks.")
		return nil
	}
	failed := 0
	for _, result := range results {
		status := "PASS"
		if !result.OK {
			status = "FAIL"
			failed++
		}
		fmt.Printf("%-5s %s: %s\n", status, result.Name, result.Message)
		if result.Fix != "" {
			fmt.Printf("      Fix: %s\n", result.Fix)
		}
	}
	if failed > 0 {
		details := make([]string, 0, failed)
		for _, result := range results {
			if !result.OK {
				detail := result.Name + ": " + result.Message
				if result.Fix != "" {
					detail += " (fix: " + result.Fix + ")"
				}
				details = append(details, detail)
			}
		}
		return &ui.CommandError{
			Message: fmt.Sprintf("preflight found %d problem(s)", failed),
			Details: details,
			Hint:    "resolve the failed checks above, then rerun fe preflight",
		}
	}
	return nil
}

func runConfiguredPreflight(cfg *config.Config, stage string) error {
	if !cfg.Preflight.Enabled {
		return nil
	}
	fmt.Printf("Running %s preflight checks...\n", stage)
	return runPreflight(cfg, stage)
}

func init() {
	rootCmd.AddCommand(preflightCmd)
	preflightCmd.Flags().BoolVar(&preflightFix, "fix", false, "show safe, targeted preflight repair guidance")
	preflightCmd.Flags().BoolVar(&preflightDryRun, "dry-run", false, "show repair guidance without executing commands (requires --fix)")
	preflightCmd.Flags().BoolVar(&preflightJSON, "json", false, "emit preflight checks as machine-readable JSON")
}
