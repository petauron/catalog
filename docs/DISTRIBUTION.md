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

A channel has a `name` and a `releases` array. Each release reference has a `release` identity and the SHA-256 of its exact target bytes. A release identity consists of `component`, `version`, and optional `revision`. The logical target is `releases/<component>/<version>.json`. If there is a nonzero package revision, append `_r<revision>` before `.json`. The physical filename is hash-prefixed by TUF. An unpublished identity can be corrected. A published identity remains immutable in the protected publication ledger, even after all active channels stop referencing it.

Managed applications have a signed channel presentation and an immutable deployment recipe. The presentation contains localized names, descriptions and setting labels. The release contains runtime configuration, service entry points, input constraints and artifact references. The reader projects the release onto the typed runtime API after checking that its dependencies and configuration match.

A release declares its kind and the supported platform artifacts or pinned OCI images. Each artifact descriptor has `name`, `role`, `sha256` and `size`. Its object key is derived as `blobs/sha256/<sha256>`. Platform records are explicit, so a universal desktop artifact can be shared by two records without a second object. A native application has one primary `.vast` archive per platform. File and service dependencies have their own exact release targets and independent archives. Native releases pin the appropriate dependency references on each platform. Standalone clients use their platform installer and updater protocol.

Glivela's controller release binds its workspace UI to the exact native release, platform and signed member paths and digests. OMIM's release binds the exact versioned Tauri update target. The release graph is verified against one TUF snapshot before planning a deployment or choosing an updater.

Vastora program installer targets bind the source commit. Agent targets include the compressed archive digest and extracted executable digest for Linux amd64 and arm64. Center targets include the bootstrap script, install archive and pinned Center image.

## Staging and verification

Use `catalog-pack --input <archive> --sha256 <source-sha256> --output <file.vast> --component <component> --version <version> --revision <package-revision> --arch <architecture>` to produce a deterministic primary package from a verified source archive. It embeds the release identity, platform and signed file inventory. The package SHA-256 always comes from the output bytes.

The protected publication job reads `catalog/distribution.json` from the reviewed main commit using `catalog-publish --distribution-source <file>`. The compiler fills the exact hashes in signed release, channel and updater references. For a directly authored directory of logical target JSON files, use `--distribution-input <directory>`. The publisher uses the approved root, role signers, revision and protected previous publication state. It writes a staging repository and `publication-state.json` for the protected ledger. Verify the TUF metadata and release graph with `catalog-verify --distribution --directory <staged> --root <root> --channel stable --revision <revision> --sha256 <channel-target-sha256>`. Use `--origin <https-origin>` in place of `--directory` for network verification.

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

For later Daylight, Glivela and Senlun releases, dispatch `Stage verified native distribution` from protected main with the reviewed product, tag, source SHA, release run and native package revision. It checks the upstream CI, release assets and provenance under that product's source policy, then builds and verifies one `.vast` per Linux architecture. It stages Caddy, Xray and iperf3 as independent verified archives. A Senlun Service-only release supplies the pinned image and leaves the existing Agent package eligible for the channel. Glivela UI members are checked against the release digests in both native packages. No legacy download mirror is needed for this staging workflow.

Use the successful run's release input when reviewing `catalog/distribution.json`. Keep the reviewed deployment recipe on the native release, add its exact `platforms` and dependency release records, and bind any returned image and UI members to the corresponding container release. The workflow emits these inputs only after authenticated and public blob readback. The compiler checks the complete deployment recipe and the dependency graph before signing.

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

Each product can stage an immutable file with `node scripts/upload-distribution-r2.mjs --blob <file> --sha256 <digest> --bucket <bucket> --endpoint <endpoint>`. The publication uploader verifies the signed graph and all required blobs. It accepts files from the local staging directory or reads back already staged objects directly from R2. The protected job stores the exact signed files in its separate `distribution-rN` release ledger before writing the immutable targets and metadata. It activates `metadata/timestamp.json` last using the observed previous ETag or an explicit bootstrap, then verifies every approved channel through the public origin.

Official publication requires stable Center and Agent installer records for
Linux amd64 and arm64. The protected job verifies these records before saving
the release ledger. Before switching the timestamp, it checks that the Center
script read back from storage pins the signed archive URL, archive digest and
image. Scheduled renewal carries forward the exact verified installer targets.

## Retention preview

`node scripts/collect-distribution-retention.mjs <new-evidence-directory>`
uses the authorized R2 list/read credentials and the authenticated GitHub
release inventory. It records the exact active timestamp and its finalized
ledger, the full paginated digest-object inventory and immutable historical
release targets. It rejects a timestamp change during collection. Keep the
evidence directory with the application and recovery reference inventories.

`catalog-retention` consumes the captured `distribution-publication.json`,
its `--ledger-sha256` and active `--timestamp-sha256` from
`collection.json`, the independent `--root`, the captured `--history`
directory and `--inventory inventory.json`. Pass a reviewed `--references`
file obtained from installed applications, outstanding tasks, usable recovery
points, pending publications and active build locks. It contains objects named
`installed`, `inFlight`, `recovery`, `pendingPublication` and `buildInputs`. Each contains arrays
`releases` (exact release identities) and `blobSHA256` (explicit digests).
Use empty arrays only for a source checked to be empty.

The preview authenticates every active channel and keeps the newest package
revision for each of the last ten version tags per product. It also keeps
the exact observed references and follows their dependencies and packaged UI
archives. A directly referenced digest protects the release closure that uses
it. Objects with no signed history stay held for investigation. The output
lists review candidates with exact key, size, ETag and last-modified time.
A missing protected object sets `reviewBlocked`. The preview only reads
digest objects and their supporting metadata.

## Renewal and recovery

Dispatch `Publish official distribution` with `mode=publish`, the next
publication revision and the reviewed source hash to publish new content.
The workflow requires `CATALOG_DISTRIBUTION_ENABLED` and
`CATALOG_AUTOPUBLISH_DISABLED`. When
`CATALOG_DISTRIBUTION_RENEWAL_ENABLED` is enabled, the same serialized
workflow checks freshness every six hours. For a manual freshness check,
dispatch `mode=renew` with the publication inputs empty.

Renewal starts when at most 12 hours remain on the 24-hour timestamp. It
authenticates the latest published ledger and requires its exact live pointer.
Channel, release and updater target bytes stay identical, and package blobs
are reused. Renewal signs a new timestamp and extends snapshot and targets
metadata only when they are nearing expiration. The ledger revision tracks the
timestamp version. The client-visible targets revision can remain the same
across renewals. Activation uses the previous pointer's ETag, then verifies the
exact public timestamp and signed channels. A draft renewal can resume its
original signed bytes. An expired pending revision needs explicit
supersession through `mode=publish` with a higher approved revision.
