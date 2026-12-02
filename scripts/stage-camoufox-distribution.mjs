#!/usr/bin/env node
// Stage a published Camoufox release or the exact Runtime used by an OMIM build.
import { createHash } from "node:crypto";
import { lstatSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync, createWriteStream } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { Readable, Transform } from "node:stream";
import { pipeline } from "node:stream/promises";
import { uploadDistributionBlob, verifyPublicDistributionBlob } from "./upload-distribution-r2.mjs";

const origin = "https://downloads.petauron.com";
const product = "camoufox-runtime";
const sha256Pattern = /^[a-f0-9]{64}$/;
const versionPattern = /^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)-alpha\.(0|[1-9][0-9]*)$/;
const platformNames = { "macos-x64": ["darwin", "macOS"], "windows-x64": ["windows", "Windows"] };
const archiveLimit = 256 * 1024 * 1024;
const archiveTimeoutMs = 8 * 60 * 1000;

async function getBytes(url, output, limit, timeoutMs = archiveTimeoutMs) {
  const response = await fetch(url, { redirect: "error", signal: AbortSignal.timeout(timeoutMs) });
  if (response.status !== 200 || !response.body || Number(response.headers.get("content-length") ?? 0) > limit) {
    await response.body?.cancel();
    throw new Error("Published Runtime object is unavailable or oversized");
  }
  const digest = createHash("sha256");
  let size = 0;
  await pipeline(Readable.fromWeb(response.body), new Transform({
    transform(chunk, _, callback) {
      size += chunk.length;
      if (size > limit) {
        callback(new Error("Published Runtime object exceeded its limit"));
        return;
      }
      digest.update(chunk);
      callback(null, chunk);
    },
  }), createWriteStream(output, { flags: "wx", mode: 0o600 }));
  return { size, sha256: digest.digest("hex") };
}

async function prepare(directory, version, digest) {
  const manifest = path.join(directory, "source.json");
  const source = await getBytes(origin + "/" + product + "/latest/manifest.json", manifest, 65536, 30000);
  if (source.sha256 !== digest) throw new Error("Published Runtime manifest differs from approval");
  const input = JSON.parse(readFileSync(manifest, "utf8"));
  const tag = "v" + version;
  if (input.schemaVersion !== 1 || input.runtimeId !== "com.petauron.camoufox-runtime" ||
      input.channel !== "alpha" || input.version !== version || input.tag !== tag ||
      Object.keys(input.artifacts ?? {}).sort().join(",") !== "macos-x64,windows-x64") {
    throw new Error("Published Runtime identity or platforms changed");
  }
  const release = { component: product, version: tag };
  const platforms = [];
  for (const [sourceKey, [os, platformName]] of Object.entries(platformNames)) {
    const item = input.artifacts[sourceKey];
    const name = "Petauron-CamoufoxRuntime-" + platformName + "-x64-" + tag + ".zip";
    const expected = origin + "/" + product + "/releases/" + tag + "/" + name;
    if (item?.fileName !== name || item?.url !== expected || !sha256Pattern.test(item?.sha256 ?? "") ||
        !Number.isSafeInteger(item.size) || item.size <= 0 || item.size > archiveLimit) {
      throw new Error("Published Runtime file identity changed");
    }
    const actual = await getBytes(expected, path.join(directory, name), item.size);
    if (actual.size !== item.size || actual.sha256 !== item.sha256) {
      throw new Error("Published Runtime file differs from the approved manifest");
    }
    platforms.push({ os, architecture: "amd64", blobs: [{ name, role: "install", ...actual }] });
  }
  return {
    channels: [{ name: "alpha", releases: [{ release }] }],
    releases: [{ release, kind: "desktop", platforms }],
  };
}

async function stageArchive(directory, blob, env) {
  const file = path.join(directory, blob.name);
  const stat = lstatSync(file);
  if (!stat.isFile() || stat.size !== blob.size) throw new Error("Staged Runtime archive size differs");
  const result = uploadDistributionBlob({ file, sha256: blob.sha256,
    bucket: env.R2_BUCKET_NAME, endpoint: env.R2_ENDPOINT });
  if (result.size !== blob.size) throw new Error("Staged Runtime archive size differs");
  await verifyPublicDistributionBlob({ ...result, timeoutMs: archiveTimeoutMs });
}

