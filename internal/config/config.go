package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// Config is the single typed representation of .fe.yaml + env vars + flags.
// Priority: env vars > .fe.yaml > conventions > defaults
type Config struct {
	Project   ProjectConfig   `mapstructure:"project"`
	Itchio    ItchioConfig    `mapstructure:"itchio"`
	Gumroad   GumroadConfig   `mapstructure:"gumroad"`
	Butler    ButlerConfig    `mapstructure:"butler"`
	Pack      PackConfig      `mapstructure:"pack"`
	Package   PackageConfig   `mapstructure:"package"`
	Check     CheckConfig     `mapstructure:"check"`
	Transcode TranscodeConfig `mapstructure:"transcode"`
	Build     BuildConfig     `mapstructure:"build"`
	Release   ReleaseConfig   `mapstructure:"release"`
	Godot     GodotConfig     `mapstructure:"godot"`
	Preflight PreflightConfig `mapstructure:"preflight"`
	Updates   UpdatesConfig   `mapstructure:"updates"`
	Hooks     HooksConfig     `mapstructure:"hooks"`
}

// ProjectConfig stores project metadata used by generated Fe configuration.
type ProjectConfig struct {
	Name string `mapstructure:"name"`
}

// HooksConfig defines optional argv-style lifecycle commands.
type HooksConfig struct {
	PreBuild    []string `mapstructure:"pre_build"`
	PostBuild   []string `mapstructure:"post_build"`
	PreRelease  []string `mapstructure:"pre_release"`
	PostRelease []string `mapstructure:"post_release"`
}

// UpdatesConfig configures signed TUF update repository publishing. The
// repository is a plain directory that can be served from any HTTPS host.
type UpdatesConfig struct {
	Product string `mapstructure:"product"`
	Channel string `mapstructure:"channel"`
	Keys    string `mapstructure:"keys"`
	Output  string `mapstructure:"output"`
}

// GumroadConfig maps stable release versions to their Gumroad product IDs.
type GumroadConfig struct {
	Stable map[string]string `mapstructure:"stable"`
}

type ItchioConfig struct {
	Username string `mapstructure:"username"`
	Game     string `mapstructure:"game"`
}

type ButlerConfig struct {
	Directory   string `mapstructure:"directory"`
	Userversion string `mapstructure:"userversion"`
}

type PackConfig struct {
	Input  string               `mapstructure:"input"`
	Output string               `mapstructure:"output"`
	Sheets map[string]PackSheet `mapstructure:"sheets"`
}

// PackageConfig optionally pins package input paths or a source directory.
type PackageConfig struct {
	Inputs []string `mapstructure:"inputs"`
	Dir    string   `mapstructure:"dir"`
}

// CheckConfig pins a single argv-style project check command.
type CheckConfig struct {
	Command string   `mapstructure:"command"`
	Args    []string `mapstructure:"args"`
}

// PackSheet configures one named spritesheet. Empty paths use conventions
// based on the pack input/output and the sheet name.
type PackSheet struct {
	Input  string `mapstructure:"input"`
	Output string `mapstructure:"output"`
}

type TranscodeConfig struct {
	InputFile       string `mapstructure:"inputFile"`
	OutputFile      string `mapstructure:"outputFile"`
	Codec           string `mapstructure:"codec"`
	Bitrate         string `mapstructure:"bitrate"`
	VideoCodec      string `mapstructure:"videoCodec"`
	AudioCodec      string `mapstructure:"audioCodec"`
	Preset          string `mapstructure:"preset"`
	CRF             string `mapstructure:"crf"`
	PixelFormat     string `mapstructure:"pixelFormat"`
	AudioBitrate    string `mapstructure:"audioBitrate"`
	AudioChannels   string `mapstructure:"audioChannels"`
	VideoFrameRate  string `mapstructure:"videoFrameRate"`
	VideoResolution string `mapstructure:"videoResolution"`
	StartTime       string `mapstructure:"startTime"`
	EndTime         string `mapstructure:"endTime"`
}

type GodotConfig struct {
	Executable string `mapstructure:"executable"`
	OutputDir  string `mapstructure:"output_dir"`
}

type PreflightConfig struct {
	Enabled bool             `mapstructure:"enabled"`
	Detect  bool             `mapstructure:"detect"`
	Checks  []PreflightCheck `mapstructure:"checks"`
}

type PreflightCheck struct {
	Name    string   `mapstructure:"name"`
	Command string   `mapstructure:"command"`
	Args    []string `mapstructure:"args"`
	Stage   string   `mapstructure:"stage"`
	Fix     string   `mapstructure:"fix"`
}

type BuildConfig struct {
	OutputDir string         `mapstructure:"output_dir"`
	Targets   []BuildTarget  `mapstructure:"targets"`
	Container ContainerBuild `mapstructure:"container"`
}

