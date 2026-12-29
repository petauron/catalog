#!/usr/bin/env node
// Verify released native artifacts, stage one .vast per platform, and produce
// release inputs for the protected distribution publisher.
import { constants, copyFileSync, lstatSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { execute, sha256, verifyAgentRelease, verifyRelease } from "./release-source.mjs";
import { uploadDistributionBlob, verifyPublicDistributionBlob } from "./upload-distribution-r2.mjs";

const products = {
  daylight: { components: ["daylight"], dependencies: [] },
  sites: { components: ["sites"], dependencies: [] },
  glivela: { components: ["glivela-agent"], dependencies: ["xray", "iperf3"] },
  senlun: { components: ["senlun", "senlun-agent"], dependencies: [] },
};
const architectures = ["amd64", "arm64"];
const hash = /^[a-f0-9]{64}$/;
const version = /^v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*))?(?:-(?:alpha|beta|rc)\.(?:0|[1-9][0-9]*))?$/;
const maxArchive = 128 * 1024 * 1024;

function readBlob(filename, name, digest) {
  const stat = lstatSync(filename);
  if (!stat.isFile() || stat.size <= 0 || stat.size > maxArchive) throw new Error("Invalid staged native file");
  const bytes = readFileSync(filename);
  const sha = sha256(bytes);
  if (bytes.length !== stat.size || (digest && sha !== digest)) throw new Error("Staged native bytes differ");
  return { name, role: "primary", sha256: sha, size: bytes.length };
}

function platformPair(inputs, component) {
  const group = inputs.filter(input => input.component === component);
  if (group.length !== 2 || architectures.some(arch => group.filter(input => input.architecture === arch).length !== 1)) {
    throw new Error("Source release lacks a complete paired Linux inventory for " + component);
  }
  return architectures.map(arch => group.find(input => input.architecture === arch));
}

export async function prepare(directory, packer, request, revision, deps = {}) {
  const product = products[request.application];
  const registryPath = deps.registryPath ?? "catalog/sources.json";
  const verifyReleaseFn = deps.verifyRelease ?? verifyRelease;
  const verifyAgentReleaseFn = deps.verifyAgentRelease ?? verifyAgentRelease;
  const execFn = deps.execute ?? execute;
  const registry = JSON.parse(readFileSync(registryPath, "utf8"));
  if (!product || !Number.isInteger(revision) || revision < 1 || revision > 0xffffffff) {
    throw new Error("A reviewed native package revision and product are required");
  }
  mkdirSync(directory, { mode: 0o700 });
  const upstream = path.join(directory, "upstream");
  const files = path.join(directory, "files");
  mkdirSync(files, { mode: 0o700 });
  const verified = await verifyReleaseFn(request, registry, upstream, undefined, undefined, { verifyMirror: false });
  const rule = registry.sources[request.application];
  const plan = { source: request, releases: [] };
  if (rule.imageApp) {
    plan.imageRelease = {
      release: { component: rule.imageApp, version: "v" + verified.version },
      images: [{ name: rule.imageName, reference: verified.image }],
    };
  }
  const sourceFiles = verified.stagedFiles;
  if (!Array.isArray(sourceFiles)) throw new Error("Release has no verified archive inventory");
  let activeComponents = product.components;
  if (request.application === "senlun") {
    if (verified.agentReleased) {
      verifyAgentReleaseFn(verified, rule);
      activeComponents = ["senlun", "senlun-agent"];
    } else {
      // A Service-only Senlun update has no new Agent package.
      activeComponents = ["senlun"];
    }
  }
  const pinnedComponents = [...activeComponents, ...product.dependencies];
  if (sourceFiles.length !== pinnedComponents.length * 2 ||
      sourceFiles.some(item => !pinnedComponents.includes(item.component))) {
    throw new Error("Source release must include exactly the expected native components and dependencies per architecture");
  }
  const dependencies = [];
  for (const component of product.dependencies) {
    const pair = platformPair(sourceFiles, component);
    const componentVersion = "v" + pair[0].componentVersion;
    if (!version.test(componentVersion) || pair.some(item => "v" + item.componentVersion !== componentVersion)) {
      throw new Error("Dependency versions differ across Linux architectures");
    }
    const release = { component, version: componentVersion };
    const platforms = pair.map(item => {
      execFn(packer, ["--verify-only", "--input", item.location, "--sha256", item.sha256, "--arch", item.architecture]);
      const name = component + "-" + componentVersion + "-linux-" + item.architecture + ".tar.gz";
      const destination = path.join(files, name);
      copyFileSync(item.location, destination, constants.COPYFILE_EXCL);
      const blob = readBlob(destination, name, item.sha256);
      if (blob.size !== item.size) throw new Error("Verified dependency size changed");
      return { os: "linux", architecture: item.architecture, blobs: [blob] };
    });
    dependencies.push({ release });
    plan.releases.push({ release, kind: component === "caddy" ? "service" : "files", platforms });
  }
  const uiPaths = ["glivela-ui.css", "glivela-ui.js"];
  const mainReleases = [];
  for (const component of activeComponents) {
    const componentVersion = "v" + (component === "senlun-agent" ? verified.agentVersion : verified.version);
    const main = { release: { component, version: componentVersion, revision }, kind: "application", platforms: [] };
    for (const item of platformPair(sourceFiles, component)) {
      if ("v" + item.componentVersion !== componentVersion || !version.test(componentVersion)) {
        throw new Error("Main archive version differs from its authenticated release");
      }
      const name = component + "-" + componentVersion + "-linux-" + item.architecture + ".vast";
      const destination = path.join(files, name);
      execFn(packer, ["--input", item.location, "--sha256", item.sha256, "--output", destination,
        "--component", component, "--version", componentVersion, "--revision", String(revision), "--arch", item.architecture]);
      const blob = readBlob(destination, name);
      main.platforms.push({ os: "linux", architecture: item.architecture, blobs: [blob], ...(dependencies.length ? { dependencies } : {}) });
      if (request.application === "glivela") {
        for (const member of uiPaths) {
          const digest = verified.ui?.[member];
          if (!hash.test(digest ?? "") ||
              sha256(execFn("tar", ["-xOzf", destination, member], { maxBuffer: 4 * 1024 * 1024 })) !== digest) {
            throw new Error("Packaged Glivela UI differs from the authenticated release");
          }
        }
      }
    }
    if (request.application === "glivela") {
      plan.imageRelease.ui = {
        archive: { release: main.release }, os: "linux", architecture: "amd64",
        members: uiPaths.map(member => ({ path: member, sha256: verified.ui[member] })),
      };
    }
    mainReleases.push(main);
  }
  plan.releases.unshift(...mainReleases);
  savePlan(directory, plan);
  return plan;
}

