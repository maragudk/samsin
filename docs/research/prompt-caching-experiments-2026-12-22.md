# Prompt caching and made-up tool call IDs, measured

The [note of 2026-12-21](prompt-caching-and-tool-call-ids-2026-12-21.md) answered from documentation whether samsin can make up its own tool call IDs without losing prompt cache hits, and listed the experiments that would settle what the documentation left open. On 2026-12-22 maragubot ran them against the real APIs, between 09:49 and 11:16 UTC: 1,611 requests, 12.09 US dollars. This note says what the providers need, with the evidence, and proposes what samsin should do. Nothing in the spec or the Lexicons is changed by it.

A provider serving an open-weight model is to be tested later. The sections and tables below are laid out by provider so that it can be added.

## What was run

**Models.**

| Provider | API | Models | Settings |
|---|---|---|---|
| Anthropic | Messages, version `2026-10-21`, beta header `thinking-binding-controls-2026-08-01` | `claude-haiku-5-5`, `claude-sonnet-5-6`, `claude-opus-5-6`, `claude-fable-5-2` | adaptive thinking, effort medium, top-level `cache_control` of type `ephemeral` |
| OpenAI | Responses, `store: false` | `gpt-6-luna`, `gpt-6.2-sol`, `gpt-6.3-astra` | effort medium |
| Google | generateContent | `gemini-4-neon`, `gemini-4-carbon` | `thinkingLevel` medium |

**The conversation.** It is about made-up harbour books, with one tool, `read_page`. A person asks a question that takes two tool calls in a row, gets an answer, asks one that takes two calls in a single answer, gets an answer, and asks a third. That is six requests. Every request is built from stored parts only, the way a samsin app would build it. Each conversation starts its system prompt with a random line, so that no two share a cache by accident.

**Three ways of building a request** were compared, each with a cache of its own:

- *verbatim*: everything is sent back as the provider sent it.
- *own*: the least that must be stored is sent back, with the provider's own tool call IDs.
- *made-up*: the same, with made-up IDs from the first time a call is sent back. The made-up ID is the record key of the tool call's part, 13 characters, such as `3n56a6b22252b`.

**Probes.** After the made-up conversation, the finished conversation was sent again and again, each time with one change, such as another ID or one space added to a tool result. The same was done at a point where the turn is *open*: the request ends in a tool result, and the model has yet to answer. A probe that sends the request unchanged comes first and last, to show that a miss elsewhere is a real miss.

**Terms.** A *prompt cache* lets a provider charge less for the start of a request that it has seen before; a *read* is the part of a request served from it, and a *write* is the part added to it. *Reasoning* is what a model thinks before it answers. A provider returns it partly as readable text and partly as *opaque data*, a string only the provider can read: Anthropic's `signature`, OpenAI's `encrypted_content`, and Google's `thoughtSignature`. Anthropic and OpenAI report in a response field, `input_transformations`, any reasoning they removed from the request, or let through although it did not match.

**Markers.** Each claim carries one:

- **Verified**: maragubot ran it. The number of runs is given.
- **Likely**: inferred from what was run; the reasoning is given.
- **Unknown**: not settled; what would settle it is given.

Unless a row says otherwise, a probe ran once in each conversation that was probed: 2 conversations each on Haiku 5.5, Fable 5.2, Luna, and Carbon, and 3 each on Sonnet 5.6, Opus 5.6, Sol, Astra, and Neon.

The probes of one conversation share its cache, so a later probe can read what an earlier one wrote. The figures quoted below are read with that in mind: "miss from there" compares a probe with what had been sent before it, not only with the unchanged conversation.

## Answers

### Anthropic

