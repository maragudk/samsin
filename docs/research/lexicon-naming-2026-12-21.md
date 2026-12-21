# How Lexicon authors name a container and its items

On 2026-12-21 Markus preferred nesting parts under the conversation in the Lexicon names, and said: "Subagent-research what e.g. Bluesky does." What follows is a research sub-agent's report as delivered, with its own confidence markers (verified, with file path or URL, or from memory).

The lead's brief put two shapes on the table, and the report refers to them by letter:

- **(a) nested group:** `org.samsin.alpha.conversation.meta` and `org.samsin.alpha.conversation.part`, so `conversation` is a group, not a record.
- **(b) siblings:** `org.samsin.alpha.conversation` (a record) and `org.samsin.alpha.part` (a record).

A third shape, `org.samsin.alpha.conversation` as a record and `org.samsin.alpha.conversation.part` under it, was described in the brief as advised against by the official style guide, and the sub-agent was asked to confirm that.

Paths below point into `/private/tmp/claude-502/s/571610289843/scratchpad/`, a session scratch directory that will not survive. The clones can be recreated from the named repositories (bluesky-social/indigo and bluesky-social/atproto).

**Caveat:** the atproto clone holds only `com/atproto` and `tools/ozone`. `app.bsky` and `chat.bsky` now live in bluesky-social/bsky. The sub-agent used the indigo copy at `/private/tmp/claude-502/s/571610289843/scratchpad/src/indigo/lexicons/` instead, and read the record types and keys from the JSON.

## 1. Bluesky

Verified from the indigo copy and the atproto clone.

| Relationship | NSIDs | Shape |
|---|---|---|
| list and items | `app.bsky.graph.list`, `.listitem`, `.listblock` | siblings in the `graph` group. `listitem` is a flat name, not `list.item`. |
| starter pack | `app.bsky.graph.starterpack` | a single record that refs a list |
| post and its gates | `app.bsky.feed.post`, `.threadgate`, `.postgate` | siblings. Same rkey as the post, no nesting. |
| feed generator | `app.bsky.feed.generator` | one record, key `any` |
| profile and status | `app.bsky.actor.profile` and `.status` (both `literal:self`) | siblings |
| declarations | `chat.bsky.actor.declaration`, `app.bsky.notification.declaration` (`literal:self`) | the group holds a self-keyed record |
| labeler | `app.bsky.labeler.service` (`literal:self`) | the group holds a self-keyed record |
| `chat.bsky.convo.*` | procedures and queries only, no records (from memory) | the group *is* the container concept |
| spaces | `com.atproto.space.policy` (`literal:self`), `com.atproto.memberspace.member` (key `any`), `com.atproto.memberspace.policy`, `com.atproto.managedspace.policy` (object defs, not records) | nested group. The group is the container name. The self-keyed metadata record is called `policy`. Methods are `exportSpaceMeta` and `importSpaceMeta`. |

Bluesky uses the sibling shape inside a topical group. Containers are never groups whose items are nested records.

**Record and prefix collision in Bluesky:** none. The sub-agent scanned every record NSID in the indigo copy, including `site.standard`, and found no record that is also a prefix of another NSID. For the spaces Lexicons, it checked only the atproto clone.

## 2. Other projects

- `site.standard.*` (verified, indigo copy): `publication` and `document` are siblings. Sub-groups hold `graph.subscription`, `graph.recommend`, and `theme.basic`. There are no collisions.
- `pub.leaflet.*` (verified, GitHub tree): `publication`, `document`, `comment`, and `content` are siblings. There are groups `blocks.*`, `graph.*`, `interactions.*`, and `poll.definition`/`poll.vote`.
- `community.lexicon.calendar.event` and `.rsvp` (verified, GitHub): siblings. `community.lexicon.app.profile` is a profile record.
- `com.whtwnd.blog.entry` (verified, GitHub): a record inside a `blog` group.
- `fyi.unravel.frontpage.{post,comment,vote}` (verified, GitHub): flat siblings.
- Tangled (`sh.tangled.repo`, `repo.issue`, `repo.pull`): from memory, and the sub-agent couldn't fetch it. It believes Tangled nests items under the container, for example `sh.tangled.repo.issue` next to the record `sh.tangled.repo`. If true, that is the collision case, so check it before relying on it.
- Atmosphere Groups (`meta`, `members`): not verified. lexicon.garden search only listed unrelated names, and the sub-agent did not open atmospheregroups.org. Roomy: not checked.

## 3. Names for the metadata or self record

Rough counts from what the sub-agent read:

- `profile`: about 4 (`app.bsky.actor`, `community.lexicon.app`, and similar).
- `declaration`: 3 in Bluesky, plus `contentVisibilityDeclaration`.
- `service`: 1 (`labeler`).
- `policy`: 1, in the spaces group.
- `status`: 1.
- `meta`: 0 as a record. It appears only in the method names `exportSpaceMeta`/`importSpaceMeta`, plus Atmosphere Groups (unverified).
- `self`: 0 as an NSID name. It is only a rkey (`literal:self`).
- The container's own name: common, as the sibling shape (`list`, `publication`, `repo`, `conversation`).

## 4. Style guide

Verified, https://atproto.com/guides/lexicon-style-guide, fetched via a WebFetch summary, so the wording may be condensed.

- Grouping: "schemas of all types can have that grouping represented in the NSID hierarchy." Its examples are `app.bsky.feed.*` and `app.bsky.graph.*`.
- Collision: it warns against "defining both `app.bsky.feed` (as a record) and `app.bsky.feed.post` (with `app.bsky.feed` as a group)." It also says to "Avoid conflicts and confusion between groups, names, and definitions."
- Naming: "Use singular nouns for `record` schemas" (`post`, `like`, `profile`). The page says nothing about `meta`.
- That confirms the third shape is discouraged. Re-read the exact paragraph on the page before quoting it in the spec.
- Publishing (verified, https://atproto.com/guides/publishing-lexicons): "Each unique namespace prefix requires its own DNS TXT record, pointing to your DID." The example has separate `_lexicon.toy.app` and `_lexicon.like.toy.app` records. Shape (a) therefore needs `_lexicon.conversation.alpha.samsin.org` as well as the `alpha` one. That is cheap, but it is one more record.

## 5. Verdict

Shape (b), siblings, is the more conventional one. Bluesky, `site.standard`, Leaflet, and Frontpage all use it, and a group never doubles as a record. Shape (a) is legitimate, and the spaces Lexicons come close to it, with the group as the container and a `policy` record inside. `meta` is not idiomatic as a record name, because the sub-agent found no established `meta` record. The nearest are `profile` and `declaration`, and the container's own name is the most common.
