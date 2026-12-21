package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/flushwhy/fe/internal/config"
	"github.com/spf13/viper"
)

func TestWatchDirIgnored(t *testing.T) {
	for _, name := range []string{".git", "build", "node_modules"} {
		if !watchDirIgnored(name, nil) {
			t.Errorf("expected default directory %q to be ignored", name)
		}
	}
	if !watchDirIgnored("Generated", []string{"generated"}) {
		t.Fatal("custom ignored directory names should be case-insensitive")
	}
	if watchDirIgnored("src", []string{"generated"}) {
		t.Fatal("unexpectedly ignored src")
	}
}

func TestWatchIgnoreDirPositionalValues(t *testing.T) {
	cmd := watchCmd
	if err := cmd.Args(cmd, []string{"cache"}); err == nil {
		t.Fatal("expected positional directory names without --ignore-dir to fail")
	}
	if err := cmd.Flags().Set("ignore-dir", "generated"); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Args(cmd, []string{"generated", "cache"}); err != nil {
		t.Fatalf("expected positional directory names with --ignore-dir to be accepted: %v", err)
	}
}

func TestMatchesDeclaredBuildInput(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "src", "main.c")
	if err := os.MkdirAll(filepath.Dir(input), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, []byte("int main(void){}"), 0o644); err != nil {
		t.Fatal(err)
	}
	targets := []config.BuildTarget{{Dir: ".", Inputs: []string{"src/main.c"}}}
	if !matchesDeclaredBuildInput(root, input, targets) {
		t.Fatal("declared input change was not matched")
	}
	if matchesDeclaredBuildInput(root, filepath.Join(root, "README.md"), targets) {
		t.Fatal("unrelated file was treated as a declared input")
	}
}

func TestDetectWatchWorkspaceRecognizesFeConfig(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".fe.yaml"), []byte("build:\\n  targets: []\\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	found, kind, err := detectWatchWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	if found != root || kind != "Fe project" {
		t.Fatalf("unexpected workspace: %q %q", found, kind)
	}
}

func TestWatchPathIgnoresNestedOutputDirectory(t *testing.T) {
	root := t.TempDir()
	output := filepath.Join(root, "dist", "linux")
	if !watchPathIgnored(root, output, []string{"dist/linux"}) {
		t.Fatal("expected nested output directory to be ignored")
	}
	if !watchPathIgnored(root, filepath.Join(output, "app"), []string{"dist/linux"}) {
		t.Fatal("expected files under nested output directory to be ignored")
	}
	if watchPathIgnored(root, filepath.Join(root, "dist", "windows"), []string{"dist/linux"}) {
		t.Fatal("unexpectedly ignored sibling output directory")
	}
}

func TestWatchPathLoadsConfigFromResolvedWorkspaceRoot(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".fe.yaml"), []byte("build:\n  output_dir: dist/linux\n  targets: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "nested", "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, kind, err := detectWatchWorkspace(filepath.Join(root, "nested", "src"))
	if err != nil {
		t.Fatal(err)
	}
	if resolved != root || kind != "Fe project" {
		t.Fatalf("unexpected workspace: %q %q", resolved, kind)
	}
	cfg, err := loadWatchProjectConfig(resolved)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Build.OutputDir != "dist/linux" {
		t.Fatalf("loaded config from wrong directory: %#v", cfg.Build)
	}
}
