# The local test network

A local atproto network with a Spaces-capable PDS, in Docker, for the prototype's automated checks. This note is for whoever builds against it. Everything here was verified by running it on 2026-12-22 against `@atproto/pds` 0.7.2, unless it is marked *read in source* or *inferred*. Source means the published npm packages as installed in the image.

The smoke check repeats the main claims on every run: the round trips of records and blobs, dangling links, missing blobs, `validationStatus`, and all of [Who can read a Space](#who-can-read-a-space). The rest were tried once by hand, so check those again after moving to a newer PDS.

## Start, check, and stop

```sh
make testnet-up      # builds the image if needed, starts the network, returns when it takes requests
make testnet-smoke   # 34 checks against the running network, about 8 seconds
make testnet-down    # stops it; all data is gone
```

Only Docker is needed, plus tools that macOS ships for the smoke check (`curl`, `jq`, `xxd`, and `shasum` among them). The files are in `/testnet/`. On this Mac mini, `testnet-up` took 29 seconds with no image or build cache, 2.4 seconds after that, and `testnet-down` took half a second. The image takes 828 MB of disk.

| | URL |
|---|---|
| PDS | `http://localhost:32583` |
| PLC | `http://localhost:32582` |

`/testnet/addresses.env` holds these as `PDS_URL` and `PLC_URL`, and the ports as `PDS_PORT` and `PLC_PORT`. Each line is `NAME=value` or a comment that starts with `#`. Compose and the smoke check read that file, and a Go test can too. The PDS writes its own URL into every DID document, so its port has to be the same inside the container and outside.

There is one network per machine: the Compose project is always called `samsin-testnet`, so a second worktree that runs `make testnet-up` takes over the first one's network. Tests can share a running network by creating accounts with random handles, as the smoke check does.

## What runs

One container, built from `node:24.24.0-bookworm-slim` (pinned by digest), with `@atproto/dev-env` 0.10.2 and everything below it pinned by `/testnet/package-lock.json`. `start.mjs` starts that package's `TestNetworkNoAppView`: an in-memory PLC and one PDS, with no AppView, relay, Postgres, or Redis.

**Why not an official image.** There is an official PDS image, `ghcr.io/bluesky-social/pds:0.4.7001`, for arm64, with Spaces (`@atproto/pds` 0.7.1). It needs a PLC, and no official PLC image was usable: the newest one that can be pulled without a login, `ghcr.io/bluesky-social/did-method-plc`, is from 2023-09-26, for amd64 only, and its entry point needs Postgres. No official image of the dev-env was found. Newer PLC source can run without Postgres, but its image registry refuses anonymous access.

**Newer versions than the packages ask for.** On 2026-12-22, GitHub had 54 open security alerts for packages below the dev-env, whose newest release still asks for the affected versions. The `overrides` in `/testnet/package.json` put newer versions in their place, which clears 53 of the 54. The smoke check passes with them. How each package is used was *read in source*:

| Package | Alerts | Without the override | With it | Used by the test network |
|---|---|---|---|---|
| `@aws-sdk/s3-request-presigner` | 9, for the `fast-xml-parser` 5.2.5 it brings | 3.879.0 | 3.1195.0, which does not bring it | Loaded, but blobs are not stored in S3 |
| `undici`, below `@connectrpc/connect-node` | 16, and 2 for the `@fastify/busboy` 2.1.1 it brings | 5.29.0 | 6.29.2, which does not bring it | Loaded, but only used on a Node.js without `Headers` |
| `sharp` | 3 | 0.33.5 | 0.35.6 | Loaded by the AppView's code, which does not run |
| `kysely`, below `@did-plc/server` | 1 | 0.23.5 | 0.29.10 | Not loaded. The PLC server has an old copy built into its own files, which the override does not change. That copy is only used with Postgres, and this PLC is in memory |
| `nodemailer` | 22 | 6.10.1 | 10.6.10 | Yes, but without an email server it only turns mail into JSON |

The smoke check does not cover mail. By hand, the PDS's six account mails and one moderation mail came out the same with both versions of `nodemailer`, and the three calls tried that send mail (`requestEmailConfirmation`, `requestAccountDelete`, and `requestPasswordReset`) answered 200.

Each override applies only below one package, and only while that package asks for the old version. When moving to a newer dev-env, remove the overrides, run `npm install --package-lock-only --ignore-scripts` so that the lockfile follows, then `npm audit`, and put back those still needed. Without the second step, the lockfile keeps the newer versions and the audit does not show what the overrides were for.

**One alert remains, for `zod`** (GHSA-mrhx-c7xc-m3w5), which stays at 3.25.76 and 3.23.8. Parsing a large array of invalid items takes a lot of memory. The advisory names 4.6.6 as the first fixed version, and with 4.6.7 the PDS stops at startup with `z.string(...).refinement is not a function`. What makes it tolerable is that only this machine can reach the servers. The flaw itself can be reached without logging in, for example through `authorization_details` in a request to `/oauth/par`. The PDS's OAuth endpoints and the PLC refuse a body over 100 KiB (*read in source*, and tried on `/oauth/par`). One body of 78 KiB with 40,000 invalid items was answered in 0.13 seconds, the container's memory use, as Docker reports it, went from 207 to 260 MiB, and the network stayed healthy. Many such requests at once were not tried.

**The dev-env is a development dependency**, because the test network is only for developers. The lockfile marks every package below it the same way, so that GitHub can apply its rule [`Dismiss low impact issues for development-scoped dependencies`](https://docs.github.com/en/code-security/concepts/supply-chain-security/dependabot-auto-triage-rules), which is on by default for public repositories and dismisses npm alerts of [certain types](https://docs.github.com/en/code-security/reference/supply-chain-security/criteria-for-preset-rules), among them the `zod` alert's CWE-770.

**Not covered by the lockfile.** `better-sqlite3` downloads its compiled binary from GitHub when the image is built. Its version is pinned, but npm does not check the download's hash. If the download fails, the build fails, since the image has no compiler (*inferred*).

**Data.** The container's file system is read-only except for `/tmp`, which is in memory. There is no volume. Stopping the container removes the accounts, records, and blobs, and the PLC's identities.

**Nothing reaches the live network**, for three reasons:

1. The PDS is configured with the local PLC, no relays to notify, and no email server. Its AppView and moderation addresses are `https://appview.invalid` and `https://moderator.invalid` (*read in source*).
2. No public name resolves inside the container: its DNS server is set to an address where nothing answers. A connection to a bare IP address would still go out, but no public atproto service is configured by address. An `internal` Docker network would block those too, but Docker Desktop then does not publish the ports. Turning off the bridge's masquerading did not block anything.
3. The servers do not try. A packet capture during a full smoke run showed traffic only within the container and with this machine, and the single name looked up was the smoke check's own test of point 2. That capture began about a second after the servers started. A second one, running before they started and through creating an account, a Space, and records, showed no name lookups at all, and no connections out.

## Calls

`$PDS` is the PDS's URL, `$TOKEN` an `accessJwt`, `$DID` the account's DID, and `$SPACE` the Space's address. Long values are shortened with `…`. The responses are real, but come from several accounts, so the DIDs and Space keys differ from one to the next. Send `content-type: application/json` with every JSON body.

### Create an account and open a session

```sh
curl -X POST $PDS/xrpc/com.atproto.server.createAccount -H 'content-type: application/json' \
  -d '{"handle":"alice.test","email":"alice@example.com","password":"hunter2"}'
curl -X POST $PDS/xrpc/com.atproto.server.createSession -H 'content-type: application/json' \
  -d '{"identifier":"alice.test","password":"hunter2"}'
```
```json
{"accessJwt":"eyJ0…","refreshJwt":"eyJ0…","did":"did:plc:2pdt2gt6wozrrj2htg7ttbg5","handle":"alice.test","email":"alice@example.com","emailConfirmed":false,"emailAuthFactor":false,"active":true}
```

`createAccount` returns `handle`, `did`, `didDoc`, and both tokens, so the session call is only needed to log in again. The access token lasts two hours. Use handles that end in `.test` (`.example` is also offered, but the dev-env's source says it does not work), and the part before it can be at most 18 characters (`InvalidHandle`, "Handle too long"). No invite code or email confirmation is needed.

An app password does not work for Spaces: `{"error":"InvalidToken","message":"Bad token scope"}`, status 400.

### Create a Space

```sh
curl -X POST $PDS/xrpc/com.atproto.space.createSpace -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' \
  -d '{"spaceType":"org.samsin.alpha.space.assistant","policy":{"$type":"com.atproto.personalspace.policy"}}'
```
```json
{"space":"at:space/did:plc:nt2szlghf4sxe24iwvtdzpc5/org.samsin.alpha.space.assistant/3n5apk4j35s2g"}
```

Without `skey` the PDS picks a TID, which is what our Space type's key asks for. With an `skey` that is taken, the error is `SpaceAlreadyExists`. `policy` is required. `com.atproto.space.listSpaces` lists the account's Spaces, and `com.atproto.space.deleteSpace` with `{"space": …}` deletes one, answering 200 with an empty body.

### Write and read a record

```sh
curl -X POST $PDS/xrpc/com.atproto.space.createRecord -H "authorization: Bearer $TOKEN" -H 'content-type: application/json' \
  -d '{"space":"'$SPACE'","repo":"'$DID'","collection":"org.samsin.alpha.model","rkey":"3n56a424bc22b","record":{"$type":"org.samsin.alpha.model","name":"brain","provider":"human","createdAt":"2026-12-21T09:31:00.000Z"}}'
```
```json
{"uri":"at:space/did:plc:2pdt…/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:2pdt…/org.samsin.alpha.model/3n56a424bc22b","cid":"bafyreibehdvhnoeslldt54i3seoaocw3tuaoazijo7vknjhjukotstlavy","validationStatus":"unknown"}
```

```sh
curl -G $PDS/xrpc/com.atproto.space.getRecord -H "authorization: Bearer $TOKEN" \
  --data-urlencode "space=$SPACE" --data-urlencode "repo=$DID" \
  --data-urlencode collection=org.samsin.alpha.model --data-urlencode rkey=3n56a424bc22b
```
```json
{"uri":"at:space/…","cid":"bafyreibehdvhnoeslldt54i3seoaocw3tuaoazijo7vknjhjukotstlavy","value":{"name":"brain","$type":"org.samsin.alpha.model","provider":"human","createdAt":"2026-12-21T09:31:00.000Z"}}
```

- `repo` is the account's own DID, and is required although no other value is allowed for a write.
- Without `rkey`, `createRecord` picks a TID. A key that is taken gives `RecordAlreadyExists`.
- `putRecord` takes the same body, needs `rkey`, and creates or replaces.
- `deleteRecord` takes `space`, `repo`, `collection`, and `rkey`, and answers `{}`. Reading the record then gives `RecordNotFound`, status 400.
- Values come back the same, but fields come back in another order, so compare values, not bytes.
- The CID is the one that `examples/` already uses, which our Go tests compute.
- A decimal number is refused: `Invalid number (got 1.5)`.

`applyWrites` does several writes in one commit, at most 200 (*read in source*). Each item is `{"$type":"com.atproto.space.applyWrites#create","collection":…,"rkey":…,"value":…}`: note `value`, not `record`. It answers `{"results":[{"$type":"com.atproto.space.applyWrites#createResult","uri":…,"cid":…,"validationStatus":"unknown"}]}`.

`listRecords` takes `space`, `repo`, and optionally `collection`, `limit` (default 50), and `cursor`:

```json
{"cursor":"at:space/…/org.samsin.alpha.model/3n56a424bc22d","records":[{"collection":"org.samsin.alpha.model","rkey":"3n5apk4licl2g","cid":"bafy…","value":{…}},{…}]}
```

Within one collection, records come in descending key order. Without `collection`, they are ordered by collection first (*read in source*). A full page always has a cursor, even when it is the last one, so the end is a response without a cursor.

### Store and fetch a blob

```sh
curl -X POST $PDS/xrpc/com.atproto.repo.uploadBlob -H "authorization: Bearer $TOKEN" \
  -H 'content-type: image/png' --data-binary @image.png
```
```json
{"blob":{"$type":"blob","ref":{"$link":"bafkreidoh2rupfc52s3f2b4xkyhyiulqdmacdteopl26i2dou2lje56cxu"},"mimeType":"image/png","size":179592}}
```

Upload first, then write a part whose `clearContent` or `opaqueContent` is `{"$type":"org.samsin.alpha.conversation.part#blob","blob":<that object>}`, then fetch:

```sh
curl -G $PDS/xrpc/com.atproto.space.getBlob -H "authorization: Bearer $TOKEN" \
  --data-urlencode "space=$SPACE" --data-urlencode "repo=$DID" --data-urlencode "cid=bafkrei…"
```

The bytes come back unchanged. An image, a JSON file, and random bytes were all tested.

- **Uploading is a `repo` call, not a `space` call**, and does not say which Space the blob is for. The record that names it decides that. Until then nobody can fetch it, the owner included.
- A record that names a blob never uploaded is refused: `BlobNotFound`.
- The PDS looks at the bytes. A PNG uploaded as `image/jpeg` is stored as `image/png`. Use the `blob` object it returns, not one built from what was sent.
- When fetched, a text type comes back with a charset added: `application/json` as `application/json; charset=utf-8`. The type to trust is `mimeType` in the record.
- An upload over 5 MB (5,242,880 bytes) is refused with status 413, `PayloadTooLarge`. That is the PDS software's default, and a real PDS may allow more or less.
- Deleting the last record that names a blob deletes the blob.
- `com.atproto.space.listBlobs` lists the CIDs of the blobs in the Space.

## What the PDS does not check

- **It does not validate our records.** `validationStatus` is `unknown` for all of them. A model with `"name": 7` and no provider is stored, and so is an assistant under the key `notself`. With `"validate": true` in the request, every samsin record is refused: `Unknown lexicon type: org.samsin.alpha.model`. So the prototype has to validate with the package `lexicons` before writing, and check the key as well.
- **Publishing the Lexicons would not change that.** The PDS validates against a list compiled into it, and has only a to-do comment about looking Lexicons up (*read in source*, `dist/repo/prepare.js`).
- **It does not check links.** A part that names a conversation, persona, model, or parent that does not exist is stored.

### Validating against our Lexicon files

It can be done, by adding to that compiled-in list when the PDS starts. It was tried and is not part of the test network, because it changes the PDS's internals, and because real PDSes will answer `unknown`. With it, valid examples got `validationStatus: "valid"`, a part without `model` was refused with `Record must have the property "model"`, and an assistant under the wrong key was refused. It uses the atproto project's own TypeScript validator, so it is a second opinion on what our Go validator says. The file below was mounted as `/app/hook.mjs`, with `lexicons/org` and `atprotolex/com` under `/lex`, and the command was `node --import ./hook.mjs start.mjs`.

```js
import { registerHooks } from 'node:module'

registerHooks({
  load(url, context, next) {
    const result = next(url, context)
    if (url.endsWith('/@atproto/pds/dist/repo/prepare.js')) {
      result.source = String(result.source) + `
import { Lexicons } from '@atproto/lexicon';
import { readFileSync, readdirSync } from 'node:fs';
const lex = new Lexicons();
const docs = readdirSync('/lex', { recursive: true }).filter((f) => f.endsWith('.json'))
  .map((f) => JSON.parse(readFileSync('/lex/' + f)))
  .filter((d) => d.defs.main?.type !== 'space');
for (const doc of docs) lex.add(doc);
const safe = (check) => { try { check(); return { success: true } } catch (reason) { return { success: false, reason } } };
for (const { id, defs } of docs.filter((d) => d.defs.main?.type === 'record')) {
  const key = defs.main.key;
  knownSchemas.set(id, {
    keySchema: { safeValidate: (rkey) => safe(() => {
      if (key.startsWith('literal:') ? rkey !== key.slice(8) : key === 'tid' && !TID.is(rkey)) throw new Error('want key ' + key);
    }) },
    safeValidate: (record) => safe(() => lex.assertValidRecord(id, record)),
  });
}
`
    }
    return result
  },
})
```

## Who can read a Space

| Who | How | Answer |
|---|---|---|
| Nobody in particular | reads records or blobs, lists them, or exports the Space, without a token | 401 `AuthMissing` |
| Another account | the same, with its own token | 400 `RepoNotFound`, as if there were nothing |
| Another account | asks for a Space credential, the way an app reads someone else's Space | 400 `SpaceNotFound` |
| Anyone | the blob, through the public `com.atproto.sync.getBlob` | 400 `BlobNotFound` |

Nothing from the Space is in `repo.listRecords`, `repo.describeRepo`, `sync.listBlobs`, the repository's export (`sync.getRepo`), or the event stream. The smoke check reads the stream from the start with `com.atproto.sync.subscribeRepos?cursor=0`. It writes one public record before the private ones and another after, and expects to see both, so that an empty or partial stream cannot pass for a private one. For the owner it makes the same calls and expects them to work.

The PDS's administrator can read every Space (*read in source*). On the test network the administrator's password is `admin-pass`, fixed by the dev-env.

## Corrections to earlier notes

- [local-pds-without-docker-2026-12-21.md](local-pds-without-docker-2026-12-21.md) says npm held back `better-sqlite3`'s install script, and left open whether approving it was needed. With npm 11.21.3, `npm ci` warns but runs it, and the PDS works without approval. `/testnet/package.json` approves it anyway, so that a stricter npm does not break the build.
- [spaces-on-a-local-pds-2026-12-20.md](spaces-on-a-local-pds-2026-12-20.md) says a published Lexicon is only needed with OAuth. That holds: a password session needs none.
