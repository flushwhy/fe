package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/spf13/cobra"
)

func TestDiscoverCheckTasksDetectsGoProject(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/test\n\ngo 1.25\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main() {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tasks, _, err := discoverCheckTasks(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) == 0 || tasks[0].name != "go vet ./..." {
		t.Fatalf("expected Go vet task, got %#v", tasks)
	}
}

func TestDiscoverCheckTasksSkipsGeneratedDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "node_modules"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "node_modules", "ignored.js"), []byte(""), 0600); err != nil {
		t.Fatal(err)
	}
	tasks, skipped, err := discoverCheckTasks(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 || len(skipped) != 0 {
		t.Fatalf("generated files should not trigger checks: tasks=%#v skipped=%#v", tasks, skipped)
	}
}

func TestFindCompileCommands(t *testing.T) {
	root := t.TempDir()
	build := filepath.Join(root, "build")
	if err := os.Mkdir(build, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(build, "compile_commands.json"), []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := findCompileCommands(root); got != build {
		t.Fatalf("findCompileCommands() = %q, want %q", got, build)
	}
}

func TestAnalyzerFailureDetailReportsExitCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX test process")
	}
	err := exec.Command("sh", "-c", "exit 12").Run()
	if err == nil {
		t.Fatal("expected analyzer process to fail")
	}
	got := analyzerFailureDetail("go vet ./...", err)
	if !strings.Contains(got, "go vet ./...") || !strings.Contains(got, "exited with code 12") {
		t.Fatalf("analyzerFailureDetail() = %q, want task and exit code", got)
	}
}

func TestAnalyzerFailureDetailExplainsStartFailure(t *testing.T) {
	got := analyzerFailureDetail("ruff check .", errors.New("executable not found"))
	if !strings.Contains(got, "ruff check .") || !strings.Contains(got, "could not start") {
		t.Fatalf("analyzerFailureDetail() = %q, want task and start-failure context", got)
	}
}

func TestRunProjectCheckJSONReportsDetectedAndConfiguredSources(t *testing.T) {
	for _, tc := range []struct{ source, marker string }{{"detected", "go.mod"}, {"config", ""}} {
		t.Run(tc.source, func(t *testing.T) {
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			var output, stderr bytes.Buffer
			cmd := &cobra.Command{}
			cmd.SetOut(&output)
			cmd.SetErr(&stderr)
			if err := runProjectCheck(cmd, tc.source, tc.marker, "go", []string{"test", "./..."}, true, true); err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(output.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got["check_source"] != tc.source || got["detected_command"] != "go test ./..." {
				t.Fatalf("unexpected JSON: %#v", got)
			}
		})
	}
}

func TestCheckUsesExplicitConfigInsteadOfAutoDetection(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, ".fe.yaml")
	if err := os.WriteFile(configPath, []byte("check:\n  command: go\n  args: [version]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/demo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Chdir(root)
	viper.Reset()
	cfgFile = ""
	_ = rootCmd.PersistentFlags().Lookup("config").Value.Set("")
	_ = checkCmd.Flags().Set("dry-run", "false")
	_ = checkCmd.Flags().Set("json", "false")
	t.Cleanup(func() {
		rootCmd.SetOut(os.Stdout)
		rootCmd.SetErr(os.Stderr)
		rootCmd.SetArgs(nil)
		_ = checkCmd.Flags().Set("dry-run", "false")
		_ = checkCmd.Flags().Set("json", "false")
		cfgFile = ""
		_ = rootCmd.PersistentFlags().Lookup("config").Value.Set("")
		viper.Reset()
	})
	var output, stderr bytes.Buffer
	rootCmd.SetOut(&output)
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs([]string{"check", "--dry-run", "--json"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("check: %v; stderr=%s", err, stderr.String())
	}
	var got map[string]any
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["check_source"] != "config" || got["detected_command"] != "go version" {
		t.Fatalf("configured check was not preserved: %#v", got)
	}
}

func TestDetectedCheckInvocationUsesExplicitAllowlist(t *testing.T) {
	tests := []struct {
		tool string
		want string
	}{
		{"go", "go test ./..."},
		{"cargo", "cargo test"},
		{"zig", "zig build test"},
		{"dune", "dune runtest"},
		{"npm", "npm test"},
		{"pnpm", "pnpm test"},
		{"yarn", "yarn test"},
		{"make", "make test"},
	}
	for _, tc := range tests {
		command, args, ok := detectedCheckInvocation(tc.tool)
		if !ok || strings.Join(append([]string{command}, args...), " ") != tc.want {
			t.Errorf("detectedCheckInvocation(%q) = %q %v, %v; want %q", tc.tool, command, args, ok, tc.want)
		}
	}
	if _, _, ok := detectedCheckInvocation("sh -c 'echo unsafe'"); ok {
		t.Fatal("unexpected command accepted by detected-tool allowlist")
	}
}
