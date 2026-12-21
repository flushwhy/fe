package build

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/flushwhy/fe/internal/config"
)

func TestRun(t *testing.T) {
	targets := []config.BuildTarget{
		{Platform: "linux-x64", Cmd: "gcc -o builds/linux-x64/game src/main.c"},
		{Platform: "windows-x64", Cmd: "x86_64-w64-mingw32-gcc -o builds/windows-x64/game.exe src/main.c"},
	}

	t.Run("fails with no targets", func(t *testing.T) {
		err := Run(config.BuildConfig{}, Options{}, nil)
		if err == nil || !strings.Contains(err.Error(), "no build targets") {
			t.Errorf("expected no targets error, got: %v", err)
		}
	})

	t.Run("builds all targets", func(t *testing.T) {
		var ran []string
		runner := func(cmd string) error {
			ran = append(ran, cmd)
			return nil
		}

		err := Run(config.BuildConfig{Targets: targets}, Options{}, runner)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(ran) != 2 {
			t.Errorf("expected 2 commands run, got %d", len(ran))
		}
	})

	t.Run("filters by platform", func(t *testing.T) {
		var ran []string
		runner := func(cmd string) error {
			ran = append(ran, cmd)
			return nil
		}

		err := Run(config.BuildConfig{Targets: targets}, Options{Platform: "linux-x64"}, runner)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(ran) != 1 || !strings.Contains(ran[0], "gcc") {
			t.Errorf("expected 1 linux command, got %v", ran)
		}
	})

	t.Run("fails on unknown platform", func(t *testing.T) {
		err := Run(config.BuildConfig{Targets: targets}, Options{Platform: "dos-x16"}, nil)
		if err == nil || !strings.Contains(err.Error(), "dos-x16") {
			t.Errorf("expected platform not found error, got: %v", err)
		}
	})

	t.Run("selects a named target", func(t *testing.T) {
		named := []config.BuildTarget{
			{Name: "linux-debug", Platform: "linux-x64", Cmd: "make debug"},
			{Name: "linux-release", Platform: "linux-x64", Cmd: "make release"},
		}
		var ran []string
		err := Run(config.BuildConfig{Targets: named}, Options{Target: "LINUX-RELEASE"}, func(cmd string) error {
			ran = append(ran, cmd)
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(ran) != 1 || ran[0] != "make release" {
			t.Fatalf("expected only release target, got %v", ran)
		}
	})

	t.Run("fails on unknown target", func(t *testing.T) {
		err := Run(config.BuildConfig{Targets: targets}, Options{Target: "missing"}, nil)
		if err == nil || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("expected missing target error, got %v", err)
		}
	})

	t.Run("rejects duplicate target names", func(t *testing.T) {
		duplicate := []config.BuildTarget{
			{Name: "release", Platform: "linux-x64", Cmd: "make linux"},
			{Name: "release", Platform: "windows-x64", Cmd: "make windows"},
		}
		err := Run(config.BuildConfig{Targets: duplicate}, Options{Target: "release"}, nil)
		if err == nil || !strings.Contains(err.Error(), "not unique") {
			t.Fatalf("expected duplicate target error, got %v", err)
		}
	})

	t.Run("rejects target and platform together", func(t *testing.T) {
		err := Run(config.BuildConfig{Targets: targets}, Options{Target: "release", Platform: "linux-x64"}, nil)
		if err == nil || !strings.Contains(err.Error(), "either --target or --platform") {
			t.Fatalf("expected mutually exclusive selector error, got %v", err)
		}
	})

	t.Run("propagates runner error", func(t *testing.T) {
		runner := func(cmd string) error {
			return errors.New("compiler not found")
		}

		err := Run(config.BuildConfig{Targets: targets[:1]}, Options{}, runner)
		if err == nil || !strings.Contains(err.Error(), "compiler not found") {
			t.Errorf("expected runner error to propagate, got: %v", err)
		}
	})
}

func TestRunTargetErrorIncludesTargetAndConfiguredCommand(t *testing.T) {
	target := config.BuildTarget{
		Name:     "linux-release",
		Platform: "linux-x64",
		Cmd:      "gcc -o game src/main.c",
	}
	err := RunTarget(target, func(string) error {
		return errors.New("compiler failed")
	})
	if err == nil {
		t.Fatal("expected build target error")
	}
	for _, want := range []string{"linux-release", "gcc -o game src/main.c", "compiler failed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("RunTarget() error = %q, want it to contain %q", err, want)
		}
	}
}

