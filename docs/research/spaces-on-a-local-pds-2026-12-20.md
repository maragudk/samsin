# Private Spaces on a local PDS from a Go command-line program

On 2026-12-20 Markus moved private Spaces into the scope of the first prototype. The lead (maragubot) then asked whether a Go command-line program can create a one-person private Space on a locally run reference PDS, read and write records and image blobs in it, and how it authenticates. What follows is a research sub-agent's report as delivered, with its own confidence markers (*verified* means the sub-agent read the source; *inferred* means it did not).

The paths below point into `/private/tmp/claude-502/s/571610289843/scratchpad/`, a session scratch directory that will not survive. The clones can be recreated from the named repositories and commits.

## Sources and bottom line

Sources checked: shallow clones in `/private/tmp/claude-502/s/571610289843/scratchpad/src/` (atproto c359beb from 2026-12-18, indigo 1d18feb, pds 8265d0f, cookbook, proposals, did-method-plc). Paths below are relative to that folder.

**Bottom line: the plan works on a local PDS if the CLI uses a full-password session. OAuth from a Go CLI against a plain-HTTP localhost PDS does not work with indigo as it stands.** Nothing here was run end to end against a live PDS; every "verified" means the sub-agent read the source.

## 1. Local PDS with Spaces

- **Version:** Spaces arrived in `@atproto/pds` 0.6.0 (CHANGELOG #6031) and need no feature flag. The distribution image `ghcr.io/bluesky-social/pds:0.4` (v0.4.7001) pins pds 0.7.1. *Verified* in `pds/service/package.json` and `atproto/packages/pds/CHANGELOG.md`.
- **Simplest reliable route:** the monorepo dev-env (`pnpm install && pnpm build && make run-dev-env`, needs Node and Docker).
  - It gives an in-memory PLC on :2582, the PDS on :2583 at `http://localhost:2583` with `devMode: true`, `inviteRequired: false`, and seeded users such as `alice.test` / `hunter2`. Create more users with REPL `mkuser`.
  - Caveats: it also starts AppView, Ozone, Postgres, and Redis, and its data is disposable. *Verified* in `packages/dev-env/README.md`, `src/bin.ts`, `src/pds.ts`, and `mock/index.ts`.
- **Docker-image alternative:** `PDS_HOSTNAME=localhost` makes `publicUrl` `http://localhost:<port>` (verified in `config/config.ts`), so no TLS is needed. But you still need a PLC. The reference PLC server needs Postgres. Pointing at the live `plc.directory` would publish real DIDs, so avoid it. *Inferred.*
- **KEM key:** not needed for own-repo use, since it only keys the HMAC for other syncers. New accounts get `#atproto_kem` in their genesis op anyway (`createAccount.ts` L258–261). `PDS_SPACES_MIGRATION` defaults to `enabled`. *Verified.*

## 2. Authentication

- **A full-password session works for everything the CLI needs.** Every space handler uses `scopes: ACCESS_FULL` = `[AuthScope.Access]` (`auth-scope.ts`). A Bearer token goes to `access()`, which returns `credentials: { type: 'access', did, scope }`, and `AccessOutput` types `permissions?: undefined`.
- **Scope checks are skipped for that session**, because they are written `auth.credentials.permissions?.assertSpace(ref, {manage:'create'})` (`createSpace.ts`, `createRecord.ts`, `putRecord`, `deleteRecord`, `applyWrites`, `assertSpaceRead`).
- **App passwords are rejected** (scope `com.atproto.appPass` is not in ACCESS_FULL). Blob upload goes through `com.atproto.repo.uploadBlob` (ACCESS_STANDARD).
- *Verified in source.* The proposal (README L804) says: "A PDS may also accept legacy sessions created with the full account password… Applications SHOULD NOT rely on this… expected to be deprecated." The tutorial also uses the full password.
- **Go client:** `atclient.LoginWithPasswordHost(ctx, "http://localhost:2583", handle, pw, "", cb)` exists.
- **OAuth is blocked locally.** indigo `atproto/auth/oauth/resolver.go` L42/80/93 hard-codes `u.Scheme != "https" || … u.Port() != ""` → error. `types.go` L214 does the same for the issuer, and the default transports are `ssrf.PublicOnlyTransport()`. A localhost PDS on a port fails. You would need HTTPS on :443 with a real-looking hostname (a local CA plus `/etc/hosts`), plus swapping the exported `Client`, `Resolver.Client`, and `Dir`. *Verified.*
- **Cookbook:** `go-oauth-cli-app` covers a loopback callback (`http://127.0.0.1:<port>/callback`) with a hosted client ID and a `repo:` scope. It has no Spaces scope and does not target a local PDS. A scope would look like `space:<type>?manage=create&collection=<nsid>…`.

## 3. Go client surface

*Verified*, in `api/atproto`, all taking `lexutil.LexClient`, for example `*atclient.APIClient`:

- `SpaceCreateSpace(ctx,c,*SpaceCreateSpace_Input)`
- `SpaceCreateRecord(ctx,c,*…_Input)`
- `SpacePutRecord(ctx,c,*…_Input)`
- `SpaceDeleteRecord(ctx,c,*…_Input)`
- `SpaceApplyWrites(ctx,c,*…_Input)`
- `SpaceGetRecord(ctx,c,collection,repo,rkey,space)`
- `SpaceListRecords(ctx,c,cursor,excludeValues bool,limit int64,repo,space)`
- `SpaceListSpaces(ctx,c,cursor,limit,spaceDid,spaceType)`
- `SpaceGetBlob(ctx,c,cid,repo,space) ([]byte, error)`, which drops the response Content-Type.

Further points:

- **Policy object:** `&SpaceCreateSpace_Input{SpaceType: nsid, Skey: &"self", Policy: &SpaceCreateSpace_Input_Policy{PersonalspacePolicy: &PersonalspacePolicy{}}}`. MarshalJSON sets `$type`.
- **Custom records:** use the `api/agnostic` variants (`json.RawMessage`) for create, put, get, list, and applyWrites. The typed `LexiconTypeDecoder` fails with `ErrUnrecognizedType` on unregistered `$type`s. Alternatively, generate types with lexgen.
- **Hand-rolling needed:** probably blob upload with the real MIME type (`RepoUploadBlob` sends `*/*`, though the PDS sniffs the type: `fileTypeResult?.mime || fallback`), and nothing else.

## 4. Space type Lexicon

*Verified.*

- **No publishing needed with a password session.** `createSpace` never resolves the type. The space manager just stores the policy, and the skey defaults to a TID.
- **Records:** `validateRecord` checks only compiled-in schemas ("@TODO add support for lexicon resolution"). An unknown `$type` gets `validationStatus: 'unknown'`, or is rejected only if `validate: true`.
- **With OAuth:** a bare `space:<type>` *requires* resolving the Lexicon. A scope with explicit `collection=` resolves it only optionally (`lexicon-manager.ts` `extractSpaceTypeNsids`). `PDS_LEXICON_AUTHORITY_DID` can point resolution at a local account.

## 5. Blobs

*Verified.*

- **Upload and reference:** upload with `com.atproto.repo.uploadBlob`, then reference the blob ref in a space record. The write calls `associateSpaceBlob` and `verifyBlobAndMakePermanent`.
- **Fetch back:** `space.getBlob(space, repo=self, cid)` works only if `isBlobInSpace`. Responses come as `attachment` with a sandbox CSP. Public `sync.getBlob` serves only blobs referenced by public records, so space blobs stay private.
- **Size limits:** `PDS_BLOB_UPLOAD_LIMIT` defaults to 5 MB; the distribution's `sample.env` sets 300 MB.

## 6. Ordering and limits

*Verified.*

- **Ordering:** `listRecords` sorts `orderBy('uri','desc')` with no `reverse` parameter. With TID rkeys that means newest first within a collection. The cursor is the last URI; limit is 1–1000 (default 50).
- **Record size:** at most 1 MiB (`MAX_RECORD_SIZE`); JSON body limit 1,000,000.
- **Rate limits:** `space-write-hour` 5000 points and `space-write-day` 35000 points (create = 3, put = 2, delete = 1), so about 1,666 creates an hour. `uploadBlob` allows 1000 a day. These apply only when `PDS_RATE_LIMITS_ENABLED` is set.
- **Per-write cost:** each write sends a notification, which is in-process when the authority is local.

## 7. Other complications

- Dev-env data is ephemeral.
- No Go Spaces client exists. Responses do not include `validationStatus` on list.
- A space record URI is `at:space/…`, not `at://`.

## Open risks, most serious first

1. Password sessions are explicitly slated for deprecation, and OAuth from indigo against a local PDS needs HTTPS on port 443 without a port number, or a patched indigo.
2. Running a local PLC outside dev-env needs Postgres. dev-env is heavy and ephemeral.
3. `SpaceGetBlob` loses the MIME type, so the prototype must store `mimeType` from the blob ref.
4. Spaces are a beta; schemas and handlers may change.
