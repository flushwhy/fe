# `fe release`

Runs the release pipeline in order:
  1. fe build   — compile all configured platform targets
  2. fe pack    — optionally pack sprites into a spritesheet
  3. changelog  — optionally write Git-based release notes
  4. package    — optionally archive build artifacts as ZIP or tar.gz
  5. fe bmp     — push builds to itch.io via butler

Sprite packing is skipped with a warning when the configured sprite input is missing.
Use --changelog-output and --package-format to enable the optional stages.
Skip individual steps with --skip-build, --skip-pack, and --skip-bmp.
Use --gumroad to upload a stable version to its explicitly configured Gumroad product.
Use --update-repo to sign the artifacts into a TUF update repository for verified
self-updating applications (see docs/signed-update-repos.md).

CI example:
  export ITCHIO_USERNAME=myuser ITCHIO_GAME=mygame
  fe release --userversion v1.2.3 --package-format zip

## Usage

```sh
fe release [flags]
```

## Options

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--allow-dirty` | boolean | `false` | allow a release from a dirty Git working tree |
| `--allow-unpushed` | boolean | `false` | allow a release when the commit is not verified on a remote |
| `--changelog-output` | string | `""` | write Git-based release notes to this Markdown file |
| `--channel-suffix` | string | `""` | append a suffix to itch.io platform channels (for example rolling) |
| `--dry-run` | boolean | `false` | show the release plan without running commands or publishing |
| `--gumroad` | boolean | `false` | also upload this stable version to its configured Gumroad product |
| `--json` | boolean | `false` | emit a machine-readable release plan (requires --dry-run) |
| `--package-format` | string | `""` | also package build artifacts as zip or tar.gz |
| `--package-output` | string | `""` | package output path (defaults to dist/`<project>`-`<version>`.`<format>`) |
| `--skip-bmp` | boolean | `false` | skip the itch.io push step |
| `--skip-build` | boolean | `false` | skip the build step |
| `--skip-pack` | boolean | `false` | skip the sprite pack step |
| `--update-repo` | boolean | `false` | also sign the build artifacts into a TUF update repository |
| `--userversion` | string | `""` | version string for itch.io channel |

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="release"
  :options='[
  { name: "--allow-dirty", type: "boolean", default: false, repeatable: false, description: "allow a release from a dirty Git working tree" },
  { name: "--allow-unpushed", type: "boolean", default: false, repeatable: false, description: "allow a release when the commit is not verified on a remote" },
  { name: "--changelog-output", type: "value", default: "\"\"", repeatable: false, description: "write Git-based release notes to this Markdown file" },
  { name: "--channel-suffix", type: "value", default: "\"\"", repeatable: false, description: "append a suffix to itch.io platform channels (for example rolling)" },
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "show the release plan without running commands or publishing" },
  { name: "--gumroad", type: "boolean", default: false, repeatable: false, description: "also upload this stable version to its configured Gumroad product" },
  { name: "--json", type: "boolean", default: false, repeatable: false, description: "emit a machine-readable release plan (requires --dry-run)" },
  { name: "--package-format", type: "value", default: "\"\"", repeatable: false, description: "also package build artifacts as zip or tar.gz" },
  { name: "--package-output", type: "value", default: "\"\"", repeatable: false, description: "package output path (defaults to dist/<project>-<version>.<format>)" },
  { name: "--skip-bmp", type: "boolean", default: false, repeatable: false, description: "skip the itch.io push step" },
  { name: "--skip-build", type: "boolean", default: false, repeatable: false, description: "skip the build step" },
  { name: "--skip-pack", type: "boolean", default: false, repeatable: false, description: "skip the sprite pack step" },
  { name: "--update-repo", type: "boolean", default: false, repeatable: false, description: "also sign the build artifacts into a TUF update repository" },
  { name: "--userversion", type: "value", default: "\"\"", repeatable: false, description: "version string for itch.io channel" },
  ]'
  preview="Release dry run: build → pack → publish. Review sanity checks before shipping."
  :json-preview='JSON.stringify({ dry_run: true, git: { IsRepo: true, Dirty: false, Unpushed: 0 }, sanity: [{ name: "release.version", ok: true, message: "1.2.3" }], steps: ["build", "pack", "publish"], version: "1.2.3" }, null, 2)'
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
