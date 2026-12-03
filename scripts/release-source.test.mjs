import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { applyRelease, compareVersions, fetchBounded, parseChecksums, resolveGlivelaUIRevision, sha256, validateRequest, verifyRelease, verifyReleaseIdentity, verifyRecoveryProvenance } from "./release-source.mjs";
import { stageGlivelaNative } from "./stage-glivela-native.mjs";
import { stageSenlunNative } from "./stage-senlun-native.mjs";
import { mergeReviewedRecipes } from "./catalog-plan.mjs";

const registry = JSON.parse(readFileSync(new URL("../catalog/sources.json", import.meta.url)));
const rule = registry.sources.senlun;
const request = { application: "senlun", runId: "123", sha: "a".repeat(40), tag: "v0.1.0-alpha.5" };
function identity() {
  return { release: { tag_name: request.tag, draft: false, published_at: "2026-09-26T00:00:00Z", prerelease: true, assets: [] }, run: { id: 123, head_sha: request.sha, head_branch: request.tag, path: rule.workflow, event: "push", head_repository: { full_name: rule.repository }, repository: { full_name: rule.repository }, status: "in_progress", conclusion: null }, jobs: [{ name: rule.publishJob, status: "completed", conclusion: "success" }], tag: request.sha, comparison: { status: "ahead" }, branch: { protected: true } };
}

function recoveryIdentity() {
  const info = identity();
  Object.assign(info.run, { event: "workflow_dispatch", head_branch: "main", head_sha: "b".repeat(40), status: "completed", conclusion: "success", run_attempt: 2 });
  info.run.repository.id = 1234;
  info.run.repository.owner = { id: 5678 };
  info.release.target_commitish = request.sha;
  info.signerComparison = { status: "ahead" };
  info.sourceToSigner = { status: "ahead" };
  info.jobs.push({ name: rule.recovery.verifyJob, status: "completed", conclusion: "success" });
  return info;
}

function recoveryStatements(run) {
  const repository = `https://github.com/${rule.repository}`;
  return [{ verificationResult: { statement: {
    predicateType: "https://slsa.dev/provenance/v1",
    predicate: {
      buildDefinition: {
        buildType: "https://actions.github.io/buildtypes/workflow/v1",
        externalParameters: { workflow: { repository, path: rule.workflow, ref: "refs/heads/main" }, inputs: { release_tag: request.tag } },
        internalParameters: { github: { event_name: "workflow_dispatch", runner_environment: "github-hosted", repository_id: "1234", repository_owner_id: "5678" } },
        resolvedDependencies: [
          { uri: `git+${repository}@refs/heads/main`, digest: { gitCommit: run.head_sha } },
          { name: "release-source", uri: `git+${repository}@${request.sha}`, digest: { gitCommit: request.sha } },
        ],
      },
      runDetails: { builder: { id: `${repository}/${rule.workflow}@refs/heads/main` }, metadata: { invocationId: `${repository}/actions/runs/${run.id}/attempts/${run.run_attempt}` } },
    },
  } } }];
}

test("source input contains no URL/digest authority and must map to a reviewed source", () => {
  assert.equal(validateRequest(request, registry), rule);
  assert.equal(rule.recovery.ciJob, "rust", "pin the actual upstream required-check name, not a UI step label");
  for (const override of [{ application: "other" }, { sha: "main" }, { runId: "1/../../x" }, { tag: "v01.0.0" }, { url: "https://evil.invalid" }]) assert.throws(() => validateRequest({ ...request, ...override }, registry));
  assert.throws(() => validateRequest(request, { schemaVersion: 1, sources: { senlun: { ...rule, allowPrerelease: false } } }));
});

test("canonical source migration preserves app identities and rejects the former signer", () => {
  assert.equal(rule.repository, "petauron/senlun");
  assert.equal(rule.image, "ghcr.io/petauron/senlun");
  assert.equal(rule.imageApp, "senlun");
  assert.equal(rule.artifactApp, "senlun-agent");
  const info = identity();
  info.run.repository.full_name = "petauron/pulse";
  info.run.head_repository.full_name = "petauron/pulse";
  assert.throws(() => verifyReleaseIdentity(request, rule, info), /identity mismatch/);
  const run = recoveryIdentity().run;
  const statements = recoveryStatements(run);
  const former = JSON.parse(JSON.stringify(statements).replaceAll("petauron/senlun", "petauron/pulse"));
  assert.throws(() => verifyRecoveryProvenance(former, request, rule, run), /does not bind/);
});

test("canonical versions correctly order prereleases, release and large numeric segments", () => {
  const values = ["0.1.0-alpha.4", "0.1.0-alpha.5", "0.1.0-alpha.10", "0.1.0-beta.1", "0.1.0-rc.1", "0.1.0", "0.2.0", "10.0.0"];
  values.forEach((value, index) => { assert.equal(compareVersions(value, value), 0); if (index) assert.equal(compareVersions(value, values[index - 1]), 1); });
  assert.equal(compareVersions("1.0.0-dev.12", "1.0.0-dev.2"), 1);
  assert.equal(compareVersions("1.0.0+build.1", "1.0.0"), 0);
  assert.throws(() => compareVersions("v1.0.0", "1.0.0"));
});

test("source SHA, trusted tag, protected main and successful publishing job are all required", () => {
  verifyReleaseIdentity(request, rule, identity());
  for (const mutate of [x => { x.tag = "b".repeat(40); }, x => { x.branch.protected = false; }, x => { x.comparison.status = "diverged"; }, x => { x.release.draft = true; }, x => { x.release.assets = undefined; }, x => { x.run.event = "pull_request"; }, x => { x.run.head_sha = "b".repeat(40); }, x => { x.run.repository.full_name = "untrusted/pulse"; }, x => { x.jobs[0].conclusion = "failure"; }, x => { x.jobs = []; }]) {
    const value = identity(); mutate(value); assert.throws(() => verifyReleaseIdentity(request, rule, value));
  }
  // A previous notify-only failure must remain independently retryable.
  const value = identity(); value.run.conclusion = "failure"; verifyReleaseIdentity(request, rule, value);
});

test("recovery requires opt-in policy, protected source/signer ancestry and completed successful gates", () => {
  verifyReleaseIdentity(request, rule, recoveryIdentity());
  assert.throws(() => verifyReleaseIdentity(request, { ...rule, recovery: undefined }, recoveryIdentity()), /not trusted/);
  for (const mutate of [
    x => { x.run.head_branch = request.tag; },
    x => { x.run.event = "pull_request_target"; },
    x => { x.run.status = "in_progress"; },
    x => { x.run.conclusion = "failure"; },
    x => { x.run.run_attempt = 0; },
    x => { x.run.head_sha = "main"; },
    x => { x.run.head_repository.full_name = "fork/pulse"; },
    x => { x.release.target_commitish = "main"; },
    x => { x.signerComparison.status = "diverged"; },
    x => { x.sourceToSigner.status = "behind"; },
    x => { x.jobs[1].conclusion = "skipped"; },
    x => { x.jobs.pop(); },
    x => { x.jobs.push({ ...x.jobs[1] }); },
    x => { x.branch.protected = false; },
  ]) {
    const info = recoveryIdentity(); mutate(info);
    assert.throws(() => verifyReleaseIdentity(request, rule, info));
  }
});

