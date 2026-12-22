# `fe validate`

Validates your .fe.yaml config and checks that referenced paths exist.
Run this in CI before 'fe release' to catch issues early.

Exit code 0 = all good. Non-zero = problems found.

## Usage

```sh
fe validate [flags]
```

## Options

This command has no command-specific options. The global `--config` flag is available on every command.

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="validate"
  :options="[]"
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
