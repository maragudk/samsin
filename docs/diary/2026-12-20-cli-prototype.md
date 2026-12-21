# Diary: first samsin Lexicons and a command-line prototype

samsin (from Danish "sam", together, and "sind", mind; domain samsin.org) is to become an AI assistant whose conversations belong to the user and live in their atproto account. This first task produces an experimental set of Lexicons and a command-line prototype that proves them. The goal and verification below were agreed with Markus on 2026-12-20 and are what builders work from.

## Goal

A simple interactive command-line prototype that holds a conversation with an AI agent, one turn at a time, and writes each turn as it happens into a private Space in the person's own atproto account, using a first experimental set of samsin Lexicons.

The records carry the whole session: the system prompt, what the person and the AI said, the AI's tool calls and their results, its thought parts, and images in both directions (the person sends one, the AI produces one). They are the only state. The prototype keeps nothing that can't be rebuilt from the records, so a conversation can be continued later, from another machine, with a different model, from the records alone.

Out of scope:

- The assistant product: no UI beyond the terminal, no server.
- The rest of the second brain: notes, memory, knowledge.
- Shared Spaces and public conversations. One person, one private Space.
- Stability. The Lexicons are experimental and may be thrown away.
- The live network. The prototype runs against a real PDS run locally, and real accounts are the step after.

Accepted consequence: encrypted thought parts are readable only by the provider that made them, so a different model continuing a conversation gets everything except the previous model's thoughts. The records keep them.

## Verification

Checks 1 to 5 run against a real PDS run locally, with a scripted stand-in for the model so they are repeatable and need no API keys. The PDS is never faked.

1. **The Lexicons are valid, and the records obey them.** The Lexicons pass the atproto linter, and every record the prototype wrote into the Space validates against them. Fails on any invalid Lexicon or record.
2. **The records are the only state.** Run a scripted conversation twice: once in a single sitting, once with the prototype restarted between every turn from an empty home directory, holding only the account's credentials. What gets sent to the model at each turn must be identical in both runs. Fails if anything lives outside the records.
3. **The whole session is in there.** One scripted conversation uses a system prompt, text both ways, a tool call with its result, thought parts, an image from the person, and an image from the AI. Each shows up in the records, and both images come back from the PDS intact. Fails on any missing kind.
4. **It is private.** Without the owner's access, the records and images cannot be fetched, and none of it appears in the account's public repo or on the PDS's public event stream. Fails on any leak.
5. **Another app can read it.** A fresh agent gets the Lexicons and access to the Space, and nothing else: not the prototype's code, not the defining conversation. It writes its own small reader and reproduces the conversation. Fails if the Lexicons only make sense to the program that wrote them.
6. **A different model continues.** With real models: start a conversation with one provider's model, including a tool call. Resume it with another provider's model and ask about something from the first half, including what the tool returned. Fails on an API error or a wrong answer.
7. **It's usable.** Run by Markus: start the prototype, talk for a few turns, have it use a tool, send it an image, and get one back. Quit, resume with another model, and carry on. Then look at the raw records in the Space. Fails if any step doesn't work, or if the records look wrong to him.

A check that each turn survives a kill mid-conversation was proposed and dropped by Markus as not important right now.

## Step 1: Define the task

**Author:** main

### Prompt Context

**Verbatim prompt:** I'd like to start a project for AI and human conversations on ATproto. Use your ATproto and define-task skills and let's go!
**Interpretation:** Start a new project in an empty repository. Interview Markus, agree on a goal and on how to verify it, before anything is built.
**Inferred intent:** Get the purpose and the first step of samsin right before any Lexicon exists, because published Lexicons cannot change their constraints.

### What I did

Interviewed Markus one question at a time, then agreed the goal and verification above. Along the way I started `/docs/spec.md` (the opening rule only, no entries, at his request), set up agent memory in `/AGENTS.md`, turned off Claude Code's built-in memory in `/.claude/settings.json`, and made the initial commit on `main` (`cf561ea`). A `CLAUDE.md` symlink was created and then removed at his request.

What he told me, in the order it came out:

