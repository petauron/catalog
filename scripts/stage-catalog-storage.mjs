#!/usr/bin/env node
// Copy the approved public repository byte-for-byte, without signing keys.
import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { unpackPublication, validatePublication, verifyLedgerAsset } from "./publish-catalog.mjs";
import { catalogPublicFile, catalogStoragePrefix, uploadCatalog } from "./upload-catalog-r2.mjs";

export function stageCatalogStorage(env = process.env, run = execFileSync) {
  const { GITHUB_REPOSITORY: repository, GITHUB_REF: ref, CATALOG_REVISION: expected,
    CATALOG_VERIFY: verifier, RUNNER_TEMP: temp, R2_BUCKET_NAME: bucket, R2_ENDPOINT: endpoint } = env;
  if (repository !== "petauron/catalog" || ref !== "refs/heads/main" || !temp || !verifier ||
      !/^[1-9][0-9]*$/.test(expected ?? "") || !Number.isSafeInteger(Number(expected)) ||
      !/^[a-z0-9][a-z0-9.-]+$/.test(bucket ?? "") ||
      !/^https:\/\/[a-z0-9]+\.r2\.cloudflarestorage\.com$/.test(endpoint ?? "")) {
    throw new Error("Storage copy requires protected main and an exact reviewed revision");
  }
  const work = mkdtempSync(path.join(temp, "catalog-storage-"));
  const source = catalogStoragePrefix("legacy");
  const target = catalogStoragePrefix("unified");
  const locator = "https://downloads.petauron.com";
  const execute = (command, args) => run(command, args, { stdio: ["ignore", "pipe", "pipe"], maxBuffer: 40 * 1024 * 1024 });
  const aws = (...args) => execute("aws", ["--cli-connect-timeout", "10", "--cli-read-timeout", "60",
    "s3api", ...args, "--bucket", bucket, "--endpoint-url", endpoint, "--no-cli-pager"]);
  const tag = `catalog-r${expected}`;
  try {
    const releases = JSON.parse(execute("gh", ["api", "--paginate", "--slurp", `repos/${repository}/releases?per_page=100`])).flat();
    const latest = releases.filter(release => /^catalog-r[1-9][0-9]*$/.test(release.tag_name))
      .sort((a, b) => Number(b.tag_name.slice(9)) - Number(a.tag_name.slice(9)))[0];
    if (!latest || latest.draft || latest.tag_name !== tag) throw new Error("The reviewed revision is no longer the active released ledger head");
    const bytes = execute("gh", ["release", "download", tag, "--pattern", "catalog-publication.json", "--output", "-", "--repo", repository]);
    verifyLedgerAsset(latest, bytes);
    const bundle = JSON.parse(bytes);
    const accepted = validatePublication(bundle);
    if (bundle.revision !== Number(expected) || bundle.commit !== latest.target_commitish) throw new Error("Ledger identity differs");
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
    try { aws("get-object", "--key", `${target}/timestamp.json`, destination); }
    catch (error) { if (!/\(NoSuchKey\)/.test(String(error.stderr ?? ""))) throw error; }
    if (existsSync(destination)) {
      if (!readFileSync(destination).equals(timestamp)) throw new Error("Unified timestamp already refers to another revision");
      execute(verifier, ["--origin", `${locator}/${target}/`, ...verifyArgs]);
      return;
    }
    const inventory = JSON.parse(aws("list-objects-v2", "--prefix", `${source}/`));
    const publicObjects = (inventory.Contents ?? []).filter(object => object.Key.startsWith(`${source}/`) &&
      catalogPublicFile(object.Key.slice(source.length + 1)) && object.Key !== `${source}/timestamp.json`);
    if (publicObjects.length > 10000) throw new Error("Unexpected public metadata inventory size");
    for (const object of publicObjects) {
      const name = object.Key.slice(source.length + 1);
      const file = path.join(directory, name);
      if (existsSync(file)) continue; // The active revision comes from its verified ledger.
      if (!Number.isSafeInteger(object.Size) || object.Size < 1 || object.Size > 5 * 1024 * 1024 || !object.ETag) {
        throw new Error("Invalid legacy metadata object");
      }
      aws("get-object", "--key", object.Key, "--if-match", object.ETag, file);
    }
    uploadCatalog({ directory, bucket, endpoint, layout: "unified", bootstrap: true,
      beforeActivate: () => {
        if (sourceTimestamp() !== sourceETag) throw new Error("Legacy timestamp changed during staging");
      },
    }, run);
    execute(verifier, ["--origin", `${locator}/${target}/`, ...verifyArgs]);
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  try { stageCatalogStorage(); }
  catch { console.error("Catalog storage copy did not verify. Check the revision and leave both publishers in their current layout."); process.exitCode = 1; }
}
