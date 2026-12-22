# `fe add`

Adds editor/LSP configuration files to the current project directory
so your tooling works correctly from day one.

Supported tools: clangd, ols, zls, gopls, luals

clangd  — writes .clangd with the detected CompilationDatabase path.
           For CMake projects, run 'fe fix compile-commands' to generate
           a real database; Fe does not create an empty placeholder.

ols     — writes or patches ols.json for the Odin Language Server.

zls     — writes zls.json for the Zig Language Server.

gopls   — writes .gopls.yaml workspace settings for Go.

luals   — writes .luarc.json with Lua workspace defaults; optionally add --library `<path>`.

Examples:
  cd myproject && fe add clangd
  cd myproject && fe fix compile-commands
  cd myodingame && fe add ols
  cd myzigapp  && fe add zls
  cd mygoapp   && fe add gopls

Run fe add with no arguments in a terminal to choose a tool interactively.

## Usage

```sh
fe add <tool> [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--force` | boolean | `false` | overwrite an existing generated configuration |
| `--library` | string | `""` | add a Lua stub or library directory to workspace.library |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="add"
  :options='[
  { name: "--force", type: "boolean", default: false, repeatable: false, description: "overwrite an existing generated configuration" },
  { name: "--library", type: "value", default: "\"\"", repeatable: false, description: "add a Lua stub or library directory to workspace.library" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