- The project is Lexicons first, then a full assistant app with everything stored in atproto.
- Private conversations belong in the user's own Space. Shared Spaces and public conversations also make sense later; the project's own conversations should be public.
- The AI's messages must not live in a separate assistant account on another PDS. "The conversations belong to the user or their space." So the AI's output is written into the repo of the person whose app produced it, marked as AI. An AI that has its own account simply writes to its own repo like any member.
- Values: conversations belong to users, who can switch devices and apps and carry on, "much like what ATproto does to the social web". Together means humans and AIs: a second brain with AIs, and those AIs are agents. Product first: "I don't believe in building standards before actually using them." Others can consume and remix if it succeeds. The name deliberately leaves the protocol out: "nerds focus too much on the protocol, I want to build something for everyone." Never lock-in: "It's the alternative agent that keeps you because it's better and gives you freedom to choose", and that freedom includes any model from any provider, switchable mid-conversation.
- First user is Markus, then people in the atproto ecosystem.
- Lexicons are part of the spec, so he takes part in all Lexicon design.

I also had a sub-agent check, by reading current sources (not by running anything), whether a Go program can use a one-person private Space on a local PDS. Findings, against atproto `c359beb` (2026-12-18) and indigo `1d18feb`:

- Spaces arrived in `@atproto/pds` 0.6.0 with no feature flag; the distribution image `ghcr.io/bluesky-social/pds:0.4` pins pds 0.7.1.
- The simplest local PDS is the atproto monorepo dev environment (`make run-dev-env`): in-memory PLC on :2582, PDS at `http://localhost:2583`, seeded users such as `alice.test` / `hunter2`. It also starts an AppView, Ozone, Postgres, and Redis, and its data is disposable. Running the PDS image alone needs a PLC, and the reference PLC needs Postgres; pointing at the live `plc.directory` would publish real DIDs.
- A full-password session (`com.atproto.server.createSession`) is accepted by every `com.atproto.space.*` handler the prototype needs, and scope checks are skipped for such a session. App passwords are rejected. In Go: `atclient.LoginWithPasswordHost`.
- OAuth from indigo against a plain-HTTP localhost PDS fails: `atproto/auth/oauth/resolver.go` requires `https` and no port, and the default transport is public-only.
- indigo's `api/atproto` has generated calls for `SpaceCreateSpace`, `SpaceCreateRecord`, `SpacePutRecord`, `SpaceDeleteRecord`, `SpaceApplyWrites`, `SpaceGetRecord`, `SpaceListRecords`, `SpaceListSpaces`, and `SpaceGetBlob`. For our own record types use the `api/agnostic` variants, because the typed decoder fails on unregistered `$type`s. The personal policy is `&SpaceCreateSpace_Input_Policy{PersonalspacePolicy: &PersonalspacePolicy{}}`.
- The space type Lexicon does not need to be published for a password session. The PDS validates only its compiled-in schemas; an unknown `$type` gets `validationStatus: 'unknown'` and is rejected only with `validate: true`.
- Blobs are uploaded with `com.atproto.repo.uploadBlob` and referenced from a Space record; `com.atproto.space.getBlob` serves them only if referenced in that Space. `SpaceGetBlob` drops the Content-Type. `PDS_BLOB_UPLOAD_LIMIT` defaults to 5 MB.
- `listRecords` in a Space sorts by URI descending with no reverse option, so newest first within one collection with TID keys. Records are at most 1 MiB. Rate limits apply only when enabled.

### Why

The repository was empty, so nothing could be read in place of asking. The feasibility check was started when Markus moved private Spaces from "designed for" into scope, since Spaces had been in public beta for three weeks and Go has no finished client.

### What worked

Asking about values before design. Once "yours", "together", "product first", and "never lock-in" were on the table, the goal followed almost directly, and "from the records alone" became the single phrase that each value cashes out to.

Asking what samsin must never become produced the sharpest answer of the interview.

### What didn't work

I opened with design options (who authors an AI message, how much of a session the records carry) before understanding what the project was for. Markus stopped it: "You're getting a bit too concrete already. Let's talk about goals and values first." Saved as a memory in `/AGENTS.md`.

