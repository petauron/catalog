// Resolve a candidate from immutable history while holding the workflow lock.
// Nothing in this module installs apps, writes source branches, or signs data.
import { readFileSync, writeFileSync, mkdirSync, lstatSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { validatePublication, verifyLedgerAsset } from "./publish-catalog.mjs";
import { applyRelease, compareVersions, execute, migrateSenlunRecipe, releaseAppIds, resolveGlivelaUIRevision, sha256, updateDaylightSiteRecipe, validateRequest, verifyAgentRelease, verifyRelease } from "./release-source.mjs";

export function loadImportedLedger(directory) {
  const index = JSON.parse(readFileSync(path.join(directory, "index.json")));
  if (index.schemaVersion !== 1 || index.source !== "petauron/vastora" || !Array.isArray(index.entries) || !index.entries.length || index.entries.length > 10000) throw new Error("Missing reviewed migration baseline");
  const seen = new Set();
  return index.entries.map(entry => {
    const tag = entry.release?.tag_name;
    if (!/^catalog-r[1-9][0-9]*$/.test(tag) || seen.has(tag) || entry.file !== `${tag}.base64` || !/^[a-f0-9]{64}$/.test(entry.sha256)) throw new Error("Invalid imported ledger entry");
    seen.add(tag);
    if (entry.metadataFile !== `${tag}.release.base64` || !/^[a-f0-9]{64}$/.test(entry.metadataSHA256)) throw new Error("Missing original legacy release metadata");
    const metadataEncoded = readFileSync(path.join(directory, entry.metadataFile), "utf8").trim();
    const metadata = Buffer.from(metadataEncoded, "base64");
    if (metadata.length > 1024 * 1024 || metadata.toString("base64") !== metadataEncoded || sha256(metadata) !== entry.metadataSHA256 || JSON.stringify(JSON.parse(metadata)) !== JSON.stringify(entry.release)) throw new Error("Imported release metadata changed");
    const location = path.join(directory, entry.file), stat = lstatSync(location);
    if (!stat.isFile() || stat.isSymbolicLink() || stat.size > 55 * 1024 * 1024) throw new Error("Invalid imported ledger file");
    const encoded = readFileSync(location, "utf8").trim();
    const bytes = Buffer.from(encoded, "base64");
    if (bytes.toString("base64") !== encoded) throw new Error("Invalid imported ledger encoding");
    if (sha256(bytes) !== entry.sha256) throw new Error("Imported ledger bytes changed");
    verifyLedgerAsset(entry.release, bytes, { legacy: true });
    const bundle = JSON.parse(bytes); validatePublication(bundle);
    if (bundle.commit !== entry.release.target_commitish || bundle.revision !== Number(tag.slice(9))) throw new Error("Imported release identity changed");
    return { release: entry.release, bytes };
  });
}

export function catalogFromBundle(bundle) {
  const state = validatePublication(bundle);
  const target = JSON.parse(Buffer.from(bundle.files[`targets/${state.sha256}.stable.json`], "base64"));
  const directoryV5 = target.catalog?.schemaVersion === 5;
  const catalog = directoryV5 ? JSON.parse(Buffer.from(bundle.inputCatalog, "base64")) : target.catalog;
  if (!Array.isArray(catalog?.apps) || (directoryV5 && catalog.schemaVersion !== 4) || !Number.isFinite(Date.parse(target.expiresAt))) throw new Error("Ledger target has no catalog");
  const targets = JSON.parse(Buffer.from(bundle.files[`${state.revision}.targets.json`], "base64"));
  const custom = targets.signed?.targets?.["stable.json"]?.custom ?? null;
  return { catalog, directoryV5, expiresAt: target.expiresAt, custom };
}

export function mergeReviewedRecipes(reviewed, active, directoryV5 = false) {
  const next = structuredClone(reviewed);
  for (const [index, app] of next.apps.entries()) {
    const previous = active?.apps.find(item => item.id === app.id) ??
      (app.id === "glivela" ? active?.apps.find(item => item.id === "meridian") : undefined);
    if (!previous || compareVersions(app.version, previous.version) > 0) continue;
    if (previous.id === app.id && app.packageRevision < (previous.packageRevision ?? 0)) throw new Error("Recipe revision rollback");
    // A reviewed same-version recipe is authoritative, including an explicitly
    // bumped packageRevision/digest fix. The signer rejects unbumped mutations.
    // Only overlay coordinates when source recipes lag an automatic release.
    if (app.version === previous.version) continue;
    if (directoryV5 && previous.id === app.id) {
      const current = structuredClone(previous);
      current.name = app.name;
      current.description = app.description;
      current.license = app.license;
      const presentation = new Map(app.config.map(field => [field.key, field]));
      for (const field of current.config) {
        const reviewedField = presentation.get(field.key);
        if (!reviewedField) continue;
        field.label = reviewedField.label;
        field.description = reviewedField.description;
      }
      next.apps[index] = current;
      continue;
    }
    // Split archives and their file mappings are one signed deployment
    // identity. An older reviewed recipe cannot overlay just their URLs.
    if (previous.id === app.id && previous.runtime?.kind === "native" && previous.runtime.version === 3) {
      next.apps[index] = structuredClone(previous);
      continue;
    }
    app.version = previous.version;
    // Keep the verified release runtime contract when reviewed recipes lag it.
    if (app.id === "senlun" && previous.runtime?.docker?.containers.some(container => container.environment?.SENLUN_PUBLIC_URL)) migrateSenlunRecipe(app, true);
    if (app.id === "senlun-agent" && previous.runtime?.systemd?.executable === "senlun-agent") migrateSenlunRecipe(app, false);
    if (app.id === "daylight" && previous.runtime?.requiredCapabilities?.includes("shared-caddy-files")) {
      const files = previous.runtime.nativeServices.services[0].process.files;
      updateDaylightSiteRecipe(app, files.map(file => file.path).filter(name => name.startsWith("site/")));
    }
    if (app.images) app.images = app.images.map(image => ({ ...image, reference: previous.images?.find(old => old.name === image.name)?.reference ?? image.reference }));
    if (app.artifacts) app.artifacts = app.artifacts.map(artifact => {
      const old = previous.artifacts?.find(item => item.name === artifact.name && item.operatingSystem === artifact.operatingSystem && item.architecture === artifact.architecture);
      return old ? { ...artifact, url: old.url, sha256: old.sha256 } : artifact;
    });
  }
  return next;
}

export function choosePlan({ releases, bundles, commit, request, reviewed, recipesSHA256, now = new Date(), allowDraftResume = true }) {
  const entries = releases.filter(entry => /^catalog-r[1-9][0-9]*$/.test(entry.tag_name)).sort((a, b) => Number(b.tag_name.slice(9)) - Number(a.tag_name.slice(9)));
  const latest = entries[0];
  if (!latest) throw new Error("Production migration requires an existing history, never bootstrap");
  const revision = Number(latest.tag_name.slice(9));
  if (!Number.isSafeInteger(revision) || revision < 1 || !bundles.has(latest.tag_name)) throw new Error("Invalid ledger high-water mark");
  const bundle = bundles.get(latest.tag_name);
  const { catalog: active, directoryV5, expiresAt, custom: activeCustom } = catalogFromBundle(bundle);
  if (latest.draft) {
    if (!allowDraftResume) throw new Error("Pending draft blocks automated publication; operator recovery via workflow_dispatch required");
    if (latest.target_commitish !== commit || JSON.stringify(bundle.request) !== JSON.stringify(request) || bundle.recipesSHA256 !== recipesSHA256 || !bundle.inputCatalog) throw new Error("Pending publication blocks progress; rerun its original commit and request");
    if (Date.parse(expiresAt) <= now.getTime()) throw new Error("Pending signatures expired; operator recovery required, never re-sign this revision");
    return { revision, resume: true, catalogBytes: Buffer.from(bundle.inputCatalog, "base64"), request, recipesSHA256, directoryV5, activeCustom };
  }
  if (!Number.isSafeInteger(revision + 1)) throw new Error("Publication revision exhausted");
  const migrate = request.kind === "migrate-v5" && !directoryV5;
  if (migrate && active.schemaVersion !== 4) throw new Error("The v5 migration requires a published schema 4 catalog");
  const candidate = migrate ? structuredClone(active) : mergeReviewedRecipes(reviewed, active, directoryV5);
  return { revision: revision + 1, resume: false, active, activeCustom, candidate, request, recipesSHA256, directoryV5: directoryV5 || migrate, migrate };
}

export async function preparePublication(env = process.env, run = execute, verify = verifyRelease) {
  console.log("Catalog preparation stage: migration-and-ledger");
  if (env.GITHUB_REPOSITORY !== "petauron/catalog" || env.GITHUB_REF !== "refs/heads/main" || env.CATALOG_PRODUCTION_ENABLED !== "true") throw new Error("Production catalog is disabled or source is not protected main");
  const migration = JSON.parse(readFileSync("catalog/migration.json"));
  if (migration.publisherCutoverCompleted !== true || migration.source !== "petauron/vastora" || migration.sourceIdentity !== "vastora-official" || migration.channel !== "stable" || migration.oldWriterDisabled !== true || migration.consumerCompatibilityVerified !== true) throw new Error("Publisher cutover is not complete");
  const imported = loadImportedLedger("catalog/legacy-ledger");
  const importedRevision = Math.max(...imported.map(item => Number(item.release.tag_name.slice(9))));
  if (migration.lastLegacyRevision !== importedRevision || migration.baselineSHA256 !== sha256(readFileSync("catalog/legacy-ledger/index.json")) || migration.rootSHA256 !== sha256(readFileSync("catalog/trust/1.root.json"))) throw new Error("Migration acceptance does not match reviewed roots and history");
  const repository = env.GITHUB_REPOSITORY;
  const releases = JSON.parse(run("gh", ["api", "--paginate", "--slurp", `repos/${repository}/releases?per_page=100`])).flat().filter(entry => /^catalog-r[1-9][0-9]*$/.test(entry.tag_name));
  if (releases.some(entry => imported.some(item => item.release.tag_name === entry.tag_name))) throw new Error("New and historical revisions collide");
  const work = env.CATALOG_WORK;
  if (!work || !env.RUNNER_TEMP || path.dirname(work) !== env.RUNNER_TEMP) throw new Error("Publication workspace must be isolated");
  mkdirSync(work, { mode: 0o700 });
  const bundles = new Map(imported.map(item => [item.release.tag_name, JSON.parse(item.bytes)]));
  const latestLive = releases.sort((a, b) => Number(b.tag_name.slice(9)) - Number(a.tag_name.slice(9)))[0];
  if (latestLive) {
    const ledgerAssets = latestLive.assets.filter(item => item.name === "catalog-publication.json");
    if (ledgerAssets.length !== 1 || ledgerAssets[0].state !== "uploaded" || ledgerAssets[0].size > 40 * 1024 * 1024) throw new Error("Incomplete pending ledger requires operator recovery");
    run("gh", ["release", "download", latestLive.tag_name, "--repo", repository, "--pattern", "catalog-publication.json", "--dir", work]);
    const bytes = readFileSync(path.join(work, "catalog-publication.json"));
    verifyLedgerAsset(latestLive, bytes);
    const bundle = JSON.parse(bytes); validatePublication(bundle);
    if (bundle.commit !== latestLive.target_commitish || bundle.revision !== Number(latestLive.tag_name.slice(9))) throw new Error("Release ledger identity mismatch");
    bundles.set(latestLive.tag_name, bundle);
  }
  const registry = JSON.parse(readFileSync("catalog/sources.json"));
  const request = env.CATALOG_REQUEST_KIND === "release" ? { application: env.CATALOG_APPLICATION, runId: env.CATALOG_SOURCE_RUN_ID, sha: env.CATALOG_SOURCE_SHA, tag: env.CATALOG_SOURCE_TAG } : { kind: env.CATALOG_REQUEST_KIND };
  if (request.kind === undefined) validateRequest(request, registry);
  else if (request.kind === "migrate-v5") {
    if (env.GITHUB_EVENT_NAME !== "workflow_dispatch" || env.CATALOG_STORAGE_LAYOUT !== "unified") throw new Error("The v5 migration requires a protected manual run against unified storage");
  } else if (request.kind !== "reviewed") throw new Error("Unsupported publication request");
  const reviewedBytes = readFileSync("catalog/catalog.json");
  let customBytes = readFileSync("catalog/target-custom.json");
  if (!customBytes.length || customBytes.length > 16384) throw new Error("Invalid reviewed target custom size");
  console.log("Catalog preparation stage: reviewed-recipe-plan");
  const inputHash = sha256(Buffer.concat([Buffer.from(`catalog:${reviewedBytes.length}\n`), reviewedBytes, customBytes]));
  const plan = choosePlan({ releases: [...releases, ...imported.map(item => item.release)], bundles, commit: env.GITHUB_SHA, request, reviewed: JSON.parse(reviewedBytes), recipesSHA256: inputHash, allowDraftResume: env.GITHUB_EVENT_NAME === "workflow_dispatch" && env.CATALOG_RECONCILED !== "true" });
  if (request.kind === "migrate-v5") {
    if (!plan.migrate && !plan.resume) return { noop: true };
    if (!plan.activeCustom) throw new Error("The v5 migration cannot omit the current signed custom metadata");
    customBytes = Buffer.from(JSON.stringify(plan.activeCustom));
  }
  const custom = JSON.parse(customBytes);
  let verifiedGlivela = null;
  if (!plan.resume) {
    if (!request.kind) {
      const verified = await verify(request, registry, path.join(work, "upstream"));
      const rule = registry.sources[request.application];
      if (rule.agentVersionFile || rule.artifactApp) {
        const previous = plan.active.apps.find(app => app.id === rule.artifactApp);
        const candidate = plan.candidate.apps.find(app => app.id === rule.artifactApp);
        if (!previous || !candidate || compareVersions(verified.agentVersion, previous.version) < 0) throw new Error("Agent version would move backwards");
        if (compareVersions(verified.agentVersion, previous.version) > 0) verifyAgentRelease(verified, rule, run);
        else if (candidate.version !== previous.version || JSON.stringify(candidate.artifacts) !== JSON.stringify(previous.artifacts)) throw new Error("Unchanged Agent coordinates require their own reviewed publication");
      } else {
        for (const id of releaseAppIds(rule)) {
          const previous = plan.active.apps.find(app => app.id === id);
          const candidate = plan.candidate.apps.find(app => app.id === id);
          if (!previous || !candidate || compareVersions(verified.version, previous.version) < 0) throw new Error("Application version would move backwards");
        }
        if (rule.independentUI) verifiedGlivela = verified;
      }
      plan.candidate = applyRelease(plan.candidate, verified, rule);
    }
    const changed = JSON.stringify(plan.candidate.apps) !== JSON.stringify(plan.active.apps) || JSON.stringify(custom) !== JSON.stringify(plan.activeCustom);
    if (!changed && !plan.migrate) return { noop: true };
    plan.candidate.generatedAt = new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
    plan.catalogBytes = Buffer.from(JSON.stringify(plan.candidate));
  }
  const candidateCatalog = JSON.parse(plan.catalogBytes);
  const meridianApp = candidateCatalog.apps?.find(app => app.id === "glivela") ?? candidateCatalog.apps?.find(app => app.id === "meridian");
  if (!meridianApp) throw new Error("Reviewed Glivela controller recipe is missing");
  console.log("Catalog preparation stage: glivela-ui-source-pin");
  const glivelaUIRef = verifiedGlivela ? verifiedGlivela.request.sha : resolveGlivelaUIRevision(meridianApp.version, registry.sources.glivela, run);
  if (!/^[a-f0-9]{40}$/.test(glivelaUIRef ?? "")) throw new Error("Invalid verified Glivela UI commit");
  const glivelaUI = verifiedGlivela?.ui ?? null;
  const catalog = path.join(work, "candidate.json");
  writeFileSync(catalog, plan.catalogBytes, { mode: 0o600, flag: "wx" });
  const targetCustom = path.join(work, "target-custom.json");
  writeFileSync(targetCustom, customBytes, { mode: 0o600, flag: "wx" });
  // Validation always runs without signing/storage credentials and independently
  // confirms both platform manifests and native ELF/archive contracts.
  console.log("Catalog preparation stage: consumer-artifact-validation");
  try {
    run(path.join(env.CATALOG_BIN, "catalog-check"), ["--catalog", catalog, "--target-custom", targetCustom, "--root-directory", "catalog/trust", "--artifacts"]);
  } catch (error) {
    const stderr = Buffer.isBuffer(error?.stderr) ? error.stderr.toString("utf8") : typeof error?.stderr === "string" ? error.stderr : "";
    let line = stderr.split(/\r?\n/).map(item => item.trim()).find(item => /^(?:catalog-check|catalog): /.test(item));
    if (line) {
      for (const secret of [env.GH_TOKEN, env.GITHUB_TOKEN]) {
        const trimmed = typeof secret === "string" ? secret.trim() : "";
        if (trimmed.length > 0) line = line.replaceAll(trimmed, "***");
      }
      console.error(line.replace(/[\x00-\x1f\x7f]+/g, " ").slice(0, 300));
    }
    throw error;
  }
  const result = { revision: plan.revision, commit: env.GITHUB_SHA, repository, catalog, targetCustom, work: path.join(work, "publication"), rootDirectory: "catalog/trust", binDirectory: env.CATALOG_BIN, request, recipesSHA256: plan.recipesSHA256, directoryV5: plan.directoryV5, runURL: `https://github.com/${repository}/actions/runs/${env.GITHUB_RUN_ID}` };
  writeFileSync(path.join(work, "plan.json"), JSON.stringify(result), { mode: 0o600, flag: "wx" });
  return { ...result, glivelaUIRef, glivelaUI };
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  try {
    const result = await preparePublication();
    if (result.noop) console.log("Catalog request already satisfied; no signing or publication required.");
    else console.log(`Validated catalog publication r${result.revision}; awaiting signing stage.`);
    const outputs = [`publish=${!result.noop}`];
    if (!result.noop) {
      const uiJS = result.glivelaUI?.["glivela-ui.js"] ?? "";
      const uiCSS = result.glivelaUI?.["glivela-ui.css"] ?? "";
      if (!/^[a-f0-9]{40}$/.test(result.glivelaUIRef) || (uiJS && !/^[a-f0-9]{64}$/.test(uiJS)) || (uiCSS && !/^[a-f0-9]{64}$/.test(uiCSS))) throw new Error("Invalid Glivela UI verification outputs");
      outputs.push(`glivela_ui_ref=${result.glivelaUIRef}`);
      outputs.push(`glivela_ui_js_sha256=${uiJS}`);
      outputs.push(`glivela_ui_css_sha256=${uiCSS}`);
    }
    writeFileSync(process.env.GITHUB_OUTPUT, `${outputs.join("\n")}\n`, { flag: "a" });
  }
  catch { console.error("Catalog preparation blocked. Check migration acceptance, source provenance, and pending ledger; no publication was performed."); process.exitCode = 1; }
}
