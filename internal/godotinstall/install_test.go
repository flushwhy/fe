package godotinstall

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseTag(t *testing.T) {
	for input, want := range map[string]string{"4.3": "4.3-stable", "3.5.3": "3.5.3-stable", "4.3-stable": "4.3-stable"} {
		got, _, err := releaseTag(input)
		if err != nil || got != want {
			t.Fatalf("releaseTag(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "4", "5.0", "4.x", "4.3.1.2"} {
		if _, _, err := releaseTag(input); err == nil {
			t.Errorf("releaseTag(%q) should fail", input)
		}
	}
}

func TestAssetFor(t *testing.T) {
	tests := []struct {
		version string
		major   int
		goos    string
		goarch  string
		want    string
	}{
		{"4.3-stable", 4, "linux", "amd64", "Godot_v4.3-stable_linux.x86_64.zip"},
		{"4.3-stable", 4, "darwin", "arm64", "Godot_v4.3-stable_macos.universal.zip"},
		{"4.3-stable", 4, "windows", "amd64", "Godot_v4.3-stable_win64.exe.zip"},
		{"3.5-stable", 3, "linux", "amd64", "Godot_v3.5-stable_x11.64.zip"},
		{"3.5-stable", 3, "darwin", "amd64", "Godot_v3.5-stable_osx.universal.zip"},
	}
	for _, test := range tests {
		got, _, err := assetFor(test.version, test.major, test.goos, test.goarch)
		if err != nil || got != test.want {
			t.Errorf("assetFor(%s, %s/%s) = %q, %v; want %q", test.version, test.goos, test.goarch, got, err, test.want)
		}
	}
	if _, _, err := assetFor("3.5-stable", 3, "linux", "arm64"); err == nil {
		t.Fatal("unsupported Godot 3 ARM64 build should fail")
	}
}

func TestExtractArchiveRejectsTraversal(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "bad.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("../outside.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("bad")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "engine")
	if err := extractArchive(archive, destination); err == nil {
		t.Fatal("archive traversal was accepted")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(destination), "outside.txt")); !os.IsNotExist(err) {
		t.Fatalf("archive wrote outside destination: %v", err)
	}
}

