# `fe package`

Packages the contents of the configured build directory without changing
source files. Symlinks and non-regular files are excluded.

Examples:
  fe package --format zip
  fe package --dir builds/linux-x64 --format tar.gz --version 1.2.0

When package.inputs and package.dir are not configured, Fe can suggest files
from the detected ecosystem's conventional output directory. Review them with
--dry-run, then explicitly accept a single candidate with --accept-detected.

## Usage

```sh
fe package [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--accept-detected` | boolean | `false` | accept a single detected artifact candidate for packaging |
| `--dir` | string | `""` | directory containing build artifacts (defaults to package.dir or build.output_dir) |
| `--dry-run` | boolean | `false` | list detected artifact candidates without creating an archive |
| `--format` | string | `zip` | archive format: zip or tar.gz |
| `--name` | string | `""` | package name (defaults to the current directory name) |
| `--output` (-o) | string | `""` | archive output path (defaults to dist/`<name>`-`<version>`.`<format>`) |
| `--version` | string | `""` | package version (defaults to FE_USERVERSION or dev) |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="package"
  :options='[
  { name: "--accept-detected", type: "boolean", default: false, repeatable: false, description: "accept a single detected artifact candidate for packaging" },
  { name: "--dir", type: "value", default: "\"\"", repeatable: false, description: "directory containing build artifacts (defaults to package.dir or build.output_dir)" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "list detected artifact candidates without creating an archive" },
  { name: "--format", type: "value", default: "zip", repeatable: false, description: "archive format: zip or tar.gz" },
  { name: "--name", type: "value", default: "\"\"", repeatable: false, description: "package name (defaults to the current directory name)" },
  { name: "--output", type: "value", default: "\"\"", repeatable: false, description: "archive output path (defaults to dist/<name>-<version>.<format>)" },
  { name: "--version", type: "value", default: "\"\"", repeatable: false, description: "package version (defaults to FE_USERVERSION or dev)" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
