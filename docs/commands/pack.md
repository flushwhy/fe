# `fe pack`

Reads PNG files from the input directory and stitches them horizontally.
By default, it creates one spritesheet. Configure pack.sheets in .fe.yaml
for separate sheets from named input directories.

Defaults (from convention):
  input:  assets/sprites/
  output: assets/spritesheet.png

Example:
  pack:
    sheets:
      player:
        input: assets/sprites/player
        output: assets/player.png
      npcs:
        input: assets/sprites/npcs
        output: assets/npcs.png

## Usage

```sh
fe pack [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--input` | string | `""` | directory containing PNG sprites |
| `--output` | string | `""` | output spritesheet path |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="pack"
  :options='[
  { name: "--input", type: "value", default: "\"\"", repeatable: false, description: "directory containing PNG sprites" },
  { name: "--output", type: "value", default: "\"\"", repeatable: false, description: "output spritesheet path" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