function savePlan(directory, plan) {
  writeFileSync(path.join(directory, "release-input.json"), JSON.stringify(plan, null, 2) + "\n", { mode: 0o600, flag: "wx" });
}

export async function upload(directory, request) {
  const plan = JSON.parse(readFileSync(path.join(directory, "release-input.json"), "utf8"));
  if (Object.entries(request).some(([key, value]) => plan.source?.[key] !== value)) {
    throw new Error("Staged release source identity changed");
  }
  for (const release of plan.releases) {
    for (const platform of release.platforms) {
      for (const blob of platform.blobs) {
        if (!/^[a-z0-9][a-z0-9.-]{1,159}$/.test(blob.name) || !hash.test(blob.sha256) ||
            !Number.isSafeInteger(blob.size) || blob.size <= 0 || blob.size > maxArchive) {
          throw new Error("Invalid staged archive inventory");
        }
        const file = path.join(directory, "files", blob.name);
        if (lstatSync(file).size !== blob.size) throw new Error("Staged archive size changed");
        const receipt = uploadDistributionBlob({ file, sha256: blob.sha256, bucket: process.env.R2_BUCKET_NAME, endpoint: process.env.R2_ENDPOINT });
        await verifyPublicDistributionBlob(receipt);
      }
    }
  }
  process.stdout.write(JSON.stringify(plan, null, 2) + "\n");
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  try {
    const [stage, ...extra] = process.argv.slice(2);
    const env = process.env;
    const request = { application: env.CATALOG_SOURCE_PRODUCT, tag: env.CATALOG_SOURCE_TAG, sha: env.CATALOG_SOURCE_SHA, runId: env.CATALOG_SOURCE_RUN_ID };
    if (!env.RUNNER_TEMP || env.GITHUB_REPOSITORY !== "petauron/catalog" || env.GITHUB_REF !== "refs/heads/main" ||
        env.CATALOG_PRODUCTION_ENABLED !== "true" || !Object.hasOwn(products, request.application) ||
        !["prepare", "upload"].includes(stage) || extra.length) {
      throw new Error("Native staging requires the protected distribution workflow");
    }
    const directory = path.join(env.RUNNER_TEMP, "native-distribution");
    if (stage === "prepare") {
      await prepare(directory, path.join(env.RUNNER_TEMP, "catalog-pack"), request, Number(env.CATALOG_PACKAGE_REVISION));
    } else {
      await upload(directory, request);
    }
  } catch {
    console.error("Native distribution " + (process.argv[2] === "upload" ? "upload" : "preparation") + " failed.");
    process.exitCode = 1;
  }
}