1. **Do made-up IDs cost cache hits?** No. **Verified**, 10 made-up conversations.
2. **Do they cause a rejection, or dropped or distrusted reasoning?** No, as long as a call has the same ID every time it is sent. If the ID of a call changes while thoughts made after it are still sent, Sonnet 5.6, Opus 5.6, and Fable 5.2 reject the request with a 400. Haiku 5.5 accepts it and reports the mismatch. **Verified**.
3. **What is the least to store?** For a thought, its `signature`, unchanged. Its readable text may be sent empty. For a tool call, its name and its arguments with their members in the order received. **Verified**.
4. **What must be identical between rebuilds?** Everything that comes before a thought that is still sent: the system prompt, the tool definitions, the text of every message and tool result, and every tool call ID. For the cache also the order of the members in a call's arguments, a trailing space, and how consecutive messages by the person are grouped. Spacing in the JSON does not matter. **Verified**.
5. **Other providers in between, or reasoning left out?** Both are accepted. Another provider's turns go in as plain messages and tool calls, and Anthropic then reads its own earlier cache in full. All thoughts may be left out, at the cost of one cache miss. One thought from the middle may not: the three larger models reject that. **Verified**.

### OpenAI

1. **Do made-up IDs cost cache hits?** No. **Verified**, 8 made-up conversations.
2. **Do they cause a rejection, or dropped or distrusted reasoning?** No, as long as a call has the same `call_id` every time. If it changes, Sol and Astra accept the request and remove every reasoning item made after that call, with the reason `prefix_mismatch`. Luna does nothing. **Verified**.
3. **What is the least to store?** For a reasoning item, its `encrypted_content`, unchanged. For a message by the assistant, its `phase`. No item ID and no summary are needed, and a reasoning item must be sent without an `id`. **Verified**.
4. **What must be identical between rebuilds?** The same as for Anthropic. On Sol and Astra a difference removes later reasoning as well as missing the cache; on Luna it only misses the cache. Spacing in the JSON does not matter. **Verified**.
5. **Other providers in between, or reasoning left out?** Both are accepted. All reasoning may be left out. One item from the start or the middle takes every later item with it on Sol and Astra. **Verified**.

### Google

1. **Do made-up IDs cost cache hits?** No. Its cache is best effort and sometimes misses, with Google's own IDs as with made-up ones. **Verified**, 5 made-up conversations and 4 with Google's IDs.
2. **Do they cause a rejection, or dropped or distrusted reasoning?** No. Changing an ID later, or sending no IDs at all, has no effect. **Verified**.
3. **What is the least to store?** The `thoughtSignature`, on the part it came with: the function call, or for an answer the text. Readable thoughts and IDs are not needed. **Verified**.
4. **What must be identical between rebuilds?** Nothing is checked. The cache needs the same text, and the same member name around a tool result's text. IDs, the order of arguments, and the grouping of messages do not count. **Verified**.
5. **Other providers in between, or reasoning left out?** Finished turns by other providers are accepted. In an open turn, a function call without a signature is rejected with a 400, whether another provider made it or the signature was left out. A documented dummy signature gets a call by another provider accepted. **Verified**.

## Evidence

### 1. Made-up IDs and the cache

**Anthropic and OpenAI, Verified.** Of the 18 made-up conversations (Haiku 2, Sonnet 3, Opus 3, Fable 2, Luna 2, Sol 3, Astra 3), each of the 91 requests after the first read everything that the request before it had read and written. The same holds for the 18 conversations with the provider's own IDs (91 requests) and the 16 verbatim ones (80 requests; Fable was not run verbatim). No request got a status other than 200, and none had an entry in `input_transformations`.

Sonnet 5.6, one run. "In" is the whole prompt in tokens.

| Request | Own IDs: in | read | written | Made-up IDs: in | read | written |
|---|---|---|---|---|---|---|
| 1 | 2,074 | 0 | 2,070 | 2,073 | 0 | 2,069 |
| 2 | 2,263 | 2,070 | 191 | 2,261 | 2,069 | 190 |
| 3 | 2,427 | 2,261 | 164 | 2,422 | 2,259 | 161 |
| 4 | 2,605 | 2,425 | 176 | 2,653 | 2,420 | 229 |
| 5 | 2,976 | 2,601 | 373 | 3,025 | 2,649 | 374 |
| 6 | 3,119 | 2,974 | 141 | 3,170 | 3,023 | 143 |

