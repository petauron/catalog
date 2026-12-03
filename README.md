# Petauron Catalog

Independent, signed application packages for declarative container and native service runtimes.

The catalog is a release product, not a deployment service. Publishing a package
never installs or upgrades applications on connected machines.

The Go module `github.com/petauron/catalog` contains schema 4 package contracts,
declarative runtime validation, native artifact verification, and TUF trust and
publication tools. Vastora consumes a pinned release of this module; the catalog
pipeline does not update Vastora source or deploy applications.

After an application's release build succeeds, an administrator manually starts
the catalog publication workflow with its tag, source SHA, and release run ID.
Applications need no notification App or cross-repository credentials. The publisher
independently verifies source provenance and both platform artifacts, records
immutable signed bytes, and activates the catalog with a conditional write.
Normal version updates do not create source commits. Senlun is the first registered
source. Signed metadata uses a long-lived expiry, so an unchanged catalog remains
installable without scheduled or manual renewal. Previously accepted clients
reject older revisions; a new client cannot detect a mirror hiding newer releases.

- [Content-addressed distribution](docs/DISTRIBUTION.md)
- [Reviewed distribution source](catalog/distribution.json)
- [Reviewed release sources](catalog/sources.json)
- [Historical publication, credentials, and recovery notes](docs/PUBLISHING.md)
- [Glivela native installation handover](docs/GLIVELA-HANDOVER.md)
- [Managed static websites](docs/STATIC-SITES.md)
- [Shared Caddy source handoff](docs/STATIC-SITES.md#shared-caddy-source-handoff)
- [Maintenance-window migration and acceptance](docs/MIGRATION.md)

Development is through feature branches and PRs. Run `npm ci --ignore-scripts`,
`npm test`, and `go test ./...` for isolated protocol and publishing checks.
`go run ./cmd/catalog-check --distribution-source catalog/distribution.json`
validates the reviewed content-addressed distribution source without fetching
app binaries.

Production publication uses the content-addressed distribution pipeline backed
by `catalog/distribution.json` and signed TUF metadata (see
[docs/DISTRIBUTION.md](docs/DISTRIBUTION.md)). Publication still requires the
protected environment gate; failed publications are never bypassed.

## License and provenance

Apache-2.0; see [LICENSE](LICENSE). The catalog protocol, platform helpers, and
original TUF signing / conditional R2 upload tools were extracted from
[Petauron Vastora](https://github.com/petauron/vastora) under the same license.
Original source notices and signed historical metadata are preserved. The
publisher's pinned `semver` dependency is ISC-licensed; its license is included
in the installed npm package.

Daylight is an independently released native bilingual static website; see [managed website deployment](docs/STATIC-SITES.md) for package structure and upgrades.

## Portable native services

`runtime.kind: native` with `version: 2` uses the nativeServices declaration on
an actual systemd or OpenRC executor. It requires explicit `native: 2` support;
a systemd-only executor does not implicitly accept it. Existing `systemd` v2
packages remain systemd-only, and unknown runtime versions remain displayable
but non-executable. Service paths and account identities are selected locally,
not by remote shell fragments or host-specific paths in the manifest.

Publishing this SDK change does not publish or replace signed application
recipes. Consumer upgrades and package publication remain separate steps.
