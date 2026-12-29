# Native service bundles

`stateCredentials` maps credential names to `{storage, path}` within this
application's declared, owned state directories. The installer binds these to
systemd `LoadCredential`; `credential-file` resolves the private service copy.
This lets an application controller keep generated configuration private while
giving a non-root service a read-only snapshot at activation. It grants neither
write access to the source directory nor arbitrary host-path access. Sources
must be owned by a declared root service, with no non-root writable-state grants;
otherwise a service could redirect the privileged credential loader. Missing
source files fail service activation; manual services may be installed before
their controller creates the source. Credential names cannot collide with
bootstrap credentials or generated `config-` names. No script is executed.

This contract describes installation resources, not application features. It
does not define proxy routing, application RPC, firewall rules, or executable
installation hooks. It does not publish or deploy an application by itself.

`runtime.kind: systemd` or `native` with `runtime.version: 2` uses `nativeServices` instead of
the version 1 `systemd` object. Unknown/unsupported contracts remain readable
but must not be executed. Executors must explicitly advertise support for both
this version and the `native-services` capability before accepting a task.

An executor advertising systemd version 2 explicitly supports the still-used
released version 1 contract as well. This promise does not extend to unknown
future versions. It is not an instance migration: an installed version 1 receipt
cannot be upgraded into version 2 implicitly. Executors select uninstall and
maintenance behavior from the installed receipt, and validate the supplied
manifest against that receipt before mutation. Older single-service receipts
without an explicit runtime version represent version 1 only.

## Single application package and pinned dependencies

Within Catalog Schema 4, `runtime.kind: native` with `runtime.version: 3`
requires the `native-services` and `native-packages` capabilities. The
executor for this version also accepts the released native version 2 contract.

One main archive per platform carries the application's own files. Each
external dependency has a separate archive and a version pinned in
`nativeServices.package.dependencies`. Archive names reference the top-level
`artifacts` array, which binds each platform to an exact HTTPS URL and SHA-256.
Every declared platform must supply the main archive and each dependency.

```json
{
  "kind": "native",
  "version": 3,
  "requiredCapabilities": ["native-services", "native-packages"],
  "nativeServices": {
    "users": ["worker"],
    "package": {
      "artifact": "app-package",
      "bundle": "bundle",
      "dependencies": [{
        "artifact": "external-tool",
        "version": "1.2.3",
        "files": [
          { "source": "bin/tool", "path": "tool", "executable": true },
          { "source": "LICENSE", "path": "LICENSE.tool" }
        ]
      }]
    },
    "services": [{
      "name": "worker",
      "start": "automatic",
      "managedUser": "worker",
      "process": { "bundle": "bundle", "executable": "bin/worker" }
    }]
  }
}
```

All archives are `.tar.gz`, with no path stripping. A regular root
`manifest.json` (mode `0644`) lists every other regular member exactly once.
Each entry has `path`, `sha256` and optional `executable`. Use mode `0755`
for an executable and `0644` for all other files. Directory entries are
optional. Archive SHA-256 authenticates the inventory and payload together.
The inventory is metadata and is excluded from the installed bundle.

Executors verify each archive and member before using its contents. Every
installed dependency file comes through an explicit mapping. A service entry
point must name a verified executable in the assembled bundle. Duplicate paths, file
and directory collisions, links, special files, malformed archives and ELF
architecture mismatches are rejected. The signed recipe and executor retain
authority over service definitions, state, permissions and startup.

Existing installations select their original executor from the installed
receipt. A forward upgrade verifies that receipt and the installed recipe,
keeps the logical bundle name and owned service paths, and records the new
recipe only after the replacement passes health checks.

## Declarations

- `users` is an explicit array of logical application-owned account identifiers
  (empty is allowed). It cannot select existing host users. Executors derive
  stable, application-scoped system accounts with no login shell or home.
- `services` contains 1–16 named services. Each has an explicit `start` policy:
  `automatic` installs/enables/starts it; `manual` installs it without enabling
  or starting it. Application-managed worker activation remains the application's
  responsibility. A stopped manual worker is not an installation health failure.
