# Content-addressed distribution

A distribution repository publishes separately signed channel and release targets. Application clients use the target identities and digests directly. Package identities, publication revisions, and TUF metadata versions have separate lifetimes.

```text
blobs/sha256/<sha256>
metadata/timestamp.json
metadata/<n>.root.json
metadata/<n>.snapshot.json
metadata/<n>.targets.json
targets/channels/<sha256>.stable.json
targets/releases/daylight/<sha256>.v1.2.3.json
targets/updates/omim/<sha256>.v1.2.3.tauri.json
```

## Targets

A channel has a `name` and a `releases` array. Each release reference has a `release` identity and the SHA-256 of its exact target bytes. A release identity consists of `component`, `version`, and optional `revision`. The logical target is `releases/<component>/<version>.json`. If there is a nonzero package revision, append `_r<revision>` before `.json`. The physical filename is hash-prefixed by TUF. An unpublished identity can be corrected. A published identity remains immutable across active snapshots verified against the trusted root.

Managed applications have a signed channel presentation and an immutable deployment recipe. The presentation contains localized names, descriptions and setting labels. The release contains runtime configuration, service entry points, input constraints and artifact references. The reader projects the release onto the typed runtime API after checking that its dependencies and configuration match.

A release declares its kind and the supported platform artifacts or pinned OCI images. Each artifact descriptor has `name`, `role`, `sha256` and `size`. Its object key is derived as `blobs/sha256/<sha256>`. Platform records are explicit, so a universal desktop artifact can be shared by two records without a second object. A native application has one primary `.vast` archive per platform. File and service dependencies have their own exact release targets and independent archives. Native releases pin the appropriate dependency references on each platform. Standalone clients use their platform installer and updater protocol.

Glivela's controller release binds its workspace UI to the exact native release, platform and signed member paths and digests. OMIM's release binds the exact versioned Tauri update target. The release graph is verified against one TUF snapshot before planning a deployment or choosing an updater.

Vastora program installer targets bind the source commit. Agent targets include the compressed archive digest and extracted executable digest for Linux amd64 and arm64. Center targets include the bootstrap script, install archive and pinned Center image.

## Staging and verification

Use `catalog-pack --input <archive> --sha256 <source-sha256> --output <file.vast> --component <component> --version <version> --revision <package-revision> --arch <architecture>` to produce a deterministic primary package from a verified source archive. It embeds the release identity, platform and signed file inventory. The package SHA-256 always comes from the output bytes.

The protected publication job reads `catalog/distribution.json` from the reviewed main commit using `catalog-publish --distribution-source <file>`. The compiler fills the exact hashes in signed release, channel and updater references. For a directly authored directory of logical target JSON files, use `--distribution-input <directory>`. Before signing, the publisher fetches the live R2 TUF state and cryptographically verifies every signature and target digest against the trusted repo root (`catalog/trust/2.root.json`) via `catalog-publish --distribution-inspect <dir> --root <root>`. It advances the publication revision monotonically (`timestampVersion + 1`), uses the approved root and role signers, and writes a staging repository. Verify the TUF metadata and release graph with `catalog-verify --distribution --directory <staged> --root <root> --channel stable --revision <revision> --sha256 <channel-target-sha256>`. Use `--origin <https-origin>` in place of `--directory` for network verification.

For the initial transfer, collect the reviewed release inputs from the
successful product staging jobs. Pass OMIM and Camoufox source files as
separate `--products` arguments. Pass each Vastora installer record directly
as a `--bootstrap` argument. A previously reviewed combined desktop source
can also be passed as one `--products` input.

```sh
catalog-import-distribution \
  --origin "$historical_origin" --root "$trusted_root" \
  --revision "$reviewed_revision" --sha256 "$reviewed_target_sha256" \
  --products omim-source.json --products camoufox-runtime-source.json \
  --bootstrap center-release-target.json --bootstrap agent-release-target.json \
  --output "$new_candidate_directory"
```

The importer verifies the historical source and writes its imported blobs
under `blobs/sha256/`. It advances the native package revision when it
converts an existing archive to `.vast`. Product and installer records refer
to the objects staged by their respective release jobs. The importer
combines channels and checks the complete graph before writing
`distribution.json`. Catalog CI runs the same unsigned graph check on
`catalog/distribution.json` when present. Use
`catalog-check --distribution-source <file>` for an explicit check without
signing material or storage credentials.

For later Daylight, Glivela and Senlun releases, manually dispatch `Stage verified native distribution` (`stage-distribution-native.yml`) from protected `main` with the reviewed product, tag, source SHA, release run and native package revision (upstream `repository_dispatch` wakeup signals are not consumed automatically). It checks the upstream CI, release assets and provenance under that product's source policy, then builds and verifies one `.vast` per Linux architecture. It stages Caddy, Xray and iperf3 as independent verified archives. A Senlun Service-only release stages the native Service `.vast` packages and leaves the existing Agent package eligible for the channel; a combined release stages both `senlun` and `senlun-agent` `.vast` packages. Glivela UI members are checked against the release digests in both native packages. No legacy download mirror is needed for this staging workflow.