// ReleaseConfig contains release metadata independent of any publishing backend.
type ReleaseConfig struct {
	Version string `mapstructure:"version"`
}

type ContainerBuild struct {
	Image   string `mapstructure:"image"`
	Command string `mapstructure:"command"`
}

// BuildTarget represents one configured build. Name is optional so existing
// platform-only .fe.yaml targets remain valid.
type BuildTarget struct {
	Name     string            `mapstructure:"name"`
	Platform string            `mapstructure:"platform"`
	Cmd      string            `mapstructure:"cmd"`
	Output   string            `mapstructure:"output"`
	Inputs   []string          `mapstructure:"inputs"`
	Dir      string            `mapstructure:"dir"`
	Env      map[string]string `mapstructure:"env"`
}

// Load reads viper state into a typed Config, then overlays env vars.
func Load() (*Config, error) {
	var cfg Config

	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	applyEnvOverrides(&cfg)
	applyConventions(&cfg)
	if !viper.IsSet("preflight.detect") {
		cfg.Preflight.Detect = true
	}

	return &cfg, nil
}

// applyEnvOverrides maps well-known env vars onto the config struct.
// Env vars always win — CI secrets slot in here.
func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("ITCHIO_USERNAME"); v != "" {
		cfg.Itchio.Username = v
	}
	if v := os.Getenv("ITCHIO_GAME"); v != "" {
		cfg.Itchio.Game = v
	}
	if v := os.Getenv("FE_USERVERSION"); v != "" {
		cfg.Release.Version = v
	}
	if v := os.Getenv("FE_BUILD_DIR"); v != "" {
		cfg.Build.OutputDir = v
	}
}

// applyConventions fills in missing values using project folder conventions.
// Only sets a value if it isn't already configured.
func applyConventions(cfg *Config) {
	// Neutral keys win. Legacy Butler values remain supported as fallbacks.
	if cfg.Build.OutputDir == "" && cfg.Butler.Directory != "" {
		fmt.Fprintln(os.Stderr, "warning: butler.directory is deprecated; use build.output_dir")
		cfg.Build.OutputDir = cfg.Butler.Directory
	}
	if cfg.Release.Version == "" && cfg.Butler.Userversion != "" {
		fmt.Fprintln(os.Stderr, "warning: butler.userversion is deprecated; use release.version")
		cfg.Release.Version = cfg.Butler.Userversion
	}
	if cfg.Build.OutputDir == "" {
		cfg.Build.OutputDir = "builds"
	}
	// Keep the old fields populated for commands and integrations not yet migrated.
	cfg.Butler.Directory = cfg.Build.OutputDir
	cfg.Butler.Userversion = cfg.Release.Version
	if cfg.Godot.Executable == "" {
		cfg.Godot.Executable = "godot"
	}
	if cfg.Godot.OutputDir == "" {
		cfg.Godot.OutputDir = cfg.Build.OutputDir
	}
	if cfg.Pack.Input == "" {
		cfg.Pack.Input = "assets/sprites"
	}
	if cfg.Pack.Output == "" {
		cfg.Pack.Output = "assets/spritesheet.png"
	}
	if cfg.Transcode.OutputFile == "" {
		cfg.Transcode.OutputFile = "output.ogg"
	}
	if cfg.Updates.Channel == "" {
		cfg.Updates.Channel = "stable"
	}
	if cfg.Updates.Keys == "" {
		cfg.Updates.Keys = ".fe-keys"
	}
	if cfg.Updates.Output == "" {
		cfg.Updates.Output = "update-repo"
	}
}

// Validate checks that required fields are present for the given command.
func (c *Config) Validate(command string) []string {
	var errs []string

	switch command {
	case "bmp", "release":
		if c.Itchio.Username == "" {
			errs = append(errs, "itchio.username is required (set in .fe.yaml or ITCHIO_USERNAME env var)")
		}
		if c.Itchio.Game == "" {
			errs = append(errs, "itchio.game is required (set in .fe.yaml or ITCHIO_GAME env var)")
		}
	case "transcode":
		if c.Transcode.InputFile == "" {
			errs = append(errs, "transcode.inputFile is required (set --inputFile flag)")
		}
	case "pack":
		if len(c.Pack.Sheets) == 0 && c.Pack.Input == "" {
			errs = append(errs, "pack.input is required when pack.sheets is not configured (set --input or pack.input in .fe.yaml)")
		}
	case "build":
		if len(c.Build.Targets) == 0 {
			errs = append(errs, "build.targets is empty — add at least one target in .fe.yaml")
		}
		errs = append(errs, c.Build.ValidateTargets()...)
	}

	return errs
}

