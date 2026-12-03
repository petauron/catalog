import test from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { Readable } from "node:stream";
import { publishDistribution } from "./publish-distribution.mjs";

const sha256 = raw => createHash("sha256").update(raw).digest("hex");
const commit = "a".repeat(40);
const activeBlobSha = "1".repeat(64);
const staleBlobSha = "2".repeat(64);
const rootBytes = readFileSync("catalog/trust/2.root.json");

function makeTargetBundle(channelText, releaseText) {
  const channelRaw = Buffer.from(channelText);
  const releaseRaw = Buffer.from(releaseText);
  const channelSha = sha256(channelRaw);
  const releaseSha = sha256(releaseRaw);
  return {
    channelRaw,
    releaseRaw,
    channelSha,
    releaseSha,
    channelKey: `targets/channels/${channelSha}.stable.json`,
    releaseKey: `targets/releases/vastora-center/${releaseSha}.v1.0.0.json`,
    targetsMeta: {
      "channels/stable.json": { length: channelRaw.length, hashes: { sha256: channelSha } },
      "releases/vastora-center/v1.0.0.json": { length: releaseRaw.length, hashes: { sha256: releaseSha } },
    },
    state: revision => ({
      revision,
      immutableTargets: { "releases/vastora-center/v1.0.0.json": releaseSha },
      channelDigests: { stable: channelSha },
    }),
  };
}

