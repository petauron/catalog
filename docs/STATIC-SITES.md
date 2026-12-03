# Managed static websites (`daylight` and `sites`)

## Current recipes and runtime

Both `daylight` (`petauron/daylight`) and the multi-site bundle `sites` (`petauron/sites`) deliver zero-service, zero-user, content-only `native v3` packages served by Vastora's platform-managed shared Caddy:

- **`daylight` archive**: `releases/daylight/v<version>/daylight-v<version>.tar.gz` (single architecture-independent static bundle containing `site/`, `LICENSE`, `README.md`, and `manifest.json`).
- **`sites` archive**: `releases/sites/v<version>/sites-v<version>.tar.gz` (single architecture-independent multi-site bundle containing `sites.json`, `sites/<id>/**`, `LICENSE`, `README.md`, and `manifest.json`, starting with `sugar-glider`).
- **Required Agent capabilities**: `native-services`, `shared-caddy`, `shared-caddy-files`, and `native-packages`.

Neither package declares managed users, systemd/OpenRC services, or a Caddy dependency. Vastora's platform-managed shared Caddy (Docker gateway on Docker hosts, or platform-provisioned native Caddy on native-only hosts) serves the verified read-only site directory, while Vastora Center manages the exact-hostname TLS certificate.

## Inputs and exposure

- `hostname`: one owned exact DNS name, without scheme, port, path, or wildcard.
- `http_port`: private origin and `/healthz` port (default `24481`).
- `site` (`sites` only): selected site ID declared in packaged `sites.json` (default `sugar-glider`). Changing `site` re-stages the new site tree and reloads shared Caddy without re-downloading the package.

Non-matching hosts and unknown paths return `404`. Uninstalling a website removes only its routes and static bundle while preserving the shared Caddy server and all other hosted applications.

## Releases and upgrades

1. `petauron/daylight` or `petauron/sites` publishes stable static releases to GitHub Releases and R2, then dispatches `catalog-reconcile`.
2. Catalog independently verifies the merged PR CI and compares the source static tree (`site/` or `sites.json` + `sites/<id>/**`) against the published archive before signing the next catalog revision.
3. Operators upgrade installed instances explicitly through Vastora's normal **Upgrade** action; website updates never restart or reconfigure separate proxy services.

## Historical note

The former `static-site`, `static-site-https`, and `daylight-https` recipes have been retired from `catalog/catalog.json`; their historical signed manifest digests remain preserved in the immutable publication ledger.
