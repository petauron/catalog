#!/usr/bin/env node
// Run only from the protected catalog publication job. GitHub release assets
// are the durable ledger, independent of R2/CDN. No private keys enter assets.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { copyFileSync, lstatSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { catalogStoragePrefix, uploadCatalog } from "./upload-catalog-r2.mjs";
import semver from "semver";

const assetName = "catalog-publication.json";
const hash = bytes => createHash("sha256").update(bytes).digest("hex");
const uiTargetName = name => /^ui-(?:meridian|glivela)-[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?\.(?:js|css)$/.test(name);
const fileName = name => /^(?:[1-9][0-9]*\.(?:root|targets|snapshot)\.json|targets\/[a-f0-9]{64}\.stable\.json|timestamp\.json|publication-state\.json|manifest-history\.json|deployment-history\.json)$/.test(name) || /^targets\/[a-f0-9]{64}\./.test(name) && uiTargetName(name.slice(73));

export function hasDurableLedger(release, expectedAsset = assetName) {
  // GitHub creates a release before uploading its assets. A failed upload can
  // reserve a revision without saving any signed bytes. Only the authenticated
  // asset inventory may prove this; a network/download error is not absence.
  if (!Array.isArray(release.assets)) throw new Error("Cannot verify pending ledger asset inventory");
  const assets = release.assets.filter(asset => asset.name === expectedAsset);
  if (assets.length > 1) throw new Error("Ambiguous publication ledger assets");
  if (assets[0]?.state === "uploaded" && Number.isSafeInteger(assets[0].size) && assets[0].size > 0 && assets[0].size <= 40 * 1024 * 1024) return true;
  if (!release.draft || (assets[0] && assets[0].state !== "starter")) throw new Error("Published ledger asset is missing or invalid");
  return false;
}

// A downloaded asset is not a ledger until it matches the authenticated release
// inventory. Repeat this check in the signing stage, not only during planning.
export function verifyLedgerAsset(release, raw, { legacy = false, expectedAsset = assetName } = {}) {
  if (!hasDurableLedger(release, expectedAsset)) throw new Error("Publication ledger is incomplete");
  const asset = release.assets.find(item => item.name === expectedAsset);
  if (raw.length !== asset.size || (!legacy && !/^sha256:[a-f0-9]{64}$/.test(asset.digest ?? "")) || (asset.digest && asset.digest !== `sha256:${hash(raw)}`)) throw new Error("Publication ledger asset digest mismatch");
}

export function selectPublication(releases, revision, commit, bootstrap, supersede = false) {
  if (!Number.isSafeInteger(revision) || revision < 1 || !/^[a-f0-9]{40}$/.test(commit)) throw new Error("Invalid publication revision or reviewed commit");
  const entries = releases.filter(release => /^catalog-r[1-9][0-9]*$/.test(release.tag_name)).map(release => ({ ...release, revision: Number(release.tag_name.slice(9)) })).sort((a, b) => b.revision - a.revision);
  if (entries.some(entry => !Number.isSafeInteger(entry.revision))) throw new Error("Invalid ledger revision");
  const latest = entries[0];
  if (latest && revision < latest.revision) throw new Error("Refusing a lower publication revision");
  if (latest?.revision === revision) {
    if (supersede) throw new Error("Supersession requires a new, higher revision");
    if (latest.target_commitish !== commit) throw new Error("Retry must use the original reviewed commit");
    return { resume: latest, previous: entries[1], predecessors: entries.slice(1) };
  }
  if (latest?.draft && !supersede) throw new Error("Resume the pending publication or explicitly supersede it with a higher revision");
  if (supersede && !latest?.draft) throw new Error("Supersession requires a pending publication");
  if (bootstrap !== !latest) throw new Error("Bootstrap is permitted only for the first ledger entry");
  // A timed-out run may have activated before its acknowledgement was lost.
  // Keep every reserved revision and its history; never re-sign expired bytes
  // at the same revision or delete a draft to reset the publication counter.
  return { previous: latest, superseded: supersede ? entries : undefined };
}

export function packagePublication(directory, { revision, commit, runURL, catalogSHA256, supersedesRevision, inputCatalog, request, recipesSHA256 }) {
  if (!lstatSync(directory).isDirectory() || lstatSync(directory).isSymbolicLink()) throw new Error("Invalid staged publication directory");
  const targets = path.join(directory, "targets");
  if (!lstatSync(targets).isDirectory() || lstatSync(targets).isSymbolicLink()) throw new Error("Invalid staged targets directory");
  const files = {};
  const names = readdirSync(directory).flatMap(name => name === "targets" ? readdirSync(path.join(directory, name)).map(child => `targets/${child}`) : [name]);
  for (const name of names) {
    if (!fileName(name)) throw new Error("Unexpected staged publication file");
    const location = path.join(directory, name);
    const stat = lstatSync(location);
    if (!stat.isFile() || stat.isSymbolicLink() || stat.size > 5 * 1024 * 1024) throw new Error("Invalid staged publication file");
    files[name] = readFileSync(location).toString("base64");
  }
  const bundle = { schemaVersion: 1, revision, commit, runURL, catalogSHA256, ...(inputCatalog ? { inputCatalog, request, recipesSHA256 } : {}), ...(supersedesRevision === undefined ? {} : { supersedesRevision }), files };
  validatePublication(bundle);
  return bundle;
}

export function validatePublication(bundle) {
  if (bundle.schemaVersion !== 1 || !Number.isSafeInteger(bundle.revision) || bundle.revision <= 0 || !/^[a-f0-9]{40}$/.test(bundle.commit) || !/^[a-f0-9]{64}$/.test(bundle.catalogSHA256)) throw new Error("Invalid publication ledger");
  if (bundle.supersedesRevision !== undefined && (!Number.isSafeInteger(bundle.supersedesRevision) || bundle.supersedesRevision <= 0 || bundle.supersedesRevision >= bundle.revision)) throw new Error("Invalid supersession ledger");
  if (bundle.inputCatalog !== undefined) {
    const input = Buffer.from(bundle.inputCatalog, "base64");
    if (input.length > 5 * 1024 * 1024 || input.toString("base64") !== bundle.inputCatalog || hash(input) !== bundle.catalogSHA256 || !/^[a-f0-9]{64}$/.test(bundle.recipesSHA256 ?? "") || !bundle.request || JSON.stringify(bundle.request).length > 4096) throw new Error("Invalid durable publication input");
  }
  if (!bundle.files || Object.keys(bundle.files).length > 1000) throw new Error("Invalid ledger files");
  let bytes = 0;
  for (const [name, encoded] of Object.entries(bundle.files)) {
    if (!fileName(name) || typeof encoded !== "string") throw new Error("Unexpected ledger file");
    const raw = Buffer.from(encoded, "base64");
    bytes += raw.length;
    if (raw.toString("base64") !== encoded || raw.length === 0 || raw.length > 5 * 1024 * 1024 || bytes > 30 * 1024 * 1024) throw new Error("Invalid ledger encoding or size");
    if (name.startsWith("targets/") && uiTargetName(name.slice(73)) && (raw.length > 4 * 1024 * 1024 || hash(raw) !== name.slice(8, 72))) throw new Error("Invalid signed UI asset digest or size");
  }
  const state = JSON.parse(Buffer.from(bundle.files["publication-state.json"] ?? "", "base64"));
  const history = JSON.parse(Buffer.from(bundle.files["manifest-history.json"] ?? "", "base64"));
  if (state.revision !== bundle.revision || state.channel !== "stable" || !/^[a-f0-9]{64}$/.test(state.sha256)) throw new Error("Ledger acceptance does not match publication");
  const target = Buffer.from(bundle.files[`targets/${state.sha256}.stable.json`] ?? "", "base64");
  if (hash(target) !== state.sha256 || !bundle.files["timestamp.json"] || !bundle.files[`${state.revision}.targets.json`] || !bundle.files[`${state.revision}.snapshot.json`]) throw new Error("Incomplete publication ledger");
  const directoryV5 = JSON.parse(target).catalog?.schemaVersion === 5;
  const deploymentHistory = bundle.files["deployment-history.json"];
  if (directoryV5 !== Boolean(deploymentHistory) || (!directoryV5 && Object.keys(history).length === 0)) throw new Error("Ledger history does not match the signed directory schema");
  if (directoryV5 && (!bundle.inputCatalog || Object.keys(JSON.parse(Buffer.from(deploymentHistory, "base64"))).length === 0)) throw new Error("Incomplete v5 deployment history");
  return state;
}

export function unpackPublication(bundle, directory) {
  validatePublication(bundle);
  mkdirSync(directory, { mode: 0o700 });
  mkdirSync(path.join(directory, "targets"), { mode: 0o700 });
  for (const [name, encoded] of Object.entries(bundle.files)) writeFileSync(path.join(directory, name), Buffer.from(encoded, "base64"), { mode: 0o600, flag: "wx" });
}

export function publishCatalog(options, run = execFileSync, upload = uploadCatalog) {
  const { revision, commit, repository, work, rootDirectory, catalog, targetCustom, binDirectory, bucket, endpoint, bootstrap = false, supersede = false, runURL, uiBundle, uiStyle, legacyV3 = false, directoryV5 = false } = options;
  const prefix = catalogStoragePrefix(options.layout);
  if (directoryV5 && (options.layout !== "unified" || legacyV3)) throw new Error("Directory v5 requires unified catalog storage");
  const origin = `https://downloads.petauron.com/${prefix}/`;
  // Report only fixed stage names. Child-process errors may contain protected
  // signer or storage details, so the workflow must never print them.
  const stage = name => console.error(`Catalog publication stage: ${name}`);
  if (!/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(repository ?? "") || !work || !rootDirectory || !binDirectory || !catalog) throw new Error("Invalid publication configuration");
  if (Boolean(uiBundle) !== Boolean(uiStyle)) throw new Error("Official UI script and stylesheet must be supplied together");
  if (uiBundle) {
    const glivela = JSON.parse(readFileSync(catalog)).apps?.find(app => app.id === "glivela" || app.id === "meridian");
    const version = glivela?.version ?? "";
    if (!semver.valid(version)) throw new Error("Invalid reviewed Glivela version");
    const brand = semver.lte(version, "0.1.0-alpha.21") ? "meridian" : "glivela";
    const base = `ui-${brand}-${version}`;
    if (!uiTargetName(`${base}.js`) || path.basename(uiBundle) !== `${base}.js` || path.basename(uiStyle) !== `${base}.css`) throw new Error("Reviewed Meridian UI version differs from catalog");
    for (const asset of [uiBundle, uiStyle]) {
      const stat = lstatSync(asset);
      if (!stat.isFile() || stat.isSymbolicLink() || stat.size < 1 || stat.size > 4 * 1024 * 1024) throw new Error("Invalid reviewed Meridian UI asset");
    }
  }
  mkdirSync(work, { mode: 0o700 }); // caller supplies a new, isolated workspace
  const execute = (command, args) => run(command, args, { stdio: ["ignore", "pipe", "pipe"], maxBuffer: 40 * 1024 * 1024 });
  const gh = (...args) => execute("gh", [...args, "--repo", repository]);
  stage("discover-release-ledger");
  const pages = JSON.parse(execute("gh", ["api", "--paginate", "--slurp", `repos/${repository}/releases?per_page=100`]));
  const imported = options.importedLedger ?? [];
  const live = pages.flat();
  if (imported.some(item => live.some(release => release.tag_name === item.release.tag_name))) throw new Error("Imported and live ledger revisions overlap");
  const plan = selectPublication([...live, ...imported.map(item => item.release)], revision, commit, bootstrap, supersede);
  const tag = `catalog-r${revision}`;
  const catalogSHA256 = hash(readFileSync(catalog));
  const ledgers = new Map();
  const readLedger = (release, suffix = "") => {
    if (ledgers.has(release.revision)) return ledgers.get(release.revision);
    const dir = path.join(work, `ledger-${release.revision}${suffix}`);
    mkdirSync(dir, { mode: 0o700 });
    const historical = imported.find(item => item.release.tag_name === release.tag_name);
    if (!historical) gh("release", "download", release.tag_name, "--pattern", assetName, "--dir", dir);
    const raw = historical ? historical.bytes : readFileSync(path.join(dir, assetName));
    verifyLedgerAsset(release, raw, { legacy: Boolean(historical) });
    const bundle = JSON.parse(raw);
    validatePublication(bundle);
    if (bundle.commit !== release.target_commitish || bundle.revision !== release.revision) throw new Error("Release and ledger disagree");
    ledgers.set(release.revision, bundle);
    return bundle;
  };
  const staged = path.join(work, "staged");
  let bundle;
  let previous;
  stage("load-protected-ledger");
  if (plan.resume) {
    bundle = readLedger(plan.resume);
    if (directoryV5 !== Boolean(bundle.files["deployment-history.json"])) throw new Error("Retry must preserve the signed directory schema");
    if (bundle.catalogSHA256 !== catalogSHA256) throw new Error("Retry catalog differs from the approved publication");
    if (uiBundle) {
      for (const asset of [uiBundle, uiStyle]) {
        const name = path.basename(asset);
        const targetName = Object.keys(bundle.files).find(file => file.startsWith("targets/") && file.endsWith(`.${name}`));
        if (!targetName || !Buffer.from(bundle.files[targetName], "base64").equals(readFileSync(asset))) throw new Error("Retry UI differs from the approved publication");
      }
    }
    if (bundle.supersedesRevision !== undefined) {
      if (bundle.supersedesRevision !== plan.previous?.revision) throw new Error("Supersession predecessor differs from protected ledger");
      plan.superseded = plan.predecessors;
    }
  }
  const storagePredecessors = plan.superseded?.filter(release => hasDurableLedger(release));
  const predecessor = storagePredecessors ? storagePredecessors[0] : plan.previous;
  if (predecessor) previous = readLedger(predecessor);
  if (!directoryV5 && previous?.files["deployment-history.json"]) throw new Error("The official directory schema cannot be downgraded");
  if (!uiBundle && Object.keys(previous?.files ?? {}).some(file => /^targets\/[a-f0-9]{64}\.ui-(?:meridian|glivela)-/.test(file))) throw new Error("Glivela UI cannot be omitted after its first signed publication");
  if (plan.resume) {
    unpackPublication(bundle, staged);
  } else {
    const args = ["--catalog", catalog, "--revision", String(revision), "--output", staged];
    if (targetCustom) args.push("--target-custom", targetCustom);
    if (legacyV3) args.push("--legacy-v3");
    if (directoryV5) args.push("--directory-v5");
    if (uiBundle) {
      for (const asset of [uiBundle, uiStyle]) {
        const name = path.basename(asset);
        const previousName = Object.keys(previous?.files ?? {}).find(file => file.startsWith("targets/") && file.endsWith(`.${name}`));
        if (previousName && !Buffer.from(previous.files[previousName], "base64").equals(readFileSync(asset))) throw new Error("Official UI changed without an application version change");
      }
      args.push("--ui-bundle", uiBundle, "--ui-style", uiStyle);
    }
    if (previous) {
      const prior = path.join(work, "previous");
      unpackPublication(previous, prior);
      args.push("--previous", path.join(prior, "publication-state.json"), "--history", path.join(prior, "manifest-history.json"));
      if (previous.files["deployment-history.json"]) args.push("--deployment-history", path.join(prior, "deployment-history.json"));
    } else args.push("--bootstrap");
    const roots = readdirSync(rootDirectory).filter(name => /^[1-9][0-9]*\.root\.json$/.test(name)).sort((a, b) => Number(a.split(".")[0]) - Number(b.split(".")[0]));
    if (roots.length === 0 || roots.some((name, i) => name !== `${i + 1}.root.json`)) throw new Error("An independently reviewed, consecutive root chain is required");
    for (const name of roots) {
      const info = lstatSync(path.join(rootDirectory, name));
      if (!info.isFile() || info.isSymbolicLink() || info.size > 1024 * 1024) throw new Error("Invalid reviewed root file");
    }
    args.push("--root", path.join(rootDirectory, roots.at(-1)));
    for (const role of ["targets", "snapshot", "timestamp"]) {
      if (!options.keyFiles?.[role]) throw new Error("Protected publication signer is missing");
      args.push(`--${role}-keys`, options.keyFiles[role]);
    }
    stage("sign-catalog");
    execute(path.join(binDirectory, "catalog-publish"), args);
    for (const root of roots) copyFileSync(path.join(rootDirectory, root), path.join(staged, root));
    bundle = packagePublication(staged, { revision, commit, runURL, catalogSHA256, supersedesRevision: plan.superseded ? plan.previous.revision : undefined, inputCatalog: readFileSync(catalog).toString("base64"), request: options.request ?? { kind: "manual" }, recipesSHA256: options.recipesSHA256 ?? catalogSHA256 });
  }
  const state = validatePublication(bundle);
  const verifyArgs = ["--root", path.join(rootDirectory, "1.root.json"), "--revision", String(revision), "--sha256", state.sha256];
  stage("verify-staged-catalog");
  const verifier = path.join(binDirectory, legacyV3 ? "vastora-v3-catalog-verify" : "catalog-verify");
  execute(verifier, ["--directory", staged, ...verifyArgs]);
  if (plan.resume && !plan.resume.draft) {
    execute(verifier, ["--origin", origin, ...verifyArgs]);
    return; // already complete: do not write or sign again
  }
  if (!plan.resume) {
    stage("persist-release-ledger");
    const asset = path.join(work, assetName);
    writeFileSync(asset, JSON.stringify(bundle), { mode: 0o600, flag: "wx" });
    let createError;
    stage("create-draft-ledger");
    try {
      gh("release", "create", tag, asset, "--draft", "--prerelease", "--latest=false", "--target", commit, "--title", `Official catalog r${revision}`, "--notes", `Application catalog only; no Center/Agent release.\nReviewed commit: ${commit}\nApproval/run: ${runURL}\nTarget SHA256: ${state.sha256}${plan.superseded ? `\nSupersedes pending revision: ${plan.previous.revision}; prior ledger retained.` : ""}`);
    } catch (error) {
      // An upload may succeed before its acknowledgement is lost. Never repeat
      // this write or sign again: only a read-back of the exact bytes can recover.
      createError = error;
      stage("draft-ledger-write-unconfirmed");
    }
    // Do not publish R2 bytes unless durable storage of these exact signatures
    // has been confirmed. Failed verification leaves a draft for investigation.
    // GitHub's release-by-tag endpoint returns 404 for drafts. Re-read the
    // paginated release inventory, which includes drafts, before any R2 write.
    for (let attempt = 1; attempt <= 3; attempt++) {
      let persisted;
      try {
        stage("confirm-draft-ledger-inventory");
        const saved = JSON.parse(execute("gh", ["api", "--paginate", "--slurp", `repos/${repository}/releases?per_page=100`])).flat().filter(release => release.tag_name === tag);
        if (saved.length > 1 || (saved[0] && (saved[0].target_commitish !== commit || saved[0].draft !== true))) throw new Error("Durable publication release identity changed");
        const savedRelease = saved[0];
        if (!savedRelease || !hasDurableLedger(savedRelease) || !savedRelease.assets.find(item => item.name === assetName).digest) {
          if (attempt === 3) throw createError ?? new Error("Durable publication ledger inventory is incomplete");
        } else {
          stage("confirm-draft-ledger-bytes");
          persisted = readLedger({ ...savedRelease, revision }, `-confirmation-${attempt}`);
        }
      } catch (error) {
        // Retry only read-command failures, never invalid identity, signatures,
        // hashes, JSON or ledger contents. Nothing reaches R2 before confirmation.
        if (attempt === 3 || !Number.isInteger(error.status)) throw error;
      }
      if (persisted) {
        if (JSON.stringify(persisted) !== JSON.stringify(bundle)) throw new Error("Durable publication ledger did not verify");
        break;
      }
      stage("retry-draft-ledger-readback");
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, attempt * 1000);
    }
  }
  // Observe and compare the previous timestamp via authenticated storage, not
  // the CDN. An interrupted activation can only resume the exact saved bytes.
  const output = path.join(work, "r2-timestamp.json");
  const awsArgs = ["--cli-connect-timeout", "10", "--cli-read-timeout", "60", "s3api", "get-object", "--bucket", bucket, "--endpoint-url", endpoint, "--key", `${prefix}/timestamp.json`, output, "--no-cli-pager"];
  let previousETag;
  let activated = false;
  stage("compare-r2-timestamp");
  if (previous || plan.resume || plan.superseded) {
    let response;
    try { response = JSON.parse(execute("aws", awsArgs)); }
    catch (error) {
      // An absent first timestamp is expected only for a bootstrap retry.
      // NoSuchKey is explicit; permission/transport/unknown errors fail closed.
      const unpublishedBootstrap = plan.superseded?.every(release => release.draft);
      if ((previous && !unpublishedBootstrap) || !/\(NoSuchKey\)/.test(String(error.stderr ?? ""))) throw error;
    }
    if (response) {
      const active = readFileSync(output);
      activated = active.equals(Buffer.from(bundle.files["timestamp.json"], "base64"));
      const matchesLedger = candidate => active.equals(Buffer.from(candidate.files["timestamp.json"], "base64"));
      // Supersession may recover an expired draft whether it activated or not.
      // Its observed predecessor must still be accounted for by a durable,
      // authenticated ledger; arbitrary storage bytes remain a hard failure.
      const accountedFor = (previous && matchesLedger(previous)) || storagePredecessors?.some(release => matchesLedger(readLedger(release)));
      if (!activated && !accountedFor) throw new Error("R2 timestamp differs from protected ledger");
      previousETag = response.ETag;
    }
  }
  if (!activated) {
    stage("upload-catalog-to-r2");
    upload({ directory: staged, bucket, endpoint, bootstrap: !previousETag, previousETag, layout: options.layout }, run);
  }
  stage("verify-public-catalog");
  execute(verifier, ["--origin", origin, ...verifyArgs]);
  stage("complete-release-ledger");
  gh("release", "edit", tag, "--draft=false", "--prerelease", "--latest=false");
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  try {
    publishCatalog({ revision: Number(process.env.CATALOG_REVISION), commit: process.env.GITHUB_SHA, repository: process.env.GITHUB_REPOSITORY, work: process.env.CATALOG_WORK, rootDirectory: "catalog/trust", catalog: "catalog/catalog.json", binDirectory: process.env.CATALOG_BIN, bucket: process.env.R2_BUCKET_NAME, endpoint: process.env.R2_ENDPOINT, bootstrap: process.env.CATALOG_BOOTSTRAP === "true", supersede: process.env.CATALOG_SUPERSEDE === "true", runURL: `https://github.com/${process.env.GITHUB_REPOSITORY}/actions/runs/${process.env.GITHUB_RUN_ID}`, keyFiles: Object.fromEntries(["targets", "snapshot", "timestamp"].map(role => [role, process.env[`CATALOG_${role.toUpperCase()}_KEY_FILE`]])) });
  } catch {
    console.error("Catalog publication was not confirmed. Preserve the draft and retry the original run; an expired or incomplete draft requires approved supersession with a higher revision. Never overwrite unconditionally.");
    process.exitCode = 1;
  }
}