test("verified recovery statements bind source, signer, exact tag and latest publication attempt", () => {
  const run = recoveryIdentity().run;
  verifyRecoveryProvenance(recoveryStatements(run), request, rule, run);
  for (const mutate of [
    s => { s.predicateType = "untrusted"; },
    s => { s.predicate.buildDefinition.buildType = "custom"; },
    s => { s.predicate.buildDefinition.externalParameters.inputs.release_tag = "v0.1.0-alpha.6"; },
    s => { s.predicate.buildDefinition.externalParameters.workflow.ref = "refs/heads/feature"; },
    s => { s.predicate.buildDefinition.resolvedDependencies.pop(); },
    s => { s.predicate.buildDefinition.resolvedDependencies[0].digest.gitCommit = request.sha; },
    s => { s.predicate.buildDefinition.resolvedDependencies[1].digest.gitCommit = run.head_sha; },
    s => { s.predicate.buildDefinition.resolvedDependencies.push(s.predicate.buildDefinition.resolvedDependencies[1]); },
    s => { s.predicate.buildDefinition.internalParameters.github.repository_id = "1"; },
    s => { s.predicate.buildDefinition.internalParameters.github.runner_environment = "self-hosted"; },
    s => { s.predicate.runDetails.builder.id = "https://github.com/other/workflow"; },
    s => { s.predicate.runDetails.metadata.invocationId = `https://github.com/${rule.repository}/actions/runs/${run.id}/attempts/1`; },
  ]) {
    const results = recoveryStatements(run); mutate(results[0].verificationResult.statement);
    assert.throws(() => verifyRecoveryProvenance(results, request, rule, run), /does not bind/);
  }
  for (const results of [[], {}, null, [{ statement: recoveryStatements(run)[0].verificationResult.statement }]]) assert.throws(() => verifyRecoveryProvenance(results, request, rule, run));
});

test("checksum parser rejects duplicate, unsafe, and malformed names", () => {
  const line = `${"b".repeat(64)}  a.tar.gz`;
  assert.equal(parseChecksums(line).get("a.tar.gz"), "b".repeat(64));
  for (const value of [`${line}\n${line}`, `${"b".repeat(64)}  ../a`, "malformed", `${"b".repeat(64)}  sub/path`]) assert.throws(() => parseChecksums(value));
});

test("download origins, redirect credentials and streaming bounds fail closed", async () => {
  let calls = 0;
  const fetcher = async () => { calls++; return new Response("four"); };
  assert.equal((await fetchBounded("https://github.com/o/r", 4, {}, fetcher)).toString(), "four");
  await assert.rejects(fetchBounded("http://github.com/x", 4, {}, fetcher));
  await assert.rejects(fetchBounded("https://127.0.0.1/x", 4, {}, fetcher));
  await assert.rejects(fetchBounded("https://user:secret@github.com/x", 4, {}, fetcher));
  assert.equal(calls, 1);
  await assert.rejects(fetchBounded("https://github.com/x", 3, {}, fetcher), /byte limit/);
  await assert.rejects(fetchBounded("https://ghcr.io/v2/x", 4, { Authorization: "Bearer fixture" }, async () => new Response(null, { status: 302, headers: { location: "https://github.com/x" } })), /credential redirect/);
});

function releaseFixture(t) {
  const directory = mkdtempSync(path.join(tmpdir(), "catalog-release-test-"));
  t.after(() => rmSync(directory, { recursive: true, force: true }));
  const raw = new Map([...["x86_64", "aarch64"].map(arch => [`senlun-${request.tag}-linux-${arch}.tar.gz`, Buffer.from(`fixture-${arch}`)])]);
  raw.set("SHA256SUMS", Buffer.from([...raw].map(([name, bytes]) => `${sha256(bytes)}  ${name}`).join("\n")));
  const info = identity();
  info.release.assets = [...raw].map(([name, bytes]) => ({ name, size: bytes.length, state: "uploaded", digest: `sha256:${sha256(bytes)}`, browser_download_url: `https://github.com/${rule.repository}/releases/download/${request.tag}/${name}` }));
  const calls = [];
  const mirrored = [];
  const fixture = { directory, raw, info, calls, mirrored, rejectAttestation: false,
    index: { manifests: ["amd64", "arm64"].map(architecture => ({ platform: { os: "linux", architecture }, digest: `sha256:${"c".repeat(64)}` })) } };
  const run = (command, args) => {
    assert.equal(command, "gh"); calls.push(args);
    if (args[0] === "attestation") {
      if (fixture.rejectAttestation) throw new Error("fixture attestation rejected");
      return Buffer.from(args.includes("--format") ? JSON.stringify(fixture.statements ?? recoveryStatements(info.run)) : "");
    }
    const endpoint = args.at(-1);
    if (endpoint.includes('/contents/crates/senlun-agent?')) {
      return Buffer.from(JSON.stringify(fixture.independent ? [{ name: "package-native.sh", type: "file" }] : []));
    }
    if (endpoint.includes('/contents/')) {
      const version = fixture.agentVersion ?? "0.1.0-alpha.5";
      const text = endpoint.includes('version.txt') ? version + "\n" : JSON.stringify({ '.': '0.1.0-alpha.5', crates: version });
      return Buffer.from(JSON.stringify({ type: 'file', encoding: 'base64', size: Buffer.byteLength(text), content: Buffer.from(text).toString('base64') }));
    }
    if (endpoint.includes("/actions/workflows/")) {
      const sha = new URL(`https://fixture.invalid/${endpoint}`).searchParams.get("head_sha");
      const ci = { ...info.run, id: sha === request.sha ? 201 : 202, run_number: 10, event: "push", head_branch: "main", head_sha: sha, path: rule.recovery.ciWorkflow };
      fixture.mutateCI?.(ci);
      return Buffer.from(JSON.stringify([{ workflow_runs: [ci, { ...ci, run_number: 9, status: "completed", conclusion: "success" }] }]));
    }
    if (/\/actions\/runs\/20[12]\/jobs/.test(endpoint)) return Buffer.from(JSON.stringify([{ jobs: [{ name: "rust", status: "completed", conclusion: fixture.ciGate ?? "success" }] }]));
    if (endpoint.includes(`/compare/${info.run.head_sha}...main`) && info.run.event === "workflow_dispatch") return Buffer.from(JSON.stringify(info.signerComparison));
    if (endpoint.includes(`/compare/${request.sha}...${info.run.head_sha}`) && info.run.event === "workflow_dispatch") return Buffer.from(JSON.stringify(info.sourceToSigner));
    const tagSource = endpoint.includes("senlun-agent-v") ? fixture.agentTagSha ?? request.sha : request.sha;
    const data = endpoint.includes("/releases/") ? info.release : endpoint.includes("/jobs?") ? [{ jobs: info.jobs }] : endpoint.includes("/actions/runs/") ? info.run : endpoint.includes("/git/ref/") ? { object: { type: "commit", sha: tagSource } } : endpoint.includes("/compare/") ? info.comparison : info.branch;
    return Buffer.from(JSON.stringify(data));
  };
  const download = async url => url.includes("/token?") ? Buffer.from('{"token":"fixture"}') : url.includes("/manifests/") ? Buffer.from(JSON.stringify(fixture.index)) : raw.get(url.split("/").at(-1));
  const verifyMirrorFn = async (version, arch, digest, size) => { mirrored.push({ version, arch, digest, size }); };
  fixture.run = run;
  fixture.download = download;
  fixture.verify = opts => verifyRelease(request, registry, path.join(directory, "assets"), run, download, { verifyMirrorFn, ...opts });
  return fixture;
}

