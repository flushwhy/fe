package godotinstall

import (
	"archive/zip"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/flushwhy/fe/internal/archivepath"

	"github.com/flushwhy/fe/internal/projectstate"
)

const (
	releaseAPI = "https://api.github.com/repos/godotengine/godot-builds/releases/tags/"
	maxArchive = 250 << 20
	maxExtract = 500 << 20
)

type releaseAsset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
}

type release struct {
	Assets []releaseAsset `json:"assets"`
}

const maxChecksumManifest = 1 << 20

func parseSHA256Digest(digest string) ([]byte, error) {
	algorithm, encoded, ok := strings.Cut(digest, ":")
	if !ok || algorithm != "sha256" || len(encoded) != sha256.Size*2 {
		return nil, errors.New("expected sha256:<64 hexadecimal characters>")
	}
	expected, err := hex.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode SHA-256 digest: %w", err)
	}
	return expected, nil
}

func parseSHA512Manifest(contents, assetName string) ([]byte, error) {
	for _, line := range strings.Split(contents, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if filepath.Base(filepath.FromSlash(name)) != assetName {
			continue
		}
		if len(fields[0]) != sha512.Size*2 {
			return nil, errors.New("checksum manifest contains an invalid SHA-512 digest")
		}
		expected, err := hex.DecodeString(fields[0])
		if err != nil {
			return nil, fmt.Errorf("decode SHA-512 digest: %w", err)
		}
		return expected, nil
	}
	return nil, fmt.Errorf("checksum manifest has no entry for %s", assetName)
}

