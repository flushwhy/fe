package preflight

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/flushwhy/fe/internal/build"
	"github.com/flushwhy/fe/internal/config"
)

type Result struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

func Run(cfg config.PreflightConfig, stage, root string) ([]Result, error) {
	if root == "" {
		root = "."
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve project directory: %w", err)
	}
	results := make([]Result, 0)
	if cfg.Detect {
		results = append(results, detectPython(root)...)
		results = append(results, detectLua(root)...)
	}
	for _, check := range cfg.Checks {
		if check.Stage != "" && check.Stage != stage && stage != "all" && stage != "release" {
			continue
		}
		name := check.Name
		if name == "" {
			name = check.Command
		}
		if name == "" {
			name = "unnamed check"
		}
		if check.Command == "" {
			results = append(results, Result{Name: name, OK: false, Message: "no command configured", Fix: check.Fix})
			continue
		}
		bin, err := exec.LookPath(check.Command)
		if err != nil {
			results = append(results, Result{Name: check.Name, OK: false, Message: fmt.Sprintf("%q is not installed or not in PATH", check.Command), Fix: check.Fix})
			continue
		}
		run := exec.Command(bin, check.Args...)
		run.Dir = root
		output, err := run.CombinedOutput()
		message := strings.TrimSpace(string(output))
		if err != nil {
			if message == "" {
				message = err.Error()
			}
			results = append(results, Result{Name: check.Name, OK: false, Message: message, Fix: check.Fix})
			continue
		}
		if message == "" {
			message = "command succeeded"
		}
		results = append(results, Result{Name: name, OK: true, Message: message})
	}
	return results, nil
}

func detectPython(root string) []Result {
	if !hasAny(root, ".py", "pyproject.toml", "requirements.txt", "Pipfile", "setup.py") {
		return nil
	}
	for _, name := range []string{"python3", "python"} {
		if path, err := exec.LookPath(name); err == nil {
			return []Result{{Name: "Python", OK: true, Message: path}}
		}
	}
	return []Result{{Name: "Python", OK: false, Message: "Python project detected, but no Python interpreter was found", Fix: "Install Python 3 from https://www.python.org/downloads/ or your OS package manager"}}
}

func detectLua(root string) []Result {
	if !hasAny(root, ".lua", ".rockspec") {
		return nil
	}
	for _, name := range []string{"lua", "luajit"} {
		if path, err := exec.LookPath(name); err == nil {
			return []Result{{Name: "Lua", OK: true, Message: path}}
		}
	}
	return []Result{{Name: "Lua", OK: false, Message: "Lua project detected, but neither lua nor luajit was found", Fix: "Install Lua or LuaJIT using your OS package manager; install LuaRocks if the project has a .rockspec"}}
}

func hasAny(root string, extensions ...string) bool {
	found := false
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && ignoredDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		for _, item := range extensions {
			if strings.HasPrefix(item, ".") && strings.EqualFold(filepath.Ext(path), item) || filepath.Base(path) == item {
				found = true
				return filepath.SkipAll
			}
		}
		return nil
	})
	return found
}

func ignoredDir(name string) bool {
	switch name {
	case ".git", ".fe", "build", "dist", "vendor", "node_modules", "__pycache__", ".venv", "venv":
		return true
	default:
		return strings.HasPrefix(name, ".")
	}
}

// Portability checks project configuration and local references without
// executing hooks or changing files.
func Portability(cfg *config.Config, root string) []Result {
	if root == "" {
		root = "."
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return []Result{{Name: "project root", OK: false, Message: err.Error()}}
	}
	results := make([]Result, 0)
	checkPath := func(key, value string) {
		if value == "" {
			return
		}
		windowsAbsolute := len(value) > 2 && ((value[1] == ':' && (value[2] == '\\' || value[2] == '/')) || strings.HasPrefix(value, `\\`))
		clean := filepath.Clean(filepath.FromSlash(value))
		if filepath.IsAbs(value) || windowsAbsolute || !filepath.IsLocal(clean) {
			results = append(results, Result{Name: "portable path: " + key, OK: false, Message: fmt.Sprintf("%s must use a project-relative path without traversal: %q", key, value), Fix: "use a project-relative path or an environment variable"})
		}
	}
	checkPath("build.output_dir", cfg.Build.OutputDir)
	for i, target := range cfg.Build.Targets {
		checkPath(fmt.Sprintf("build.targets[%d].dir", i), target.Dir)
		checkPath(fmt.Sprintf("build.targets[%d].output", i), target.Output)
		for j, input := range target.Inputs {
			checkPath(fmt.Sprintf("build.targets[%d].inputs[%d]", i, j), input)
		}
	}
	checkPath("pack.input", cfg.Pack.Input)
	checkPath("pack.output", cfg.Pack.Output)

	ignorePath := filepath.Join(filepath.Clean(abs), filepath.Clean(".gitignore"))
	ignoreRel, ignoreRelErr := filepath.Rel(abs, ignorePath)
	if ignoreRelErr != nil || ignoreRel != ".gitignore" {
		return append(results, Result{Name: ".gitignore", OK: false, Message: "gitignore path escapes the project root"})
	}
	ignoreData, readErr := os.ReadFile(ignorePath)
	ignore := string(ignoreData)
	outputDir := filepath.Clean(filepath.FromSlash(cfg.Build.OutputDir))
	entries := []string{".fe/cache/"}
	if cfg.Build.OutputDir != "" {
		entries = append(entries, strings.TrimSuffix(filepath.ToSlash(outputDir), "/")+"/")
	}
	for _, entry := range entries {
		if entry == "/" {
			continue
		}
		if entry == ".fe/cache/" || cfg.Build.OutputDir != "" {
			if readErr != nil || !gitignoreContains(ignore, entry) {
				results = append(results, Result{Name: ".gitignore: " + entry, OK: false, Message: "required generated-output ignore entry is missing", Fix: "add " + entry + " to .gitignore"})
			}
		}
	}
	for _, item := range config.HookGroups(cfg) {
		group, hooks := item.Name, item.Commands
		for i, hook := range hooks {
			parts, parseErr := build.SplitCommand(hook)
			if parseErr != nil {
				results = append(results, Result{Name: fmt.Sprintf("%s[%d]", group, i), OK: false, Message: parseErr.Error(), Fix: "correct the quoted hook command in .fe.yaml"})
				continue
			}
			if len(parts) == 0 {
				results = append(results, Result{Name: fmt.Sprintf("%s[%d]", group, i), OK: false, Message: "hook command is empty", Fix: "set a valid executable and arguments in .fe.yaml"})
				continue
			}
			command := parts[0]
			_, lookErr := exec.LookPath(command)
			if lookErr != nil && (strings.ContainsAny(command, "/\\") || filepath.IsAbs(command)) {
				candidate := command
				if !filepath.IsAbs(candidate) {
					candidate = filepath.Join(abs, candidate)
				}
				if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
					lookErr = nil
				}
			}
			if lookErr != nil {
				results = append(results, Result{Name: fmt.Sprintf("%s[%d]", group, i), OK: false, Message: fmt.Sprintf("hook executable %q cannot be resolved", command), Fix: "correct the hook command or ensure its executable is on PATH"})
			}
		}
	}
	return results
}

func gitignoreContains(content, entry string) bool {
	entry = path.Clean(strings.TrimSuffix(filepath.ToSlash(entry), "/"))
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		line = path.Clean(strings.TrimPrefix(filepath.ToSlash(line), "/"))
		if line == entry {
			return true
		}
	}
	return false
}