function createFixture(t, options = {}) {
  const temp = mkdtempSync(path.join(tmpdir(), "publish-distribution-test-"));
  t.after(() => rmSync(temp, { recursive: true, force: true }));

  const priorRev = options.priorRevision ?? 291;
  const priorTargetRev = options.priorTargetRevision ?? priorRev;
  const priorExpires = options.priorExpires ?? new Date(Date.now() + 6 * 60 * 60 * 1000).toISOString();
  const priorETag = "priorETag" in options ? options.priorETag : '"etag-r291"';
  const priorTargets = makeTargetBundle('{"name":"stable","releases":[]}', '{"release":{"component":"vastora-center","version":"v1.0.0"}}');
  const nextTargets = options.nextTargets ?? makeTargetBundle('{"name":"stable","releases":["v2"]}', '{"release":{"component":"vastora-center","version":"v1.0.0"}}');

  const priorObjects = new Map();
  if (!options.emptyBucket) {
    priorObjects.set("metadata/2.root.json", rootBytes);
    priorObjects.set("metadata/timestamp.json", Buffer.from(JSON.stringify({
      signed: {
        _type: "timestamp",
        version: priorRev,
        expires: priorExpires,
        meta: { "snapshot.json": { version: priorTargetRev } },
      },
    })));
    priorObjects.set(`metadata/${priorTargetRev}.snapshot.json`, Buffer.from(JSON.stringify({
      signed: {
        _type: "snapshot",
        version: priorTargetRev,
        meta: { "targets.json": { version: priorTargetRev } },
      },
    })));
    priorObjects.set(`metadata/${priorTargetRev}.targets.json`, Buffer.from(JSON.stringify({
      signed: {
        _type: "targets",
        version: priorTargetRev,
        targets: priorTargets.targetsMeta,
      },
    })));
    priorObjects.set(priorTargets.channelKey, priorTargets.channelRaw);
    priorObjects.set(priorTargets.releaseKey, priorTargets.releaseRaw);
  }

  const calls = [];
  const uploads = [];
  let stagedTimestampBytes = null;

  const run = (command, args) => {
    calls.push({ command, args: [...args] });
    assert.notEqual(command, "gh", "publishDistribution must never invoke gh");

    if (command === "git") {
      assert.deepEqual(args, ["rev-parse", "HEAD"]);
      return Buffer.from(commit + "\n");
    }

    if (command === "aws") {
      const subcommandIndex = args.indexOf("s3api") + 1;
      const subcommand = args[subcommandIndex];
      if (subcommand === "get-object") {
        const keyIndex = args.indexOf("--key");
        const key = args[keyIndex + 1];
        const dest = args[keyIndex + 2];
        if (!priorObjects.has(key)) {
          const err = new Error("NoSuchKey");
          err.stderr = "An error occurred (NoSuchKey) when calling the GetObject operation: The specified key does not exist.";
          throw err;
        }
        writeFileSync(dest, priorObjects.get(key));
        return Buffer.from(JSON.stringify(key === "metadata/timestamp.json" ? { ETag: priorETag } : { ETag: '"obj"' }));
      }
      if (subcommand === "list-objects-v2") {
        assert.ok(args.includes("--no-paginate"), "list-objects-v2 must disable AWS CLI auto-pagination");
        const tokenIndex = args.indexOf("--continuation-token");
        if (tokenIndex === -1) {
          return Buffer.from(JSON.stringify({
            IsTruncated: true,
            NextContinuationToken: "page-2",
            Contents: [
              { Key: "metadata/2.root.json", Size: rootBytes.length },
              { Key: "metadata/timestamp.json", Size: 200 },
              { Key: `blobs/sha256/${activeBlobSha}`, Size: 1234 },
              { Key: `blobs/sha256/${staleBlobSha}`, Size: 4096 },
            ],
          }));
        }
        assert.equal(args[tokenIndex + 1], "page-2");
        return Buffer.from(JSON.stringify({
          IsTruncated: false,
          Contents: [
            { Key: "metadata/290.targets.json", Size: 512 },
          ],
        }));
      }
      throw new Error(`Unexpected aws subcommand: ${subcommand}`);
    }

    if (command === "/fake/catalog-publish") {
      const inspectIdx = args.indexOf("--distribution-inspect");
      if (inspectIdx !== -1) {
        if (options.failInspect) throw new Error("distribution: invalid repository timestamp");
        const priorDir = args[inspectIdx + 1];
        assert.equal(args[args.indexOf("--root") + 1], "catalog/trust/2.root.json");
        assert.ok(readFileSync(path.join(priorDir, "metadata/2.root.json")).equals(rootBytes));
        assert.ok(readFileSync(path.join(priorDir, "metadata/timestamp.json")).length > 0);
        assert.ok(readFileSync(path.join(priorDir, priorTargets.channelKey)).equals(priorTargets.channelRaw));
        assert.ok(readFileSync(path.join(priorDir, priorTargets.releaseKey)).equals(priorTargets.releaseRaw));
        return Buffer.from(JSON.stringify({
          timestampVersion: priorRev,
          snapshotVersion: priorTargetRev,
          targetRevision: priorTargetRev,
          timestampExpires: priorExpires,
          state: priorTargets.state(priorTargetRev),
        }));
      }

      const isRenew = args.includes("--distribution-renew");
      const outputDir = args[args.indexOf("--output") + 1];
      const revision = Number(args[args.indexOf("--revision") + 1]);
      const stagedTargetRev = isRenew ? priorTargetRev : revision;
      const bundle = isRenew ? priorTargets : nextTargets;
      const state = bundle.state(stagedTargetRev);

      mkdirSync(path.join(outputDir, "metadata"), { recursive: true });
      writeFileSync(path.join(outputDir, "metadata/2.root.json"), rootBytes);
      stagedTimestampBytes = Buffer.from(JSON.stringify({
        signed: {
          _type: "timestamp",
          version: revision,
          expires: new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString(),
          meta: { "snapshot.json": { version: stagedTargetRev } },
        },
      }));
      writeFileSync(path.join(outputDir, "metadata/timestamp.json"), stagedTimestampBytes);
      writeFileSync(path.join(outputDir, `metadata/${stagedTargetRev}.snapshot.json`), JSON.stringify({
        signed: {
          _type: "snapshot",
          version: stagedTargetRev,
          meta: { "targets.json": { version: stagedTargetRev } },
        },
      }));
      writeFileSync(path.join(outputDir, `metadata/${stagedTargetRev}.targets.json`), JSON.stringify({
        signed: {
          _type: "targets",
          version: stagedTargetRev,
          targets: bundle.targetsMeta,
        },
      }));
      mkdirSync(path.join(outputDir, path.dirname(bundle.channelKey)), { recursive: true });
      mkdirSync(path.join(outputDir, path.dirname(bundle.releaseKey)), { recursive: true });
      const channelBytes = (isRenew && options.driftRenewTarget)
        ? Buffer.concat([bundle.channelRaw, Buffer.from(" ")])
        : bundle.channelRaw;
      writeFileSync(path.join(outputDir, bundle.channelKey), channelBytes);
      writeFileSync(path.join(outputDir, bundle.releaseKey), bundle.releaseRaw);
      writeFileSync(path.join(outputDir, "publication-state.json"), JSON.stringify(state));
      return Buffer.from(`Prepared distribution revision ${revision}.\n`);
    }

    if (command === "/fake/catalog-verify") {
      const channel = args[args.indexOf("--channel") + 1];
      const revision = Number(args[args.indexOf("--revision") + 1]);
      const hash = args[args.indexOf("--sha256") + 1];
      return Buffer.from(JSON.stringify({
        channel,
        revision,
        sha256: hash,
        blobs: [{ sha256: activeBlobSha, size: 1234 }],
      }));
    }

    throw new Error(`Unexpected command: ${command}`);
  };

  const upload = async uploadOptions => {
    uploads.push(uploadOptions);
  };

  const fetcher = async url => {
    assert.equal(String(url), "https://downloads.petauron.com/metadata/timestamp.json");
    return {
      status: 200,
      headers: new Headers({ "content-length": String(stagedTimestampBytes.length) }),
      body: Readable.from([stagedTimestampBytes]),
    };
  };

  const env = {
    GITHUB_REPOSITORY: "petauron/catalog",
    GITHUB_REF: "refs/heads/main",
    GITHUB_SHA: commit,
    CATALOG_DISTRIBUTION_ENABLED: "true",
    CATALOG_AUTOPUBLISH_DISABLED: "true",
    RUNNER_TEMP: temp,
    DISTRIBUTION_MODE: options.mode ?? "publish",
    DISTRIBUTION_PUBLISHER: "/fake/catalog-publish",
    DISTRIBUTION_VERIFY: "/fake/catalog-verify",
    R2_BUCKET_NAME: "petauron-downloads",
    R2_ENDPOINT: "https://exampleaccount.r2.cloudflarestorage.com",
    CATALOG_TARGETS_KEY_FILE: "/fake/targets.pem",
    CATALOG_SNAPSHOT_KEY_FILE: "/fake/snapshot.pem",
    CATALOG_TIMESTAMP_KEY_FILE: "/fake/timestamp.pem",
    ...(options.envOverrides ?? {}),
  };

  return { env, run, upload, fetcher, calls, uploads, priorTargets, nextTargets };
}

