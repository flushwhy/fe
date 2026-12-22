# `fe project`

Inspect the current Fe project.

## Usage

```sh
fe project [command]
```

## Options

This command has no command-specific options. The global `--config` flag is available on every command.

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="project"
  :options="[]"
  preview="Example output — preview only; this command was not run."
/>

## `project status`

```sh
fe project status [flags]
```

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--json` | boolean | `false` | write machine-readable JSON |


<CommandDemo
  command="project status"
  :options='[
  { name: "--json", type: "boolean", default: false, repeatable: false, description: "write machine-readable JSON" },
  ]'
  preview="Project status: no project configuration is active."
  :json-preview='JSON.stringify({ schema_version: 1, fe_version: "dev", project: { configured: false, root: "", config_file: "" } }, null, 2)'
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
