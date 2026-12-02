#!/usr/bin/env node
// Stages public objects under their verified keys and activates one TUF pointer.
// The protected workflow supplies the approved channel digests and previous ETag.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { closeSync, lstatSync, mkdtempSync, openSync, readFileSync, readSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const timestamp = "metadata/timestamp.json";
const hashPattern = /^[a-f0-9]{64}$/;
const channelPattern = /^[a-z0-9][a-z0-9-]{0,62}$/;
export const distributionPublicMetadata = /^(?:metadata\/(?:timestamp|[1-9][0-9]*\.(?:root|targets|snapshot))\.json|targets\/channels\/[a-f0-9]{64}\.[a-z0-9][a-z0-9-]{0,62}\.json|targets\/(?:releases|updates)\/[a-z0-9][a-z0-9-]{0,62}\/[a-f0-9]{64}\.v[A-Za-z0-9._+-]+\.json)$/;

export function collectDistributionFiles(directory, prefix = "") {
  const files = [];
  for (const entry of readdirSync(path.join(directory, prefix))) {
    const key = prefix + entry;
    const stat = lstatSync(path.join(directory, key));
    if (stat.isDirectory()) {
      if (!/^(?:metadata|targets(?:\/(?:releases|updates)(?:\/[a-z0-9-]+)?|\/channels)?|blobs(?:\/sha256)?)$/.test(key)) {
        throw new Error("Unexpected distribution directory");
      }
      files.push(...collectDistributionFiles(directory, key + "/"));
    } else {
      if (!stat.isFile() || stat.size <= 0) throw new Error("Invalid distribution file");
      if (key !== "publication-state.json") files.push({ key, size: stat.size });
    }
  }
  return files;
}

function fileDigest(filename, size) {
  const fd = openSync(filename, "r");
  const hash = createHash("sha256");
  const buffer = Buffer.allocUnsafe(1024 * 1024);
  let read = 0;
  try {
    while (read <= size) {
      const count = readSync(fd, buffer, 0, Math.min(buffer.length, size + 1 - read), null);
      if (count === 0) break;
      read += count;
      hash.update(buffer.subarray(0, count));
    }
  } finally {
    closeSync(fd);
  }
  if (read !== size) throw new Error("Distribution object size changed");
  return hash.digest("hex");
}

function storageClient(bucket, endpoint, run) {
  if (!/^[a-z0-9][a-z0-9.-]+$/.test(bucket ?? "") || !/^https:\/\/[a-z0-9]+\.r2\.cloudflarestorage\.com$/.test(endpoint ?? "")) {
    throw new Error("Invalid distribution storage destination");
  }
  return (...args) => run("aws", ["--cli-connect-timeout", "10", "--cli-read-timeout", "60", "s3api",
    ...args, "--bucket", bucket, "--endpoint-url", endpoint, "--no-cli-pager"],
  { stdio: ["ignore", "pipe", "pipe"], maxBuffer: 10 * 1024 * 1024 });
}

function compareObject(entry, aws, readBack) {
  aws("get-object", "--key", entry.key, readBack);
  if (fileDigest(readBack, entry.size) !== entry.digest) throw new Error("Distribution read-back digest mismatch");
}

function verifyCenterInstaller(file, pins) {
  const lines = new TextDecoder("utf-8", { fatal: true }).decode(readFileSync(file)).split("\n");
  const expected = [
    'default_release_url="https://downloads.petauron.com/blobs/sha256/' + pins.bundleSha256 + '"',
    'default_release_sha256="' + pins.bundleSha256 + '"',
    'default_expected_image="' + pins.image + '"',
  ];
  if (lines[0] !== "#!/bin/sh" || expected.some(line => lines.filter(value => value === line).length !== 1)) {
    throw new Error("Center installer does not pin its signed archive and image");
  }
}

function writeImmutable(entry, aws, readBack) {
  try {
    aws("put-object", "--key", entry.key, "--body", entry.local, "--if-none-match", "*",
      "--content-type", entry.blob ? "application/octet-stream" : "application/json",
      "--cache-control", "public,max-age=31536000,immutable");
  } catch {
    // A subsequent exact read-back is required even if the key already exists.
  }
  compareObject(entry, aws, readBack);
}

