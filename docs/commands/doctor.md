# `fe doctor`

Inspects the current project directory, detects the language, and checks:

  • Required binaries are in PATH (clangd, bear, ols, zls, gopls, etc.)
  • LSP config files exist and are valid (.clangd, ols.json, zls.json)
  • compile_commands.json exists and is not an empty stub (C/C++)
  • cmake has EXPORT_COMPILE_COMMANDS set (C++ cmake projects)
  • go.mod exists (Go projects)

Exit code 0 if all checks pass. Non-zero if anything fails (CI-safe).

Run 'fe add `<tool>`' to fix most issues.

## Usage

```sh
fe doctor [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--dry-run` | boolean | `false` | show repair actions without changing files (requires --fix) |
| `--fix` | boolean | `false` | apply safe, targeted repairs for supported blockers |
| `--json` | boolean | `false` | emit check results as machine-readable JSON |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="doctor"
  :options='[
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "show repair actions without changing files (requires --fix)" },
  { name: "--fix", type: "boolean", default: false, repeatable: false, description: "apply safe, targeted repairs for supported blockers" },
  { name: "--json", type: "boolean", default: false, repeatable: false, description: "emit check results as machine-readable JSON" },
  ]'
  preview="Doctor reports project checks, required tools, and suggested fixes."
  :json-preview='JSON.stringify({ checks: [{ name: "project type", ok: true, message: "Go project detected" }, { name: "gopls", ok: false, message: "not found in PATH", fix: "go install golang.org/x/tools/gopls@latest" }] }, null, 2)'
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
