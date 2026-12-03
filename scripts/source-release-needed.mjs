import { execFileSync } from "node:child_process";
import { appendFileSync, readFileSync } from "node:fs";

// These are reviewed catalog inputs, not the protocol or publisher
// implementation. Any unrecognized path is releasable.
const catalogInputs = new Set([
  "catalog/distribution.json",
]);

function git(...args) {
  return execFileSync("git", args, { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] });
}

function sourceReleaseNeeded() {
  const head = git("rev-parse", "--verify", "HEAD^{commit}").trim();
  if (!/^[a-f0-9]{40}$/.test(process.env.GITHUB_SHA ?? "") || head !== process.env.GITHUB_SHA) {
    throw new Error("Checkout does not match the workflow commit");
  }
  const version = JSON.parse(readFileSync(".release-please-manifest.json", "utf8"))["."];
  if (typeof version !== "string" || !/^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(version)) {
    throw new Error("Invalid last source release version");
  }
  const base = git("rev-parse", "--verify", `refs/tags/v${version}^{commit}`).trim();
  git("merge-base", "--is-ancestor", base, head);
  const changed = git("diff", "--name-only", "--no-renames", "-z", base, head, "--")
    .split("\0").filter(Boolean);
  return changed.some(file => !catalogInputs.has(file));
}

if (!process.env.GITHUB_OUTPUT) throw new Error("GITHUB_OUTPUT is required");
let needed = true;
try {
  needed = sourceReleaseNeeded();
} catch {
  // Never suppress a genuine source release if the baseline or diff is unclear.
  console.warn("Could not classify source changes; keeping the normal release flow.");
}
appendFileSync(process.env.GITHUB_OUTPUT, `needed=${needed}\n`);
console.log(needed ? "Source release processing is needed." : "Only catalog inputs changed; skipping the source version PR.");