// Product jobs call this after their own release artifact verification. The
// receipt records exact public bytes without changing any channel or metadata.
export function uploadDistributionBlob({ file, sha256, bucket, endpoint }, run = execFileSync) {
  if (!file || !hashPattern.test(sha256 ?? "")) throw new Error("A verified distribution file and digest are required");
  const fileInfo = lstatSync(file);
  if (!fileInfo.isFile() || !Number.isSafeInteger(fileInfo.size) || fileInfo.size <= 0 || fileDigest(file, fileInfo.size) !== sha256) {
    throw new Error("Distribution artifact differs from its verified digest");
  }
  const aws = storageClient(bucket, endpoint, run);
  const key = "blobs/sha256/" + sha256;
  const work = mkdtempSync(path.join(tmpdir(), "vastora-distribution-blob-"));
  try {
    writeImmutable({ key, size: fileInfo.size, digest: sha256, local: file, blob: true }, aws, path.join(work, "read-back"));
    return { key, sha256, size: fileInfo.size };
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

export async function verifyPublicDistributionBlob({ key, sha256, size, timeoutMs = 120000 }, fetcher = fetch) {
  if (!hashPattern.test(sha256 ?? "") || key !== "blobs/sha256/" + sha256 ||
      !Number.isSafeInteger(size) || size <= 0 ||
      !Number.isSafeInteger(timeoutMs) || timeoutMs <= 0 || timeoutMs > 8 * 60 * 1000) {
    throw new Error("Invalid public-blob receipt");
  }
  const response = await fetcher("https://downloads.petauron.com/" + key,
    { redirect: "error", signal: AbortSignal.timeout(timeoutMs) });
  if (response.status !== 200 || !response.body || Number(response.headers.get("content-length") ?? 0) > size) {
    await response.body?.cancel();
    throw new Error("Public blob is unavailable or oversized");
  }
  const digest = createHash("sha256");
  let length = 0;
  for await (const chunk of response.body) {
    length += chunk.length;
    if (length > size) throw new Error("Public blob size differs");
    digest.update(chunk);
  }
  if (length !== size || digest.digest("hex") !== sha256) throw new Error("Public blob digest differs");
}

export async function uploadDistribution(options, run = execFileSync) {
  const { directory, root, verifier, revision, channels, bucket, endpoint, previousETag, bootstrap = false,
    metadataOnly = false } = options;
  if (!directory || !root || !verifier || !Number.isSafeInteger(revision) || revision <= 0) {
    throw new Error("Invalid distribution publication input");
  }
  if (bootstrap === Boolean(previousETag) || (previousETag && !/^"[A-Za-z0-9-]+"$/.test(previousETag))) {
    throw new Error("Distribution activation requires bootstrap or an exact previous ETag");
  }
  if (!lstatSync(directory).isDirectory()) throw new Error("Invalid distribution staging directory");
  const approved = Object.entries(channels ?? {});
  if (!approved.some(([name]) => name === "stable") ||
      approved.some(([name, sha]) => !channelPattern.test(name) || !hashPattern.test(sha))) {
    throw new Error("Expected channel digests, including stable, are required");
  }
  const files = collectDistributionFiles(directory);
  const approvedChannels = new Set(approved.map(([channel, sha]) => `targets/channels/${sha}.${channel}.json`));
  const stagedChannels = files.filter(file => file.key.startsWith("targets/channels/"));
  if (stagedChannels.length !== approved.length || stagedChannels.some(file => !approvedChannels.has(file.key))) {
    throw new Error("Staged channels differ from the approved channel set");
  }
  const execute = (program, args) => run(program, args, { stdio: ["ignore", "pipe", "pipe"], maxBuffer: 10 * 1024 * 1024 });
  const expectedBlobs = new Map();
  let centerInstaller;
  for (const [channel, digest] of approved) {
    const args = ["--distribution", "--directory", directory,
      "--root", root, "--channel", channel, "--revision", String(revision), "--sha256", digest];
    if (channel === "stable") args.push("--require-vastora-installers");
    const result = JSON.parse(execute(verifier, args));
    if (result.channel !== channel || result.sha256 !== digest || result.revision !== revision || !Array.isArray(result.blobs)) {
      throw new Error("Distribution verification result does not match approval");
    }
    if (channel === "stable") centerInstaller = result.centerInstaller;
    for (const blob of result.blobs) {
      if (!hashPattern.test(blob.sha256) || !Number.isSafeInteger(blob.size) || blob.size <= 0) {
        throw new Error("Invalid verified distribution blob");
      }
      const key = "blobs/sha256/" + blob.sha256;
      if (expectedBlobs.has(key) && expectedBlobs.get(key) !== blob.size) throw new Error("Conflicting blob sizes");
      expectedBlobs.set(key, blob.size);
    }
  }
  if (!hashPattern.test(centerInstaller?.installerSha256 ?? "") || !hashPattern.test(centerInstaller?.bundleSha256 ?? "") ||
      !/^ghcr\.io\/petauron\/vastora-center@sha256:[a-f0-9]{64}$/.test(centerInstaller?.image ?? "")) {
    throw new Error("Missing verified Center installer coordinates");
  }
  const installerKey = "blobs/sha256/" + centerInstaller.installerSha256;
  if (!expectedBlobs.has(installerKey) || expectedBlobs.get(installerKey) > 1048576 ||
      !expectedBlobs.has("blobs/sha256/" + centerInstaller.bundleSha256)) {
    throw new Error("Missing verified Center installer or archive");
  }
  const immutable = [];
  let pointer;
  for (const file of files) {
    const blob = expectedBlobs.has(file.key);
    if (blob ? expectedBlobs.get(file.key) !== file.size : !distributionPublicMetadata.test(file.key)) {
      throw new Error("Unexpected staged object or blob size");
    }
    const local = path.join(directory, file.key);
    const digest = fileDigest(local, file.size);
    if (blob && digest !== path.basename(file.key)) throw new Error("Staged blob digest differs from its key");
    const entry = { ...file, local, digest, blob };
    if (blob) expectedBlobs.delete(file.key);
    if (file.key === timestamp) pointer = entry;
    else immutable.push(entry);
  }
  if (!pointer) throw new Error("Distribution staging has no timestamp");
  immutable.sort((a, b) => Number(b.blob) - Number(a.blob) || a.key.localeCompare(b.key));
  const aws = storageClient(bucket, endpoint, run);
  const work = mkdtempSync(path.join(tmpdir(), "vastora-distribution-upload-"));
  const readBack = path.join(work, "read-back");
  try {
    // Product releases can upload their own immutable artifacts first. Every
    // referenced object still receives an authenticated, byte-exact read-back.
    if (!metadataOnly) {
      for (const [key, size] of expectedBlobs) {
        compareObject({ key, size, digest: path.basename(key) }, aws, readBack);
        if (key === installerKey) verifyCenterInstaller(readBack, centerInstaller);
        await verifyPublicDistributionBlob({ key, size, sha256: path.basename(key) });
      }
    }
    for (const entry of immutable) {
      writeImmutable(entry, aws, readBack);
      if (entry.key === installerKey) verifyCenterInstaller(readBack, centerInstaller);
      if (entry.blob) await verifyPublicDistributionBlob({ key: entry.key, size: entry.size, sha256: entry.digest });
    }
    aws("put-object", "--key", timestamp, "--body", pointer.local,
      bootstrap ? "--if-none-match" : "--if-match", bootstrap ? "*" : previousETag,
      "--content-type", "application/json", "--cache-control", "no-cache,max-age=0,must-revalidate");
    compareObject(pointer, aws, readBack);
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  try {
    const options = {};
    const args = process.argv.slice(2);
    while (args.length) {
      const key = args.shift();
      if (key === "--bootstrap") options.bootstrap = true;
      else if (key === "--previous-etag") options.previousETag = args.shift();
      else if (key === "--revision") options.revision = Number(args.shift());
      else if (key === "--channels") options.channels = JSON.parse(args.shift());
      else if (["--directory", "--root", "--verifier", "--bucket", "--endpoint", "--blob", "--sha256"].includes(key)) {
        options[key === "--blob" ? "file" : key.slice(2)] = args.shift();
      }
      else throw new Error("Invalid argument");
    }
    if (options.file) {
      if (options.directory || options.root || options.verifier || options.revision || options.channels || options.previousETag || options.bootstrap) {
        throw new Error("Blob publication and distribution activation are distinct operations");
      }
      process.stdout.write(JSON.stringify(uploadDistributionBlob(options)) + "\n");
    } else {
      await uploadDistribution(options);
    }
  } catch {
    console.error("Distribution upload did not complete or could not be confirmed.");
    process.exitCode = 1;
  }
}