func TestDefaultRunnerExplainsWhenExecutableCannotStart(t *testing.T) {
	err := DefaultRunner("fe-command-that-does-not-exist-for-this-test")
	if err == nil {
		t.Fatal("expected missing executable error")
	}
	if !strings.Contains(err.Error(), "could not start command") {
		t.Fatalf("DefaultRunner() error = %q, want a start-failure explanation", err)
	}
}

func TestSplitCommandQuotesAndEscapes(t *testing.T) {
	want := []string{"compiler", "source file.c", "two words", "escaped value"}
	got, err := SplitCommand(`compiler "source file.c" 'two words' escaped\ value`)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("arg %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSplitCommandRejectsUnclosedQuote(t *testing.T) {
	if _, err := SplitCommand(`cc "unfinished`); err == nil {
		t.Fatal("expected quote error")
	}
}

func TestRunCachesTargetsWithDeclaredInputs(t *testing.T) {
	dir := t.TempDir()
	input := dir + "/input.txt"
	if err := os.WriteFile(input, []byte("one"), 0644); err != nil {
		t.Fatal(err)
	}
	target := config.BuildTarget{Name: "cached", Cmd: "echo cached", Inputs: []string{input}}
	calls := 0
	runner := func(string) error { calls++; return nil }
	opts := Options{CacheDir: dir + "/cache"}
	if err := Run(config.BuildConfig{Targets: []config.BuildTarget{target}}, opts, runner); err != nil {
		t.Fatal(err)
	}
	if err := Run(config.BuildConfig{Targets: []config.BuildTarget{target}}, opts, runner); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("runner called %d times, want 1", calls)
	}
	if err := os.WriteFile(input, []byte("two"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Run(config.BuildConfig{Targets: []config.BuildTarget{target}}, opts, runner); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("runner called %d times after input change, want 2", calls)
	}
}

func TestRunAppliesWorkingDirectoryAndEnvironment(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0755); err != nil {
		t.Fatal(err)
	}
	target := config.BuildTarget{Name: "env-dir", Cmd: `sh -c 'printf "%s:%s" "$PWD" "$FE_TEST_VALUE" > result.txt'`, Dir: work, Env: map[string]string{"FE_TEST_VALUE": "from-fe"}, Output: "result.txt"}
	if err := Run(config.BuildConfig{Targets: []config.BuildTarget{target}}, Options{}, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(work, "result.txt"))
	if err != nil {
		t.Fatal(err)
	}
	resolvedWork, err := filepath.EvalSymlinks(work)
	if err != nil {
		t.Fatal(err)
	}
	want := resolvedWork + ":from-fe"
	if string(data) != want {
		t.Fatalf("output = %q, want %q", data, want)
	}
}