async function captureLogs(fn) {
  const logs = [];
  const orig = console.log;
  console.log = (...args) => logs.push(args.join(" "));
  try {
    const result = await fn();
    return { result, logs };
  } finally {
    console.log = orig;
  }
}

test("auto-increment publish verifies live R2 r291, signs 292, uploads with previousETag, summarizes R2, and makes zero gh calls", async t => {
  const f = createFixture(t, { mode: "publish", priorRevision: 291, priorETag: '"etag-r291"' });
  const { result, logs } = await captureLogs(() => publishDistribution(f.env, f.run, f.upload, f.fetcher));

  assert.equal(result.mode, "publish");
  assert.equal(result.skipped, false);
  assert.equal(result.revision, 292);
  assert.equal(result.targetRevision, 292);
  assert.equal(result.activeObjects, 7); // root + timestamp + snapshot + targets + 2 staged targets + 1 active blob
  assert.equal(result.unreferencedObjects, 2); // stale blob (4096) + old 290.targets.json (512)
  assert.equal(result.unreferencedBytes, 4608);

  const publishCall = f.calls.find(c => c.command === "/fake/catalog-publish" && c.args.includes("--distribution-source"));
  assert.ok(publishCall);
  assert.equal(publishCall.args[publishCall.args.indexOf("--revision") + 1], "292");
  assert.ok(publishCall.args.includes("--previous"));

  assert.equal(f.uploads.length, 1);
  assert.equal(f.uploads[0].revision, 292);
  assert.equal(f.uploads[0].previousETag, '"etag-r291"');
  assert.equal(f.uploads[0].bootstrap, false);
  assert.equal(f.uploads[0].metadataOnly, false);

  assert.ok(logs.includes("Active closure: 7 objects; unreferenced objects in R2: 2 objects (4608 bytes)"));
  assert.equal(f.calls.filter(c => c.command === "gh").length, 0);
});

