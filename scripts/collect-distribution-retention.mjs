#!/usr/bin/env node
// Collect read-only evidence for catalog-retention from the official bucket.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { verifyLedgerAsset } from "./publish-catalog.mjs";

const repository = "petauron/catalog";
const assetName = "distribution-publication.json";
const timestamp = "metadata/timestamp.json";
const hash = /^[a-f0-9]{64}$/;
const releaseName = /^releases\/[a-z0-9-]+\/v[a-zA-Z0-9._+-]+\.json$/;
const fingerprint = raw => createHash("sha256").update(raw).digest("hex");
const execute = (command, args) => execFileSync(command, args, {
  stdio: ["ignore", "pipe", "pipe"], timeout: 180000, maxBuffer: 45 * 1024 * 1024,
});

function readPointer(aws, file) {
  const response = JSON.parse(aws("get-object", "--key", timestamp, file));
  const raw = readFileSync(file);
  const revision = JSON.parse(raw)?.signed?.version;
  if (!/^"[A-Za-z0-9-]+"$/.test(response.ETag ?? "") || !Number.isSafeInteger(revision) || revision <= 0) {
    throw new Error("Active timestamp identity is invalid");
  }
  return { raw, revision, etag: response.ETag };
}

function listInventory(aws) {
  const contents = [];
  const tokens = new Set();
  let continuation;
  do {
    const page = JSON.parse(aws("list-objects-v2", "--prefix", "blobs/sha256/", "--no-paginate",
      ...(continuation ? ["--continuation-token", continuation] : [])));
    if (typeof page.IsTruncated !== "boolean" || (page.Contents !== undefined && !Array.isArray(page.Contents))) {
      throw new Error("Incomplete R2 inventory page");
    }
    contents.push(...(page.Contents ?? []));
    continuation = page.NextContinuationToken;
    if (!page.IsTruncated) {
      if (continuation) throw new Error("R2 inventory pagination was inconsistent");
      return { Contents: contents, IsTruncated: false };
    }
    if (typeof continuation !== "string" || !continuation || tokens.has(continuation)) {
      throw new Error("R2 inventory cannot be fully paginated");
    }
    tokens.add(continuation);
  } while (continuation);
  throw new Error("Incomplete R2 inventory");
}

function collect(directory, bucket, endpoint) {
  const aws = (...args) => execute("aws", ["--cli-connect-timeout", "10", "--cli-read-timeout", "60", "s3api",
    ...args, "--bucket", bucket, "--endpoint-url", endpoint, "--no-cli-pager"]);
  const gh = (...args) => execute("gh", args);
  const initial = readPointer(aws, path.join(directory, "timestamp.json"));
  const tag = "distribution-r" + initial.revision;
  const release = JSON.parse(gh("api", "repos/" + repository + "/releases/tags/" + tag));
  if (release.tag_name !== tag || release.draft !== false || !release.published_at || !/^[a-f0-9]{40}$/.test(release.target_commitish ?? "")) {
    throw new Error("The active timestamp has no finalized protected ledger");
  }
  const comparison = JSON.parse(gh("api", "repos/" + repository + "/compare/" + release.target_commitish + "...main"));
  if (!["identical", "ahead"].includes(comparison.status)) throw new Error("The ledger did not originate on main");
  gh("release", "download", tag, "--repo", repository, "--dir", directory, "--pattern", assetName);
  const ledgerRaw = readFileSync(path.join(directory, assetName));
  verifyLedgerAsset(release, ledgerRaw, { expectedAsset: assetName });
  const ledger = JSON.parse(ledgerRaw);
  if (ledger.revision !== initial.revision || ledger.commit !== release.target_commitish ||
      Buffer.from(ledger.files?.[timestamp] ?? "", "base64").compare(initial.raw) !== 0) {
    throw new Error("The active R2 pointer differs from the finalized ledger");
  }
  const state = JSON.parse(Buffer.from(ledger.files["publication-state.json"], "base64"));
  let historyCount = 0;
  for (const [name, digest] of Object.entries(state.immutableTargets)) {
    if (!name.startsWith("releases/")) continue;
    if (!releaseName.test(name) || !hash.test(digest)) throw new Error("Invalid protected release coordinate");
    const key = path.posix.join("targets", path.posix.dirname(name), digest + "." + path.posix.basename(name));
    if (!Object.hasOwn(ledger.files, key)) {
      const destination = path.join(directory, "history", key);
      mkdirSync(path.dirname(destination), { mode: 0o700, recursive: true });
      aws("get-object", "--key", key, destination);
      if (fingerprint(readFileSync(destination)) !== digest) throw new Error("Historical target digest mismatch");
    }
    historyCount++;
  }
  const inventory = listInventory(aws);
  const recheck = path.join(directory, "timestamp-recheck.json");
  const final = readPointer(aws, recheck);
  if (final.etag !== initial.etag || !final.raw.equals(initial.raw)) {
    throw new Error("Distribution changed while collecting the inventory");
  }
  rmSync(recheck);
  writeFileSync(path.join(directory, "inventory.json"), JSON.stringify(inventory) + "\n", { flag: "wx", mode: 0o600 });
  mkdirSync(path.join(directory, "history"), { mode: 0o700, recursive: true });
  const receipt = {
    bucket, revision: initial.revision, timestampSHA256: fingerprint(initial.raw),
    timestampETag: initial.etag, ledgerSHA256: fingerprint(ledgerRaw),
    releaseCount: historyCount, observedAt: new Date().toISOString(),
  };
  writeFileSync(path.join(directory, "collection.json"), JSON.stringify(receipt, null, 2) + "\n", { flag: "wx", mode: 0o600 });
  process.stdout.write(JSON.stringify(receipt, null, 2) + "\n");
}

let created = false;
const [output, ...extra] = process.argv.slice(2);
try {
  const { R2_BUCKET_NAME: bucket, R2_ENDPOINT: endpoint } = process.env;
  if (!output || extra.length || bucket !== "petauron-downloads" ||
      !/^https:\/\/[a-z0-9]+\.r2\.cloudflarestorage\.com$/.test(endpoint ?? "")) {
    throw new Error("The read-only collection requires a new output directory and the official R2 destination");
  }
  mkdirSync(output, { mode: 0o700 });
  created = true;
  collect(output, bucket, endpoint);
} catch {
  if (created) rmSync(output, { recursive: true, force: true });
  console.error("Distribution retention evidence could not be collected or changed during the read.");
  process.exitCode = 1;
}
