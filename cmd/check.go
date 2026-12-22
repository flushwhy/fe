package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/flushwhy/fe/internal/build"
	"github.com/flushwhy/fe/internal/ui"
	"github.com/spf13/cobra"
)

var checkCmd = &cobra.Command{
	Use:   "check [path]",
	Short: "Run available static analyzers for the detected project languages.",
	Long: `Detects project languages and runs installed static analyzers without modifying files.

  Go:         go vet ./...
  C/C++:      clang-tidy (requires compile_commands.json)
  Python:     ruff check .
  JavaScript: eslint .

When .fe.yaml has no check.command, Fe detects a root test command from
Go, Cargo, Zig, Dune, package.json, or a Makefile test target. Use --dry-run
--json to inspect the selected command without executing it.

If a supported language is found but its analyzer is missing, the command prints
what to install to enable that check. The command fails if an analyzer finds
problems or no applicable analyzer can run.`,
	Args: cobra.MaximumNArgs(1),
	RunE: runCheck,
}

type checkTask struct {
	name string
	bin  string
	args []string
	dir  string
}

func init() {
	rootCmd.AddCommand(checkCmd)
	checkCmd.Flags().Bool("dry-run", false, "show the selected check command without executing it")
	checkCmd.Flags().Bool("json", false, "emit a machine-readable check plan (requires --dry-run)")
}

func runCheck(cmd *cobra.Command, args []string) error {
	dryRun, _ := cmd.Flags().GetBool("dry-run")
	jsonOutput, _ := cmd.Flags().GetBool("json")
	if jsonOutput && !dryRun {
		return fmt.Errorf("--json currently describes a non-executing plan; combine it with --dry-run")
	}
	if len(args) == 0 {
		cfg, err := loadProjectConfig()
		if err != nil {
			return err
		}
		if strings.TrimSpace(cfg.Check.Command) != "" {
			return runProjectCheck(cmd, "config", "", cfg.Check.Command, cfg.Check.Args, dryRun, jsonOutput)
		}
		detected, detectErr := build.DetectCheckCommand(".")
		if detectErr != nil {
			return detectErr
		}
		if detected != nil {
			return runProjectCheck(cmd, "detected", detected.File, detected.Command, detected.Args, dryRun, jsonOutput)
		}
	}
	if jsonOutput {
		return fmt.Errorf("--json is available when a project check command is configured or detected")
	}

	root := "."
	if len(args) == 1 {
		root = args[0]
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve project path: %w", err)
	}
	tasks, skipped, err := discoverCheckTasks(root)
	if err != nil {
		return err
	}
	for _, message := range skipped {
		fmt.Printf("SKIP  %s\n", message)
	}
	if len(tasks) == 0 {
		return &ui.CommandError{Message: "no static analyzer could run", Hint: "install a supported analyzer for the detected language or configure the project before running fe check"}
	}

	failed := 0
	var failures []string
	for _, task := range tasks {
		fmt.Printf("\nCHECK %s\n", task.name)
		run := exec.CommandContext(cmd.Context(), task.bin, task.args...)
		run.Dir = task.dir
		run.Stdout = os.Stdout
		run.Stderr = os.Stderr
		if err := run.Run(); err != nil {
			failed++
			failures = append(failures, analyzerFailureDetail(task.name, err))
			fmt.Printf("FAIL  %s: %v\n", task.name, err)
		} else {
			fmt.Printf("PASS  %s\n", task.name)
		}
	}
	if failed > 0 {
		return &ui.CommandError{
			Message: fmt.Sprintf("%d static check(s) failed", failed),
			Details: failures,
			Hint:    "run the failed analyzer directly to inspect its diagnostics, then fix the reported source issues",
		}
	}
	return nil
}

func runProjectCheck(cmd *cobra.Command, source, marker, command string, args []string, dryRun, jsonOutput bool) error {
	if source == "detected" {
		var ok bool
		command, args, ok = detectedCheckInvocation(command)
		if !ok {
			return fmt.Errorf("unsupported detected check tool %q", command)
		}
	}
	if _, err := exec.LookPath(command); err != nil {
		return fmt.Errorf("check command %q is not available on PATH; install it or add it to PATH", command)
	}
	argv := append([]string{command}, args...)
	commandText := strings.Join(argv, " ")
	message := fmt.Sprintf("Detected %s -> %s", marker, commandText)
	if source == "config" {
		message = fmt.Sprintf("Configured check -> %s", commandText)
	}
	if jsonOutput {
		fmt.Fprintln(cmd.ErrOrStderr(), message)
		encoder := json.NewEncoder(cmd.OutOrStdout())
		encoder.SetIndent("", "  ")
		return encoder.Encode(map[string]any{"dry_run": true, "check_source": source, "detected_command": commandText})
	}
	fmt.Fprintln(cmd.OutOrStdout(), message)
	if dryRun {
		return nil
	}
	var runErr error
	if source == "detected" {
		runErr = runDetectedProjectCheck(cmd.Context(), command, cmd.OutOrStdout(), cmd.ErrOrStderr())
	} else {
		// #nosec G204 -- this executable is explicitly configured by the project owner and is passed as argv without a shell.
		process := exec.CommandContext(cmd.Context(), command, args...)
		process.Dir = "."
		process.Stdout, process.Stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()
		runErr = process.Run()
	}
	if runErr != nil {
		return &ui.CommandError{Message: "project check failed", Cause: runErr, Hint: "review the test output and verify the detected test command is correct"}
	}
	return nil
}

