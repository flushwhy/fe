# `fe build`

Runs the build commands defined in .fe.yaml build.targets.

Example .fe.yaml:
  build:
    targets:
      - name: linux-release
        platform: linux-x64
        cmd: "gcc -o builds/linux-x64/game src/main.c"
      - name: windows-release
        platform: windows-x64
        cmd: "x86_64-w64-mingw32-gcc -o builds/windows-x64/game.exe src/main.c"

Use --target to select a named target, --platform to build every target for
one platform, or --list-targets to inspect the configured targets. Existing
platform-only configurations remain supported.

When no build targets are configured, Fe detects a supported build system from
project-root files and runs its conventional build command. Define build.targets
in .fe.yaml to pin the build behavior explicitly.

## Usage

```sh
fe build [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--container` | boolean | `false` | build in a temporary container |
| `--dry-run` | boolean | `false` | show build plan without executing targets |
| `--json` | boolean | `false` | emit a machine-readable build plan (requires --dry-run) |
| `--list-targets` | boolean | `false` | list configured build targets without running them |
| `--no-cache` | boolean | `false` | disable the declared-input build cache |
| `--platform` | string | `""` | build all targets for this platform (e.g. linux-x64) |
| `--runtime` | string | `docker` | container runtime to use: docker or podman |
| `--target` | string | `""` | build one named target from build.targets |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="build"
  :options='[
  { name: "--container", type: "boolean", default: false, repeatable: false, description: "build in a temporary container" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "show build plan without executing targets" },
  { name: "--json", type: "boolean", default: false, repeatable: false, description: "emit a machine-readable build plan (requires --dry-run)" },
  { name: "--list-targets", type: "boolean", default: false, repeatable: false, description: "list configured build targets without running them" },
  { name: "--no-cache", type: "boolean", default: false, repeatable: false, description: "disable the declared-input build cache" },
  { name: "--platform", type: "value", default: "\"\"", repeatable: false, description: "build all targets for this platform (e.g. linux-x64)" },
  { name: "--runtime", type: "value", default: "docker", repeatable: false, description: "container runtime to use: docker or podman" },
  { name: "--target", type: "value", default: "\"\"", repeatable: false, description: "build one named target from build.targets" },
  ]'
  preview="Detected go.mod → go build ./..."
  :json-preview='JSON.stringify({ build_source: "detected", detected_command: "go build ./...", dry_run: true, targets: [] }, null, 2)'
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