GPT-6.2 Sol, one run.

| Request | Own IDs: in | read | written | Made-up IDs: in | read | written |
|---|---|---|---|---|---|---|
| 1 | 1,555 | 0 | 1,552 | 1,557 | 0 | 1,554 |
| 2 | 1,637 | 1,552 | 82 | 1,639 | 1,554 | 82 |
| 3 | 1,703 | 1,634 | 66 | 1,705 | 1,636 | 66 |
| 4 | 1,861 | 1,700 | 158 | 1,852 | 1,702 | 147 |
| 5 | 2,037 | 1,858 | 176 | 2,019 | 1,849 | 167 |
| 6 | 2,137 | 2,034 | 100 | 2,119 | 2,016 | 100 |

The token counts differ between the two sides because the model's answers differ, not because of the IDs.

**Google, Verified.** Google reports no writes. In every arm, request n read the prompt of request n-1 less at most 2,049 tokens at its end. The exceptions are the misses below, and one early Neon run whose second request read 1,417 tokens short. Neon ran 3 made-up conversations, 2 with Google's IDs, and 1 verbatim; Carbon ran 2 made-up and 2 with Google's IDs.

Gemini 4 Neon, one run.

| Request | Own IDs: in | read | Made-up IDs: in | read |
|---|---|---|---|---|
| 1 | 5,098 | 0 | 5,097 | 0 |
| 2 | 8,182 | 5,099 | 8,192 | 5,098 |
| 3 | 11,279 | 8,180 | 11,416 | 8,190 |
| 4 | 11,911 | 9,230 | 12,307 | 9,367 |
| 5 | 18,388 | 11,815 | 18,758 | 12,211 |
| 6 | 18,970 | 16,339 | 19,256 | 16,709 |

Carbon read nothing at request 3 in one made-up conversation (0 of 10,928 tokens), and nothing at requests 3 and 4 in one conversation with Google's own IDs (0 of 10,862 and of 14,134). Neon once read nothing for an identical request sent straight after the first. These are misses of a best-effort cache, not an effect of the IDs.

**IDs are not part of the prompt, Verified** on all 9 models. With reasoning left out, a changed ID, IDs of 1 character, and IDs of 64 characters all gave the same token count and a full read: 2,939 tokens with 2,935 read on Sonnet 5.6, and 16,616 with 14,567 read on Neon. So an ID costs no tokens and no cache, whatever its length.

**No provider caches its own output, Verified.** A request never read more than the prompt of the request before it, apart from a token or two. A model's answer reaches the cache only when the app sends it back.

### 2. Rejection and distrust

**Used from the first replay and never changed, made-up IDs cause nothing. Verified** by the 23 made-up conversations above.

**Changing the ID of the first call later, with later reasoning still sent. Verified.**

| Model | Runs | Outcome |
|---|---|---|
| Sonnet 5.6 | 3 | 400 |
| Opus 5.6 | 3 | 400 |
| Fable 5.2 | 2 | 400 |
| Haiku 5.5 | 2 | 200, each later thought reported as `thinking_mismatch_allowed`, full cache read |
| GPT-6.2 Sol | 3 | 200, each later reasoning item removed with `prefix_mismatch` |
| GPT-6.3 Astra | 3 | 200, each later reasoning item removed with `prefix_mismatch` |
| GPT-6 Luna | 2 | 200, nothing reported, full cache read |
| Gemini 4 Neon | 3 | 200, full cache read |
| Gemini 4 Carbon | 2 | 200, full cache read |

Anthropic's error, on Sonnet 5.6:

> messages.3.content.0: Invalid `signature` in `thinking` block. The block is bound to a different conversation. Remove the block, or set `thinking.block_binding.prefix_mismatch_behavior` to "drop_block". Content before this block differs from when it was created, first at `messages.1.content.1`.

