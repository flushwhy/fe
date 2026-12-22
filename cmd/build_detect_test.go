package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flushwhy/fe/internal/build"
	"github.com/flushwhy/fe/internal/config"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func TestShouldDetectBuildOnlyWithoutExplicitConfigurationOrSelectors(t *testing.T) {
	base := &config.Config{}
	if !shouldDetectBuild(base, "", "") {
		t.Fatal("expected fallback with no build config")
	}
	base.Build.Targets = []config.BuildTarget{{Platform: "linux-x64", Cmd: "make"}}
	if shouldDetectBuild(base, "", "") {
		t.Fatal("explicit build target must take precedence")
	}
	base.Build.Targets = nil
	base.Build.Container.Command = "make"
	if shouldDetectBuild(base, "", "") {
		t.Fatal("explicit container build command must take precedence")
	}
	base.Build.Container.Command = ""
	if shouldDetectBuild(base, "missing", "") {
		t.Fatal("--target must disable fallback")
	}
	if shouldDetectBuild(base, "", "linux-x64") {
		t.Fatal("--platform must retain configured-target behavior")
	}
}

func TestRunDetectedBuildDryRunDoesNotExecute(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, "executed")
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(bin, "fe-test-detected")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	var output bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&output)
	cmd.SetErr(&bytes.Buffer{})
	cfg := &config.Config{}
	err := runDetectedBuild(cmd, cfg, &build.Detection{File: "go.mod", Command: "fe-test-detected", Args: []string{"build"}}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("dry-run executed detected command; stat error=%v", err)
	}
	if !strings.Contains(output.String(), "Detected go.mod -> fe-test-detected build") {
		t.Fatalf("missing detection transparency: %q", output.String())
	}
}

func TestRunDetectedBuildJSONIncludesSourceAndCommand(t *testing.T) {
	var output, stderr bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&output)
	cmd.SetErr(&stderr)
	cfg := &config.Config{}
	err := runDetectedBuild(cmd, cfg, &build.Detection{File: "go.mod", Command: "go", Args: []string{"build", "./..."}}, true, true)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", output.String(), err)
	}
	if got["build_source"] != "detected" || got["detected_command"] != "go build ./..." || got["dry_run"] != true {
		t.Fatalf("unexpected JSON envelope: %#v", got)
	}
	if !strings.Contains(stderr.String(), "Detected go.mod -> go build ./...") {
		t.Fatalf("missing stderr detection line: %q", stderr.String())
	}
}

func TestRunDetectedBuildJSONRejectsExecution(t *testing.T) {
	cmd := &cobra.Command{}
	if err := runDetectedBuild(cmd, &config.Config{}, &build.Detection{File: "go.mod", Command: "go", Args: []string{"build"}}, false, true); err == nil || !strings.Contains(err.Error(), "combine it with --dry-run") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunDetectedBuildWarnsAboutOtherMatches(t *testing.T) {
	var output bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&output)
	cmd.SetErr(&bytes.Buffer{})
	got := &build.Detection{File: "Makefile", Command: "make", Matches: []string{"Makefile", "go.mod", "Cargo.toml"}}
	if err := runDetectedBuild(cmd, &config.Config{}, got, true, false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Other root build files also match: go.mod, Cargo.toml", "Setting build: in .fe.yaml pins the build command", "Detected Makefile -> make"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("output missing %q: %s", want, output.String())
		}
	}
}

func TestBuildJSONConfiguredSourceRemainsConfig(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, ".fe.yaml")
	contents := "build:\n  targets:\n    - platform: test\n      cmd: \\\"echo configured\\\"\n"
	if err := os.WriteFile(configPath, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	viper.Reset()
	cfgFile = ""
	t.Cleanup(func() {
		cfgFile = ""
		_ = rootCmd.PersistentFlags().Lookup("config").Value.Set("")
		rootCmd.SetOut(os.Stdout)
		rootCmd.SetErr(os.Stderr)
		viper.Reset()
	})
	var output, stderr bytes.Buffer
	rootCmd.SetOut(&output)
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs([]string{"build", "--config", configPath, "--dry-run", "--json"})
	err := rootCmd.Execute()
	if err != nil {
		t.Fatalf("build command: %v; stderr=%s", err, stderr.String())
	}
	var got map[string]any
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", output.String(), err)
	}
	if got["build_source"] != "config" || got["detected_command"] != "" {
		t.Fatalf("unexpected JSON source fields: %#v", got)
	}
	if _, ok := got["targets"]; !ok {
		t.Fatalf("existing targets envelope field missing: %#v", got)
	}
}

func TestBuildMissingTargetDoesNotFallBackToDetectedBuild(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/demo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	viper.Reset()
	cfgFile = ""
	_ = rootCmd.PersistentFlags().Lookup("config").Value.Set("")
	_ = buildCmd.Flags().Set("target", "")
	_ = buildCmd.Flags().Set("platform", "")
	_ = buildCmd.Flags().Set("dry-run", "false")
	_ = buildCmd.Flags().Set("json", "false")
	t.Cleanup(func() {
		rootCmd.SetOut(os.Stdout)
		rootCmd.SetErr(os.Stderr)
		rootCmd.SetArgs(nil)
		_ = buildCmd.Flags().Set("target", "")
		_ = buildCmd.Flags().Set("platform", "")
		_ = buildCmd.Flags().Set("dry-run", "false")
		_ = buildCmd.Flags().Set("json", "false")
		viper.Reset()
	})
	var output, stderr bytes.Buffer
	rootCmd.SetOut(&output)
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs([]string{"build", "--target", "missing"})
	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), `no build target named "missing"`) {
		t.Fatalf("expected existing missing-target error, got %v", err)
	}
	if strings.Contains(output.String(), "Detected go.mod") {
		t.Fatalf("unexpected fallback output: %s", output.String())
	}
}

func TestBuildAutoDetectDryRunJSONUsesDetectedCommandWithoutExecuting(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/demo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, ".fe.yaml")
	if err := os.WriteFile(configPath, []byte("build: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "executed")
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Chdir(root)
	viper.Reset()
	cfgFile = ""
	_ = rootCmd.PersistentFlags().Lookup("config").Value.Set("")
	_ = buildCmd.Flags().Set("target", "")
	_ = buildCmd.Flags().Set("platform", "")
	_ = buildCmd.Flags().Set("dry-run", "false")
	_ = buildCmd.Flags().Set("json", "false")
	t.Cleanup(func() {
		cfgFile = ""
		_ = rootCmd.PersistentFlags().Lookup("config").Value.Set("")
		rootCmd.SetOut(os.Stdout)
		rootCmd.SetErr(os.Stderr)
		rootCmd.SetArgs(nil)
		_ = buildCmd.Flags().Set("target", "")
		_ = buildCmd.Flags().Set("platform", "")
		_ = buildCmd.Flags().Set("dry-run", "false")
		_ = buildCmd.Flags().Set("json", "false")
		viper.Reset()
	})
	var output, stderr bytes.Buffer
	rootCmd.SetOut(&output)
	rootCmd.SetErr(&stderr)
	rootCmd.SetArgs([]string{"build", "--config", configPath, "--dry-run", "--json"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", output.String(), err)
	}
	if got["build_source"] != "detected" || got["detected_command"] != "go build ./..." {
		t.Fatalf("unexpected detected JSON: %#v", got)
	}
	if !strings.Contains(stderr.String(), "Detected go.mod -> go build ./...") {
		t.Fatalf("missing detection log: %q", stderr.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("dry-run executed detected command; stat error=%v", err)
	}
}
