# Daylight managed websites

## Current recipe and runtime

`daylight` delivers the independently released bilingual static website from `petauron/daylight` as a native v3 split package:

- **Application archive**: `releases/daylight/v<version>/daylight-v<version>.tar.gz` (architecture-independent static bundle containing the `site/` multi-page tree, `LICENSE`, `README.md`, and `manifest.json`).
- **Pinned Caddy dependency**: `releases/caddy/v<version>/caddy-v<version>-linux-{amd64,arm64}.tar.gz` (mapped into the runtime bundle alongside `site/`).
- **Required Agent capabilities**: `native-services`, `shared-caddy`, `shared-caddy-files`, and `native-packages`.

The `web` service remains `manual` (`caddy version`) with no generated `caddy.json` or per-site state directory, so no second Caddy daemon is started. The host's shared managed Caddy (Docker gateway on Docker hosts, or platform-owned native Caddy on native-only hosts) serves the verified read-only `site/` directory, while Vastora Center manages the exact-hostname TLS certificate.

## Inputs and exposure

- `hostname`: one owned exact DNS name, without scheme, port, path, or wildcard.
- `http_port`: private origin and `/healthz` port (default `24481`).

Non-matching hosts and unknown paths return `404`. Uninstalling Daylight removes only its website routes and preserves the shared Caddy server and all other hosted applications.

## Releases and upgrades

1. `petauron/daylight` publishes stable split releases to GitHub Releases and R2, then dispatches `catalog-reconcile`.
2. Catalog independently verifies the merged PR CI, source `site/` tree against the static archive, and upstream Caddy checksums for both architectures before signing the next catalog revision.
3. Operators upgrade installed instances explicitly through Vastora's normal **Upgrade** action; website updates never restart or reconfigure separate proxy services.

## Historical note

The former `static-site`, `static-site-https`, and `daylight-https` recipes have been retired from `catalog/catalog.json`; their historical signed manifest digests remain preserved in the immutable publication ledger.
