# A local Spaces-capable PDS without Docker

On 2026-12-21 Markus asked for a way to run a local Spaces-capable PDS without installing Docker, because of "the Linux VM on Mac weirdness". The PDS is for automated tests of the Go command-line prototype. What follows is a research sub-agent's findings. Each claim is marked *verified by running it*, *verified in source or docs* (with a path or URL), or *inferred*. Source paths are relative to `/private/tmp/claude-502/s/571610289843/scratchpad/src/`, a session scratch directory that will not survive a reboot. The clones are bluesky-social/atproto at c359beb (2026-12-18), bluesky-social/did-method-plc at 9137bfe (2026-11-27), and haileyok/cocoon at a30d901 (2026-12-20).

## Recommendation

Run the reference PDS as a plain Node process, with no container and no VM. The published npm package `@atproto/dev-env` 0.10.2 has a class, `TestNetworkNoAppView`, that starts an in-memory PLC and one PDS (`@atproto/pds` 0.7.2, which has Spaces) and nothing else: no AppView, Ozone, Postgres, Redis, or Docker. A 25-line Node script starts both on fixed ports in about 4 seconds. The experiment below created an account, logged in with a password session, created a personal Space, and wrote and listed a record in it, all with curl. The one new dependency is Node 24, which is not installed on this Mac. A Node tarball unpacked into a project-local directory works, so nothing needs a system-wide install.

The data is best treated as disposable, one network per test run, because the PLC lives in memory. Apple's `container` tool and the other runtimes all still run a Linux VM. Cocoon, a Go PDS, implements Spaces and is a credible second implementation to test against later, but it still needs a PLC.

## Option 1: the PDS as a Node process

- **What needs Docker in the dev-env.** `make run-dev-env` runs `with-dev-infra`, which starts disposable PostgreSQL and Redis containers. The README says "Docker must be running" (`atproto/packages/dev-env/README.md`, `atproto/Makefile` target `run-dev-env`). Its entry point, `src/bin.ts`, creates the full `TestNetwork`, which includes the AppView, Ozone, and bsync. Postgres and Redis serve those services, not the PDS. *Verified in source.*
- **The PDS does not need Docker.** The PDS stores accounts, sequencer data, and the DID cache in SQLite files and blobs on disk. `TestPds.create` passes `devMode: true`, `inviteRequired: false`, `disableSsrfProtection: true`, and a fresh temporary `dataDirectory` and `blobstoreDiskLocation`, unless the caller overrides them (`atproto/packages/dev-env/src/pds.ts`). *Verified in source and by running it.*
- **The PLC does not need Postgres in the dev-env.** `TestPlc.create` uses `plc.Database.mock()` from `@did-plc/server`, an in-memory database, and serves DID documents in the plc.directory Multikey format (`atproto/packages/dev-env/src/plc.ts`). *Verified in source and by running it.*
- **`TestNetworkNoAppView` combines the two.** `TestNetworkNoAppView.create({ plc: { port }, pds: { port } })` starts the PLC, then the PDS pointed at it, then patches the PDS's identity resolver so `.test` handles resolve locally (`src/network-no-appview.ts`, `src/util.ts` `mockNetworkUtilities`). It is exported from the package root. `TestPlc` and `TestPds` can also be used directly. *Verified in source and by running it.*
- **The published npm package is recent enough.** On 2026-12-21 the npm `latest` tags were `@atproto/dev-env` 0.10.2 (published 2026-12-18) and `@atproto/pds` 0.7.2 (published 2026-12-17). Both match the monorepo at c359beb. `npm install @atproto/dev-env@0.10.2` pulled in `@atproto/pds` 0.7.2, so building the monorepo from source is unnecessary. *Verified by running it* against registry.npmjs.org.
- **Node version and build steps.** `@atproto/dev-env` declares `"engines": { "node": ">=24" }`, and the monorepo's `.nvmrc` says 24 (*verified in source*). Node, npm, and pnpm are not installed on this Mac. The experiment used the official `node-v24.24.0-darwin-arm64.tar.gz`, checked against `SHASUMS256.txt` and unpacked into the scratch directory. `npm install` added 519 packages (382 MB) in 25 seconds. npm 11.21.3 held back the install scripts of `better-sqlite3`, `sharp`, and `protobufjs`. After `npm install-scripts approve better-sqlite3 sharp` and `npm rebuild`, `better-sqlite3` loaded and reported SQLite 3.53.2. *Verified by running it.* Whether the PDS would have run without the approval is untested: `better-sqlite3`'s `build/Release` directory already existed before the rebuild.
- **Fixed ports, but not localhost-only.** The ports are fixed when given. Both servers listened on `*:32582` and `*:32583`, every interface, not only localhost: `TestPlc` calls `app.listen(port)` with no host. *Verified by running it* (`lsof`). That is acceptable for tests on this machine, but anything on the local network can reach these ports while the PDS runs. Binding to 127.0.0.1 would mean calling `@did-plc/server` and `PDS` without the dev-env wrappers. *Inferred.*
- **Data persistence.** By default each run creates two new directories in `$TMPDIR` and never deletes them. Setting `TMPDIR` for the process, or passing `dataDirectory` and `blobstoreDiskLocation` in `params.pds`, keeps them in a chosen place. `TestPds.create` calls `mkTmpdir()` before applying overrides, so empty directories still appear in `$TMPDIR` unless `TMPDIR` is set. *Verified by running it and in source.* The PLC is always in memory, so a restart forgets every DID. In the experiment, an account still logged in after a restart on the same data directory, and it could still read and write its own Space, even though the new PLC answered `DID not registered` for its DID. *Verified by running it.* Anything that resolves that DID will fail, though, for example another PDS, a handle check, or an inter-PDS Space flow. Throwaway data per run is the safe pattern. *Inferred.*
- **The PDS's own DID is `did:web:localhost`** (from `describeServer`), and access tokens carry `aud: did:web:localhost`. *Verified by running it.*