`EnterWorktree` failed in the empty repository with `Failed to resolve base branch "HEAD": git rev-parse returned no commit for HEAD`. The first files were therefore written in the main checkout and committed to `main` with Markus's go-ahead; this worktree was created afterwards.

My first two goal drafts kept private Spaces and multi-modal content as "designed for, not exercised", arguing that mixing two unknowns would make a failed trial ambiguous. Markus put both in scope. The feasibility check then showed the one-person case avoids the hard parts of Spaces (credentials, sync), so the caution was larger than the risk.

### What I learned

"Together" in the name means a human and AIs as one mind, not people with people. Multi-human conversations are something the protocol allows, not the point.

For a one-person Space the prototype only touches the user's own repo on their own PDS, so no Space credential exchange or sync is involved.

The PDS will not validate our records against our Lexicons. Verification check 1 is the only guard.

### What was tricky

"The conversations belong to the user or their space" meets a protocol fact: in a shared Space every member's writes land in their own space repo on their own PDS. A conversation can belong to a Space logically while being held physically by its members. This does not bite for a one-person Space, and will when shared Spaces come into scope.

The password route that keeps sign-in out of scope now is marked for deprecation, and OAuth cannot be rehearsed against a plain local PDS with indigo as it stands. The step to the live network inherits both problems.

### What warrants review

The feasibility findings come from reading source, not from a running PDS. The first builder should prove them end to end before building on them: create a personal Space on a local PDS with a password session, write and list a record of an unknown type, and round-trip an image blob.

The dev environment's data is disposable, which is fine for the automated checks but means Markus's own trial (check 7) only resumes conversations while that environment stays up.

### Future work

Lexicon design with Markus, one decision at a time, before a builder implements against it. The live network and real sign-in, shared Spaces, and public conversations are the steps after this task.

## Step 2: Research before Lexicon design

**Author:** main

### Prompt Context

**Verbatim prompt:** 3. I think good design starts with the data layer at the very centre, so I want to be involved in that.
**Interpretation:** Markus chose to be asked about both layers of Lexicon design: the design rules in prose in `/docs/spec.md`, and every field, name, required flag, and limit in the Lexicon files under `/lexicons/`. No builder designs a Lexicon.
**Inferred intent:** The records in people's accounts are the one part of samsin that cannot be rewritten later, so he wants each decision about them to be his.

### What I did

Wrote the two-layer rule into `/AGENTS.md`. Then, so that proposals to Markus would rest on current sources and not on memory, ran two research sub-agents and relayed their findings to him.

Provider formats and `gai` (docs checked 2026-12-20; "from memory" items were marked as such by the sub-agent):

- Anthropic Messages and Gemini `generateContent` use messages holding parts. OpenAI Responses is a flat list of typed items (`message`, `reasoning`, `function_call`, `function_call_output`, `image_generation_call`). Google calls `generateContent` legacy since June 2026; its default Interactions API is built from flat `steps`.
- Every provider requires opaque data returned verbatim and in order: Anthropic `thinking.signature` and `redacted_thinking.data`, OpenAI `reasoning.encrypted_content` with item ids and message `phase`, Gemini `thoughtSignature` on the part it arrived in. A missing Gemini signature on the first function call of a step is a 400.
- Anthropic "preserved thinking" models fingerprint `system`, `tools`, and all earlier messages into each signature. Changing any of them gives a 400 or a silently dropped block. So the system prompt and tool definitions have to be stored verbatim per conversation, with changes appended as new entries.
- Some Anthropic thinking blocks are bound to one API account and are dropped silently in another.
- Opaque reasoning cannot cross providers. Built-in tool calls (search, code execution, OpenAI image generation) cannot be replayed to another provider and must be flattened. Tool call ids differ per provider (`toolu_`, `call_`, optional in Gemini).
- Image output: Anthropic has none natively; OpenAI returns an `image_generation_call` item with base64 `result`; Gemini image models return an `inlineData` part.
- Neutral formats: the Vercel AI SDK `ModelMessage` is the closest existing shape (parts for text, file, tool-call, tool-result, reasoning, with provider data riding along). OpenTelemetry GenAI has parts but no signature field, since it is for telemetry, not replay.
- `gai` on `main` (`a495533`): `Message{Role, Parts}` with roles `user` and `model`; part types `text`, `data`, `thought`, `tool_call`, `tool_result`. It drops thought signatures and errors on a thought passed back (`errThoughtRoundTripUnsupported`), has no image output, tool results are text only, the response carries no model or response id, and the OpenAI client uses Chat Completions. An unmerged branch `worktree-thought-signature-roundtrip` adds an opaque `Part.Metadata` envelope and plumbs Anthropic and Google signatures through.

