package cmd

import (
	"bufio"
	"bytes"
	"os"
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
	if err := os.WriteFile("go.mod", []byte("module example.com/demo\\n\\ngo 1.26\\n"), 0644); err != nil {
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
	if err := os.WriteFile(".fe.yaml", []byte("original: true\\n"), 0644); err != nil {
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
	if err := os.WriteFile("xmake.lua", []byte("set_project('sample')\\n"), 0644); err != nil {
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