## Option 2: Apple's `container` tool

- **Not installed.** `which container` finds nothing. *Verified by running it.* The machine runs macOS 27.2.1 (build 26B131) on Apple silicon. Apple's tool needs Apple silicon and macOS 26 or later, and it installs from a signed `.pkg` that needs an administrator password because it writes under `/usr/local`. After installing, run `container system start`. The latest release is 1.8.0 (2026-12-15). *Verified in docs* (https://github.com/apple/container, the GitHub releases API).
- **It still runs a Linux VM.** The README says `container` runs containers "as lightweight virtual machines". Apple's design gives each container its own small VM rather than one shared VM. *The README states the VM; one VM per container is inferred from Apple's announcements and not confirmed in the README.* It does avoid Docker Desktop's single long-lived VM and its resource settings, but a Linux guest kernel, virtual networking, and port forwarding between host and guest remain. So it does not remove "the Linux VM on Mac weirdness"; it makes it smaller.
- **The image.** It runs OCI images from standard registries, so `ghcr.io/bluesky-social/pds:0.4` (linux/arm64) should run. *Inferred, not tried.*
- **The PLC remains a problem.** The distribution image needs `PDS_DID_PLC_URL` pointing at a PLC. The live `plc.directory` would publish real DIDs. A second container, or the Node `TestPlc`, would be needed anyway, and by that point Node is already running the PDS more simply. *Inferred.*

## Option 3: other container runtimes

None is installed: `which docker podman colima limactl orbctl` finds nothing (*verified by running it*). Each of them runs Linux containers inside a Linux VM on macOS, so none avoids the concern.

- **Podman:** runs a Linux VM (`podman machine`) on macOS. *Inferred from general knowledge.*
- **Colima:** a front end to Lima, so it runs a Lima Linux VM. *Inferred from general knowledge.*
- **Lima:** is itself a Linux VM manager. *Inferred from general knowledge.*
- **OrbStack:** runs one lightweight shared Linux VM; it is commercial for business use. *Inferred from general knowledge.*

## Option 4: other PDS implementations that run natively

- **Cocoon (Go, SQLite)** implements Spaces. PR #176 "Add ATProto Spaces (permissioned data) support" was merged on 2026-10-06 (*verified* with `gh pr view 176 -R haileyok/cocoon`). `docs/spaces.md` says it "tracks the reference PDS 0.6.0" and vendors the `space`, `memberspace`, `managedspace`, and `personalspace` Lexicons unmodified. It lists `createSpace`, `createRecord`, `listRecords`, `getBlob`, and the rest. `server/space_policy.go` handles the personal space policy. *Verified in source.* It builds with Go 1.27.5, which is installed (*verified by running it*), but it was not built or run here. It also needs a PLC: `COCOON_PLC_URL` can point at a local one, which the README suggests for integration tests (`cocoon/README.md`, "PLC Directory"; *verified in source*). Its unit tests use an `httptest` fake PLC (`identity/identity_test.go` `fakePlc`), not a standalone server. Cocoon is a good later check that the Go command-line prototype is not tied to the reference PDS. It does not remove the PLC problem, and it tracks 0.6.0 rather than 0.7.x.
- **rsky-pds (Rust)** has `com.atproto.space.*` handlers in its tree, for example `rsky-pds/src/apis/com/atproto/space/create_space.rs` (*verified* by GitHub code search). Its completeness and how it runs locally were not checked, so this note does not recommend it.
- **vlpds (Rust, jazware/vlpds)** has synced with an upstream Spaces implementation, according to a fork's PR title (*verified in search results only*). Not checked further.