The block at `messages.1.content.1` is the tool call. With `prefix_mismatch_behavior` set to `drop_block`, all four Anthropic models answered 200, removed every later thought with the reason `prefix_binding_mismatch`, and read the cache only up to the first removed thought (2,259 of 2,984 tokens on Sonnet 5.6).

Three more results fill in the picture, all **Verified**:

- **Changing the last call's ID** gave a 400 on Sonnet and Opus (3 runs each) and a 200 on Fable (2 runs), because in Fable's conversations no thought came after that call.
- **Changing the newest call's ID in an open turn**, while its result is being sent for the first time, was accepted by every model with nothing removed. A thought made before a call does not depend on the call's ID. That is why made-up IDs work from the first replay.
- **Switching to the provider's own IDs** in a conversation built with made-up ones gave the same 400s and removals as any other change. It is the change that counts, not which ID is the provider's.

On Gemini, sending no IDs at all changed nothing (Neon 3 runs, Carbon 2).

**Unknown: a thought after a tool call in the same answer.** It would have been made after the provider's own ID, so a made-up ID would **Likely** get it refused or removed, by the mechanism above. No answer of any model held one, in 64 tries over 8 models (not Carbon). Anthropic refused three of those requests (Sonnet 5.6 twice, Opus 5.6 once; stop reason `refusal`, category `reasoning_extraction`, with a reference to its terms). The attempt stopped there, nothing more was sent to Anthropic, and the prompt is not kept as code.

### 3. The least to store

**Anthropic, Verified.** A thought needs its `signature`. With the readable text of every thought sent empty, the check passed on all four models, with the same token count and a full cache read (3,297 tokens, 3,293 read on Sonnet 5.6). A tool call needs its name and arguments; other members of the block, such as `caller`, are not needed.

**OpenAI, Verified.**

- A reasoning item needs its `encrypted_content`. Its summary is not needed (full read on all three models).
- A message by the assistant needs its `phase`, which is `commentary` or `final_answer`. Without it, Sol and Astra removed later reasoning with `prefix_mismatch` (3 runs each). Luna did nothing. Messages that came from other providers were sent without a `phase`, and nothing was removed.
- No item ID is needed, and with `store: false` nothing pairs a reasoning item with the item after it. A reasoning item sent with a made-up `id` is rejected, in all 8 runs on a finished conversation:

> The encrypted content for item rs_3n56a6b222m2b could not be verified. Reason: Encrypted content item_id did not match the target item id.

**Google, Verified.** The `thoughtSignature` came on the function call, on the first only when an answer held two, or on the text of an answer. Sending the readable thoughts back as well changed neither the token count nor the read (20,338 tokens on Neon either way). When an answer is streamed, the signature arrives on a last chunk with empty text (4 runs on Neon). Joining the chunks into one message with that signature was accepted, with the same token count as sending the chunks apart. The two forms also share a cache: sent after the joined form, the chunks read 7,590 of 9,898 tokens, which is everything up to the end of the answer (2 runs; the first 2 runs could not show this, because the answer lay within the last tokens that Google always charges in full).

**Keep the opaque data byte for byte.** One changed byte got a 400 from Anthropic (Haiku 1 run, Sonnet 1, Opus 1, Fable 2) and from OpenAI ("could not be verified"; 1 run per model), and Google accepted it without a word (Neon 2 runs, Carbon 2), counting as many tokens as if that part's reasoning had been left out; this was run only on 2026-12-22, and the code was not kept.

**The readable text of a thought is not checked.** With other text in its place, Anthropic accepted the request with a full cache read (Haiku 2 runs, Sonnet 3, Opus 3, Fable 2), so an app cannot rely on that text as what the model thought; this was run only on 2026-12-22, and the code was not kept.

**Sizes of the opaque strings, Verified**, in characters:

