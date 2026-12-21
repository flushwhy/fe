package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunPluginDiscoversForwardsArgsAndReturnsExitCode(t *testing.T) {
	dir := t.TempDir()
	plugin := filepath.Join(dir, "fe-example")
	script := "#!/bin/sh\nprintf '%s|%s' \"$1\" \"$2\"\nexit 7\n"
	if err := os.WriteFile(plugin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	var stdout, stderr bytes.Buffer
	found, code, err := runPlugin("example", []string{"hello", "two words"}, os.Getenv("PATH"), strings.NewReader(""), &stdout, &stderr)
	if err != nil || !found || code != 7 {
		t.Fatalf("found=%v code=%d err=%v", found, code, err)
	}
	if stdout.String() != "hello|two words" {
		t.Fatalf("args not forwarded: %q", stdout.String())
	}
}

func TestFindPluginReturnsFalseWhenMissing(t *testing.T) {
	if path, err := findPlugin("missing", t.TempDir()); err != nil || path != "" {
		t.Fatalf("path=%q err=%v", path, err)
	}
}

func TestDiscoveredPluginsListsExecutableFeCommands(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"fe-alpha", "fe-beta", "not-a-plugin"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	got := discoveredPlugins(dir)
	if strings.Join(got, ",") != "alpha,beta" {
		t.Fatalf("unexpected plugins: %#v", got)
	}
}

func TestFindPluginSkipsEmptyAndRelativePATHEntries(t *testing.T) {
	name := "fe-path-escape-test"
	if err := os.WriteFile(name, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(name) })
	for _, pathValue := range []string{"", ".", string(os.PathListSeparator) + "."} {
		if got, err := findPlugin("path-escape-test", pathValue); err != nil || got != "" {
			t.Fatalf("findPlugin(%q) = %q, %v; want no plugin", pathValue, got, err)
		}
	}
}

[executed on device: mac.local (effa804b-2506-43be-be11-e66a5653a621)]