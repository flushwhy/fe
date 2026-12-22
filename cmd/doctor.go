package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/flushwhy/fe/internal/build"
	"github.com/flushwhy/fe/internal/config"

	"github.com/flushwhy/fe/internal/doctor"
	projectinspect "github.com/flushwhy/fe/internal/inspect"
	"github.com/flushwhy/fe/internal/ui"
	"github.com/spf13/cobra"
)

var doctorFix bool
var doctorDryRun bool
var doctorJSON bool

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Check that required tools are installed and configs are correct.",
	Long: `Inspects the current project directory, detects the language, and checks:

  • Required binaries are in PATH (clangd, bear, ols, zls, gopls, etc.)
  • LSP config files exist and are valid (.clangd, ols.json, zls.json)
  • compile_commands.json exists and is not an empty stub (C/C++)
  • cmake has EXPORT_COMPILE_COMMANDS set (C++ cmake projects)
  • go.mod exists (Go projects)

Exit code 0 if all checks pass. Non-zero if anything fails (CI-safe).

Run 'fe add <tool>' to fix most issues.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if doctorJSON && doctorFix {
			return fmt.Errorf("--json cannot be combined with --fix; run the repair separately")
		}
		if project, projectErr := findGodotProject("."); projectErr == nil {
			restorePath, err := activateProjectGodotPath(project)
			if err != nil {
				return err
			}
			defer restorePath()
		}
		var results []doctor.Result
		if doctorJSON {
			results = doctor.RunWithOptions(true)
		} else {
			results = doctor.Run()
		}
		cfg, cfgErr := config.Load()
		results = append(results, feProjectChecks(cfg, cfgErr)...)
		results = append(results, smartDoctorChecks(cfg, cfgErr)...)
		root, _ := os.Getwd()
		results = append(results, doctor.CheckGeneratedUntracked(root))
		if doctorFix {
			root, _ := os.Getwd()
			messages, fixErr := doctor.ApplyFixes(root, results, doctorDryRun)
			if fixErr != nil {
				return fixErr
			}
			for _, message := range messages {
				fmt.Fprintln(cmd.OutOrStdout(), "  "+message)
			}
			if doctorDryRun {
				fmt.Fprintln(cmd.OutOrStdout(), "Dry run: no files changed.")
			}
			results = doctor.Run()
			results = append(results, feProjectChecks(cfg, cfgErr)...)
			results = append(results, smartDoctorChecks(cfg, cfgErr)...)
			results = append(results, doctor.CheckGeneratedUntracked(root))
		}
		if doctorJSON {
			if err := writeJSONEnvelope(cmd, map[string]any{"checks": results}, "doctor"); err != nil {
				return err
			}
			for _, result := range results {
				if !result.OK {
					return &ui.CommandError{Message: "doctor found one or more problems", Hint: "inspect the JSON checks and apply the suggested fixes"}
				}
			}
			return nil
		}
		allOK := doctor.Print(results)
		if !allOK {
			return &ui.CommandError{
				Message: "doctor found one or more problems",
				Hint:    "fix the failed checks above, then run `fe doctor` again",
			}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(doctorCmd)
	doctorCmd.Flags().BoolVar(&doctorFix, "fix", false, "apply safe, targeted repairs for supported blockers")
	doctorCmd.Flags().BoolVar(&doctorDryRun, "dry-run", false, "show repair actions without changing files (requires --fix)")
	doctorCmd.Flags().BoolVar(&doctorJSON, "json", false, "emit check results as machine-readable JSON")
}

func feProjectChecks(cfg *config.Config, err error) []doctor.Result {
	var results []doctor.Result
	if err != nil {
		return []doctor.Result{{Name: "Fe config", OK: false, Message: err.Error(), Fix: "check .fe.yaml syntax and field types"}}
	}
	for i, target := range cfg.Build.Targets {
		if target.Platform == "" || target.Cmd == "" {
			results = append(results, doctor.Result{
				Name:    fmt.Sprintf("build.targets[%d]", i),
				OK:      false,
				Message: "platform and cmd must both be set",
				Fix:     "set platform and cmd for each build target in .fe.yaml",
			})
		}
	}
	if cfg.Pack.Input != "" && cfg.Pack.Input != "assets/sprites" {
		if info, err := os.Stat(cfg.Pack.Input); err != nil || !info.IsDir() {
			results = append(results, doctor.Result{
				Name:    "pack input",
				OK:      false,
				Message: fmt.Sprintf("configured path %q is not an accessible directory", cfg.Pack.Input),
				Fix:     "correct pack.input in .fe.yaml or create the directory",
			})
		}
	}
	if _, err := os.Stat("project.godot"); err == nil {
		path, err := exec.LookPath(cfg.Godot.Executable)
		if err != nil {
			results = append(results, doctor.Result{
				Name:    "Godot executable",
				OK:      false,
				Message: fmt.Sprintf("%q not found in PATH", cfg.Godot.Executable),
				Fix:     "install Godot or set godot.executable in .fe.yaml",
			})
		} else {
			results = append(results, doctor.Result{Name: "Godot executable", OK: true, Message: path})
		}
		if _, err := os.Stat(filepath.Join(".", "export_presets.cfg")); err != nil {
			results = append(results, doctor.Result{
				Name:    "Godot export presets",
				OK:      true,
				Message: "not configured (only required for exports)",
				Fix:     "create export presets in the Godot editor when you are ready to export",
			})
		} else {
			results = append(results, doctor.Result{Name: "Godot export presets", OK: true, Message: "export_presets.cfg found"})
		}
	}
	return results
}

// smartDoctorChecks adds structured project context that is useful in both
// human and JSON output without executing configured build targets.
func smartDoctorChecks(cfg *config.Config, cfgErr error) []doctor.Result {
	root, err := os.Getwd()
	if err != nil {
		return []doctor.Result{{Name: "project root", OK: false, Message: err.Error()}}
	}
	results := make([]doctor.Result, 0)
	if report, inspectErr := projectinspect.Inspect(root); inspectErr == nil {
		kind := "unknown"
		if len(report.Projects) > 0 {
			kind = strings.Join(func() []string {
				out := make([]string, 0, len(report.Projects))
				for _, p := range report.Projects {
					out = append(out, p.Type)
				}
				return out
			}(), ", ")
		}
		results = append(results, doctor.Result{Name: "build system", OK: true, Message: kind})
	}
	if cfgErr == nil && cfg != nil {
		for _, name := range []string{"go", "cargo", "cmake", "xmake", "python3", "lua"} {
			if path, lookErr := exec.LookPath(name); lookErr == nil {
				version := "version unavailable"
				if output, runErr := knownToolVersion(name); runErr == nil && strings.TrimSpace(string(output)) != "" {
					version = strings.Split(strings.TrimSpace(string(output)), "\n")[0]
				}
				results = append(results, doctor.Result{Name: "toolchain: " + name, OK: true, Message: path + " (" + version + ")"})
			}
		}
		cacheDir := filepath.Join(root, ".fe", "cache")
		if info, statErr := os.Stat(cacheDir); statErr == nil && !info.IsDir() {
			results = append(results, doctor.Result{Name: "cache", OK: false, Message: ".fe/cache exists but is not a directory", Fix: "remove the conflicting file or choose a writable project cache directory"})
		} else if statErr == nil {
			file, createErr := os.CreateTemp(cacheDir, ".doctor-write-check-*")
			if createErr != nil {
				results = append(results, doctor.Result{Name: "cache", OK: false, Message: createErr.Error(), Fix: "make .fe/cache writable or remove it to let Fe recreate it"})
			} else {
				_ = file.Close()
				_ = os.Remove(file.Name())
				results = append(results, doctor.Result{Name: "cache", OK: true, Message: ".fe/cache is writable"})
			}
		} else if os.IsNotExist(statErr) {
			results = append(results, doctor.Result{Name: "cache", OK: true, Message: "not initialized; Fe will create .fe/cache when needed"})
		} else {
			results = append(results, doctor.Result{Name: "cache", OK: false, Message: statErr.Error(), Fix: "check permissions on the project .fe directory"})
		}
		for _, item := range config.HookGroups(cfg) {
			group, hooks := item.Name, item.Commands
			for i, hook := range hooks {
				parts, parseErr := build.SplitCommand(hook)
				if parseErr != nil {
					results = append(results, doctor.Result{Name: fmt.Sprintf("%s[%d]", group, i), OK: false, Message: parseErr.Error(), Fix: "correct the quoted hook command in .fe.yaml"})
					continue
				}
				if len(parts) == 0 {
					results = append(results, doctor.Result{Name: fmt.Sprintf("%s[%d]", group, i), OK: false, Message: "empty hook command", Fix: "configure an executable in .fe.yaml"})
					continue
				}
				_, hookErr := exec.LookPath(parts[0])
				if hookErr != nil && (strings.ContainsAny(parts[0], "/\\") || filepath.IsAbs(parts[0])) {
					candidate := parts[0]
					if !filepath.IsAbs(candidate) {
						candidate = filepath.Join(root, candidate)
					}
					if info, se := os.Stat(candidate); se == nil && !info.IsDir() {
						hookErr = nil
					}
				}
				results = append(results, doctor.Result{Name: fmt.Sprintf("%s[%d]", group, i), OK: hookErr == nil, Message: parts[0], Fix: "correct the hook executable or ensure it is on PATH"})
			}
		}
		publishers := []string{}
		if cfg.Itchio.Username != "" && cfg.Itchio.Game != "" {
			publishers = append(publishers, "itch.io")
		}
		if len(cfg.Gumroad.Stable) > 0 {
			publishers = append(publishers, "Gumroad")
		}
		if cfg.Updates.Product != "" {
			publishers = append(publishers, "TUF update repository")
		}
		message := "none configured"
		if len(publishers) > 0 {
			message = strings.Join(publishers, ", ")
		}
		results = append(results, doctor.Result{Name: "configured publishers", OK: true, Message: message})
	}
	plugins := discoveredPlugins(os.Getenv("PATH"))
	pluginMessage := "none found on PATH"
	if len(plugins) > 0 {
		pluginMessage = strings.Join(plugins, ", ")
	}
	results = append(results, doctor.Result{Name: "PATH plugins", OK: true, Message: pluginMessage})
	return results
}

// knownToolVersion runs only the fixed set of diagnostic tools listed by
// smartDoctorChecks. Keeping executable names literal prevents project config
// or discovered PATH entries from becoming command arguments.
func knownToolVersion(name string) ([]byte, error) {
	switch name {
	case "go":
		return exec.Command("go", "--version").CombinedOutput()
	case "cargo":
		return exec.Command("cargo", "--version").CombinedOutput()
	case "cmake":
		return exec.Command("cmake", "--version").CombinedOutput()
	case "xmake":
		return exec.Command("xmake", "--version").CombinedOutput()
	case "python3":
		return exec.Command("python3", "--version").CombinedOutput()
	case "lua":
		return exec.Command("lua", "--version").CombinedOutput()
	default:
		return nil, fmt.Errorf("unsupported diagnostic tool %q", name)
	}
}
