# `fe changelog`

Generates Markdown release notes from commits after the latest reachable tag.
Use --from and --to to select an explicit commit range. Conventional Commit
types are grouped into sections; breaking changes are called out.

## Usage

```sh
fe changelog [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--from` | string | `""` | starting tag or commit (defaults to latest reachable tag) |
| `--output` (-o) | string | `-` | Markdown output path (use - for stdout) |
| `--to` | string | `HEAD` | ending tag or commit |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="changelog"
  :options='[
  { name: "--from", type: "value", default: "\"\"", repeatable: false, description: "starting tag or commit (defaults to latest reachable tag)" },
  { name: "--output", type: "value", default: "-", repeatable: false, description: "Markdown output path (use - for stdout)" },
  { name: "--to", type: "value", default: "HEAD", repeatable: false, description: "ending tag or commit" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