func archiveChecksum(client *http.Client, assets []releaseAsset, assetName string) (hash.Hash, []byte, error) {
	for _, asset := range assets {
		if asset.Name != assetName || asset.Digest == "" {
			continue
		}
		expected, err := parseSHA256Digest(asset.Digest)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid GitHub asset digest: %w", err)
		}
		return sha256.New(), expected, nil
	}

	var manifest *releaseAsset
	for i := range assets {
		if assets[i].Name == "SHA512-SUMS.txt" {
			manifest = &assets[i]
			break
		}
	}
	if manifest == nil {
		return nil, nil, errors.New("release has no SHA-256 asset digest or SHA512-SUMS.txt manifest")
	}
	manifestURL, err := url.Parse(manifest.URL)
	if err != nil || manifestURL.Scheme != "https" || manifestURL.Host != "github.com" {
		return nil, nil, errors.New("release returned an invalid checksum manifest URL")
	}
	response, err := client.Get(manifest.URL)
	if err != nil {
		return nil, nil, fmt.Errorf("download checksum manifest: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("download checksum manifest: %s", response.Status)
	}
	contents, err := io.ReadAll(io.LimitReader(response.Body, maxChecksumManifest+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read checksum manifest: %w", err)
	}
	if len(contents) > maxChecksumManifest {
		return nil, nil, errors.New("checksum manifest exceeds the allowed size")
	}
	expected, err := parseSHA512Manifest(string(contents), assetName)
	if err != nil {
		return nil, nil, err
	}
	return sha512.New(), expected, nil
}

func verifyArchiveDigest(actual, expected []byte) error {
	if len(actual) != len(expected) || subtle.ConstantTimeCompare(actual, expected) != 1 {
		return errors.New("Godot download checksum mismatch; refusing to install archive")
	}
	return nil
}

func Install(version string) (string, string, error) {
	tag, major, err := releaseTag(version)
	if err != nil {
		return "", "", err
	}
	assetName, platform, err := assetFor(tag, major, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", "", err
	}

	cache, err := projectstate.ToolCacheDir()
	if err != nil {
		return "", "", err
	}
	toolName := "godot:" + tag
	target := filepath.Join(cache, "godot", tag, platform)
	parent := filepath.Dir(target)
	if err := ensureCacheParent(cache, parent); err != nil {
		return "", "", fmt.Errorf("prepare Fe tool cache: %w", err)
	}
	defer cleanupEmptyCacheDirs(cache, parent)
	if executable, err := existingInstall(target, toolName, runtime.GOOS); err == nil {
		return executable, target, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}

	client := &http.Client{Timeout: 2 * time.Minute}
	req, err := http.NewRequest(http.MethodGet, releaseAPI+url.PathEscape(tag), nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Fe")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("look up Godot %s release: %w", tag, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("look up Godot %s release: GitHub returned %s", tag, resp.Status)
	}
	var metadata release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&metadata); err != nil {
		return "", "", fmt.Errorf("decode Godot release metadata: %w", err)
	}
	var asset *releaseAsset
	for i := range metadata.Assets {
		if metadata.Assets[i].Name == assetName {
			asset = &metadata.Assets[i]
			break
		}
	}
	if asset == nil {
		return "", "", fmt.Errorf("Godot %s does not publish a %s build for %s/%s", tag, assetName, runtime.GOOS, runtime.GOARCH)
	}
	if asset.Size <= 0 || asset.Size > maxArchive {
		return "", "", fmt.Errorf("Godot archive size %d is outside the allowed limit", asset.Size)
	}
	downloadURL, err := url.Parse(asset.URL)
	if err != nil || downloadURL.Scheme != "https" || downloadURL.Host != "github.com" {
		return "", "", errors.New("Godot release returned an invalid download URL")
	}
	checksum, expectedChecksum, err := archiveChecksum(client, metadata.Assets, assetName)
	if err != nil {
		return "", "", fmt.Errorf("verify Godot %s release checksum: %w", tag, err)
	}

	staging, err := os.MkdirTemp(parent, ".install-*")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(staging)

	download, err := client.Get(asset.URL)
	if err != nil {
		return "", "", fmt.Errorf("download Godot %s: %w", tag, err)
	}
	defer download.Body.Close()
	if download.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("download Godot %s: %s", tag, download.Status)
	}
	archivePath := filepath.Join(staging, "godot.zip")
	file, err := os.OpenFile(archivePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", "", err
	}
	written, copyErr := io.Copy(io.MultiWriter(file, checksum), io.LimitReader(download.Body, maxArchive+1))
	closeErr := file.Close()
	if copyErr != nil {
		return "", "", copyErr
	}
	if closeErr != nil {
		return "", "", closeErr
	}
	if written != asset.Size || written > maxArchive {
		return "", "", fmt.Errorf("Godot download size mismatch: received %d bytes, expected %d", written, asset.Size)
	}
	if err := verifyArchiveDigest(checksum.Sum(nil), expectedChecksum); err != nil {
		return "", "", err
	}

	extractDir := filepath.Join(staging, "engine")
	if err := extractArchive(archivePath, extractDir); err != nil {
		return "", "", fmt.Errorf("extract Godot %s: %w", tag, err)
	}
	executable, err := findExecutable(extractDir, runtime.GOOS)
	if err != nil {
		return "", "", err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(executable, 0o755); err != nil {
			return "", "", fmt.Errorf("make Godot executable: %w", err)
		}
	}
	if err := os.WriteFile(filepath.Join(extractDir, ".fe-managed"), []byte(toolName+string(rune(10))), 0o600); err != nil {
		return "", "", err
	}
	if _, err := os.Lstat(target); err == nil {
		return "", "", fmt.Errorf("tool cache path already exists but is not a valid Fe installation: %s", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	if err := os.Rename(extractDir, target); err != nil {
		return "", "", fmt.Errorf("finish Godot installation: %w", err)
	}
	executable, err = findExecutable(target, runtime.GOOS)
	if err != nil {
		return "", "", err
	}
	if err := writeLauncher(target, executable, runtime.GOOS); err != nil {
		_ = os.RemoveAll(target)
		return "", "", err
	}
	return executable, target, nil
}

func releaseTag(version string) (string, int, error) {
	version = strings.TrimSpace(strings.TrimSuffix(version, "-stable"))
	parts := strings.Split(version, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return "", 0, fmt.Errorf("invalid Godot version %q; use a stable version such as 4.3 or 3.5.3", version)
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil || (major != 3 && major != 4) {
		return "", 0, fmt.Errorf("unsupported Godot major version in %q; only Godot 3 and 4 stable builds are supported", version)
	}
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return "", 0, fmt.Errorf("invalid Godot version %q", version)
		}
	}
	return version + "-stable", major, nil
}