test("an independent Senlun release uses the Agent version and preserves it on Service-only updates", async t => {
  const fixture = releaseFixture(t);
  fixture.independent = true;
  fixture.agentVersion = "0.2.5";
  fixture.raw.delete("SHA256SUMS");
  for (const arch of ["amd64", "arm64"]) {
    fixture.raw.set(`senlun-agent-v0.2.5-linux-${arch}.tar.gz`, Buffer.from(`agent-${arch}`));
  }
  fixture.raw.set("SHA256SUMS", Buffer.from([...fixture.raw].map(([name, bytes]) => `${sha256(bytes)}  ${name}`).join("\n")));
  fixture.info.release.assets = [...fixture.raw].map(([name, bytes]) => ({
    name, size: bytes.length, state: "uploaded", digest: `sha256:${sha256(bytes)}`,
    browser_download_url: `https://github.com/${rule.repository}/releases/download/${request.tag}/${name}`,
  }));
  const verified = await fixture.verify();
  assert.equal(verified.independentAgent, true);
  assert.deepEqual(verified.artifacts.map(artifact => artifact.url), [
    "https://downloads.petauron.com/releases/senlun-agent/v0.2.5/senlun-agent-v0.2.5-linux-amd64.tar.gz",
    "https://downloads.petauron.com/releases/senlun-agent/v0.2.5/senlun-agent-v0.2.5-linux-arm64.tar.gz",
  ]);
  const catalog = JSON.parse(readFileSync(new URL("../catalog/catalog.json", import.meta.url)));
  catalog.apps.find(app => app.id === "senlun").version = "0.1.0-alpha.4";
  const next = applyRelease(catalog, verified, rule);
  const agent = next.apps.find(app => app.id === "senlun-agent");
  assert.equal(agent.runtime.version, 3);
  assert.equal(agent.runtime.nativeServices.package.bundle, "senlun-agent");
  assert.equal(agent.runtime.nativeServices.services[0].process.bundle, "senlun-agent");
  assert.ok(agent.artifacts.every(artifact => artifact.format === "tar.gz" && artifact.stripComponents === undefined));
  const serviceOnly = releaseFixture(t);
  serviceOnly.independent = true;
  serviceOnly.agentVersion = fixture.agentVersion;
  serviceOnly.agentTagSha = "b".repeat(40);
  const later = await serviceOnly.verify();
  assert.deepEqual(later.stagedFiles, []);
  assert.deepEqual(applyRelease(next, later, rule).apps.find(app => app.id === "senlun-agent"), agent);
});

test("release verification independently attests both archives and exact multiarch index", async t => {
  const fixture = releaseFixture(t);
  const verified = await fixture.verify();
  assert.equal(verified.artifacts.length, 2); assert.equal(verified.image, `ghcr.io/petauron/senlun@sha256:${sha256(Buffer.from(JSON.stringify(fixture.index)))}`);
  assert.equal(fixture.mirrored.length, 2);
  for (const artifact of verified.artifacts) {
    const archiveArch = artifact.architecture === "amd64" ? "x86_64" : "aarch64";
    assert.equal(artifact.url, `https://downloads.petauron.com/vastora/catalog/artifacts/senlun/v0.1.0-alpha.5/senlun-v0.1.0-alpha.5-linux-${archiveArch}.tar.gz`);
  }
  const attestations = fixture.calls.filter(args => args[0] === "attestation");
  assert.equal(attestations.length, 3);
  for (const args of attestations) {
    assert.equal(args[args.indexOf("--repo") + 1], "petauron/senlun");
    assert.equal(args[args.indexOf("--signer-workflow") + 1], "petauron/senlun/.github/workflows/release.yml");
  }
  for (const args of attestations) { assert.ok(args.includes("--source-digest")); assert.ok(args.includes(request.sha)); assert.ok(args.includes("--signer-digest")); assert.ok(args.includes(`refs/tags/${request.tag}`)); assert.ok(args.includes("--deny-self-hosted-runners")); }
});

test("recovery attests every archive and image against workflow SHA and independently checks both CI commits", async t => {
  const fixture = releaseFixture(t);
  const assets = fixture.info.release.assets;
  Object.assign(fixture.info, recoveryIdentity());
  fixture.info.release.assets = assets;
  const verified = await fixture.verify();
  assert.equal(verified.artifacts.length, 2);
  const checks = fixture.calls.filter(args => args[0] === "attestation");
  assert.equal(checks.length, 3);
  for (const args of checks) {
    assert.equal(args[args.indexOf("--source-digest") + 1], fixture.info.run.head_sha);
    assert.equal(args[args.indexOf("--signer-digest") + 1], fixture.info.run.head_sha);
    assert.ok(args.includes("refs/heads/main"));
    assert.ok(args.includes("json"));
  }
  const ciQueries = fixture.calls.filter(args => args.at(-1).includes("/actions/workflows/"));
  assert.equal(ciQueries.length, 2);
  for (const sha of [request.sha, fixture.info.run.head_sha]) assert.ok(ciQueries.some(args => args.at(-1).includes(`head_sha=${sha}`)));
});

test("recovery rejects unverified CI or provenance before returning an update candidate", async t => {
  for (const [name, mutate] of [
    ["latest CI failed despite older success", f => { f.mutateCI = ci => { ci.conclusion = "failure"; }; }],
    ["wrong CI source SHA", f => { f.mutateCI = ci => { ci.head_sha = "c".repeat(40); }; }],
    ["wrong CI event", f => { f.mutateCI = ci => { ci.event = "workflow_dispatch"; }; }],
    ["skipped required gate", f => { f.ciGate = "skipped"; }],
    ["no verified statements", f => { f.statements = []; }],
    ["signature rejection", f => { f.rejectAttestation = true; }],
  ]) await t.test(name, async t => {
    const f = releaseFixture(t);
    const assets = f.info.release.assets;
    Object.assign(f.info, recoveryIdentity()); f.info.release.assets = assets;
    mutate(f);
    await assert.rejects(f.verify());
  });
});

test("same-workflow main releases pin all attestations to main and exact source SHA", async t => {
  const fixture = releaseFixture(t);
  fixture.info.run.head_branch = "main";
  await fixture.verify();
  const attestations = fixture.calls.filter(args => args[0] === "attestation");
  assert.equal(attestations.length, 3);
  for (const args of attestations) {
    assert.ok(args.includes("refs/heads/main"));
    assert.equal(args[args.indexOf("--source-digest") + 1], request.sha);
    assert.equal(args[args.indexOf("--signer-digest") + 1], request.sha);
  }
});

test("untrusted or absent release refs fail closed", () => {
  for (const head_branch of [undefined, "feature/release", "v9.9.9", "refs/heads/main"]) {
    const value = identity();
    value.run.head_branch = head_branch;
    assert.throws(() => verifyReleaseIdentity(request, rule, value), /source ref/);
  }
});

test("incomplete or unverified Pulse releases never produce an update candidate", async t => {
  const archive = `senlun-${request.tag}-linux-aarch64.tar.gz`;
  const scenarios = [
    ["missing arm64 archive", f => { f.info.release.assets = f.info.release.assets.filter(a => a.name !== archive); }, /absent or invalid/],
    ["archive upload unfinished", f => { f.info.release.assets.find(a => a.name === archive).state = "new"; }, /absent or invalid/],
    ["duplicate archive", f => { f.info.release.assets.push({ ...f.info.release.assets.find(a => a.name === archive) }); }, /absent or invalid/],
    ["changed archive bytes", f => { const bytes = Buffer.from(f.raw.get(archive)); bytes[0] ^= 1; f.raw.set(archive, bytes); }, /digest mismatch/],
    ["wrong checksum", f => {
      const bytes = Buffer.from(f.raw.get("SHA256SUMS").toString().replace(sha256(f.raw.get(archive)), "0".repeat(64)));
      f.raw.set("SHA256SUMS", bytes);
      f.info.release.assets.find(a => a.name === "SHA256SUMS").digest = `sha256:${sha256(bytes)}`;
    }, /checksum mismatch/],
    ["unapproved download URL", f => { f.info.release.assets.find(a => a.name === archive).browser_download_url = "https://example.invalid/archive"; }, /Unexpected release download URL/],
    ["attestation failure", f => { f.rejectAttestation = true; }, /attestation rejected/],
    ["missing arm64 image", f => { f.index.manifests.pop(); }, /Multiarchitecture image is incomplete/],
    ["wrong image platform", f => { f.index.manifests[1].platform.os = "windows"; }, /Multiarchitecture image is incomplete/],
    ["ambiguous image platform", f => { f.index.manifests.push({ ...f.index.manifests[1] }); }, /Multiarchitecture image is incomplete/],
  ];
  for (const [name, mutate, expected] of scenarios) {
    await t.test(name, async t => {
      const fixture = releaseFixture(t);
      mutate(fixture);
      await assert.rejects(fixture.verify(), expected);
    });
  }
});

