import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

test("unified glivela-agent recipe keeps portable node-host runtime and retires split node keys", () => {
  const c = JSON.parse(readFileSync(new URL("../catalog/catalog.json", import.meta.url)));
  assert.ok(!c.apps.some(a => ["glivela-entry", "glivela-node", "glivela-dual"].includes(a.id)));
  const controller = c.apps.find(a => a.id === "glivela");
  const agent = c.apps.find(a => a.id === "glivela-agent");
  assert.ok(controller && agent);
  assert.equal(agent.version, controller.version);
  assert.equal(agent.packageRevision, 1);
  assert.deepEqual(agent.runtime, JSON.parse(readFileSync(new URL("../catalog/recipes/glivela-agent.runtime.json", import.meta.url))));
  assert.equal(agent.runtime.kind, "native");
  assert.equal(agent.runtime.version, 2);
  const caps = agent.runtime.requiredCapabilities;
  assert.deepEqual(caps, caps.includes("host-tcp-budget") ? ["native-services", "root", "host-tcp-budget"] : ["native-services", "root"]);
  const { users, services } = agent.runtime.nativeServices;
  assert.deepEqual(users, ["entry-xray", "landing-xray"]);
  assert.deepEqual(services.map(s => [s.name, s.start]), [["node", "automatic"], ["entry-xray", "manual"], ["landing-xray", "manual"]]);
  const [manager, first, second] = services;
  assert.deepEqual(manager.process.credentials, { ca: "ca_pem" });
  const v = manager.process.configFiles[0].values;
  assert.equal(v.mode.literal, "node-host");
  assert.equal(v.entryNode.object.xray.object.role.literal, "entry");
  assert.equal(v.landingNode.object.xray.object.role.literal, "landing");
  for (const role of [v.entryNode.object, v.landingNode.object]) {
    assert.equal(role.certificate, undefined);
    assert.equal(role.key, undefined);
  }
  assert.deepEqual(manager.process.stateDirectories, ["manager-state", "entry-state", "landing-state"]);
  assert.equal(first.managedUser, "entry-xray");
  assert.equal(second.managedUser, "landing-xray");
  assert.equal(first.process.bindService, true);
  assert.equal(second.process.bindService, undefined);
  assert.equal(first.stateCredentials["configuration.json"].storage, "entry-state");
  assert.equal(second.stateCredentials["configuration.json"].storage, "landing-state");
  assert.deepEqual(agent.config.map(field => field.key), ["controller_url", "network_interface", "ca_pem", "backend_port"]);
  for (const field of agent.config.filter(f => /pem$/.test(f.key))) assert.equal(field.secret, true);
  assert.deepEqual(agent.services, [{ name: "proxy", protocol: "tcp", proxyProtocol: "v2", containerPort: 10443, hostPortField: "backend_port" }]);
  const helper = readFileSync(new URL("./prepare-glivela-release.mjs", import.meta.url), "utf8");
  assert.match(helper, /\["glivela", "glivela-agent"\]/);
});
