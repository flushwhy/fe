# Fe

Fe is a local CLI that connects your game or software project to its existing tools. It helps scaffold projects, run configured builds, export Godot projects, prepare assets, and publish builds.

## Install

Download the latest release for your platform from the [GitHub releases page](https://github.com/flushwhy/fe/releases/latest).

### Linux

Debian and Ubuntu users can install the matching `.deb` package:

```sh
sudo apt install ./fe_VERSION_amd64.deb
```

Or install a standalone binary:

```sh
curl -L https://github.com/flushwhy/fe/releases/latest/download/fe-linux-amd64 -o fe
chmod +x fe
sudo mv fe /usr/local/bin/
```

### Windows

Use the signed/portable release assets from the [GitHub releases page](https://github.com/flushwhy/fe/releases/latest). The Inno Setup installer is named `fe-<version>-windows-amd64-setup.exe` and adds Fe to PATH. Chocolatey is also supported:

```powershell
choco install fe
```

Scoop is also supported through the Fe bucket:

```powershell
scoop bucket add flushwhy https://github.com/flushwhy/scoop-bucket
scoop install fe
```

### RPM-based Linux

On Fedora, RHEL, openSUSE, and compatible distributions, install the matching RPM release asset:

```sh
sudo dnf install ./fe_VERSION_x86_64.rpm
```

Use `sudo zypper install ./fe_VERSION_x86_64.rpm` on openSUSE.

### FreeBSD

Download the matching FreeBSD release archive from the [GitHub releases page](https://github.com/flushwhy/fe/releases/latest), extract it, and place the `fe` executable somewhere on your PATH (for example `/usr/local/bin`).

### macOS

Install with Homebrew:

```sh
brew tap flushwhy/tap
brew install fe
```

Or download the standalone macOS binary from the releases page.

### Build from source

```sh
go install github.com/flushwhy/fe@latest
```

## Quick start

```sh
fe init go --name my-game
cd my-game
# Edit .fe.yaml for your project.
fe build
fe release
```

Project templates are downloaded from the [fe-templates repository](https://github.com/flushwhy/fe-templates) and cached locally.

## Project configuration

Fe reads an optional `.fe.yaml` file from the project directory. For example:

```yaml
itchio:
  username: ""
  game: ""

release:
  version: "1.2.3"

godot:
  executable: "godot"
  output_dir: "builds"

pack:
  input: "assets/sprites"
  output: "assets/spritesheet.png"

build:
  output_dir: "builds"
  targets:
    - name: linux-release
      platform: linux-x64
      cmd: "gcc -o builds/linux-x64/game src/main.c"
    - name: windows-release
      platform: windows-x64
      cmd: "x86_64-w64-mingw32-gcc -o builds/windows-x64/game.exe src/main.c"
```

When `check:` is omitted, `fe check` detects a root test command for Go, Cargo, Zig, Dune, JavaScript package scripts, or a Makefile test target. Pin a command explicitly when you want stable behavior:

```yaml
check:
  command: go
  args: ["test", "./..."]

package:
  dir: "dist"
```

For an existing project, `fe init --detect --dry-run` previews a minimal pinned config; `fe init --detect` writes it, refusing to replace an existing `.fe.yaml` unless `--force` is supplied. `fe package --dry-run` lists candidates from the ecosystem's one conventional output directory. A single candidate requires `--accept-detected`; multiple candidates require explicit `package.inputs` or `package.dir` configuration.

Configuration values can also be supplied through environment variables. Environment variables take priority over `.fe.yaml`, followed by Fe's conventions and defaults.

## Common commands

| Command | Purpose |
|---|---|
| `fe init` | Create a project from a template; `fe init --from-existing` drafts a starter config, while `fe init --detect --dry-run` previews pinned build/test commands. |
| `fe setup` | Read-only check of required and optional project tools. |
| `fe build` | Run configured build targets. |
| `fe export` | Export configured Godot presets. |
| `fe pack` | Pack sprites into a spritesheet. |
| `fe transcode` | Convert audio and video with FFmpeg. |
| `fe bmp` | Upload build output to itch.io with Butler. |
| `fe release` | Run the configured release workflow. |
| `fe repo` | Build a signed TUF update repository from build artifacts. |
| `fe validate` | Validate project configuration. |
| `fe doctor` | Diagnose local tools and configuration. |
| `fe inspect` | Detect project types and ecosystem markers. |
| `fe project status --json` | Report project context for editor integrations. |
| `fe preflight` | Inspect toolchains and run configured checks. |
| `fe sync` | Sync Fe-managed project files and required local tools. |
| `fe clean` | Remove Fe-managed files and registrations. |
| `fe add` | Configure editor and language-server tooling. |
| `fe install` | Install Odin source packages. |
| `fe check` | Run a configured check command or auto-detect a root test command; otherwise run available language-aware analyzers. |
| `fe manifest` | Write an artifact inventory and SHA-256 checksums; `fe manifest steamworks`, `winget`, and `scoop` generate store/package manifests. |
| `fe publish github` | Publish a GitHub release. |
| `fe add luals` | Generate Lua Language Server workspace settings (`--library` adds a stub/library path; `--force` permits overwrite). |
| `fe package` | Archive configured build artifacts; `--dry-run` previews safe detected candidates. |
| `fe changelog` | Generate release notes from Git history and tags. |
| `fe fix compile-commands` | Repair C/C++ compilation databases for clangd. |

Build and release lifecycle hooks can be configured under `hooks` in `.fe.yaml`. Each hook is a list of command strings and runs without a shell, so quote arguments containing spaces:

```yaml
hooks:
  pre_build:
    - 'python tools/check.py --mode "quick check"'
  post_build:
    - 'python tools/report.py'
  pre_release:
    - 'python tools/verify_release.py'
  post_release:
    - 'python tools/announce.py'
```

`fe build --dry-run` prints hook argv without executing it. Unknown Fe subcommands can be supplied by executable `fe-<name>` plugins found on PATH; Fe forwards remaining arguments and returns the plugin exit code.

Run `fe --help` or `fe <command> --help` for the available options.

### Editor integration

`fe project status --json` returns the current Fe project context for editors and other tools. Its output includes a `schema_version` so integrations can validate the response before using it:

```json
{
  "schema_version": 1,
  "fe_version": "1.0.0",
  "project": {
    "configured": true,
    "root": "/path/to/project",
    "config_file": "/path/to/project/.fe.yaml"
  }
}
```

When no project-local configuration is found, `configured` is `false` and both paths are empty strings. The command is read-only and never installs tools or changes project files.


## Godot projects

Configure export presets in Godot and commit `export_presets.cfg`. Fe can export all configured presets or a selected preset:

```sh
fe export --list-presets
fe export
fe export --preset "Windows Desktop"
```

Godot must be available on your PATH, or configured with `godot.executable`. Matching export templates and platform requirements must also be installed.

## Build output

Fe expects platform-specific build output under `builds/` when publishing with Butler:

```text
builds/
├── windows-x64/
├── linux-x64/
└── macos-arm64/
```

## Dependencies

Fe uses existing tools rather than replacing them. Install the tools required by your project separately.

| Command | Requires |
|---|---|
| `fe bmp` | [Butler](https://itch.io/docs/butler/) |
| `fe transcode` | [FFmpeg](https://ffmpeg.org/) |
| `fe build` | The compiler or build system used by your targets |

## Releases

See the [getting started guide](docs/getting-started.md) for a rebuildable project workflow, and the [release checklist](docs/releasing.md) for the stable release process.

## License

GPL-3.0