Prior art on atproto and Spaces (from Lexicon Garden summary pages and the reference PDS source):

- gel.chat, `chat.gel.assistant.*`, already ships something very close to our goal: `conversation` is a space type with key `tid`, one Space per chat; an `info` record (key `literal:self`) holds title and system prompt; `message` records hold role, a `parts` union (text, reasoning, image, file, toolCall, toolResult, toolApproval, source), `parent` as the rkey of the previous message with siblings as edits or regenerations, `model {id, provider}`, usage, and `providerData` sent back unchanged. A reply's rkey is the user message's rkey plus `.r{attempt}`, which does not sort numerically. A separate `settings` Space holds a `conversationRef` per chat as the index of all conversations.
- `network.sharedcomputer.chat.*` is nearly the same design. Languid (`ai.languid.conversation.*`) uses one private Space per agent, `thread` and `message` records, thinking parts with `signature`, and tool calls as separate records. `click.aligned.chat.*` and Tiles publish chats publicly.
- `createSpace` has no rate limit of its own and no cap on Spaces per account was found. An empty personal Space costs two rows.
- `listSpaces` filters by type and authority only, pages oldest first, and returns no name or created time, so conversation metadata must live in a record, and a list of conversations with titles needs an index.
- `listRecords` in a Space lists by collection only, newest first with TID keys, with no key range or reverse option. The reference PDS happens to accept a constructed URI as cursor; this is undocumented.
- `updateSpace` can change a `personalspace` into a `memberspace` without moving records or changing their URIs. A record cannot move between Spaces without being copied.
- A renamed space type means new Spaces and copied records, because the type is part of the Space URI.
- The style guide recommends a `.temp.` or `.unspecced.` segment for unstable Lexicons.

A third sub-agent is fetching the raw Lexicon JSON of gel.chat, sharedcomputer, and Languid into the session scratchpad for field-by-field study.

### Why

Published Lexicons cannot change their constraints, and Markus decides every one of them. A proposal that turns out to be wrong about what a provider demands back, or about what a PDS can list, would cost him a decision he has to remake.

### What worked

Splitting the research in two let both run while the interview continued. Asking each sub-agent to mark claims as verified or from memory made the reports usable without re-checking everything.

### What didn't work

Nothing failed outright. The prior-art report rests on Lexicon Garden summary pages, not the raw JSON, so its field lists are second-hand until the fetch completes.

### What I learned

"Read a conversation back from the PDS with no index" is the constraint that shapes the model most. A PDS can list a collection but cannot filter by a field, so a conversation that is not its own Space can only be read by scanning every message the user has. Both existing designs that use one Space per chat arrived at the same answer, and both then needed a separate index of conversations.

The session is larger than the goal lists: tool definitions belong in it next to the system prompt, because one provider binds thoughts to both.

The prototype's needs exceed `gai` on `main`. That is a build-planning decision for Markus, since `gai` is his library.

### What was tricky

The providers disagree on shape: two use messages with parts, and the two newest APIs are flat lists. Either converts to the other, so the choice is about what reads naturally and what is written as one record.

The existence of gel.chat raises a question the goal did not anticipate: whether to adopt its Lexicons, which would give "switch apps" a second app from the start, or to design our own as agreed.

### What warrants review

The claims about gel.chat should be checked against its raw Lexicon JSON before anything is modelled on them. The Interactions API field schema was not verified in full.

