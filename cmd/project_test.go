package cmd

import (
	"path/filepath"
	"testing"
)

func TestProjectStatusForConfiguredProject(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, ".fe.yaml")

	got, err := projectStatusFor(configPath, root, "1.2.3", false)
	if err != nil {
		t.Fatal(err)
	}

	if got.SchemaVersion != 1 {
		t.Fatalf("schema version = %d, want 1", got.SchemaVersion)
	}
	if got.FeVersion != "1.2.3" {
		t.Fatalf("Fe version = %q, want 1.2.3", got.FeVersion)
	}
	if !got.Project.Configured {
		t.Fatal("project should be configured")
	}
	if got.Project.Root != root {
		t.Fatalf("project root = %q, want %q", got.Project.Root, root)
	}
	if got.Project.ConfigFile != configPath {
		t.Fatalf("config file = %q, want %q", got.Project.ConfigFile, configPath)
	}
}

func TestProjectStatusForUnconfiguredDirectory(t *testing.T) {
	root := t.TempDir()

	got, err := projectStatusFor("", root, "dev", false)
	if err != nil {
		t.Fatal(err)
	}

	if got.Project.Configured {
		t.Fatal("project should not be configured")
	}
	if got.Project.Root != "" || got.Project.ConfigFile != "" {
		t.Fatalf("unconfigured project should not expose paths: %+v", got.Project)
	}
}

func TestProjectStatusForRelativeConfigPath(t *testing.T) {
	root := t.TempDir()

	got, err := projectStatusFor(".fe.yaml", root, "dev", false)
	if err != nil {
		t.Fatal(err)
	}

	if got.Project.Root != root {
		t.Fatalf("project root = %q, want %q", got.Project.Root, root)
	}
	if got.Project.ConfigFile != filepath.Join(root, ".fe.yaml") {
		t.Fatalf("config file = %q, want %q", got.Project.ConfigFile, filepath.Join(root, ".fe.yaml"))
	}
}

func TestProjectStatusForIgnoresGlobalConfig(t *testing.T) {
	cwd := t.TempDir()
	globalConfig := filepath.Join(t.TempDir(), ".fe.yaml")

	got, err := projectStatusFor(globalConfig, cwd, "dev", false)
	if err != nil {
		t.Fatal(err)
	}

	if got.Project.Configured {
		t.Fatal("global config should not make the current directory a Fe project")
	}
}

func TestProjectStatusForExplicitExternalConfig(t *testing.T) {
	cwd := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "custom-fe.yaml")

	got, err := projectStatusFor(configPath, cwd, "dev", true)
	if err != nil {
		t.Fatal(err)
	}

	if !got.Project.Configured {
		t.Fatal("explicit config should mark the current directory as configured")
	}
	if got.Project.Root != cwd {
		t.Fatalf("project root = %q, want %q", got.Project.Root, cwd)
	}
	if got.Project.ConfigFile != configPath {
		t.Fatalf("config file = %q, want %q", got.Project.ConfigFile, configPath)
	}
}
