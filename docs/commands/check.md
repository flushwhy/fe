# `fe check`

Detects project languages and runs installed static analyzers without modifying files.

  Go:         go vet ./...
  C/C++:      clang-tidy (requires compile_commands.json)
  Python:     ruff check .
  JavaScript: eslint .

When .fe.yaml has no check.command, Fe detects a root test command from
Go, Cargo, Zig, Dune, package.json, or a Makefile test target. Use --dry-run
--json to inspect the selected command without executing it.

If a supported language is found but its analyzer is missing, the command prints
what to install to enable that check. The command fails if an analyzer finds
problems or no applicable analyzer can run.

## Usage

```sh
fe check [path] [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--dry-run` | boolean | `false` | show the selected check command without executing it |
| `--json` | boolean | `false` | emit a machine-readable check plan (requires --dry-run) |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="check"
  :options='[
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "show the selected check command without executing it" },
  { name: "--json", type: "boolean", default: false, repeatable: false, description: "emit a machine-readable check plan (requires --dry-run)" },
  ]'
  preview="Detected go.mod → go test ./..."
  :json-preview='JSON.stringify({ check_source: "detected", detected_command: "go test ./...", dry_run: true }, null, 2)'
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
