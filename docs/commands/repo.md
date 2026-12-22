# `fe repo`

Publishes the files in `<os>`-`<arch>` build subdirectories as a signed TUF
update repository: a static directory of metadata and target files that any
HTTPS file host can serve and any TUF client can verify.

The repository lets deployed applications receive verified updates from any
static file host — no update service required. The publishing keys live in
the configured keys directory; keep the root key offline and back it up,
because losing it cannot be repaired in-band.

Examples:
  fe repo init
  fe repo publish --version 1.2.3
  fe repo publish --version 1.2.3 --dir builds --output update-repo --dry-run

## Usage

```sh
fe repo [command]
```

## Options

This command has no command-specific options. The global `--config` flag is available on every command.

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="repo"
  :options="[]"
  preview="Example output — preview only; this command was not run."
/>

## `repo init`

```sh
fe repo init [flags]
```

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--keys` | string | `""` | signing key directory (defaults to updates.keys) |


<CommandDemo
  command="repo init"
  :options='[
  { name: "--keys", type: "value", default: "\"\"", repeatable: false, description: "signing key directory (defaults to updates.keys)" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## `repo publish`

```sh
fe repo publish [flags]
```

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--dir` | string | `""` | artifact directory with `<os>`-`<arch>` subdirectories (defaults to build.output_dir) |
| `--dry-run` | boolean | `false` | validate inputs and show the plan without writing |
| `--keys` | string | `""` | signing key directory (defaults to updates.keys) |
| `--output` | string | `""` | repository output directory (defaults to updates.output) |
| `--version` | string | `""` | release version (defaults to release.version) |


<CommandDemo
  command="repo publish"
  :options='[
  { name: "--dir", type: "value", default: "\"\"", repeatable: false, description: "artifact directory with <os>-<arch> subdirectories (defaults to build.output_dir)" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "validate inputs and show the plan without writing" },
  { name: "--keys", type: "value", default: "\"\"", repeatable: false, description: "signing key directory (defaults to updates.keys)" },
  { name: "--output", type: "value", default: "\"\"", repeatable: false, description: "repository output directory (defaults to updates.output)" },
  { name: "--version", type: "value", default: "\"\"", repeatable: false, description: "release version (defaults to release.version)" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
