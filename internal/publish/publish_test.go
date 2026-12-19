package publish

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestManifestGenerators(t *testing.T) {
	m := Manifest{Version: "1.2.3", URL: "https://example.test/fe.zip", SHA256: "aabb", Architecture: "x64"}
	if s := Steamworks(m); !strings.Contains(s, "AppBuild") || !strings.Contains(s, "1.2.3") {
		t.Fatal(s)
	}
	if s := WinGet(m, "Flushwhy.Fe"); !strings.Contains(s, "PackageIdentifier: Flushwhy.Fe") || !strings.Contains(s, "AABB") {
		t.Fatal(s)
	}
	if s := Scoop(m, "fe.exe"); !strings.Contains(s, "fe.exe") || !strings.Contains(s, "1.2.3") {
		t.Fatal(s)
	}
}
func TestGitHubReleaseDryRunNeedsNoCLIOrToken(t *testing.T) {
	p, e := GitHubReleasePlan("owner/repo", "v1.0.0", "Fe 1.0.0", "notes", []string{"fe.zip"})
	if e != nil {
		t.Fatal(e)
	}
	called := false
	e = PublishGitHubRelease(context.Background(), p, true, func(string) (string, error) { called = true; return "", errors.New("missing") }, nil)
	if e != nil || called {
		t.Fatalf("dry run should not probe gh: %v", e)
	}
}
func TestGitHubReleaseMissingCLIIsClear(t *testing.T) {
	p, _ := GitHubReleasePlan("owner/repo", "v1", "", "", nil)
	e := PublishGitHubRelease(context.Background(), p, false, func(string) (string, error) { return "", errors.New("missing") }, nil)
	if e == nil || !strings.Contains(e.Error(), "GitHub CLI") {
		t.Fatalf("%v", e)
	}
}
