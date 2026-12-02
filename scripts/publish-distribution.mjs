#!/usr/bin/env node
// Run only in the protected signing workflow. GitHub releases keep exact
// signed bytes and immutable target history independently of the live pointer.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { lstatSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";
import { verifyLedgerAsset } from "./publish-catalog.mjs";
import { collectDistributionFiles, distributionPublicMetadata, uploadDistribution } from "./upload-distribution-r2.mjs";

const assetName = "distribution-publication.json";
const pointer = "metadata/timestamp.json";
const origin = "https://downloads.petauron.com/";
const sha256 = value => createHash("sha256").update(value).digest("hex");
const digest = /^[a-f0-9]{64}$/;
const matchRevision = /^distribution-r([1-9][0-9]*)$/;
const matchLegacyRevision = /^catalog-r([1-9][0-9]*)$/;
const approvedKey = name => name === "publication-state.json" || distributionPublicMetadata.test(name);
const renewalLeadMilliseconds = 12 * 60 * 60 * 1000;

function readLedgerFiles(record, directory) {
  if (!record.files || typeof record.files !== "object") throw new Error("Missing distribution ledger files");
  let size = 0;
  const files = {};
  for (const [name, encoded] of Object.entries(record.files)) {
    if (!approvedKey(name) || typeof encoded !== "string") throw new Error("Unexpected distribution ledger key");
    const raw = Buffer.from(encoded, "base64");
    size += raw.length;
    if (raw.toString("base64") !== encoded || raw.length === 0 || raw.length > 5 * 1024 * 1024 || size > 28 * 1024 * 1024) {
      throw new Error("Invalid distribution ledger bytes");
    }
    files[name] = raw;
  }
  const state = JSON.parse(files["publication-state.json"] ?? "{}");
  const timestamp = JSON.parse(files[pointer] ?? "{}").signed;
  const snapshotVersion = timestamp?.meta?.["snapshot.json"]?.version;
  const snapshot = JSON.parse(files[`metadata/${snapshotVersion}.snapshot.json`] ?? "{}").signed;
  const targetRevision = snapshot?.meta?.["targets.json"]?.version;
  const expires = Date.parse(timestamp?.expires);
  const channels = Object.entries(state.channelDigests ?? {});
  const stagedChannels = Object.keys(files).filter(name => name.startsWith("targets/channels/"));
  if (timestamp?._type !== "timestamp" || timestamp.version !== record.revision || !Number.isFinite(expires) ||
      !Number.isSafeInteger(snapshotVersion) || snapshotVersion <= 0 || snapshotVersion > record.revision ||
      snapshot?._type !== "snapshot" || snapshot.version !== snapshotVersion ||
      !Number.isSafeInteger(targetRevision) || targetRevision <= 0 || targetRevision > snapshotVersion ||
      !files[`metadata/${targetRevision}.targets.json`] || state.revision !== targetRevision ||
      !state.immutableTargets || !digest.test(state.channelDigests?.stable ?? "") ||
      channels.length !== stagedChannels.length) {
    throw new Error("Incomplete distribution ledger");
  }
  for (const [channel, hash] of channels) {
    const raw = files[`targets/channels/${hash}.${channel}.json`];
    if (!/^[a-z0-9][a-z0-9-]{0,62}$/.test(channel) || !digest.test(hash) || !raw || sha256(raw) !== hash) {
      throw new Error("Distribution channel ledger hash mismatch");
    }
  }
  if (directory) {
    mkdirSync(directory, { mode: 0o700 });
    for (const [name, raw] of Object.entries(files)) {
      const output = path.join(directory, name);
      mkdirSync(path.dirname(output), { recursive: true, mode: 0o700 });
      writeFileSync(output, raw, { flag: "wx", mode: 0o600 });
    }
  }
  return { state, files, expires, targetRevision };
}

const includesUploadedAsset = release => release.assets?.some(asset => asset.name === assetName && asset.state === "uploaded");