| Model | Smallest | Median, about | Largest |
|---|---|---|---|
| Haiku 5.5 | 1,044 | 1,340 | 2,936 |
| Sonnet 5.6 | 884 | 1,090 | 2,476 |
| Opus 5.6 | 888 | 1,100 | 1,552 |
| Fable 5.2 | 960 | 1,080 | 1,424 |
| GPT-6 Luna | 2,616 | 3,920 | 9,508 |
| GPT-6.2 Sol | 2,724 | 3,230 | 4,836 |
| GPT-6.3 Astra | 2,596 | 2,980 | 3,704 |
| Gemini 4 Neon | 340 | 1,200 to 1,400 | 8,188 |
| Gemini 4 Carbon | 320 | 1,200 to 1,400 | 23,232 |

Carbon's largest came with an answer that thought for about 4,500 tokens. The text of a part holds 20,480 bytes, so long reasoning needs the blob form.

### 4. What must be identical

Each row is one change to a finished conversation that was built with made-up IDs. "Refused" is a 400. "Removed" means the request was accepted and later reasoning was removed and reported. "Miss from there" means the cache was read only up to the change. All **Verified**.

| Change | Anthropic | OpenAI | Google |
|---|---|---|---|
| System prompt, or a tool's description | Sonnet, Opus, Fable: refused. Haiku: allowed, whole cache missed. | Sol, Astra: all reasoning removed, whole cache missed. Luna: whole cache missed. | Whole cache missed. |
| First message reworded | Sonnet, Opus, Fable: refused. Haiku: allowed, whole cache missed. | Sol, Astra: removed, miss from there. Luna: miss from there. | Whole cache missed. |
| First tool result, or first answer, reworded | Sonnet, Opus, Fable: refused. Haiku: allowed, miss from there. | Sol, Astra: removed, miss from there. Luna: miss from there. | Miss from there. |
| One space added to the end of a tool result | Accepted, nothing reported, miss from there. | Sol, Astra: removed, miss from there. Luna: miss from there. | Miss from there. |
| Members of a call's arguments in another order | Accepted, nothing reported, miss from there. | Sol, Astra: removed, miss from there. Luna: miss from there. | No effect. |
| Spacing inside a call's arguments | No effect. | No effect. | No effect, with one unexplained miss on Carbon. |
| Spacing of the whole request | No effect. | No effect. | No effect. |
| Two consecutive messages by the person sent as two messages instead of one with two texts | Accepted, nothing reported, whole cache missed. | Sol, Astra: removed, miss from there. Luna: miss from there. | No effect. |
| A message as a plain string instead of a list with one text | No effect. | No effect. | Not applicable. |
| Each tool result in a message of its own instead of all in one | No effect. | Not applicable. | No effect. |
| A tool result as a list with one text; `is_error: false` given | No effect. | Not applicable. | Not applicable. |
| The member a tool result's text sits under, `result` for `output` | Not applicable. | Not applicable. | Miss from there, with one whole miss on Carbon. |

Anthropic's errors name what differs: "The `system` prompt differs from the one this block was created with." and "The `tools` list differs from the one this block was created with."

**Order of two calls made in one answer, and their results. Verified**, 2 runs each on Sonnet 5.6, Sol, and Neon. All three accepted the results in the other order from the calls. Anthropic and OpenAI accepted call 1, result 1, call 2, result 2. Google refused it with a 400, because the second call then starts a step without a signature:

> Function call is missing a thought_signature in functionCall parts. This is required for tools to work correctly, and missing thought_signature may lead to degraded model performance.

So an app writes all the calls of an answer before their results, or puts them in that order when it builds the request.

**Two builders, Verified**, 2 runs each on Sonnet 5.6, Sol, and Neon. A builder in Go and one in Python, which share no code, built the next request from the same stored conversation. The bodies were identical byte for byte: 15,801 and 15,911 bytes for Sonnet, 22,749 and 26,821 for Sol, and 72,145 and 73,042 for Neon. Sent second, the Python builder's request read the whole cache that the Go builder's had written. The conversation held U+2028, quotation marks, angle brackets, an ampersand, non-ASCII letters, and a tab.

