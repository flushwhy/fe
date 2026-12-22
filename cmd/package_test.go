package cmd

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDiscoverPackageCandidatesOnlyReadsSingleSafeOutputDirectory(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "dist")
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"app.js", "app.map"} {
		if err := os.WriteFile(filepath.Join(out, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "unrelated.txt"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := discoverPackageCandidates(root, "dist")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join("dist", "app.js"), filepath.Join("dist", "app.map")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	if _, err := discoverPackageCandidates(root, "../outside"); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}

func TestStagePackageInputsRejectsTraversalAndCopiesOnlySelectedFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "chosen.bin"), []byte("chosen"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "other.bin"), []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := stagePackageInputs(root, []string{"../outside"}); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
	staging, err := stagePackageInputs(root, []string{"chosen.bin"})
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(staging)
	entries, err := os.ReadDir(staging)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "chosen.bin" {
		t.Fatalf("unexpected staged files: %#v", entries)
	}
}

func TestDiscoverPackageCandidatesRejectsSymlinkedOutputDirectory(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "payload.bin"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "bin")); err != nil {
		t.Fatal(err)
	}
	if _, err := discoverPackageCandidates(root, "bin"); err == nil {
		t.Fatal("expected symlinked output directory to be rejected")
	}
}
