# Reading part of a Space

On 2026-12-21 the lead (maragubot) had said that a PDS cannot filter inside a Space. Markus doubted it: "Could you subagent-research the 'filter inside a Space' aspect? That sounds a bit odd to me. A Space is designed to hold a whole Facebook Groups-ish thing, for example." What follows is a research sub-agent's report as delivered, with its own confidence markers.

The lead's brief described the layout under test as layout (A): one Space per named agent, owned by the user's DID, holding all conversations with that agent, with one `conversation` record per conversation plus many small `part` records (one record per piece of text, image, tool call, tool result, or thought), each part pointing to its conversation. The brief asked whether (A) is workable, by what read path, and whether the statement "a PDS cannot filter inside a Space" is accurate, misleading, or wrong.

## Sources and labels

Sources: atproto @c359beb (2026-12-18, the latest main), proposals @9624615, the jetstream-spaces README (pushed 2026-12-19), and the atproto.com guides fetched on 2026-12-21. Labels: **[src]** verified in source, **[doc]** stated in docs or the proposal, **[inf]** the sub-agent's inference.

## 1. Read operations

- `listRecords` takes `space`, `repo` (required), `collection?`, `limit` (1–1000, default 50), `cursor`, and `excludeValues` (lexicons/com/atproto/space/listRecords.json) [src].
  - It has no rkey range, prefix, reverse, time, or field parameter. The cursor is a bare `"string"`, and the Lexicon does not say it is opaque [src].
  - Handler: `cursor: records.length < limit ? undefined : records.at(-1)?.uri`. The cursor is the last record's full space at-uri, and the handler returns one only when the page is full [src] (packages/pds/src/api/com/atproto/space/listRecords.ts).
  - Reader: it checks only `isAtUriString(cursor)`, then runs `rangeBefore(collectionRecordRange(...), cursor)` with `.where('uri','>',gt).where('uri','<',lt).orderBy('uri','desc')` (actor-store/space/reader.ts, uri-range.ts) [src].
  - So the order is **rkey descending** within one repo and collection. That is newest first only if keys are TIDs. Each call reads one user's repo, not the whole Space [src].
- `getRecord` takes `space, repo, collection, rkey`. It has no `cid` parameter [src].
- `listRepoOps` takes `since` (a TID), `limit` (1–1000, default 100), `cursor` (`rev/idx`), and `excludeValues`. It returns ops in rev order, plus the current commit [src].
- `getRepo` returns a STAR archive and takes no paging parameters. `getLatestCommit` returns `{ver, repo, space, rev, data}` [src].
- The sub-agent found no issue, PR, or proposal text about `rkeyStart`/`rkeyEnd`, reverse, prefix listing, or queries for Space repos. The only related PR is #5527, which optimized listRecords pagination using the URI index.

## 2. Intended read path for a large Space

- The proposal says apps sync: "an application presenting a space pulls each member's repo from its host, assembles the view"; a syncer "keeps its own copy"; and "applications may choose how much and which data they wish to index" [doc].
- jetstream-spaces "runs next to your app's backend… keeps them in a private archive, and serves them back to your app" [doc].
- The spaces-data guide shows only `space.list(nsid,{limit})` and `get`. Filtering is not covered [doc].
- The private-app tutorial's Node server calls `calendar.list(event.$type)` on every request, with no local DB [doc].
- No source describes a thin client reading part of a large Space. The forum model assumes a syncing backend with its own index [inf].

## 3. Record-key trick

- Rkey syntax: `^[a-zA-Z0-9_~.:-]{1,512}$`, and `.` and `..` are not allowed (packages/syntax/src/recordkey.ts) [src].
- With keys shaped `<convTID>.<partTID>`, the reference PDS lets a client start listing just past one conversation with a hand-made cursor:
  - Cursor: `{space}/{did}/{collection}/{convTID}.~`. `~` sorts after every TID character, and the cursor passes the at-uri check.
  - Page descending and stop when the prefix changes. That costs about ⌈parts/1000⌉ requests, read straight off the uri primary key [src + inf].
