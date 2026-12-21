package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/flushwhy/fe/internal/doctor"
	projectinspect "github.com/flushwhy/fe/internal/inspect"
	"github.com/flushwhy/fe/internal/preflight"
)

func TestStructuredOutputFlagsAreRegistered(t *testing.T) {
	for _, item := range []struct{ command, flag string }{
		{"doctor", "json"}, {"inspect", "json"}, {"preflight", "json"}, {"build", "json"}, {"release", "json"},
	} {
		cmd, _, err := rootCmd.Find([]string{item.command})
		if err != nil || cmd == nil {
			t.Fatalf("find %s: %v", item.command, err)
		}
		if cmd.Flags().Lookup(item.flag) == nil {
			t.Errorf("%s is missing --%s", item.command, item.flag)
		}
	}
}

func TestStructuredDiagnosticJSONUsesStableLowercaseFields(t *testing.T) {
	values := []struct {
		value any
		keys  []string
	}{
		{doctor.Result{Name: "git", OK: true, Message: "/usr/bin/git"}, []string{`"name"`, `"ok"`, `"message"`}},
		{projectinspect.Report{Root: "/project", Projects: []projectinspect.Project{{Type: "Go", Markers: []string{"go.mod"}}}}, []string{`"root"`, `"projects"`, `"type"`, `"markers"`}},
		{preflight.Result{Name: ".gitignore", OK: false, Message: "missing"}, []string{`"name"`, `"ok"`, `"message"`}},
	}
	for _, item := range values {
		data, err := json.Marshal(item.value)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range item.keys {
			if !strings.Contains(string(data), key) {
				t.Errorf("JSON %s is missing %s", data, key)
			}
		}
	}
}

func TestSubcommandHelpDocumentsExitCodes(t *testing.T) {
	appendExitCodeHelp(rootCmd)
	for _, name := range []string{"doctor", "inspect", "preflight", "build", "release", "watch"} {
		cmd, _, err := rootCmd.Find([]string{name})
		if err != nil || cmd == nil {
			t.Fatalf("find %s: %v", name, err)
		}
		if !strings.Contains(cmd.Long, "Exit codes:") {
			t.Errorf("%s help does not document exit codes", name)
		}
	}
}
