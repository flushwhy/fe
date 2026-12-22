# `fe inspect`

Inspects a directory for common project and ecosystem markers.

This command is read-only: it does not execute project code, install tools,
or modify files. If multiple project types are present, Fe reports all of them.

Examples:
  fe inspect
  fe inspect ./addons/my-addon

## Usage

```sh
fe inspect [path] [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--json` | boolean | `false` | emit the inspection report as machine-readable JSON |
| `--no-cache` | boolean | `false` | bypass the local inspection cache |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="inspect"
  :options='[
  { name: "--json", type: "boolean", default: false, repeatable: false, description: "emit the inspection report as machine-readable JSON" },
  { name: "--no-cache", type: "boolean", default: false, repeatable: false, description: "bypass the local inspection cache" },
  ]'
  preview="Detected project types: Go. Inspection is read-only."
  :json-preview='JSON.stringify({ cache_hit: false, report: { root: "<project>", projects: [{ type: "Go", markers: ["go.mod"] }], suggestions: [{ project_type: "Go", command: "go", args: ["build", "./..."] }] } }, null, 2)'
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
