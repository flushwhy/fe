package build

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Detection describes a root-level conventional build command. Args are kept
// separate so callers can execute the command without shell parsing.
type Detection struct {
	File    string
	Command string
	Args    []string
	Matches []string
}

// DetectBuildCommand checks only project-root markers, in a stable priority
// order. It never searches nested directories or evaluates manifest content.
func DetectBuildCommand(root string) (*Detection, error) {
	if root == "" {
		root = "."
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve project root: %w", err)
	}

	present := make(map[string]bool)
	for _, name := range []string{"Makefile", "GNUmakefile", "CMakeLists.txt", "build.zig", "Cargo.toml", "go.mod", "dune-project", "package.json"} {
		info, statErr := os.Lstat(filepath.Join(abs, name))
		if statErr == nil && info.Mode().IsRegular() {
			present[name] = true
		} else if statErr != nil && !os.IsNotExist(statErr) {
			return nil, fmt.Errorf("inspect build marker %q: %w", name, statErr)
		}
	}

	packageBuild := false
	if present["package.json"] {
		data, readErr := os.ReadFile(filepath.Join(abs, "package.json"))
		if readErr != nil {
			return nil, fmt.Errorf("read package.json: %w", readErr)
		}
		var manifest struct {
			Scripts map[string]json.RawMessage `json:"scripts"`
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			return nil, fmt.Errorf("parse package.json: %w", err)
		}
		var script string
		if raw := manifest.Scripts["build"]; len(raw) > 0 {
			_ = json.Unmarshal(raw, &script)
		}
		packageBuild = strings.TrimSpace(script) != ""
		if !packageBuild {
			delete(present, "package.json")
		}
	}

	priority := []string{"Makefile", "GNUmakefile", "CMakeLists.txt", "build.zig", "Cargo.toml", "go.mod", "dune-project", "package.json"}
	matches := make([]string, 0, len(present))
	for _, name := range priority {
		if present[name] {
			matches = append(matches, name)
		}
	}
	if len(matches) == 0 {
		return nil, nil
	}

	file := matches[0]
	command := ""
	var args []string
	switch file {
	case "Makefile", "GNUmakefile":
		command = "make"
	case "CMakeLists.txt":
		info, statErr := os.Stat(filepath.Join(abs, "build"))
		if statErr != nil || !info.IsDir() {
			return nil, fmt.Errorf("detected CMakeLists.txt, but the build/ directory is missing; configure the project first (for example, cmake -S . -B build) or define an explicit build: command in .fe.yaml")
		}
		command, args = "cmake", []string{"--build", "build"}
	case "build.zig":
		command, args = "zig", []string{"build"}
	case "Cargo.toml":
		command, args = "cargo", []string{"build"}
	case "go.mod":
		command, args = "go", []string{"build", "./..."}
	case "dune-project":
		command, args = "dune", []string{"build"}
	case "package.json":
		command, args = "npm", []string{"run", "build"}
		if _, err := os.Stat(filepath.Join(abs, "pnpm-lock.yaml")); err == nil {
			command = "pnpm"
		} else if _, err := os.Stat(filepath.Join(abs, "yarn.lock")); err == nil {
			command = "yarn"
			args = []string{"run", "build"}
		}
	}

	if _, err := exec.LookPath(command); err != nil {
		return nil, fmt.Errorf("detected %s, but %q is not available on PATH; install %s or add it to PATH", file, command, command)
	}
	return &Detection{File: file, Command: command, Args: args, Matches: matches}, nil
}