test("updates only declared artifact coordinates, preserves recipe revisions and rejects rollback/mutation", () => {
  const input = { schemaVersion: 4, apps: [{ id: "senlun", version: "0.1.0-alpha.4", packageRevision: 3, images: [{ name: "senlun", reference: "old" }] }, { id: "senlun-agent", version: "0.1.0-alpha.4", packageRevision: 2, artifacts: [{ name: "senlun-agent", operatingSystem: "linux", architecture: "amd64", format: "tar.gz", stripComponents: 1, url: "old", sha256: "old" }] }] };
  const verified = { version: "0.1.0-alpha.5", agentVersion: "0.1.0-alpha.5", image: "new", artifacts: [{ name: "senlun-agent", operatingSystem: "linux", architecture: "amd64", url: "new", sha256: "new" }] };
  const next = applyRelease(input, verified, rule);
  assert.equal(next.apps[0].packageRevision, 3); assert.equal(next.apps[1].artifacts[0].stripComponents, 1); assert.equal(input.apps[0].version, "0.1.0-alpha.4");
  assert.deepEqual(applyRelease(next, verified, rule), next);
  assert.throws(() => applyRelease(next, { ...verified, version: "0.1.0-alpha.4" }, rule), /rollback/);
  assert.throws(() => applyRelease(next, { ...verified, image: "changed" }, rule), /immutable/);
});

test("one verified release updates both production Senlun recipes without changing configuration", async t => {
  const fixture = releaseFixture(t);
  const verified = await fixture.verify();
  const input = JSON.parse(readFileSync(new URL("../catalog/catalog.json", import.meta.url)));
  for (const app of input.apps) if (app.id === rule.imageApp || app.id === rule.artifactApp) app.version = "0.1.0-alpha.4";
  const original = structuredClone(input);
  const next = applyRelease(input, verified, rule);
  for (const app of next.apps) {
    const previous = original.apps.find(item => item.id === app.id);
    if (app.id === rule.imageApp || app.id === rule.artifactApp) {
      assert.equal(app.version, verified.version);
      app.version = previous.version;
      if (app.id === rule.imageApp) {
        assert.equal(app.images.find(item => item.name === rule.imageName).reference, verified.image);
        app.images = previous.images;
      } else {
        assert.deepEqual(app.artifacts.map(({ architecture, url, sha256 }) => ({ architecture, url, sha256 })), verified.artifacts.map(({ architecture, url, sha256 }) => ({ architecture, url, sha256 })));
        app.artifacts = app.artifacts.map(artifact => {
          const old = previous.artifacts.find(item => item.architecture === artifact.architecture);
          return { ...artifact, url: old.url, sha256: old.sha256 };
        });
      }
    }
    assert.deepEqual(app, previous);
  }
  assert.deepEqual(input, original);
});

