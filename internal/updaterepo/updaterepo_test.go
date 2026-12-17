package updaterepo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/theupdateframework/go-tuf/v2/metadata"
)

func writeArtifact(t *testing.T, dir, platform, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, platform), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, platform, name), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func testConfig(t *testing.T, artifactsDir, outputDir string) Config {
	t.Helper()
	return Config{
		Product:      "my-game",
		Channel:      "stable",
		Version:      "1.0.0",
		KeysDir:      filepath.Join(t.TempDir(), "keys"),
		ArtifactsDir: artifactsDir,
		OutputDir:    outputDir,
	}
}

func TestInitCreatesKeysAndState(t *testing.T) {
	keysDir := filepath.Join(t.TempDir(), "keys")
	if err := Init(keysDir); err != nil {
		t.Fatalf("Init: %v", err)
	}
	for _, file := range []string{"root.pem", "targets.pem", "snapshot.pem", "timestamp.pem", stateFileName} {
		if _, err := os.Stat(filepath.Join(keysDir, file)); err != nil {
			t.Errorf("expected %s after Init: %v", file, err)
		}
	}
	if err := Init(keysDir); err == nil {
		t.Error("expected Init to refuse overwriting existing keys")
	}
}

func TestPublishCreatesVerifiedRepository(t *testing.T) {
	base := t.TempDir()
	artifactsDir := filepath.Join(base, "builds")
	writeArtifact(t, artifactsDir, "windows-x64", "game.exe", "windows binary")
	writeArtifact(t, artifactsDir, "linux-x64", "game", "linux binary")
	cfg := testConfig(t, artifactsDir, filepath.Join(base, "repo"))

	if err := Init(cfg.KeysDir); err != nil {
		t.Fatalf("Init: %v", err)
	}
	result, err := Publish(cfg, false)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if result.Targets != 2 {
		t.Errorf("Targets = %d, want 2", result.Targets)
	}
	if got := result.Versions["targets"]; got != 1 {
		t.Errorf("targets version = %d, want 1", got)
	}

	for _, file := range []string{
		"1.root.json", "1.targets.json", "1.snapshot.json", "timestamp.json",
	} {
		if _, err := os.Stat(filepath.Join(cfg.OutputDir, "metadata", file)); err != nil {
			t.Errorf("expected metadata file %s: %v", file, err)
		}
	}
	for _, file := range []string{
		filepath.Join("windows", "amd64"),
		filepath.Join("linux", "amd64"),
	} {
		entries, err := os.ReadDir(filepath.Join(cfg.OutputDir, "targets", file))
		if err != nil || len(entries) == 0 {
			t.Errorf("expected hash-prefixed targets in %s: %v", file, err)
		}
	}
}

func TestPublishMetadataVerifiesAndCarriesCustomFields(t *testing.T) {
	base := t.TempDir()
	artifactsDir := filepath.Join(base, "builds")
	writeArtifact(t, artifactsDir, "macos-arm64", "game.bin", "mac binary")
	cfg := testConfig(t, artifactsDir, filepath.Join(base, "repo"))
	if err := Init(cfg.KeysDir); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if _, err := Publish(cfg, false); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	root := loadMetadata[metadata.RootType](t, cfg.OutputDir, "1.root.json")
	targets := loadMetadata[metadata.TargetsType](t, cfg.OutputDir, "1.targets.json")
	snapshot := loadMetadata[metadata.SnapshotType](t, cfg.OutputDir, "1.snapshot.json")
	timestamp := loadMetadata[metadata.TimestampType](t, cfg.OutputDir, "timestamp.json")

	if err := root.VerifyDelegate("root", root); err != nil {
		t.Errorf("root signature does not verify: %v", err)
	}
	if err := root.VerifyDelegate("targets", targets); err != nil {
		t.Errorf("targets signature does not verify against root: %v", err)
	}
	if err := root.VerifyDelegate("snapshot", snapshot); err != nil {
		t.Errorf("snapshot signature does not verify against root: %v", err)
	}
	if err := root.VerifyDelegate("timestamp", timestamp); err != nil {
		t.Errorf("timestamp signature does not verify against root: %v", err)
	}
	if got := snapshot.Signed.Meta["targets.json"].Version; got != targets.Signed.Version {
		t.Errorf("snapshot references targets version %d, want %d", got, targets.Signed.Version)
	}
	if got := timestamp.Signed.Meta["snapshot.json"].Version; got != snapshot.Signed.Version {
		t.Errorf("timestamp references snapshot version %d, want %d", got, snapshot.Signed.Version)
	}

	path := "darwin/arm64/game.bin"
	info, ok := targets.Signed.Targets[path]
	if !ok {
		t.Fatalf("targets metadata is missing %q (have %d targets)", path, len(targets.Signed.Targets))
	}
	var custom targetCustom
	if err := json.Unmarshal(*info.Custom, &custom); err != nil {
		t.Fatalf("decode custom metadata: %v", err)
	}
	if custom.Product != "my-game" || custom.Channel != "stable" || custom.Version != "1.0.0" ||
		custom.Platform != "darwin" || custom.Architecture != "arm64" {
		t.Errorf("custom metadata = %+v, want product/channel/version/platform/arch match", custom)
	}
	if info.Length != int64(len("mac binary")) {
		t.Errorf("target length = %d, want %d", info.Length, len("mac binary"))
	}
}

