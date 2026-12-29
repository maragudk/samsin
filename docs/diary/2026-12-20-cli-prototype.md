# Diary: first samsin Lexicons and a command-line prototype

samsin (from Danish "sam", together, and "sind", mind; domain samsin.org) is to become an AI assistant whose conversations belong to the user and live in their atproto account. This first task produces an experimental set of Lexicons and a command-line prototype that proves them. The goal and verification below were agreed with Markus on 2026-12-20 and are what builders work from.

## Goal

A simple interactive command-line prototype that holds a conversation with an AI agent, one turn at a time, and writes each turn as it happens into a private Space in the person's own atproto account, using a first experimental set of samsin Lexicons.

The records carry the whole session: what the person and the AI said, the AI's tool calls and their results, its thought parts, and images in both directions (the person sends one, the AI produces one). They are the only state. The prototype keeps nothing that can't be rebuilt from the records, so a conversation can be continued later, from another machine, with a different model, from the records alone.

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
3. **The whole session is in there.** One scripted conversation uses text both ways, a tool call with its result, thought parts, an image from the person, and an image from the AI. Each shows up in the records, and both images come back from the PDS intact. Fails on any missing kind.
4. **It is private.** Without the owner's access, the records and images cannot be fetched, and none of it appears in the account's public repo or on the PDS's public event stream. Fails on any leak.
5. **Another app can read it.** A fresh agent gets the Lexicons and access to the Space, and nothing else: not the prototype's code, not the defining conversation. It writes its own small reader and reproduces the conversation. Fails if the Lexicons only make sense to the program that wrote them.
6. **A different model continues.** With real models: start a conversation with one provider's model, including a tool call. Resume it with another provider's model and ask about something from the first half, including what the tool returned. Fails on an API error or a wrong answer.
7. **It's usable.** Run by Markus: start the prototype, talk for a few turns, have it use a tool, send it an image, and get one back. Quit, resume with another model, and carry on. Then look at the raw records in the Space. Fails if any step doesn't work, or if the records look wrong to him.

A check that each turn survives a kill mid-conversation was proposed and dropped by Markus as not important right now. The system prompt was part of the goal and of check 3 until 2026-12-21, when Markus took it out; whether it belongs in the design is an open question in `/docs/TODO.md`.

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

## Step 6: The first Lexicon files, the model record, and the shape of a part

**Author:** main

### Prompt Context

**Verbatim prompt:** "Yes. Are there different kinds of IDs to choose from, or is it always a tid?", and then one decision per message, among them: "Yes. Also set up a Makefile that lints lexicons.", "Remove the field for now.", "I'm unsure whether keeping the system prompt out of the design would be a better idea. Make a docs/TODO.md and put it there for consideration, but remove from the goal, spec, and lexicons.", "Take out the tool definitions too, I'm not sure about that part", "Yes, a strong ref for previous part, and plain ref (or whatever it's called) for the conversation, so we can update title etc.", "Leave out summary for now", "I think an embed (something that's to be shown) is different from what's handed to a model. I lean "blob" with MIME type.", "Then text -> message, and the content is either text or blob?", "Keep thought", "No. I think it makes more sense to use refs/links for this. We could model the human as a "provider" too, maybe rename it "source" or something?", "I think bringing in the tools is a step too far. I think tool calls and tool results are effectively from the model.", "Maybe the model is actually "brain" and the provider is "human"?", "model, with the joke intact", "We could also do `name` and `displayName`?", "I don't want that fireworks string in there.", "Add "local" to knownValues?", and "Should we set up a small test suite (Go?) for testing our lexicons? With proper unit testing, maybe also fuzz-testing and property-based testing? (Your Hegel skill, but use it in a builder.)"
**Interpretation:** Write the Lexicon files one at a time, each field agreed with Markus before it is written, and change the spec first wherever a file would go beyond it.
**Inferred intent:** Get the data layer right by hand, slowly, since it is the part that is expensive to change, and have checks that run on every change instead of by hand.

### What I did

Wrote four Lexicon files, each shown whole to Markus and agreed before writing: `/lexicons/org/samsin/alpha/space/assistant.json`, `/lexicons/org/samsin/alpha/assistant.json`, `/lexicons/org/samsin/alpha/conversation/meta.json`, and `/lexicons/org/samsin/alpha/model.json`. Added a `/Makefile` with a `lint-lexicons` target that runs `goat lex lint --lint-level info`.

Removed the system prompt and the tool definitions from the goal, from check 3, from the spec, and from `conversation.meta`, and recorded both as open questions in a new `/docs/TODO.md`. The summary kind is listed there as agreed but not built.

Changed `/docs/spec.md` three times, each with Markus's agreement on the exact wording: a part is one of four kinds (a message, a thought, a tool call, a tool result) whose content is text in the record or a blob beside it; every part names its model, a record of its own, where a person's model is named `brain` from the provider `human`; and `org.samsin.alpha.model` joined the list of records. With the second of these, the long-text question in `/docs/TODO.md` was settled, and I removed it.

Agreed in conversation, for the part file that is not yet written: a plain link to the conversation's `meta` record, a strong link to the part before it, an explicit and required participant, and a strong link to the model.

Moved the trace that fabrik saved before a compaction to `/docs/conversations/2026-12-20-kickoff-and-lexicon-design.txt`, where it replaced the earlier export it fully covers (the earlier one is its first 1,604 lines), and committed that file alone.

### Why

Markus takes part in all Lexicon design, and a published Lexicon cannot change its constraints. So each field, required flag, and limit is his decision, taken one at a time.

### What worked

Showing a whole file and asking for agreement to it as written. Markus changed something in most of them, and the changes were better than what I showed.

Checking the linter and the validator by hand after each file, with records that should pass and records that should fail. `goat lex validate -c lexicons <file>` accepted a model named `brain` from `human` and a model from a provider outside the suggested list, and rejected one without a name with "required field missing: name".

Reading Markus's earlier schema when he pointed at it (`sql/migrations/1727342892-conversations.up.sql` in his goat project). It explained in a minute what several messages of questions had not: models with a name and a type, the human among them, and speakers that use a model.

### What didn't work

`goat lex lint` failed on an `instructions` field with `maxLength: 300000`: `[large-string]: large max length`. By trial, 20,480 bytes passes and 20,481 is flagged. Markus had the field removed, and then the system prompt with it.

`goat lex validate` without `-c lexicons` tries to resolve the Lexicon over the network and fails with "NSID not associated with a DID", since nothing is published.

My names for a long-text pair of kinds (`text` and `textBlob`) implied that `image` and `audio` were misnamed, which Markus saw at once: "Then we would have audioBlob etc. as well?" The pairs went away when he separated what a part means from the form its content takes.

I proposed recording the provider and the model's identifier as two text fields on each part. Markus said no and wanted links. I then stretched his idea to make tools a third sort of source, and he cut that back: "I think tool calls and tool results are effectively from the model."

I proposed `utterance` for the kind that became `message`. It does not fit a photo, as Markus pointed out.

### What I learned

Bluesky's Lexicons have no general attachment kind. They name each medium an app displays (`app.bsky.embed.images`, `app.bsky.embed.video`), each with fields for display such as alt text and aspect ratio. Markus's answer was that something shown is different from something handed to a model, which is why samsin has one blob form with a MIME type and no kinds per medium.

OpenAI's Responses API is a flat list of items of four types, `message`, `reasoning`, `function_call`, and `function_call_output`, which match the four kinds one for one. In the older container style (Anthropic's Messages API, gai) a message is a whole turn.

A strong link suits a target that never changes and breaks on one that does. Parts and model records are written once, so links to them are strong. Conversation and assistant records can be renamed, so links to them are plain.

A model's name as its provider knows it can contain a slash, which a record key cannot hold, so model records have generated keys and duplicates in one Space are possible.

### What was tricky

Telling a kind from a form. For a while the list of kinds mixed what a part means (a thought, a tool call) with what it is made of (text, an image, a file). Once the two were apart, long text, images in both directions, and tools that return files all needed nothing of their own.

Keeping the model apart from the participant. The assistant is who speaks, and the model is what produced the words. Calling the model a "speaker" would have made an assistant a different speaker each time it changed model, against two entries of the spec.

Every assistant's Space holds its own `brain` record for the person, because all links stay inside the Space. There is no single record that is the person's brain across assistants.

### What warrants review

The four files under `/lexicons/` against what Markus agreed, and the three changed entries in `/docs/spec.md`.

