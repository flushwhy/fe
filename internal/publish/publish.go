package publish

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type Manifest struct{ Version, URL, SHA256, Architecture, Description string }
type Plan struct {
	Command string
	Args    []string
}

func Steamworks(m Manifest) string {
	return fmt.Sprintf("\"AppBuild\"\n{\n  \"Desc\" \"Fe %s\"\n  \"BuildOutput\" \".\\output\"\n  \"ContentRoot\" \".\"\n  \"Build\"\n  {\n    \"DepotBuildConfig\" \"depot_build_%s.vdf\"\n  }\n}\n", m.Version, m.Version)
}
func WinGet(m Manifest, identifier string) string {
	return fmt.Sprintf("PackageIdentifier: %s\nPackageVersion: %s\nInstallerType: portable\nInstallers:\n  - Architecture: %s\n    InstallerUrl: %s\n    InstallerSha256: %s\nManifestType: installer\nManifestVersion: 1.6.0\n", identifier, m.Version, defaultValue(m.Architecture, "x64"), m.URL, strings.ToUpper(m.SHA256))
}
func Scoop(m Manifest, name string) string {
	return fmt.Sprintf("{\n  \"version\": %q,\n  \"description\": %q,\n  \"url\": %q,\n  \"hash\": %q,\n  \"bin\": %q\n}\n", m.Version, defaultValue(m.Description, "Fe developer workflow CLI"), m.URL, strings.ToLower(m.SHA256), name)
}
func defaultValue(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
func GitHubReleasePlan(repo, tag, title, notes string, files []string) (Plan, error) {
	if strings.TrimSpace(repo) == "" || strings.TrimSpace(tag) == "" {
		return Plan{}, errors.New("GitHub release requires a repository and tag")
	}
	args := []string{"release", "create", tag, "--repo", repo, "--title", defaultValue(title, tag), "--notes", notes}
	args = append(args, files...)
	return Plan{Command: "gh", Args: args}, nil
}
func PublishGitHubRelease(ctx context.Context, plan Plan, dryRun bool, lookup func(string) (string, error), run func(context.Context, string, ...string) error) error {
	if dryRun {
		return nil
	}
	if lookup == nil {
		lookup = exec.LookPath
	}
	if _, err := lookup("gh"); err != nil {
		return errors.New("GitHub Releases publishing requires the GitHub CLI (gh) in PATH")
	}
	if os.Getenv("GH_TOKEN") == "" && os.Getenv("GITHUB_TOKEN") == "" {
		auth := exec.CommandContext(ctx, "gh", "auth", "status")
		if err := auth.Run(); err != nil {
			return errors.New("GitHub Releases publishing requires GH_TOKEN/GITHUB_TOKEN or an authenticated `gh` session (run `gh auth login`)")
		}
	}
	if run == nil {
		run = func(ctx context.Context, n string, a ...string) error { return exec.CommandContext(ctx, n, a...).Run() }
	}
	if err := run(ctx, plan.Command, plan.Args...); err != nil {
		return fmt.Errorf("publish GitHub release: %w", err)
	}
	return nil
}