func TestFindExecutable(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Godot_v4.3-stable_linux.x86_64")
	if err := os.WriteFile(path, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	console := filepath.Join(root, "Godot_v4.3-stable_linux.x86_64_console")
	if err := os.WriteFile(console, []byte("console"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := findExecutable(root, "linux")
	if err != nil || got != path {
		t.Fatalf("findExecutable = %q, %v; want %q", got, err, path)
	}
}

func TestWriteLauncher(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "Godot_v4.3-stable_linux.x86_64")
	if err := os.WriteFile(executable, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeLauncher(root, executable, "linux"); err != nil {
		t.Fatal(err)
	}
	launcherInfo, err := os.Stat(filepath.Join(root, "bin", "godot"))
	if err != nil {
		t.Fatal(err)
	}
	executableInfo, err := os.Stat(executable)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(launcherInfo, executableInfo) {
		t.Fatal("Linux launcher should be a hard link to the managed executable")
	}
}

func TestEnsureCacheParentRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "godot")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := ensureCacheParent(root, filepath.Join(root, "godot", "4.3-stable")); err == nil {
		t.Fatal("cache setup followed a symlinked parent")
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("cache setup wrote outside the managed root: %v", entries)
	}
}

func TestCleanupEmptyCacheDirsRemovesOnlyEmptyChildren(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "godot", "4.3-stable")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	cleanupEmptyCacheDirs(root, parent)
	if _, err := os.Stat(parent); !os.IsNotExist(err) {
		t.Fatalf("empty cache directories remain: %v", err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("shared cache root should remain: %v", err)
	}
}
func TestExtractArchiveRejectsNonPortableNames(t *testing.T) {
	for _, name := range []string{"CON", "file:stream", "trailing."} {
		t.Run(name, func(t *testing.T) {
			archive := filepath.Join(t.TempDir(), "bad.zip")
			file, err := os.Create(archive)
			if err != nil {
				t.Fatal(err)
			}
			writer := zip.NewWriter(file)
			entry, err := writer.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write([]byte("bad")); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
			if err := extractArchive(archive, filepath.Join(t.TempDir(), "engine")); err == nil {
				t.Fatalf("archive entry %q should be rejected", name)
			}
		})
	}
}

func TestParseSHA256Digest(t *testing.T) {
	data := []byte("Godot release archive")
	sum := sha256.Sum256(data)
	digest := "sha256:" + hex.EncodeToString(sum[:])

	got, err := parseSHA256Digest(digest)
	if err != nil {
		t.Fatalf("parse valid digest: %v", err)
	}
	if !equalBytes(got, sum[:]) {
		t.Fatalf("parsed digest %x, want %x", got, sum)
	}
	for _, invalid := range []string{"", "sha1:" + strings.Repeat("0", 40), "sha256:bad", "sha256:" + strings.Repeat("g", 64)} {
		if _, err := parseSHA256Digest(invalid); err == nil {
			t.Errorf("accepted invalid digest %q", invalid)
		}
	}
}

func TestParseSHA512Manifest(t *testing.T) {
	want := strings.Repeat("a", 128)
	manifest := want + "  Godot_v4.3-stable_win64.exe.zip\n" + strings.Repeat("b", 128) + " *other.zip\n"

	got, err := parseSHA512Manifest(manifest, "Godot_v4.3-stable_win64.exe.zip")
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if hex.EncodeToString(got) != want {
		t.Fatalf("parsed digest %x, want %s", got, want)
	}
	if _, err := parseSHA512Manifest(manifest, "missing.zip"); err == nil {
		t.Fatal("accepted a manifest without the requested asset")
	}
	if _, err := parseSHA512Manifest("bad  Godot_v4.3-stable_win64.exe.zip\n", "Godot_v4.3-stable_win64.exe.zip"); err == nil {
		t.Fatal("accepted a malformed digest")
	}
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestVerifyArchiveDigest(t *testing.T) {
	actual := []byte("downloaded archive")
	if err := verifyArchiveDigest(actual, actual); err != nil {
		t.Fatalf("matching digest rejected: %v", err)
	}
	if err := verifyArchiveDigest(actual, []byte("different archive")); err == nil {
		t.Fatal("mismatched digest was accepted")
	}
	if err := verifyArchiveDigest(actual, actual[:len(actual)-1]); err == nil {
		t.Fatal("digest with incorrect length was accepted")
	}
}

type checksumRoundTripper func(*http.Request) (*http.Response, error)

func (fn checksumRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func TestArchiveChecksumUsesSHA512ManifestFallback(t *testing.T) {
	assetName := "Godot_v4.3-stable_win64.exe.zip"
	want := strings.Repeat("c", 128)
	manifest := want + "  " + assetName + "\n"
	client := &http.Client{
		Transport: checksumRoundTripper(func(request *http.Request) (*http.Response, error) {
			if request.URL.Host != "github.com" || !strings.HasSuffix(request.URL.Path, "/SHA512-SUMS.txt") {
				t.Fatalf("unexpected checksum request URL: %s", request.URL)
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(manifest)),
				Header:     make(http.Header),
				Request:    request,
			}, nil
		}),
	}
	assets := []releaseAsset{{
		Name: "SHA512-SUMS.txt",
		URL:  "https://github.com/godotengine/godot-builds/releases/download/4.3-stable/SHA512-SUMS.txt",
	}}
	hasher, expected, err := archiveChecksum(client, assets, assetName)
	if err != nil {
		t.Fatalf("archiveChecksum fallback: %v", err)
	}
	if hasher.Size() != 64 || hex.EncodeToString(expected) != want {
		t.Fatalf("fallback returned hash size %d and digest %x", hasher.Size(), expected)
	}
}

func TestArchiveChecksumPrefersGitHubSHA256Digest(t *testing.T) {
	data := []byte("archive bytes")
	sum := sha256.Sum256(data)
	client := &http.Client{}
	hasher, expected, err := archiveChecksum(client, []releaseAsset{{
		Name:   "archive.zip",
		Digest: "sha256:" + hex.EncodeToString(sum[:]),
	}}, "archive.zip")
	if err != nil {
		t.Fatalf("archiveChecksum SHA-256: %v", err)
	}
	if hasher.Size() != sha256.Size || !equalBytes(expected, sum[:]) {
		t.Fatalf("SHA-256 digest selection returned size %d and digest %x", hasher.Size(), expected)
	}
}