### Future work

Decide with Markus whether prior art changes the plan, then design the Lexicons one rule at a time. Decide how the prototype reaches the models, given the `gai` gaps.

## Step 3: Own Lexicons, Markus's picture of the data, and Grok Bot

**Author:** main

### Prompt Context

**Verbatim prompt:** My initial thinking was:
- A conversation holds metadata: system prompt, tool definitions, maybe title, etc.
- A turn is one uninterrupted (?) flow of either conversation participant
- A part is a piece of text, an image, audio, video, a file etc. as part of a turn
- Every turn is by a persistent participant
I think this mirrors what I designed in GAI as well? Is there any place where the mapping breaks down re. the newest provider APIs?

Additionaly, re. Spaces: I think it makes sense to have a space follow an agent/assistant, but the space belongs to the user DID. So the agent doesn't have a DID on its own, but every conversation with a particular agent happens in one space.
Alternatively, there's a private space for just the user, then one space for collaboration, and one public. Not sure yet.
Have a look at how Grokbot models things (subagent-research), I think they have the right approach with named, long-living assistants, or "bots" I guess. I also want these named long-lived assistants, although their use can obviously change over time.
**Interpretation:** Markus stated his own model of the data (conversation, turn, part, persistent participant), asked where it strains against current provider APIs, floated two ways to use Spaces, and asked for research into Grok Bot's model of named, long-lived assistants.
**Inferred intent:** Shape the Lexicons from his own taste, tested against how the providers and one admired product actually work.

### What I did

Before this prompt, Markus decided against adopting gel.chat's Lexicons: "I want to design my own Lexicons. I'm not surprised there are similar efforts underway, I think that just speaks to that it's a good idea. But I have my own taste and opinions that I want to shape the design with."

I had read gel's raw Lexicon JSON (fetched into the session scratchpad by a sub-agent, from `did:plc:k2csuyvih44bjf2lex73x56v` on `https://pds.sharedcomputer.network`) and found that they cannot meet our goal as they stand: no tool definitions in the records (tools are named and live in the app's settings), a `generation` request on user messages and a `pending` status on replies that form a work queue for gel's server, and one record per whole reply with tool calls and results inside it, filled in when generation ends. Worth borrowing: one Space per conversation with an `info` record, a separate index of conversations, `parent` keys so edits and regenerations become branches, opaque `providerData` on parts, and optional client-side encryption of content. `network.sharedcomputer.chat.*` is published from the same PDS with the same nine file names, so it is the same team's earlier name.

I confirmed against `/Users/maragubot/Developer/gai/chat_complete.go` (outside this project) that gai has two roles, `user` and `model`, and puts tool results in user messages (`NewUserToolResultMessage`).

