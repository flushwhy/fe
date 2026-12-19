package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyFixesDryRunIsNonDestructiveAndTargeted(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "CMakeLists.txt"), []byte("cmake_minimum_required(VERSION 3.20)\nproject(test)\n"), 0644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	cmake := filepath.Join(bin, "cmake")
	if err := os.WriteFile(cmake, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	messages, err := ApplyFixes(root, []Result{{Name: "compile_commands.json", OK: false, Fix: "refresh"}, {Name: "missing export templates", OK: false, Fix: "install from Godot editor"}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || !strings.Contains(messages[0], "dry run") || !strings.Contains(messages[1], "manual action") {
		t.Fatalf("%#v", messages)
	}
}

func TestApplyFixesAddsOnlyRecognizedGeneratedIgnoreEntry(t *testing.T) {
	root := t.TempDir()
	messages, err := ApplyFixes(root, []Result{{Name: "generated untracked files", OK: false, Fix: "/dist/"}}, true)
	if err != nil || len(messages) != 1 || !strings.Contains(messages[0], "dry run") {
		t.Fatalf("%#v %v", messages, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); !os.IsNotExist(err) {
		t.Fatal("dry run modified .gitignore")
	}
}
