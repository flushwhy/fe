package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flushwhy/fe/internal/config"
)

func TestReleaseSanityVerifiesManifestVersionAndChecksum(t *testing.T) {
	root := t.TempDir()
	artifact := []byte("release artifact")
	if err := os.WriteFile(filepath.Join(root, "app.bin"), artifact, 0o644); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(artifact)
	manifest := artifactManifest{Version: "1.2.3", Artifacts: []artifactRecord{{Path: "app.bin", Size: int64(len(artifact)), SHA256: hex.EncodeToString(hash[:])}}}
	data, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(root, "artifact-manifest.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	checks, err := checkReleaseSanity(&config.Config{Release: config.ReleaseConfig{Version: "1.2.3"}, Build: config.BuildConfig{OutputDir: root}})
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range checks {
		if !check.OK {
			t.Errorf("unexpected failed check: %#v", check)
		}
	}
}

func TestReleaseSanityRejectsManifestVersionAndChecksumMismatch(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "app.bin"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := artifactManifest{Version: "9.9.9", Artifacts: []artifactRecord{{Path: "app.bin", SHA256: "deadbeef"}}}
	data, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(root, "artifact-manifest.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	checks, err := checkReleaseSanity(&config.Config{Release: config.ReleaseConfig{Version: "1.2.3"}, Build: config.BuildConfig{OutputDir: root}})
	if err != nil {
		t.Fatal(err)
	}
	failed := map[string]bool{}
	for _, check := range checks {
		if !check.OK {
			failed[check.Name] = true
		}
	}
	if !failed["artifact manifest version"] || !failed["checksum: app.bin"] {
		t.Fatalf("expected version and checksum failures, got %#v", checks)
	}
}

func TestReleaseSanityRequiresConfiguredVersion(t *testing.T) {
	_, err := checkReleaseSanity(&config.Config{})
	if err == nil {
		t.Fatal("expected missing release.version to fail sanity check")
	}
}

func TestReleaseSanityReportsArtifactSizeDeltaFromPreviousTag(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldDir) })
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "test@example.invalid"}, {"config", "user.name", "Fe tests"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s (%v)", args, out, err)
		}
	}
	oldArtifact := []byte("old build")
	if err := os.WriteFile(filepath.Join("build", "app.bin"), oldArtifact, 0o644); err != nil {
		t.Fatal(err)
	}
	oldHash := sha256.Sum256(oldArtifact)
	oldManifest, _ := json.Marshal(artifactManifest{Version: "1.0.0", Artifacts: []artifactRecord{{Path: "app.bin", Size: int64(len(oldArtifact)), SHA256: hex.EncodeToString(oldHash[:])}}})
	manifestPath := filepath.Join("build", "artifact-manifest.json")
	if err := os.WriteFile(manifestPath, oldManifest, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "add", "build/artifact-manifest.json").CombinedOutput(); err != nil {
		t.Fatalf("git add: %s (%v)", out, err)
	}
	if out, err := exec.Command("git", "commit", "-qm", "previous release").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %s (%v)", out, err)
	}
	if out, err := exec.Command("git", "tag", "v1.0.0").CombinedOutput(); err != nil {
		t.Fatalf("git tag: %s (%v)", out, err)
	}
	newArtifact := []byte("new build is larger")
	if err := os.WriteFile(filepath.Join("build", "app.bin"), newArtifact, 0o644); err != nil {
		t.Fatal(err)
	}
	newHash := sha256.Sum256(newArtifact)
	newManifest, _ := json.Marshal(artifactManifest{Version: "1.1.0", Artifacts: []artifactRecord{{Path: "app.bin", Size: int64(len(newArtifact)), SHA256: hex.EncodeToString(newHash[:])}}})
	if err := os.WriteFile(manifestPath, newManifest, 0o644); err != nil {
		t.Fatal(err)
	}
	checks, err := checkReleaseSanity(&config.Config{Release: config.ReleaseConfig{Version: "1.1.0"}, Build: config.BuildConfig{OutputDir: "build"}})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, check := range checks {
		if check.Name == "artifact size: app.bin" && strings.Contains(check.Message, "+10 bytes") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected +10 byte size delta, got %#v", checks)
	}
}
