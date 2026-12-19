package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/flushwhy/fe/internal/archivepkg"
	"github.com/flushwhy/fe/internal/changelog"
	"github.com/flushwhy/fe/internal/config"
	"github.com/flushwhy/fe/internal/publish"
	"github.com/spf13/cobra"
)

var publishCmd = &cobra.Command{Use: "publish", Short: "Publish release artifacts to supported distribution channels."}
var publishGitHubCmd = &cobra.Command{Use: "github", Short: "Create a GitHub Release and attach artifacts using gh.", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	repo, _ := cmd.Flags().GetString("repo")
	if repo == "" {
		repo = os.Getenv("GITHUB_REPOSITORY")
	}
	tag, _ := cmd.Flags().GetString("tag")
	if tag == "" {
		tag = "v" + cfg.Release.Version
	}
	title, _ := cmd.Flags().GetString("title")
	notes, _ := cmd.Flags().GetString("notes")
	files, _ := cmd.Flags().GetStringSlice("file")
	packageDir, _ := cmd.Flags().GetString("package-dir")
	packageOut, _ := cmd.Flags().GetString("package-output")
	packageFormat, _ := cmd.Flags().GetString("package-format")
	manifestOut, _ := cmd.Flags().GetString("manifest-output")
	dry, _ := cmd.Flags().GetBool("dry-run")
	if notes == "" {
		if b, e := os.ReadFile("CHANGELOG.md"); e == nil {
			notes = string(b)
		}
	}
	if strings.TrimSpace(notes) == "" {
		notes = "Release " + tag
	}
	if !dry && packageDir != "" {
		if packageOut == "" {
			packageOut = "dist/fe-" + cfg.Release.Version + archivepkg.FormatExtension(packageFormat)
		}
		if err := os.MkdirAll(filepath.Dir(packageOut), 0755); err != nil {
			return err
		}
		if err := archivepkg.Create(packageDir, packageOut, packageFormat); err != nil {
			return fmt.Errorf("package release artifacts: %w", err)
		}
		files = append(files, packageOut)
	}
	if !dry && manifestOut != "" {
		if err := writeArtifactManifest(packageDir, manifestOut, cfg.Release.Version, os.Getenv("GITHUB_SHA")); err != nil {
			return err
		}
		files = append(files, manifestOut)
	}
	if notes == "" {
		if generated, e := changelog.Generate(".", "", "HEAD"); e == nil {
			notes = generated
		}
	}
	plan, err := publish.GitHubReleasePlan(repo, tag, title, notes, files)
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Plan: %s %s\n", plan.Command, strings.Join(plan.Args, " "))
	if dry {
		fmt.Fprintln(cmd.OutOrStdout(), "Dry run: no release created.")
		return nil
	}
	return publish.PublishGitHubRelease(cmd.Context(), plan, false, nil, nil)
}}

func init() {
	rootCmd.AddCommand(publishCmd)
	publishCmd.AddCommand(publishGitHubCmd)
	publishGitHubCmd.Flags().String("repo", "", "GitHub repository owner/name (defaults to GITHUB_REPOSITORY)")
	publishGitHubCmd.Flags().String("tag", "", "release tag (defaults to v + release.version)")
	publishGitHubCmd.Flags().String("title", "", "release title")
	publishGitHubCmd.Flags().String("notes", "", "release notes (defaults to CHANGELOG.md)")
	publishGitHubCmd.Flags().StringSlice("file", nil, "artifact to attach (repeatable)")
	publishGitHubCmd.Flags().Bool("dry-run", false, "show the release plan without publishing")
	publishGitHubCmd.Flags().String("package-dir", "", "optionally package this artifact directory before publishing")
	publishGitHubCmd.Flags().String("package-output", "", "archive output path")
	publishGitHubCmd.Flags().String("package-format", "zip", "archive format: zip or tar.gz")
	publishGitHubCmd.Flags().String("manifest-output", "", "optionally generate and attach an artifact manifest")
}
