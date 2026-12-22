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
	"github.com/spf13/viper"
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
	initReleaseTestRepo(t, root)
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

func TestReleaseSanityRejectsArtifactPathsOutsideOutputRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.bin")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(root, "escape.bin")); err != nil {
		t.Fatal(err)
	}
	manifest := artifactManifest{Version: "1.2.3", Artifacts: []artifactRecord{
		{Path: outsideFile, SHA256: "unused"},
		{Path: "../secret.bin", SHA256: "unused"},
		{Path: "escape.bin", SHA256: "unused"},
	}}
	data, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(root, "artifact-manifest.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	checks, err := checkReleaseSanity(&config.Config{Release: config.ReleaseConfig{Version: "1.2.3"}, Build: config.BuildConfig{OutputDir: root}})
	if err != nil {
		t.Fatal(err)
	}
	failed := 0
	for _, check := range checks {
		if strings.HasPrefix(check.Name, "checksum:") && !check.OK {
			failed++
		}
	}
	if failed != 3 {
		t.Fatalf("expected all three escaping paths to fail, got %#v", checks)
	}
}

func TestReleaseSanityRejectsZeroByteAndIncorrectSizeArtifacts(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "empty.bin"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	data := []byte("not empty")
	if err := os.WriteFile(filepath.Join(root, "app.bin"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	emptyHash := sha256.Sum256(nil)
	manifest := artifactManifest{Version: "1.2.3", Artifacts: []artifactRecord{
		{Path: "empty.bin", Size: 0, SHA256: hex.EncodeToString(emptyHash[:])},
		{Path: "app.bin", Size: 1, SHA256: hex.EncodeToString(hash[:])},
	}}
	encoded, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(root, "artifact-manifest.json"), encoded, 0o644); err != nil {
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
	if !failed["checksum: empty.bin"] || !failed["checksum: app.bin"] {
		t.Fatalf("expected zero-byte and size checks to fail: %#v", checks)
	}
}

func TestReleaseDryRunJSONEmitsErrorEnvelopeBeforeReturningFailure(t *testing.T) {
	// The test uses an isolated temporary Git repository, not the Actions checkout.
	// Do not let the runner's GITHUB_SHA make inspectReleaseGit compare unrelated HEADs.
	t.Setenv("GITHUB_SHA", "")
	root := t.TempDir()
	initReleaseTestRepo(t, root)
	if out, err := exec.Command("git", "commit", "--allow-empty", "-qm", "test").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %s (%v)", out, err)
	}
	viper.Reset()
	t.Cleanup(func() {
		viper.Reset()
		releaseCmd.SetOut(os.Stdout)
		for name, value := range map[string]string{"dry-run": "false", "json": "false", "allow-dirty": "false", "allow-unpushed": "false", "skip-build": "false", "skip-pack": "false", "skip-bmp": "false"} {
			_ = releaseCmd.Flags().Set(name, value)
		}
	})
	viper.Set("build.output_dir", filepath.Join(root, "dist"))
	viper.Set("release.version", "")
	for name, value := range map[string]string{"dry-run": "true", "json": "true", "allow-dirty": "true", "allow-unpushed": "true", "skip-build": "true", "skip-pack": "true", "skip-bmp": "true"} {
		if err := releaseCmd.Flags().Set(name, value); err != nil {
			t.Fatal(err)
		}
	}
	var output strings.Builder
	releaseCmd.SetOut(&output)
	runErr := releaseCmd.RunE(releaseCmd, nil)
	if runErr == nil {
		t.Fatal("expected sanity failure")
	}
	var envelope struct {
		Sanity []releaseSanityCheck `json:"sanity"`
	}
	if decodeErr := json.Unmarshal([]byte(output.String()), &envelope); decodeErr != nil {
		t.Fatalf("expected valid JSON error envelope, got %q: %v", output.String(), decodeErr)
	}
	found := false
	for _, check := range envelope.Sanity {
		if !check.OK {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a failed sanity check in JSON envelope: %#v", envelope)
	}
}

func initReleaseTestRepo(t *testing.T, root string) {
	t.Helper()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "test@example.invalid"}, {"config", "user.name", "Fe tests"}} {
		if output, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s (%v)", args, output, err)
		}
	}
}

func TestIsPreviousReleaseTagSkipsPrereleasesAndNewerVersions(t *testing.T) {
	for _, tag := range []string{"v1.2.0-rc.1", "v1.3.0", "v1.2.0"} {
		if isPreviousReleaseTag(tag, "1.2.0") {
			t.Errorf("unexpectedly selected %q as a previous release", tag)
		}
	}
	if !isPreviousReleaseTag("v1.1.9", "1.2.0") {
		t.Fatal("expected older stable release to be selected")
	}
	if !isPreviousReleaseTag("v1.1.0", "1.2.0-rc.1") {
		t.Fatal("expected older stable release before prerelease to be selected")
	}
	if isPreviousReleaseTag("v1.2.0", "1.2.0-rc.1") {
		t.Fatal("stable version after a prerelease must not be selected as previous")
	}
}

func TestReleaseManifestPathIsContainedInOutputDirectory(t *testing.T) {
	root := t.TempDir()
	got, err := releaseManifestPath(root)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "artifact-manifest.json")
	if got != want {
		t.Fatalf("manifest path = %q, want %q", got, want)
	}
}
