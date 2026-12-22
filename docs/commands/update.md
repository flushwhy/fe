# `fe update`

Checks GitHub Releases for Fe updates and delegates package-managed installations
to their existing package manager. Fe does not change package-manager sources.

Examples:
  fe update check
  fe update
  fe update --channel rolling
  fe update --dry-run
  fe update --method auto

## Usage

```sh
fe update [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--channel` | string | `stable` | release channel: stable or rolling |
| `--dry-run` | boolean | `false` | show the exact update command without running it |
| `--method` | string | `auto` | installation method: auto, chocolatey, homebrew, apt, rpm, winget, scoop, inno-setup, microsoft-store, or direct |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="update"
  :options='[
  { name: "--channel", type: "value", default: "stable", repeatable: false, description: "release channel: stable or rolling" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "show the exact update command without running it" },
  { name: "--method", type: "value", default: "auto", repeatable: false, description: "installation method: auto, chocolatey, homebrew, apt, rpm, winget, scoop, inno-setup, microsoft-store, or direct" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## `update check`

```sh
fe update check [flags]
```

This command has no command-specific options. The global `--config` flag is available on every command.


<CommandDemo
  command="update check"
  :options="[]"
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