func assetFor(tag string, major int, goos, goarch string) (string, string, error) {
	version := strings.TrimSuffix(tag, "-stable")
	prefix := "Godot_v" + version + "-stable_"
	switch {
	case goos == "windows" && goarch == "amd64":
		return prefix + "win64.exe.zip", "windows-x86_64", nil
	case goos == "windows" && goarch == "arm64" && major == 4:
		return prefix + "windows_arm64.exe.zip", "windows-arm64", nil
	case goos == "darwin" && (goarch == "amd64" || goarch == "arm64"):
		if major == 3 {
			return prefix + "osx.universal.zip", "macos-universal", nil
		}
		return prefix + "macos.universal.zip", "macos-universal", nil
	case goos == "linux" && goarch == "amd64":
		if major == 3 {
			return prefix + "x11.64.zip", "linux-x86_64", nil
		}
		return prefix + "linux.x86_64.zip", "linux-x86_64", nil
	case goos == "linux" && goarch == "arm64" && major == 4:
		return prefix + "linux.arm64.zip", "linux-arm64", nil
	default:
		return "", "", fmt.Errorf("local Godot installation is not supported on %s/%s", goos, goarch)
	}
}

func Executable(path string) (string, error) {
	return findExecutable(path, runtime.GOOS)
}

func existingInstall(path, name, goos string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("tool cache path %s is not a real directory", path)
	}
	markerPath := filepath.Join(path, ".fe-managed")
	info, err = os.Lstat(markerPath)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", fmt.Errorf("tool ownership marker %s is not a regular file", markerPath)
	}
	marker, err := os.ReadFile(markerPath)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(marker)) != name {
		return "", fmt.Errorf("tool cache path %s has an invalid ownership marker", path)
	}
	executable, err := findExecutable(path, goos)
	if err != nil {
		return "", err
	}
	if err := writeLauncher(path, executable, goos); err != nil {
		return "", err
	}
	return executable, nil
}

func writeLauncher(root, executable, goos string) error {
	bin := filepath.Join(root, "bin")
	if info, err := os.Lstat(bin); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("refusing to use non-directory launcher path %s", bin)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(bin, 0o700); err != nil {
			return err
		}
	} else {
		return err
	}
	name := "godot"
	if goos == "windows" {
		name = "godot.exe"
	}
	launcher := filepath.Join(bin, name)
	if goos != "darwin" {
		if info, err := os.Lstat(launcher); err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
				return fmt.Errorf("refusing to replace non-regular launcher %s", launcher)
			}
			executableInfo, err := os.Stat(executable)
			if err != nil {
				return err
			}
			if os.SameFile(info, executableInfo) {
				return nil
			}
			return fmt.Errorf("project launcher %s was modified; refusing to overwrite it", launcher)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Link(executable, launcher); err != nil {
			return fmt.Errorf("create project Godot launcher: %w", err)
		}
		return nil
	}

	relative, err := filepath.Rel(bin, executable)
	if err != nil {
		return err
	}
	content := "#!/bin/sh\nexec \"$(dirname \"$0\")\"/" + shellQuote(filepath.ToSlash(relative)) + " \"$@\"\n"
	if info, err := os.Lstat(launcher); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to replace non-regular launcher %s", launcher)
		}
		existing, err := os.ReadFile(launcher)
		if err != nil {
			return err
		}
		if string(existing) != content {
			return fmt.Errorf("project launcher %s was modified; refusing to overwrite it", launcher)
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.WriteFile(launcher, []byte(content), 0o700); err != nil {
		return fmt.Errorf("create project Godot launcher: %w", err)
	}
	return nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func cleanupEmptyCacheDirs(root, parent string) {
	for dir := parent; filepath.Clean(dir) != filepath.Clean(root); dir = filepath.Dir(dir) {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			return
		}
		if err := os.Remove(dir); err != nil {
			return
		}
	}
}