`Stage verified native distribution` prints the verified release input JSON (exact `platforms` SHA-256 digests and byte sizes) in the workflow summary after authenticated and public blob readback; it does not edit the repository or open a pull request automatically. Use that release input in a separately reviewed PR to update `catalog/distribution.json`—never commit placeholder digests to `catalog/distribution.json`, because `mode=publish` verifies every channel-reachable blob in R2 before updating `metadata/timestamp.json`. Keep the reviewed deployment recipe on the native release, add its exact `platforms` and dependency release records, and bind any returned image and UI members to the corresponding container release. The compiler checks the complete deployment recipe and the dependency graph before signing.

The OMIM release workflow can stage its existing platform files with
`OMIM_R2_DISTRIBUTION_MODE=content-addressed`. The release input has one
Universal DMG and one signed Universal update archive shared by both macOS
architectures. Windows has one signed Setup EXE and the manual download ZIP.
The staged Tauri target retains the original signatures and points to the
verified archives by digest. Enable this workflow mode after the desktop
consumer can resolve the signed updater target.

The protected `Stage published Camoufox Runtime` workflow accepts the exact
reviewed version and SHA-256 of its already published public manifest. It
verifies both public archives and stages their original bytes for the
`alpha` channel. It works independently of the private Camoufox source
repository and its release credentials.

For an OMIM build pinned to an earlier Windows Runtime, dispatch the same
workflow with its exact version, `windows_build_sha256` and
`windows_build_size` from the reviewed OMIM lock. Leave `manifest_sha256`
empty. The workflow copies the original Windows ZIP, verifies the public
digest object and prints a `buildInputs` reference for retention. The active
alpha release is selected separately.

Each product can stage an immutable file with `node scripts/upload-distribution-r2.mjs --blob <file> --sha256 <digest> --bucket <bucket> --endpoint <endpoint>`. The publication uploader verifies the signed graph and all required blobs. It accepts files from the local staging directory or reads back already staged objects directly from R2. The protected job verifies the live R2 repository directly against `catalog/trust/2.root.json` (requiring only `contents: read` and `actions: read` GitHub workflow permissions, with no GitHub Release ledger tags), writes immutable targets and metadata with `If-None-Match: *`, activates `metadata/timestamp.json` last using the observed previous ETag (`If-Match`) or an explicit bootstrap, and then verifies every approved channel through the public origin.

Official publication requires stable Center and Agent installer records for
Linux amd64 and arm64. The protected job verifies these records before
activating the distribution. Before switching the timestamp, it checks that the Center
script read back from storage pins the signed archive URL, archive digest and
image. Scheduled renewal carries forward the exact verified installer targets.

## Unreferenced object summary

After activation and public readback succeed, `scripts/publish-distribution.mjs`
performs a read-only paginated R2 inventory scan (`list-objects-v2`) and compares
the bucket contents against the newly activated signed closure (root, timestamp,
snapshot, targets, staged `targets/*`, and verified `blobs/sha256/*`). It prints
a concise summary of the active object count and unreferenced object count and
bytes without deleting anything automatically.

## Renewal and recovery

Dispatch `Publish official distribution` from protected `main` with only
`mode=publish` or `mode=renew`. The workflow runs with minimal GitHub
permissions (`contents: read` and `actions: read`) and requires
`CATALOG_DISTRIBUTION_ENABLED` and `CATALOG_AUTOPUBLISH_DISABLED`. The next
publication revision auto-increments monotonically from the cryptographically
verified live R2 timestamp version (`timestampVersion + 1`), with no manual
revision, source-hash, or supersession inputs. When
`CATALOG_DISTRIBUTION_RENEWAL_ENABLED` is enabled, the same serialized
workflow checks freshness every six hours.

Renewal starts when at most 12 hours remain on the 24-hour timestamp (exiting
cleanly when more than 12 hours remain). It cryptographically verifies the live
R2 repository against `catalog/trust/2.root.json` via
`catalog-publish --distribution-inspect`, preserving exact published channel,
release, and updater target bytes while reusing package blobs. Renewal signs a
new timestamp and extends snapshot and targets metadata only when they are
nearing expiration; the client-visible targets revision can remain unchanged
across timestamp-only renewals. Activation uses the previous pointer's ETag
(`If-Match`), then verifies the exact public timestamp and signed channels.
Because `--distribution-inspect` verifies all TUF signatures and target digests
without rejecting an already-expired timestamp, outage recovery via either
`mode=renew` or `mode=publish` works directly against the live R2 state.
