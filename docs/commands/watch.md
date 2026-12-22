# `fe watch`

Detects an O3DE project or Gem from its manifests and watches source files.
Source changes trigger an incremental CMake build when configured. Lua and asset changes are
reported for O3DE's existing Asset Processor/reload pipeline; Fe does not
restart the editor or claim to hot-reload native C++ modules.

Run from a project or Gem directory:
  fe watch
  fe watch --build-dir build/linux
  fe watch --target MyGem --target MyGem.Editor
  fe watch --ignore-dir Assets generated cache

## Usage

```sh
fe watch [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--build-dir` | string | `""` | configured CMake build directory (auto-detected when possible) |
| `--debounce` | duration | `500ms` | quiet period after file changes before rebuilding |
| `--ignore-dir` | stringArray | `nil` | additional directory name to ignore (repeatable) |
| `--path` | string | `.` | workspace directory to detect and watch |
| `--target` | stringArray | `nil` | CMake target to build for C++ changes (repeatable) |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="watch"
  :options='[
  { name: "--build-dir", type: "value", default: "\"\"", repeatable: false, description: "configured CMake build directory (auto-detected when possible)" },
  { name: "--debounce", type: "value", default: "500ms", repeatable: false, description: "quiet period after file changes before rebuilding" },
  { name: "--ignore-dir", type: "value", default: "nil", repeatable: true, description: "additional directory name to ignore (repeatable)" },
  { name: "--path", type: "value", default: ".", repeatable: false, description: "workspace directory to detect and watch" },
  { name: "--target", type: "value", default: "nil", repeatable: true, description: "CMake target to build for C++ changes (repeatable)" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
