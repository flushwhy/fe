package preflight

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/flushwhy/fe/internal/config"
)

func TestPortabilityFindsAbsolutePathsMissingIgnoresAndBrokenHooks(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("user-data/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Build: config.BuildConfig{OutputDir: "build", Targets: []config.BuildTarget{{Dir: "/Users/dev/project", Inputs: []string{"/tmp/input"}}}}, Hooks: config.HooksConfig{PreBuild: []string{"missing-fe-hook --check"}}}
	results := Portability(cfg, root)
	found := map[string]bool{}
	for _, result := range results {
		if !result.OK {
			found[result.Name] = true
		}
	}
	for _, name := range []string{"portable path: build.targets[0].dir", "portable path: build.targets[0].inputs[0]", ".gitignore: .fe/cache/", ".gitignore: build/", "hooks.pre_build[0]"} {
		if !found[name] {
			t.Errorf("expected portability issue %q, got %#v", name, results)
		}
	}
}

func TestPortabilityAcceptsRelativePathsAndCompleteIgnoreEntries(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("build/\n.fe/cache/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Build: config.BuildConfig{OutputDir: "build", Targets: []config.BuildTarget{{Dir: ".", Inputs: []string{"src/main.go"}}}}}
	for _, result := range Portability(cfg, root) {
		if !result.OK {
			t.Errorf("unexpected issue: %#v", result)
		}
	}
}

func TestPortabilityRejectsRelativePathTraversal(t *testing.T) {
	cfg := &config.Config{Build: config.BuildConfig{OutputDir: "../../outside"}}
	results := Portability(cfg, t.TempDir())
	for _, result := range results {
		if result.Name == "portable path: build.output_dir" && !result.OK {
			return
		}
	}
	t.Fatalf("expected traversal path to be rejected, got %#v", results)
}