func ensureCacheParent(root, parent string) error {
	relative, err := filepath.Rel(root, parent)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return fmt.Errorf("tool cache path %s is outside %s", parent, root)
	}
	info, err := os.Stat(root)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(root, 0o700); err != nil {
			return err
		}
		info, err = os.Stat(root)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("tool cache root %s is not a directory", root)
	}
	current := root
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(current, 0o700); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("tool cache path contains a non-directory or symlink: %s", current)
		}
	}
	return nil
}

func extractArchive(archivePath, destination string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	if len(reader.File) == 0 || len(reader.File) > 5000 {
		return errors.New("archive contains an invalid number of files")
	}
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(destination)
	if err != nil {
		return err
	}
	defer root.Close()
	var total uint64
	for _, entry := range reader.File {
		entryName := strings.TrimSuffix(entry.Name, "/")
		if err := archivepath.Validate(entryName); err != nil {
			return fmt.Errorf("archive contains unsafe path %q: %w", entry.Name, err)
		}
		rawName := filepath.FromSlash(entryName)
		if !filepath.IsLocal(rawName) {
			return fmt.Errorf("archive contains unsafe path %q", entry.Name)
		}
		name := filepath.Clean(rawName)
		if name == "." {
			return fmt.Errorf("archive contains an empty path %q", entry.Name)
		}
		mode := entry.Mode()
		if mode&os.ModeSymlink != 0 || (mode.Type() != 0 && !mode.IsRegular() && !mode.IsDir()) {
			return fmt.Errorf("archive contains unsupported file type: %s", entry.Name)
		}
		if entry.FileInfo().IsDir() {
			if err := root.MkdirAll(name, 0o700); err != nil {
				return err
			}
			continue
		}
		total += entry.UncompressedSize64
		if entry.UncompressedSize64 > maxExtract || total > maxExtract {
			return errors.New("archive expands beyond the allowed size")
		}
		if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return err
		}
		source, err := entry.Open()
		if err != nil {
			return err
		}
		output, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			source.Close()
			return err
		}
		written, copyErr := io.Copy(output, io.LimitReader(source, int64(entry.UncompressedSize64)+1))
		sourceErr := source.Close()
		outputErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if uint64(written) != entry.UncompressedSize64 {
			return fmt.Errorf("archive entry %s size mismatch: extracted %d bytes, expected %d", entry.Name, written, entry.UncompressedSize64)
		}
		if sourceErr != nil {
			return sourceErr
		}
		if outputErr != nil {
			return outputErr
		}
	}
	return nil
}

func findExecutable(root, goos string) (string, error) {
	var matches []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		name := entry.Name()
		match := false
		switch goos {
		case "windows":
			match = strings.HasPrefix(name, "Godot") && strings.HasSuffix(strings.ToLower(name), ".exe") && !strings.Contains(strings.ToLower(name), "console")
		case "darwin":
			match = name == "Godot" && strings.Contains(path, ".app"+string(filepath.Separator)+"Contents"+string(filepath.Separator)+"MacOS")
		default:
			match = strings.HasPrefix(name, "Godot_v") && !strings.Contains(strings.ToLower(name), "console")
		}
		if match {
			matches = append(matches, path)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("expected one Godot executable in %s, found %d", root, len(matches))
	}
	return matches[0], nil
}
