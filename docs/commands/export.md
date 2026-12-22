# `fe export`

Exports every preset in export_presets.cfg to Butler-compatible folders under builds/.

Godot must be installed and its export templates/platform requirements must be ready.
Use --preset to export one named preset.

## Usage

```sh
fe export [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--list-presets` | boolean | `false` | list configured presets and expected output paths without exporting |
| `--preset` | string | `""` | export only this exact Godot preset name |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="export"
  :options='[
  { name: "--list-presets", type: "boolean", default: false, repeatable: false, description: "list configured presets and expected output paths without exporting" },
  { name: "--preset", type: "value", default: "\"\"", repeatable: false, description: "export only this exact Godot preset name" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
