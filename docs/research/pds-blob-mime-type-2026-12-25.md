# Can we force the MIME type of a blob in a PDS?

Markus asked on 2026-12-25 to "research in a subagent whether we can force the mime type in a PDS. Otherwise we should consider making an issue upstream, keep a note of that if so." Only he decides whether to raise anything upstream, and only he does it. Nothing was posted anywhere for this note.

**How it was done.** Source, specs, and issues were read on 2026-12-25. The claims about the reference PDS were then tried on the local test network (`@atproto/pds` 0.7.2, `file-type` 22.4.0) with new accounts and made-up text.

**Verified** means read in source or documentation, or run; "run" says it was run on the test network. **Likely** means inferred, and says from what. **Unknown** means not found.

**Since then**, on 2026-12-25: Markus agreed that a record says what a blob is, whatever type the PDS gave it, and `org.samsin.alpha.defs#blob` has a `mimeType` for it, which he then made required. The prototype always writes it and reads by it alone, so what this note says of the prototype refusing a text no longer holds. It names a blob as the type the PDS has for it, and learns that type from the text of the `InvalidMimeType` error where the answer to the upload was wrong, since nothing else tells it (`space/content.go`).

## Summary

- **The stored type cannot be forced on the reference PDS.** No header, parameter, or setting does it. If the PDS recognizes the first bytes, its type wins; the client's `Content-Type` is only the fallback.
- **The type in the record can be, by a detour.** The PDS compares the two only until the blob is first referenced. After one record has named the blob with the sniffed type, another record can name it with any type. This works in a Space and in the public repository, but it is a gap in the check, not a promise.
- **Ordinary prose is affected, not just odd files.** A text starting "BMW makes cars" is stored as `image/bmp`, "MAC addresses" as `audio/ape`, "SQLite is" as `application/x-sqlite3`, and "The free tier" as `video/quicktime`.
- **The spec allows the sniffing** ("may"), and does not say that a record must repeat the stored type.
- **It is known upstream.** [Issue #4322](https://github.com/bluesky-social/atproto/issues/4322) and [pull request #4392](https://github.com/bluesky-social/atproto/pull/4392) ask to drop the comparison. Both have been open since November 2025, with no reply on either. Neither mentions plain text being mistaken for something else.

## 1. What the reference PDS does

Links are to `bluesky-social/atproto` at commit `6470e09` (2026-12-24, `@atproto/pds` 0.7.3). The compiled blob and Space transactors in the published 0.7.2 and 0.7.3 packages are identical, so the runs below apply to both, given the same `file-type`. All **Verified**.

- **Upload.** [`uploadBlob.ts`, lines 24–54](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/api/com/atproto/repo/uploadBlob.ts#L24-L54) passes the client's type to `uploadBlobAndGetMetadata` as `fallbackMime`.
- **The decision.** One line, [`transactor.ts` line 112](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/actor-store/blob/transactor.ts#L112): `mimeType: typeDuplex.fileTypeResult?.mime || fallbackMime`. The sniffed type always wins when there is one. The client's type is used when nothing is recognized or the sniffer fails.
- **The sniffer** is the npm package `file-type`, wrapped in [`FileTypePassThrough`, lines 448–506](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/actor-store/blob/transactor.ts#L448-L506). The repository's lock file has 22.0.1 and `package.json` allows `^22.0.1`; our test network has 22.4.0.
- **How much it reads.** It looks at 32 bytes, then 256, then 512, in a buffer of 4,100. For some formats, such as ZIP or a file with an ID3 tag, it follows the format further in (`source/index.js` in 22.4.0).
- **What it is made for.** Its [readme](https://github.com/sindresorhus/file-type) says: "This package is for detecting binary-based file formats, not text-based formats like `.txt`, `.csv`, `.svg`, etc." and "a best-effort hint".
- **The check on a record.** [`verifyBlob`, lines 511–528](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/actor-store/blob/transactor.ts#L511-L528) throws `InvalidMimeType` if the record's `mimeType` is not exactly the stored one.
- **When it is checked.** [`verifyBlobAndMakePermanent`, lines 308–358](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/actor-store/blob/transactor.ts#L308-L358) calls it only `if (found.tempKey)`, that is, while the blob is in temporary storage and no record has claimed it.
- **Repository and Space are the same.** There is one `uploadBlob` for both. The Space's writer calls the same `verifyBlobAndMakePermanent` ([`space/transactor.ts` line 309](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/actor-store/space/transactor.ts#L309)). One difference: a Space handles the blobs of a batch one after another, the public repository up to 20 at a time.
- **Why it is there.** [Pull request #395](https://github.com/bluesky-social/atproto/pull/395) (December 2022) gives the reason: "There was a concern that a user could supply a bad mimetype & screw up bookkeeping for future uploads of the same bytes."

### What a text gets stored as

Run: each text was about 23,000 bytes and sent as `text/plain`.

| The text starts with | Stored as |
|---|---|
| `BMW makes cars` | `image/bmp` |
| `GIFs are` | `image/gif` |
| `MAC addresses` | `audio/ape` |
| `SQLite is` | `application/x-sqlite3` |
| `The free tier`, `The wide road` | `video/quicktime` ("free" or "wide" at byte 4) |
| `solid ground` | `model/stl` |
| `DSD audio` | `audio/x-dsf` |
| `MZ` | `application/x-msdownload` |
| `<?xml version="1.0"?>` | `application/xml` |
| `%PDF-1.4` | `application/pdf` |
| `%!PS` | `application/postscript` |
| `{\rtf1` | `application/rtf` |
| `BEGIN:VCALENDAR` | `text/calendar` |
| `WEBVTT` and a newline | `text/vtt` |
| `-----BEGIN PGP MESSAGE-----` | `application/pgp-encrypted` |
| `G`, with another `G` at byte 188 | `video/mp2t` |
| `Hello`, `{"a":1}`, `#!/bin/sh`, `<svg xmlns=`, `<!DOCTYPE html>` | `text/plain`, as sent |

The list is not complete; the sniffer knows many more formats. How often real conversations hit one is **Unknown**.

### A second trap: the first upload decides

If the same bytes were uploaded before and not yet referenced, the old type stays in the database, but the answer to the second upload shows the new type ([`trackUntetheredBlob`, lines 119–155](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/actor-store/blob/transactor.ts#L119-L155)). Run: a text sent as `application/json` and then as `text/plain` was answered with `text/plain`, and a record saying `text/plain` was refused with "Expected: application/json, Got: text/plain". So an app that checks the type in the upload's answer, as our `space/content.go` does, can still be refused. **Verified**, by source and run.

## 2. Can a client force the type?

| Attempt | Changes the stored type? | Basis |
|---|---|---|
| `text/plain; charset=utf-8` | No. Parameters are dropped before the type is used. | Verified: source ([`normalizeMime`](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/xrpc-server/src/util.ts#L488-L495)), run |
| `application/octet-stream`, `text/markdown`, `application/json`, `*/*` | No, still `image/bmp` | Verified: run |
| No `Content-Type` | No, the upload is refused (400) | Verified: run |
| `X-Content-Type-Options: nosniff`, `Content-Disposition` | No, ignored | Verified: run |
| A parameter on `uploadBlob` | There is none in the Lexicon | Verified: source |
| `Content-Encoding: gzip` with a compressed body | No. The PDS unpacks it, then sniffs. | Verified: run |
| A setting of the PDS | There is none. The only setting for uploads themselves is `PDS_BLOB_UPLOAD_LIMIT`; the other blob settings are about storage. | Verified: source (`config/env.ts`, `config/config.ts`) |
| A byte order mark first | No, the sniffer skips it | Verified: source, run |
| A space or newline first | Yes, for `BMW`. But it changes the text, and it only moves the bytes: signatures at a later position can still match. | Verified: run, source |
| Compressing the text and storing that | It is always `application/gzip`, whatever the text | Verified: run |

### The detour: the type in the record

All **Verified**, by run, in a Space and in the public repository unless said otherwise. The text started with `BMW`.

1. A record with the blob as `text/plain` was refused: `InvalidMimeType`.
2. A record with the blob as `image/bmp`, the type the upload returned, was accepted.
3. A second record with the same blob as `text/plain` was then accepted. So was one with `made/up`.
4. The first record could then be deleted. The second and the blob stayed.
5. Creating a record with `image/bmp` and replacing it with `putRecord` as `text/plain` worked too.
6. Both records in one `applyWrites`, the `image/bmp` one first, worked in the Space and was refused in the public repository.

`getBlob` still answers `Content-Type: image/bmp`. Only the record says `text/plain`.

How long this lasts is **Unknown**. [Pull request #5829](https://github.com/bluesky-social/atproto/pull/5829) (open) reworks this code, but as read today it still compares types only for blobs in temporary storage. A PDS that made the check consistent would close the detour for new records. Records already written would **likely** be safe, also in a move to another PDS, since importing a Space does not compare types (comment on `importRepo` in `space/transactor.ts`: "associated without being checked").

## 3. What the protocol says

All **Verified**, from the source of atproto.com at `bluesky-social/atproto-website` commit `1715cd5` (2026-12-23).

**Sniffing is allowed, not required.** [Blob spec](https://atproto.com/specs/blob): "Servers may sniff the blob mimetype to validate against the declared `Content-Type` header, and either return a modified mimetype in the response, or reject the upload." [XRPC spec](https://atproto.com/specs/xrpc): "The server may implement content type sniffing at the upload step and return a MIME type different from any `Content-Type` header provided".

**The type is not a hard fact.** Blob spec: "The size and CID are deterministic and must be valid and consistent. The MIME type is somewhat more subjective: it is possible for the same bytes to be valid for multiple MIME types."

**Whether the record must repeat the stored type is not stated.** The nearest text is in the blob spec: "The upload blob can now be referenced from records by including the returned blob metadata in a record. When processing record creation, the server extracts the set of all referenced blobs, and checks that they are either already referenced, or are in temporary storage." That a client should copy the returned type is a fair reading. That a server must refuse another is not written.

**What `accept` is checked against.** [Lexicon spec](https://atproto.com/specs/lexicon): "list of acceptable MIME types. […] Use `*/*` to indicate that any MIME type is accepted." It does not say which type is compared. The XRPC spec says only that "Constraints like MIME type and file size are only validated at this second step", when the record is written. In the reference code it is the `mimeType` in the record ([`BlobSchema`](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/lex/lex-schema/src/schema/blob.ts#L77-L80)), and only for Lexicons the PDS knows. It does not know ours, and ours says `*/*`, so `accept` plays no part here.

The [data model](https://atproto.com/specs/data-model) requires `mimeType` in a blob reference, not empty: "`application/octet-stream` if not known".

## 4. Other PDS implementations

**Verified** from source only; none was run.

| PDS, commit | Sniffs? | Compares the record's type? |
|---|---|---|
| [rsky](https://github.com/blacksky-algorithms/rsky/blob/6d95162a37040bc8cc91df33caf6404f664f8c50/rsky-pds/src/actor_store/blob/mod.rs) `6d95162` | Yes, with the Rust library `infer`; the sniffed type wins | Yes, `InvalidMimeType`, and only while the blob is temporary |
| [cocoon](https://github.com/haileyok/cocoon/blob/4427479f4f5b747002ed3b13063a5430bda57124/server/blob_verify.go) `4427479` | Yes, the sniffed type wins | Yes, with the same message, and only while the blob is unreferenced |
| [cirrus](https://github.com/ascorbic/cirrus/blob/758b7bd8b8df0791cbfca164e264b5eed9822e53/packages/pds/src/format.ts) `758b7bd` | Yes, a short list of its own that includes `GIF`; the sniffed type wins | No such error found in its source |
| [pegasus](https://github.com/futurGH/pegasus/blob/95bb2c20be1a3b508aa18c9e608eb8374e89153d/pegasus/lib/api/repo/uploadBlob.ml) `95bb2c2` | Only when the client sends no type; the client's type wins | No such error found |
| [millipds](https://github.com/DavidBuchanan314/millipds/blob/faf0c36ba65183eba47c1d4f50d084aa11f4ce95/src/millipds/atproto_repo.py) `faf0c36` (October 2025) | No. The type is echoed back, not stored. | No, it has nothing to compare |

So an app cannot assume either behaviour. Three of the five sniff, each with its own list, and the detour's gap is also in rsky and cocoon.

## 5. Is it known upstream?

State as of 2026-12-25. **Verified**, by reading each.

| Link | State | What it says |
|---|---|---|
| [Issue #4322](https://github.com/bluesky-social/atproto/issues/4322), "Allow incorrect mime types in records" | Open since 2025-11-02, no comments | Asks the PDS to accept any valid type in the record, or to document `InvalidMimeType` |
| [Pull request #4392](https://github.com/bluesky-social/atproto/pull/4392) | Open since 2025-11-28, no comments or reviews | Removes the comparison. By the author of #4322. It was written against older code, so it would **likely** need reworking. |
| [Discussion #1213](https://github.com/bluesky-social/atproto/discussions/1213), "Blobs should not have an associated mime-type" | Open, June 2023 | bnewbold of the atproto team: "One mitigation is to allow clients to indicate the type when they upload, and have the server verify against the provided type, instead of guessing from scratch." |
| [Issue #3151](https://github.com/bluesky-social/atproto/issues/3151) | Closed 2026-01-19 | Text containing `<svg` made the upload fail. Fixed by [#4560](https://github.com/bluesky-social/atproto/pull/4560), which notes "MIME sniffing in general still occurs". Some commenters asked for the client's type to win. |
| [Pull request #6231](https://github.com/bluesky-social/atproto/pull/6231) | Merged 2026-12-24 | The team's own tests failed now and then, because random bytes were taken for `audio/mpeg`. The tests were changed, not the PDS. |
| [Issue #4199](https://github.com/bluesky-social/atproto/issues/4199) | Open since 2025-09-12 | A contributor: "the more-correct way to know a blob's mime type is to look at the lexicon Blob reference in the record(s)" |

A [blog post from November 2024](https://danielmangum.com/posts/this-website-is-hosted-on-bluesky/) shows the same error text. Searches of the community forum (now discourse.atmosphere.community) for `mimetype`, `blob mime`, `uploadBlob`, `sniff`, and `InvalidMimeType` found nothing on this. No report was found of plain text taken for a binary format. Search can miss things, so that is **Likely**, not certain.

## 6. Ways out for samsin

Options, not a decision. The behaviour differs between PDSes, so an option that needs no particular type is the sturdier one.

### With the PDS as it is

**A. Take the sniffed type, and let the record say it is text.** For example a third form of content beside `text` and `blob`, as already proposed in `docs/TODO.md`.
- For: works on every PDS above; the text is stored exactly; no extra writes.
- Against: a Lexicon change, which is Markus's to agree; a general tool that only looks at the blob sees an image; the description "Its MIME type says what it is" would not hold for text.
- An app must still handle the second trap in section 1: on `InvalidMimeType`, try again with the type the error names.

**B. The detour.** Write a record with the sniffed type, then the real one with `text/plain`, then delete the first.
- For: no Lexicon change; the text is stored exactly; the record is right.
- Against: relies on a gap that may close; up to three writes instead of one, and a stray record if the app stops midway; syncing apps see the stray record come and go; `getBlob` still says `image/bmp`.

**C. Compress every long text.** Always `application/gzip` on the reference PDS.
- For: predictable; saves space.
- Against: the record must still say that it is text, so it needs A's Lexicon change as well; every reader must unpack; the blob's bytes and hash are no longer those of the text, though the text comes back exact; other PDSes may name the type differently (**Unknown**).

**D. Put something in front, such as a newline.**
- Against: the stored text is not the text received, which the spec rules out unless the Lexicon defines the prefix; signatures at later positions can still match; every reader must know to remove it.

**E. `application/octet-stream`.** Does not help: the sniffed type wins over it too.

**F. Hold longer text in the record.** The limit of 20,480 bytes is ours; the PDS takes a Space record of up to 1 MiB.
- For: fewer texts reach a blob.
- Against: only makes the problem rarer; larger records; a Lexicon change.

**G. Refuse the text**, as the prototype does now.
- Against: a message starting "BMW" or "The free" cannot be stored once it is long enough.

### On a PDS we run

There is no setting to change. It would take a patched PDS, small in itself: prefer the client's type in line 112, or drop the comparison in `verifyBlob`. It helps only the accounts on that PDS, and samsin's data is meant to work on any. **Likely**; no patch was tried.

### Upstream

Any one of these would solve it for the reference PDS:
1. Drop the comparison in `verifyBlob`, as #4392 does. The record then says what its author means.
2. Let the client's type win when it is specific, and sniff only for a missing type, `*/*`, or `application/octet-stream`.
3. Leave the client's `text/*` types alone, since the library is not made for text.

Options 2 and 3 meet the concern in #395 only in part: a wrong type from the client would be kept. There is also a security side: scopes such as `blob:image/*` are checked against the type the client declares, before sniffing. A release would then have to reach each PDS.

## 7. Draft for Markus, if he wants to raise it

**Does it seem warranted?** A new issue would mostly repeat #4322. What is new here is that everyday prose is hit, and that the check is skipped once a blob is referenced. A comment on #4322 may fit better than a new issue. The text below works as either. **Not filed.**

> **Title:** PDS: plain text blobs are stored as `image/bmp`, `video/quicktime`, etc., and can't be referenced as `text/plain`
>
> `com.atproto.repo.uploadBlob` lets the type sniffed by `file-type` override the declared `Content-Type`. For plain text this gives false matches on ordinary prose, because some signatures are only two to four ASCII characters:
>
> | Text starts with | Stored `mimeType` |
> |---|---|
> | `BMW makes cars` | `image/bmp` |
> | `MAC addresses` | `audio/ape` |
> | `SQLite is` | `application/x-sqlite3` |
> | `The free tier` | `video/quicktime` |
>
> A record that references the blob as `text/plain` is then refused with `InvalidMimeType`.
>
> **To reproduce**, against a local PDS (`@atproto/pds` 0.7.2, `file-type` 22.4.0):
>
> ```sh
> PDS=http://localhost:2583
> H=repro$RANDOM.test
> S=$(curl -s $PDS/xrpc/com.atproto.server.createAccount -H 'content-type: application/json' \
>   -d "{\"handle\":\"$H\",\"email\":\"$H@example.com\",\"password\":\"hunter2\"}")
> TOK=$(echo "$S" | jq -r .accessJwt); DID=$(echo "$S" | jq -r .did)
>
> BLOB=$(printf 'BMW makes cars.' | curl -s $PDS/xrpc/com.atproto.repo.uploadBlob \
>   -H "authorization: Bearer $TOK" -H 'content-type: text/plain' --data-binary @- | jq -c .blob)
> echo "$BLOB"
> # … "mimeType":"image/bmp","size":15}
>
> echo "$BLOB" | jq -c --arg d "$DID" '{repo: $d, collection: "org.example.note",
>     record: {"$type": "org.example.note", text: (.mimeType = "text/plain")}}' |
>   curl -s $PDS/xrpc/com.atproto.repo.createRecord -H "authorization: Bearer $TOK" \
>     -H 'content-type: application/json' --data-binary @-
> # {"error":"InvalidMimeType","message":"Referenced Mimetype does not match stored blob. Expected: image/bmp, Got: text/plain"}
> ```
>
> **Where:** the sniffed type wins in [`transactor.ts` L112](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/actor-store/blob/transactor.ts#L112), and the comparison is in [`verifyBlob`, L511–L520](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/actor-store/blob/transactor.ts#L511-L520). It only runs while the blob is in temporary storage ([L328](https://github.com/bluesky-social/atproto/blob/6470e09f69707d9c41b5b5a6db6587262b45b3fb/packages/pds/src/actor-store/blob/transactor.ts#L328)), so once one record references the blob as `image/bmp`, a second can reference it as `text/plain`.
>
> **What the spec says:** servers "may sniff the blob mimetype to validate against the declared `Content-Type` header", and the MIME type is "somewhat more subjective: it is possible for the same bytes to be valid for multiple MIME types". The `file-type` readme says it is "for detecting binary-based file formats, not text-based formats".
>
> **Question:** should a client be able to say that a blob is text? For example by keeping a declared `text/*` type, by sniffing only when the declared type is missing or generic, or by not comparing the type in the record (#4322, #4392).

The commands were run as written against our test network, with its address (`http://localhost:32583`) in the first line, and gave the output shown.

## The test network

It was not running. It was started with `make testnet-up`, used with new accounts only, and stopped with `make testnet-down`, which deletes its data. The image `samsin-testnet` was there before and is unchanged. No other atproto service was sent anything.

## Sources

All fetched on 2026-12-25.

- https://github.com/bluesky-social/atproto at `6470e09f69707d9c41b5b5a6db6587262b45b3fb`: `packages/pds/src/actor-store/blob/transactor.ts`, `packages/pds/src/actor-store/space/transactor.ts`, `packages/pds/src/api/com/atproto/repo/uploadBlob.ts`, `packages/pds/src/repo/prepare.ts`, `packages/pds/src/config/`, `packages/xrpc-server/src/util.ts`, `packages/lex/lex-schema/src/schema/blob.ts`, `packages/space/src/types.ts`
- npm packages `@atproto/pds` 0.7.2 and 0.7.3, and `file-type` 22.4.0 (`source/index.js`, `readme.md`)
- https://github.com/bluesky-social/atproto-website at `1715cd5793730366ef9e5fd8cd64ba3f679a0ef4`: the specs `blob`, `xrpc`, `lexicon`, and `data-model`
- The issues, pull requests, and discussion linked in section 5, and pull requests #395 and #5829
- The five PDS repositories linked in section 4
- From this repository: `docs/spec.md`, `docs/TODO.md`, `lexicons/org/samsin/alpha/defs.json`, `space/content.go`, `testnet/`