- Each service selects a declared `managedUser`, or an explicitly authorized
  `process.user: root`. Root still requires the independent `root` capability.
  Selecting any other host account, or both account mechanisms, is rejected.
- `process` reuses the existing signed native artifact, executable, arguments,
  environment, configuration, credentials, state, health, and limits contract.
  It cannot contain shell hooks or arbitrary systemd directives.
- State directories may be shared only by services with the same owner. The
  executor must not change ownership recursively to resolve conflicting claims.
- `writableState` permits a service to write another declared, owned state
  directory without changing its owner. It grants no arbitrary host paths and
  does not bypass normal Unix file permissions. A root controller can use this
  for worker configuration without claiming the worker's state ownership.
- `native-unit` and `managed-user` runtime references resolve only declared
  resources in this application. They are not selectors for existing host
  services/accounts and are rejected in version 1 contracts.
- Services referencing the same artifact share one authenticated extraction
  allowlist. Conflicting executable modes, unsafe paths and oversized combined
  allowlists are rejected before extraction.

`native-installation` (no name or suffix) resolves to this application's local,
read-only installation inventory. It is executor-owned, not application
configuration: it is regenerated with installed units on each upgrade and must
not be restored from an older application-data backup. JSON version 1 contains
`version: 1` and `services`, a map keyed by declared logical service name. Each
entry contains `unit` (concrete unit name), `user` (concrete account name) and
`sha256` (digest of the installed unit bytes). No credentials, configuration
contents, other instances, business fields or command channel are included.
Applications can verify their own worker units without duplicating the unit
generator or requiring manually entered hashes. The executor tracks this file
as an immutable owned resource and removes it on uninstall, including retained
uninstall; retained application configuration references its stable path.

## Executor obligations

The implementation must inspect application ownership before mutation, reject
unowned account/unit/file collisions, and persist recoverable resource receipts.
Account names and unit paths must be derived from application identity rather
than taken from the manifest. Credentials/runtime directories must be separate
between services. Upgrades preserve application-owned configuration and data;
initialization is for first installation only.

All writers must stop before consistent backups or binary replacement. Partial
failure must retain accurate failure and ownership records, not claim health.
Removal may touch only receipt-verified resources; persistent state and its
account ownership cannot be discarded merely because a unit was removed.

The catalog validates declarations and artifact identities only. Concrete host
installation, recovery, resource ownership inspection and Linux integration
tests belong to the executor implementation and are required before any catalog
entry starts using this contract. No current application recipe is migrated by
this change.

## Senlun and Senlun Agent

Both `senlun` (Service + embedded Web UI) and `senlun-agent` target unprivileged
Vastora native v3 `.vast` packages (`bundle` layout, `DynamicUser`) for fresh
installations (not an in-place migration from older container or `agent-state`
recipes). `catalog/distribution.json` switches the `stable` channel to these
native recipes in a follow-up PR only after `Stage verified native distribution`
stages and verifies all four real `.vast` blobs.

- **`senlun`** runs one automatic `server` service (`senlun-service serve`) with
  a persistent `data` state directory (`SENLUN_DATABASE_PATH=<data>/senlun.db`)
  and declares an HTTP `dashboard` service bound to loopback via
  `SENLUN_LISTEN` (`service-address: dashboard`) and `http_port` so Vastora
  Gateway Application Access can discover its local HTTP origin directly.
- **`senlun-agent`** runs one automatic `agent` service (`senlun-agent`) with a
  persistent `state` directory (`SENLUN_CREDENTIALS_PATH=<state>/agent-credentials.json`).
  Because Vastora filters secret inputs from web install forms, an operator
  provisions `/etc/vastora/credentials/senlun-agent/enrollment_token` as a
  root-owned regular file with mode `0600` before first start. Vastora supplies
  it through systemd `LoadCredential` under the name `enrollment-token` and
  sets `SENLUN_ENROLLMENT_TOKEN_FILE` to the injected credential path.
  Subsequent upgrades of this native recipe omit the enrollment token and
  retain the saved `agent-credentials.json` identity.
