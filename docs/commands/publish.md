# `fe publish`

Publish release artifacts to supported distribution channels.

## Usage

```sh
fe publish [command]
```

## Options

This command has no command-specific options. The global `--config` flag is available on every command.

## Interactive command builder

Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.

<CommandDemo
  command="publish"
  :options="[]"
  preview="Example output — preview only; this command was not run."
/>

## `publish github`

```sh
fe publish github [flags]
```

| Option | Type | Default | Description |
| --- | --- | --- | --- |
| `--dry-run` | boolean | `false` | show the release plan without publishing |
| `--file` | boolean | `false` | strings             artifact to attach (repeatable) |
| `--manifest-output` | string | `""` | optionally generate and attach an artifact manifest |
| `--notes` | string | `""` | release notes (defaults to CHANGELOG.md) |
| `--package-dir` | string | `""` | optionally package this artifact directory before publishing |
| `--package-format` | string | `zip` | archive format: zip or tar.gz |
| `--package-output` | string | `""` | archive output path |
| `--repo` | string | `""` | GitHub repository owner/name (defaults to GITHUB_REPOSITORY) |
| `--tag` | string | `""` | release tag (defaults to v + release.version) |
| `--title` | string | `""` | release title |


<CommandDemo
  command="publish github"
  :options='[
  { name: "--dry-run", type: "boolean", default: false, repeatable: false, description: "show the release plan without publishing" },
  { name: "--file", type: "boolean", default: false, repeatable: false, description: "strings             artifact to attach (repeatable)" },
  { name: "--manifest-output", type: "value", default: "\"\"", repeatable: false, description: "optionally generate and attach an artifact manifest" },
  { name: "--notes", type: "value", default: "\"\"", repeatable: false, description: "release notes (defaults to CHANGELOG.md)" },
  { name: "--package-dir", type: "value", default: "\"\"", repeatable: false, description: "optionally package this artifact directory before publishing" },
  { name: "--package-format", type: "value", default: "zip", repeatable: false, description: "archive format: zip or tar.gz" },
  { name: "--package-output", type: "value", default: "\"\"", repeatable: false, description: "archive output path" },
  { name: "--repo", type: "value", default: "\"\"", repeatable: false, description: "GitHub repository owner/name (defaults to GITHUB_REPOSITORY)" },
  { name: "--tag", type: "value", default: "\"\"", repeatable: false, description: "release tag (defaults to v + release.version)" },
  { name: "--title", type: "value", default: "\"\"", repeatable: false, description: "release title" },
  ]'
  preview="Example output — preview only; this command was not run."
/>

## Global option

`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.

See also: [all commands](./), [getting started](../getting-started).
