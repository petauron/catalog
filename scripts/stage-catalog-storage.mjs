#!/usr/bin/env node
// Copy the approved public repository byte-for-byte, without signing keys.
import { execFile, execFileSync } from "node:child_process";
import { existsSync, lstatSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { unpackPublication, validatePublication, verifyLedgerAsset } from "./publish-catalog.mjs";
import { catalogPublicFile, catalogStoragePrefix } from "./upload-catalog-r2.mjs";

const execFileAsync = promisify(execFile);
const COPY_CONCURRENCY = 12;

async function runBounded(items, concurrency, worker) {
  let next = 0;
  let failure;
  async function loop() {
    while (!failure) {
      const index = next++;
      if (index >= items.length) return;
      try {
        await worker(items[index], index);
      } catch (error) {
        failure = error;
        return;
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(concurrency, items.length) }, loop));
  if (failure) throw failure;
}

function collectValidatedFiles(directory) {
  if (!lstatSync(directory).isDirectory() || lstatSync(directory).isSymbolicLink()) {
    throw new Error("Invalid staging directory");
  }
  const files = [];
  for (const entry of readdirSync(directory)) {
    if (entry === "publication-state.json" || entry === "manifest-history.json" || entry === "deployment-history.json") continue;
    const local = path.join(directory, entry);
    if (entry === "targets") {
      if (!lstatSync(local).isDirectory() || lstatSync(local).isSymbolicLink()) {
        throw new Error("Invalid target directory");
      }
      for (const target of readdirSync(local)) files.push(`targets/${target}`);
    } else {
      files.push(entry);
    }
  }
  for (const name of files) {
    if (!catalogPublicFile(name)) throw new Error("Unexpected publication file");
    const stat = lstatSync(path.join(directory, name));
    if (!stat.isFile() || stat.isSymbolicLink() || stat.size <= 0 || stat.size > 5 * 1024 * 1024) {
      throw new Error("Invalid publication file");
    }
  }
  if (!files.includes("timestamp.json") || !files.some(name => name.startsWith("targets/")) ||
      !files.some(name => name.endsWith(".root.json")) || !files.some(name => name.endsWith(".snapshot.json")) ||
      !files.some(name => name.endsWith(".targets.json"))) {
    throw new Error("Incomplete publication");
  }
  return files;
}

export async function stageCatalogStorage(env = process.env, run = execFileSync) {
  const { GITHUB_REPOSITORY: repository, GITHUB_REF: ref, CATALOG_REVISION: expected,
    CATALOG_FROM_REVISION: fromRevision = "",
    CATALOG_VERIFY: verifier, RUNNER_TEMP: temp, R2_BUCKET_NAME: bucket, R2_ENDPOINT: endpoint } = env;
  if (repository !== "petauron/catalog" || ref !== "refs/heads/main" || !temp || !verifier ||
      !/^[1-9][0-9]*$/.test(expected ?? "") || !Number.isSafeInteger(Number(expected)) ||
      !/^[a-z0-9][a-z0-9.-]+$/.test(bucket ?? "") ||
      !/^https:\/\/[a-z0-9]+\.r2\.cloudflarestorage\.com$/.test(endpoint ?? "")) {
    throw new Error("Storage copy requires protected main and an exact reviewed revision");
  }
  if (fromRevision && (!/^[1-9][0-9]*$/.test(fromRevision) ||
      !Number.isSafeInteger(Number(fromRevision)) || Number(fromRevision) >= Number(expected))) {
    throw new Error("The reviewed destination revision must be lower than the source revision");
  }
  const work = mkdtempSync(path.join(temp, "catalog-storage-"));
  const verifyDir = path.join(work, "verify");
  mkdirSync(verifyDir);
  const source = catalogStoragePrefix("legacy");
  const target = catalogStoragePrefix("unified");
  const locator = "https://downloads.petauron.com";
  const execute = (command, args) => run(command, args, { stdio: ["ignore", "pipe", "pipe"], maxBuffer: 40 * 1024 * 1024 });
  const awsArgs = args => ["--cli-connect-timeout", "10", "--cli-read-timeout", "60",
    "s3api", ...args, "--bucket", bucket, "--endpoint-url", endpoint, "--no-cli-pager"];
  const aws = (...args) => execute("aws", awsArgs(args));
  const awsAsync = async (...args) => {
    if (run !== execFileSync) return run("aws", awsArgs(args), { stdio: ["ignore", "pipe", "pipe"], maxBuffer: 40 * 1024 * 1024 });
    const { stdout } = await execFileAsync("aws", awsArgs(args), { maxBuffer: 40 * 1024 * 1024 });
    return stdout;
  };
  try {
    const releases = JSON.parse(execute("gh", ["api", "--paginate", "--slurp", `repos/${repository}/releases?per_page=100`])).flat();
    const latest = releases.filter(release => /^catalog-r[1-9][0-9]*$/.test(release.tag_name))
      .sort((a, b) => Number(b.tag_name.slice(9)) - Number(a.tag_name.slice(9)))[0];
    if (!latest || latest.draft || latest.tag_name !== `catalog-r${expected}`) {
      throw new Error("The reviewed revision is no longer the active released ledger head");
    }
    const readLedger = (release, revision) => {
      const bytes = execute("gh", ["release", "download", release.tag_name, "--pattern", "catalog-publication.json", "--output", "-", "--repo", repository]);
      verifyLedgerAsset(release, bytes);
      const bundle = JSON.parse(bytes);
      const accepted = validatePublication(bundle);
      if (bundle.revision !== Number(revision) || bundle.commit !== release.target_commitish) throw new Error("Ledger identity differs");
      return { bundle, accepted };
    };
    const { bundle, accepted } = readLedger(latest, expected);
    const directory = path.join(work, "stage");
    unpackPublication(bundle, directory);
    const verifyArgs = ["--root", "catalog/trust/1.root.json", "--revision", expected, "--sha256", accepted.sha256];
    const timestamp = readFileSync(path.join(directory, "timestamp.json"));
    const sourceTimestamp = () => {
      const file = path.join(work, "source-timestamp.json");
      const result = JSON.parse(aws("get-object", "--key", `${source}/timestamp.json`, file));
      if (!result.ETag || !readFileSync(file).equals(timestamp)) throw new Error("Legacy timestamp differs from the approved ledger");
      return result.ETag;
    };
    const sourceETag = sourceTimestamp();
    execute(verifier, ["--origin", `${locator}/${source}/`, ...verifyArgs]);
    execute(verifier, ["--directory", directory, ...verifyArgs]);
    const destination = path.join(work, "destination-timestamp.json");
    let destinationETag = "";
    try {
      const result = JSON.parse(aws("get-object", "--key", `${target}/timestamp.json`, destination));
      if (!/^"[a-zA-Z0-9-]+"$/.test(result.ETag ?? "")) throw new Error("Unified timestamp is missing a valid ETag");
      destinationETag = result.ETag;
    } catch (error) {
      if (!/\(NoSuchKey\)/.test(String(error.stderr ?? ""))) throw error;
    }
    if (destinationETag) {
      const destinationTimestamp = readFileSync(destination);
      if (destinationTimestamp.equals(timestamp)) {
        execute(verifier, ["--origin", `${locator}/${target}/`, ...verifyArgs]);
        return;
      }
      if (!fromRevision) throw new Error("Unified timestamp already refers to another revision");
      const previous = releases.find(release => release.tag_name === `catalog-r${fromRevision}` && !release.draft);
      if (!previous) throw new Error("The reviewed destination ledger is not published");
      const baseline = readLedger(previous, fromRevision);
      if (!destinationTimestamp.equals(Buffer.from(baseline.bundle.files["timestamp.json"], "base64"))) {
        throw new Error("Unified timestamp differs from the reviewed destination ledger");
      }
      execute(verifier, ["--origin", `${locator}/${target}/`, "--root", "catalog/trust/1.root.json",
        "--revision", fromRevision, "--sha256", baseline.accepted.sha256]);
    } else if (fromRevision) {
      throw new Error("The reviewed destination timestamp does not exist");
    }
    const inventory = JSON.parse(aws("list-objects-v2", "--prefix", `${source}/`));
    if (inventory.IsTruncated) throw new Error("Legacy catalog inventory was truncated");
    const publicObjects = (inventory.Contents ?? []).filter(object => object.Key.startsWith(`${source}/`) &&
      catalogPublicFile(object.Key.slice(source.length + 1)) && object.Key !== `${source}/timestamp.json`);
    if (publicObjects.length > 10000) throw new Error("Unexpected public metadata inventory size");
    const downloads = [];
    for (const object of publicObjects) {
      const name = object.Key.slice(source.length + 1);
      const file = path.join(directory, name);
      if (existsSync(file)) continue; // The active revision comes from its verified ledger.
      if (!Number.isSafeInteger(object.Size) || object.Size < 1 || object.Size > 5 * 1024 * 1024 || !object.ETag) {
        throw new Error("Invalid legacy metadata object");
      }
      downloads.push({ key: object.Key, etag: object.ETag, file });
    }
    await runBounded(downloads, COPY_CONCURRENCY, async ({ key, etag, file }) => {
      await awsAsync("get-object", "--key", key, "--if-match", etag, file);
    });
    const files = collectValidatedFiles(directory);
    const immutableFiles = files.filter(name => name !== "timestamp.json").sort();
    await runBounded(immutableFiles, COPY_CONCURRENCY, async (name, index) => {
      const local = path.join(directory, name);
      const expectedBytes = readFileSync(local);
      const key = `${target}/${name}`;
      const contentType = name.endsWith(".js") ? "text/javascript" : name.endsWith(".css") ? "text/css" : "application/json";
      const readback = path.join(verifyDir, `obj-${index}`);
      let existed = false;
      try {
        try {
          await awsAsync("put-object", "--key", key, "--body", local, "--if-none-match", "*",
            "--content-type", contentType, "--cache-control", "public,max-age=31536000,immutable");
        } catch {
          existed = true;
        }
        await awsAsync("get-object", "--key", key, readback);
        if (!readFileSync(readback).equals(expectedBytes)) {
          throw new Error(existed ? "Immutable catalog object conflicts with published bytes" : "Uploaded catalog bytes did not verify");
        }
      } finally {
        rmSync(readback, { force: true });
      }
    });
    if (sourceTimestamp() !== sourceETag) throw new Error("Legacy timestamp changed during staging");
    const timestampKey = `${target}/timestamp.json`;
    aws("put-object", "--key", timestampKey, "--body", path.join(directory, "timestamp.json"),
      ...(destinationETag ? ["--if-match", destinationETag] : ["--if-none-match", "*"]),
      "--content-type", "application/json", "--cache-control", "no-cache,max-age=0,must-revalidate");
    const active = path.join(verifyDir, "active-timestamp.json");
    aws("get-object", "--key", timestampKey, active);
    if (!readFileSync(active).equals(timestamp)) throw new Error("Catalog activation was not confirmed");
    execute(verifier, ["--origin", `${locator}/${target}/`, ...verifyArgs]);
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  try { await stageCatalogStorage(); }
  catch { console.error("Catalog storage copy did not verify. Check the reviewed source and destination revisions before changing either origin."); process.exitCode = 1; }
}