function glivelaFixture(t, { split = false } = {}) {
  const directory = mkdtempSync(path.join(tmpdir(), "catalog-glivela-test-"));
  t.after(() => rmSync(directory, { recursive: true, force: true }));
  const glivelaRule = registry.sources.glivela;
  const gRequest = { application: "glivela", runId: "555", sha: "d".repeat(40), tag: "v0.2.0" };
  const iperfBytes = { amd64: Buffer.from("iperf-amd64"), arm64: Buffer.from("iperf-arm64") };
  const xrayBytes = { amd64: Buffer.from("xray-amd64"), arm64: Buffer.from("xray-arm64") };
  const testRegistry = structuredClone(registry);
  testRegistry.sources.glivela.iperf3.digests = {
    amd64: sha256(iperfBytes.amd64),
    arm64: sha256(iperfBytes.arm64),
  };
  const index = { manifests: ["amd64", "arm64"].map(architecture => ({ platform: { os: "linux", architecture }, digest: `sha256:${"e".repeat(64)}` })) };
  const manifestBytes = Buffer.from(JSON.stringify(index));
  const imageRef = `ghcr.io/petauron/glivela@sha256:${sha256(manifestBytes)}`;
  const uiDigests = { "glivela-ui.js": "1".repeat(64), "glivela-ui.css": "2".repeat(64) };
  const assets = new Map([
    ["glivela-0.2.0-linux-amd64.tar.gz", Buffer.from("bundle-amd64")],
    ["glivela-0.2.0-linux-arm64.tar.gz", Buffer.from("bundle-arm64")],
    ["glivela-controller-image.json", Buffer.from(JSON.stringify({ version: "0.2.0", commit: gRequest.sha, reference: imageRef, platforms: ["linux/amd64", "linux/arm64"] }))],
  ]);
  if (split) {
    for (const arch of ["amd64", "arm64"]) {
      assets.delete(`glivela-0.2.0-linux-${arch}.tar.gz`);
      for (const name of [`glivela-agent-v0.2.0-linux-${arch}.tar.gz`, `xray-v26.11.9-linux-${arch}.tar.gz`, `iperf3-v3.22-linux-${arch}.tar.gz`]) {
        assets.set(name, Buffer.from("archive-" + name));
      }
    }
  }
  const sumsText = [...assets].map(([name, bytes]) => `${sha256(bytes)}  ${name.endsWith(".tar.gz") ? "./" : ""}${name}`).join("\n");
  assets.set("SHA256SUMS", Buffer.from(`${sumsText}\n`));
  const assetList = [...assets].map(([name, bytes], idx) => ({
    id: idx + 1,
    name,
    size: bytes.length,
    state: "uploaded",
    digest: `sha256:${sha256(bytes)}`,
    browser_download_url: `https://github.com/petauron/glivela/releases/download/v0.2.0/${name}`,
  }));
  const runtimeByArch = Object.fromEntries(["amd64", "arm64"].map(arch => [arch, {
    hostTCPBudget: "vastora-v1",
    version: "0.2.0",
    commit: gRequest.sha,
    os: "linux",
    architecture: arch,
    iperf3: { version: "3.22", sha256: sha256(iperfBytes[arch]) },
    ui: { ...uiDigests },
    ...(split ? { nodeHost: "v1", xray: { version: "26.11.9", sha256: sha256(xrayBytes[arch]), sourceArchiveSHA256: "a".repeat(64) } } : {}),
  }]));
  const calls = [];
  const mirrored = [];
  const fixture = {
    directory,
    gRequest,
    testRegistry,
    glivelaRule,
    imageRef,
    uiDigests,
    assets,
    assetList,
    runtimeByArch,
    calls,
    mirrored,
    ciGate: "success",
    rejectAttestation: false,
    release: {
      tag_name: "v0.2.0",
      draft: false,
      prerelease: false,
      published_at: "2026-11-23T08:00:00Z",
      target_commitish: gRequest.sha,
      assets: assetList,
    },
    runObj: {
      id: 555,
      head_sha: gRequest.sha,
      head_branch: "main",
      path: glivelaRule.workflow,
      event: "push",
      head_repository: { full_name: glivelaRule.repository },
      repository: { full_name: glivelaRule.repository },
      status: "in_progress",
      conclusion: null,
    },
  };
  const run = (command, args) => {
    calls.push([command, ...args]);
    if (command === "tar") {
      const arch = args[1].includes("arm64") ? "arm64" : "amd64";
      if (args[0] === "-tzf") {
        if (!split) return Buffer.from("LICENSE.glivela\nLICENSE.iperf3\nglivela\niperf3\nruntime.json\nxray\n");
        const file = path.basename(args[1]);
        if (file.startsWith("xray-")) return Buffer.from("LICENSE.xray\nmanifest.json\nxray\n");
        if (file.startsWith("iperf3-")) return Buffer.from("LICENSE.iperf3\niperf3\nmanifest.json\n");
        return Buffer.from("LICENSE.glivela\nglivela\nglivela-ui.css\nglivela-ui.js\nmanifest.json\nruntime.json\n");
      }
      if (args[0] === "-xOzf" && args[2] === "xray" && split) return xrayBytes[arch];
      if (args[0] === "-xOzf" && args[2] === "iperf3") return iperfBytes[arch];
      if (args[0] === "-xOzf" && args[2] === "runtime.json") return Buffer.from(JSON.stringify(fixture.runtimeByArch[arch]));
      throw new Error(`unexpected tar ${args.join(" ")}`);
    }
    assert.equal(command, "gh");
    if (args[0] === "attestation") {
      if (fixture.rejectAttestation) throw new Error("glivela attestation rejected");
      return Buffer.from("");
    }
    const endpoint = args.at(-1);
    if (endpoint.includes("/releases/assets/")) {
      const id = Number(endpoint.split("/").at(-1));
      const item = fixture.assetList.find(a => a.id === id);
      return fixture.assets.get(item.name);
    }
    if (endpoint.includes("/contents/.release-please-manifest.json")) {
      const text = JSON.stringify({ ".": "0.2.0" });
      return Buffer.from(JSON.stringify({ type: "file", encoding: "base64", size: Buffer.byteLength(text), content: Buffer.from(text).toString("base64") }));
    }
    if (endpoint.includes("/contents/ui/package.json")) {
      const text = JSON.stringify({ version: "0.2.0" });
      return Buffer.from(JSON.stringify({ type: "file", encoding: "base64", size: Buffer.byteLength(text), content: Buffer.from(text).toString("base64") }));
    }
    if (endpoint.includes("/actions/workflows/ci.yml/runs")) {
      return Buffer.from(JSON.stringify([{ workflow_runs: [{
        id: 777,
        run_number: 80,
        event: "push",
        head_branch: "main",
        head_sha: gRequest.sha,
        path: glivelaRule.ciWorkflow,
        repository: { full_name: glivelaRule.repository },
        head_repository: { full_name: glivelaRule.repository },
        status: "completed",
        conclusion: "success",
      }] }]));
    }
    if (endpoint.includes("/actions/runs/777/jobs")) {
      return Buffer.from(JSON.stringify([{ jobs: [{ name: glivelaRule.ciJob, status: "completed", conclusion: fixture.ciGate }] }]));
    }
    if (endpoint.includes("/actions/runs/555/jobs")) {
      return Buffer.from(JSON.stringify([{ jobs: [{ name: glivelaRule.publishJob, status: "completed", conclusion: "success" }] }]));
    }
    if (endpoint.includes("/actions/runs/555")) return Buffer.from(JSON.stringify(fixture.runObj));
    if (endpoint.includes("/releases/tags/")) return Buffer.from(JSON.stringify(fixture.release));
    if (endpoint.includes("/git/ref/tags/")) return Buffer.from(JSON.stringify({ object: { type: "commit", sha: gRequest.sha } }));
    if (endpoint.includes("/compare/")) return Buffer.from(JSON.stringify({ status: "identical" }));
    if (endpoint.includes("/branches/main")) return Buffer.from(JSON.stringify({ protected: true }));
    throw new Error(`unexpected gh endpoint ${endpoint}`);
  };
  const download = async url => url.includes("/token?") ? Buffer.from('{"token":"fixture"}') : manifestBytes;
  const verifyMirrorFn = async (version, arch, digest, size) => { mirrored.push({ version, arch, digest, size }); };
  fixture.run = run;
  fixture.download = download;
  fixture.verify = opts => verifyRelease(gRequest, testRegistry, path.join(directory, "assets"), run, download, { verifyMirrorFn, ...opts });
  return fixture;
}

test("glivela release verification attests image, metadata and archives, checks iperf3/UI/CI, and updates both canonical recipes", async t => {
  assert.equal(registry.sources.glivela.iperf3.digests.amd64, "ef4c89f3fc01c56cf00d34b900024c74f68e540dab452eef4fd902544d9c1c64");
  assert.equal(registry.sources.glivela.iperf3.digests.arm64, "34364466812357fe021a8647cb433c8006b0360e3b690ecda470a979a2601031");
  const fixture = glivelaFixture(t);
  fixture.runtimeByArch.amd64.nodeHost = "v1";
  fixture.runtimeByArch.arm64.nodeHost = "v1";
  assert.equal(validateRequest(fixture.gRequest, registry), registry.sources.glivela);
  const verified = await fixture.verify();
  assert.equal(verified.version, "0.2.0");
  assert.equal(verified.image, fixture.imageRef);
  assert.deepEqual(verified.ui, fixture.uiDigests);
  assert.equal(verified.artifacts.length, 2);
  assert.equal(fixture.mirrored.length, 2);
  const attestations = fixture.calls.filter(args => args[0] === "gh" && args[1] === "attestation");
  assert.equal(attestations.length, 4, "must attest image json, OCI image, and both native archives");
  for (const args of attestations) {
    assert.equal(args[args.indexOf("--repo") + 1], "petauron/glivela");
    assert.equal(args[args.indexOf("--signer-workflow") + 1], "petauron/glivela/.github/workflows/release-please.yml");
    assert.equal(args[args.indexOf("--source-digest") + 1], fixture.gRequest.sha);
    assert.ok(args.includes("refs/heads/main"));
    assert.ok(args.includes("--deny-self-hosted-runners"));
  }
  const input = JSON.parse(readFileSync(new URL("../catalog/catalog.json", import.meta.url)));
  const original = structuredClone(input);
  const next = applyRelease(input, verified, registry.sources.glivela);
  for (const id of ["glivela", "glivela-agent"]) {
    const app = next.apps.find(item => item.id === id);
    const prev = original.apps.find(item => item.id === id);
    assert.equal(app.version, "0.2.0");
    assert.equal(app.packageRevision, prev.packageRevision);
    assert.deepEqual(app.runtime, prev.runtime);
    if (id === "glivela") {
      assert.equal(app.images.find(img => img.name === "controller").reference, fixture.imageRef);
    } else {
      assert.equal(app.artifacts.length, 2);
      for (const art of app.artifacts) {
        assert.equal(art.url, `https://downloads.petauron.com/vastora/catalog/artifacts/glivela/v0.2.0/glivela-0.2.0-linux-${art.architecture}.tar.gz`);
      }
    }
  }
  assert.throws(
    () => validateRequest(fixture.gRequest, { schemaVersion: 1, sources: { glivela: { ...registry.sources.glivela, recovery: { verifyJob: "v", ciWorkflow: ".github/workflows/ci.yml", ciJob: "CI / gate" } } } }),
    /Recovery workflow_dispatch is not supported/,
  );
  assert.deepEqual(input, original);
  assert.deepEqual(applyRelease(next, verified, registry.sources.glivela), next);
  assert.throws(() => applyRelease(next, { ...verified, version: "0.1.1" }, registry.sources.glivela), /rollback/);
});

