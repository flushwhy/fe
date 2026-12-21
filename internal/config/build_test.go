package config

import (
	"io"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestBuildConfigValidateTargets(t *testing.T) {
	tests := []struct {
		name    string
		targets []BuildTarget
		want    []string
	}{
		{
			name: "accepts legacy unnamed targets",
			targets: []BuildTarget{
				{Platform: "linux-x64", Cmd: "make linux"},
				{Platform: "windows-x64", Cmd: "make windows"},
			},
		},
		{
			name: "requires command",
			targets: []BuildTarget{
				{Name: "linux-release", Platform: "linux-x64"},
			},
			want: []string{"build.targets[0] (linux-release) has no cmd"},
		},
		{
			name: "rejects duplicate names case insensitively",
			targets: []BuildTarget{
				{Name: "Release", Cmd: "make linux"},
				{Name: "release", Cmd: "make windows"},
			},
			want: []string{"build.targets[1] name \"release\" duplicates build.targets[0]"},
		},
		{
			name: "checks every target",
			targets: []BuildTarget{
				{Name: "debug", Cmd: "make debug"},
				{Name: "release", Cmd: "   "},
				{Name: "RELEASE", Cmd: "make release"},
			},
			want: []string{
				"build.targets[1] (release) has no cmd",
				"build.targets[2] name \"RELEASE\" duplicates build.targets[1]",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := (BuildConfig{Targets: tt.targets}).ValidateTargets()
			if len(errs) != len(tt.want) {
				t.Fatalf("got %d errors %v, want %d", len(errs), errs, len(tt.want))
			}
			for i, want := range tt.want {
				if !strings.Contains(errs[i], want) {
					t.Errorf("error %q does not contain %q", errs[i], want)
				}
			}
		})
	}
}

func TestNeutralBuildAndReleaseKeysTakePrecedenceOverLegacyButler(t *testing.T) {
	cfg := Config{Build: BuildConfig{OutputDir: "dist"}, Release: ReleaseConfig{Version: "2.0.0"}, Butler: ButlerConfig{Directory: "old-builds", Userversion: "1.0.0"}}
	applyConventions(&cfg)
	if cfg.Build.OutputDir != "dist" || cfg.Release.Version != "2.0.0" {
		t.Fatalf("neutral values changed: %#v", cfg)
	}
	if cfg.Butler.Directory != "dist" || cfg.Butler.Userversion != "2.0.0" {
		t.Fatalf("legacy aliases not synchronized: %#v", cfg.Butler)
	}
}

func TestLegacyButlerValuesFallbackToNeutralKeys(t *testing.T) {
	cfg := Config{Butler: ButlerConfig{Directory: "legacy-builds", Userversion: "1.2.3"}}
	applyConventions(&cfg)
	if cfg.Build.OutputDir != "legacy-builds" || cfg.Release.Version != "1.2.3" {
		t.Fatalf("legacy fallback not applied: %#v", cfg)
	}
}

func TestEnvironmentOverridesNeutralKeys(t *testing.T) {
	t.Setenv("FE_BUILD_DIR", "env-builds")
	t.Setenv("FE_USERVERSION", "9.8.7")
	cfg := Config{Build: BuildConfig{OutputDir: "yaml-builds"}, Release: ReleaseConfig{Version: "1.0.0"}}
	applyEnvOverrides(&cfg)
	applyConventions(&cfg)
	if cfg.Build.OutputDir != "env-builds" || cfg.Release.Version != "9.8.7" {
		t.Fatalf("env did not win: %#v", cfg)
	}
}

func TestLegacyFallbackWarnsAndNeutralKeysSuppressWarning(t *testing.T) {
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	legacy := Config{Butler: ButlerConfig{Directory: "old", Userversion: "1.0"}}
	applyConventions(&legacy)
	_ = w.Close()
	os.Stderr = old
	data, _ := io.ReadAll(r)
	_ = r.Close()
	if !strings.Contains(string(data), "butler.directory is deprecated") || !strings.Contains(string(data), "butler.userversion is deprecated") {
		t.Fatalf("missing deprecation warnings: %s", data)
	}
	r, w, err = os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	neutral := Config{Build: BuildConfig{OutputDir: "artifacts"}, Release: ReleaseConfig{Version: "2.0"}, Butler: ButlerConfig{Directory: "old", Userversion: "1.0"}}
	applyConventions(&neutral)
	_ = w.Close()
	os.Stderr = old
	data, _ = io.ReadAll(r)
	_ = r.Close()
	if len(data) != 0 {
		t.Fatalf("neutral keys should suppress warnings, got %s", data)
	}
}

func TestDefaultYAMLDoesNotEmitDeprecatedButlerKeys(t *testing.T) {
	if strings.Contains(DefaultYAML, "butler:") || strings.Contains(DefaultYAML, "butler.directory") || strings.Contains(DefaultYAML, "butler.userversion") {
		t.Fatalf("default generated config must use only neutral keys:\n%s", DefaultYAML)
	}
	if !strings.Contains(DefaultYAML, "output_dir:") || !strings.Contains(DefaultYAML, "version:") {
		t.Fatal("default config is missing neutral build/release keys")
	}
}

func TestDefaultYAMLHasNoDuplicateKeys(t *testing.T) {
	var document map[string]any
	if err := yaml.Unmarshal([]byte(DefaultYAML), &document); err != nil {
		t.Fatalf("DefaultYAML must parse strictly without duplicate keys: %v", err)
	}
	buildConfig, ok := document["build"].(map[string]any)
	if !ok {
		t.Fatalf("build must be a mapping, got %T", document["build"])
	}
	if buildConfig["output_dir"] != "builds" {
		t.Fatalf("build.output_dir = %#v", buildConfig["output_dir"])
	}
	targets, ok := buildConfig["targets"].([]any)
	if !ok || len(targets) != 3 {
		t.Fatalf("build.targets = %#v, want three targets", buildConfig["targets"])
	}
}

[executed on device: mac.local (effa804b-2506-43be-be11-e66a5653a621)]