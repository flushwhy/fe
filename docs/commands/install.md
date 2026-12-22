# `fe install`

Downloads an Odin source repository into the local package directory.

Examples:
  fe install ltdk
  fe get https://github.com/flushwhy/ltdk.odin
  fe install ltdk --dir vendor/odin

The default destination is ./mylibs/`<package>`. Existing destinations are never overwritten.

## Usage

```sh
fe install <package> [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--dir` | string | `""` | package directory (default: mylibs or packages.directory in .fe.yaml) |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="install"
  :options='[
  { name: "--dir", type: "value", default: "\"\"", repeatable: false, description: "package directory (default: mylibs or packages.directory in .fe.yaml)" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