test("glivela release verification fails closed on CI gate, attestation, TCP budget, or UI digest mismatch", async t => {
  for (const [name, mutate, expected] of [
    ["CI gate skipped", f => { f.ciGate = "skipped"; }, /CI gate/],
    ["attestation rejected", f => { f.rejectAttestation = true; }, /attestation rejected/],
    ["hostTCPBudget changed", f => { f.runtimeByArch.amd64.hostTCPBudget = "other"; }, /runtime metadata/],
    ["only one architecture supports the unified host", f => { f.runtimeByArch.amd64.nodeHost = "v1"; }, /agree on the supported Glivela node host/],
    ["amd64/arm64 UI digests disagree", f => { f.runtimeByArch.arm64.ui["glivela-ui.js"] = "9".repeat(64); }, /disagree on UI digests/],
  ]) {
    await t.test(name, async t => {
      const f = glivelaFixture(t);
      mutate(f);
      await assert.rejects(f.verify(), expected);
    });
  }
});

test("unified Glivela recipe is materialized only from attested supporting bundles", async t => {
  const fixture = glivelaFixture(t);
  fixture.runtimeByArch.amd64.nodeHost = "v1";
  fixture.runtimeByArch.arm64.nodeHost = "v1";
  const verified = await fixture.verify();
  const reviewed = JSON.parse(readFileSync(new URL("../catalog/catalog.json", import.meta.url)));
  const rule = registry.sources.glivela;
  const active = applyRelease(reviewed, verified, rule);
  const agent = active.apps.find(app => app.id === "glivela-agent");
  assert.ok(agent);
  assert.equal(agent.version, verified.version);
  assert.deepEqual(agent.config.map(field => field.key), ["controller_url", "network_interface", "ca_pem", "backend_port"]);
  const backendPort = agent.config.find(field => field.key === "backend_port");
  assert.equal(backendPort.type, "integer");
  assert.equal(backendPort.required, false);
  assert.equal(backendPort.secret, false);
  assert.deepEqual(agent.services, [{ name: "proxy", protocol: "tcp", proxyProtocol: "v2", containerPort: 10443, hostPortField: "backend_port" }]);
  const manager = agent.runtime.nativeServices.services.find(service => service.name === "node").process;
  assert.deepEqual(manager.credentials, { ca: "ca_pem" });
  const bootstrap = manager.configFiles.find(file => file.path === "node.json").values;
  assert.equal(bootstrap.mode.literal, "node-host");
  for (const role of [bootstrap.entryNode.object, bootstrap.landingNode.object]) {
    assert.equal(role.certificate, undefined);
    assert.equal(role.key, undefined);
  }
  assert.deepEqual(mergeReviewedRecipes(reviewed, active).apps.find(app => app.id === agent.id), agent);
  const withRetiredHost = structuredClone(active);
  for (const retiredId of ["glivela-host", "glivela-entry", "glivela-node", "glivela-dual"]) {
    withRetiredHost.apps.push({ ...structuredClone(agent), id: retiredId });
  }
  const mergedWithoutRetired = mergeReviewedRecipes(reviewed, withRetiredHost);
  for (const retiredId of ["glivela-host", "glivela-entry", "glivela-node", "glivela-dual"]) {
    assert.equal(mergedWithoutRetired.apps.find(app => app.id === retiredId), undefined);
  }
  assert.deepEqual(applyRelease(active, verified, rule), active);
  assert.throws(() => applyRelease(active, { ...verified, nodeHost: undefined }, rule), /cannot use a release/);
});

test("resolveGlivelaUIRevision resolves exact protected-main commit and fails closed on draft or version mismatch", () => {
  const glivelaRule = registry.sources.glivela;
  const sha = "f".repeat(40);
  const apiMap = (overrides = {}) => (command, args) => {
    assert.equal(command, "gh");
    const ep = args.at(-1);
    if (ep.includes("/releases/tags/v0.2.0")) return Buffer.from(JSON.stringify({ tag_name: "v0.2.0", draft: false, prerelease: false, published_at: "2026-11-23T08:00:00Z", target_commitish: sha, ...overrides.release }));
    if (ep.includes("/git/ref/tags/v0.2.0")) return Buffer.from(JSON.stringify({ object: { type: "commit", sha: overrides.tagSha ?? sha } }));
    if (ep.includes("/branches/main")) return Buffer.from(JSON.stringify({ protected: overrides.protected ?? true }));
    if (ep.includes("/compare/")) return Buffer.from(JSON.stringify({ status: overrides.status ?? "ahead" }));
    if (ep.includes("/contents/ui/package.json")) {
      const text = JSON.stringify({ version: overrides.uiVersion ?? "0.2.0" });
      return Buffer.from(JSON.stringify({ type: "file", encoding: "base64", size: Buffer.byteLength(text), content: Buffer.from(text).toString("base64") }));
    }
    throw new Error(`unexpected ${ep}`);
  };
  assert.equal(resolveGlivelaUIRevision("0.2.0", glivelaRule, apiMap()), sha);
  assert.throws(() => resolveGlivelaUIRevision("0.2.0", glivelaRule, apiMap({ release: { draft: true } })), /not published/);
  assert.throws(() => resolveGlivelaUIRevision("0.2.0", glivelaRule, apiMap({ protected: false })), /protected main/);
  assert.throws(() => resolveGlivelaUIRevision("0.2.0", glivelaRule, apiMap({ uiVersion: "0.1.1" })), /package version differs/);
});

test("stageGlivelaNative refuses non-protected environments before calling GitHub", async () => {
  let called = false;
  await assert.rejects(
    stageGlivelaNative({
      env: { CATALOG_PRODUCTION_ENABLED: "false", GITHUB_REPOSITORY: "petauron/catalog", GITHUB_REF: "refs/heads/main", GITHUB_SHA: "a".repeat(40), RUNNER_TEMP: "/tmp" },
      staging: "/tmp/glivela-native-mirror",
      run: () => { called = true; return Buffer.from("{}"); },
    }),
    /protected official publication job/,
  );
  assert.equal(called, false);
});

test("stageSenlunNative refuses non-protected environments and stages verified native bundles with product metadata", async t => {
  let called = false;
  await assert.rejects(
    stageSenlunNative({
      env: { CATALOG_PRODUCTION_ENABLED: "false", GITHUB_REPOSITORY: "petauron/catalog", GITHUB_REF: "refs/heads/main", GITHUB_SHA: "a".repeat(40), RUNNER_TEMP: "/tmp" },
      staging: "/tmp/senlun-native-mirror",
      run: () => { called = true; return Buffer.from("{}"); },
    }),
    /protected official publication job/,
  );
  assert.equal(called, false);
  const fixture = releaseFixture(t);
  const staging = path.join(fixture.directory, "senlun-native-mirror");
  const staged = await stageSenlunNative({
    env: {
      CATALOG_PRODUCTION_ENABLED: "true",
      GITHUB_REPOSITORY: "petauron/catalog",
      GITHUB_REF: "refs/heads/main",
      GITHUB_SHA: "e".repeat(40),
      RUNNER_TEMP: fixture.directory,
      CATALOG_SOURCE_TAG: request.tag,
      CATALOG_SOURCE_SHA: request.sha,
      CATALOG_SOURCE_RUN_ID: request.runId,
    },
    staging,
    run: fixture.run,
    download: fixture.download,
  });
  assert.equal(fixture.mirrored.length, 0);
  assert.equal(staged.product, "senlun");
  assert.equal(staged.version, "0.1.0-alpha.5");
  assert.equal(staged.artifacts.length, 2);
  const plan = JSON.parse(readFileSync(path.join(staging, "mirror.json"), "utf8"));
  assert.deepEqual(plan, staged);
  for (const item of plan.artifacts) {
    assert.deepEqual(readFileSync(path.join(staging, item.name)), fixture.raw.get(item.name));
  }
});

