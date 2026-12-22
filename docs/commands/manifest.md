# `fe manifest`

Scans a build output directory and records each file's relative path, platform folder, size, and SHA-256 checksum.

## Usage

```sh
fe manifest [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--dir` | string | `""` | artifact directory (defaults to build.output_dir) |
| `--output` | string | `""` | manifest path (defaults to `<dir>`/artifact-manifest.json) |
| `--version` | string | `""` | artifact version (defaults to release.version) |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="manifest"
  :options='[
  { name: "--dir", type: "value", default: "\"\"", repeatable: false, description: "artifact directory (defaults to build.output_dir)" },
  { name: "--output", type: "value", default: "\"\"", repeatable: false, description: "manifest path (defaults to <dir>/artifact-manifest.json)" },
  { name: "--version", type: "value", default: "\"\"", repeatable: false, description: "artifact version (defaults to release.version)" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## `manifest scoop`

```sh
fe manifest scoop [flags]
```

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--arch` | string | `x64` | architecture |
| `--dry-run` | boolean | `false` | print generated manifest without writing a file |
| `--name` | string | `fe.exe` | executable or package name |
| `--output` | string | `""` | write generated manifest to this file |
| `--sha256` | string | `""` | artifact SHA-256 |
| `--url` | string | `""` | installer or archive URL |
| `--version` | string | `""` | release version |


<CommandDemo
  command="manifest scoop"
  :options='[
  { name: "--arch", type: "value", default: "x64", repeatable: false, description: "architecture" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "print generated manifest without writing a file" },
  { name: "--name", type: "value", default: "fe.exe", repeatable: false, description: "executable or package name" },
  { name: "--output", type: "value", default: "\"\"", repeatable: false, description: "write generated manifest to this file" },
  { name: "--sha256", type: "value", default: "\"\"", repeatable: false, description: "artifact SHA-256" },
  { name: "--url", type: "value", default: "\"\"", repeatable: false, description: "installer or archive URL" },
  { name: "--version", type: "value", default: "\"\"", repeatable: false, description: "release version" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## `manifest steamworks`

```sh
fe manifest steamworks [flags]
```

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--arch` | string | `x64` | architecture |
| `--dry-run` | boolean | `false` | print generated manifest without writing a file |
| `--name` | string | `fe.exe` | executable or package name |
| `--output` | string | `""` | write generated manifest to this file |
| `--sha256` | string | `""` | artifact SHA-256 |
| `--url` | string | `""` | installer or archive URL |
| `--version` | string | `""` | release version |


<CommandDemo
  command="manifest steamworks"
  :options='[
  { name: "--arch", type: "value", default: "x64", repeatable: false, description: "architecture" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "print generated manifest without writing a file" },
  { name: "--name", type: "value", default: "fe.exe", repeatable: false, description: "executable or package name" },
  { name: "--output", type: "value", default: "\"\"", repeatable: false, description: "write generated manifest to this file" },
  { name: "--sha256", type: "value", default: "\"\"", repeatable: false, description: "artifact SHA-256" },
  { name: "--url", type: "value", default: "\"\"", repeatable: false, description: "installer or archive URL" },
  { name: "--version", type: "value", default: "\"\"", repeatable: false, description: "release version" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## `manifest winget`

```sh
fe manifest winget [flags]
```

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--arch` | string | `x64` | architecture |
| `--dry-run` | boolean | `false` | print generated manifest without writing a file |
| `--name` | string | `fe.exe` | executable or package name |
| `--output` | string | `""` | write generated manifest to this file |
| `--sha256` | string | `""` | artifact SHA-256 |
| `--url` | string | `""` | installer or archive URL |
| `--version` | string | `""` | release version |


<CommandDemo
  command="manifest winget"
  :options='[
  { name: "--arch", type: "value", default: "x64", repeatable: false, description: "architecture" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "print generated manifest without writing a file" },
  { name: "--name", type: "value", default: "fe.exe", repeatable: false, description: "executable or package name" },
  { name: "--output", type: "value", default: "\"\"", repeatable: false, description: "write generated manifest to this file" },
  { name: "--sha256", type: "value", default: "\"\"", repeatable: false, description: "artifact SHA-256" },
  { name: "--url", type: "value", default: "\"\"", repeatable: false, description: "installer or archive URL" },
  { name: "--version", type: "value", default: "\"\"", repeatable: false, description: "release version" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
