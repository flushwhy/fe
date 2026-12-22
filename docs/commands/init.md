# `fe init`

Creates a new project directory with language-appropriate structure,
build files, and editor/LSP config stubs.

Supported languages: odin, c, cpp, zig, go

Examples:
  fe init odin --name mygame
  fe init c --name mylib
  fe init cpp --name myengine
  fe init zig --name mytool
  fe init go --name myapp --module github.com/you/myapp
  fe init --template cpp-raylib-xmake --name mygame
  fe init --detect --dry-run
  fe init --detect --force

--detect writes a minimal, pinned .fe.yaml from root build/test markers.
Named templates are downloaded from https://github.com/flushwhy/fe-templates and cached locally.
List available templates with: fe template list
Refresh a cached template with: fe template update `<template-id>`

Run fe init with no arguments in a terminal for an interactive setup.

## Usage

```sh
fe init [lang] --name <project> [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--detect` | boolean | `false` | detect root build and test commands and generate a pinned .fe.yaml |
| `--dry-run` | boolean | `false` | print generated .fe.yaml without writing it (with --detect) |
| `--force` | boolean | `false` | overwrite an existing .fe.yaml when using --from-existing or --detect |
| `--from-existing` | boolean | `false` | create a starter .fe.yaml for the current project |
| `--module` | string | `""` | Go module path (go only, e.g. github.com/you/myapp) |
| `--name` | string | `""` | project name / directory to create |
| `--template` | string | `""` | named template ID from flushwhy/fe-templates |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="init"
  :options='[
  { name: "--detect", type: "boolean", default: false, repeatable: false, description: "detect root build and test commands and generate a pinned .fe.yaml" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "print generated .fe.yaml without writing it (with --detect)" },
  { name: "--force", type: "boolean", default: false, repeatable: false, description: "overwrite an existing .fe.yaml when using --from-existing or --detect" },
  { name: "--from-existing", type: "boolean", default: false, repeatable: false, description: "create a starter .fe.yaml for the current project" },
  { name: "--module", type: "value", default: "\"\"", repeatable: false, description: "Go module path (go only, e.g. github.com/you/myapp)" },
  { name: "--name", type: "value", default: "\"\"", repeatable: false, description: "project name / directory to create" },
  { name: "--template", type: "value", default: "\"\"", repeatable: false, description: "named template ID from flushwhy/fe-templates" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