I told Markus his model mirrors gai closely and strains in four places: whose turn a tool result is (providers disagree; his "uninterrupted flow" suggests inside the AI's turn); one AI turn spans many model calls, each with its own model, response id, usage, stop reason, and boundaries that Anthropic needs reproduced; a turn has no upper bound while a record holds 1 MiB and is replaced whole on update, so a turn need not be one record; and instructions, tool definitions, and compaction summaries are in the flow without being said by a participant, and must be appended, not edited.

On Spaces I gave two constraints and held my view: a Space is the unit of reading together and sharing together, and public is the ordinary repo, not a Space.

A sub-agent researched Grok Bot (xAI, early beta since 2026-08-11, docs at docs.grok.com, closed source, no public API or schema; findings are from help pages and reviews):

- The Bot is the primary object: a durable teammate with a name, label, picture, memory, routines, and enabled skills. It has no identity of its own, no handle or address, and is owned by one user or a team.
- One ongoing conversation per Bot, with threads only for side feedback. For a different long-lived job the docs say to start a thread or a new Bot. Group chats hold two to six Bots.
- No model picker; the product chooses the model.
- Instructions are not a field. The job is given in chat and the Bot saves lasting rules into its own memory.
- Memory in three layers: facts about the user shared by every Bot, rules per Bot, a dated work log per Bot. Resetting a conversation keeps memory.
- Sharing: a template copies the definition without memory or history; a Team Bot is one shared Bot with roles, where each member's chats stay private.
- Criticized for no export, opaque and unversioned memory (one update wiped memories), and a shared computer that makes Bots look more separate than they are.

### Why

Markus designs the data layer himself, so the useful work is to test his picture against facts and to bring him the evidence he asked for.

### What worked

Reading gel's raw files instead of relying on the directory's summaries changed the conclusion from "very close to our goal" to "cannot meet it", which made the adopt-or-design question easier to put to him.

### What didn't work

I asked Markus to choose between my two candidate sets of nouns twice before asking for his own picture. His own model was more specific than either.

### What I learned

Markus wants named, long-lived assistants whose use can change over time, with no DID of their own, and is considering a Space per assistant owned by the user. That brings the assistant into the data model, where I had proposed leaving it out of this task.

Grok Bot's single ongoing conversation per Bot fits what a PDS can do without an index: `listRecords` in a Space returns one collection newest first, which is exactly an endless chat with one assistant.

### What was tricky

His turn is "one uninterrupted flow" of a participant, which is cleaner than any provider's model, but it hides the per-model-call layer and collides with the record size limit. What is a thing and what is written as one record have to be decided separately.

### What warrants review

The Grok Bot findings are from documentation and third-party reviews, not from a schema. The claim that Grok Bot has no model picker is contradicted by one third-party article.

### Future work

Open with Markus: whether the AI's turn contains its tool calls and results; whether an assistant has one ongoing conversation or many; what a Space is the unit of.

## Step 4: First design rules in the spec

**Author:** main

### Prompt Context

**Verbatim prompt:** Hmm, not entirely. Maybe we don't need the turn after all. Each part is a record, so we have org.samsin.conversation for the metadata and something to point to, and org.samsin.conversation.part for the individual texts/images/audios etc. And then maybe org.samsin.agent (assistant?) for a named agent, a record that can be updated.
**Interpretation:** Markus replaced the stored turn with flat part records, a conversation record for metadata, and an updatable agent record.
**Inferred intent:** A data model with fewer layers, where each piece is written once as it happens.

### What I did

Agreed eight design rules with Markus, one at a time, each written verbatim into `/docs/spec.md` under **Data** after his explicit yes: the agent and its Space; a conversation made of part records, written once, with no stored turn; each part naming the part before it, so rewinding, editing, and regenerating are branches; deleting a conversation with all its parts; every part by a participant (the person or one of their agents), with tool results in the agent's turn and the model recorded per part; an agent being its name, conversations, and memory, with instructions in user-editable memory and no tie to a model; a private profile for the person in a Space of their own; and a conversation record holding the working setup (instructions and tool definitions as last sent), updated in place, with summaries as parts by the agent.

The goal at the top of this diary was amended with his agreement: "The prototype keeps nothing that can't be rebuilt from the records."

Decisions on the way, in his words where he gave them:

- Many conversations per agent, not one ongoing: "That's how I use AI. Otherwise it gets too crowded in one conversation."
- One Space per agent, not per conversation: "I'm not too concerned with the sharing conversations aspect."
- What makes an agent that agent: "Its name, conversations, and memory."
- Instructions "live in its memory, but memory is user-editable. Kind of like we do it here in AGENTS.md and the fabrik:memory skill."
- One profile per person: "One could just have multiple atproto DIDs instead."

A sub-agent checked my claim that a PDS cannot filter inside a Space, against atproto `c359beb` and the Spaces proposal `9624615`:

- `com.atproto.space.listRecords` takes `space`, `repo`, `collection`, `limit` (1 to 1000), `cursor`, `excludeValues`. No key range, prefix, reverse, or field filter. Order is record key descending within one repo and collection.
- The intended read path for a large Space is to sync it into the app's own copy: `getRepo` (a STAR archive) or paged `listRecords` to fill, then `getLatestCommit` and `listRepoOps?since=` to stay current. For 50,000 small records a full fetch is roughly 15 to 25 MB (the sub-agent's estimate).
- The reference PDS accepts a hand-made URI as cursor, which allows seeking to a key; the spec does not guarantee it.
- Old versions of a record cannot be fetched, in Spaces (`getRecord` takes no `cid`) or in public repos on the reference PDS (`cid` acts only as a precondition).
- Records can link across Spaces with `at:space/` URIs and the `space-ref` format; the reader needs access to both ends.
- Write rate limits are per DID across all Spaces where the operator enables them: 5,000 points an hour and 35,000 a day, create costing 3, so about 1,600 creates an hour and 11,600 a day. `applyWrites` takes at most 200 writes.

