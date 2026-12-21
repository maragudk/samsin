# Research on AI conversations on atproto

On 2026-12-20 the lead (maragubot) asked what Lexicons already exist on atproto for AI conversations, whether a Space is a sensible unit for one conversation, and how experimental namespaces are handled. Sections 1 to 3 and the design lessons are a research sub-agent's report, trimmed on 2026-12-21, with its own confidence markers.

On 2026-12-21 Markus decided to design samsin's own Lexicons and asked that other projects' designs not guide them. The descriptions of those designs were removed from this note. What remains is what the research found about the protocol.

## 1. Similar efforts exist

Similar efforts exist, and most of them appeared within the last few months. They include gel.chat (`chat.gel.assistant.*`), `network.sharedcomputer.chat.*`, Languid (`ai.languid.conversation.*`), `click.aligned.chat.*`, and Tiles (`run.tiles.chat.sessionSnapshot`). The sub-agent also saw `chat.atagents.*`, `xyz.quasigod.lab.letta.message`, `at.ellich.agent.message`, `place.hud.chat.message`, and `app.relayhouse.conversation`. This note does not describe their designs.

## 2. One Space per conversation?

- **Cost per Space and limits.** *Verified in the reference PDS source,* in `packages/pds/src/actor-store/db/migrations/002-spaces.ts` and `space-policy/manager.ts`.
  - `createSpace` has **no `rateLimit` of its own**. Compare `createRecord`, which costs 3 points against `space-write-hour` and `space-write-day` (`api/com/atproto/space/createRecord.ts`).
  - A `personalspace` that publishes nothing costs two rows in the actor's SQLite: `space` and `space_policy`.
  - `applyWrites` returns early with `if (writes.length === 0) return null`, so `space_repo`, `space_writer`, and the oplog only get rows on the first write.
  - Deleting a Space leaves the `space` row as a tombstone.
  - Neither the proposal nor the source sets a cap on Spaces per account. The sub-agent's inference is that only the PDS-wide global limits apply.
- **`listSpaces`** returns spaces that the caller "has written to or is the authority for". It filters by `spaceType` and `spaceDid` only, takes `limit` up to 100, and orders by `space.uri asc`. With TID skeys that means oldest first, with no reverse option. Its `spaceView` contains only `space`, `repoRev`, `data`, and `spaceRev`. **There is no name and no created time.** The table has a `createdAt` column but does not return it. Metadata therefore has to live in a record. *Verified:* `lexicons/com/atproto/space/listSpaces.json` and `actor-store/space/reader.ts:69-109`.
- **Granularity:** none of the atproto.com guides (spaces, spaces-data) or the proposal advise on it. The proposal's examples are forums keyed by slug (`skey=default`) and "group chats". *Verified.*
- **`personalspace` to `memberspace`:** `updateSpace` "Replace[s] the policy… Changing to a different policy type discards state held by the previous policy". The policy is not part of the Space URI, so records stay where they are and keep their URIs. *Verified:* `updateSpace.json` and `manager.ts:74-98`.
- **Sub-ranges in `listRecords`:** the Lexicon has only `collection`, `limit` (up to 1000), `cursor`, and `excludeValues`. There is no rkeyStart, rkeyEnd, or `reverse`.
  - The handler orders by `uri desc`, so newest first within a collection when keys are TIDs.
  - It returns `cursor: records.length < limit ? undefined : records.at(-1)?.uri`.
  - `rangeBefore` accepts *any* well-formed AtUri as the cursor (`cursor < range.lt ? {lt: cursor}`). In the reference PDS, a client can therefore build `at:space/…/{did}/{collection}/{rkey}` and list everything below that rkey. This is not documented and the cursor is meant to be opaque, so do not rely on other hosts doing the same. *Verified:* `actor-store/space/reader.ts:146-184` and `uri-range.ts`.
- **Keys:** `skey` follows record-key syntax up to 512 bytes ("a slug, a TID, a cryptographic identifier, or a reserved string such as `self`"). `createSpace` generates a TID when no skey is given, and the handler does not check skey against the space type's `key`. Space type `key` values follow the record key types: tid, nsid, literal:x, and any. *Verified:* proposal README §"Space key", `createSpace.ts`.


## 3. Experimental namespaces

- The style guide says: "If an endpoint is experimental, unstable, or not intended for interoperability, indicate that in the NSID name (eg, include `.temp.` or `.unspecced.`)" and "Experimental schemas and projects can use variant NSIDs". Breaking changes get a new NSID with a `V2` suffix. Bluesky itself uses `com.atproto.temp.*`. *Verified:* https://atproto.com/guides/lexicon-style-guide and `lexicons/com/atproto/temp/`.
- Our skill notes say a Lexicon "counts as published once a third party has adopted it". The publishing guide says nothing about drafts or migration. *Verified:* https://atproto.com/guides/publishing-lexicons
- The sub-agent found no documented migration from experimental to stable NSIDs.
- **Cost of using the final names now (inferred):** Space records never reach the firehose, and nothing is published until `goat lex publish` runs or a DNS `_lexicon` record exists. So private test data under `org.samsin.*` binds only us. The real costs:
  - Test records stay in the PDS until deleted.
  - OAuth `space:` scopes name the space-type NSID.
  - A renamed space type means new Spaces, because the type is part of the Space URI, so records would have to be copied.
  - The cheap option is an `org.samsin.temp.*` prefix that we rename before publishing anything.


## Design lessons

1. If we choose one Space per conversation, titles and dates have to live in a record, because `listSpaces` returns neither and can only page oldest first.
2. TID rkeys make `listRecords` return newest first within a collection.
3. A record cannot move from one Space to another without being copied. So sharing a single conversation later only works if each conversation has its own Space.
4. Renaming a space type later means migrating data, because the type is part of the Space URI.