async function readPublicTimestamp(expected) {
  const response = await fetch(new URL(pointer, origin), {
    redirect: "error", signal: AbortSignal.timeout(15000), cache: "no-store",
  });
  if (response.status !== 200 || !response.body || Number(response.headers.get("content-length") ?? 0) > expected.length) {
    await response.body?.cancel();
    throw new Error("Public distribution timestamp is unavailable or differs from the protected ledger");
  }
  const chunks = [];
  let size = 0;
  for await (const chunk of response.body) {
    size += chunk.length;
    if (size > expected.length) throw new Error("Public timestamp exceeds the expected size");
    chunks.push(chunk);
  }
  if (!Buffer.concat(chunks).equals(expected)) throw new Error("Public timestamp differs from the activated ledger");
}

async function verifyPublicTimestamp(expected) {
  for (const wait of [1000, 3000]) {
    try {
      await readPublicTimestamp(expected);
      return;
    } catch {
      await delay(wait);
    }
  }
  await readPublicTimestamp(expected);
}

export async function publishDistribution(env = process.env, run = execFileSync, upload = uploadDistribution) {
  const { GITHUB_REPOSITORY: repository, GITHUB_REF: ref, GITHUB_SHA: commit, RUNNER_TEMP: workspace,
    DISTRIBUTION_PUBLISHER: publisher, DISTRIBUTION_VERIFY: verifier,
    R2_BUCKET_NAME: bucket, R2_ENDPOINT: endpoint } = env;
  const mode = env.DISTRIBUTION_MODE || "publish";
  const renewal = mode === "renew";
  let revision = Number(env.DISTRIBUTION_REVISION);
  let sourceSHA256 = env.DISTRIBUTION_SOURCE_SHA256;
  const supersede = env.DISTRIBUTION_SUPERSEDE_REVISION ? Number(env.DISTRIBUTION_SUPERSEDE_REVISION) : 0;
  if (repository !== "petauron/catalog" || ref !== "refs/heads/main" ||
      env.CATALOG_DISTRIBUTION_ENABLED !== "true" || env.CATALOG_AUTOPUBLISH_DISABLED !== "true" ||
      !workspace || !publisher || !verifier || !/^[a-f0-9]{40}$/.test(commit ?? "") ||
      !["publish", "renew"].includes(mode) ||
      (renewal ? Boolean(env.DISTRIBUTION_REVISION || sourceSHA256 || supersede)
        : !Number.isSafeInteger(revision) || revision <= 0 || !digest.test(sourceSHA256 ?? "")) ||
      !Number.isSafeInteger(supersede) || supersede < 0 || !/^[a-z0-9][a-z0-9.-]+$/.test(bucket ?? "") ||
      !/^https:\/\/[a-z0-9]+\.r2\.cloudflarestorage\.com$/.test(endpoint ?? "")) {
    throw new Error("Official distribution requires protected main, cutover approval and an exact revision and source");
  }
  const execute = (command, args) => run(command, args, { stdio: ["ignore", "pipe", "pipe"], maxBuffer: 45 * 1024 * 1024 });
  if (execute("git", ["rev-parse", "HEAD"]).toString().trim() !== commit) throw new Error("Reviewed source commit differs");
  const source = "catalog/distribution.json";
  if (!renewal && sha256(readFileSync(source)) !== sourceSHA256) throw new Error("Distribution source digest mismatch");
  const root = "catalog/trust/2.root.json";
  const gh = (...args) => execute("gh", args);
  const aws = (...args) => execute("aws", ["--cli-connect-timeout", "10", "--cli-read-timeout", "60", "s3api",
    ...args, "--bucket", bucket, "--endpoint-url", endpoint, "--no-cli-pager"]);
  const listReleases = () => JSON.parse(gh("api", "--paginate", "--slurp", `repos/${repository}/releases?per_page=100`)).flat();
  const releases = listReleases();
  const parseEntries = pattern => releases.flatMap(release => {
    const match = pattern.exec(release.tag_name);
    if (!match) return [];
    const number = Number(match[1]);
    if (!Number.isSafeInteger(number)) throw new Error("Invalid protected publication revision");
    return [{ ...release, revision: number }];
  }).sort((a, b) => b.revision - a.revision);
  const [legacy] = parseEntries(matchLegacyRevision);
  const history = parseEntries(matchRevision);
  const latest = history[0];
  const lastPublished = history.find(entry => !entry.draft);
  if (renewal) {
    if (!lastPublished) {
      console.log("No published distribution to renew.");
      return;
    }
    revision = latest.draft ? latest.revision : Math.max(latest.revision, legacy?.revision ?? 0) + 1;
    if (!Number.isSafeInteger(revision)) throw new Error("No portable revision remains for renewal");
  }
  if (legacy?.draft || revision <= (legacy?.revision ?? 0) || revision < (latest?.revision ?? 0)) {
    throw new Error("Revision does not move forward from the frozen catalog");
  }
  const resume = latest?.revision === revision ? latest : null;
  if (resume && (supersede || (!renewal && resume.target_commitish !== commit))) throw new Error("Retry requires the original commit");
  if (!resume && latest?.draft && supersede !== latest.revision || supersede && (!latest?.draft || supersede !== latest.revision)) {
    throw new Error("A pending distribution must be retried or explicitly superseded");
  }
  const work = mkdtempSync(path.join(workspace, "vastora-distribution-"));
  const tag = `distribution-r${revision}`;
  const loadLedger = release => {
    const directory = path.join(work, `ledger-${release.revision}`);
    mkdirSync(directory, { mode: 0o700, recursive: true });
    gh("release", "download", release.tag_name, "--repo", repository, "--dir", directory, "--pattern", assetName);
    const raw = readFileSync(path.join(directory, assetName));
    verifyLedgerAsset(release, raw, { expectedAsset: assetName });
    const record = JSON.parse(raw);
    if (record.revision !== release.revision || record.commit !== release.target_commitish || !digest.test(record.sourceSHA256)) {
      throw new Error("Release and distribution ledger identity differ");
    }
    return record;
  };
  try {
    const staged = path.join(work, "staged");
    const predecessors = (resume ? history.slice(1) : history);
    const acceptable = [];
    for (const entry of predecessors) {
      if (includesUploadedAsset(entry) || !entry.draft) acceptable.push(loadLedger(entry));
      if (!entry.draft) break;
    }
    const renewalSource = renewal ? acceptable.find(entry => entry.revision === lastPublished.revision) : undefined;
    if (renewal && !renewalSource) throw new Error("The previous published ledger cannot be renewed");
    if (renewal) sourceSHA256 = renewalSource.sourceSHA256;
    let record;
    if (resume) {
      record = loadLedger(resume);
      if (record.sourceSHA256 !== sourceSHA256) throw new Error("Retry source differs from the original publication");
      if (!renewal && record.kind === "renew") throw new Error("A pending renewal must be retried in renewal mode");
      if (renewal && (record.kind !== "renew" || record.renewedFrom !== renewalSource.revision)) {
        throw new Error("Renewal cannot supersede a pending package publication");
      }
      readLedgerFiles(record, staged);
    } else {
      const previous = renewalSource ?? acceptable[0];
      const priorDir = path.join(work, "prior");
      const args = renewal ? ["--distribution-renew", priorDir] : ["--distribution-source", source];
      args.push("--root", root, "--output", staged, "--revision", String(revision));
      if (previous) {
        const { files, expires } = readLedgerFiles(previous, renewal ? priorDir : undefined);
        if (renewal) {
          const previousLive = path.join(work, "renewal-live-timestamp");
          aws("get-object", "--key", pointer, previousLive);
          if (!readFileSync(previousLive).equals(files[pointer])) {
            throw new Error("Renewal requires the exact live published timestamp");
          }
          if (expires - Date.now() > renewalLeadMilliseconds) {
            console.log("Distribution timestamp has more than 12 hours remaining.");
            return;
          }
        }
        const previousState = path.join(work, "previous.json");
        writeFileSync(previousState, files["publication-state.json"], { mode: 0o600 });
        args.push("--previous", previousState);
      } else {
        args.push("--bootstrap");
      }
      for (const role of ["targets", "snapshot", "timestamp"]) {
        const locations = env[`CATALOG_${role.toUpperCase()}_KEY_FILE`];
        if (!locations) throw new Error("A publication signer is unavailable");
        args.push(`--${role}-keys`, locations);
      }
      execute(publisher, args);
      const files = {};
      for (const name of [...collectDistributionFiles(staged).map(entry => entry.key), "publication-state.json"]) {
        if (!approvedKey(name)) throw new Error("Unexpected staged distribution key");
        const location = path.join(staged, name);
        if (!lstatSync(location).isFile()) throw new Error("Invalid staged distribution file");
        files[name] = readFileSync(location).toString("base64");
      }
      record = { revision, commit, sourceSHA256, kind: mode, ...(renewal ? { renewedFrom: previous.revision } : {}), files };
      const { state, targetRevision } = readLedgerFiles(record);
      execute(verifier, ["--distribution", "--directory", staged, "--root", root, "--channel", "stable",
        "--revision", String(targetRevision), "--sha256", state.channelDigests.stable, "--require-vastora-installers"]);
      const asset = path.join(work, assetName);
      writeFileSync(asset, JSON.stringify(record), { mode: 0o600 });
      const notes = renewal ? `Renewal of published distribution r${previous.revision}, reviewed source SHA-256 ${sourceSHA256}`
        : `Reviewed source SHA-256 ${sourceSHA256}`;
      gh("release", "create", tag, asset, "--repo", repository, "--target", commit, "--draft", "--prerelease", "--latest=false",
        "--title", `Official distribution r${revision}`, "--notes", notes);
      const entry = listReleases().find(release => release.tag_name === tag);
      if (!entry?.draft || entry.target_commitish !== commit) throw new Error("Unexpected distribution release read-back");
      entry.revision = revision;
      const saved = loadLedger(entry);
      if (JSON.stringify(saved) !== JSON.stringify(record)) throw new Error("Durable distribution ledger read-back differs");
    }
    const { state, files, expires, targetRevision } = readLedgerFiles(record);
    if (expires <= Date.now()) throw new Error("Pending distribution expired; its exact revision must be superseded");
    if (renewal) {
      const published = readLedgerFiles(renewalSource).files;
      const targets = Object.keys(files).filter(name => name.startsWith("targets/"));
      if (targets.length !== Object.keys(published).filter(name => name.startsWith("targets/")).length ||
          targets.some(name => !published[name]?.equals(files[name]))) {
        throw new Error("Renewal must retain the exact published target bytes");
      }
    }
    const observed = path.join(work, "observed-timestamp");
    let eTag;
    let alreadyActive = false;
    try {
      const response = JSON.parse(aws("get-object", "--key", pointer, observed));
      const active = readFileSync(observed);
      alreadyActive = active.equals(files[pointer]);
      const priorPointers = renewal ? [renewalSource] : acceptable;
      if (!alreadyActive && !priorPointers.some(previous => active.equals(readLedgerFiles(previous).files[pointer]))) {
        throw new Error("Active distribution pointer differs from the protected ledger");
      }
      eTag = response.ETag;
      if (typeof eTag !== "string" || !/^"[A-Za-z0-9-]+"$/.test(eTag)) throw new Error("Distribution pointer ETag is missing");
    } catch (error) {
      if (predecessors.some(entry => !entry.draft) || !/\(NoSuchKey\)/.test(String(error.stderr ?? ""))) throw error;
    }
    if (!alreadyActive) {
      await upload({ directory: staged, root, verifier, revision: targetRevision, channels: state.channelDigests, bucket, endpoint,
        previousETag: eTag, bootstrap: !eTag, metadataOnly: renewal }, run);
    }
    await verifyPublicTimestamp(files[pointer]);
    for (const [channel, hash] of Object.entries(state.channelDigests)) {
      const args = ["--distribution", "--origin", origin, "--root", root, "--channel", channel,
        "--revision", String(targetRevision), "--sha256", hash];
      if (channel === "stable") args.push("--require-vastora-installers");
      execute(verifier, args);
    }
    gh("release", "edit", tag, "--repo", repository, "--draft=false", "--prerelease", "--latest=false");
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  try {
    await publishDistribution();
  } catch {
    console.error("Distribution publication was not confirmed. Preserve the ledger and retry the original run or review supersession.");
    process.exitCode = 1;
  }
}