func TestPublishBumpsVersionsAndKeepsOldMetadata(t *testing.T) {
	base := t.TempDir()
	artifactsDir := filepath.Join(base, "builds")
	writeArtifact(t, artifactsDir, "windows-x64", "game.exe", "version one")
	cfg := testConfig(t, artifactsDir, filepath.Join(base, "repo"))
	if err := Init(cfg.KeysDir); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if _, err := Publish(cfg, false); err != nil {
		t.Fatalf("first Publish: %v", err)
	}
	if err := os.WriteFile(filepath.Join(artifactsDir, "windows-x64", "game.exe"), []byte("version two"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg.Version = "2.0.0"
	result, err := Publish(cfg, false)
	if err != nil {
		t.Fatalf("second Publish: %v", err)
	}
	if got := result.Versions["targets"]; got != 2 {
		t.Errorf("targets version = %d, want 2", got)
	}
	if got := result.Versions["root"]; got != 1 {
		t.Errorf("root version = %d, want 1 (root is only written once)", got)
	}
	for _, file := range []string{"1.targets.json", "2.targets.json", "2.snapshot.json"} {
		if _, err := os.Stat(filepath.Join(cfg.OutputDir, "metadata", file)); err != nil {
			t.Errorf("expected %s to remain hosted: %v", file, err)
		}
	}
}

func TestPublishRequiresInit(t *testing.T) {
	base := t.TempDir()
	cfg := testConfig(t, filepath.Join(base, "builds"), filepath.Join(base, "repo"))
	if _, err := Publish(cfg, false); err == nil {
		t.Error("expected Publish without keys to fail")
	}
}

func TestSplitPlatform(t *testing.T) {
	cases := []struct {
		dir            string
		platform, arch string
		expectError    bool
	}{
		{"windows-x64", "windows", "amd64", false},
		{"linux-x64", "linux", "amd64", false},
		{"macos-arm64", "darwin", "arm64", false},
		{"linux-arm64", "linux", "arm64", false},
		{"windows", "", "", true},
		{"", "", "", true},
	}
	for _, c := range cases {
		platform, arch, err := splitPlatform(c.dir)
		if c.expectError {
			if err == nil {
				t.Errorf("splitPlatform(%q) = %q/%q, want error", c.dir, platform, arch)
			}
			continue
		}
		if err != nil {
			t.Errorf("splitPlatform(%q): %v", c.dir, err)
			continue
		}
		if platform != c.platform || arch != c.arch {
			t.Errorf("splitPlatform(%q) = %q/%q, want %q/%q", c.dir, platform, arch, c.platform, c.arch)
		}
	}
}

func loadMetadata[T metadata.Roles](t *testing.T, outputDir, name string) *metadata.Metadata[T] {
	t.Helper()
	meta, err := new(metadata.Metadata[T]).FromFile(filepath.Join(outputDir, "metadata", name))
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	return meta
}
