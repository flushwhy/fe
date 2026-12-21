package inspect

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxPythonMetadataBytes = 64 * 1024

// Project describes one project ecosystem recognized from files on disk.
type Project struct {
	Type    string   `json:"type"`
	Markers []string `json:"markers"`
}

// BuildSuggestion is a conventional local build command. Suggestions are
// informational and are never executed by inspection.
type BuildSuggestion struct {
	ProjectType string   `json:"project_type"`
	Command     string   `json:"command"`
	Args        []string `json:"args"`
	Reason      string   `json:"reason"`
}

// Report is the result of inspecting a project directory.
type Report struct {
	Root        string            `json:"root"`
	Projects    []Project         `json:"projects"`
	Suggestions []BuildSuggestion `json:"suggestions"`
}

// Inspect detects common project types without executing project code.
func Inspect(root string) (*Report, error) {
	if root == "" {
		root = "."
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve project path: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("access project path %q: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("project path %q is not a directory", root)
	}

	markers := map[string][]string{}
	add := func(kind, path string) {
		markers[kind] = append(markers[kind], filepath.ToSlash(path))
	}

	err = filepath.WalkDir(abs, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == abs {
			return nil
		}
		rel, err := filepath.Rel(abs, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", ".fe", ".venv", "venv", "node_modules", "vendor", "build", "builds", "dist", "__pycache__", ".idea", ".vscode":
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}

		reported := false
		switch entry.Name() {
		case "go.mod":
			add("Go", rel)
			reported = true
		case "Cargo.toml":
			add("Rust", rel)
			reported = true
		case "pyproject.toml", "requirements.txt", "Pipfile", "setup.py":
			add("Python", rel)
			reported = true
		case "package.json":
			add("Node.js", rel)
			reported = true
		case "CMakeLists.txt", "Makefile":
			add("C/C++", rel)
			reported = true
		case "xmake.lua":
			add("Xmake", rel)
			reported = true
		case "project.godot":
			add("Godot", rel)
			reported = true
		case "blender_manifest.toml":
			add("Blender add-on", rel)
			reported = true
		case "engine.json":
			add("O3DE", rel)
			reported = true
		}
		if reported {
			return nil
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".rockspec") || strings.EqualFold(filepath.Ext(entry.Name()), ".lua") {
			add("Lua", rel)
			return nil
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".py") {
			legacy, err := hasBlenderMetadata(path)
			if err != nil {
				return fmt.Errorf("inspect %s: %w", rel, err)
			}
			if legacy {
				add("Blender add-on", rel)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan project: %w", err)
	}

	types := make([]string, 0, len(markers))
	for kind := range markers {
		types = append(types, kind)
	}
	sort.Strings(types)

	report := &Report{Root: abs}
	for _, kind := range types {
		sort.Strings(markers[kind])
		project := Project{Type: kind, Markers: markers[kind]}
		report.Projects = append(report.Projects, project)
		report.Suggestions = append(report.Suggestions, suggestBuild(project)...)
	}
	return report, nil
}

// suggestBuild only suggests commands when a recognized manifest is at the
// inspected root and the ecosystem has a stable, low-assumption build command.
func suggestBuild(project Project) []BuildSuggestion {
	rootManifest := false
	for _, marker := range project.Markers {
		if filepath.Dir(filepath.FromSlash(marker)) == "." {
			rootManifest = true
			break
		}
	}
	if !rootManifest {
		return nil
	}

	switch project.Type {
	case "Go":
		return []BuildSuggestion{{
			ProjectType: "Go",
			Command:     "go",
			Args:        []string{"build", "./..."},
			Reason:      "compiles all Go packages in the module; it does not guarantee a distributable executable",
		}}
	case "Xmake":
		return []BuildSuggestion{{ProjectType: "Xmake", Command: "xmake", Args: []string{"build"}, Reason: "builds the default target using the project's Xmake configuration"}}
	case "Rust":
		return []BuildSuggestion{{
			ProjectType: "Rust",
			Command:     "cargo",
			Args:        []string{"build", "--release"},
			Reason:      "builds the release profile; binary output depends on the crate type",
		}}
	default:
		return nil
	}
}

func hasBlenderMetadata(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	reader := bufio.NewReader(io.LimitReader(file, maxPythonMetadataBytes))
	for {
		line, err := reader.ReadString('\n')
		if strings.Contains(line, "bl_info") {
			return true, nil
		}
		if err != nil {
			return false, nil
		}
	}
}
