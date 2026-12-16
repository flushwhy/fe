# Signed update repositories

Fe can turn build artifacts into a **signed TUF update repository**: a plain directory of signed metadata and hash-addressed target files. Any static HTTPS host can serve it, and any TUF client can verify and download updates from it — with no update service, registration, or account in the middle.

This is a general publishing feature. Fe produces a repository that follows [The Update Framework (TUF)](https://theupdateframework.io/) specification; it does not know which updater consumes it. Standalone updater executables such as [updater3000](https://github.com/flushwhy/updater3000) are one example of a client that reads this format.

## Quick start

```sh
# 1. One-time: create the signing keys
fe repo init

# 2. After a build (builds/<os>-<arch>/... exists)
fe repo publish --version 1.2.3

# 3. Serve update-repo/ from any static HTTPS host
```

With a `.fe.yaml`:

```yaml
updates:
  product: "my-game"     # required to publish; the name clients query for
  channel: "stable"      # recorded in target metadata (default: stable)
  keys: ".fe-keys"       # signing key directory (default: .fe-keys)
  output: "update-repo"  # repository directory (default: update-repo)
```

Then `fe release --update-repo` runs the same publish step inside the normal release pipeline.

## Repository layout

```
update-repo/
├── metadata/
│   ├── 1.root.json        # root of trust (written once)
│   ├── 1.targets.json     # target list, versioned
│   ├── 2.targets.json
│   ├── 1.snapshot.json    # consistency, versioned
│   ├── 2.snapshot.json
│   └── timestamp.json     # freshness, replaced in place
└── targets/
    └── windows/amd64/<sha256>.game.exe
    └── linux/amd64/<sha256>.game
```

Every file in an `<os>-<arch>` build subdirectory becomes a TUF target at path `<os>/<arch>/<file>`, with `macos` mapped to `darwin` and `x64` to `amd64`. Target custom metadata carries the signed selection fields:

```json
{
  "product": "my-game",
  "channel": "stable",
  "version": "1.2.3",
  "platform": "windows",
  "architecture": "amd64"
}
```

A TUF client selects a target by matching these fields, verifies the repository metadata chain, then downloads the hash-prefixed file and checks its digest. Nothing outside signed metadata is trusted.

## Keys

`fe repo init` creates four ed25519 signing keys in the keys directory:

| Key | Role | Lifetime |
| --- | --- | --- |
| `root.pem` | authorizes every other role | 365 days |
| `targets.pem` | signs the target list | 90 days |
| `snapshot.pem` | signs repository consistency | 7 days |
| `timestamp.pem` | signs repository freshness | 1 day |

Rules of thumb:

- **Back up the root key and keep it offline.** Losing every root key cannot be repaired in-band; deployed clients would need a separately provisioned new trust root. Compromise of the daily keys is recoverable through root rotation.
- Each publish renews targets, snapshot, and timestamp automatically.
- Root metadata is written once. Fe warns when it is within 30 days of expiry; rotating the root key is a manual operation for now.
- The initial trust root for client devices comes from the installer or first-run provisioning — never from the repository itself.

## Serving and updating

The repository directory is the whole distribution story: copy `update-repo/` to GitHub Pages, Cloudflare R2, S3, an nginx box — anything that serves HTTPS. Metadata must be served under one URL prefix and targets under another; old versioned metadata files must remain hosted so clients mid-update can still resolve them.

A client-side request for the example above (updater3000 request format):

```json
{
  "metadata_url": "https://updates.example.com/metadata",
  "targets_url": "https://updates.example.com/targets",
  "trusted_root": "trusted-root.json",
  "state_dir": "update-state",
  "target_query": {
    "product": "my-game",
    "channel": "stable",
    "version": "1.2.3",
    "platform": "windows",
    "architecture": "amd64"
  },
  "install_root": ".",
  "destination": "MyGame.exe"
}
```

## Current limitations

- Root key rotation is manual; Fe does not yet generate rotated root metadata.
- Old hash-prefixed target files accumulate in `targets/`; prune files no longer referenced by hosted metadata when disk matters.
- Updates are full-file downloads; there are no delta or patch targets.
- The repository format assumes a single signing key per role (threshold 1).