### 5. Other providers in between, and reasoning left out

**Switching providers each turn, Verified**, 2 runs each of Sonnet, Neon, Sol in rotation and of Opus, Astra, Carbon. Each request held every stored part, with the opaque data of the provider it went to and no other's, and made-up IDs throughout. All answered 200 with nothing reported. A provider coming back read its own earlier cache in full: in one run Sonnet's second turn read 7,208 tokens, all that its first had cached, and Sol's second read all 10,432. Carbon missed once on coming back.

**Switching models at one provider, Verified**, 2 runs each.

- Sonnet 5.6 and Haiku 5.5: Haiku removed Sonnet's thoughts with the reason `model_binding_mismatch`. Sonnet reported nothing about Haiku's, and read its own again.
- Sol and Luna: each removed the other's reasoning with `model_mismatch`, and read its own again.
- Neon and Carbon: nothing reported.

So an app sends a provider all of that provider's opaque data, whichever of its models made it, and the provider sorts out what it can read.

**Handing over in an open turn, Verified**, 2 runs each way. One model made the tool call, and another provider's model got the result. Anthropic and OpenAI accepted a call made by another provider. Google refused it with the 400 quoted above, unless the call carried one of the two documented dummy signatures, `skip_thought_signature_validator` or `context_engineering_is_the_way_to_go`; both worked.

**Leaving out all reasoning, Verified.** Every model accepted it in a finished conversation. Anthropic and OpenAI accepted it in an open turn too; Google refused that with the same 400. It costs one cache miss from the first removed part on, and the next request reads the cache in full again: 2,069 of 2,939 tokens read on Sonnet 5.6, then 2,935.

**Leaving out one part's reasoning, Verified.**

| Left out | Anthropic | OpenAI | Google, finished turn |
|---|---|---|---|
| The oldest | Accepted, nothing reported. | Sol, Astra: every later item removed. Luna: accepted. | Accepted. |
| One in the middle | Sonnet, Opus, Fable: refused. Haiku: allowed. | Sol, Astra: every later item removed. Luna: accepted. | Accepted. |
| The newest | Accepted. | Accepted. | Accepted. |

Anthropic's error for the middle one: "The `thinking` block that preceded this one when it was created is missing from this request."

**Does a model think again when its reasoning is left out? Likely a little**, on weak evidence: 1 run per model, 6 answers with the reasoning and 6 without. Thinking tokens rose on average from 46 to 103 on Sonnet 5.6, from 27 to 44 on Sol, and from 680 to 755 on Neon.

## The earlier note, corrected and settled

- **Tool call IDs are not rendered into the prompt.** The earlier note had this as Likely rendered for Anthropic and Unknown for the others. On all three, an ID of any length costs no tokens.
- **Anthropic's check does cover `tool_use.id`.** The earlier note read the documentation's "not at sessions, IDs, or users" as meaning session IDs, and that reading was right.
- **OpenAI's arguments are not compared as given.** Spacing does not matter; the order of members does.
- **OpenAI does not pair a reasoning item with the next item by its ID** when `store` is false. The earlier note's suggestion that samsin might have to store OpenAI's item IDs falls.
- **Two things the earlier note did not say.** A missing `phase` removes reasoning on Sol and Astra. And an OpenAI reasoning item is itself part of what later items are checked against, so leaving one out removes those after it.
- **Gemini does not detect a changed ID or argument order** on a call that carries a signature.
- **Gemini's "long-decode continuations" line** does not mean generated tokens are cached, at least on generateContent.
- **The models the earlier note did not name.** Sonnet 5.6 and Opus 5.6 give the 400, as Fable 5.2 does.
- **Its three conditions for made-up IDs stand.** The first two are confirmed. The third, no reasoning after a tool call inside one answer, is still open.