test("static Daylight release produces a zero-service content-only recipe without Caddy", () => {
  const reviewed = JSON.parse(readFileSync(new URL("../catalog/catalog.json", import.meta.url)));
  const rule = JSON.parse(readFileSync(new URL("../catalog/sources.json", import.meta.url))).sources.daylight;
  const old = reviewed.apps.find(app => app.id === "daylight");
  const version = old.version.split(".").map((part, index) => index === 0 ? Number(part) + 1 : 0).join(".");
  const artifacts = ["amd64", "arm64"].map(architecture => ({
    name: "daylight", architecture, operatingSystem: "linux", format: "tar.gz",
    url: `https://downloads.example.invalid/daylight-v${version}.tar.gz`, sha256: "a".repeat(64),
  }));
  const candidate = { version, artifacts };
  const result = applyRelease(reviewed, candidate, rule);
  const next = result.apps.find(app => app.id === "daylight");
  const bundle = next.runtime.nativeServices;
  assert.equal(old.runtime.version, 3);
  assert.equal(next.runtime.version, 3);
  assert.ok(next.runtime.requiredCapabilities.includes("shared-caddy-files"));
  assert.ok(next.runtime.requiredCapabilities.includes("native-packages"));
  assert.equal(next.runtime.storage, undefined);
  assert.deepEqual(bundle.users, []);
  assert.deepEqual(bundle.services, []);
  assert.deepEqual(bundle.package, { artifact: "daylight", bundle: "site" });
  assert.deepEqual(next.artifacts, artifacts);
  assert.deepEqual(applyRelease(result, candidate, rule), result);
  assert.deepEqual(mergeReviewedRecipes(reviewed, result).apps.find(app => app.id === "daylight"), next);
});

