package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/flushwhy/fe/internal/archivepkg"
	"github.com/flushwhy/fe/internal/build"
	"github.com/flushwhy/fe/internal/ui"
	"github.com/spf13/cobra"
)

var packageCmd = &cobra.Command{
	Use:   "package",
	Short: "Create a ZIP or tar.gz archive from build artifacts.",
	Long: `Packages the contents of the configured build directory without changing
source files. Symlinks and non-regular files are excluded.

Examples:
  fe package --format zip
  fe package --dir builds/linux-x64 --format tar.gz --version 1.2.0

When package.inputs and package.dir are not configured, Fe can suggest files
from the detected ecosystem's conventional output directory. Review them with
--dry-run, then explicitly accept a single candidate with --accept-detected.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadProjectConfig()
		if err != nil {
			return err
		}
		directory, _ := cmd.Flags().GetString("dir")
		format, _ := cmd.Flags().GetString("format")
		name, _ := cmd.Flags().GetString("name")
		version, _ := cmd.Flags().GetString("version")
		output, _ := cmd.Flags().GetString("output")
		dryRun, _ := cmd.Flags().GetBool("dry-run")
		acceptDetected, _ := cmd.Flags().GetBool("accept-detected")
		inputs := append([]string(nil), cfg.Package.Inputs...)
		if directory != "" {
			inputs = nil
		} else {
			if cfg.Package.Dir != "" && len(inputs) > 0 {
				return fmt.Errorf("package.dir and package.inputs are mutually exclusive; choose one")
			}
			directory = cfg.Package.Dir
		}
		if directory == "" && len(inputs) == 0 {
			root, rootErr := os.Getwd()
			if rootErr != nil {
				return rootErr
			}
			marker, candidateDir, detectErr := build.DetectPackageOutputDirectory(root)
			if detectErr != nil {
				return detectErr
			}
			if marker != "" {
				candidates, candidateErr := discoverPackageCandidates(root, candidateDir)
				if candidateErr != nil {
					return candidateErr
				}
				if len(candidates) > 0 {
					if dryRun {
						fmt.Fprintf(cmd.OutOrStdout(), "Detected %s output directory: %s\nCandidates:\n", marker, candidateDir)
						for _, candidate := range candidates {
							fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", candidate)
						}
						return nil
					}
					if len(candidates) > 1 {
						return fmt.Errorf("found %d candidate artifacts in %s; set package.inputs or package.dir to choose explicitly", len(candidates), candidateDir)
					}
					if !acceptDetected {
						return fmt.Errorf("detected artifact %q; review with --dry-run and rerun with --accept-detected, or set package.inputs/package.dir", candidates[0])
					}
					inputs = candidates
				}
			}
		}
		if directory == "" && len(inputs) == 0 {
			directory = cfg.Build.OutputDir
		}
		if name == "" {
			name, err = os.Getwd()
			if err != nil {
				return err
			}
			name = filepath.Base(name)
		}
		if version == "" {
			version = cfg.Release.Version
		}
		if version == "" {
			version = "dev"
		}
		if output == "" {
			output = filepath.Join("dist", name+"-"+version+archivepkg.FormatExtension(format))
		}
		if dryRun {
			if len(inputs) > 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "Package inputs:")
				for _, input := range inputs {
					fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", input)
				}
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "Package source: %s\n", directory)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Output: %s\n", output)
			return nil
		}
		if len(inputs) > 0 {
			staging, stageErr := stagePackageInputs(".", inputs)
			if stageErr != nil {
				return stageErr
			}
			defer os.RemoveAll(staging)
			directory = staging
		}
		if err := os.MkdirAll(filepath.Dir(output), 0700); err != nil {
			return fmt.Errorf("create package output directory: %w", err)
		}
		if err := archivepkg.Create(directory, output, format); err != nil {
			return &ui.CommandError{Message: "could not package build artifacts", Cause: err, Hint: "check that the source directory exists and contains readable files, and that the output path is writable"}
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Created %s\n", output)
		return nil
	},
}

func discoverPackageCandidates(root, relativeDir string) ([]string, error) {
	directory, err := containedPackagePath(root, relativeDir)
	if err != nil {
		return nil, err
	}
	dirInfo, statErr := os.Lstat(directory)
	if os.IsNotExist(statErr) {
		return nil, nil
	}
	if statErr != nil {
		return nil, fmt.Errorf("inspect detected package directory %q: %w", relativeDir, statErr)
	}
	if !dirInfo.IsDir() {
		return nil, fmt.Errorf("detected package directory %q is not a directory", relativeDir)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("inspect detected package directory %q: %w", relativeDir, err)
	}
	candidates := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			continue
		}
		candidate := filepath.Join(filepath.Clean(filepath.FromSlash(relativeDir)), entry.Name())
		full, pathErr := containedPackagePath(root, candidate)
		if pathErr != nil {
			continue
		}
		info, infoErr := os.Lstat(full)
		if infoErr == nil && info.Mode().IsRegular() {
			candidates = append(candidates, candidate)
		}
	}
	sort.Strings(candidates)
	return candidates, nil
}

func containedPackagePath(root, relative string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(relative))
	if !filepath.IsLocal(clean) {
		return "", fmt.Errorf("package path %q must be local and relative", relative)
	}
	base, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve package root: %w", err)
	}
	full := filepath.Join(base, clean)
	rel, err := filepath.Rel(base, full)
	if err != nil || rel != clean {
		return "", fmt.Errorf("package path %q escapes project root", relative)
	}
	current := base
	for _, part := range strings.Split(clean, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if os.IsNotExist(statErr) {
			break
		}
		if statErr != nil {
			return "", fmt.Errorf("inspect package path %q: %w", relative, statErr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("package path %q contains a symlink", relative)
		}
	}
	return full, nil
}

func stagePackageInputs(root string, inputs []string) (string, error) {
	staging, err := os.MkdirTemp("", "fe-package-inputs-")
	if err != nil {
		return "", fmt.Errorf("create package staging directory: %w", err)
	}
	cleanup := func(err error) (string, error) { _ = os.RemoveAll(staging); return "", err }
	base, err := filepath.Abs(root)
	if err != nil {
		return cleanup(err)
	}
	for _, input := range inputs {
		clean := filepath.Clean(filepath.FromSlash(input))
		source, pathErr := containedPackagePath(base, clean)
		if pathErr != nil {
			return cleanup(pathErr)
		}
		info, statErr := os.Lstat(source)
		if statErr != nil {
			return cleanup(fmt.Errorf("inspect package input %q: %w", input, statErr))
		}
		if !info.Mode().IsRegular() {
			return cleanup(fmt.Errorf("package input %q is not a regular file", input))
		}
		destination, destinationErr := containedPackagePath(staging, clean)
		if destinationErr != nil {
			return cleanup(fmt.Errorf("validate package staging path %q: %w", input, destinationErr))
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
			return cleanup(err)
		}
		// #nosec G304 -- path was validated as local and contained before this file operation.
		in, openErr := os.Open(source)
		if openErr != nil {
			return cleanup(openErr)
		}
		openedInfo, infoErr := in.Stat()
		if infoErr != nil || !os.SameFile(info, openedInfo) || !openedInfo.Mode().IsRegular() {
			_ = in.Close()
			return cleanup(fmt.Errorf("package input %q changed while opening", input))
		}
		// #nosec G304 -- path was validated as local and contained before this file operation.
		out, createErr := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if createErr != nil {
			_ = in.Close()
			return cleanup(createErr)
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		inputCloseErr := in.Close()
		if copyErr != nil {
			return cleanup(copyErr)
		}
		if closeErr != nil {
			return cleanup(closeErr)
		}
		if inputCloseErr != nil {
			return cleanup(inputCloseErr)
		}
	}
	return staging, nil
}

func init() {
	rootCmd.AddCommand(packageCmd)
	packageCmd.Flags().String("dir", "", "directory containing build artifacts (defaults to package.dir or build.output_dir)")
	packageCmd.Flags().String("format", "zip", "archive format: zip or tar.gz")
	packageCmd.Flags().String("name", "", "package name (defaults to the current directory name)")
	packageCmd.Flags().String("version", "", "package version (defaults to FE_USERVERSION or dev)")
	packageCmd.Flags().StringP("output", "o", "", "archive output path (defaults to dist/<name>-<version>.<format>)")
	packageCmd.Flags().Bool("dry-run", false, "list detected artifact candidates without creating an archive")
	packageCmd.Flags().Bool("accept-detected", false, "accept a single detected artifact candidate for packaging")
}