### Why

Markus decides every rule, so each was proposed as exact wording and written only after his yes, as the `spec` skill requires.

### What worked

Proposing one entry at a time and flagging which words went beyond what he had said ("written once and never changed", "private") let him confirm or correct exactly those.

His idea of each part naming the part before it settled ordering, rewinding, editing, and regenerating in one rule.

### What didn't work

I pushed "one Space per conversation plus a home Space" on the strength of "a PDS cannot filter inside a Space". Markus found that odd, "A Space is designed to hold a whole Facebook Groups-ish thing", and the research showed the claim was accurate about the API but misleading about how a Space is meant to be read. The awkwardness came from our own rule that the prototype keeps nothing, which we then amended.

I argued that tool definitions must be recorded as parts in the chain because one provider binds thoughts to them. That was wrong: tool definitions and instructions are request settings, not history items, so changing them unsettles earlier thoughts however the change is stored. Markus's suggestion to keep them in the mutable conversation record was simpler and cost only the history of earlier setups.

### What I learned

Markus's model is flatter than any I proposed: agent, conversation record, part records. The turn is derived, not stored.

The agent record is little more than a name. The agent is its Space and what accumulates there.

With one Space per agent and many conversations in it, the prototype needs a local copy that is rebuilt from the records, since a PDS can only list a collection.

### What was tricky

The spec's second entry lists what a part can be, and the eighth adds summaries as parts, so that list is now one short. It is to be amended once the full list of kinds is known.

Memory and the profile are agreed as rules but lie outside this task's build. In the prototype the instructions are whatever the app sends, held in the conversation record.

The style guide advises against `org.samsin.conversation` as a record together with `org.samsin.conversation.part` under it as a group. Names are not settled.

### What warrants review

`/docs/spec.md`: every entry should match what Markus agreed, word for word.

### Future work

Still to agree: sealed provider data on parts, large tool results and media as blobs, the kinds of part, per-part facts about a model call, names and the experimental marker, and then the Lexicon files field by field. The feasibility spike on a local PDS can go to a builder independently of the Lexicons.

## Step 5: Names, the assistant, research notes, and a PDS without Docker

**Author:** main

### Prompt Context

**Verbatim prompt:** Also, when we subagent-research, that should be kept in docs/research/ like we do in ../s4ql
**Interpretation:** Research done by sub-agents is to be saved as notes in `/docs/research/`, one per topic, in the form the s4ql project uses.
**Inferred intent:** The evidence behind the design should be in the repository, not only in a conversation.

### What I did

Agreed further spec changes with Markus, each written after his explicit yes:

- Two more entries under **Data**: a part can carry sealed data from the provider of the model that produced it, and changing model or provider continues the same conversation and is not a branch. On the second he said: "not every provider gets every part when continuing a conversation. Either that, or switching providers is a conversation fork. I lean the former."
- The list of kinds of part gained "a summary" and "More kinds can be added later."
- The word "agent" became "assistant" throughout the spec. His reason: "Assistant reads friendlier." Mine, which he accepted: "agent" already means the client object in atproto SDKs.
- A new heading **Lexicons** with one entry: the names under `org.samsin.alpha`, with Space types `org.samsin.alpha.space.assistant` and `org.samsin.alpha.space.person`, and records `org.samsin.alpha.assistant`, `org.samsin.alpha.conversation.meta`, `org.samsin.alpha.conversation.part`, and `org.samsin.alpha.profile`. He chose `alpha` over the style guide's example `temp`, nesting under `conversation` over siblings, and `meta` over `info`.