## Option 5: a PLC without Postgres, or no PLC

- **In-memory PLC, in-process.** `@did-plc/server` has `Database.mock()`, and the dev-env's `TestPlc` wraps it (*verified in source and by running it*). It has no SQLite backend: the only real backend is Postgres (`PgDatabase`).
- **In-memory PLC, standalone.** On did-method-plc's main branch, `packages/server/src/bin.ts` falls back to the mock database when `DATABASE_URL` is unset, logging "No DATABASE_URL provided, using mock database" (*verified in source*). That code is newer than the only published npm version, `@did-plc/server` 0.0.1 from 2023, so running it standalone means building did-method-plc from source. *Inferred.* For our tests `TestPlc` is simpler.
- **No PLC, using `did:web` accounts.** Not tested. A `did:web` account needs a host serving its `did.json` over HTTPS on port 443, and the reference PDS's own lookups expect that too. That needs more local setup than the in-memory PLC. *Inferred.*

## Experiment

All files are under `/private/tmp/claude-502/s/571610289843/scratchpad/pds-nodocker/`. Nothing was installed system-wide. The npm cache lived in that directory (`npm_config_cache`), and on the second and third runs `TMPDIR` pointed there too. The two directories the first run left in `$TMPDIR` were deleted. Every process started was stopped, and ports 32582 and 32583 were free afterwards.

Versions: macOS 27.2.1, Node 24.24.0 (darwin-arm64 tarball), npm 11.21.3, `@atproto/dev-env` 0.10.2, `@atproto/pds` 0.7.2, `@did-plc/server` 0.0.1, `better-sqlite3` 12.11.1.

### Setup

```sh
D=/private/tmp/claude-502/s/571610289843/scratchpad/pds-nodocker
mkdir -p $D && cd $D
curl -fsSLO https://nodejs.org/dist/v24.24.0/node-v24.24.0-darwin-arm64.tar.gz
curl -fsSL https://nodejs.org/dist/v24.24.0/SHASUMS256.txt | grep darwin-arm64.tar.gz > sums
shasum -a 256 -c sums
tar xzf node-v24.24.0-darwin-arm64.tar.gz
export PATH=$D/node-v24.24.0-darwin-arm64/bin:$PATH npm_config_cache=$D/npm-cache
mkdir app && cd app
echo '{"name":"pds-nodocker","private":true,"type":"module"}' > package.json
npm install --no-fund --no-audit @atproto/dev-env@0.10.2
npm install-scripts approve better-sqlite3 sharp
npm rebuild better-sqlite3 sharp
```

### `app/start.mjs`

```js
// Starts an in-memory PLC and one PDS with Spaces, no AppView, Postgres, Redis, or Docker.
import { TestNetworkNoAppView } from '@atproto/dev-env'

const plcPort = Number(process.env.PLC_PORT ?? 32582)
const pdsPort = Number(process.env.PDS_PORT ?? 32583)

const network = await TestNetworkNoAppView.create({
  plc: { port: plcPort },
  pds: {
    port: pdsPort,
    // Keep PDS files under DATA_DIR instead of fresh directories in $TMPDIR.
    ...(process.env.DATA_DIR && {
      dataDirectory: `${process.env.DATA_DIR}/data`,
      blobstoreDiskLocation: `${process.env.DATA_DIR}/blobs`,
    }),
  },
})
console.log(`PLC ${network.plc.url}`)
console.log(`PDS ${network.pds.url}`)
console.log('ready')

const shutdown = async () => {
  await network.close()
  process.exit(0)
}
process.on('SIGINT', shutdown)
process.on('SIGTERM', shutdown)
```

