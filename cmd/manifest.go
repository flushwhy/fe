package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/flushwhy/fe/internal/publish"
	"github.com/spf13/cobra"
)

type artifactManifest struct {
	Version     string           `json:"version,omitempty"`
	Commit      string           `json:"commit,omitempty"`
	GeneratedAt time.Time        `json:"generated_at"`
	Artifacts   []artifactRecord `json:"artifacts"`
}

type artifactRecord struct {
	Platform string `json:"platform"`
	Path     string `json:"path"`
	Size     int64  `json:"size_bytes"`
	SHA256   string `json:"sha256"`
}

var manifestCmd = &cobra.Command{
	Use:   "manifest",
	Short: "Write a JSON inventory of build artifacts with SHA-256 checksums.",
	Long:  "Scans a build output directory and records each file's relative path, platform folder, size, and SHA-256 checksum.",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadProjectConfig()
		if err != nil {
			return err
		}
		dir, _ := cmd.Flags().GetString("dir")
		if dir == "" {
			dir = cfg.Build.OutputDir
		}
		output, _ := cmd.Flags().GetString("output")
		if output == "" {
			output = filepath.Join(dir, "artifact-manifest.json")
		}
		version, _ := cmd.Flags().GetString("version")
		if version == "" {
			version = cfg.Release.Version
		}
		commit := os.Getenv("GITHUB_SHA")
		if commit == "" {
			if result, err := exec.Command("git", "rev-parse", "HEAD").Output(); err == nil {
				commit = strings.TrimSpace(string(result))
			}
		}
		return writeArtifactManifest(dir, output, version, commit)
	},
}

func addPublisherManifestCommands() {
	for _, kind := range []string{"steamworks", "winget", "scoop"} {
		kind := kind
		sub := &cobra.Command{Use: kind, Short: "Generate a " + kind + " manifest for review.", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			ver, _ := cmd.Flags().GetString("version")
			url, _ := cmd.Flags().GetString("url")
			hash, _ := cmd.Flags().GetString("sha256")
			arch, _ := cmd.Flags().GetString("arch")
			name, _ := cmd.Flags().GetString("name")
			output, _ := cmd.Flags().GetString("output")
			dry, _ := cmd.Flags().GetBool("dry-run")
			if ver == "" || (kind != "steamworks" && (url == "" || hash == "")) {
				return fmt.Errorf("--version is required; --url and --sha256 are required for %s", kind)
			}
			m := publish.Manifest{Version: ver, URL: url, SHA256: hash, Architecture: arch, Description: "Fe developer workflow CLI"}
			var data string
			switch kind {
			case "steamworks":
				data = publish.Steamworks(m)
			case "winget":
				data = publish.WinGet(m, name)
			case "scoop":
				data = publish.Scoop(m, name)
			}
			if dry {
				fmt.Fprint(cmd.OutOrStdout(), data)
				return nil
			}
			if output == "" {
				return fmt.Errorf("--output is required unless --dry-run is used")
			}
			if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
				return err
			}
			if err := os.WriteFile(output, []byte(data), 0644); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s manifest to %s\n", kind, output)
			return nil
		}}
		sub.Flags().String("version", "", "release version")
		sub.Flags().String("url", "", "installer or archive URL")
		sub.Flags().String("sha256", "", "artifact SHA-256")
		sub.Flags().String("arch", "x64", "architecture")
		sub.Flags().String("name", "fe.exe", "executable or package name")
		sub.Flags().String("output", "", "write generated manifest to this file")
		sub.Flags().Bool("dry-run", false, "print generated manifest without writing a file")
		manifestCmd.AddCommand(sub)
	}
}

func init() {
	rootCmd.AddCommand(manifestCmd)
	addPublisherManifestCommands()
	manifestCmd.Flags().String("dir", "", "artifact directory (defaults to build.output_dir)")
	manifestCmd.Flags().String("output", "", "manifest path (defaults to <dir>/artifact-manifest.json)")
	manifestCmd.Flags().String("version", "", "artifact version (defaults to release.version)")
}

func writeArtifactManifest(root, output, version, commit string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve artifact directory: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("resolve artifact directory symlinks: %w", err)
	}
	output, err = filepath.Abs(output)
	if err != nil {
		return fmt.Errorf("resolve manifest path: %w", err)
	}
	if outputInfo, statErr := os.Lstat(output); statErr == nil && outputInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("manifest output %q must not be a symlink", output)
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return fmt.Errorf("inspect manifest output %q: %w", output, statErr)
	}
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("inspect artifact directory %q: %w", root, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("artifact path %q is not a directory", root)
	}

	manifest := artifactManifest{Version: version, Commit: commit, GeneratedAt: time.Now().UTC()}
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		return addArtifact(root, output, path, entry, &manifest)
	})
	if err != nil {
		return fmt.Errorf("scan artifacts: %w", err)
	}
	sort.Slice(manifest.Artifacts, func(i, j int) bool {
		return manifest.Artifacts[i].Path < manifest.Artifacts[j].Path
	})
	if len(manifest.Artifacts) == 0 {
		return fmt.Errorf("no artifact files found in %q", root)
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o750); err != nil {
		return fmt.Errorf("create manifest directory: %w", err)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := writeManifestAtomically(output, data); err != nil {
		return fmt.Errorf("write manifest %q: %w", output, err)
	}
	fmt.Printf("Wrote %d artifact(s) to %s\n", len(manifest.Artifacts), output)
	return nil
}

func addArtifact(root, output, path string, entry os.DirEntry, manifest *artifactManifest) error {
	if path == output || entry.Type()&os.ModeSymlink != 0 {
		return nil
	}
	info, err := entry.Info()
	if err != nil {
		return fmt.Errorf("inspect artifact %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil
	}

	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open artifact %q: %w", path, err)
	}
	hash := sha256.New()
	size, copyErr := io.Copy(hash, file)
	closeErr := file.Close()
	if copyErr != nil {
		return fmt.Errorf("hash artifact %q: %w", path, copyErr)
	}
	if closeErr != nil {
		return closeErr
	}

	rel, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	relativePath := filepath.ToSlash(rel)
	platform := "root"
	if parts := strings.Split(relativePath, "/"); len(parts) > 1 {
		platform = parts[0]
	}
	manifest.Artifacts = append(manifest.Artifacts, artifactRecord{
		Platform: platform,
		Path:     relativePath,
		Size:     size,
		SHA256:   hex.EncodeToString(hash.Sum(nil)),
	})
	return nil
}

// writeManifestAtomically avoids truncating an existing file before the complete
// manifest is ready. Rename replaces the destination entry rather than following
// a symlink that appears after the initial validation.
func writeManifestAtomically(output string, data []byte) error {
	dir := filepath.Dir(output)
	tmp, err := os.CreateTemp(dir, ".artifact-manifest-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0o640); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, output)
}
