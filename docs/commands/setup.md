# `fe setup`

Inspects project conventions and checks for the relevant toolchains.

This command is read-only. It does not install software or modify project files.
Optional tools are shown separately from tools required for the detected workflow.

## Usage

```sh
fe setup [path] [flags]
```

## Options

This command has no command-specific options. The global `--config` flag is available on every command.

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="setup"
  :options="[]"
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
