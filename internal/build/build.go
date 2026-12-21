package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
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

type targetCacheState struct {
	Command  string            `json:"command"`
	Platform string            `json:"platform"`
	Dir      string            `json:"dir"`
	Output   string            `json:"output"`
	Env      map[string]string `json:"env,omitempty"`
	Inputs   map[string]string `json:"inputs"`
}

// SplitCommand parses a command string into argv without invoking a shell.
// Single and double quotes group arguments; backslash escapes the next character.
func SplitCommand(command string) ([]string, error) {
	return splitCommand(command, runtime.GOOS)
}

func splitCommand(command, goos string) ([]string, error) {
	var args []string
	var current strings.Builder
	var quote rune
	escaped, started := false, false
	runes := []rune(command)
	for i, r := range runes {
		if escaped {
			current.WriteRune(r)
			escaped = false
			started = true
			continue
		}
		if r == '\\' {
			if goos == "windows" && i+1 < len(runes) && runes[i+1] != '\'' && runes[i+1] != '"' && runes[i+1] != ' ' && runes[i+1] != '\t' && runes[i+1] != '\n' && runes[i+1] != '\r' {
				current.WriteRune(r)
				started = true
				continue
			}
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
		if opts.NoCache || len(t.Inputs) == 0 {
			label := t.Name
			if label == "" {
				label = t.Platform
			}
			reason := "no declared inputs (build.targets[].inputs); caching is disabled"
			if opts.NoCache {
				reason = "--no-cache was set"
			}
			fmt.Printf("Rebuild reason (%s): %s\n", label, reason)
			if err := runTarget(t, runner); err != nil {
				return err
			}
			continue
		}
		if !opts.NoCache && len(t.Inputs) > 0 {
			cacheDir := opts.CacheDir
			if cacheDir == "" {
				cacheDir = filepath.Join(".fe", "cache")
			}
			state, err := targetCacheStateFor(t, ".")
			if err != nil {
				return err
			}
			key := targetCacheKeyFromState(t, state.Inputs)
			marker := filepath.Join(cacheDir, key+".json")
			if data, readErr := os.ReadFile(marker); readErr == nil {
				var record cacheRecord
				if json.Unmarshal(data, &record) == nil && validateCachedOutput(t, record) {
					fmt.Printf("✓ %s (cache hit)\n", t.Name)
					continue
				}
			}
			reason, state, err := rebuildReasonWithState(t, cacheDir, state)
			if err != nil {
				return err
			}
			label := t.Name
			if label == "" {
				label = t.Platform
			}
			fmt.Printf("Rebuild reason (%s): %s\n", label, reason)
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
			if err := saveTargetCacheState(t, cacheDir, state); err != nil {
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
	state, err := targetCacheStateFor(t, root)
	if err != nil {
		return "", err
	}
	return targetCacheKeyFromState(t, state.Inputs), nil
}

func targetCacheKeyFromState(t config.BuildTarget, inputs map[string]string) string {
	h := sha256.New()
	h.Write([]byte(t.Cmd))
	h.Write([]byte{0})
	h.Write([]byte(t.Platform))
	h.Write([]byte{0})
	h.Write([]byte(t.Dir))
	h.Write([]byte{0})
	h.Write([]byte(t.Output))
	env := hashedEnv(t.Env)
	envKeys := make([]string, 0, len(env))
	for key := range env {
		envKeys = append(envKeys, key)
	}
	sort.Strings(envKeys)
	for _, key := range envKeys {
		h.Write([]byte(key + "=" + env[key]))
		h.Write([]byte{0})
	}
	inputKeys := make([]string, 0, len(inputs))
	for key := range inputs {
		inputKeys = append(inputKeys, key)
	}
	sort.Strings(inputKeys)
	for _, key := range inputKeys {
		h.Write([]byte(key))
		h.Write([]byte(inputs[key]))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func targetCacheStateFor(t config.BuildTarget, root string) (targetCacheState, error) {
	state := targetCacheState{Command: t.Cmd, Platform: t.Platform, Dir: t.Dir, Output: t.Output, Env: hashedEnv(t.Env), Inputs: map[string]string{}}
	for _, input := range t.Inputs {
		path := input
		if !filepath.IsAbs(path) {
			base := root
			if t.Dir != "" {
				base = filepath.Join(base, t.Dir)
			}
			path = filepath.Join(base, path)
		}
		hash, err := hashFile(path)
		if err != nil {
			return state, fmt.Errorf("hash build input %q: %w", input, err)
		}
		state.Inputs[filepath.ToSlash(input)] = hash
	}
	return state, nil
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
	path := outputPath(t)
	info, err := os.Stat(path)
	if err != nil {
		return cacheRecord{}, fmt.Errorf("build target %q did not produce declared output %q: %w", t.Name, t.Output, err)
	}
	hash, err := hashFile(path)
	if err != nil {
		return cacheRecord{}, fmt.Errorf("hash build output %q: %w", path, err)
	}
	return cacheRecord{Output: &cachedOutput{Size: info.Size(), SHA256: hash}}, nil
}

func validateCachedOutput(t config.BuildTarget, record cacheRecord) bool {
	if t.Output == "" {
		return true
	}
	if record.Output == nil {
		return false
	}
	path := outputPath(t)
	info, err := os.Stat(path)
	if err != nil || info.Size() != record.Output.Size {
		return false
	}
	hash, err := hashFile(path)
	return err == nil && hash == record.Output.SHA256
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

func rebuildReason(t config.BuildTarget, cacheDir string) (string, targetCacheState, error) {
	state, err := targetCacheStateFor(t, ".")
	if err != nil {
		return "", state, err
	}
	return rebuildReasonWithState(t, cacheDir, state)
}

func rebuildReasonWithState(t config.BuildTarget, cacheDir string, state targetCacheState) (string, targetCacheState, error) {
	if cacheDir == "" {
		cacheDir = filepath.Join(".fe", "cache")
	}
	statePath := targetStatePath(t, cacheDir)
	data, err := os.ReadFile(statePath)
	if errors.Is(err, os.ErrNotExist) {
		return "no previous successful build record", state, nil
	}
	if err != nil {
		return "", state, fmt.Errorf("read build cache state: %w", err)
	}
	var previous targetCacheState
	if err := json.Unmarshal(data, &previous); err != nil {
		return "previous build cache state is invalid", state, nil
	}
	if previous.Command != t.Cmd {
		return "build target command changed (build.targets[].cmd)", state, nil
	}
	if previous.Platform != t.Platform {
		return "target platform changed (build.targets[].platform)", state, nil
	}
	if previous.Dir != t.Dir {
		return "working directory changed (build.targets[].dir)", state, nil
	}
	if previous.Output != t.Output {
		return "declared output changed (build.targets[].output)", state, nil
	}
	if !reflect.DeepEqual(previous.Env, hashedEnv(t.Env)) {
		return "environment overrides changed (build.targets[].env)", state, nil
	}
	keys := make([]string, 0, len(state.Inputs))
	for key := range state.Inputs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if previous.Inputs[key] != state.Inputs[key] {
			return "declared input changed: " + key, state, nil
		}
	}
	for key := range previous.Inputs {
		if _, ok := state.Inputs[key]; !ok {
			return "declared input removed: " + key, state, nil
		}
	}
	return "cached output missing or no valid cache entry", state, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashedEnv(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make(map[string]string, len(env))
	for _, key := range keys {
		h := sha256.Sum256([]byte(key + "=" + env[key]))
		result[key] = hex.EncodeToString(h[:])
	}
	return result
}

func targetStatePath(t config.BuildTarget, cacheDir string) string {
	identity := t.Name
	if identity == "" {
		identity = t.Platform
	}
	if identity == "" {
		identity = t.Cmd
	}
	hash := sha256.Sum256([]byte(identity))
	return filepath.Join(cacheDir, "targets", hex.EncodeToString(hash[:])+".json")
}

func saveTargetCacheState(t config.BuildTarget, cacheDir string, state targetCacheState) error {
	path := targetStatePath(t, cacheDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create target cache state directory: %w", err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write target cache state: %w", err)
	}
	return nil
}

[executed on device: mac.local (effa804b-2506-43be-be11-e66a5653a621)]