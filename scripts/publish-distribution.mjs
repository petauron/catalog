#!/usr/bin/env node
// Run only in the protected signing workflow. Derives the previous TUF state
// directly from the live R2 repository verified against the trusted root.
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";
import { collectDistributionFiles, distributionPublicMetadata, uploadDistribution } from "./upload-distribution-r2.mjs";

const pointer = "metadata/timestamp.json";
const origin = "https://downloads.petauron.com/";
const digest = /^[a-f0-9]{64}$/;
const eTagPattern = /^"[A-Za-z0-9-]+"$/;
const renewalLeadMilliseconds = 12 * 60 * 60 * 1000;

async function readPublicTimestamp(expected, fetcher = fetch) {
  const response = await fetcher(new URL(pointer, origin), {
    redirect: "error", signal: AbortSignal.timeout(15000), cache: "no-store",
  });
  if (response.status !== 200 || !response.body || Number(response.headers.get("content-length") ?? 0) > expected.length) {
    await response.body?.cancel();
    throw new Error("Public distribution timestamp is unavailable or differs from the activated snapshot");
  }
  const chunks = [];
  let size = 0;
  for await (const chunk of response.body) {
    size += chunk.length;
    if (size > expected.length) throw new Error("Public timestamp exceeds the expected size");
    chunks.push(chunk);
  }
  if (!Buffer.concat(chunks).equals(expected)) throw new Error("Public timestamp differs from the activated snapshot");
}

async function verifyPublicTimestamp(expected, fetcher = fetch) {
  for (const wait of [1000, 3000]) {
    try {
      await readPublicTimestamp(expected, fetcher);
      return;
    } catch {
      await delay(wait);
    }
  }
  await readPublicTimestamp(expected, fetcher);
}

function listBucketObjects(aws) {
  const objects = [];
  const tokens = new Set();
  let continuation;
  do {
    const page = JSON.parse(aws("list-objects-v2", "--no-paginate",
      ...(continuation ? ["--continuation-token", continuation] : [])).toString("utf8"));
    if (typeof page.IsTruncated !== "boolean" || (page.Contents !== undefined && !Array.isArray(page.Contents))) {
      throw new Error("Incomplete R2 inventory page");
    }
    for (const item of page.Contents ?? []) {
      if (typeof item?.Key === "string") {
        objects.push({ key: item.Key, size: Number(item.Size ?? 0) });
      }
    }
    continuation = page.NextContinuationToken;
    if (!page.IsTruncated) {
      if (continuation) throw new Error("R2 inventory pagination was inconsistent");
      return objects;
    }
    if (typeof continuation !== "string" || !continuation || tokens.has(continuation)) {
      throw new Error("R2 inventory cannot be fully paginated");
    }
    tokens.add(continuation);
  } while (continuation);
  throw new Error("Incomplete R2 inventory");
}

function resolvePriorPath(priorDir, key) {
  if (!distributionPublicMetadata.test(key)) {
    throw new Error(`Unexpected live distribution object key: ${key}`);
  }
  const destination = path.join(priorDir, key);
  const relative = path.relative(priorDir, destination);
  if (relative === "" || relative.startsWith("..") || path.isAbsolute(relative)) {
    throw new Error(`Invalid live distribution destination path: ${key}`);
  }
  mkdirSync(path.dirname(destination), { recursive: true, mode: 0o700 });
  return destination;
}

function readStagedTargetRevision(staged, state) {
  const timestampBytes = readFileSync(path.join(staged, pointer));
  const timestamp = JSON.parse(timestampBytes.toString("utf8")).signed;
  const snapshotVersion = timestamp?.meta?.["snapshot.json"]?.version;
  if (timestamp?._type !== "timestamp" || !Number.isSafeInteger(snapshotVersion) || snapshotVersion <= 0) {
    throw new Error("Staged distribution timestamp is invalid");
  }
  const snapshot = JSON.parse(readFileSync(path.join(staged, `metadata/${snapshotVersion}.snapshot.json`), "utf8")).signed;
  const targetRevision = snapshot?.meta?.["targets.json"]?.version;
  if (snapshot?._type !== "snapshot" || snapshot.version !== snapshotVersion ||
      !Number.isSafeInteger(targetRevision) || targetRevision <= 0 || targetRevision > snapshotVersion ||
      state?.revision !== targetRevision || !state?.immutableTargets || !digest.test(state?.channelDigests?.stable ?? "")) {
    throw new Error("Staged distribution metadata is incomplete");
  }
  return { timestampBytes, targetRevision };
}