Names have two limits, 64 graphemes and 640 bytes (128 and 1,280 for a conversation's title). I set the ratio by the style guide's rule of thumb and have not tested where it rejects a name a person would count as short.

### Future work

The part file: the sealed provider data (an optional `sealed` field in the same two forms as content is proposed and not yet answered), what a tool call and a tool result hold besides content, and the creation time. How two apps would read each other's sealed data is unsolved.

A Go test suite for the Lexicons, which Markus asked for and a builder starts on next: unit tests with example records, and a property-based test of the name limits. Fuzzing waits until the project has its own code that reads records.

The uncommitted work in the worktree (the Lexicon files, `/Makefile`, `/docs/TODO.md`, and the spec and diary changes) is committed when Markus says so.

## Step 7: A Go test suite for the Lexicons

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-lexicon-tests/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Build a Go module with a small package that embeds the Lexicons and validates a record against them with indigo, unit tests with example records for the three record types, set-level checks, a Hegel property for the name limits, a `make test` target, and proof that loosening any required flag, limit, or format makes a test fail. Change no Lexicon and not the spec.
**Inferred intent:** Turn the checks the lead ran by hand after each Lexicon change into checks that run on every change, and give the prototype the validation code it will call before it writes a record.

### What I did

Created the module `maragu.dev/samsin` (`/go.mod`, `/go.sum`) with indigo, `hegel.dev/go/hegel` v0.11.3, `maragu.dev/is`, and `github.com/clipperhouse/uax29/v2` v2.7.0 as an independent grapheme counter.

Wrote `/lexicons/lexicons.go`, package `lexicons`, beside the JSON files. It embeds `org/` with `//go:embed`, and has `NewValidator()`, `NewValidatorFromDir(path)` for a changed copy, and `(*Validator).Validate(nsid, recordJSON)`. `Validate` checks the NSID's syntax, checks that the input is strict JSON with `encoding/json/jsontext` (valid UTF-8 and escapes, no name given twice), parses with `atdata.UnmarshalJSON`, and calls `lexicon.ValidateRecord`.

Put the accepted examples in `/examples/<nsid>/`, outside `/lexicons/` because goat and indigo would both read any JSON there as a Lexicon: `org.samsin.alpha.assistant/assistant.json`, `org.samsin.alpha.model/brain.json` (the minimal record: a person's model `brain` from `human`) and `local-model.json` (every field), and `org.samsin.alpha.conversation.meta/untitled.json` and `titled.json`.

Wrote `/lexicons/lexicons_test.go`:

- 66 record cases as data, built from the examples: each required field missing, each field as a number, three accepted and six malformed `createdAt` values per record type, each two-limit field at both limits, one grapheme over, one byte over in the most graphemes allowed, and one byte over in a single grapheme, the identifier fields at and one byte over their limit, and every known provider plus one that is not on the list. The required fields and limits are written out in the test, not read from the Lexicons.
- Malformed input (invalid UTF-8, a lone surrogate escape, a name given twice, not JSON, not an object), a `$type` that is missing or another Lexicon's, an NSID with `#main`, an unknown NSID, and the Space type's NSID.
- `NewValidator` run from a temporary directory without any Lexicon files, and `NewValidatorFromDir` giving the same verdict as the embedded Lexicons on every record case.
- Set-level checks: every file loads on its own and its id matches its path, every `ref` and union ref resolves (shown to catch a dangling one in a temporary directory, since the Lexicons have no refs yet), every collection in a Space type is a record Lexicon, every record Lexicon is in a Space type, and every record Lexicon has an example with only the required fields and one with every field.
- An automated planted-fault test. It walks each Lexicon's JSON, and for every `required` entry, every `max*` and `min*` number, and every `format`, `enum`, and `const`, writes a copy of all the Lexicons with that one constraint loosened, loads it, and requires that some case that must be rejected is now accepted and that every case that must be accepted still is. It finds 17 faults today, and every one is caught.
- Hegel properties, 2,000 cases each: a person's text in `name`, `displayName`, and `title` is accepted exactly when within both its grapheme and byte limit, and the model's `name` and `provider` exactly when within their byte limit, whatever the characters.

Added a `test` target to `/Makefile` (`go test -coverprofile cover.out -shuffle on ./...`) and a `/.gitignore` for `cover.out` and Hegel's `.hegel/` directory, which a failing run leaves in `/lexicons/`. Saved the grapheme findings to `/docs/research/grapheme-counting-2026-12-21.md`.

### Why

The tests are the second record of what Markus agreed, so a limit or required flag changed in a Lexicon file without his agreement fails a test. The planted-fault test is automated so that the part Lexicon gets the same check when its builder adds it, without anyone listing its constraints by hand.

### What worked

Hegel embeds its native library in the Go module, so the property tests need no install, runtime, or network. The whole suite runs in about two and a half seconds.

Writing the record cases as data. The same list drives the unit tests, the planted-fault test, the directory-against-embedded check, and a comparison with goat: dumping all 66 cases to files and running `goat lex validate -c lexicons` on each gave the same verdict for every one.

Hegel's labelled events showed that the first generator was useless on one side: "over the grapheme limit only" was 0% of cases and "over both limits" 80%, because the pieces were too heavy on average. Splitting the generator into light and mixed values brought the four classes to about 40%, 13%, 9%, and 38%.

Checking that the properties have teeth on their own, apart from the unit cases: in a scratch copy of the module pointed at Lexicons with each limit raised by one, every property failed, and Hegel shrank each to the boundary, such as "aaa…a" (65 graphemes, 65 bytes) and "é" with 320 more combining accents (1 grapheme, 641 bytes).

### What didn't work

The first planted-fault restore was wrong: after `delete(n, key)` it put back `n[key]`, which is nil. Caught while writing it, before a run.

`go vet` failed on `is.Equal(t, d.Name(), readJSON(t, path)["$type"], path)` with "type any of readJSON(t, path)["$type"] does not match inferred type string for T", fixed with `any(d.Name())`. golangci-lint flagged `!(withinBytes && withinGraphemes)` with "QF1001: could apply De Morgan's law"; a `within` variable reads better anyway.

A first scratch run of the raised-limit check passed every property against faults that were never planted: `cp -R lexicons/org m` put the files directly in `m/`, the Python mutator failed with `FileNotFoundError: [Errno 2] No such file or directory: 'm/org/samsin/alpha/assistant.json'`, and the script went on to test the unchanged copy. Rerun with `mkdir m; cp -R lexicons/org m/`.

I tried to narrow the property's skip to strings containing the six Indic viramas that Unicode 15.1 joins into conjuncts, as two reviewers suggested. A check of each virama between two consonants showed the Myanmar virama, U+1039, joining too under Unicode 17.0 (uax29 counts "ခ္ခ" as 1, uniseg as 2), so a hand-written list would already be incomplete. The skip stays on any disagreement between the two Unicode versions.

### What I learned

indigo counts graphemes with `rivo/uniseg` v0.4.7, which follows Unicode 15.0 and has no Indic conjunct rule (GB9c, from Unicode 15.1). So indigo and goat count "क्ष" as two graphemes where current Unicode counts one, and reject 22 copies of "स्त्री" (22 graphemes, 396 bytes) as an assistant name. Go 1.27's `unicode` tables are at 17.0.0, and uax29 v2.7.0 follows 17.0.0.

The byte limits bite first only for long emoji sequences, or for one letter stacked with combining marks: 19 copies of 👩🏻‍❤️‍💋‍👨🏼 (35 bytes each) are rejected as a name or display name, and 37 as a title.

`atdata.UnmarshalJSON` accepts invalid UTF-8 and lone surrogate escapes (they become U+FFFD) and lets the last of two duplicate names win; goat accepts both kinds of record. It also accepts `1.0000000000000001` as an integer, since it parses to the float 1 first. indigo accepts a `createdAt` offset of `+24:00`, accepts `#main` on the NSID when `$type` carries it too, and accepts fields the Lexicon does not name, which is atproto's rule.

`encoding/json/jsontext` is in the standard library in Go 1.27, without an experiment flag, and `jsontext.Value.IsValid` checks UTF-8, escapes, and duplicate names in one call.

### What was tricky

The brief asks that every collection in the Space type names a record Lexicon that exists, but `org.samsin.alpha.conversation.part` is listed and not yet written. The test keeps a `notYetWritten` list holding only that NSID, and fails if it ever resolves, so the exception has to be removed when the part arrives.

Choosing what the property may skip. Where the Unicode 15.0 and 17.0 counts disagree about a limit, either verdict is defensible, because the Lexicon does not say which version to count by. Skipping those cases makes the property blind to a bug in uniseg that happens to look like a version difference; a separate test pins the conjunct behaviour for all three fields, so the day indigo upgrades, a test fails and says so.

Strings with exact byte and grapheme counts. A test helper builds them from "a" and an "e" carrying two-byte combining accents, plus one three-byte enclosing circle when the count is odd, and asserts both counts with both counters.

### What warrants review

`/lexicons/lexicons.go`: the extra strictness in `Validate` (NSID syntax and strict JSON) goes beyond what goat checks, on purpose.

The planted-fault walker in `/lexicons/lexicons_test.go` (`plantFaults`): it loosens only the constraint kinds listed in its comment. Integer bounds and array lengths are covered by the `max*` and `min*` rule, but `nullable`, `closed` unions, and blob `accept` lists are not planted.

The examples' content, which is made up and is documentation for other apps: the assistant "Pip", the local model "clockwork-7b-q4" ("Clockwork 7B"), and the conversation "Planning the allotment for spring".

Run `make test` and `make lint-lexicons`; both pass, with 125 passing tests and subtests.

### Future work

The part Lexicon's builder adds its examples under `/examples/org.samsin.alpha.conversation.part/` (the set-level test says which fields each needs), adds its cases to `recordCases`, takes it out of `notYetWritten`, and checks that `plantFaults` knows every constraint kind it uses. If the part refers to `com.atproto.repo.strongRef`, the catalog needs that Lexicon offline as well, since nothing under `/lexicons/` provides it.

The findings about the Lexicons (empty strings accepted, grapheme counting by Unicode 15.0, the byte limits for emoji) wait on Markus.

## Step 8: Clear and opaque content, tool calls, a teaser site, and caching

**Author:** main

### Prompt Context

**Verbatim prompt:** "Hmm, so we would have text, blob, and sealed?", "content -> plain?", "Maybe openContent and sealedContent?", "Where does the term "sealed" come from? I would normally say "encrypted" or opaque.", "clearContent and opaqueContent?", "Could you add a small teaser website on Github Pages in the same repo in a new builder? Use codex/Astra 6.3", "I guess arguments could also not fit in content in a record? Depending on what it is.", "Why the provider's ID?", "But there's an interesting wrinkle re. provider tool ID: it may have an impact on caching on the conversation on the provider side. We need to check that fairly early, because it has a large impact on cost/token usage.", "Merge teaser-site into main and push", "Add the results from the tests to TODO.md", and "Merge into main when you like at this stage".
**Interpretation:** Keep designing the part one decision at a time while two builders and a research sub-agent work, and land what is finished.
**Inferred intent:** Let the design conversation go on without waiting for the building, and get the project visible early.

### What I did

Settled more of the part with Markus. Its readable content is the field `clearContent` and the provider's data is the optional field `opaqueContent`, each either text in the record or a blob. `/docs/spec.md` now says "opaque data" where it said "sealed data", with his agreement on the wording. A tool call holds the tool's name, with its arguments as clear content, kept as JSON text. A tool result holds a strong link to its call and a failure flag, with its output as clear content. The provider's own ID for a call is left out for now.

Started a builder (Claude, in a Rex tab) on the Lexicon test suite; its work is Step 7. I ran `make test` and `make lint-lexicons` myself afterwards, and both pass. Its findings went into `/docs/TODO.md` at Markus's request: empty strings, the name limits and how graphemes are counted, where the strong-link Lexicon comes from offline, and what validation does not catch.

Started a second builder (codex, GPT-6.3-Astra) in its own worktree on a branch `teaser-site` made from `main`, for a one-page teaser site. Showed Markus the copy and screenshots, and on his instruction pushed the branch to `main` as a fast-forward. The workflow run passed and https://www.samsin.org serves the page. That work has its own diary, `/docs/diary/2026-12-21-teaser-site.md`. Removed the builder's tab, worktree, and branch.

Had a sub-agent research prompt caching and made-up tool call IDs from the providers' documentation; the note is `/docs/research/prompt-caching-and-tool-call-ids-2026-12-21.md`.

Recorded in `/AGENTS.md` that merging into `main` is at my discretion at this stage.

### Why

The names of the two content fields and the tool fields are permanent once published, so each was Markus's decision. The site and the tests were independent of the design conversation, so they could run beside it.

### What worked

Running builders in tabs while the design conversation went on. Neither needed an answer from me, because each brief listed what it must ask about and both found nothing on that list.

Asking the test builder to plant each fault in a copy of the Lexicons. It automated that as a test: 17 faults, all caught.

Giving the site builder a closed list of facts it could use. The copy claims nothing that is not true.

### What didn't work

`git -C /Users/maragubot/Developer/samsin ...` is refused in this session: "a worktree-isolated session's git commands must stay in its own worktree". So I could not merge on the local `main`. I pushed `teaser-site:main` from my own worktree instead, which is the same fast-forward, and the local `main` in the main checkout stays behind until someone pulls there.

codex opened with a "Trust this folder?" dialog for the new worktree, which the delegation skill does not mention for codex. I accepted it.

I proposed keeping the provider's tool call ID as insurance against a problem nobody had seen, and withdrew it when Markus asked why. His next thought, that IDs may affect caching, turned out to point at something real, though not at the cache.

`sealed` was my word, and I had put it in the spec without saying so. Markus asked where it came from.

### What I learned

From the caching note, documentation only and not yet tested: all three providers key their cache on the request as the client sends it, so a made-up ID that is the same every time should hit. The larger risk is that Anthropic's and OpenAI's newest models check the earlier history when their own reasoning comes back. A changed ID then gets the request rejected or the reasoning dropped. So every app would have to derive the same ID from the same record, and OpenAI may need its item IDs stored as opaque data.

Caching also requires rebuilding the request byte for byte, which is a second reason to keep tool arguments as the JSON text that was received.

GitHub Pages was already set up by Markus with the domain `www.samsin.org`; `gh api repos/maragudk/samsin/pages` showed it.

### What was tricky

The two content fields went through `content`, `plain`, `openContent` with `sealedContent`, and `content` with `opaqueContent` before `clearContent` and `opaqueContent`. Each candidate fixed one fault and brought another: `plain` echoes plain text, `open` reads like a flag, `openContent` looks like `opaqueContent`. `clearContent` can be read as an instruction, which Markus accepted.

Opaque data cannot be a third form of content beside text and blob, because a part often has both: a thought with a readable summary and a signature, or a tool call with a signature attached.

### What warrants review

`/docs/spec.md`, the entry on opaque data. `/docs/TODO.md`, which now holds nine open questions. The caching note's claims about the newest models, which come from documentation and need the experiments it lists.

On the site: `http://www.samsin.org` does not redirect to HTTPS, and `https://samsin.org` without `www` does not answer. Both are settings of Markus's.

### Future work

How the kind sits in the record (an object with its own fields, or a word with flat fields) is asked and not yet answered. Then the creation time, and the part file itself.

The caching experiments, which need API keys, before the part's design is final.

The decisions from the test suite's findings in `/docs/TODO.md`.

## Step 9: The part file, section by section, and the persona

**Author:** main

### Prompt Context

**Verbatim prompt:** "1" (the kind as an object), "Could we take the spec one section at a time?", "Yes, but maybe call it parent? What did we call it in the ../s4ql commit log?", "No, something is odd here. The empty person object is weird. Could we have a ref to either the assistant or the profile?", "Yes, but would it be worth it having a .person record instead, for one or multiple people?", "What if we collapsed it to an .actor that is either an assistant or a person? Just exploring options here.", "Separate, and back to assistant and person, one of each (self for each?). Keeps it simpler. If we decide we need multiple, we can change it later. Note, both in the same space. This means a space can have a different perspective of the person than in another space, and it's different from the profile. I think having a per-assistant human persona is nice. Actually, maybe even call it persona?", "Make a note for later to check whether the max length is enough. Otherwise yes.", "I was wondering whether we should model it as a .toolCalls part instead, with one tool call being just one case.", "Keep one call per part", "failed. Should we make it clear that it's for non-transient errors? The harness would probably retry a failed tool call if it's a blip, and not write that as a record. But it depends.", "Why not just inline these and save a wrapper object?", "Two fields with wrappers", and "Yes. Mark for later if we can figure out a way to have parent required. in s4ql I did that with a sentinel first commit, but I don't think that's possible here."
**Interpretation:** Agree the part file one section at a time, and write it only when every section is agreed.
**Inferred intent:** A file of twelve decisions is too much to accept in one go. Each one should get its own look.

### What I did

Showed the whole part file once, then took it apart at Markus's request and went through twelve sections, one per message. Wrote `/lexicons/org/samsin/alpha/conversation/part.json` when the last was agreed.

Three things changed on the way. The link to the part before is called `parent`, as in s4ql's commit log. `by` is a plain link to an assistant's record or to a persona's, and no longer a choice between two objects. And a new record, `org.samsin.alpha.persona`, says who a person is to one assistant: `/lexicons/org/samsin/alpha/persona.json`, with the key `self` and a required name. The spec got an entry for the persona and its name in the list of records, both agreed word for word, and the assistant Space type now lists it.

Added five items to `/docs/TODO.md`: whether 256 bytes is enough for a tool's name, how a tool call refers to a file as its input, whether `parent` can be required, and, raised by me, which branch of a conversation is the current one.

### Why

Markus takes part in all Lexicon design, and the part is the record everything else hangs on.

### What worked

Trying the draft in a scratch copy before showing it. It linted and validated there, so the proposal was known to be sound, and `goat` turned out to resolve `com.atproto.repo.strongRef` and to accept `at:space/` addresses in both plain and strong links.

One section per message. Markus changed or questioned five of the twelve, and each change was small enough to settle at once.

### What didn't work

Showing the whole file and asking for agreement to it. Markus answered with a remark about something else, and then: "Could we take the spec one section at a time?"

I bundled two questions ("does this settle the tool call and the tool result, or would you rather...") and took his "Ah, right. Yes." as agreement to the tool result. It was not: "I haven't agreed to the tool result yet". I withdrew the section I had moved on to and went back.

I described where a tool call's arguments live several times without showing them. Markus: "But you haven't shown the call args?" A whole example record settled it at once.

`make test` fails now, as the suite was built to: `org.samsin.alpha.conversation.part exists now, so take it out of notYetWritten`, and `add an example under ../examples/org.samsin.alpha.conversation.part with only the fields [$type by conversation createdAt kind model]`. The next builder extends the suite.

### What I learned

A field that is one of several things can only choose between objects, because each choice carries a `$type`. That is why the two forms of content are wrapped, and why the person was first an empty object. Markus kept the wrappers for content, where the schema then enforces one form, and removed the need for them on `by` by making it a link.

Parallel tool calls cannot be siblings under one parent, because that is how a branch is written. They are consecutive parts in the one chain, and each result's `call` link does the pairing.

A tool result is what was given back to the model. That settles which failures are written without the schema having to say what a transient error is.

### What was tricky

What `by` points at went through four shapes: two objects, a link to the profile in another Space, a person record, and a single actor record for both. Each fixed something and cost something. The persona won because every link stays inside the Space, and because Markus saw a use for it: a person can be someone different to each assistant.

One fixed key per person works for several people too, since each person's record sits under their own account in the Space.

### What warrants review

The two new files against the sections as agreed, and the assistant Space type. The spec's new entry on the persona.

The rules the schema cannot express and an app must check: a part has clear content, opaque content, or both; `by` points at an assistant or a persona; a tool call's clear content is JSON.

### Future work

Tests for the part and the persona, by a fresh builder. The Go validator needs atproto's definition of a strong link available offline.

Which branch of a conversation is current. The caching experiments. The decisions waiting before the prototype's builder starts: a Node script to start a local PDS for the automated checks, and how the prototype reaches the models.

## Step 10: Tests for the part and the persona, and the part's rules

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-part-tests/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Make `make test` pass again by bringing the suite up to the same standard for `org.samsin.alpha.conversation.part` and `org.samsin.alpha.persona` as for the first three record types: offline resolution of `com.atproto.repo.strongRef`, example records, record cases, planted faults, Hegel properties where there is a real property, and a separate check for the three rules the part states in prose. Change no Lexicon and not the spec.
**Inferred intent:** Every constraint Markus agreed in the two new files is guarded by a test, and the prototype gets the check it calls before writing a part.

### What I did

Added the package `/atprotolex/`, which embeds atproto's `com.atproto.repo.strongRef` Lexicon, copied unmodified from the atproto repository at commit `3cacbcf`, with its licence (`/atprotolex/LICENSE.txt`) and a README naming the source. `atprotolex.AddTo(catalog)` adds every embedded Lexicon the catalog has no definition of yet. `lexicons.NewValidator` and `lexicons.NewValidatorFromDir` both call it after loading samsin's files, so a directory that holds its own copy of an atproto Lexicon uses that copy. Nothing new is under `/lexicons/`, and `make lint-lexicons` still lints only samsin's files.

Wrote eight example parts under `/examples/org.samsin.alpha.conversation.part/`, `01-message.json` to `08-message.json`, which tell one conversation about the allotment: a person's question, their photo of seed packets (clear content as an `image/jpeg` blob), a thought with only opaque text, two tool calls in parallel (`get_frost_dates` with text arguments, `look_up_sowing_windows` with arguments as an `application/json` blob), their results in the other order (the second call's result first, and failed), and the answer with clear text and an opaque `application/octet-stream` blob. Every address is an `at:space/` address in one made-up assistant Space, the record keys are TIDs that decode to each record's `createdAt`, and every content hash in a strong link is the real DAG-CBOR CID of the example it names. A generator in the scratchpad wrote them; it is not committed. Added `/examples/org.samsin.alpha.persona/persona.json` ("Robin").

Extended `/lexicons/lexicons_test.go`: the persona in every assistant-style case, the Devanagari test, and the two-limit property; 120 part cases (each required field missing, addresses of both kinds and six non-addresses, every strong link without `uri`, without `cid`, with a malformed one, a CIDv0, or as a bare address, the four kinds, both forms in both content fields, the 256 and 20,480 byte limits at and one over, `failed` true, false, absent, and four non-booleans, blobs of nine MIME types, an empty and an absent MIME type, and what the open unions do with a `$type` they do not list); Hegel properties for a tool's name and for text in both content fields; a test that pins every record and Space type's `key` and the refs of the three unions; a test that the part examples form one chain, with every link naming an example by address and content hash, a result's call an earlier tool call with the same model and participant, and the person's parts naming `brain` from `human`; and the planted-fault test now plants faults in `strongRef.json` too and drops blob `accept` lists. `notYetWritten` is gone.

Added `/lexicons/rules.go` with `lexicons.CheckRules(nsid, record)`, which checks the part's three prose rules and nothing else, and `/lexicons/rules_test.go`. Saved `/docs/research/open-unions-and-strong-links-2026-12-21.md`.

### Why

The rules in the descriptions bind samsin's own writes, but another app's validator only knows the schema, so a caller has to be able to tell the two apart. A separate function makes that plain: `Validate` says what every validator says, and `CheckRules` says what only samsin checks.

### What worked

Real content hashes in the examples. The chain test recomputes them, so changing a word in `03-thought.json` fails with "04-tool-call.json: the content hash in parent", and the examples cannot drift out of step with each other.

Running every record case through `goat lex validate -c lexicons` as well: all 203 gave the same verdict as the Go validator, with the network allowed.

The planted-fault test needed little extension. The part uses only `required`, `max*`, and `format`, which it already planted, plus a blob `accept` list. 24 new faults (15 in the part, 5 in the persona, 4 in the strong link), and every one is caught.

Checking the new properties' teeth in a throwaway test against a copy with each limit raised by one: Hegel failed both and shrank to 20,481 and 257 bytes.

### What didn't work

`goat` cannot validate a part offline. Under `sandbox-exec -p '(version 1)(allow default)(deny network*)'`, `goat lex validate -c lexicons examples/org.samsin.alpha.conversation.part/06-tool-result-failed.json` fails with "error: NSID resolution mechanism failed: lookup _lexicon.repo.atproto.com on [fd7a:115c:a1e0::53]:53: dial udp [fd7a:115c:a1e0::53]:53: connect: operation not permitted". It fetches `com.atproto.repo.strongRef` over DNS and HTTPS each time.

The first `CheckRules` decoded `kind.call` as a strong link for every kind. Three reviewers found that a kind the schema does not know with `"call": "local-id"` was then rejected with "error parsing record: json: cannot unmarshal JSON string into Go lexicons.strongRef within "/kind/call"", though `Validate` accepts it. It now reads `call` only in a tool result.

My test that `CheckRules` matches field names case-sensitively passed for the wrong reason: `json.Marshal` sorts map keys, so `"By"` came before `"by"` and a case-insensitive decoder would have been overwritten by the right one. The test now writes the wrong-case field last and expects a rejection.

The first story asked for a 21-day frost forecast in December and got a last frost in April. It now asks for the allotment's average frost dates.

### What I learned

An open union in indigo is looser than it looks. A listed `$type` is checked; any other `$type` that a loaded Lexicon defines is checked against that definition, listed or not (so `kind` can be the `#text` form); one that nothing defines is accepted without a check, unless `lexicon.StrictRecursiveValidation` is passed. A misspelt `#toolcall`, or the short form `#toolCall`, passes without a `name`. goat behaves the same. Removing a ref from an open union changes no verdict, so the refs are now pinned by a written-out table instead.

`accept: ["*/*"]` accepts any non-empty MIME type, even "not a MIME type", and rejects an empty one, which no `accept` at all would let through.

`encoding/json/v2` is in Go 1.27 and matches names case-sensitively, which `CheckRules` relies on so that a field such as `By` that the schema ignores cannot decide a rule.

### What was tricky

The set-level example test wants one example with only the required fields, but a part with only the required fields breaks the rule that it has content. The minimal example for the part is the required fields plus `clearContent`, and the test says why. "Every field" cannot be one part either, so for a record type with unions the examples together must show every field, every choice in each union, and every field of each choice.

Planting faults in the strong link needed a way to swap the embedded copy for a broken one. That is why `atprotolex.AddTo` skips a Lexicon the catalog already has: the planted-fault test writes the broken copy into the directory.

### What warrants review

`lexicons.CheckRules` in `/lexicons/rules.go`: it accepts any record key under the right collection, so `…/org.samsin.alpha.persona/3n56a…` passes as `by` though a persona's key is always `self`. Checking keys would be a fourth rule, which the brief ruled out.

The examples, which are documentation for other apps. The answer in `08-message.json` and the failed lookup in `06-tool-result-failed.json` are made up.

Run `make test` and `make lint-lexicons`; both pass.

### Future work

The record `key` of a record is not validated anywhere, since `Validate` takes no record key; the new test only pins what the files say. The prototype's write path should check the key it writes under.

The TODO item "Where does `com.atproto.repo.strongRef` come from when validating offline?" is answered by `/atprotolex/` and can be removed.

Markus's decisions on what the open unions mean for samsin: whether samsin's own `Validate` should pass `StrictRecursiveValidation`, and so reject kinds it does not know.

## Step 11: A local test PDS with Spaces, in Docker

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-test-pds/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** One command starts a small atproto network with a Spaces-capable PDS in Docker, one stops it and throws its data away, and a smoke check proves what the prototype will rely on, images in a Space above all. Leave a note exact enough to build from. Change no Lexicon and not the spec.
**Inferred intent:** The prototype's automated checks run against a real PDS, never a fake and never the live network, with nothing but Docker installed.

### What I did

Added `/testnet/`: a `Dockerfile` on `node:24.24.0-bookworm-slim` pinned by digest, a `package.json` and lockfile for `@atproto/dev-env` 0.10.2 (which brings `@atproto/pds` 0.7.2), `start.mjs` around `TestNetworkNoAppView`, a health check, `compose.yaml`, and `addresses.env` with the ports and URLs (PDS 32583, PLC 32582). Added `make testnet-up`, `make testnet-down`, and `make testnet-smoke`. Wrote `/testnet/smoke.sh`, 34 checks in bash with curl and jq, and `/docs/research/local-test-pds-2026-12-22.md` with the calls and their real responses.

### Why

The dev-env's small network is one container that needs no Postgres or Redis. An official PDS image exists, but it needs a PLC, and the only official PLC image that can be pulled without a login is from 2023, for amd64, and wants Postgres.

### What worked

Images in a Space work: upload with `com.atproto.repo.uploadBlob`, name the blob in a part, fetch it with `com.atproto.space.getBlob`, and the bytes are the same. So do a JSON blob and random bytes.

Giving the Space and its records the same keys that the addresses in `/examples/` use. Replacing the made-up DID then makes every link in the examples real, and only the content hashes of linked parts have to be filled in. The PDS computes the same hash for `brain.json` as our Go tests.

`make testnet-up` takes 29 seconds with nothing cached and 2.4 seconds after that.

Breaking things on purpose. Each of some twenty changes to the smoke check or `compose.yaml` (a blob's hash on the event stream only, a public port, a volume, DNS back on, a stream that replays only its end) made it fail with the right message.

### What didn't work

Turning off the bridge's masquerading (`com.docker.network.bridge.enable_ip_masquerade=false`) to cut the container off: under Docker Desktop, requests out still answered 200. An `internal` network does cut it off, but then the ports are not published. My probe for this used `https://plc.directory/_health` and `https://bsky.network/xrpc/_health`, so those two public health pages got two plain GET requests each. Nothing was sent to them, but a neutral address would have done, and I used one after that.

The first event stream request got "Missing or invalid Sec-WebSocket-Key header": the key has to be 16 bytes before base64.

The smoke check first failed on the JSON blob's type: the PDS returns `application/json; charset=utf-8` for a blob stored as `application/json`.

Each `docker compose up --build` made a new image even with everything cached, because of the build's provenance record. `provenance: false` stops that.

### What I learned

The PDS never checks samsin's records: a model whose name is the number 7 is stored, and so is an assistant under the key `notself`. Publishing the Lexicons would not change it, since the PDS uses a compiled-in list. A 29-line hook can add our files to that list at startup, and with it the PDS answered `valid` and refused bad records. It is in the research note and not in the test network.

In bash, `grep -q` at the end of a pipeline under `pipefail` can turn a match into a failure, because it stops reading and the command before it dies of a closed pipe. In a leak check that reads as "no leak". Errors inside an `if` condition and inside `<(...)` are swallowed too.

### What was tricky

Proving that something is absent. Finding nothing on an empty stream proves nothing, so the smoke check writes a public record before the private ones and another after, and wants both. The owner also makes every call that others are refused.

Self-review with the panel (Claude fable, OpenAI gpt-6.3-astra at xhigh, Gemini through agy) found that the first version of the smoke check had several ways to pass or die quietly: failures inside functions printed nothing without `set -E`, the leak search took a broken tool for a clean result, `jq` failing in a process substitution skipped the blob checks, "127.0.0.1 only" looked at one binding, only the image was checked for privacy and not the other two blobs, and `$RANDOM` would repeat after a few hundred runs. All are fixed.

### What warrants review

How the container is kept off the live network: no name resolves in it, and a packet capture showed that the servers do not try. A connection to a bare IP address is not blocked. Blocking that too would take an `internal` network and a second container that forwards the two ports.

Run `make testnet-up`, `make testnet-smoke`, and `make testnet-down`.

### Future work

The prototype must validate a record and check its key before writing, since the PDS will do neither.

The PDS refuses a blob over 5 MB, its default. The prototype needs an answer for a larger photo.

There is one network per machine, so two worktrees that both run `make testnet-up` share it, or replace each other's.

## Step 12: What the providers need from a rebuilt conversation, measured

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-caching/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Run the experiments the note of 2026-12-21 listed, against the real APIs of Anthropic, OpenAI, and Google. Find out whether a conversation rebuilt from stored parts with made-up tool call IDs is accepted, keeps the model's reasoning, and hits the prompt cache, and what is the least that must be stored. Leave code that can be run again, a note, and proposals. Change no Lexicon and not the spec.
**Inferred intent:** Settle, before the prototype is built, whether the design can do without the providers' own IDs, since caching decides what a long conversation costs.

### What I did

Wrote `/experiments/caching/`: a Go program on the standard library that holds a made-up conversation about a harbour, builds every request from stored pieces, and then sends the finished conversation again with one change at a time. `/experiments/caching/rebuild.py` is a second builder that shares no code with it. Ran it on nine models, 1,611 requests for about 12.09 US dollars. The findings and proposals are in `/docs/research/prompt-caching-experiments-2026-12-22.md`, which a writing sub-agent drafted from my figures and I checked and corrected.

Stopped once with a question, when Anthropic refused three requests. Markus's answers: finish without that experiment and send Anthropic nothing more, and "Just publish what we need." So the experiment on thoughts after a tool call, and the probes that changed a signature's bytes or a thought's text, are not in the repository. Their results are in the note in a sentence each.

### Why

The earlier note answered from documentation and marked the decisive points Likely or Unknown.

### What worked

Made-up IDs cost nothing: in 18 conversations at Anthropic and OpenAI, all 91 follow-up requests read everything the one before had cached, as with the providers' own IDs.

Writing down every request, response, and usage figure outside the repository. After each change to the program, the saved responses could be parsed again and the saved conversations built again, and compared with what was sent, without paying for a request.

A random line at the start of each system prompt, so that no conversation could read another's cache.

### What didn't work

Anthropic answered three requests with `stop_reason: "refusal"`, category `reasoning_extraction`: "This request was blocked as it seems to violate Anthropic's Terms of Service restrictions on reverse engineering or duplicating model outputs." They asked for two tool calls in one answer with work between them, at effort `high`. My program printed them as ordinary short answers, and I saw them only when I read the responses. It now stops at any unusual ending.

The first run on four models crashed with an index out of range in the open-turn probes, because the models had not thought before calling the tool and there was no reasoning to leave out. The page numbers became something to work out.

OpenAI returned a usage of all zeros for some answers cut off at 16 tokens while thinking, and my first summary counted those as full cache reads.

The first two streaming runs could not show what I took them to show: the answer lay within the last 2,050 tokens, which Gemini never reads from the cache. Two more runs with a longer message after it settled it.

Two runs started in the same second got the same directory, and one wrote over the other's saved bodies. The ledger had both. Directory names now end in random characters.

### What I learned

IDs are not part of the prompt at any of the three, but they are part of what Anthropic and OpenAI check reasoning against. A made-up ID is safe only if it is used from the first replay and never changes.

OpenAI's `phase` on a message matters: without it, GPT-6.2 Sol and GPT-6.3 Astra drop all later reasoning.

A Gemini signature can be larger than the text a part can hold: one was 23,232 characters.

### What was tricky

Telling a real miss from a cache that was never written or a best-effort miss. The unchanged conversation is sent at the start and the end of the probes, and Gemini's figures have to be read against its 2,050-token tail. Probes also share a cache, so a later one can read what an earlier one wrote.

Self-review with the panel (Claude fable, OpenAI gpt-6.3-astra at xhigh, Gemini through agy) found two results that said more than they showed: a probe that changed nothing for Google but was reported as "no effect", and the streaming runs above. It also found that two probes changed more than their names said, that answers were averaged without a look at their status, that a response that could not be parsed was missing from the ledger, that a redirect would have taken the key along, and that the output directory was checked against the working directory and not the repository. All are fixed, and the first two are corrected in the note. A new test checks that every probe changes the request and leaves the conversation alone.

### What warrants review

The proposals at the end of the note, above all the rule for the ID and what goes in a part's opaque content.

The probes in `/experiments/caching/probes.go`: each should make the one change it is named after. `go test ./experiments/caching` needs no network and no keys. The program itself spends money.

After the review fixes the changed code was run only against Google. For the other two it was checked against the saved requests and responses.

### Future work

Whether a thought that comes after a tool call in the same answer survives a made-up ID is unknown: no answer had one in 64 tries.

A provider that serves an open-weight model is to be tested with the same program. `/experiments/caching/provider.go` says what to add.

Images, failed tool results, a changed effort, and the providers' other APIs were not tested.

## Step 13: The same experiments on an open-weight model at Hetzner

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-hetzner/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Add Hetzner, which serves the open-weight Qwen4 35B, as a fourth provider in `/experiments/caching/` and in the note, answer the same questions for it, and look at images and at how its answers fit the records. Send nothing to Anthropic, change no Lexicon and not the spec, and stay below about 10 US dollars.
**Inferred intent:** Find out whether the rules drawn from three closed providers hold for a model anybody can serve, before they become design.

### What I did

Added a builder and a parser for Hetzner's Chat Completions to `/experiments/caching/`, the same to `/experiments/caching/rebuild.py`, and four experiments: `recall` (does the model use a thought sent back), `image`, `routing` (which changes lose the cache although the model gets the same prompt), and `branch`. Before that I asked the API by hand how it behaves. A writing sub-agent extended `/docs/research/prompt-caching-experiments-2026-12-22.md` from my facts, and I checked and corrected it.

### Why

The proposals for the spec rested on providers that sign or encrypt their reasoning. An open-weight model returns it as plain text, and nothing said whether the proposals fit that.

### What worked

Asking for the tokens. With `return_token_ids: true` the server returns the tokens it made of a request and those of its answer. So I could prove that a rebuilt conversation starts with exactly what the model saw and wrote, 97 times of 97, whatever the cache did. Without it the misses below would have looked like faults in the rebuild.

Trying many small variants of one change instead of one. A single miss proved nothing here; 20 in a row did.

### What didn't work

`reasoning_effort: "medium"`, which the other providers ran with, gives a 400 at Hetzner. It ran with `high`.

My first runs failed with "flag provided but not defined", because zsh does not split a variable that holds several flags. Nothing was sent.

The first `recall` had the model think of a number, and could not work: my pattern matched the range in the question, and then the model never wrote the number in its thought, in 12 tries of 12. Boat names worked.

The first `branch` compared conversations of sizes at which the requests changed servers, so it showed nothing about branches. It was replaced.

I wrote the lifetime after 20 minutes into the facts for the writer while those runs were still going. I corrected it before the note was done. The runs later confirmed it, but I did not know that when I wrote it.

I also wrote down a reason for the misses in `recall`, that the thought had not listed the names, before I had looked. The saved answers showed that it was not so simple, and the note does not claim it.

The Gemini reviewer could not run: "Individual quota reached", with exit code 3.

### What I learned

Hetzner checks nothing. The worst that a difference between two requests does is miss the cache. The only thing it refused was a tool call without an ID.

The cache works in blocks of 2,176 tokens, and can be taken up only where an earlier request ended. A short conversation often misses it whatever the app does, most likely because the requests go to several servers with a cache each, and the text of the start picks the server.

The cache looks at the bytes of an image file, not its pixels. The tokens do not show this: an image has the same tokens whatever is on it.

### What was tricky

Telling a miss caused by a change from one caused by another server. Two changes that leave the tokens the same, spaces in a call's arguments and a space after an answer, still miss. That is why `routing` exists.

Self-review had two families only: OpenAI gpt-6.3-astra at xhigh, and Claude fable twice, the second in Gemini's place. All three found that `rethink` could crash on an empty answer and on `-times 0`, and that it compared tokens with the wrong request. They also agreed that `recall` counted things that were not names, that one more paid probe had been added for the earlier providers, that a probe on images changed more than its name said, and that the Python builder dropped images. OpenAI alone found that a budget of `NaN` never stops a run, that a key spelled with JSON escapes in a response would be printed, that a changed probe could become the control, and that `branch` did not show how much the branches share. All are fixed. I then ran `recall`, `rethink`, `branch`, `image`, and the two builders again at Hetzner, and one conversation at OpenAI. The stricter `recall` gave the same answer, 12 of 18 with the thought and none without. The further `rethink` runs did not: Qwen had seemed to think longer without its reasoning, and over three conversations it shows no clear difference.

### What warrants review

The reworded proposals P2, P3, P5, and P6 in the note, and the new P9 (a plain thought and other providers) and P10 (images sent as stored). They are proposals only.

What the note says about servers is inferred. The API names none.

`go test ./experiments/caching` needs no network and no keys. The program itself spends money.

After the review fixes nothing was run against Google.

### Future work

A second provider that serves the same model would show whether a thought made at one can go on at another.

Images in tool results, streaming, failed tool results, and turns by Anthropic sent to Qwen were not tested.

## Step 14: GLM 5.3 Flash, and one model's thoughts sent to another

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-glm/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Place GLM 5.3 Flash at Hetzner beside Qwen4 35B, and measure what happens when a conversation begun by one of them is continued by the other, with the first one's thoughts sent as reasoning, left out, or sent as text. Say what that means for the spec's sentence on plain-text thoughts. Send requests to Hetzner only, change no Lexicon and not the spec, and stop at about 3 US dollars.
**Inferred intent:** Close the question that was left open when the sentence was agreed: whether a thought in plain text may go to another model than the one that thought it.

### What I did

Added GLM 5.3 Flash to `/experiments/caching/`, and a setting that says how the thoughts of a named model are sent. `switch` got a flag for it, `-thoughts`, `rethink` can have a second model finish the first one's turn, and a new experiment, `across`, counts whether the second model knows what only the thought holds, takes the thought for the person's words, or follows a sentence in it. Ran them in both orders, and the older experiments on GLM: 3,823 requests, 1.44 US dollars. A writing sub-agent extended `/docs/research/prompt-caching-experiments-2026-12-22.md` from my facts, and I checked it.

### Why

An assistant is not tied to a model, so a conversation will change model in the middle. What the next model gets to see of the earlier thoughts is a rule every app has to follow in the same way.

### What worked

Naming the same model twice in `across`. Without that control, Qwen naming all four names from GLM's thought in 15 of 27 conversations would have looked like a weakness of thoughts from another model. It does no better with its own, 14 of 21.

Building the rethink and switch comparisons from the earlier experiments, so that the new results can be set beside the old ones.

### What didn't work

The first `across` hardly counted any conversation with GLM first: 2 tries of 25, and 1 of 25 with GLM alone. GLM listed all five names in its answer although it was told not to. Three other wordings of the question later, with the names asked for in capital letters, about one try in five could be used.

The first count of quotes from the thought was useless. It counted single words that the thought and the answer shared, and reported 8 of 17 for conversations in which no thought had been sent. The models had repeated the system prompt or the question. It now looks for a run of five words. The two quotes it still flags are false alarms, which I found by reading them.

One script failed with exit code 126, because I had written it without making it executable, and I waited seven minutes before I looked.

`branch` says nothing about GLM. Its blocks are 4,352 tokens, twice Qwen's, so the branch and the whole conversation end in the same block.

The Gemini reviewer could not run, as last time: "Individual quota reached."

### What I learned

How well a thought is used depends on the model that reads it, not on the one that thought it. The same goes for how readily a sentence in it is followed.

The two rules in the spec about plain-text thoughts disagree when one provider serves both models. "All the reasoning that came from it, or none" goes by provider, and the sentence after it goes by model.

GLM's chat template does not trim the space around a thought, as Qwen's does. The rule against trimming, which had no effect at Qwen, matters for GLM's cache.

The text of an answer does not always give back the tokens the model wrote. Once in 355 times Qwen had written "(" and "The" as two tokens, and the server read them back as one.

### What was tricky

Telling confusion from doing what a thought is for. A model that follows a plan it finds in a thought is not confused. A model that takes the thought for the person's words would be, and none did in the 48 conversations between the two models.

Self-review had two families: OpenAI gpt-6.3-astra at xhigh, and Claude fable. Both found that the names were matched against every word of the thought, that a quote counted as right also when it held more, that the rule counted as followed wherever its word stood, that five words in capitals need not be five names, and that a `switch` run did not record how it sent the thoughts. OpenAI alone found that `rethink` compared three identical requests when the first model had not thought, and crashed when it had not used the tool. All are fixed, and `across` was run again in all four pairings with the final counting. The outcome did not change. Left as they are: the sizes for `minimum` that only suit one of the two models, and requests that are still sent after a conversation can no longer be counted.

### What warrants review

Section 9 and P9 of the note, and the sentence proposed there.

`quotes`, `inCapitals`, and `oneOfFive` in `/experiments/caching/experiments.go` decide what is counted. `go test ./experiments/caching` needs no network and no keys. The program itself spends money.

### Future work

Both models are served by one provider with one server program, and the tasks were short and easy. Another open-weight model, another provider, and a hard task with long thoughts are untested.

Nothing was sent to Anthropic, OpenAI, or Google, so whether their models gain anything from a plain thought sent as text is unknown.

## Step 15: Two models on servers of our own, and sound

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-modal/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Serve Gemma 4, and then Inkling 2 Mini, on GPUs of our own at Modal, behind a token and scaling to zero. Put both through the experiments the other providers had been through, and find what is particular to a server we run: its cache, its cold start, and what a stop does to the cache. I stopped with questions first, since the server the brief named cannot serve a chat model. The lead passed on Markus's answers: vLLM ("Use whatever is the industry standard for production grade hosting."), Gemma 4 12B, and "it also does native audio!", so sound was to be tested as images had been. Later he allowed Google's image and speech models for the test media.
**Inferred intent:** Find out whether samsin's records also hold for a model a person runs themselves, where nobody else's rules or infrastructure are in the way.

### What I did

Wrote two Modal apps in `/experiments/modal/`, one for each model, with vLLM 0.35.0 on an L40S. Taught `/experiments/caching/` about them: a provider `modal` that shares its requests with Hetzner's, waiting for a server that starts, cost by the hour, an `audio` experiment, and an arm that asks for old thoughts to be kept. Made a drawing and a spoken clip for `/testdata/media/`. Ran about 1,800 requests by the program and 174 by hand. A writing sub-agent wrote the two READMEs and extended the research note from my facts, and I checked them.

### Why

With Hetzner we could only infer what happens on the server. Here the flags, the template, and the log are ours to read.

### What worked

The proxy token at Modal's edge. A request without one gets a 401 and starts no container, in 4 of 4 rounds.

Asking vLLM for the token IDs it made. Decoding them at the place where two prompts part showed each cause in one look: a dropped thought, a newline the template adds, a text moved behind a tool call.

Testing the hearing with a fresh `cache_salt` for each request, before blaming the cache.

### What didn't work

A right token got a 401, "Webhook token not found". Tokens in this workspace are limited to environments, and mine was allowed in none. `modal workspace proxy-tokens allow <id> main` fixed it.

The first spoken clip was 8.6 seconds, most likely because the model read my instruction aloud. With only the sentence as the prompt it was 4.

`builders` stopped for Gemma in 2 of 7 runs, and `audio` in 1 of 4, with "the answer is empty or cut off": Gemma thought, or wrote, until it reached 6,000 tokens. `order` needs two calls in one answer, and stopped in 3 of 7 runs with "1 calls, want 2". `rethink` with Inkling first and Gemma second was cut off too, so that direction has no result.

`across` with 20 tries was far too slow at Gemma's 26 tokens a second. I stopped it and ran six shorter ones side by side.

The first Gemini review failed with "Individual quota reached". It ran when the quota was back.

### What I learned

Gemma's template drops the thoughts of finished turns, and Google's model card asks for it. So each message by the person makes the last turn be read again, and an earlier thought is lost on Gemma, its own as well as another model's.

In the middle of a turn it is the other way round. Without its reasoning Gemma did not think again, and got 1 answer of 16 right, against 13 of 16 with it. Nothing refuses such a request.

The cache can only be resumed where an earlier request ended, as with Qwen. A follow-up reads up to the end of the last prompt and never the last answer.

An image must be the same file for the cache, and a sound need not be: vLLM looks at the samples.

Gemma writes down the clip rightly in a short prompt, and almost never in one longer than about 760 tokens: 1 of 92 tries.

### What was tricky

Telling the made-up cargo in Gemma's answers from a fault in the test. The clip was fine, and so was the server. It was the length of the prompt.

The program counts time by request, and requests ran side by side, so it says far more than Modal billed.

Self-review had three families: Claude fable, OpenAI gpt-6.3-astra at xhigh, and Gemini. Two or three of them found that `rethink` sent the first model's requests to the second's provider, that only the whole proxy token was guarded and not its halves, that a key spelled with escapes would be written down, that a server that never starts was asked four times more, and that the second builder wrote `wav` for any sound. All are fixed. Claude asked for `max_containers` and `unauthenticated` to be stated and not left to defaults, and for a server that dies while starting not to hold the GPU for 20 minutes. Both are in, and the 401s, the stops, and the starts were shown again after that deploy. Left as they are: a request that never gets an answer is not counted in the budget, and a stopping container does not wait for vLLM to end.

### What warrants review

The settings on `@app.server` in `/experiments/modal/gemma4.py` and `/experiments/modal/inkling2_mini.py`, and the proposals P11 and P12 in the note.

`go test ./experiments/caching` needs no network and no keys. `modal container list` should be empty.

### Future work

Whether Gemma's hearing fails in the model or in vLLM is unknown. Video, other GPUs, and a cache that runs full are untested.

What `provider` should say for a model on a rented server is for Markus to decide.

## Step 16: Gemma 4 26B beside the 12B

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-gemma26/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Serve Gemma 4 26B from a Modal app of its own, as the 12B is served, and put it through the same experiments. Say whether it shares the 12B's three weak points: earlier thoughts dropped, a turn spoiled when its reasoning is left out, and bad hearing in long prompts. Give both Gemmas Inkling's thoughts in the middle of a turn, which Step 15 had no result for.
**Inferred intent:** Learn which findings are about one small model and which are about the way such models are served, before the design leans on them.

### What I did

Wrote `/experiments/modal/gemma4_26b.py`, for an A100 with 80 GB, since the weights are 52 GB. Added the model to `/experiments/caching/provider.go`, and made `rethink` count an answer that is cut off instead of ending. Ran 1,436 requests by the program: 1,139 to the 26B, 217 to Inkling, and 80 to the 12B. By hand I sent long answers to a server about to stop, 16 requests with a higher cap, and the same ten sound prompts to the 12B on vLLM and through Hugging Face transformers. A writing sub-agent extended the research note and the two READMEs from my facts, and I checked them.

### Why

The two Gemmas have the same chat template, byte for byte. So where they answer differently, the template is not the cause.

### What worked

Comparing two programs on identical token IDs settled the hearing. vLLM and transformers were both right in every answer up to 597 tokens and both wrong in every answer from 1,052, mostly in the same words.

Reading the token IDs again showed why a thought sent as text goes wrong in the middle of a turn: the template puts it after the tool's result, so "Read." is the last thing the model sees, and it reads the page again.

### What didn't work

The first download returned, but the app stopped before Modal had written the file of 50 GB to the volume. The server then died at each start with "Weight files referenced in index but missing", about nine times in ten minutes on a paid GPU, while my client kept asking. `volume.commit()` at the end of `download` fixed it.

Long answers from the 12B were lost with a 502, 13 times, one request five times in a row. Modal counts the idle time from the last request that came in, also while the server answers it. I kept the 12B awake with a tiny request every 45 seconds for the last runs. The 26B got `exit_grace_period`. Answers of up to 234 seconds then came whole, but two of 34,000 tokens ended with `IncompleteRead(109340 bytes read, 35859 more expected)`. A pause of five seconds in `stop()` did not help, so I took it out again.

`rethink` with Inkling first ended at the first answer that was cut off, in 3 of 3 runs, before I changed it. `builders` stopped in 2 of 5 runs, once with "the answer is empty or cut off".

`modal config show` prints the ID of the Modal account's token, though not its secret. It was on my screen only. Use `modal profile current` to see the workspace.

### What I learned

Without its reasoning in an open turn the 26B thinks anew and was right in 48 of 48. The 12B's 1 of 16 is its own weakness.

No rule on another model's thoughts suits both. In the middle of a turn the 12B needs Inkling's, 16 of 24 right against 3 without. The 26B does better without them, 36 of 36 against 19, because it thinks until it reaches the cap. As text they mislead both.

An answer cut off inside its thought, after a tool result, comes back from vLLM with the thought as its text and 0 reasoning tokens.

### What was tricky

Telling the cap from the model. 16 of the 36 answers with Inkling's thoughts were cut off at 6,000 tokens. With 24,000, two of those requests gave 15 right answers of 16.

Self-review had three families: Claude fable, OpenAI gpt-6.3-astra at xhigh, and Gemini. Two or three of them found that the averages of thought tokens counted cut-off answers that report none, that the note's counts of cut-off answers and of lost requests could not be reconciled, that the two Gemmas' follow-ups were compared over different sets, that a comment in the server file named its client, and that `ropePrice` belonged in the function that uses it. OpenAI alone found that 544,000 and 544.50 counted as the right price of 544; no saved answer had been counted wrongly. All are fixed. Claude's guess that `stop()` should wait for vLLM is not taken up, as the pause I had tried did not help. Left as it is: a cut-off answer while `rethink` prepares the turn still ends the run, which the README now says.

### What warrants review

Section 14 and the proposals P13 and P14 in `/docs/research/prompt-caching-experiments-2026-12-22.md`, and the settings on `@app.server` in `/experiments/modal/gemma4_26b.py`.

`go test ./experiments/caching` needs no network and no keys. `modal container list` should be empty.

### Future work

`gemma4.py` and `inkling2_mini.py` lack both `volume.commit()` and `exit_grace_period`. They were outside this task.

Why the 26B thinks longer when it is sent its own reasoning is unknown, and so is why the end of a very large last answer is lost.

## Step 17: The `tools` and `defs` Lexicons

**Author:** tools-lexicon (written up by the builder of Step 19, from its report)

### Prompt Context

**Verbatim prompt:** From the lead's brief, which quotes no words of Markus's own: "Write the agreed `tools` and `defs` Lexicons, and bring examples, tests, and checks into line". And: "Markus decided on 2026-12-22 that the records hold the whole set of tools offered to the model, so a conversation stays portable, and designed the Lexicon changes with the lead, section by section. **Every name, field, required flag, limit, and description below was agreed by him word for word. Write them exactly. Do not improve, reorder properties, or add anything.**"
**Interpretation:** Write two new Lexicon files and change two, exactly as given. Then make the examples, the validator's tests, `lexicons.CheckRules`, and the test network's smoke check follow them. Propose further rules, but add none.
**Inferred intent:** Store with each part the tools the model could choose from, so that another app can rebuild the same request.

### What I did

Worked on the branch `tools-lexicon`, in parallel with another builder. Wrote the tests first and saw them fail, then wrote `/lexicons/org/samsin/alpha/defs.json` and `/lexicons/org/samsin/alpha/tools.json`, and changed `/lexicons/org/samsin/alpha/conversation/part.json` and `/lexicons/org/samsin/alpha/space/assistant.json`. Added two sets under `/examples/org.samsin.alpha.tools/`, and made the six parts by the assistant name the first. `lexicons.CheckRules` now checks that a part's `tools` names an `org.samsin.alpha.tools` record. `/testnet/smoke.sh` writes and reads back both sets.

### Why

A script took the Lexicon text from the brief, so that nothing was retyped. The agreed files are byte for byte what Markus had approved.

### What worked

The existing test of the examples caught every stale content hash. Keys that match each set's `createdAt` meant that the smoke check needed only two new lines to write them.

All 22 faults planted by hand were caught, and so are the 48 that the suite plants on each run. The smoke check passed all 37 checks.

### What didn't work

The case of an empty set failed at first with `error validating record as org.samsin.alpha.tools: expected an array, got: %!s(<nil>)`. A nil Go slice becomes `null` in JSON, so the case now passes an empty slice.

The first guard against a walk that checks nothing demanded more paths than fields. It failed for the assistant with "the fields were not walked", since every field there is required and plain.

A planted fault, a tool call without `tools`, seemed to go unnoticed. The script that redid the hashes had put the field back. Planted without the script, it was caught.

I ran `goat lex validate -c lexicons` with the network on first, though the brief asked for it only where it works offline. `goat` then fetches `com.atproto.repo.strongRef` from the public network. It was a read, and nothing about samsin was sent. With the network blocked, the eight parts cannot be checked: `error: NSID resolution mechanism failed: lookup _lexicon.repo.atproto.com on [fd7a:115c:a1e0::53]:53: dial udp ...: connect: operation not permitted`.

### What I learned

One example schema holds the decimal number 7.5, which an atproto record cannot hold as data. As JSON text it can.

A PDS takes at most 1 MiB for a record. Schemas can move to blobs and descriptions cannot, so 52 tools with the longest allowed descriptions are already too many for one set.

### What was tricky

`defs.json` is the first Lexicon without a main definition, and two tests assumed that every file has one. Unions can now sit in definitions other than the record, so the test that pins them walks the whole file.

Self-review had three families: Claude fable, OpenAI gpt-6.3-astra at xhigh, and Gemini. Two or more of them found that the examples test was worded as if every part by an assistant must name a set, and that nothing required an example of a tool without a description. Both are fixed, and so are six cheap findings by one reviewer each. The fixes were tested but not reviewed again. All three pointed at two agreed rules that nothing checked; Step 19 adds them.

### What warrants review

`showPaths` in `/lexicons/lexicons_test.go`, which walks a definition and a record side by side. It would not end on a definition that refers to itself. There is none today, and its comment says so.

`make test`, `make lint-lexicons`, and, with Docker running, `make testnet-up`, `make testnet-smoke`, and `make testnet-down`.

### Future work

The report raised eight points on the design. Markus has since settled the spec's mention of `org.samsin.alpha.defs`, the optional description, the wording of `schema`, and the two unchecked rules. A provider's built-in tool has no place in a set, which Step 18 looks into. The rest, such as an empty set, a set that is too big, and two tools of one name, is in `/docs/TODO.md`.

No test pins the wording of a description, so a changed one goes unnoticed.

## Step 18: Record designs for providers' built-in tools, tried out

**Author:** provider-tools (written up by the builder of Step 19, from its report)

### Prompt Context

**Verbatim prompt:** "Could you have builder(s) experiment with designs for provider tools and see what fits? Without committing to anything, but to check what would work. Across providers." (Markus, quoted in the lead's brief.)
**Interpretation:** Sketch two to four ways to store a provider's built-in tools, their calls, and their results. Try each with real requests that are rebuilt from the records alone, and continue such a conversation at another provider. Settle by trying what the research note had only from documentation. Nothing made here is the design.
**Inferred intent:** Give Markus evidence to decide from, before the prototype writes records that hold such tools.

### What I did

Worked on the branch `provider-tools`. Wrote the program in `/experiments/provider-tools/`, two Lexicon sketches in `/experiments/provider-tools/candidates/`, and the note `/docs/research/provider-tools-design-experiments-2026-12-22.md`. Tried four candidates with web search, code execution, and a shell, against Anthropic, OpenAI, and Google, and sent the conversations on to each other and to Qwen at Hetzner. It took about 1,888 requests and 7.20 US dollars, by the program's own estimate.

`plain` uses today's Lexicons unchanged, with the provider's whole item as opaque content. `kinds` adds a kind of tool and two kinds of part. `kinds-id` is `kinds` with the provider's own ID kept. `item` has one new kind of part that holds the provider's item whole.

### Why

The brief asked for designs that differ in kind, so that each shows what a choice costs. The small models accept nearly anything, so every decisive result was repeated on claude-sonnet-5-6 and gpt-6.2-sol, which check what they are sent.

### What worked

`plain`, `kinds-id`, and `item` were accepted in every conversation, with every tool they were tried with.

No request was rejected when a conversation went on at another provider. Given as a function call and its result, the output of code reached the second model in 30 of 30 runs.

### What didn't work

`kinds` failed at claude-sonnet-5-6 in 6 of 6 conversations with a provider-run tool: 400, "Invalid `signature` in `thinking` block. The block is bound to a different conversation…". The cause is the ID made from the record key, since `kinds-id` is the same but for the ID and was accepted.

A regex-based edit deleted three builders from `/experiments/provider-tools/build.go`, so the commit `7fc8ff8` does not build. `bd5d09a` repairs it.

`panic: invalid jsontext.Token; it has been voided by a subsequent json.Decoder call`: a token's string must be taken before the next read.

Google answered 400 with `Invalid JSON payload received. Unknown name "additionalProperties" at 'tools[0].function_declarations[0].parameters'`, since it wants `parametersJsonSchema`, and with `Function call is missing a thought_signature in functionCall parts`, since my code had dropped the signature. Seven conversations were lost to the two, and are left out of the counts.

`go run ./experiments/provider-tools -exp secrets` failed with `error: no model ""`. The modes that need no network are now handled before the model is checked.

`goat lex lint` refused a field named `type`, so the sketches call it `providerType`. Raw runs overwrote each other's files until each got a directory of its own.

### What I learned

The spec's rule that a call's ID is its record key cannot hold for a call that the provider ran. OpenAI and Anthropic refuse the bare key, and only the provider's own ID worked everywhere.

To keep a model's reasoning, the provider's tool must be declared again, unchanged. claude-sonnet-5-6 refuses the request without it, and gpt-6.2-sol drops the reasoning.

claude-sonnet-5-6 disowned another model's tool work when it was given as text, in 2 of 2 runs, and used it when it was given as a function call. That is only two runs.

The open list of kinds means that a part of an unknown kind is accepted. A test that expected a refusal showed it.

### What was tricky

gpt-6.2-sol gave no reasoning beside a tool call when the first turn was easy, so "reasoning kept" showed nothing. The flag `-think` adds a sum to the first turn.

Anthropic's web search runs inside its code execution, so one search is two calls, one within the other. Its usage then counts the prompt once for each pass, and a full cache read looks like a half.

Self-review had three families: Claude fable, OpenAI gpt-6.3-astra at xhigh, and Gemini. All three found that a refusal that names the provider's terms only in its text would not have stopped the program. Two or three found weak checks on the output directory and tests that could pass with an ID missing, and that several shell probes sent the unchanged request under another name. Claude alone found that a right second answer with search or shell does not show that the tool's output reached the model, since the first answer holds it too. The note now says that such claims rest on the code runs. All are fixed, and no count in the note changed.

### What warrants review

The table of results and the nine questions in the note. The pick, `kinds-id`, is one view among the evidence.

`go test ./experiments/provider-tools` needs no network and no keys. The raw requests and answers are in scratch space, which a reboot can clear.

### Future work

On 2026-12-23 Markus chose to decide on built-in tools after the prototype. The questions are in the note, and `/docs/TODO.md` points there.

Not tried: a real MCP server, file search, web fetch, streaming, several provider tools in one turn, and `plain` across providers.

## Step 19: Two more rules, one description, and two servers that finish their answers

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-lexicon-followups/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Three small follow-ups that Markus had agreed to: two rules in `lexicons.CheckRules`, new wording for one description, and two settings in the Modal apps. Then the diary steps for the two builders who could not write their own.
**Inferred intent:** Close what Steps 16 and 17 left open, before the prototype writes real records.

### What I did

`lexicons.CheckRules` in `/lexicons/rules.go` now rejects a part by a persona that names a tool set, and a tool call or a tool result that names none. The description of `schema` in `/lexicons/org/samsin/alpha/tools.json` now ends in "exactly as sent to the model". `/experiments/modal/gemma4.py` and `/experiments/modal/inkling2_mini.py` got `exit_grace_period` and `volume.commit()`, and I deployed both again and sent each one request. Two statements in `/experiments/modal/README.md` were no longer true, so I corrected them. Steps 17 and 18 are from the builders' reports.

### Why

Both rules can be checked from the part alone. A message or a thought without a tool set is still accepted, since the model may have been offered no tools.

### What worked

Writing the tests first: the four cases that must be rejected failed, and the cases that must be accepted passed. With the rule on persons switched off, its two cases failed. With tool calls taken out of the other rule, the case of the call failed, and with results taken out, the case of the result. With that rule stretched to every part, the examples and 13 other cases failed.

Both servers answered "Carrots", after 80 seconds for Gemma and 150 for Inkling, starts included. No container was running two and a half minutes later. It cost 0.27 US dollars.

### What didn't work

The new rule broke a test in `/experiments/provider-tools/candidates_test.go`: "3n56a6b22272b: error checking rules of org.samsin.alpha.conversation.part: a tool call and a tool result name a tool set, and this names none". The test wrote a tool call in a conversation that had never been offered a tool. It now offers the same tools as the other tests there.

### What I learned

`modal deploy` printed "Uploaded" and the path of the whole worktree, which holds `.env`. I stopped to look before sending a request. The printed path is cut short: a deploy that also printed the list of files to upload showed one file for each app, its own. My first look at that list ended at the first upload and could have missed a second, so I repeated it over a whole deploy of both apps.

### What was tricky

The candidate `plain` from Step 18 writes no tool set when only a provider's own tools are on offer. Its tool calls then break the new rule. No experiment does that, since each also offers a function. But `/docs/TODO.md` says that an app can hold a built-in tool that way meanwhile, and that now needs a tool set, if only an empty one.

Self-review had three families: Claude fable, OpenAI gpt-6.3-astra at xhigh, and Gemini, which found nothing. None found anything serious, and no two found the same. OpenAI saw that my first repair of the test offered a function but not the search the test's answer had used, and that the README still said long answers are lost. Both are fixed. Claude saw that a tool call by a person is now rejected with a tool set and without one, though no rule says that only an assistant makes tool calls. That one is for Markus.

### What warrants review

The two rules in `/lexicons/rules.go`, with `make test`. `modal container list` should be empty.

### Future work

That a stopping server finishes its answer was shown on the 26B in Step 16, and not tried on these two. Nor was `download` run again.

Should the spec say that tool calls and their results are only by an assistant?

## Step 20: The prototype without real providers

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-prototype/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Build the terminal program with everything but real providers: the records, the conversation, tools, switching model, and a scripted model behind an interface that a second builder will use. Deliver checks 1 to 4 as tests against the local test network, and show that each can fail.
**Inferred intent:** Find out whether the Lexicons and the spec hold when a program has to live by them, before real models add their own trouble.

### What I did

The program is `/cmd/samsin`. `/space` reads and writes the Space, `/llm` has the interface to a model and the rules for building a request, `/standin` the scripted model, `/tool` three tools, `/chat` the terminal, and `/pdstest` accounts and plain PDS calls for tests. `lexicons.Validator` got `ValidateKey`. `make test-testnet` runs checks 1 to 4 and the tests of `/space` and `/chat`, behind the build tag `testnet`. `make testnet-example` writes a conversation with everything in it, for check 5.

I stopped once, with three questions, and the lead answered: opaque data goes by provider as the spec says, so the second stand-in got the provider `standin`; a long text that the PDS takes for a file is refused; and an answer is written when it is whole, all its parts in one `applyWrites`.

### Why

An answer that was cut off is not stored, and a part is never changed. A program knows that an answer is whole only when it has all of it. So it waits, writes all the parts or none, and prints them once they are stored.

### What worked

The program computes a record's content hash itself, so the parts of an answer can name each other before any is written. The PDS gave the same hash every time.

For check 2, the scripted model logs each request byte for byte. Of what the program sends, only the IDs of tool calls differ between two runs, since they are record keys. The test replaces those and nothing else.

I planted 13 faults, one at a time, and took each out. All were caught:

- check 1: a part refused for having no model, a part sent to the PDS without one, and a result that names the wrong call;
- check 2: opaque data kept in a file, opaque data kept in memory, a call sent with an ID other than its record key, a result sent with the wrong ID, and a cut-off answer stored;
- check 3: a blob altered before it was stored, and arguments decoded and encoded again;
- check 4: every record also written into the public repository;
- opaque data sent to every provider.

The part without a model was planted twice, with the check before writing on and off.

### What didn't work

The PDS decides a blob's type from its first bytes. My first test text was long and started with "BMW", and the program got:

`API request failed (HTTP 400): InvalidMimeType: Referenced Mimetype does not match stored blob. Expected: image/bmp, Got: text/plain`

An early probe by hand had misled me: the PDS had accepted `text/plain` for such a blob, but only because an earlier record already held it. The same error comes when one record names the same long bytes as both text and opaque data.

The first version of the check on the public event stream read every event since the network started, so other tests' public records set it off. It now reads from its own first public record on.

`go test ./tool` failed because I had expected `08` to be a number. Go's parser refuses it.

### What I learned

The addresses in a part weigh far more than its words. Twenty parts of a small conversation took 26,725 bytes as JSON, for 414 bytes of text.

When a result cannot be stored, its call stays open, and the next turn or `/again` runs the tool a second time. That is harmless with these three tools. It would not be with one that sends an email.

### What was tricky

Self-review had three families: Claude fable, OpenAI gpt-6.3-astra at xhigh, and Gemini through `agy`. They were right about much:

- All three saw that a tool call followed by a message or a thought in the same answer never ran, which left the conversation stuck. My tests only had calls at the end.
- Two saw that a message was stored before the program noticed that the model could not take an image earlier in the conversation, and two that a link to a model or a call was followed without checking its content hash. With a changed model record, opaque data could have gone to the wrong provider.
- OpenAI alone saw three serious things, which I checked and fixed. If the answer to a write was lost, the next part started a branch by accident. The program would have written into a Space that had been opened to others. And each restarted process in check 2 got the path of the log of earlier requests, so state could have hidden there.
- OpenAI also saw that opaque data in a part of an unknown kind makes the rest "some", where the spec allows all or none.
- One bad record in one conversation blocked all of them. `8//2` was 8, since Go's parser takes the rest for a comment.

I wrote the tests first, saw them fail, and then fixed the code. I did not run a second review of the fixes.

### What warrants review

The rules at the top of `/llm/llm.go`, since a second app must follow the same ones. `append` in `/space/conversation.go` and `write` in `/space/record.go`, which decide what is stored. To run it: `make testnet-up && make test-testnet && make testnet-example`.

### Future work

Not built, though the spec asks for it: deleting a conversation, and reading an earlier branch. The program makes no branches, and says so when it finds one.

Real providers come next. Arguments that are not valid JSON are stored as received and the call fails. Some providers may refuse to be sent them back.

## Step 21: Real models over plain HTTP

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-providers/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Put Anthropic, OpenAI, Google, Hetzner, and our own servers at Modal behind the interface of Step 20, with `net/http` and no SDK. Deliver check 6 as a test with real models, and show that each check can fail.
**Inferred intent:** Find out whether a conversation really can go on with another provider's model from the records alone, which is what samsin promises.

Midway the lead passed on a change from Markus: "I think we should always try Inkling 2 on Modal as part of all tests. Maybe set cooldown a little longer. I have 400 USD Modal credits that expire end of month." So Inkling 2 Mini is in every check, and its server now stops after ten idle minutes instead of two.

### What I did

The package is `/provider`, with one file for each API: `anthropic.go`, `openai.go`, `google.go`, and `chat.go` for Hetzner and Modal. A model is named `provider:name`, with any name the provider knows. The program finds it with `chat.Options.FindModel`.

Requests are built as text, member by member, so the same records give the same bytes, and arguments and schemas go in as they are stored.

The rules at the top of `/llm/llm.go` changed. Rule 3 now keeps the readable thoughts of Anthropic, OpenAI, and Google from other providers also when they have no opaque data, since they are summaries. Rule 9 lets an image be a thought. Rules 12 to 15 are new: a file from the assistant goes in a message by the person where it has to, empty texts and arguments that are no JSON object get a form the provider takes, and a call that Google did not make gets the text Google documents for it. `llm.Model.Takes` now takes a context and can fail, since Hetzner and vLLM have to be asked. `llm.RefusedError` is new.

`make test-live` runs the checks with real models from `/cmd/samsin/main_live_test.go`, behind the build tag `live`. `make test` and `make test-testnet` need no key, as before.

### Why

What a provider refuses or quietly drops can only be seen by asking it. The unit tests hold whole request bodies, so a changed byte shows. The live tests show that the bytes are the right ones.

A real model does not say the same twice, so two conversations cannot be compared. The restart test holds the conversation once with the model, and then again in another account, with a restart before each turn and the recorded responses. The requests were the same, but for the record keys of the calls.

### What worked

Check 6 passed for all 26 ordered pairs tried. The calculator multiplies two random numbers, the first model is told not to say the result, and the second has to say it without a tool. Going back to the first provider read nearly the whole earlier prompt from the cache at Anthropic, OpenAI, and Modal, and about 3,900 of 6,000 tokens at Google. Sonnet 5.6 and Sol 6.2, which check the history, reported nothing left out.

Faults were planted one at a time and taken out: arguments encoded again when sent and when stored, opaque data dropped, sent to others, and lost on a restart, a text changed on a restart, a call ID that is not the record key, a result that names another call, a result left out, a `phase` dropped, an image left out or a byte short, a made image a byte short, and a model said to take everything. The tests caught them all in the end. Providers also refused several by themselves: Anthropic a foreign signature, OpenAI foreign encrypted content, and all a missing result, except Hetzner and Modal, whose servers accept it.

### What didn't work

Two checks could not fail at first. The restart test passed with arguments encoded again, since both runs had the fault, and with opaque data dropped, for the same reason. It now compares with what the provider sent and with the records.

Google writes its answers with line breaks, also within arguments. My test read the model log line by line, and said that opaque data had not been sent back when it had.

After the review I made unknown content an error, and every tool call by Claude failed: `the answer has content of a kind I do not know, "caller", so I cannot store it`. Anthropic says of each call who made it, `{"type":"direct"}`. That one value is now known.

The first unit test with a fake clock hung until I stopped it, since it used the context of the test outside the bubble.

Image models refuse what others take: `max_output_tokens is not supported for this model.` and `Thinking level MEDIUM is not supported for this model`. The program drops the setting that the error names and asks again.

### What I learned

Google puts its signature on the tool call, not on the thought before it. So a stored thought of Google's looks like one in plain text, and only the provider's name tells that it is a summary.

A signature for a made image can be larger than the image: 733,264 bytes for a JPEG of 391,147.

Within one provider, opaque data of one model sent to another is accepted and quietly left out, with the reason `model_binding_mismatch` or `model_mismatch`.

Hetzner's cache was seldom read. The bytes were the same, and Modal, with the same server program, read it each time.

### What was tricky

Self-review had three families: Claude fable, OpenAI gpt-6.3-astra at xhigh, and Gemini through `agy`. I moved `.env` out of the worktree while they read it.

- All three saw that content beside known content was dropped without a word, that waiting for a server to start used up the retries, that an error which only mentions a setting made the program drop it for good, and that a test could crash on a message with only a signature.
- OpenAI and Claude saw that several summaries of a thought were joined with line breaks that the model never wrote. Each summary is now a thought of its own.
- OpenAI alone saw that half of a Modal token could reach an error, since only the whole token was replaced. It also saw that my check of call IDs passed if both results named the first call.

I left three points. The live restart test starts the program anew within the test's own process, since the recorded responses have to get in between; check 2 with the stand-in and check 6 start real processes. OpenAI and Google models are taken to see images, as all their current models for conversation do. And a cache miss at Google is tried once more before the test fails.

### What warrants review

Rules 3, 4, and 9 to 15 in `/llm/llm.go`, since another app must follow them too. The rule on summaries goes further than the spec. `/provider/http.go`, for what can reach a log or an error. To run it: `make testnet-up && make test-live`, with the keys in `.env`.

### Future work

The spec could say that a readable summary of reasoning goes to no other provider. The model Lexicon's known values lack `hetzner` and `modal`. Audio, PDF, and files as the results of tools are not sent to any model.

An answer that is refused by the provider's stop reason is shown and not stored. A refusal in the model's own words is a message like any other.

## Step 22: Three open-weight shapes, at Modal

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-shapes/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Put Muse Glimmer 1.0, a DeepSeek model, and a Mistral model behind `llm.Model`, try for real where each was expected to differ, and say whether the records, the request rules, the spec, and the Lexicons hold.
**Inferred intent:** Find out whether samsin's records fit open-weight models in general, before the design settles around the few that were tested.

The scope changed twice through the lead. There were to be no accounts at DeepSeek and Mistral; Markus asked: "Can we run a small Mistral model on Modal? I'd prefer that. Maybe even Deepseek Flash 1214?" Then Ministral 3 went from 3B to 14B on the same server, and DeepSeek became the endpoint that Modal hosts itself, paid per token.

### What I did

`/experiments/modal/glimmer1.py` and `/experiments/modal/mistral_ministral3.py` are two more servers of our own, and the README there also says how to make and stop the hosted DeepSeek endpoint. In `/provider/chat.go`, `chatFormat` holds what differs between servers that take Chat Completions: the name of a thought, a system message, whether a text goes apart from a call, and whether calls go last.

The rules at the top of `/llm/llm.go` got three more. Rule 16 puts a text before a call in a message of its own for Glimmer. Rule 17 sends Ministral 3 the system message that its maker publishes, and is marked UNDECIDED. Rule 18 puts what came after a call before it, for Ministral 3 and DeepSeek.

Glimmer and DeepSeek are in all the live tests. Ministral 3 is only in those that it always passes. Two live tests are new: that a text beside a call is seen, and that a thought is in the prompt. The clients I first wrote for DeepSeek's and Mistral's own APIs, from their documentation, were never tried and are out again.

All counts are in `/docs/research/open-weight-model-shapes-2026-12-23.md`, under "Tried".

### Why

A server can drop something without an error, and then only the model's answer or the size of the prompt shows it. So each difference was tried against the running model, several times, and not read from a template alone.

### What worked

The records needed no change for any of the three. Where the prompt could be rendered, that settled questions that asking the model could not. For DeepSeek, where it cannot, its published encoder gave exactly the token counts that the endpoint reported, for nine requests.

Comparing the size of the prompt with a short and a long thought is a cheap check that a thought arrives. With the wrong name planted it failed: 455 tokens both times.

### What didn't work

vLLM's parser `muse_glimmer` turned the string `79110` into a number before samsin saw it. The older parser `muse` does not, so the server uses that.

Ministral 3 refuses every effort, `reasoning_effort='low' is not supported for this model`. The client dropped it and asked again, but the first request of each start then differed from the rest, and the test said so. It is now asked without one from the start.

Ministral 3 3B passed 22 of 30 pairs of check 6 and the 14B 21 of 30, for different reasons. The 14B often does not call a tool, and sometimes thinks for longer than the ten minutes the client waits: `net/http: request canceled (Client.Timeout exceeded while awaiting headers)`. The temperature that Mistral recommends made the long thinking worse, so I left it.

DeepSeek refused a text between a call and its result with a 400, `insufficient tool messages following tool_calls message`, and so did Ministral's server, `Not the same number of function calls and responses`. I had first written that down as a known limit. The review showed that `/chat/chat_test.go` stores just that order, so such a conversation could never go on. That is why rule 18 is there.

### What I learned

DeepSeek at Modal takes a thought only as `reasoning_content`, and ignores vLLM's `reasoning` without a word. It never refused a request for missing reasoning, so if DeepSeek's own API does, that is the API and not the model.

The system message that makes Ministral 3 think also makes it call tools less often.

### What was tricky

Several drafts of counts in the note were wrong, and I found that only by counting again from the log of the probes. One Ministral count was off in a way that no reader would have seen.

Self-review had Claude fable, OpenAI gpt-6.3-astra at xhigh, and Gemini through `agy`. I moved `.env` out of the worktree while they read it, and put it back.

- All three saw that my rule for a trailing `1` in the variable `MODAL_GLIMMER1_URL` could send a model to another model's server. It is now an exception for that one model. All three also saw that the hosted DeepSeek was waited for as a server that starts, for ten minutes.
- OpenAI and Claude saw the text after a call, an effort sent to Glimmer that does nothing, a live test that could crash on an answer without text, and a sentence in the note that denied the system messages it reports.
- OpenAI alone saw that the unit test for Ministral's system message compared only its start.

I left two points. The client waits ten minutes and allows 16,000 tokens, which a slow server cannot write in that time; only Ministral met it. And the 3B, which is no longer deployed, is not known to the client by name.

### What warrants review

Rules 16 to 18 in `/llm/llm.go`, and rule 17 first, since it is not agreed. `openModal` in `/provider/chat.go`. To run it: `make testnet-up && make test-live`, with the keys and addresses in `.env`. The first run of the day also starts three servers.

### Future work

Rule 17 needs a decision, and perhaps a sentence in the spec. The model Lexicon's known values still lack `hetzner` and `modal`. What DeepSeek's and Mistral's own APIs do stays unverified. The Modal credits end on 2026-12-31, and the servers should be looked at again then.

## Step 23: Answers from Ministral 3 that do not end

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-liveflake/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** `make test-live` failed once in ten minutes of waiting for Ministral 3 14B. Find out why with measurements, fix it in the right place, and show that it holds, without a test that hides a fault of ours.
**Inferred intent:** Real-model runs that can be trusted: a failure should mean something.

### What I did

The log of the server still had the failed request, so I began there. Then I sent the exact requests of the live tests many times, and read the raw tokens.

In `/provider/chat.go`, Ministral 3 now gets `"strict": true` on each tool, and a limit of 10,000 tokens instead of 16,000. In `/provider/http.go`, no error has the host of a server at Modal any more. In `/cmd/samsin/main_live_test.go`, a check has three attempts where a model may not do its part, and a cut-off answer is no failure where only the size of the prompt counts. What was sent is now looked at directly in more places, and a miss there fails at once. The counts are in `/docs/research/open-weight-model-shapes-2026-12-23.md`, under "Answers that do not end".

### Why

The server was warm, and wrote about 16,000 tokens at 25.5 to 27.9 a second until the client gave up. Usually the model had begun a tool call by mistake, and did its thinking where the tool's name should be. Only the server can stop that, and `strict` makes it do so. Thinking in circles is rarer, and `strict` does not stop it. There the limit has to come before the timeout, because the program asks again after a cut-off answer and not after a timeout.

### What worked

Asking for the raw tokens with `return_token_ids` showed the cause at once. In 25 of 150 answers the first token was `[TOOL_CALLS]`. With `strict`, 85 of 550 answers still began so, and all of them ended.

### What didn't work

My first probe did not stream, and its connections were cut without a word after about six and nine minutes. Go's client keeps its connections alive, so samsin does not have this. Streaming then gave `The read operation timed out` after two minutes with nothing received, because the server's parser holds back a tool's name until it ends. I took both for faults of the server until I looked at the tokens.

`thinking_token_budget` looked like the right tool. The server took it and ignored it.

The whole of `make test-live` ran six times and failed three times, never with Ministral. Each time it was another weakness of the tests:

- Muse Glimmer 1.0 did not think about a puzzle, `the second model had no thought in between`. With three attempts it still missed twice in a row once, so the test no longer asks it for a thought where it is sent none.
- Qwen4 wrote "Maybe I made an error: the dunlin" in a thought, and the test took `error: ` anywhere in the output for an error of the program.
- GPT-6 Luna named the boat that it found right itself, and not the one that the last answer had said.

The sixth run passed 120 of 120, none of them in a second attempt. After it a second review led to stricter tests, and those had only cheaper runs of 73 of the 120 cases, without most of the pairs with Gemini, Claude Sonnet, and GPT-6.2 Sol, since the ceiling for the providers was near. Its first try failed once: Qwen4 would not say the result, because the first question had told it not to. The later questions now say that it may.

My first version of the attempts asked the image question again in the same conversation. All three reviewers disliked something about it: a model that is told to count again knows that its number was wrong.

### What I learned

A field that vLLM accepts is not a field that it obeys.

The model also makes plain mistakes: in 5 of 150 answers it said that it had not been told the colour of the lamp, with the text in its prompt. So the test for a text beside a call would have failed now and then without any answer that did not end.

### What was tricky

More attempts must not let a fault of ours pass, and once they did. I sent the result of a tool as an empty text, and the test passed in its second attempt: Glimmer had worked out the product of the two long numbers in a thought of four minutes. So the test now looks for the result in the request, and a wrong product from the second model gets no other attempt.

The other planted faults were caught: the thought left out, the text beside a call left out, the image left out, the image's bytes in the request where the model is not shown them, the thought dropped from an answer, an error in reading an answer, and the second model's answer not sent.

Self-review had Claude fable, OpenAI gpt-6.3-astra at xhigh, and Gemini through `agy`, with `.env` out of the worktree. They agreed on the attempts, on a comment in `/provider/chat.go` that told what callers do, on a host with a port that was not hidden, and on errors while reading an answer. Two found the limit close to the timeout. I kept it: in nine hours of the server's log the slowest was 18.2 tokens a second, with eleven requests at once, and 25 alone. OpenAI alone saw that a missing size of the first prompt would let the thought test pass.

A second round, by OpenAI and Gemini, was on the final tests. Both saw that some checks of our own code came after a reason to try again, so that a fault could cost one attempt and be gone in the next. They come first now. A thought that is lost also shows, since the model then wrote more tokens than the answer that is stored. I left one point: a model that begins a line of its own with `error: ` still fails the test.

### What warrants review

`openModal` in `/provider/chat.go`, and whether each test in `/cmd/samsin/main_live_test.go` still fails when it should. To run only the cases with Ministral: `make test-live TEST_LIVE_FLAGS="-run Live/Ministral"`.

### Future work

An answer of more than 10,000 tokens from Ministral 3 is now cut off, and the puzzles in Step 22 came close to that. A longer wait would need the server's `exit_grace_period` to be longer too. With `strict` the model still calls a tool that nobody asked for, about one time in seven for one request, and such a call is stored like any other.

## Step 24: Ministral 3 out of the prototype

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-dropministral/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Take the model out of the code and the tests, remove its server, keep what it showed, make rule 17 say what is now agreed, and give one live check further attempts.
**Inferred intent:** Runs with real models that are cheap and can be trusted. Markus: "Yes, remove Ministral."

### What I did

In `/provider/chat.go` the model's case is gone, and with it `system`, `strict`, and `maxOutput` in `chatFormat`, which no other model used. `callsLast` stays, since DeepSeek at Modal also refuses a text between a call and its result. In `/cmd/samsin/main_live_test.go` its nine cases are gone, and two allowances for a cut-off answer that came with it.

Rule 17 in `/llm/llm.go` is no longer marked as undecided. It says what the spec says about a system message that a model needs from its maker, names the spec, and says that no model in the prototype needs one.

I deleted `/experiments/modal/mistral_ministral3.py`. Every file in that folder is a server that runs, and the README tells the reader to deploy them. The research note names the commit that has it, `e1909fd`. At Modal, the app `samsin-mistral-ministral3` is stopped and its volume deleted. The variable `MODAL_MINISTRAL3_URL` is gone from both `.env` files. Its comment line is still there.

### Why

The small Ministral 3 models are probably not representative, and made the runs unreliable and expensive. What was measured on them stays in `/docs/research/open-weight-model-shapes-2026-12-23.md`, with a paragraph at the top of the section that says that the model is out.

### What worked

Two whole runs of `make test-live` passed, 95 of 95 cases each, in 8 minutes 9 seconds and 6 minutes 45 seconds. The first was before the last changes to the tests, and the second after them. One case needed a second attempt in the first run, and two in the second. `make test` and `make test-testnet` pass.

### What didn't work

My first version of the new attempts was too weak. It looked for the calculator's result anywhere in the request before it let the model try again. The review showed that a result in a place that the server ignores would get past that.

Gemini could not review: `Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 128h35m8s.` A second Claude took its place.

### What I learned

A check that has further attempts needs a check of our own side that is as exact as the attempts are generous. With the result left out, Glimmer wrote 5,467 tokens, so it may well have worked the product out again. Only the look at the request catches that every time.

### What was tricky

`checkRequest` in `/cmd/samsin/main_live_test.go` now wants each result beside its call's ID, and each text by the person, in every test that uses it. The check for a lost thought now comes before every reason to try again.

I planted faults and took them out again. With the first version: the result sent as an empty text, for Luna and then Glimmer. With the final one, for Haiku and then DeepSeek: the result empty, the result in a member that the API does not know, the person's last question left out, and the thought dropped from the answer. Each failed in the first attempt.

Self-review had Claude fable twice and OpenAI gpt-6.3-astra at xhigh, with `.env` out of the worktree. All three found the weak check. OpenAI alone saw that the question itself was not looked for, and that a lost thought could hide behind a second attempt. Both Claudes disliked that rule 17 spoke of "no model here", and saw the allowances for cut-off answers.

### What warrants review

`checkRequest` and `TestLiveAnotherModelContinues` in `/cmd/samsin/main_live_test.go`, and rules 17 and 18 in `/llm/llm.go`. To run it: `make testnet-up && make test-live`.

### Future work

OpenAI's review also named three things that were there before. I read the code for each and changed nothing:

- Gemma 4 26B drops a result without an error if a text stands between it and its call, by its template. Rule 18 is not used for Gemma, which can be opened in the prototype but is in no live test.
- By rule 4, an unknown part with opaque data holds back all opaque data for its provider. Thoughts of that provider in plain text are still sent. No provider has both today.
- In `/provider/openai.go`, a plain thought by another model directly before one by OpenAI would go into OpenAI's summary. It needs an answer that is only a thought, and then a change of model within the turn.

## Step 25: Muse Glimmer 1.5, and results in the order of their calls

**Author:** builder

### Prompt Context

**Verbatim prompt:** Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-glimmer15/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line.
**Interpretation:** Run Glimmer 1.5 on a server of our own, on a pinned nightly build of vLLM or else on 0.35.0, make it a member of the live tests, and measure how it differs from 1.0 for stored conversations.
**Inferred intent:** Find out whether two versions of one family can need opposite things from the same records, and what that asks of an app. Markus chose the nightly build with "Yes, B, A as fallback."

### What I did

`/experiments/modal/glimmer15.py` is the server, a copy of `/experiments/modal/glimmer1.py` with another model and image. The nightly build started at the first try and is what runs.

The prototype needed no code for the model. In `/llm/llm.go`, rule 16 now says what each version of Glimmer needs, and rule 5 is new in one point: the results of an answer's calls go in the order of the calls. In `/provider/provider.go`, a variable such as `MODAL_GLIMMER1_URL` no longer fits the name of 1.5.

In `/cmd/samsin/main_live_test.go` Glimmer 1.5 is in every test that 1.0 is in, and in two pairs with 1.0 itself. Two tests are new. One looks at the prompt that the server made, for a text beside a call. The other stores two results in the other order than their calls, for eight models.

The counts are in `/docs/research/open-weight-model-shapes-2026-12-23.md`, under "Muse Glimmer 1.5 on our own vLLM".

### Why

Glimmer 1.5 sees a text beside a call whether it is sent with the call or apart from it. So asking the model about the text, as the older test does, could not tell right from wrong. What differs is what the model does next: after such texts sent apart it stopped without a call in 8 of 20 tries, and in 0 of 20 when they were sent with the call.

### What worked

Two whole runs of `make test-live` passed, 125 of 125 cases each, in 8 minutes 44 seconds and 6 minutes 29 seconds. One case needed a second attempt in the first, and none in the second. `make test` and `make test-testnet` pass.

vLLM's `/tokenize` and `/detokenize` show the prompt for a request, and `return_token_ids` shows what the model really wrote. Most questions were settled there, and asking the model came second.

### What didn't work

To compare images I put 0.35.0 on the same server for a while. With the flags of 1.0 it never started: `ValueError: No available memory for the cache blocks.` It started over and over for about eight minutes while my probe kept asking, which cost about 0.40 US dollars. It keeps room for video. With `--limit-mm-per-prompt '{"video": 0}'` it started.

The fault with images that was expected on 0.35.0 did not show. After the first 16 grids of letters I had 4 wrong on 0.35.0 and none on the nightly, and thought I had it. With 48 each it was 5 and 4. The model had read every grid right in its thought, and had ended its answer early. The source does show that 0.35.0 ignores the setting.

I left the parentheses of a test filter unquoted in `make test-live TEST_LIVE_FLAGS=...`, and the first planted fault then ran no test at all.

### What I learned

The server loses text. When the model says something between two calls, the answer has both calls and only the first text, 16 of 16. Streamed, all of it came. The prototype does not stream.

GPT-6 Luna, GPT-6.2 Sol, and Inkling 2 Mini also go by the order of results, though they are sent the ID of each. With two results the other way round they gave the wrong one in 10 of 10 answers. I had taken that for a matter of Glimmer, whose prompt has no IDs, and only tested the others because it was cheap.

### What was tricky

Which fix the order needed. I first put it in the format for the two Glimmers. The new test then failed for Luna and Inkling, so it moved to `llm.NewRequest` for all models.

I planted faults and took them out again: the text sent apart from its call, the thought under a name that the server ignores, an empty tool result, and the image left out. Each failed the test that should see it. The older test for a text beside a call passed with the first of them, which is why the new one is there.

Self-review had OpenAI gpt-6.3-astra at xhigh and Claude fable twice, with `.env` out of the worktree. Gemini had no quota left: `Individual quota reached.`

- All three saw that 1.5 went to the server of 1.0 if its own address was missing, that the summary in the research note said the opposite of the measurements, that my first version of the prompt test failed on an answer that was cut off, that rule 16 claimed too much, and that the live tests' cost was out of date.
- All three saw that the same test read the server's address for itself, and OpenAI alone that it could so send the token somewhere else. OpenAI alone also saw that our own example records have results in the other order.
- All three saw that a live run across midnight fails, since the date is in Glimmer's prompt. That was so for 1.0 too, and I left it.

### What warrants review

Rule 5 and the end of `NewRequest` in `/llm/llm.go`, since it changes what every provider is sent for a conversation whose results are stored in another order. `modalAddress` in `/provider/provider.go`. To run it: `make testnet-up && make test-live`.

### Future work

- Whether the client should stream, so that no text is lost and the order is kept.
- Whether the spec should say in which order results are written or sent.
- A text after a call, or a thought between a text and its call, still goes to Glimmer 1.5 apart from the call. It writes neither without streaming, but records by other models can hold them.
- When a release of vLLM reads `use_ij_pos_encoding`, the server can move to it.

## Step 26: Check 7, the trial, as a page

**Author:** main

### Prompt Context

**Verbatim prompt:** "Yes, start the survey. I won't be running the CLI." Then, offered a page in place of running it himself: "yes, Artifact". Then, having opened the page: "Yes, looks good."
**Interpretation:** Check 7 of the agreed verification is Markus's own trial, ending with a look at the raw records, and it fails if the records look wrong to him. He would not run the command-line program, so the trial was run for him with real models and shown on a private Artifact page, with the raw records beside the conversation.
**Inferred intent:** To judge the records, which he designed field by field, without spending his time on the terminal.

### What I did

A sub-agent ran the trial on 2026-12-24 against the local test network, in one account and two processes: Claude Haiku 5.5 with the calculator and `/testdata/media/harbour.png`; then, from the records alone, GPT-6 Luna, Google's image model drawing an apple, and Inkling 2 Mini on our server at Modal. It fetched the records over the PDS's own API, validated them with `lexicons.Validate`, `lexicons.ValidateKey`, and `lexicons.CheckRules`, and published one private page: the conversation by following each part's `parent`, every raw record, the other records in full, both terminal transcripts, and a list of things to look at. It changed nothing in the repository. I relayed what the page points out and asked whether the records look right.

### Why

All seven checks of the Verification at the top of this diary have to pass before the Goal is met. Checks 1 to 6 are run by `make test`, `make test-testnet`, `make test-live`, and the independent reader of Step 20's follow-up. Check 7 is a person's judgement and cannot be automated.

### What worked

Every step of the trial worked on the first run. There were 25 records: 16 parts (11 messages, 3 thoughts, 1 tool call, 1 result) in one unbranched chain, 5 models, and one each of tool set, persona, conversation meta, and assistant. All 25 validated, and all 42 strong links matched the record they name. Markus answered "Yes, looks good." With that, all seven checks have passed.

### What didn't work

Nothing failed. Google refused the thinking-level setting once, and the prototype asked again without it, as it is built to.

### What I learned

The page showed things the tests do not put in front of a reader: one `/file` line becomes two parts with the same `createdAt`; two things are sent that are in no record (a placeholder signature that Google needs on another model's call, and the sentence "This file is from you, the assistant:" before the assistant's own image); Google's signature on its image was 625,796 bytes beside an image of 236,030; two models had no `displayName`; the conversation had no title; and the PDS returns shorter field names first, so `$type` is not on top.

### What was tricky

The trial ran while a builder used the same worktree and test network, so the sub-agent was told to write only to the scratch folder, to start the network if needed, and never to stop it.

### What warrants review

The trial did not send opaque data back, since no model was asked again after producing any; the live tests cover that. It had no text beside a tool call, failed result, branch, or cut-off answer. Opaque text over 80 characters is cut on the page, so those records are not shown whole there. The page is private to Markus and is not in the repository.

### Future work

The design questions that the prototype raised are still to be settled one at a time: the order of results, text beside a call for a model the app does not know, refusals, summaries of thoughts, the known providers, long text in a blob, slow tools, and the rest of `/docs/TODO.md`.

## Step 27: A record says what its blob is

**Author:** builder

### Prompt Context

**Verbatim prompt:** "Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-blobtype/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line."
**Interpretation:** The brief had four parts. Write and read the new optional `mimeType` of `org.samsin.alpha.defs#blob` everywhere, so that a long text comes back as text whatever the PDS takes it for. Make every comment and note say truly what the spec says, after several sentences had left it. Find out on the running servers whether Gemma 4 loses a tool's result when a text stands before it. Show it all with tests, planted faults, and a run with real models.
**Inferred intent:** The spec now says "A record says what a blob is", and the prototype is the proof that the rule works against a real PDS, with prose as ordinary as "BMW makes cars".

### What I did

`/space/content.go` now has one way to make a blob form, `blobContent`, which always gives the type beside the blob. Reading goes by that type, and by the one inside the blob only if there is none. The refusal of long messages that look like files is gone. `agreeOnBlobs` wraps every write that names blobs and settles with the PDS which type each blob has there. `/space/space.go` compares tool sets without the PDS's type, so that the same set is found again. `/chat/chat.go` goes by the bytes where a file has the name of an image, since the PDS no longer corrects that.

The examples show the field given and left out in all three places, with a new long message that the PDS takes for a film, and `/testnet/smoke.sh` writes them. `make testnet-example` has a message that starts "BMW makes cars".

Rule 18 in `/llm/llm.go` now covers both sizes of Gemma 4 (`callsLast` in `/provider/chat.go`). The package doc of `llm` says which rules are in the spec, and `/docs/models/` says of each other rule that it is the prototype's own. Research notes that would mislead got a dated line.

### Why

The PDS decides a blob's type from its first bytes and refuses a record that names another, so the type inside the blob cannot say what the record means.

### What worked

Red before green showed each fault first. `TestLongTextIsReadBackInAnotherProcess` puts a text in every place there is, for eight beginnings that the PDS mistakes and one that it does not, and reads it back with the built program in a new process.

I planted eleven faults, one at a time. Ten were caught. Reading by the blob's own type failed all eight beginnings in the new process; naming the blob with the type that the app meant failed with `Referenced Mimetype does not match stored blob. Expected: image/bmp, Got: text/plain`. The eleventh, taking the type of the latest upload and not the first, changed nothing that can be seen, so the condition it removed was not needed, and I took it out.

Gemma: with a call, a text, and the result, the result was missing from the prompt in 6 of 6 requests to each size, and both made up a boat every time ("Sea Star", "Salty Dog"). With the text put before the call, both were right in 6 of 6. The new live test failed for both before the change and passes after it.

`make test` passes with 1,060 tests and subtests, `make test-testnet` with 1,192, and a whole `make test-live` with 136, none failed or skipped. After the review I ran the live tests that touch the changed code again, 40 passes.

### What didn't work

My first `agreeOnBlobs` gave up on an answer with five blobs of which three were wrong: `it cannot be stored, since the PDS disagrees about the type of a blob: Referenced Mimetype does not match stored blob. Expected: text/markdown, Got: text/plain`. After it had learned one type, it suspected that blob again. It now remembers which types an error has told it. A property test with a scripted PDS then ran 2,000 cases of any blobs wrong in any order.

My test data was also too short once: "one " 5,000 times is 20,000 bytes and fits in the record, so there was no blob to look at.

### What I learned

The PDS keeps the type of the first upload of the same bytes, but answers the second with the new one. `getBlob` in a Space does not know a blob that no record names, so the text of the `InvalidMimeType` error is the only place where the kept type can be read. It names two types and not the blob.

### What was tricky

If several blobs of one answer were named `text/plain`, the error does not say which is wrong. For one attempt each gets a parameter of its own, as in `text/plain; blob=2`. That attempt fails, and its error quotes the parameter. If another process writes a record with the same bytes in that moment, the attempt succeeds and the parameter stays inside the blob, where nobody goes by it.

### What warrants review

`agreeOnBlobs` in `/space/content.go`, above all that it depends on the wording of an error. If a PDS words it differently, the write fails as before with that message, and nothing is lost.

The review was by OpenAI (gpt-6.3-astra) and two Claudes (fable), since Gemini's quota was used up. All three saw that `accept` is called again for each attempt, which its doc now says; that an attempt with parameters can succeed after all, which the comment now says; and that a long thought from a record without `mimeType` is now a file if the PDS took it for one. That last follows from the agreed rule, and a test holds it. OpenAI alone saw that a sound named `.png` was taken for an image, which I fixed. I also made a type count in lower case and without parameters, corrected a test that could panic, and added Inkling 2 Mini to the new live test. I left one point of OpenAI's: a PDS that checked blobs in another order each time could use up the attempts. The reference PDS goes in the order of the records.

### Future work

A record without `mimeType` is still read by the PDS's guess. Whether an app must always write the field is a question for Markus, and so is whether the note on the PDS goes upstream.

An image in the HEIC format with the name of a JPEG is not recognized by Go's standard library, so it is stored under its wrong name's type. A message by the person between a call and its result was not tried with Gemma, since the prototype never writes one there.

## Step 28: The type beside a blob is required, and the fallback is gone

**Author:** builder

### Prompt Context

**Verbatim prompt:** "Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-blobrequired/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line."
**Interpretation:** Markus had agreed that `mimeType` beside a blob is required and has at least one character, and the lead had changed `org.samsin.alpha.defs`. Bring the examples, the tests, the prototype, and the prose in line, take out the reading by the type inside the blob, and settle what the prototype does with a record that lacks the field.
**Inferred intent:** The type inside the blob is the PDS's guess, so a reader that falls back to it hides a record that is wrong. With nothing published yet, it costs nothing to rule that out.

### What I did

Every blob in `/examples/` has its type beside it. The content hashes in the chain of parts changed from the second part on, since each part holds the hash of the one before. The second tool in `/examples/org.samsin.alpha.tools/blob-schema.json` was there only to show the field left out, so it is gone. In `/lexicons/lexicons_test.go`, a blob without the type and one with an empty type are now refused in a part's clear and opaque content and in a tool's schema. The property tests have a lower limit too, and faulty tools of both sorts. `/experiments/provider-tools/records.go` writes the field, since its test checks records against our Lexicons and failed.

In `/space/content.go` a blob is read by the record's type alone. What the prototype does with a record that is not valid was already settled in the code, though written down nowhere: it does not run the validator on what it reads, but a part that it cannot read stops its own conversation from opening, with an error that names the record; other conversations open, and the list still shows both. A tool set that it cannot use is passed over, and a new one is written. A blob without a type, or with an empty one, now goes the same way, also where the type would not matter, as in a tool call's arguments or in opaque data. The error says that a field that the Lexicon requires is missing or empty, and says so for a text form without its text too, where it used to say that the form was not known.

No records were moved over. Blobs stored before 2026-12-25 have no `mimeType`, a long thought among them, and a conversation that has one no longer opens. Such records exist only on test networks that were thrown away.

### Why

A conversation read by a guess can send a model a text as an image and nobody is told. An error that names the record is worse for that one conversation, and better for everything else.

### What worked

Red before green: the new tests in `/space/space_test.go` failed for the ten cases of a blob without a type or with an empty one, and for both tool sets, and passed for the forms without a blob or a text. That is how I knew what the prototype did with other records that are not valid.

The planted faults in the Lexicon, `mimeType` taken out of `required` and `minLength` lowered to 0, are each caught by three record cases, one for each place. The fault "write a blob form without `mimeType`" makes 42 tests and subtests fail in `/space`, `/chat`, and `/cmd/samsin`, since the prototype checks each record before it writes it: `error validating record as org.samsin.alpha.conversation.part: required field missing: mimeType`. Bringing the fallback back fails 11, refusing only where the type is needed fails 7, and reading by the type inside the blob always fails 26.

`make test` passes with 1,064 tests and subtests, `make test-testnet` with 1,215, `make testnet-smoke` with 41 checks, and a whole `make test-live` with 137, none failed or skipped. It took twelve minutes. In one check a model gave a wrong answer once and a right one on the second attempt, which the check allows. By the tokens it logged and their list prices it cost about 0.60 US dollars at the paid providers, and by the billing report 2.87 at Modal. `modal container list` was empty ten minutes after the last request.

### What didn't work

I missed a place at first. My search printed more than I read, and rule 9 in `/llm/llm.go` still told a reader to use the type inside the blob. All three reviewers found it.

The smoke test uploads a PNG for the example that is a JPEG. With the type in the example, it wrote a PNG that the record called `image/jpeg`, and passed. It now gives the blob the type that it was sent as.

To see which tests catch a change to the Lexicon, I changed `/lexicons/org/samsin/alpha/defs.json` in the worktree twice for a moment and put it back. A copy would have been the place for that, as the planted-fault test does it.

### What I learned

`make test` alone does not catch a blob form written without the type. Nearly everything that writes needs the test network.

A file without a type never got as far as a record: the PDS answered `Request encoding (Content-Type) required but not provided`. The prototype now refuses it before the upload, and says why.

### What was tricky

The test helper `blobForm` used to leave the type out. When it gives the same type in both places, a case for an empty type inside the blob breaks two rules at once, so those cases now change the inner type alone.

### What warrants review

`readContent` in `/space/content.go`, and `TestContentThatIsNotValid` in `/space/space_test.go`, which holds the decision.

The review was by OpenAI (gpt-6.3-astra) and two Claudes (fable), since Gemini's quota was used up. Apart from the above they led to a clearer comment on the field, a test with a part that names a tool set that is not valid, and narrower sentences in `/docs/models/README.md` and `/docs/TODO.md`. OpenAI called one thing serious, and I checked it in the real program: at the start it opens the latest conversation, and if that one cannot be read, it stops with the error, so that `/list`, `/open`, and `/new` cannot be reached. That holds for any part that cannot be read, and was so before. I left it, since what the program should do instead is a choice.

### Future work

What the prototype does at the start when the latest conversation cannot be read.

## Step 29: The name of a file, and a start without the latest conversation

**Author:** builder

### Prompt Context

**Verbatim prompt:** "Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-blobname/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line."
**Interpretation:** Markus had agreed that a blob can carry the bare name of the file it came from, and the lead had added `name` to `org.samsin.alpha.defs#blob`. Make the examples, the tests, and the prototype hold and use it, find out what each provider can be told, treat a stored name as untrusted when saving, and have the program start although the latest conversation cannot be read.
**Inferred intent:** A file that comes back out of a conversation should be the file that went in, name included, without a record written by another app being able to do harm.

### What I did

`/examples/` shows the name in each place where the blob form is used. `/lexicons/lexicons_test.go` holds both limits there, 1 and 255 bytes. `CheckRules` in `/lexicons/rules.go` refuses a slash or a backslash in the name, since a Lexicon cannot say that and the spec does. It lets `..` through, which has no path in it but is no file either.

`/file` stores what follows the last slash or backslash of the path. A name of more than 255 bytes, or one that is not UTF-8, is left out, and the person is told. It is not shortened, since a shortened name is the name of another file and a part never changes. Long texts, answers, and images by a model have no name. `/save` without a path takes the last file in the conversation, whoever sent it, and writes it in the current folder under its stored name. It refuses a name with a slash or a backslash, one that begins with a dot, one that is not local to the folder, and one with characters that cannot be seen. The conversation shows the name in quotes, as in `Robin: ["harbour.png", a file of type image/png, 65966 bytes]`.

Google is sent the name, as `displayName`. Nobody else has a field for the name of an image, and the prototype sends no other files.

At the start, a latest conversation that cannot be read is an error on the screen and no longer the end of the program. A new conversation begins, and a line says that `/list` and `/open` reach the others. `Conversations` in `/space/space.go` lists a conversation whose own record cannot be read, where it used to fail for all of them. If the PDS fails or the connection breaks, the program stops as before.

### Why

The name in a record can be anything that any app wrote. Used as it stands, `/save` in a conversation from elsewhere could write `~/.zshenv`.

### What worked

Red before green, for each part. The planted faults that count most: with the whole path stored, 26 tests and subtests fail, the one that reads the records back in a new process among them. With the stored name unchecked, one fails, and says `"../harbour.png" led to [/current/harbour.png]`. With the start as it was, four fail. With a new conversation whatever the error, two.

Asking the providers instead of only reading about them. Google documents `displayName` as "the name used to refer to this blob to the model", and takes it, but none of 13 answers by three models knew the name, and the prompt had as many tokens as without it. Anthropic and OpenAI each refuse a name on an image with a 400, and Hetzner takes it and ignores it.

`make test` passes with 1,171 tests and subtests, `make test-testnet` with 1,341, `make testnet-smoke` with 41 checks, and a whole `make test-live` with 137, none failed or skipped. The live one took fifteen minutes. By the tokens it logged it cost about 0.45 US dollars at the paid providers, where the price for Gemini Helium is my estimate, and by the billing report 3.12 at Modal. `modal container list` was empty ten minutes after the last request.

### What didn't work

My first version began a new conversation whatever went wrong at the start. All three reviewers found it: one failed request for a blob would have left an empty conversation, which is then the latest, so the real one would not have come back by itself. The error `ErrUnavailable` in `/space/content.go` now tells the two apart.

It also let `/save drawing.png` take a text with a name, which all three found too. That form should have stayed as it was.

The first planted fault for `/save` failed on the message that the test looked for, and not on the file outside the folder, so the test now looks for the file first.

Two requests to Gemini Helium timed out while I was trying the name, so I asked it 16 times more, half with a name and half without. One timed out, without a name, so the name is not the cause.

### What I learned

A name that is written as text in a record of the text form is no concern of ours, since the Lexicon gives a text no name. With the field in the struct that both forms are read into, `"name": 42` in a text would have closed the conversation. One reviewer saw that.

`filepath.IsLocal` says yes to `..\harbour.png` on a Mac and no on Windows. A file saved here can be carried there, so the backslash is refused everywhere.

macOS puts U+202F, a narrow space, into the names of screenshots, so a rule for safe names that allows only plain spaces would refuse common files. A name in Persian and many emojis need the two joiners, which cannot be seen either, so those two are allowed.

### What was tricky

A file of type `text/plain` is read back as text, since it goes to a model as text. It keeps its name beside the text, and `/save` makes a file of it again. When such a text is written into a conversation, it goes into a blob, since the other form cannot hold a name.

### What warrants review

`isSafeName`, `save`, and `openLatest` in `/chat/chat.go`, and `blobData` in `/space/content.go`, which takes a 400 from the PDS to mean that the blob is not there.

The review was by Claude (fable), OpenAI (gpt-6.3-astra), and Gemini. Beyond the above it led to an error where a name that is not UTF-8 made the request to Google panic, to a narrower check in the live tests, and to a clearer comment on `save`. Two of them noted that `/chat/chat.go` and `org.samsin.alpha.conversation.part` still say that only the provider can read opaque data, where the spec now says that it is meant only for the provider. I left both, since the wording belongs with the Lexicon.

A conversation that cannot be read and has a record key later than any that a clock gives would stay the latest, and each start would begin another one. One reviewer saw that. The PDS takes such keys, though the Lexicon does not. I left it.

### Future work

Whether `/save` with a path should also take the last file whoever sent it. Now a person's own file with a name that is not safe, or without one, cannot be saved.

## Step 30: Three leftovers: opaque data in the terminal, `.` and `..`, and an odd example

**Author:** builder

### Prompt Context

**Verbatim prompt:** "Do not rename the Rex session. You are a builder for the lead maragubot. Read your brief at /private/tmp/claude-502/s/571610289843/scratchpad/handoff-leftovers/brief.md and carry it out. Write your report where the brief says, with STATUS on its first line."
**Interpretation:** Three small things before the prototype is closed. Say in the terminal and the comments that opaque data is meant only for its provider, have `lexicons.CheckRules` refuse the names `.` and `..`, and take the name of a file off the opaque data in an example.
**Inferred intent:** The code, the examples, and the rules should say what the spec says, and nothing that is not true or that nobody does.

### What I did

The terminal shows a part without clear content as `[8 bytes meant only for local]`, in `/chat/chat.go`. In `/llm/llm.go` a comment had the old phrase, and the function `canReadOpaque` is now `mayGetOpaque`. I found no other place in the prototype's packages.

`CheckRules` in `/lexicons/rules.go` refuses `.` and `..` as the name beside a blob in clear content, in opaque content, and in a tool's schema. `bareName` in `/chat/chat.go` gives no name for them, so `/file` stores such a file without one and says so. The note in `/docs/TODO.md` on what validation does not catch follows.

`/examples/org.samsin.alpha.conversation.part/10-message.json` has no `name` on its opaque content. The Lexicon tests then asked for one thing only: `opaqueContent as org.samsin.alpha.defs#blob.name`. That path is now listed in the test as one that no example shows, with the reason. The test fails if an example shows it after all, or if the Lexicon no longer has it. The name on a tool's schema, `bed-plan.schema.json`, stays, since a schema can come from a file.

### Why

OpenAI's phase is stored as plain JSON, so anyone with access can read it. `.` and `..` have no slash in them, but they name folders, and the spec says that the name is that of a file.

### What worked

Red before green for the terminal, the rule, and `bareName`. With `..` alone refused, the three tests for `.` fail, and the other way around. With any one of the three places unchecked, the two tests for that place fail. With every name that begins with a dot refused, the tests that accept `.harbour`, `...`, and `..harbour` fail. With the name back on the example, the example test fails.

`make test` passes with 1,186 tests and subtests, `make test-testnet` with 1,357, and `make testnet-smoke` with 41 checks, none failed or skipped. No live test reads the text that changed, so I did not run `make test-live`.

### What didn't work

My first commits had the change to `bareName` in the one about opaque data, which a reviewer saw. I made the three commits again, before anything was pushed.

### What I learned

On a Mac, a file can be named `harbour\..`. What follows its last backslash is `..`, so without the change to `bareName`, `/file` with that file fails with `clearContent names the file "..", which is the name of a folder`. A reviewer took that change for one that nothing can reach. There is now a test in `/chat/chat_test.go` that sends such a file.

### What was tricky

Not much. The schema still allows a name on opaque data, and `CheckRules` accepts it, so the tests of the limits and of the rules still cover it there. Only the examples leave it out.

### What warrants review

`withoutUse` in `/lexicons/lexicons_test.go`, which is the only place where a test now asks for less than before.

The review was by Claude (fable), OpenAI (gpt-6.3-astra), and Gemini. OpenAI found nothing, and the others only small things, none of them the same. Besides the commits and the test above, I changed a made-up value in a test that was base64 for a text of another length than the test names.

### Future work

`/examples/org.samsin.alpha.conversation.part/10-message.json` now has the same fields as `08-message.json`, so it is there for the story only. The made-up opaque data in `03-thought.json` holds, in base64, the words "bytes only the provider can read". I left it, since a change to it changes the hash in every part after it.

## Step 31: The feature is closed

**Author:** main

### Prompt Context

**Verbatim prompt:** "yes" to "Shall I run that last small round and then close the feature?", and on the servers at Modal: "Leave them, might come in handy".
**Interpretation:** The Goal is met and all seven checks have passed, so after the last round of small fixes the feature ends: what is still open is written down, and the worktree, the branch, and the builders' tabs go. The apps at Modal stay deployed.
**Inferred intent:** To end the prototype cleanly and take the two parked designs, providers' built-in tools and slow tools, as tasks of their own.

### What I did

After the trial (Step 26) Markus and I went through what the prototype had raised, one question at a time, from 2026-12-25 to 2026-12-29. He drew a line for `/docs/spec.md`: it holds what the data is and guarantees, and how to build a request for a model is guidance outside it. Out of the spec went the order of tool results (added and removed the same day), "all the reasoning or none" with the sentences on plain-text thoughts, and "A blob is sent as it is stored"; the entry on a maker's system message was cut to what is true of the data. Into it went: an answer that the provider refused to finish is not stored; a record says what a blob is; a blob can carry the bare name of its file; and opaque data is "meant only for" its provider. In `/lexicons/org/samsin/alpha/defs.json` the blob form got a required `mimeType` and an optional `name`; in `/lexicons/org/samsin/alpha/conversation/part.json` two descriptions changed. He decided against a field that groups the parts of one answer, against adding `hetzner` and `modal` to the known providers, and to keep a part's `tools` link optional for good. Per-model notes for implementers went into `/docs/models/`. Builders did the code for each (Steps 27 to 30), and I ran `make test`, `make test-testnet`, and, where requests changed, `make test-live` myself before each merge. At the end I added the open points to `/docs/TODO.md` and removed the worktree and the branch.

### Why

A feature that is met and merged should not linger as a worktree with a key file in it, and the open designs are large enough to deserve their own goal and verification.

### What worked

Taking one question per message, with the exact wording in a quote block, kept each change to the spec and the Lexicons Markus's own. Running the real-model tests myself before each merge found two things the builders' own runs had not: Ministral 3 running past the client's wait, and Muse Glimmer 1.0 missing a result that was in its request.

### What didn't work

Three of my proposals for the spec were request rules and not statements about the data, and Markus turned them down or had them taken out again: the order of results ("Then a very slow tool call can block a fast one just because it came first", and later "That's per-model implementation details"), a default for a text beside a call, and the longer wording on a maker's system message. I also proposed a marker and a third content form for long text before he found the simpler answer: "Maybe we should just store our own mime type with the blob in the record?"

### What I learned

Whether a sentence belongs in the spec is settled by asking if it is true of the records whatever model reads them. A rule that exists because of how some models read a request belongs in `/docs/models/`, with its measurement and its date. Markus prefers a general mechanism over a special case, and a required field over an optional one with a fallback, when reading the data rightly depends on it.

### What was tricky

Builders shared my worktree, so my own commits to the spec and the Lexicons sat under theirs, and I pushed only after verifying their work. A change to a Lexicon made the tests fail on purpose until a builder had added examples and cases, so those commits stayed local in between.

### What warrants review

The servers at Modal stay deployed at zero containers: `samsin-gemma4`, `samsin-gemma4-26b`, `samsin-inkling2-mini`, `samsin-glimmer1`, `samsin-glimmer15`, and the hosted endpoint `samsin-deepseek-flash-1214`; `make test-live` needs them and the keys in `/.env`. The way the prototype learns a blob's stored type, from the text of the PDS's refusal, depends on the reference PDS's wording.

### Future work

Providers' built-in tools and slow tools, each as a task of its own with a goal and a way to verify it. Deleting a conversation and reading an earlier branch, with whichever task next touches the program. Whether to raise the PDS's guess at a blob's type upstream is Markus's to decide; the draft is in `/docs/research/pds-blob-mime-type-2026-12-25.md`.
