# Fe documentation

Fe is a local-first developer workflow CLI for getting a project from its first folder to a repeatable build and release. It connects the tools already in your workflow without taking ownership of your source tree.

<div class="fe-doc-hero">
  <span class="fe-doc-kicker">One CLI · fewer loose ends</span>
  <h2>Make the work flow.</h2>
  <p>Start with a project, understand what Fe detects, and build a release pipeline that stays readable and repeatable.</p>
  <div class="fe-doc-actions">
    <a class="fe-doc-primary" href="./getting-started">Get started</a>
    <a class="fe-doc-secondary" href="./commands/">Explore commands</a>
  </div>
</div>

## The workflow

- **Start cleanly** — scaffold a project or add Fe to an existing one with `fe init`.
- **Understand the project** — use `fe inspect`, `fe setup`, and `fe doctor` to see what is present and what is missing.
- **Make the loop repeatable** — configure build targets, checks, and project-managed tools.
- **Ship deliberately** — validate, build, package, and publish through the release workflow.

## Find your way

- [**Getting started**](./getting-started) — install Fe, initialize a project, and learn the basic workflow.
- [**Command reference**](./commands/) — every core command, its options, defaults, and an interactive command builder.
- [**Releasing**](./releasing) — configure and run a reliable release pipeline.
- [**Signed update repositories**](./signed-update-repos) — publish signed TUF metadata and artifacts for verified application updates.

## Configuration

Fe reads `.fe.yaml` from the current project by default. The published [JSON Schema](../schemas/fe.schema.json) supports editor validation and CI checks.

```yaml
build:
  targets:
    - name: linux-release
      platform: linux-x64
      cmd: make release

check:
  command: go test ./...
```

Configuration priority is environment variables, `.fe.yaml`, project conventions, then built-in defaults.
