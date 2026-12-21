package cmd

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// findPlugin resolves a Git-style Fe plugin named fe-<name> on PATH.
func findPlugin(name, pathValue string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\\`) {
		return "", nil
	}
	for _, dir := range filepath.SplitList(pathValue) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, "fe-"+name)
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() && info.Mode()&0111 != 0 {
			return candidate, nil
		}
	}
	return "", nil
}

// runPlugin returns found=false when no executable plugin matches. Otherwise
// it forwards argv and stdio and returns the plugin's process exit code.
func runPlugin(name string, args []string, pathValue string, stdin io.Reader, stdout, stderr io.Writer) (found bool, code int, err error) {
	path, err := findPlugin(name, pathValue)
	if err != nil || path == "" {
		return false, 0, err
	}
	command := exec.Command(path, args...)
	command.Stdin, command.Stdout, command.Stderr = stdin, stdout, stderr
	err = command.Run()
	if err == nil {
		return true, 0, nil
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return true, exit.ExitCode(), nil
	}
	return true, 1, fmt.Errorf("run Fe plugin %q: %w", name, err)
}

func discoveredPlugins(pathValue string) []string {
	seen := map[string]bool{}
	for _, dir := range filepath.SplitList(pathValue) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.IsDir() && strings.HasPrefix(name, "fe-") && len(name) > 3 {
				info, err := entry.Info()
				if err == nil && info.Mode()&0111 != 0 {
					seen[strings.TrimPrefix(name, "fe-")] = true
				}
			}
		}
	}
	plugins := make([]string, 0, len(seen))
	for name := range seen {
		plugins = append(plugins, name)
	}
	sort.Strings(plugins)
	return plugins
}

func pluginHelpFooter() string {
	plugins := discoveredPlugins(os.Getenv("PATH"))
	if len(plugins) == 0 {
		return ""
	}
	return "\n\nPATH plugins (fe-<name>): " + strings.Join(plugins, ", ")
}

[executed on device: mac.local (effa804b-2506-43be-be11-e66a5653a621)]