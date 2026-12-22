# `fe preflight`

Detects Python and Lua projects, checks for their runtimes, and runs
commands configured under preflight.checks in .fe.yaml.

Checks are read-only by default. Missing tools are reported with installation
guidance; Fe never installs software automatically.

## Usage

```sh
fe preflight [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--dry-run` | boolean | `false` | show repair guidance without executing commands (requires --fix) |
| `--fix` | boolean | `false` | show safe, targeted preflight repair guidance |
| `--json` | boolean | `false` | emit preflight checks as machine-readable JSON |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="preflight"
  :options='[
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "show repair guidance without executing commands (requires --fix)" },
  { name: "--fix", type: "boolean", default: false, repeatable: false, description: "show safe, targeted preflight repair guidance" },
  { name: "--json", type: "boolean", default: false, repeatable: false, description: "emit preflight checks as machine-readable JSON" },
  ]'
  preview="Preflight checks are read-only. Missing tools and safe repair guidance are reported."
  :json-preview='JSON.stringify({ checks: [{ name: "Python", ok: true, message: "python3 available" }] }, null, 2)'
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