- **The spec does not guarantee this.** It relies on the cursor format and the uri-ordered implementation; other hosts may use opaque cursors [inf].
- The portable route is `getRecord` on keys the client can predict, for example sequential `<convTID>.0001…`, or a list of part keys stored in the conversation record. That costs one request per part [inf].

## 4. Incremental sync for a CLI cache

- `getLatestCommit` is one call to compare revs. Then `listRepoOps?since=rev` returns values inline, up to 1000 per page [src].
- Retention: the spec says "a repo host may compact or drop it, retaining only a backfill window. It is also reset on account migration" [doc].
  - The reference PDS deletes oplog rows only in `importRepo`, `clearRecords`, and `deleteSpace` (transactor.ts:93, 396, 428). In practice it keeps the log forever [src].
- Full refetch of 50,000 small records [inf]:
  - `getRepo`: one streamed STAR, about 15–25 MB at roughly 300–500 B per record.
  - `listRecords`: 50 pages; JSON makes it maybe 1.5–2× larger.
  - `excludeValues` listing plus a diff is the healing path the proposal describes (§Full-state recovery).

## 5. Old versions of a record

- Space: `space_record` keeps one row per uri. The oplog stores `cid` and `prev` but joins values "only [to] the record's *current* value… stale value is left off". `getRecord` takes no cid. **Old versions cannot be fetched** [src].
- Public repo: `com.atproto.repo.getRecord` has `cid` ("The CID of the version of the record"). The PDS does `record INNER JOIN repo_block … where record.cid = cid`, and the `record` table holds only the current version. So `cid` works as a precondition and old versions return not found [src] (actor-store/record/reader.ts:137).

## 6. Links between Spaces

- `at-uri` accepts both `at:space/{did}/{type}/{skey}` and the full record form. `space-ref` covers a Space alone. "Both forms are valid under the existing at-uri Lexicon string format" [doc].
- `strongRef` is at-uri plus cid, so it can point into a Space [inf].
- Rules: "labels referencing records across space boundaries must be ignored" [doc]. A reader also needs access to the target Space to resolve the link [inf].

## 7. Limits on one large Space versus many small ones

- No record-count limit in source. STAR limits each value to 1 MiB and each key to 4 KiB [doc].
- Commits use LtHash. Each write updates a 2 KB state stored per repo, so commit cost does not grow with repo size [inf from src].
- **Write rate limits are per DID across all Spaces**: 5,000 points/hour and 35,000/day, with create=3, put=2, delete=1 (pds/src/rate-limits.ts) [src].
  - That allows about 11,600 creates per day, whatever the layout.
  - `applyWrites` allows at most 200 writes per call [src].
- Splitting into many Spaces doesn't help this limit. Very fine-grained part records count against it [inf].
- The docs say a Space is "an authorization and sync boundary representing a shared social context" [doc]. Nothing favors one layout on performance grounds [inf].

## Verdict

Layout (A) works for a client with no backend, but not by asking the PDS for one conversation. The read path that is designed and portable is to keep a local cache: one `getRepo` (or paged `listRecords`) to fill it, then `getLatestCommit` and `listRepoOps?since=` to stay current. For 50,000 small records that is cheap. Per-conversation reads straight from the PDS are possible only through the crafted-cursor trick, which depends on how the reference PDS happens to work, or through `getRecord` calls on keys the client can predict.

The lead's statement "a PDS cannot filter inside a Space" is **mostly accurate but misleading** in a few ways:

- There is no query or range API, and listing goes by collection only.
- The order is rkey-descending, not strictly newest-first.
- In the reference PDS the cursor is a plain at-uri, so a client can seek to any key.
- Every read is per user repo.

The owner's intuition is right that Spaces are built for forum-sized data. The design expects that data to be read by syncing it into the app's own index, not by querying the PDS. Two other findings matter more for the design than the read path:

- The per-DID write rate limit applies whatever the layout.
- There is no access to old record versions, in Spaces or in the reference PDS for public repos.