// runDetectedProjectCheck mirrors the explicit tool dispatch used by doctor:
// every detected executable and argument is a source-code literal.
func runDetectedProjectCheck(ctx context.Context, tool string, stdout, stderr io.Writer) error {
	var process *exec.Cmd
	switch tool {
	case "go":
		process = exec.CommandContext(ctx, "go", "test", "./...")
	case "cargo":
		process = exec.CommandContext(ctx, "cargo", "test")
	case "zig":
		process = exec.CommandContext(ctx, "zig", "build", "test")
	case "dune":
		process = exec.CommandContext(ctx, "dune", "runtest")
	case "npm":
		process = exec.CommandContext(ctx, "npm", "test")
	case "pnpm":
		process = exec.CommandContext(ctx, "pnpm", "test")
	case "yarn":
		process = exec.CommandContext(ctx, "yarn", "test")
	case "make":
		process = exec.CommandContext(ctx, "make", "test")
	default:
		return fmt.Errorf("unsupported detected check tool %q", tool)
	}
	process.Dir = "."
	process.Stdout, process.Stderr = stdout, stderr
	return process.Run()
}

// detectedCheckInvocation maps detected tools to literal executables and fixed
// arguments. Configured commands remain user-controlled in runProjectCheck.
func detectedCheckInvocation(tool string) (string, []string, bool) {
	switch tool {
	case "go":
		return "go", []string{"test", "./..."}, true
	case "cargo":
		return "cargo", []string{"test"}, true
	case "zig":
		return "zig", []string{"build", "test"}, true
	case "dune":
		return "dune", []string{"runtest"}, true
	case "npm":
		return "npm", []string{"test"}, true
	case "pnpm":
		return "pnpm", []string{"test"}, true
	case "yarn":
		return "yarn", []string{"test"}, true
	case "make":
		return "make", []string{"test"}, true
	default:
		return "", nil, false
	}
}

func analyzerFailureDetail(name string, err error) string {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return fmt.Sprintf("%s exited with code %d", name, exitErr.ExitCode())
	}
	return fmt.Sprintf("%s could not start: %v", name, err)
}

func discoverCheckTasks(root string) ([]checkTask, []string, error) {
	tasks := []checkTask{}
	skipped := []string{}
	hasGo, hasPython, hasJS, hasCPP := false, false, false, false
	var cppFiles []string

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && ignoredCheckDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".go":
			hasGo = true
		case ".py":
			hasPython = true
		case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx":
			hasJS = true
		case ".c", ".cc", ".cpp", ".cxx", ".h", ".hh", ".hpp", ".hxx":
			hasCPP = true
			cppFiles = append(cppFiles, path)
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("scan project: %w", err)
	}

	if hasGo && fileExists(filepath.Join(root, "go.mod")) {
		if bin, err := exec.LookPath("go"); err == nil {
			tasks = append(tasks, checkTask{name: "go vet ./...", bin: bin, args: []string{"vet", "./..."}, dir: root})
		} else {
			skipped = append(skipped, "Go files found, but Go is not installed; install Go from https://go.dev/dl/ to enable 'go vet ./...'")
		}
	}
	if hasCPP {
		if bin, err := exec.LookPath("clang-tidy"); err != nil {
			skipped = append(skipped, "C/C++ files found, but clang-tidy is not installed; install clang-tidy to enable C/C++ checks")
		} else if buildDir := findCompileCommands(root); buildDir == "" {
			skipped = append(skipped, "C/C++ files found, but compile_commands.json is missing; configure CMake with -DCMAKE_EXPORT_COMPILE_COMMANDS=ON to enable clang-tidy")
		} else {
			args := []string{"-p", buildDir}
			args = append(args, cppFiles...)
			tasks = append(tasks, checkTask{name: "clang-tidy", bin: bin, args: args, dir: root})
		}
	}
	if hasPython {
		if bin, err := exec.LookPath("ruff"); err == nil {
			tasks = append(tasks, checkTask{name: "ruff check .", bin: bin, args: []string{"check", "."}, dir: root})
		} else {
			skipped = append(skipped, "Python files found, but Ruff is not installed; run 'python -m pip install ruff' to enable 'ruff check .'")
		}
	}
	if hasJS {
		if bin, err := exec.LookPath("eslint"); err == nil {
			tasks = append(tasks, checkTask{name: "eslint .", bin: bin, args: []string{"."}, dir: root})
		} else {
			skipped = append(skipped, "JavaScript/TypeScript files found, but ESLint is not installed; run 'npm install --save-dev eslint' in the project to enable ESLint checks")
		}
	}
	return tasks, skipped, nil
}

func findCompileCommands(root string) string {
	for _, dir := range []string{"build", "build/debug", "build/release", "cmake-build-debug", "cmake-build-release"} {
		candidate := filepath.Join(root, dir)
		if fileExists(filepath.Join(candidate, "compile_commands.json")) {
			return candidate
		}
	}
	return ""
}

func ignoredCheckDir(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".fe", "build", "dist", "vendor", "node_modules", "__pycache__", ".venv", "venv", "target":
		return true
	default:
		return strings.HasPrefix(name, ".")
	}
}