async function stageWindowsBuild(mode, directory, version, blob, env) {
  if (mode === "upload") {
    await stageArchive(directory, blob, env);
  } else {
    const url = origin + "/" + product + "/releases/v" + version + "/" + blob.name;
    const actual = await getBytes(url, path.join(directory, blob.name), blob.size);
    if (actual.size !== blob.size || actual.sha256 !== blob.sha256) {
      throw new Error("Published Windows Runtime archive differs from the OMIM build lock");
    }
  }
  if (mode !== "prepare") {
    process.stdout.write(JSON.stringify({
      version, blob, buildInputs: { releases: [], blobSHA256: [blob.sha256] },
    }, null, 2) + "\n");
  }
}

const env = process.env;
let temporary;
try {
  const [mode, ...extra] = process.argv.slice(2);
  const version = env.REVIEWED_RUNTIME_VERSION;
  const digest = env.REVIEWED_RUNTIME_MANIFEST_SHA256;
  const windowsDigest = env.REVIEWED_WINDOWS_BUILD_SHA256;
  const windowsSizeText = env.REVIEWED_WINDOWS_BUILD_SIZE;
  const windowsBuild = Boolean(windowsDigest || windowsSizeText);
  const windowsSize = Number(windowsSizeText);
  const validWindowsBuild = !digest && sha256Pattern.test(windowsDigest ?? "") &&
    /^[1-9][0-9]*$/.test(windowsSizeText ?? "") && Number.isSafeInteger(windowsSize) && windowsSize <= archiveLimit;
  if (extra.length || !["preview", "prepare", "upload"].includes(mode) ||
      !versionPattern.test(version ?? "") || (windowsBuild ? !validWindowsBuild : !sha256Pattern.test(digest ?? ""))) {
    throw new Error("A reviewed Runtime version and either a manifest digest or an exact Windows build archive are required");
  }
  if (mode !== "preview" && (env.CATALOG_PRODUCTION_ENABLED !== "true" || env.GITHUB_REPOSITORY !== "petauron/catalog" ||
      env.GITHUB_REF !== "refs/heads/main" || !env.RUNNER_TEMP)) {
    throw new Error("Runtime staging requires the protected Catalog workflow");
  }
  const directory = mode === "preview" ? (temporary = mkdtempSync(path.join(tmpdir(), "camoufox-public-preview-")))
    : path.join(env.RUNNER_TEMP, "camoufox-signed-distribution");
  const record = path.join(directory, "release-input.json");
  if (mode === "prepare") mkdirSync(directory, { mode: 0o700 });
  if (windowsBuild) {
    const name = "Petauron-CamoufoxRuntime-Windows-x64-v" + version + ".zip";
    await stageWindowsBuild(mode, directory, version, { name, sha256: windowsDigest, size: windowsSize }, env);
  } else if (mode === "preview") {
    process.stdout.write(JSON.stringify(await prepare(directory, version, digest), null, 2) + "\n");
  } else if (mode === "prepare") {
    const source = await prepare(directory, version, digest);
    writeFileSync(record, JSON.stringify(source), { mode: 0o600, flag: "wx" });
  } else {
    const source = JSON.parse(readFileSync(record, "utf8"));
    const release = source.releases?.[0];
    if (source.releases?.length !== 1 || release?.release?.component !== product || release.release.version !== "v" + version) {
      throw new Error("Staged Runtime release identity differs");
    }
    for (const platform of release.platforms) {
      for (const blob of platform.blobs) {
        if (!/^Petauron-CamoufoxRuntime-(?:macOS|Windows)-x64-v[0-9.-]+alpha\.[0-9]+\.zip$/.test(blob.name)) {
          throw new Error("Staged Runtime archive has an invalid name");
        }
        await stageArchive(directory, blob, env);
      }
    }
    process.stdout.write(JSON.stringify(source, null, 2) + "\n");
  }
} catch {
  console.error("Published Camoufox Runtime preparation or staging did not complete.");
  process.exitCode = 1;
} finally {
  if (temporary) rmSync(temporary, { recursive: true, force: true });
}
