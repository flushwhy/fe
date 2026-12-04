# Fe 1.0: Project Intelligence and Local Workspace

Status: **Proposal**  
Target: Fe 1.0  
Scope: architecture and sequencing; this document does not claim the proposed behavior is implemented.

## Why this exists

Fe already has useful project-aware pieces: project inspection, tool requirement checks, doctor, setup, preflight, project-managed tool records, editor configuration, build targets, and ecosystem-specific integrations. They currently expose separate workflows. Fe 1.0 should make them feel like one coherent local project environment.

The goal is not to replace CMake, Ninja, Cargo, Godot, O3DE, Blender, or other native tools. Fe should understand the project, select and coordinate the right existing tools, explain what it plans to do, and present useful diagnostics.

## Product principles

1. **Understand before acting.** Inspection and capability discovery are read-only.
2. **Safe defaults, explicit effects.** A command may choose a well-known safe action, but must explain it. Installing, deleting, overwriting, publishing, and changing global state require explicit intent.
3. **Native tools remain authoritative.** Fe orchestrates tools; it does not recreate their build systems or lifecycle managers.
4. **One project model.** Commands share the same detected project context instead of each inventing its own detection rules.
5. **Useful without configuration.** Conventions work for common cases. `.fe.yaml` adds project-specific behavior and overrides defaults.
6. **Local-first and offline-capable.** Core inspection, planning, diagnostics, and configured local workflows do not require an account, cloud service, or AI model.
7. **Generated state is disposable.** Removing generated state must not remove source files, user configuration, or user-owned tools.
8. **Explain capability limits.** Detecting a project type does not imply Fe can safely build, test, run, or package it.

## Current architecture: what we should reuse

The current `master` branch already contains:

- `internal/inspect`: read-only marker detection and conservative build suggestions.
- `internal/setup`: ecosystem-based tool requirement inspection.
- `internal/doctor` and `cmd/doctor.go`: environment and project diagnostics.
- `internal/preflight`: configured pre-build checks.
- `internal/projectstate`: project records, Fe-managed file tracking, and managed-tool lifecycle.
- `internal/tooling`: editor/LSP configuration for clangd, OLS, ZLS, and gopls.
- `internal/o3de` and the Godot integrations: native ecosystem glue.
- `internal/config`: typed `.fe.yaml` configuration and environment overrides.
- `internal/ui`: shared terminal presentation and command errors.

The existing project-state registry is stored in the user's Fe state directory; it is not the same thing as a project-local workspace. The current sync flow also adds `.fe/` to the project's ignore rules. Fe 1.0 should preserve the global registry and make the project-local directory a separate, clearly defined layer.

## The project model

Introduce one internal project-context module that composes existing detection and inspection rather than replacing them.

A project context should contain:

- canonical project root;
- detected project types and marker paths;
- configured Fe features;
- available capabilities (build, test, run, format, package, export, editor setup, and ecosystem-specific actions);
- required tools and whether each is available;
- relevant native build directories and manifests;
- provenance for each fact: detected, configured, conventional, or user-selected.

Capabilities must be explicit. For example, a CMake marker can establish that the project uses CMake; it cannot establish that a particular build preset, compiler, SDK, or target is available.

The context builder is read-only. It must not execute project code, install dependencies, edit configuration, or silently scan unbounded locations.

## The local `.fe/` workspace

Keep `.fe.yaml` as the human-owned, declarative project configuration. Use `.fe/` for project-local operational state and optional Fe-managed tooling.

Proposed layout:

```text
project/
├── .fe.yaml                 # human-owned project configuration
├── .fe/
│   ├── project.json         # generated project identity and schema version
│   ├── capabilities.json    # cached detection/capability snapshot
│   ├── state/
│   │   ├── last-build.json
│   │   └── environment.json
│   ├── cache/
│   │   ├── detection/
│   │   └── build/
│   ├── logs/
│   ├── tools/               # optional project-local shims/wrappers
│   └── tasks/               # optional shareable task definitions
├── src/
└── ...
```

Do not create every directory during `fe init`. Create the workspace lazily when a feature needs it. A project with only `.fe.yaml` remains valid.

### Ownership and Git rules

- Generated state (`project.json`, capability snapshots, cache, logs, last-operation records) is disposable and ignored.
- User-authored task definitions under `.fe/tasks/` may be committed.
- Project-local tools are opt-in. Do not copy large toolchains into every project by default; reuse the existing user-level managed-tool cache where appropriate.
- Never store secrets, tokens, or credential values in `.fe/`.
- Fe must distinguish its generated files from user-owned files and preserve modified files during cleanup.
- Replace the current blanket `.fe/` ignore entry with narrowly scoped ignore rules that allow explicitly shareable task definitions to be tracked. Preserve existing user ignore rules.

### State format and compatibility

Generated JSON files should include a schema version and project identity. Writes should be atomic. Invalid or stale cache entries should be discarded and recomputed, not treated as authoritative. A missing or deleted `.fe/` directory must be recoverable with a normal Fe command.

The global project registry and managed-tool ownership records remain separate from this workspace. Do not move or duplicate their source of truth.

## Command intelligence

Every project-aware command should use the same project context and the same execution path.

### Understand → Plan → Execute → Report

1. **Understand:** resolve the project root, load configuration, inspect markers, and determine available capabilities.
2. **Plan:** select an action and list prerequisites, commands, outputs, and side effects.
3. **Execute:** invoke the native tool through a shared runner, capture output and exit status, and support cancellation.
4. **Report:** show what happened, where outputs went, actionable diagnostics, and the next useful command.

The planner should produce a structured plan before execution. The runner should not decide what a project means; it should execute a validated plan. This keeps detection, policy, and process execution independently testable.

### Command behavior