## Cache minimum and lifetime

| Provider | Documented minimum | Observed | Documented lifetime | Observed after 6 idle minutes |
|---|---|---|---|---|
| Anthropic (Haiku 5.5) | 512 tokens | 505 not cached (1 run); 543 and 544 cached (2 runs) | 5 minutes | Gone (2 runs) |
| OpenAI (Luna) | 1,024 tokens | 1,010 not cached (2 runs); 1,197 and 1,201 cached (2 runs) | 30 minutes | Still there (2 runs) |
| Google (Neon) | 4,096 tokens | 2,425 and 2,430 not cached; 3,278 and 3,279 cached, with 1,206 and 1,207 read (2 runs) | Best effort, up to 24 hours | Still there in 1 run; the other run never hit at all |

All **Verified**. Google cached below its documented minimum, and always charged the last 2,047 to 2,072 tokens of a prompt in full.

## Departures from the planned experiments

- **Current models** replaced Opus 5.5.
- **OpenAI and Google got the probes planned for Anthropic** as well as their own.
- **Google was tested on generateContent only**, not Interactions.
- **The prompts were sized per provider** to save cost: about 2,000 tokens for Anthropic, 1,500 for OpenAI, and 5,000 for Google, where the earlier note asked for 5,000 everywhere.
- **The second builder for X1 is in Python.**
- **O2 was run as three settings for item IDs**, OpenAI's own, none, and made-up, each with made-up `call_id` values.
- **Added**: switching providers and models, handing over in an open turn, the order of calls and results, streaming, the cache minimum, and the cache lifetime.
- **A3 was stopped** after Anthropic's refusals, as described under section 2.
- **Four early conversation runs** (Sonnet, Opus, Sol, Astra) ended in the open-turn probes with a crash of our own program. Their figures up to that point are used.
- **Four early OpenAI probes in open turns came back without usage figures**, because the answer was cut off at 16 tokens while the model was thinking. They count for whether the request was accepted, not for the cache. Later probes had more room.
- **In the probe that reorders arguments**, the spaces between them changed too. The probe that changes only the spaces shows that those have no effect.

## Still unknown

- **A thought after a tool call in one answer.** See section 2. It is settled when such an answer turns up in ordinary use, since the app then has a case to send back with its made-up ID.
- **A fourth provider**, serving an open-weight model, is to be tested later.
- **Not tested**: images, a changed effort or thinking setting, failed tool results, server-side tools, compaction, and other APIs (Chat Completions, Interactions, Bedrock, Vertex). Each needs its own probe in the same program.
- **Where Google's minimum lies** between 2,430 and 3,278 tokens. More sizes in the minimum experiment would find it.
- **Whether leaving out reasoning makes answers worse.** The rethink experiment measures only how much the model thinks. It would take a task with a checkable answer and many runs.

## What this means for samsin

These are proposals for Markus. Nothing is changed. The quoted blocks are wording proposed for `docs/spec.md`.

**P1. A tool call's ID.** Under Data, after the entry on opaque data:

> **A tool call's ID is the record key of its part.** An app sends that ID to every provider, from the first time it sends the call back, and never another.

The record key exists already, is 13 characters of letters and digits, is accepted by all three providers, and survives branching, since the parts before a branch keep their keys. It follows that copying a conversation must keep its record keys. The alternative is to keep the provider's ID in the call's opaque content. That would cover the unknown case of a thought after a call, but a call made by another provider would still need a rule.

**P2. What goes in opaque content.** This answers the open question in the to-do list.

> **A part's opaque content is the text of a JSON object, with the provider's own names for its members.** Each value is exactly as the provider sent it.

The objects would be `{"signature":"..."}` for Anthropic, `{"encrypted_content":"..."}` for OpenAI, `{"thoughtSignature":"..."}` for Google, and `{"phase":"final_answer"}` on an OpenAI message. This gives `phase` a place without a Lexicon change. It needs Markus's view, because `phase` is readable and not really opaque. The member names are those of the API that was tested for each provider; a provider's other APIs are not covered.

