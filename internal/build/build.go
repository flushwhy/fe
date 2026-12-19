package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/flushwhy/fe/internal/config"
)

type Runner func(command string) error

type cachedOutput struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type cacheRecord struct {
	Output *cachedOutput `json:"output,omitempty"`
}

// SplitCommand parses a command string into argv without invoking a shell.
// Single and double quotes group arguments; backslash escapes the next character.
func SplitCommand(command string) ([]string, error) {
	var args []string
	var current strings.Builder
	var quote rune
	escaped, started := false, false
	for _, r := range command {
		if escaped {
			current.WriteRune(r)
			escaped = false
			started = true
			continue
		}
		if r == '\\' {
			escaped = true
			started = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
			started = true
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			started = true
			continue
		}
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if started {
				args = append(args, current.String())
				current.Reset()
				started = false
			}
			continue
		}
		current.WriteRune(r)
		started = true
	}
	if escaped {
		current.WriteRune('\\')
	}
	if quote != 0 {
		return nil, fmt.Errorf("unclosed %c quote in build command", quote)
	}
	if started {
		args = append(args, current.String())
	}
	return args, nil
}

// DefaultRunner splits configured commands into argv and never invokes a shell.
// Shell operators, expansions, and redirections are intentionally not interpreted.
var DefaultRunner Runner = func(command string) error {
	parts, splitErr := SplitCommand(command)
	if splitErr != nil {
		return splitErr
	}
	if len(parts) == 0 {
		return fmt.Errorf("empty command")
	}
	cmd := exec.Command(parts[0], parts[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("command %q exited with code %d: %w", parts[0], exitErr.ExitCode(), err)
		}
		return fmt.Errorf("could not start command %q: %w", parts[0], err)
	}
	return nil
}

type Options struct {
	Target   string
	Platform string
	DryRun   bool
	NoCache  bool
	CacheDir string
}

func Run(cfg config.BuildConfig, opts Options, runner Runner) error {
	if len(cfg.Targets) == 0 {
		return fmt.Errorf("no build targets defined in .fe.yaml")
	}
	if opts.Target != "" && opts.Platform != "" {
		return fmt.Errorf("choose either --target or --platform, not both")
	}

	targets := cfg.Targets
	if opts.Target != "" {
		targets = FilterByName(targets, opts.Target)
		if len(targets) == 0 {
			return fmt.Errorf("no build target named %q", opts.Target)
		}
		if len(targets) > 1 {
			return fmt.Errorf("build target name %q is not unique", opts.Target)
		}
	}
	if opts.Platform != "" {
		targets = FilterByPlatform(cfg.Targets, opts.Platform)
		if len(targets) == 0 {
			return fmt.Errorf("no target found for platform %q", opts.Platform)
		}
	}

	if opts.DryRun {
		for _, t := range targets {
			argv, err := SplitCommand(t.Cmd)
			if err != nil {
				return err
			}
			label := t.Name
			if label == "" {
				label = t.Platform
			}
			dir := t.Dir
			if dir == "" {
				dir = "."
			}
			cache := "disabled"
			if !opts.NoCache && len(t.Inputs) > 0 {
				_, err := targetCacheKey(t, ".")
				if err != nil {
					cache = "miss (input error)"
				} else {
					cache = "miss (declared inputs; cache checked at execution)"
				}
			}
			fmt.Printf("Target: %s\n  argv: %#v\n  working directory: %s\n  env overrides: %#v\n  cache: %s\n", label, argv, dir, t.Env, cache)
		}
		return nil
	}
	fmt.Printf("Building %d target(s)...\n", len(targets))
	for _, t := range targets {
		if !opts.NoCache && len(t.Inputs) > 0 {
			cacheDir := opts.CacheDir
			if cacheDir == "" {
				cacheDir = filepath.Join(".fe", "cache")
			}
			key, err := targetCacheKey(t, ".")
			if err != nil {
				return err
			}
			marker := filepath.Join(cacheDir, key+".json")
			if data, readErr := os.ReadFile(marker); readErr == nil {
				var record cacheRecord
				if json.Unmarshal(data, &record) == nil && validateCachedOutput(t, record) {
					fmt.Printf("✓ %s (cache hit)\n", t.Name)
					continue
				}
			}
			if err := runTarget(t, runner); err != nil {
				return err
			}
			record, err := recordCachedOutput(t)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(cacheDir, 0755); err != nil {
				return err
			}
			data, err := json.Marshal(record)
			if err != nil {
				return err
			}
			if err := os.WriteFile(marker, data, 0644); err != nil {
				return err
			}
			continue
		}
		if err := runTarget(t, runner); err != nil {
			return err
		}
	}
	fmt.Printf("✓ Build complete\n")
	return nil
}

