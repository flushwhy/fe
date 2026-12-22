package build

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func setupDetectorProject(t *testing.T, files ...string) string {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"make", "cmake", "zig", "cargo", "go", "dune", "npm", "pnpm", "yarn"} {
		path := filepath.Join(bin, tool)
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	for i := 0; i+1 < len(files); i += 2 {
		path := filepath.Join(root, files[i])
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(files[i+1]), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDetectBuildCommandPriority(t *testing.T) {
	tests := []struct {
		file, content, command string
		args                   []string
	}{
		{"Makefile", "all:\n", "make", nil},
		{"GNUmakefile", "all:\n", "make", nil},
		{"CMakeLists.txt", "project(demo)\n", "cmake", []string{"--build", "build"}},
		{"build.zig", "pub fn build(b: *std.Build) void {}\n", "zig", []string{"build"}},
		{"Cargo.toml", "[package]\n", "cargo", []string{"build"}},
		{"go.mod", "module example.test/demo\n", "go", []string{"build", "./..."}},
		{"dune-project", "(lang dune 3.0)\n", "dune", []string{"build"}},
		{"package.json", `{"scripts":{"build":"vite build"}}`, "npm", []string{"run", "build"}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			root := setupDetectorProject(t, tt.file, tt.content)
			if tt.file == "CMakeLists.txt" {
				if err := os.Mkdir(filepath.Join(root, "build"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			got, err := DetectBuildCommand(root)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || got.File != tt.file || got.Command != tt.command || !reflect.DeepEqual(got.Args, tt.args) {
				t.Fatalf("got %#v, want %s %v", got, tt.command, tt.args)
			}
		})
	}
}

func TestDetectBuildCommandDeterministicPriorityAndRootOnly(t *testing.T) {
	root := setupDetectorProject(t, "go.mod", "module example.test/demo", "Cargo.toml", "[package]", "nested/Makefile", "all:")
	got, err := DetectBuildCommand(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.File != "Cargo.toml" || !reflect.DeepEqual(got.Matches, []string{"Cargo.toml", "go.mod"}) {
		t.Fatalf("unexpected detection: %#v", got)
	}
}

func TestDetectBuildCommandReportsAllRootMatches(t *testing.T) {
	root := setupDetectorProject(t, "Makefile", "all:\n", "go.mod", "module example.test/demo")
	got, err := DetectBuildCommand(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.File != "Makefile" || !reflect.DeepEqual(got.Matches, []string{"Makefile", "go.mod"}) {
		t.Fatalf("unexpected tie break: %#v", got)
	}
}

func TestDetectBuildCommandSkipsPackageWithoutBuildScript(t *testing.T) {
	root := setupDetectorProject(t, "package.json", `{"scripts":{"test":"vitest"}}`)
	got, err := DetectBuildCommand(root)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("unexpected detection: %#v", got)
	}
}

func TestDetectBuildCommandPackageManagerLockfiles(t *testing.T) {
	for _, tc := range []struct{ lock, command string }{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}} {
		t.Run(tc.command, func(t *testing.T) {
			root := setupDetectorProject(t, "package.json", `{"scripts":{"build":"unsafe string; ignored"}}`, tc.lock, "")
			got, err := DetectBuildCommand(root)
			if err != nil {
				t.Fatal(err)
			}
			if got.Command != tc.command || !reflect.DeepEqual(got.Args, []string{"run", "build"}) {
				t.Fatalf("unexpected command: %#v", got)
			}
		})
	}
}

func TestDetectBuildCommandCMakeRequiresConfiguredBuildDirectory(t *testing.T) {
	root := setupDetectorProject(t, "CMakeLists.txt", "project(demo)")
	_, err := DetectBuildCommand(root)
	if err == nil || !strings.Contains(err.Error(), "configure the project first") {
		t.Fatalf("expected configure guidance, got %v", err)
	}
}

func TestDetectBuildCommandMissingToolIsActionable(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	_, err := DetectBuildCommand(root)
	if err == nil || !strings.Contains(err.Error(), `"go" is not available on PATH`) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDetectBuildCommandEmptyPATHDoesNotSearchCurrentDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	if _, err := DetectBuildCommand(root); err == nil {
		t.Fatal("expected missing-tool error with empty PATH")
	}
}

func TestRootMarkerPathRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"../outside", "nested/Makefile", "."} {
		if _, err := rootMarkerPath(root, name); err == nil {
			t.Errorf("expected root marker %q to be rejected", name)
		}
	}
	got, err := rootMarkerPath(root, "go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(root, "go.mod") {
		t.Fatalf("unexpected marker path %q", got)
	}
}

func TestDetectCheckCommandRootMarkers(t *testing.T) {
	tests := []struct {
		name, file, content, command string
		args                         []string
	}{
		{"go", "go.mod", "module example.test/demo", "go", []string{"test", "./..."}},
		{"cargo", "Cargo.toml", "[package]", "cargo", []string{"test"}},
		{"zig", "build.zig", "pub fn build(b: *std.Build) void {}", "zig", []string{"build", "test"}},
		{"dune", "dune-project", "(lang dune 3.0)", "dune", []string{"runtest"}},
		{"npm", "package.json", `{"scripts":{"test":"vitest run"}}`, "npm", []string{"test"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupDetectorProject(t, tt.file, tt.content)
			got, err := DetectCheckCommand(root)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || got.File != tt.file || got.Command != tt.command || !reflect.DeepEqual(got.Args, tt.args) {
				t.Fatalf("got %#v, want %s %v", got, tt.command, tt.args)
			}
		})
	}
}

func TestDetectCheckCommandIgnoresNPMPlaceholderAndMissingTestTarget(t *testing.T) {
	for _, content := range []string{`{"scripts":{"test":"echo Error: no test specified && exit 1"}}`, `{"scripts":{"build":"vite"}}`} {
		root := setupDetectorProject(t, "package.json", content)
		got, err := DetectCheckCommand(root)
		if err != nil {
			t.Fatal(err)
		}
		if got != nil {
			t.Fatalf("unexpected check detection: %#v", got)
		}
	}
}

func TestDetectCheckCommandUsesPackageManagerLockfile(t *testing.T) {
	for _, tc := range []struct{ lock, command string }{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}} {
		root := setupDetectorProject(t, "package.json", `{"scripts":{"test":"vitest"}}`, tc.lock, "")
		got, err := DetectCheckCommand(root)
		if err != nil {
			t.Fatal(err)
		}
		if got.Command != tc.command || !reflect.DeepEqual(got.Args, []string{"test"}) {
			t.Fatalf("unexpected detection: %#v", got)
		}
	}
}

func TestDetectCheckCommandMakeRequiresTestTarget(t *testing.T) {
	for _, tc := range []struct {
		content string
		want    bool
	}{{"all:\n", false}, {".PHONY: test\ntest:\n\t@echo ok\n", true}} {
		root := setupDetectorProject(t, "Makefile", tc.content)
		got, err := DetectCheckCommand(root)
		if err != nil {
			t.Fatal(err)
		}
		if (got != nil) != tc.want {
			t.Fatalf("content %q: got %#v", tc.content, got)
		}
	}
}

func TestDetectPackageOutputDirectoryUsesRootEcosystemWithoutToolRequirement(t *testing.T) {
	for _, tc := range []struct{ marker, directory string }{{"build.zig", "zig-out/bin"}, {"Cargo.toml", "target/release"}, {"package.json", "dist"}, {"go.mod", "bin"}} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, tc.marker), []byte("marker"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", t.TempDir())
		marker, directory, err := DetectPackageOutputDirectory(root)
		if err != nil {
			t.Fatal(err)
		}
		if marker != tc.marker || directory != tc.directory {
			t.Fatalf("got %q %q, want %q %q", marker, directory, tc.marker, tc.directory)
		}
	}
}

func TestDetectCheckCommandSupportsGNUmakefile(t *testing.T) {
	root := setupDetectorProject(t, "GNUmakefile", "test:\n\t@echo ok\n")
	got, err := DetectCheckCommand(root)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.File != "GNUmakefile" || got.Command != "make" || !reflect.DeepEqual(got.Args, []string{"test"}) {
		t.Fatalf("unexpected detection: %#v", got)
	}
}

func TestDetectCheckCommandMissingToolIsActionable(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/demo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	_, err := DetectCheckCommand(root)
	if err == nil || !strings.Contains(err.Error(), `"go" is not available on PATH`) {
		t.Fatalf("unexpected error: %v", err)
	}
}