func TestRunInvalidatesCacheWhenDeclaredOutputMissingOrModified(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.WriteFile("input", []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	target := config.BuildTarget{Name: "output", Cmd: `sh -c 'printf built > result'`, Inputs: []string{"input"}, Output: "result"}
	calls := 0
	runner := func(string) error { calls++; return os.WriteFile("result", []byte("built"), 0644) }
	opts := Options{CacheDir: filepath.Join(root, ".fe", "cache")}
	for i := 0; i < 2; i++ {
		if err := Run(config.BuildConfig{Targets: []config.BuildTarget{target}}, opts, runner); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("calls after cache hit=%d, want 1", calls)
	}
	if err := os.Remove("result"); err != nil {
		t.Fatal(err)
	}
	if err := Run(config.BuildConfig{Targets: []config.BuildTarget{target}}, opts, runner); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls after missing output=%d, want 2", calls)
	}
	if err := os.WriteFile("result", []byte("modified"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Run(config.BuildConfig{Targets: []config.BuildTarget{target}}, opts, runner); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Fatalf("calls after modified output=%d, want 3", calls)
	}
}

func TestRunHooksExecutesAndDryRunSkips(t *testing.T) {
	var ran []string
	runner := func(command string) error { ran = append(ran, command); return nil }
	if err := RunHooks([]string{`tool "two words"`}, true, runner); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 0 {
		t.Fatalf("dry run executed hooks: %#v", ran)
	}
	if err := RunHooks([]string{`tool "two words"`}, false, runner); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 1 || ran[0] != `tool "two words"` {
		t.Fatalf("unexpected hooks: %#v", ran)
	}
}

func TestRebuildReasonIdentifiesChangedDeclaredInput(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, ".fe", "cache")
	input := filepath.Join(root, "main.c")
	if err := os.WriteFile(input, []byte("int main(void) { return 0; }"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldDir) })
	target := config.BuildTarget{Name: "app", Platform: "linux-x64", Cmd: "cc main.c -o app", Inputs: []string{"main.c"}}
	reason, state, err := rebuildReason(target, cache)
	if err != nil {
		t.Fatal(err)
	}
	if reason != "no previous successful build record" {
		t.Fatalf("unexpected initial reason: %s", reason)
	}
	if err := saveTargetCacheState(target, cache, state); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, []byte("int main(void) { return 1; }"), 0o644); err != nil {
		t.Fatal(err)
	}
	reason, _, err = rebuildReason(target, cache)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reason, "declared input changed: main.c") {
		t.Fatalf("expected exact input reason, got %q", reason)
	}
}

func TestRebuildReasonIdentifiesChangedCommand(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	oldDir, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldDir) })
	target := config.BuildTarget{Name: "app", Cmd: "cc a.c", Inputs: []string{}}
	_, state, err := rebuildReason(target, cache)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveTargetCacheState(target, cache, state); err != nil {
		t.Fatal(err)
	}
	target.Cmd = "clang a.c"
	reason, _, err := rebuildReason(target, cache)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reason, "build.targets[].cmd") {
		t.Fatalf("expected command-change reason, got %q", reason)
	}
}

func TestRebuildReasonStoresHashedEnvironmentValues(t *testing.T) {
	root := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	if err := os.WriteFile("input.txt", []byte("input"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := config.BuildTarget{Name: "env-hash", Platform: "test", Cmd: "true", Inputs: []string{"input.txt"}, Env: map[string]string{"TOKEN": "sensitive-value", "MODE": "release"}}
	_, state, err := rebuildReason(target, filepath.Join(root, ".fe", "cache"))
	if err != nil {
		t.Fatal(err)
	}
	if state.Env["TOKEN"] == "sensitive-value" || len(state.Env["TOKEN"]) != 64 {
		t.Fatalf("environment value was not hashed: %#v", state.Env)
	}
	if state.Env["MODE"] == "release" || len(state.Env["MODE"]) != 64 {
		t.Fatalf("environment value was not hashed: %#v", state.Env)
	}
	cacheDir := filepath.Join(root, ".fe", "cache")
	if err := saveTargetCacheState(target, cacheDir, state); err != nil {
		t.Fatal(err)
	}
	reason, _, err := rebuildReason(target, cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reason, "environment overrides changed") {
		t.Fatalf("unchanged environment incorrectly invalidated cache: %s", reason)
	}
	target.Env["TOKEN"] = "changed-secret"
	reason, _, err = rebuildReason(target, cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reason, "environment overrides changed") {
		t.Fatalf("changed environment did not invalidate cache: %s", reason)
	}
}

func TestSplitCommandPreservesWindowsBackslashes(t *testing.T) {
	got, err := splitCommand(`cl.exe C:\tools\mingw64\bin\gcc.exe`, "windows")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"cl.exe", `C:\tools\mingw64\bin\gcc.exe`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SplitCommand() = %#v, want %#v", got, want)
	}
	quoted, err := splitCommand(`cl.exe "C:\Program Files\SDK\src.c"`, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(quoted, []string{"cl.exe", `C:\Program Files\SDK\src.c`}) {
		t.Fatalf("quoted Windows path = %#v", quoted)
	}
	unc, err := splitCommand(`cl.exe \\server\share\fe.exe`, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(unc, []string{"cl.exe", `\\server\share\fe.exe`}) {
		t.Fatalf("UNC path = %#v", unc)
	}
}

[executed on device: mac.local (effa804b-2506-43be-be11-e66a5653a621)]