// ValidateTargets checks configured build entries without requiring any target
// names, preserving compatibility with existing platform-only configurations.
func (c BuildConfig) ValidateTargets() []string {
	var errs []string
	names := make(map[string]int)

	for i, target := range c.Targets {
		label := target.Name
		if label == "" {
			label = target.Platform
		}
		if strings.TrimSpace(target.Cmd) == "" {
			errs = append(errs, fmt.Sprintf("build.targets[%d] (%s) has no cmd", i, label))
		}
		if name := strings.TrimSpace(target.Name); name != "" {
			key := strings.ToLower(name)
			if previous, ok := names[key]; ok {
				errs = append(errs, fmt.Sprintf("build.targets[%d] name %q duplicates build.targets[%d] (target names are case-insensitive)", i, target.Name, previous))
			} else {
				names[key] = i
			}
		}
	}

	return errs
}

// DefaultYAML is the content written by `fe init`.
const DefaultYAML = `# fe configuration
# Docs: https://github.com/flushwhy/fe

# Optional: pull init templates from a remote source instead of built-ins.
# templates:
#   source: "https://github.com/flushwhy/fe-templates"

gumroad:
  # Map each stable version to its pre-created Gumroad product ID with no existing files.
  stable: {}

itchio:
  username: ""   # or set ITCHIO_USERNAME env var
  game: ""       # or set ITCHIO_GAME env var

release:
  version: ""              # optional — or set FE_USERVERSION env var

updates:
  # Optional: publish a signed TUF update repository from build artifacts.
  # product: "my-game"     # required to publish; the name update clients query for
  # channel: "stable"      # release channel recorded in target metadata
  # keys: ".fe-keys"       # where fe repo init stores the signing keys
  # output: "update-repo"  # repository directory to serve over HTTPS

godot:
  executable: "godot"     # executable name or path
  output_dir: "builds"    # export output root; platform subfolders are added automatically

pack:
  input: "assets/sprites"
  output: "assets/spritesheet.png"
  # Optional: pack separate sprite groups instead of one combined sheet.
  # sheets:
  #   player:
  #     input: "assets/sprites/player"
  #     output: "assets/player.png"
  #   npcs:
  #     input: "assets/sprites/npcs"
  #     output: "assets/npcs.png"

transcode:
  # Video outputs default to H.264/AAC MP4 settings; audio outputs use
  # the selected output extension and FFmpeg defaults unless overridden.
  # videoCodec: "libx264"
  # audioCodec: "aac"
  # preset: "medium"
  # crf: "20"
  # pixelFormat: "yuv420p"
  # audioBitrate: "192k"

build:
  output_dir: "builds"     # root folder containing platform subdirs
  # Optional: build inside a temporary Docker/Podman container.
  # Run with: fe build --container [--runtime docker|podman]
  # container:
  #   image: flushy/odin:nightly
  #   command: "odin build . -out:builds/game"
  targets:
    - name: linux-release
      platform: linux-x64
      cmd: "gcc -o builds/linux-x64/game src/main.c"
    - name: windows-release
      platform: windows-x64
      cmd: "x86_64-w64-mingw32-gcc -o builds/windows-x64/game.exe src/main.c"
    - name: macos-release
      platform: macos-arm64
      cmd: "gcc -o builds/macos-arm64/game src/main.c"
`

// SummaryLines returns a human-readable summary of active config values,
// masking empty fields so CI logs stay clean.
func (c *Config) SummaryLines() []string {
	lines := []string{
		fmt.Sprintf("  itch.io user : %s", maskEmpty(c.Itchio.Username)),
		fmt.Sprintf("  itch.io game : %s", maskEmpty(c.Itchio.Game)),
		fmt.Sprintf("  builds dir   : %s", c.Build.OutputDir),
		fmt.Sprintf("  userversion  : %s", maskEmpty(c.Release.Version)),
		fmt.Sprintf("  pack input   : %s", c.Pack.Input),
		fmt.Sprintf("  pack output  : %s", c.Pack.Output),
	}
	if len(c.Pack.Sheets) > 0 {
		lines = append(lines, fmt.Sprintf("  pack sheets  : %d named sheets", len(c.Pack.Sheets)))
	}

	if len(c.Build.Targets) > 0 {
		labels := make([]string, len(c.Build.Targets))
		for i, t := range c.Build.Targets {
			labels[i] = t.Platform
			if t.Name != "" {
				labels[i] = t.Name + " (" + t.Platform + ")"
			}
		}
		lines = append(lines, fmt.Sprintf("  build targets: %s", strings.Join(labels, ", ")))
	}

	return lines
}

func maskEmpty(s string) string {
	if s == "" {
		return "(not set)"
	}
	return s
}
