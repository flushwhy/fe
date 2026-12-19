# AGENTS.md

Repository guidance for agents working on Fe. Keep this file concise and verify behavior against the implementation, tests, command help, and `schemas/fe.schema.json` before changing code.

## Product and architecture invariants

- Fe is a strictly general-purpose developer workflow CLI. Do not add hardcoded personal project names, project-specific commands, or project-specific defaults. Prefer generic build targets, lifecycle hooks, and Git-style `fe-<name>` executables discovered on `PATH`.
- Prefer neutral configuration keys: `build.output_dir` and `release.version`. `butler.directory` and `butler.userversion` are deprecated compatibility fallbacks only. Preserve the `FE_BUILD_DIR` and `FE_USERVERSION` environment overrides.
- Configured build targets and hooks are argv commands, not shell scripts. Always parse command strings with the quote-safe, shell-free parser in `internal/build/`; never use `strings.Fields(command)`, `sh -c`, or another shell invocation. Build execution must preserve the target working directory (`cmd.Dir`) and layer target environment overrides over the inherited environment (`cmd.Env`).
- Never execute arbitrary user-configured commands as automatic repairs in `fe preflight --fix`. Preflight fix mode only reports safe, targeted guidance. Keep filesystem repairs in `fe doctor --fix` narrowly scoped, opt-in, and previewable with `--dry-run`.
- Keep generated cache data under `.fe/cache/`. Cache reads must validate the relevant fingerprint and, where applicable, cached output; preserve `--no-cache` bypasses.
- Inspection must remain read-only. Detection is not permission to execute project code or infer that every detected project can be built safely.
- Publishing, uploading, signing, package updates, and destructive cleanup require explicit user intent. Preserve dry-run/preview paths where supported.

## Configuration and lifecycle

- `.fe.yaml` is the project configuration; keep `schemas/fe.schema.json` aligned with the typed config in `internal/config/`.
- Optional lifecycle hooks are `hooks.pre_build`, `hooks.post_build`, `hooks.pre_release`, and `hooks.post_release`. Run them through `internal/build.RunHooks`, which uses the shared argv parser and skips execution during dry runs.
- Build targets support command, working directory, environment overrides, declared inputs, and output metadata. Do not introduce a parallel command parser or execution path.
- Keep legacy Butler config compatibility only where existing callers still require it; do not make legacy keys the documented/default interface.

## Command and package map

| Area | Implementation |
|---|---|
| CLI registration, help, and PATH plugin dispatch | `cmd/root.go`, `cmd/plugins.go`; unknown `fe <name>` commands may dispatch to `fe-<name>` on `PATH`, forwarding arguments and exit status |
| Project detection and starter config | `internal/inspect/`, `cmd/inspect.go`, `cmd/init.go`; `fe init --from-existing` creates a starter `.fe.yaml`; Xmake is detected from `xmake.lua` and suggests `xmake build` |
| Config and schema | `internal/config/`, `schemas/fe.schema.json`; neutral build/release keys and optional hooks |
| Build execution and hooks | `internal/build/`, `cmd/build.go`; `fe build --dry-run`, `--no-cache`, quote-safe argv execution, and `.fe/cache/` |
| Editor/LSP setup | `cmd/add.go`; `fe add clangd`, `ols`, `zls`, `gopls`, and `luals` (LuaLS config in `.luarc.json`) |
| Publishing and release manifests | `internal/publish/`, `cmd/publish.go`, `cmd/manifest.go`; `fe publish github` and `fe manifest steamworks|winget|scoop` |
| Inspection and local repairs | `internal/inspect/`, `internal/doctor/`, `cmd/inspect.go`, `cmd/doctor.go`, `cmd/preflight.go`; inspect cache bypass, safe `fe doctor --fix`, and guidance-only `fe preflight --fix` |
| Installation/update detection | `internal/update/`, `cmd/update.go`; detects supported package-managed and installer methods and delegates updates to their package managers |
| Other workflows | `cmd/*` and corresponding `internal/*` packages cover templates, packaging, changelogs, releases, asset/media helpers, Godot, O3DE, and update-repository operations |

Read the relevant command's `--help` and tests before changing its public behavior. Do not treat this map as a promise that every external tool is installed or every ecosystem can be built automatically.

## Testing and repository quirks

- Run focused tests for touched packages. The broad repository check is:
  ```sh
  go test ./cmd ./internal/...
  git diff --check
  ```
- On macOS, four known `internal/projectstate` tests may fail because project-state JSON records unexpectedly disappear:
  - `TestCleanPreservesModifiedUninstallerAndRecord`
  - `TestCleanDryRunDoesNotChangeProject`
  - `TestCleanAllRejectsUnknownManagedPaths`
  - `TestCleanRejectsIncompleteGitignoreBeforeRemovingManagedFiles`
- Treat these as pre-existing unless evidence shows otherwise. Do not silently edit `internal/projectstate` or its tests while working on unrelated changes. Report the failures separately from tests for the packages actually touched.
- Keep tests focused on behavior and safety: dry runs must not execute commands or mutate files, plugin dispatch must preserve argv and exit codes, and caches must reject stale or invalid entries.

## Change discipline

- Preserve existing public CLI compatibility unless the task explicitly calls for a change.
- Avoid unrelated refactors, new dependencies, and generated-file churn.
- Never commit secrets, credentials, signing keys, local machine paths, or generated build artifacts.
- Before committing, inspect `git diff --check`, the complete diff, and `git status`. Commit locally only when requested; do not push unless explicitly asked.