He set three working rules, saved as memories in `/AGENTS.md`: nothing is published to atproto repos or directories until he explicitly accepts (GitHub is fine, and the design process is public on purpose); his email address is public; and other projects' Lexicon designs are not to guide ours or be shown to him. He also said the spec may change as we learn.

Research, now saved under `/docs/research/`:

- A sub-agent wrote up the six earlier research reports as notes from the sub-agents' transcripts, keeping findings, sources, and confidence markers.
- `pds-rip-2026-12-21.md`: https://pds.rip is a sandbox PDS on the live network, with accounts issued from a dashboard and deleted after 7 to 28 days, running a pre-release PDS that says it has Spaces. Nothing was logged into.
- `lexicon-naming-2026-12-21.md`: Bluesky and most others name a container and its items as siblings in a topical group; no Bluesky name is both a record and a prefix of others; atproto's own Space Lexicons use a group as the container with a record inside.
- `local-pds-without-docker-2026-12-21.md`: Markus has not installed Docker and would rather not. The sub-agent ran the reference PDS as a plain Node process: the published `@atproto/dev-env` 0.10.2 has `TestNetworkNoAppView`, which starts an in-memory PLC and one PDS (`@atproto/pds` 0.7.2) with no AppView, Postgres, or Redis. It needs Node 24 or later, which is not installed on this machine; an official Node tarball unpacked locally worked. With curl it created an account, logged in with a password, created a Space with `com.atproto.personalspace.policy`, wrote a record of a made-up type (`validationStatus: "unknown"`), and listed records and Spaces. Both servers listen on all interfaces. Cocoon, a Go PDS, has Spaces since October but still needs a PLC.

Markus asked whether we may copy other projects' Lexicons. No license is attached to a published Lexicon record, so verbatim copies in a public repository would be redistribution without one. The copies of gel.chat's and Languid's Lexicons, which had been placed in `/docs/research/prior-art/` and never committed, were removed. Then, at his request, the descriptions of other projects' designs were cut from the prior-art and naming notes, which keep the protocol facts and name the similar efforts.

### Why

The spec is the agreed design and every word of it is Markus's to decide. The research notes hold the evidence, and he wants the design shaped by samsin's values and protocol facts, not by what others built.

### What worked

Running the PDS for real, instead of reading more source, settled most of what a separate setup-proving builder would have done.

Asking about copying before committing meant nothing had to be removed from history.

### What didn't work

My first commit of the exported conversation left it in `/docs/conversations/drafts/`: `git mv -k` on an untracked file does nothing and exits 0, so the fallback `mv` never ran. A second commit moved it.

I recommended `conversation.info` over Markus's `meta` by citing another project's design. Once he said other designs should not guide ours, I raised it, and he changed it back to `meta`.

### What I learned

"Needs Docker" was true of the full dev environment and false of the PDS. The PDS is a Node program with SQLite, and Docker only served the AppView's Postgres and Redis.

Markus is not hiding other projects' work: "I'm not trying to hide anything, I just want to not let it guide us." The diary and the exported conversation keep what was said.

### What was tricky

Deciding what counts as another project's design and what counts as protocol fact. Bluesky's naming conventions and atproto's own Space Lexicons were kept as convention and protocol; community projects' record shapes were cut.

### What warrants review

`/docs/spec.md` against what Markus agreed. The trimmed notes `/docs/research/atproto-conversation-prior-art-2026-12-20.md` and `/docs/research/lexicon-naming-2026-12-21.md`, for anything left that describes another project's design.

The Node-based PDS was exercised with curl only. Images in a Space, and all of it from Go, remain unproven.

### Future work

The four Lexicon files needed for the prototype, field by field with Markus: `org.samsin.alpha.space.assistant`, `org.samsin.alpha.assistant`, `org.samsin.alpha.conversation.meta`, and `org.samsin.alpha.conversation.part`. Then the builder's brief. The prototype would bring a small Node script and dependency for starting the test PDS, which Markus has not yet accepted. How the prototype reaches the models, given the gaps in gai, is also undecided.
