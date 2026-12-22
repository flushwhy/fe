# `fe fix`

Repair common project configuration issues.

## Usage

```sh
fe fix [command]
```

## Options

This command has no command-specific options. The global `--config` flag is available on every command.

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="fix"
  :options="[]"
  preview="Example output — preview only; this command was not run."
/>

## `fix compile-commands`

```sh
fe fix compile-commands [path] [flags]
```

This command has no command-specific options. The global `--config` flag is available on every command.


<CommandDemo
  command="fix compile-commands"
  :options="[]"
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