test("renew skips cleanly when more than 12 hours remain on timestamp", async t => {
  const f = createFixture(t, {
    mode: "renew",
    priorRevision: 291,
    priorExpires: new Date(Date.now() + 18 * 60 * 60 * 1000).toISOString(),
  });
  const { result, logs } = await captureLogs(() => publishDistribution(f.env, f.run, f.upload, f.fetcher));

  assert.equal(result.skipped, true);
  assert.equal(result.timestampVersion, 291);
  assert.equal(f.uploads.length, 0);
  assert.ok(logs.includes("Distribution timestamp has more than 12 hours remaining."));
  assert.equal(f.calls.filter(c => c.command === "/fake/catalog-publish" && c.args.includes("--distribution-renew")).length, 0);
});

test("renew runs when <=12 hours remain, preserves target revision, and enforces exact target bytes", async t => {
  const f = createFixture(t, {
    mode: "renew",
    priorRevision: 291,
    priorTargetRevision: 290,
    priorExpires: new Date(Date.now() + 4 * 60 * 60 * 1000).toISOString(),
  });
  const { result } = await captureLogs(() => publishDistribution(f.env, f.run, f.upload, f.fetcher));

  assert.equal(result.skipped, false);
  assert.equal(result.revision, 292);
  assert.equal(result.targetRevision, 290);
  assert.equal(f.uploads.length, 1);
  assert.equal(f.uploads[0].revision, 290);
  assert.equal(f.uploads[0].metadataOnly, true);
  assert.equal(f.uploads[0].previousETag, '"etag-r291"');

  const drifting = createFixture(t, {
    mode: "renew",
    priorRevision: 291,
    priorExpires: new Date(Date.now() + 2 * 60 * 60 * 1000).toISOString(),
    driftRenewTarget: true,
  });
  await assert.rejects(
    () => publishDistribution(drifting.env, drifting.run, drifting.upload, drifting.fetcher),
    /exact published target bytes/,
  );
  assert.equal(drifting.uploads.length, 0);
});

test("fails closed when live R2 metadata fails cryptographic inspect, ETag is invalid, or NoSuchKey lacks explicit bootstrap", async t => {
  const tampered = createFixture(t, { mode: "publish", failInspect: true });
  await assert.rejects(
    () => publishDistribution(tampered.env, tampered.run, tampered.upload, tampered.fetcher),
    /invalid repository timestamp/,
  );
  assert.equal(tampered.uploads.length, 0);

  const badETag = createFixture(t, { mode: "publish", priorETag: "" });
  await assert.rejects(
    () => publishDistribution(badETag.env, badETag.run, badETag.upload, badETag.fetcher),
    /ETag is missing/,
  );
  assert.equal(badETag.uploads.length, 0);

  const noBootstrapPublish = createFixture(t, { mode: "publish", emptyBucket: true });
  await assert.rejects(
    () => publishDistribution(noBootstrapPublish.env, noBootstrapPublish.run, noBootstrapPublish.upload, noBootstrapPublish.fetcher),
    /NoSuchKey/,
  );
  assert.equal(noBootstrapPublish.uploads.length, 0);

  const noBootstrapRenew = createFixture(t, {
    mode: "renew",
    emptyBucket: true,
    envOverrides: { DISTRIBUTION_BOOTSTRAP: "true" },
  });
  await assert.rejects(
    () => publishDistribution(noBootstrapRenew.env, noBootstrapRenew.run, noBootstrapRenew.upload, noBootstrapRenew.fetcher),
    /NoSuchKey/,
  );
  assert.equal(noBootstrapRenew.uploads.length, 0);
});

test("explicit bootstrap on empty bucket publishes revision 1 with bootstrap flag", async t => {
  const f = createFixture(t, {
    mode: "publish",
    emptyBucket: true,
    envOverrides: { DISTRIBUTION_BOOTSTRAP: "true" },
  });
  const { result } = await captureLogs(() => publishDistribution(f.env, f.run, f.upload, f.fetcher));
  assert.equal(result.revision, 1);
  assert.equal(result.targetRevision, 1);
  assert.equal(f.uploads.length, 1);
  assert.equal(f.uploads[0].bootstrap, true);
  assert.equal(f.uploads[0].previousETag, undefined);
});