export async function publishDistribution(env = process.env, run = execFileSync, upload = uploadDistribution, fetcher = fetch) {
  const { GITHUB_REPOSITORY: repository, GITHUB_REF: ref, GITHUB_SHA: commit, RUNNER_TEMP: workspace,
    DISTRIBUTION_PUBLISHER: publisher, DISTRIBUTION_VERIFY: verifier,
    R2_BUCKET_NAME: bucket, R2_ENDPOINT: endpoint } = env;
  const mode = env.DISTRIBUTION_MODE || "publish";
  const renewal = mode === "renew";
  if (repository !== "petauron/catalog" || ref !== "refs/heads/main" ||
      env.CATALOG_DISTRIBUTION_ENABLED !== "true" || env.CATALOG_AUTOPUBLISH_DISABLED !== "true" ||
      !workspace || !publisher || !verifier || !/^[a-f0-9]{40}$/.test(commit ?? "") ||
      !["publish", "renew"].includes(mode) ||
      !/^[a-z0-9][a-z0-9.-]+$/.test(bucket ?? "") ||
      !/^https:\/\/[a-z0-9]+\.r2\.cloudflarestorage\.com$/.test(endpoint ?? "")) {
    throw new Error("Official distribution requires protected main, cutover approval and valid publication inputs");
  }
  const execute = (command, args) => run(command, args, { stdio: ["ignore", "pipe", "pipe"], maxBuffer: 45 * 1024 * 1024 });
  if (execute("git", ["rev-parse", "HEAD"]).toString().trim() !== commit) throw new Error("Reviewed source commit differs");
  const source = "catalog/distribution.json";
  const root = "catalog/trust/2.root.json";
  const rootVersion = JSON.parse(readFileSync(root, "utf8")).signed?.version;
  if (!Number.isSafeInteger(rootVersion) || rootVersion <= 0) throw new Error("Trusted root version is invalid");
  const aws = (...args) => execute("aws", ["--cli-connect-timeout", "10", "--cli-read-timeout", "60", "s3api",
    ...args, "--bucket", bucket, "--endpoint-url", endpoint, "--no-cli-pager"]);

  const work = mkdtempSync(path.join(workspace, "vastora-distribution-"));
  try {
    const priorDir = path.join(work, "prior");
    const staged = path.join(work, "staged");
    mkdirSync(priorDir, { mode: 0o700 });

    let previousETag;
    let bootstrap = false;
    const priorTimestampPath = resolvePriorPath(priorDir, pointer);
    try {
      const response = JSON.parse(aws("get-object", "--key", pointer, priorTimestampPath).toString("utf8"));
      if (typeof response.ETag !== "string" || !eTagPattern.test(response.ETag)) {
        throw new Error("Distribution pointer ETag is missing");
      }
      previousETag = response.ETag;
    } catch (error) {
      if (!renewal && env.DISTRIBUTION_BOOTSTRAP === "true" && /\(NoSuchKey\)/.test(String(error?.stderr ?? ""))) {
        bootstrap = true;
      } else {
        throw error;
      }
    }

    let inspected;
    if (!bootstrap) {
      const timestampSigned = JSON.parse(readFileSync(priorTimestampPath, "utf8")).signed;
      const snapshotVersion = timestampSigned?.meta?.["snapshot.json"]?.version;
      if (!Number.isSafeInteger(snapshotVersion) || snapshotVersion <= 0) {
        throw new Error("Live distribution timestamp has invalid snapshot version");
      }
      const rootKey = `metadata/${rootVersion}.root.json`;
      aws("get-object", "--key", rootKey, resolvePriorPath(priorDir, rootKey));

      const snapshotKey = `metadata/${snapshotVersion}.snapshot.json`;
      const priorSnapshotPath = resolvePriorPath(priorDir, snapshotKey);
      aws("get-object", "--key", snapshotKey, priorSnapshotPath);

      const snapshotSigned = JSON.parse(readFileSync(priorSnapshotPath, "utf8")).signed;
      const targetsVersion = snapshotSigned?.meta?.["targets.json"]?.version;
      if (!Number.isSafeInteger(targetsVersion) || targetsVersion <= 0 || targetsVersion > snapshotVersion) {
        throw new Error("Live distribution snapshot has invalid targets version");
      }
      const targetsKey = `metadata/${targetsVersion}.targets.json`;
      const priorTargetsPath = resolvePriorPath(priorDir, targetsKey);
      aws("get-object", "--key", targetsKey, priorTargetsPath);

      const targetsSigned = JSON.parse(readFileSync(priorTargetsPath, "utf8")).signed;
      if (!targetsSigned?.targets || typeof targetsSigned.targets !== "object" || Array.isArray(targetsSigned.targets)) {
        throw new Error("Live distribution targets metadata is invalid");
      }
      const targetEntries = Object.entries(targetsSigned.targets);
      if (targetEntries.length === 0 || targetEntries.length > 4096) {
        throw new Error("Live distribution targets count is invalid");
      }
      for (const [name, meta] of targetEntries) {
        const sha = meta?.hashes?.sha256;
        if (typeof sha !== "string" || !digest.test(sha) || name !== path.posix.normalize(name) || path.posix.isAbsolute(name)) {
          throw new Error("Live distribution target descriptor is invalid");
        }
        const key = path.posix.join("targets", path.posix.dirname(name), `${sha}.${path.posix.basename(name)}`);
        aws("get-object", "--key", key, resolvePriorPath(priorDir, key));
      }

      inspected = JSON.parse(execute(publisher, ["--distribution-inspect", priorDir, "--root", root]).toString("utf8"));
      const inspectedExpires = Date.parse(inspected?.timestampExpires);
      if (!Number.isSafeInteger(inspected?.timestampVersion) || inspected.timestampVersion <= 0 ||
          !Number.isSafeInteger(inspected?.targetRevision) || inspected.targetRevision <= 0 ||
          !Number.isFinite(inspectedExpires) || !inspected?.state || inspected.state.revision !== inspected.targetRevision) {
        throw new Error("Inspected distribution snapshot is incomplete");
      }
      if (renewal && inspectedExpires - Date.now() > renewalLeadMilliseconds) {
        console.log("Distribution timestamp has more than 12 hours remaining.");
        return { mode, skipped: true, timestampVersion: inspected.timestampVersion, targetRevision: inspected.targetRevision };
      }
    }

    const nextRevision = bootstrap ? 1 : inspected.timestampVersion + 1;
    if (!Number.isSafeInteger(nextRevision) || nextRevision <= 0) {
      throw new Error("No portable revision remains for distribution publication");
    }

    const publishArgs = renewal ? ["--distribution-renew", priorDir] : ["--distribution-source", source];
    publishArgs.push("--root", root, "--output", staged, "--revision", String(nextRevision));
    if (bootstrap) {
      publishArgs.push("--bootstrap");
    } else {
      const previousStatePath = path.join(work, "previous.json");
      writeFileSync(previousStatePath, JSON.stringify(inspected.state), { mode: 0o600 });
      publishArgs.push("--previous", previousStatePath);
    }
    for (const role of ["targets", "snapshot", "timestamp"]) {
      const locations = env[`CATALOG_${role.toUpperCase()}_KEY_FILE`];
      if (!locations) throw new Error("A publication signer is unavailable");
      publishArgs.push(`--${role}-keys`, locations);
    }
    execute(publisher, publishArgs);

    if (renewal) {
      const stagedTargets = collectDistributionFiles(staged)
        .filter(entry => entry.key.startsWith("targets/"))
        .map(entry => entry.key)
        .sort();
      const priorTargets = collectDistributionFiles(priorDir)
        .filter(entry => entry.key.startsWith("targets/"))
        .map(entry => entry.key)
        .sort();
      if (stagedTargets.length !== priorTargets.length || stagedTargets.some((key, index) =>
        key !== priorTargets[index] || !readFileSync(path.join(staged, key)).equals(readFileSync(path.join(priorDir, key))))) {
        throw new Error("Renewal must retain the exact published target bytes");
      }
    }

    const state = JSON.parse(readFileSync(path.join(staged, "publication-state.json"), "utf8"));
    const { timestampBytes, targetRevision } = readStagedTargetRevision(staged, state);
    execute(verifier, ["--distribution", "--directory", staged, "--root", root, "--channel", "stable",
      "--revision", String(targetRevision), "--sha256", state.channelDigests.stable, "--require-vastora-installers"]);

    await upload({
      directory: staged, root, verifier, revision: targetRevision,
      channels: state.channelDigests, bucket, endpoint,
      previousETag, bootstrap, metadataOnly: renewal,
    }, run);

    await verifyPublicTimestamp(timestampBytes, fetcher);

    const activeBlobs = new Set();
    for (const [channel, hash] of Object.entries(state.channelDigests)) {
      const verifyArgs = ["--distribution", "--origin", origin, "--root", root, "--channel", channel,
        "--revision", String(targetRevision), "--sha256", hash];
      if (channel === "stable") verifyArgs.push("--require-vastora-installers");
      const verified = JSON.parse(execute(verifier, verifyArgs).toString("utf8"));
      for (const blob of verified.blobs ?? []) {
        if (typeof blob?.sha256 === "string" && digest.test(blob.sha256)) {
          activeBlobs.add(`blobs/sha256/${blob.sha256}`);
        }
      }
    }

    const activeKeys = new Set([...collectDistributionFiles(staged).map(entry => entry.key), ...activeBlobs]);
    let unreferencedCount = 0;
    let unreferencedBytes = 0;
    try {
      for (const object of listBucketObjects(aws)) {
        if (!activeKeys.has(object.key)) {
          unreferencedCount++;
          unreferencedBytes += object.size;
        }
      }
      console.log(`Active closure: ${activeKeys.size} objects; unreferenced objects in R2: ${unreferencedCount} objects (${unreferencedBytes} bytes)`);
    } catch {
      console.log(`Active closure: ${activeKeys.size} objects; read-only R2 inventory preview unavailable.`);
    }

    return {
      mode,
      skipped: false,
      revision: nextRevision,
      targetRevision,
      activeObjects: activeKeys.size,
      unreferencedObjects: unreferencedCount,
      unreferencedBytes,
    };
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  try {
    await publishDistribution();
  } catch {
    console.error("Distribution publication was not confirmed.");
    process.exitCode = 1;
  }
}