Start it with `cd $D/app && mkdir -p ../run1/tmp && TMPDIR=../run1/tmp DATA_DIR=../run1 node start.mjs`. It printed `PLC http://localhost:32582`, `PDS http://localhost:32583`, and `ready` 4.1 seconds after launch, on a heavily loaded machine. The process used about 310 MB of resident memory. SIGTERM shut it down cleanly with exit code 0.

### Calls and responses (first run, abridged only where marked)

```sh
P=http://localhost:32583
curl -s $P/xrpc/com.atproto.server.describeServer
```
```json
{"did":"did:web:localhost","availableUserDomains":[".test",".example"],"inviteCodeRequired":false,"blobUploadLimit":5242880,"links":{...},"contact":{}}
```

```sh
curl -s -X POST $P/xrpc/com.atproto.server.createAccount -H 'content-type: application/json' \
  -d '{"handle":"alice.test","email":"alice@example.com","password":"hunter2"}'
```
Returned `handle` `alice.test`, `did` `did:plc:bysewiebfidkmegbfjbbdkfr`, an `accessJwt`, and a `refreshJwt` (tokens and DID document omitted here).

```sh
curl -s -X POST $P/xrpc/com.atproto.server.createSession -H 'content-type: application/json' \
  -d '{"identifier":"alice.test","password":"hunter2"}'
```
Returned the same DID, `handle` `alice.test`, `active: true`, and tokens. The access token's scope is `com.atproto.access`.

```sh
curl -s -X POST $P/xrpc/com.atproto.space.createSpace -H "authorization: Bearer $TOK" -H 'content-type: application/json' \
  -d '{"spaceType":"org.example.test","skey":"self","policy":{"$type":"com.atproto.personalspace.policy"}}'
```
```json
{"space":"at:space/did:plc:bysewiebfidkmegbfjbbdkfr/org.example.test/self"}
```

```sh
SP=at:space/$DID/org.example.test/self
curl -s -X POST $P/xrpc/com.atproto.space.createRecord -H "authorization: Bearer $TOK" -H 'content-type: application/json' \
  -d "{\"space\":\"$SP\",\"repo\":\"$DID\",\"collection\":\"org.example.test.note\",\"record\":{\"\$type\":\"org.example.test.note\",\"text\":\"hello from a docker-free PDS\",\"createdAt\":\"2026-12-21T12:00:00.000Z\"}}"
```
```json
{"uri":"at:space/did:plc:bysewiebfidkmegbfjbbdkfr/org.example.test/self/did:plc:bysewiebfidkmegbfjbbdkfr/org.example.test.note/3n56fpvgrds2z","cid":"bafyreiehnirpdybntmqtxurxmlmzva2jq2r47no63cnqujrfzai7z5thry","validationStatus":"unknown"}
```

```sh
curl -s -G $P/xrpc/com.atproto.space.listRecords -H "authorization: Bearer $TOK" \
  --data-urlencode "space=$SP" --data-urlencode "repo=$DID"
```
```json
{"records":[{"collection":"org.example.test.note","rkey":"3n56fpvgrds2z","cid":"bafyreiehnirpdybntmqtxurxmlmzva2jq2r47no63cnqujrfzai7z5thry","value":{"text":"hello from a docker-free PDS","$type":"org.example.test.note","createdAt":"2026-12-21T12:00:00.000Z"}}]}
```

`com.atproto.space.listSpaces` with the token returned the space with `repoRev`, `spaceRev`, and a `data` digest. `listRecords` without a token returned `{"error":"AuthMissing","message":"Authentication Required"}`. `GET http://localhost:32582/<did>` on the PLC returned the DID document with `#atproto` and `#atproto_kem` Multikeys and the `#atproto_pds` service at `http://localhost:32583`.

A second run used `$D/flow.sh`, which does the same steps for `bob.test`, and got the same shapes of response. A third run restarted the PDS on the same data directory. `bob.test` logged in, `listRecords` returned the record from before the restart, and a new `createRecord` succeeded. Meanwhile the new PLC answered `{"message":"DID not registered: did:plc:ogq26xmxefqmcdtdrslcs4hs"}`.

### Notes for the test harness

- Records in an unknown collection get `validationStatus: "unknown"` and are stored. The space type needs no published Lexicon with a password session, as earlier research said.
- The `createdAt` value round-trips unchanged. `listRecords` does not return `validationStatus`.
- A Go test can start `node start.mjs` as a subprocess, wait for the `ready` line, and send SIGTERM at the end. Each test package can use its own pair of ports and a fresh `TMPDIR`. *Inferred.*