- `fe inspect`: explain detected project types, configuration, and available capabilities.
- `fe doctor`: check the same context and report actionable problems. Add safe, individually selectable fixes only after previewing them.
- `fe setup`: report requirements and distinguish installed tools from missing optional tools.
- `fe build`: use configured targets first; otherwise use a conventional native command only when the project type and command are unambiguous. Never guess from a weak marker.
- `fe test`, `fe run`, and `fe format`: future commands should use declared tasks or ecosystem adapters, with a clear explanation when no safe action is known.
- `fe task list/run`: expose repeatable project workflows without inventing a new general-purpose scripting language.
- `fe release`: consume the same project context and execution/reporting model, while keeping publishing as a distinct explicit action.

No command should infer permission to publish, delete, install globally, overwrite user files, or mutate external services from project detection alone.

## Tasks: compose existing tools, don't create a new language

Tasks should initially be declarative named sequences of existing Fe actions or explicitly configured executable-plus-argument commands. Avoid shell-string evaluation, arbitrary embedded scripts, and a second build language.

An illustrative future shape:

```yaml
tasks:
  verify:
    description: Run project checks and tests
    steps:
      - run: fe check .
      - run: go test ./...
  package:
    description: Build and package the project
    steps:
      - run: fe build
      - run: fe package
```

This is illustrative, not a finalized schema. Before implementation, define argument handling, working-directory rules, environment inheritance, timeouts, cancellation, output capture, dependency ordering, and the trust/confirmation model. Prefer structured executable and argument fields over shell strings. Task execution must not run automatically merely because Fe discovered a task file.

## Execution and diagnostics

Build one internal execution module with a small interface. It should:

- execute a structured command (executable, arguments, working directory, environment additions);
- capture stdout/stderr and exit status;
- stream progress in interactive terminals while remaining CI-friendly;
- support context cancellation and timeouts;
- return structured results and diagnostic context;
- avoid shell interpolation by default;
- redact known secret environment values from logs;
- preserve the original tool output and make the failing command visible.

Native-tool adapters can translate project context into plans. They should not each reimplement process execution, progress, cancellation, or error formatting.

## Caching

Cache only derived, reproducible information. A cache entry must record the inputs that produced it (relevant manifest/config hashes, Fe version/schema, platform, and tool identity/version where needed).

Start with detection/capability caching. Build caching and incremental execution are later work and must not be implied by the existence of a cache directory. Correct invalidation is more important than cache hit rate.

## Proposed package seams

Names are provisional; keep the external interface small and avoid introducing a pass-through package.

- Project context: composes inspection, config, and tool discovery into one read-only model.
- Planner: converts a context plus a requested action into a structured plan and required confirmations.
- Runner: executes structured process steps and returns structured results.
- Adapters: ecosystem-specific logic that contributes capabilities and plans (CMake, Go, Rust, Godot, O3DE, Blender, and others).

Use the existing modules behind these seams where they already provide the required behavior. Add an adapter only when it represents real variation in behavior. Do not force every existing command through a large rewrite in one PR.

## Delivery sequence

### Phase 0 — Architecture and baseline

- Confirm current command/config behavior and existing tests.
- Define workspace ownership, ignore rules, schema versioning, and cleanup behavior.
- Add architecture tests before changing project-state behavior.

### Phase 1 — Project workspace foundation

- Add a small workspace package for paths, schema-versioned state, atomic writes, and cache invalidation.
- Integrate it with `fe sync` and `fe init` lazily.
- Update ignore rules without hiding user-authored task definitions.
- Verify `fe clean --dry-run` and `fe clean` preserve modified and user-owned files.

### Phase 2 — Shared project context

- Compose current inspect/setup/config/doctor data into one read-only project context.
- Add provenance and capability tests for mixed and nested projects.
- Reuse it in `inspect`, `setup`, and `doctor` first.

### Phase 3 — Planner and execution runner

- Introduce structured plans and a shared process runner.
- Migrate one existing workflow at a time, beginning with configured `fe build`.
- Preserve command behavior and output contracts; add cancellation and structured diagnostics.

### Phase 4 — Smart workflows

- Add safe conventional build actions where evidence is strong.
- Add named tasks and task history.
- Add explicit safe-fix previews to doctor.
- Extend adapters only for concrete user workflows.

### Phase 5 — Release integration and 1.0 hardening

- Make build/package/release share context, planning, and diagnostics.
- Keep publishing separately authorized.
- Test on Fe itself, Playriter, a CMake project, a Godot project, an O3DE project, and a clean external Go project.
- Verify Windows, Linux, and macOS behavior, CI mode, offline inspection, clean installs, and recovery after deleting generated state.

## Acceptance criteria

Fe 1.0 is ready when:

- A new or existing project can be inspected without executing project code.
- Commands agree on project root, detected types, configuration, and available capabilities.
- A user can preview what a smart command will run before it runs.
- A safe conventional action is chosen only when evidence is sufficient; otherwise Fe explains what is missing.
- Native tools remain the source of truth for their ecosystems.
- Generated workspace state is disposable and recoverable.
- User-authored configuration, tasks, source files, and modified Fe-managed files are preserved.
- Commands behave consistently in interactive terminals and CI.
- Failures identify the failed tool/step, retain useful output, and offer grounded next steps.
- Publishing and destructive operations remain explicit.
- The core workflow works offline and does not require AI.

## Explicitly out of scope for Fe 1.0

- Replacing native build systems or engine lifecycle tools.
- A general-purpose Fe scripting language.
- Mandatory cloud services, accounts, or AI.
- Automatic dependency installation or global environment mutation.
- A full plugin marketplace or GUI IDE.
- Build-cache/incremental-build promises before correctness and invalidation are proven.
- Making Fe.nvim a runtime dependency of Fe.