test("multi-site Sites release verifies sites.json and tree and produces a zero-service content-only recipe", async t => {
  const sitesRule = registry.sources.sites;
  const sha = "c".repeat(40);
  const prHead = "d".repeat(40);
  const req = { application: "sites", runId: "456", sha, tag: "v0.1.0" };
  assert.equal(validateRequest(req, registry), sitesRule);

  const stage = mkdtempSync(path.join(tmpdir(), "sites-release-test-"));
  t.after(() => rmSync(stage, { recursive: true, force: true }));
  const sitesJSON = JSON.stringify({
    schemaVersion: 1,
    defaultSite: "sugar-glider",
    sites: [
      {
        id: "sugar-glider",
        name: { en: "Sugar Glider Club", "zh-CN": "蜜袋鼯俱乐部" },
        description: { en: "Bilingual guide.", "zh-CN": "双语科普站。" },
        entry: "index.html",
      },
      {
        id: "studio",
        name: { en: "Studio", "zh-CN": "工作室" },
        description: { en: "Studio landing page.", "zh-CN": "工作室主页。" },
        entry: "index.html",
      },
    ],
  }, null, 2) + "\n";
  const files = {
    "LICENSE": "Apache-2.0\n",
    "README.md": "# Sites\n",
    "sites.json": sitesJSON,
    "sites/sugar-glider/index.html": "<!doctype html><h1>Sugar Glider</h1>\n",
    "sites/studio/index.html": "<!doctype html><h1>Studio</h1>\n",
    "sites/studio/assets/style.css": "body{margin:0}\n",
  };
  const manifest = {
    files: Object.entries(files).sort(([a], [b]) => a.localeCompare(b)).map(([filePath, text]) => ({
      path: filePath,
      sha256: sha256(Buffer.from(text)),
      executable: false,
    })),
  };
  const srcDir = path.join(stage, "src");
  mkdirSync(srcDir, { recursive: true });
  for (const [rel, text] of Object.entries({ ...files, "manifest.json": JSON.stringify(manifest) })) {
    const full = path.join(srcDir, rel);
    mkdirSync(path.dirname(full), { recursive: true });
    writeFileSync(full, text, { mode: 0o644 });
  }
  const archiveName = "sites-v0.1.0.tar.gz";
  const archivePath = path.join(stage, archiveName);
  execFileSync("tar", ["-czf", archivePath, "-C", srcDir, ...Object.keys(files).sort(), "manifest.json"]);
  const archiveBytes = readFileSync(archivePath);
  const archiveDigest = sha256(archiveBytes);
  const releaseJSONBytes = Buffer.from(JSON.stringify({ version: "0.1.0", archives: { [archiveName]: archiveDigest } }) + "\n");
  const sumsBytes = Buffer.from(`${archiveDigest}  ${archiveName}\n`);

  const blobSHA = text => {
    const raw = Buffer.from(text);
    return createHash("sha1").update(`blob ${raw.length}\0`).update(raw).digest("hex");
  };
  const treeSHA = "e".repeat(40);
  const makeTree = extraEntries => [
    { path: "sites.json", type: "blob", mode: "100644", sha: blobSHA(sitesJSON), size: Buffer.byteLength(sitesJSON) },
    { path: "sites", type: "tree", mode: "040000", sha: "f".repeat(40) },
    { path: "sites/sugar-glider", type: "tree", mode: "040000", sha: "f".repeat(40) },
    { path: "sites/studio", type: "tree", mode: "040000", sha: "f".repeat(40) },
    ...Object.entries(files)
      .filter(([name]) => name.startsWith("sites/"))
      .map(([name, text]) => ({ path: name, type: "blob", mode: "100644", sha: blobSHA(text), size: Buffer.byteLength(text) })),
    ...extraEntries,
  ];
  const makeRun = (extraTree = []) => (cmd, args) => {
    if (cmd === "tar") return execFileSync(cmd, args);
    assert.equal(cmd, "gh");
    const endpoint = args.at(-1);
    const encodedContent = text => Buffer.from(JSON.stringify({
      type: "file", encoding: "base64", size: Buffer.byteLength(text), content: Buffer.from(text).toString("base64"),
    }));
    if (endpoint === "repos/petauron/sites/releases/tags/v0.1.0") {
      return Buffer.from(JSON.stringify({
        tag_name: "v0.1.0", draft: false, published_at: "2026-12-03T00:00:00Z", prerelease: false,
        target_commitish: sha, author: { login: "github-actions[bot]" },
        assets: [
          { id: 1, name: archiveName, state: "uploaded", size: archiveBytes.length, digest: `sha256:${archiveDigest}`, browser_download_url: `https://github.com/petauron/sites/releases/download/v0.1.0/${archiveName}` },
          { id: 2, name: "release.json", state: "uploaded", size: releaseJSONBytes.length, digest: `sha256:${sha256(releaseJSONBytes)}`, browser_download_url: "https://github.com/petauron/sites/releases/download/v0.1.0/release.json" },
          { id: 3, name: "SHA256SUMS", state: "uploaded", size: sumsBytes.length, digest: `sha256:${sha256(sumsBytes)}`, browser_download_url: "https://github.com/petauron/sites/releases/download/v0.1.0/SHA256SUMS" },
        ],
      }));
    }
    if (endpoint === "repos/petauron/sites/actions/runs/456") {
      return Buffer.from(JSON.stringify({
        id: 456, head_sha: sha, head_branch: "main", path: ".github/workflows/release.yml", event: "push",
        repository: { full_name: "petauron/sites" }, head_repository: { full_name: "petauron/sites" }, status: "completed", conclusion: "success",
      }));
    }
    if (endpoint === "repos/petauron/sites/actions/runs/456/jobs?filter=latest&per_page=100") {
      return Buffer.from(JSON.stringify([{ jobs: [{ name: "publish", status: "completed", conclusion: "success" }] }]));
    }
    if (endpoint === "repos/petauron/sites/git/ref/tags/v0.1.0") return Buffer.from(JSON.stringify({ object: { type: "commit", sha } }));
    if (endpoint === `repos/petauron/sites/compare/${sha}...main`) return Buffer.from(JSON.stringify({ status: "identical" }));
    if (endpoint === "repos/petauron/sites/branches/main") return Buffer.from(JSON.stringify({ protected: true }));
    if (endpoint === `repos/petauron/sites/commits/${sha}/pulls?per_page=100`) {
      return Buffer.from(JSON.stringify([[{
        merged_at: "2026-12-03T00:00:00Z", merge_commit_sha: sha,
        base: { ref: "main", repo: { full_name: "petauron/sites" } },
        head: { sha: prHead, repo: { full_name: "petauron/sites" } },
      }]]));
    }
    if (endpoint === `repos/petauron/sites/actions/workflows/ci.yml/runs?event=pull_request&head_sha=${prHead}&per_page=100`) {
      return Buffer.from(JSON.stringify([{ workflow_runs: [{
        id: 789, run_number: 1, head_sha: prHead, path: ".github/workflows/ci.yml", event: "pull_request",
        repository: { full_name: "petauron/sites" }, head_repository: { full_name: "petauron/sites" }, status: "completed", conclusion: "success",
      }] }]));
    }
    if (endpoint === "repos/petauron/sites/actions/runs/789/jobs?filter=latest&per_page=100") {
      return Buffer.from(JSON.stringify([{ jobs: [{ name: "verify", status: "completed", conclusion: "success" }] }]));
    }
    if (endpoint === `repos/petauron/sites/contents/.release-please-manifest.json?ref=${sha}`) return encodedContent('{"." : "0.1.0"}\n');
    if (endpoint === `repos/petauron/sites/contents/version.txt?ref=${sha}`) return encodedContent("0.1.0\n");
    if (endpoint === `repos/petauron/sites/contents/sites.json?ref=${sha}`) return encodedContent(sitesJSON);
    if (endpoint === `repos/petauron/sites/git/commits/${sha}`) return Buffer.from(JSON.stringify({ tree: { sha: treeSHA } }));
    if (endpoint === `repos/petauron/sites/git/trees/${treeSHA}?recursive=1`) return Buffer.from(JSON.stringify({ truncated: false, tree: makeTree(extraTree) }));
    if (endpoint === "repos/petauron/sites/releases/assets/1") return archiveBytes;
    if (endpoint === "repos/petauron/sites/releases/assets/2") return releaseJSONBytes;
    if (endpoint === "repos/petauron/sites/releases/assets/3") return sumsBytes;
    throw new Error("unexpected endpoint: " + endpoint);
  };

  const verified = await verifyRelease(req, registry, path.join(stage, "work-ok"), makeRun(), undefined, { verifyMirror: false });
  assert.equal(verified.version, "0.1.0");
  assert.equal(verified.defaultSite, "sugar-glider");
  assert.deepEqual(verified.sites, ["sugar-glider", "studio"]);
  assert.deepEqual(verified.siteEntries, [
    {
      id: "sugar-glider",
      name: { en: "Sugar Glider Club", "zh-CN": "蜜袋鼯俱乐部" },
      description: { en: "Bilingual guide.", "zh-CN": "双语科普站。" },
      entry: "index.html",
    },
    {
      id: "studio",
      name: { en: "Studio", "zh-CN": "工作室" },
      description: { en: "Studio landing page.", "zh-CN": "工作室主页。" },
      entry: "index.html",
    },
  ]);
  assert.equal(verified.artifacts.length, 2);

  await assert.rejects(
    verifyRelease(req, registry, path.join(stage, "work-bad"), makeRun([{ path: "sites/undeclared", type: "tree", mode: "040000", sha: "f".repeat(40) }]), undefined, { verifyMirror: false }),
    /undeclared site directory/,
  );

  const syntheticCatalog = {
    schemaVersion: 4,
    apps: [{
      id: "sites",
      version: "0.0.1",
      runtime: {
        kind: "native",
        version: 3,
        requiredCapabilities: ["native-services", "shared-caddy", "shared-caddy-files", "native-packages"],
        nativeServices: { namespace: "sites", users: [], services: [], package: { artifact: "sites", bundle: "sites" } },
      },
      config: [{
        key: "site",
        type: "string",
        required: false,
        secret: false,
        default: "sugar-glider",
        label: { en: "Site", "zh-CN": "站点" },
        description: { en: "Site theme", "zh-CN": "站点主题" },
      }],
      artifacts: [],
    }],
  };
  const applied = applyRelease(syntheticCatalog, verified, sitesRule);
  const app = applied.apps[0];
  assert.equal(app.version, "0.1.0");
  assert.deepEqual(app.runtime.nativeServices, {
    namespace: "sites",
    users: [],
    services: [],
    package: { artifact: "sites", bundle: "sites" },
  });
  assert.equal(app.config[0].default, "sugar-glider");
  assert.deepEqual(app.config[0].options, [
    { value: "sugar-glider", label: { en: "Sugar Glider Club", "zh-CN": "蜜袋鼯俱乐部" } },
    { value: "studio", label: { en: "Studio", "zh-CN": "工作室" } },
  ]);
  assert.deepEqual(app.artifacts, verified.artifacts);
  assert.deepEqual(applyRelease(applied, verified, sitesRule), applied);
});

test("Glivela attests each split archive and preserves the signed runtime layout", async t => {
  const fixture = glivelaFixture(t, { split: true });
  const verified = await fixture.verify({ verifyMirror: false });
  assert.deepEqual(verified.dependencyVersions, { xray: "26.11.9", iperf3: "3.22" });
  assert.equal(verified.stagedFiles.length, 6);
  assert.equal(fixture.calls.filter(args => args[0] === "gh" && args[1] === "attestation").length, 8);
  assert.ok(verified.artifacts.some(item => item.url.endsWith("/iperf3/v3.22/iperf3-v3.22-linux-arm64.tar.gz")));
  const reviewed = JSON.parse(readFileSync(new URL("../catalog/catalog.json", import.meta.url)));
  for (const id of ["glivela", "glivela-agent"]) reviewed.apps.find(app => app.id === id).version = "0.1.0";
  const candidate = applyRelease(reviewed, verified, registry.sources.glivela);
  const node = candidate.apps.find(app => app.id === "glivela-agent");
  assert.equal(node.runtime.version, 3);
  assert.equal(node.runtime.nativeServices.package.artifact, "glivela-agent");
  assert.equal(node.runtime.nativeServices.package.bundle, "bundle");
  assert.deepEqual(node.runtime.nativeServices.package.dependencies.map(dependency => dependency.artifact), ["xray", "iperf3"]);
  assert.ok(node.runtime.nativeServices.services.every(service => service.process.bundle === "bundle" && !service.process.files));
  assert.deepEqual(mergeReviewedRecipes(reviewed, candidate).apps.find(app => app.id === "glivela-agent"), node);
});