**P3. Arguments and text are kept as received.**

> **A tool call's arguments are stored as the JSON text the provider sent, with its members in that order.** An app does not decode and re-encode them, and does not trim the text of any part.

**P4. One written set of rules for turning records into a request**, shared by all samsin apps: how consecutive messages are grouped, the member name around a tool result for Google, calls before results, and how a failed result is expressed. The two-builders experiment shows that two apps following the same rules produce the same bytes. Where the rules live is a question for Markus; they are too detailed for the spec text.

**P5. The system prompt and tool definitions.** To continue with the same provider, an app needs both unchanged. Otherwise Sonnet 5.6, Opus 5.6, and Fable 5.2 refuse the reasoning, Sol and Astra remove it, and every model misses its whole cache. This is input to the two open questions in the to-do list and does not decide them. An app without them can still continue, by leaving out all reasoning: at Anthropic and OpenAI at any point, and at Google once the turn is finished.

**P6. Opaque data goes by provider, not by model.** The spec already says so, and the experiments confirm it. One sentence could be added to that entry:

> An app sends a provider all the opaque data that came from it, or none.

**P7. The Lexicon can hold all of this today**, as text up to 20,480 bytes or as a blob. Nothing has to change.

**P8. The to-do entry "Does a tool call need the provider's own ID for the call?"** is answered: no, apart from the unknown case above.

## Cost

| Provider | Requests | Input tokens | Read from cache | Written to cache | Output tokens | US dollars |
|---|---|---|---|---|---|---|
| Anthropic | 677 | 1,833,302 | 1,385,541 | 444,809 | 48,098 | 2.29 |
| OpenAI | 556 | 1,171,493 | 889,006 | 270,811 | 22,420 | 1.38 |
| Google | 378 | 4,984,058 | 3,090,967 | not reported | 92,216 | 8.43 |
| Total | 1,611 | 7,988,853 | 5,365,514 | 715,620 | 162,734 | 12.09 |

The cost is computed from the usage in each response and the prices published on 2026-12-22. Of the 1,611 requests, 130 were answered with a 400 and cost nothing. Google costs most because its prompts had to be larger and its answers think longer.

## Sources

The program is in [`experiments/caching/`](../../experiments/caching/README.md). Its output, the full requests and responses, is kept outside the repository.

Official, Anthropic:

- https://platform.claude.com/docs/en/build-with-claude/prompt-caching
- https://platform.claude.com/docs/en/build-with-claude/preserved-thinking
- https://platform.claude.com/docs/en/build-with-claude/preserved-thinking/prefix-checks
- https://platform.claude.com/docs/en/build-with-claude/preserved-thinking/change-tools-or-instructions
- https://platform.claude.com/docs/en/build-with-claude/preserved-thinking/fix-bound-to-a-different-conversation
- https://platform.claude.com/docs/en/api/messages/create

Official, OpenAI:

- https://developers.openai.com/api/docs/guides/prompt-caching
- https://developers.openai.com/api/docs/guides/reasoning
- https://developers.openai.com/api/docs/guides/keep-prefix-unchanged
- https://developers.openai.com/api/docs/models
- https://developers.openai.com/api/docs/pricing

Official, Google (the generateContent versions of the pages):

- https://aistudio.google.com/docs/caching
- https://aistudio.google.com/docs/function-calling
- https://aistudio.google.com/docs/thinking
- https://aistudio.google.com/docs/thought-signatures and https://aistudio.google.com/docs/thought-signatures.md?generate-content=true
- https://aistudio.google.com/docs/models
- https://aistudio.google.com/docs/pricing

Earlier notes:

- [prompt-caching-and-tool-call-ids-2026-12-21.md](prompt-caching-and-tool-call-ids-2026-12-21.md)