// RunTarget builds a single target. Exported so cmd/build.go can call it per-spinner.
func RunTarget(t config.BuildTarget, runner Runner) error { return runTarget(t, runner) }

func runTarget(t config.BuildTarget, runner Runner) error {
	label := t.Name
	if label == "" {
		label = t.Platform
	}
	if runner == nil || fmt.Sprintf("%p", runner) == fmt.Sprintf("%p", Runner(DefaultRunner)) {
		argv, err := SplitCommand(t.Cmd)
		if err != nil {
			return err
		}
		if len(argv) == 0 {
			return fmt.Errorf("empty command")
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = t.Dir
		if len(t.Env) > 0 {
			env := os.Environ()
			for key, value := range t.Env {
				env = append(env, key+"="+value)
			}
			cmd.Env = env
		}
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("execute %q: %w", argv[0], err)
		}
		return nil
	}
	if err := runner(t.Cmd); err != nil {
		return fmt.Errorf("build target %q (%s) failed while running %q: %w", label, t.Platform, t.Cmd, err)
	}
	return nil
}

// FilterByName returns targets with an exact, case-insensitive name match.
func FilterByName(targets []config.BuildTarget, name string) []config.BuildTarget {
	var out []config.BuildTarget
	for _, t := range targets {
		if t.Name != "" && strings.EqualFold(t.Name, name) {
			out = append(out, t)
		}
	}
	return out
}

// FilterByPlatform returns only targets matching the given platform name.
func FilterByPlatform(targets []config.BuildTarget, platform string) []config.BuildTarget {
	var out []config.BuildTarget
	for _, t := range targets {
		if strings.EqualFold(t.Platform, platform) {
			out = append(out, t)
		}
	}
	return out
}

// targetCacheKey hashes the command and declared input contents. Targets without
// declared inputs are intentionally never cached.
func targetCacheKey(t config.BuildTarget, root string) (string, error) {
	h := sha256.New()
	h.Write([]byte(t.Cmd))
	for _, input := range t.Inputs {
		path := input
		if !filepath.IsAbs(path) {
			base := root
			if t.Dir != "" {
				base = filepath.Join(base, t.Dir)
			}
			path = filepath.Join(base, path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read build input %q: %w", input, err)
		}
		h.Write([]byte(input))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func outputPath(t config.BuildTarget) string {
	if t.Output == "" {
		return ""
	}
	if filepath.IsAbs(t.Output) {
		return t.Output
	}
	if t.Dir != "" {
		return filepath.Join(t.Dir, t.Output)
	}
	return t.Output
}

func recordCachedOutput(t config.BuildTarget) (cacheRecord, error) {
	if t.Output == "" {
		return cacheRecord{}, nil
	}
	data, err := os.ReadFile(outputPath(t))
	if err != nil {
		return cacheRecord{}, fmt.Errorf("build target %q did not produce declared output %q: %w", t.Name, t.Output, err)
	}
	hash := sha256.Sum256(data)
	return cacheRecord{Output: &cachedOutput{Size: int64(len(data)), SHA256: hex.EncodeToString(hash[:])}}, nil
}

func validateCachedOutput(t config.BuildTarget, record cacheRecord) bool {
	if t.Output == "" {
		return true
	}
	if record.Output == nil {
		return false
	}
	data, err := os.ReadFile(outputPath(t))
	if err != nil {
		return false
	}
	hash := sha256.Sum256(data)
	return int64(len(data)) == record.Output.Size && hex.EncodeToString(hash[:]) == record.Output.SHA256
}

// RunHooks executes lifecycle commands through the same quote-safe, shell-free
// argv runner used by build targets. Dry runs print the parsed argv only.
func RunHooks(commands []string, dryRun bool, runner Runner) error {
	if runner == nil {
		runner = DefaultRunner
	}
	for _, command := range commands {
		argv, err := SplitCommand(command)
		if err != nil {
			return fmt.Errorf("parse hook %q: %w", command, err)
		}
		if len(argv) == 0 {
			return fmt.Errorf("hook command cannot be empty")
		}
		if dryRun {
			fmt.Printf("Hook (dry run): %#v\n", argv)
			continue
		}
		if err := runner(command); err != nil {
			return fmt.Errorf("hook %q failed: %w", argv[0], err)
		}
	}
	return nil
}
