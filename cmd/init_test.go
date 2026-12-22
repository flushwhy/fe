package cmd

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flushwhy/fe/internal/scaffold"
)

func TestPromptInitLanguageAcceptsNumberAndName(t *testing.T) {
	for _, input := range []string{"2\n", string(scaffold.SupportedLangs[1]) + "\n"} {
		var output bytes.Buffer
		got, err := promptInitLanguage(bufio.NewReader(strings.NewReader(input)), &output)
		if err != nil {
			t.Fatalf("promptInitLanguage(%q): %v", input, err)
		}
		if got != scaffold.SupportedLangs[1] {
			t.Fatalf("promptInitLanguage(%q) = %q, want %q", input, got, scaffold.SupportedLangs[1])
		}
	}
}

func TestPromptProjectNameUsesDefault(t *testing.T) {
	got, err := promptProjectName(bufio.NewReader(strings.NewReader("\n")), &bytes.Buffer{}, "my-project")
	if err != nil {
		t.Fatal(err)
	}
	if got != "my-project" {
		t.Fatalf("promptProjectName() = %q, want my-project", got)
	}
}

func TestPromptProjectNameUsesEnteredValue(t *testing.T) {
	got, err := promptProjectName(bufio.NewReader(strings.NewReader("custom-name\n")), &bytes.Buffer{}, "my-project")
	if err != nil {
		t.Fatal(err)
	}
	if got != "custom-name" {
		t.Fatalf("promptProjectName() = %q, want custom-name", got)
	}
}

func TestInitFromExistingCreatesAndProtectsConfig(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.WriteFile("go.mod", []byte("module example.com/demo\\n\\ngo 1.26\\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) error {
		rootCmd.SetArgs(append([]string{"init"}, args...))
		return rootCmd.Execute()
	}
	if err := run("--from-existing"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(".fe.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "go-build") || !strings.Contains(string(data), "JSON Schema") {
		t.Fatalf("unexpected generated config:\\n%s", data)
	}
	if err := run("--from-existing"); err == nil {
		t.Fatal("expected overwrite refusal")
	}
	if err := os.WriteFile(".fe.yaml", []byte("original: true\\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run("--from-existing", "--force"); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(".fe.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "original: true") || !strings.Contains(string(data), "go-build") {
		t.Fatalf("force did not replace config:\\n%s", data)
	}
}

func TestInitFromExistingSuggestsXmakeBuild(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.WriteFile("xmake.lua", []byte("set_project('sample')\\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rootCmd.SetArgs([]string{"init", "--from-existing"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(".fe.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `cmd: "xmake build"`) {
		t.Fatalf("missing Xmake build target:\\n%s", data)
	}
}

func TestInitDetectDryRunPrintsPinnedConfigWithoutWriting(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.WriteFile("go.mod", []byte("module example.test/detect\n"), 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"go"} {
		if err := os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\nexit 0\n"), 0o500); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	var output bytes.Buffer
	rootCmd.SetOut(&output)
	_ = initCmd.Flags().Set("from-existing", "false")
	_ = initCmd.Flags().Set("template", "")
	_ = initCmd.Flags().Set("detect", "false")
	_ = initCmd.Flags().Set("dry-run", "false")
	rootCmd.SetArgs([]string{"init", "--detect", "--dry-run"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "detected-build") || !strings.Contains(output.String(), `name: "`+filepath.Base(root)+`"`) || !strings.Contains(output.String(), "go build ./...") || !strings.Contains(output.String(), `command: "go"`) || !strings.Contains(output.String(), `- "test"`) || !strings.Contains(output.String(), `- "./..."`) {
		t.Fatalf("unexpected generated YAML: %s", output.String())
	}
	if _, err := os.Stat(".fe.yaml"); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote config: %v", err)
	}
	rootCmd.SetOut(os.Stdout)
	_ = initCmd.Flags().Set("from-existing", "false")
	_ = initCmd.Flags().Set("template", "")
	_ = initCmd.Flags().Set("detect", "false")
	_ = initCmd.Flags().Set("dry-run", "false")
}

func TestWriteDetectedProjectConfigProtectsExistingFiles(t *testing.T) {
	root := t.TempDir()
	path := mustInitTestPath(t, root, ".fe.yaml")
	if err := os.WriteFile(path, []byte("original: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeDetectedProjectConfig(path, "project:\n  name: demo\n", false); err == nil {
		t.Fatal("expected overwrite refusal")
	}
	// #nosec G304 -- path is rooted in t.TempDir and validated by mustInitTestPath.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original: true\n" {
		t.Fatalf("existing config changed: %q", data)
	}
	if err := writeDetectedProjectConfig(path, "project:\n  name: demo\n", true); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestWriteDetectedProjectConfigRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := mustInitTestPath(t, root, "target.yaml")
	if err := os.WriteFile(target, []byte("original: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	link := mustInitTestPath(t, root, ".fe.yaml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := writeDetectedProjectConfig(link, "project:\n  name: demo\n", true); err == nil {
		t.Fatal("expected symlink refusal")
	}
	// #nosec G304 -- target is rooted in t.TempDir and validated by mustInitTestPath.
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original: true\n" {
		t.Fatalf("symlink target changed: %q", data)
	}
}

func mustInitTestPath(t *testing.T, root, relative string) string {
	t.Helper()
	clean := filepath.Clean(relative)
	if !filepath.IsLocal(clean) {
		t.Fatalf("test path %q is not local", relative)
	}
	base, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(base, clean)
	rel, err := filepath.Rel(base, full)
	if err != nil || rel != clean {
		t.Fatalf("test path %q escapes temp root", relative)
	}
	return full
}
