# `fe clean`

Removes only files recorded as Fe-managed. Modified files are preserved.
Use --all to clean every registered project, including records for deleted repositories.
Use --dry-run to preview changes without modifying anything.
Interactive terminals ask for confirmation before cleanup; use --yes to skip the prompt.

## Usage

```sh
fe clean [path] [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--all` | boolean | `false` | clean every registered project and remove stale records |
| `--dry-run` | boolean | `false` | show what would be removed without changing files |
| `--keep-uninstallers` | boolean | `false` | leave uninstall scripts for the script to remove itself |
| `--yes` | boolean | `false` | skip the interactive confirmation prompt |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="clean"
  :options='[
  { name: "--all", type: "boolean", default: false, repeatable: false, description: "clean every registered project and remove stale records" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "show what would be removed without changing files" },
  { name: "--keep-uninstallers", type: "boolean", default: false, repeatable: false, description: "leave uninstall scripts for the script to remove itself" },
  { name: "--yes", type: "boolean", default: false, repeatable: false, description: "skip the interactive confirmation prompt" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
