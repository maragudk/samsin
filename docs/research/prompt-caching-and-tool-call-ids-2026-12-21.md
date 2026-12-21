# Prompt caching and made-up tool call IDs

On 2026-12-21 samsin decided not to store a provider's own tool call ID (Anthropic `toolu_...`, OpenAI `call_id` and item `id`, Gemini function call `id`). The app would instead make up an ID for each call, derived deterministically from the record, and use it on both the call and its result. Markus asked whether this costs prompt cache hits, because caching drives cost. maragubot had a research sub-agent check the providers' documentation. What follows is its report. Nothing was run against a real API.

## How these claims were checked

Each claim carries one of three markers:

- **Verified**: stated in current official docs; the URL is given.
- **Likely**: inferred from docs or from strong secondary sources; the reasoning is given.
- **Unknown**: the docs do not settle it; an experiment that would is given.

The Anthropic docs were read through the Claude platform docs tool. The OpenAI and Google pages were fetched on 2026-12-21. Forum posts are labelled as such.

## Summary

**Does leaving out the provider's ID and using a deterministic made-up ID cost cache hits?** By the documented mechanism, no, for all three providers, provided the ID is the same on every rebuild.

- All three caches are keyed on the request prefix as the client sends it, not on anything the provider remembers about its own output. Anthropic hashes the request content up to a breakpoint. OpenAI and Gemini match the rendered prefix token by token.
- Under that design the model's output in turn N reaches a cache only when the client sends it back in request N+1, so it is new input on that request whatever ID it carries. Turn N+2 sends the same ID Y again and hits.
- Anthropic: **Likely** no loss at all (the docs say writes happen only at request breakpoints). OpenAI: **Likely** the same. Gemini: **Unknown**, because one line about "long-decode continuations" may mean generated tokens are cached.

**What matters more than the cache.** Two newer mechanisms check content before a reasoning block. Changing earlier content invalidates the reasoning, not just the cache:

- **Anthropic preserved thinking.** This applies to Fable/Mythos 5.1+, Opus 5.5, Sonnet 5.5, and Haiku 5.5. Each thinking signature fingerprints `system`, `tools`, and every earlier message. A mismatch gives a 400 error ("bound to a different conversation") or silently passes stale reasoning, depending on the model. Fable 5.2 always gives the 400.
- **OpenAI on GPT-6.2 and later.** A reasoning item whose preceding history changed is dropped with reason `prefix_mismatch`.

Made-up IDs are safe under both checks if, and only if, these three things hold:

1. The made-up ID is used from the very first replay, so no reasoning is ever produced after the provider's original ID.
2. Every app, on every machine, derives exactly the same ID string from the same record. The derivation has to be part of the spec, not an app choice. If app A says `abc` and app B says `abd`, every thinking block produced after that call fails the check when the conversation moves between apps. On Fable 5.2 that is a hard 400.
3. No reasoning block inside the same model turn comes after the tool call. This is open: see the case below.

**One case may break.** If one model response holds reasoning, then a tool call, then more reasoning, the second reasoning block was produced after the original ID. Changing that ID then invalidates it. This can happen with Anthropic server tools (`srvtoolu_` IDs, which the client cannot make up anyway) and possibly with interleaved thinking or OpenAI multi-item outputs. Whether it happens with ordinary client function calls is **Unknown**.

**OpenAI's item `id` is a separate question from `call_id`.** Forum reports say a replayed reasoning item is paired with the item that follows it by that item's `id` (`fc_...`, `msg_...`). Some reports say `store: false` relaxes this. If the pairing holds, samsin must store OpenAI's item IDs as opaque provider data next to the reasoning item, even if `call_id` is made up. **Unknown**; needs an experiment.

**Per provider:**

| | Cache cost of made-up IDs | Breaks anything? | Confidence |
|---|---|---|---|
| Anthropic | none beyond what any replay costs | No, if the ID is the same from the first replay on and across apps. Server tool IDs must be kept. Thinking interleaved in one turn is open. | Likely (mechanism Verified) |
| OpenAI Responses | none beyond what any replay costs | `call_id` accepted (1–64 chars, Verified). Reasoning-to-item pairing by item `id` is open. | Likely / Unknown |
| OpenAI Chat Completions | none | No reasoning round-trips, so nothing to break | Likely |
| Gemini generateContent / Interactions | probably none; one line in the docs is open | IDs are optional and client-matched; signatures don't sit on function calls in Interactions | Likely / Unknown |

## 1. What the cache is keyed on

### Anthropic

- **Verified.** "Marking a block with `cache_control` writes exactly one cache entry: a hash of the prefix ending at that block … Because the hash is cumulative … changing any block at or before the breakpoint produces a different hash." Reads look back up to 20 block positions for entries that earlier requests wrote. A run of consecutive `tool_use` blocks counts as one position, and so does a run of `tool_result` blocks. [prompt-caching]
- **Verified.** "Cache hits require 100 percent identical prompt segments, including all text and images up to and including the block marked with cache control." Caches are isolated by organization, and on the Claude API by workspace. [prompt-caching]
- **Likely: nothing provider-remembered.** The docs describe only hashes of request prefixes. The response is never written to the cache as output. So in request N+1 the replayed assistant turn and the tool result are new input whatever ID they carry. Request N+2 repeats ID Y, so its prefix hash matches what N+1 wrote. Changing X to Y therefore costs nothing beyond what any replay costs.

### OpenAI (Responses and Chat Completions)

- **Verified.** "Reuse requires the entire rendered prefix up to a breakpoint to match." Caches live on individual machines. Routing uses a hash of the first tokens (including tool definitions), plus `prompt_cache_key` before GPT-5.6. Caches are not shared across organizations or processing regions. [prompt-caching]
- **Verified.** On GPT-5.6 and later, implicit breakpoints sit at the end of the latest eligible message: user messages, the last tool response in a consecutive group, or the last developer message of the initial developer block. Lookup checks up to 20 earlier eligible message ends. [prompt-caching]
- **Likely.** As with Anthropic, the key is the rendered request prefix, so a consistently made-up `call_id` gets hits from request N+2 on. The docs don't say whether output tokens of a stateless request are cached for the next request. Nothing suggests it, but it is not ruled out.

### Gemini

- **Verified.** Implicit caching applies to a shared prefix: "The first token that differs between two requests breaks the cache for everything after it." [caching]
- **Unknown.** The caching page says "On long-decode continuations, repeated hop prefixes also get the cached discount." That may mean tokens the model generated are cached for a continuation. If so, a replay that changes the ID could lose a hit at that ID in request N+1. The experiment in step G1 settles it.

## 2. What must be byte-identical

| Element | Anthropic | OpenAI | Gemini |
|---|---|---|---|
| Tool call IDs | Same string every rebuild. **Likely** rendered into the prompt; the docs don't say. | Same. **Unknown** whether `call_id` or item `id` is rendered. | Same. **Unknown** whether rendered. |
| Argument JSON | Key order matters to the cache: "Verify that the keys in your `tool_use` content blocks have stable ordering as some languages (for example, Swift, Go) randomize key order during JSON conversion, breaking caches" (**Verified**). The prefix check compares parsed JSON, so key order and formatting don't matter to it (**Verified**, prefix-checks). | `arguments` is a JSON string (**Verified**). **Likely** rendered as given, so keep the exact string. | **Verified** advice: "Sort JSON keys consistently." |
| Block order | Cumulative hash, so order matters (**Verified**). Serializers that reorder, merge, or split blocks break the prefix check (**Verified**, change-tools). | "Keep those items in their original order" (**Verified**, reasoning). | Parallel calls: FC1+sig, FC2, then FR1, FR2; interleaving gives a 400 (**Verified**, thought-signatures generateContent). |
| Reasoning | Thinking blocks are cached as part of the prefix when sent back. Dropping one changes the prefix from there on (**Verified**). Empty-text thinking blocks must be kept (**Verified**). | Reasoning items with `encrypted_content` come back by default when `store: false` (**Verified**). Changing them changes the prefix (**Likely**). | Interactions stateless: keep `signature` on thought, tool search, and function call steps; "Removing them breaks prefix matching" (**Verified**, caching). |
| Tools | Any change to definitions invalidates everything (**Verified**). | Names, descriptions, schemas, and order all count (**Verified**). | Tools are serialized before `system_instruction`; a change invalidates the rest (**Verified**). |
| System prompt | Change invalidates `system` and `messages` (**Verified**). | Top-level `instructions` are never cached; use a leading `developer` message (**Verified**). | Keep `system_instruction` identical (**Verified**). |
| Images | "Adding/removing images anywhere in the prompt" invalidates message blocks (**Verified**). Re-encoding an image already sent fails the prefix check (**Verified**, change-tools). | Part of the prefix; `image.context_compression` must match (**Verified**). | Keep file order identical (**Verified**). |
| Request settings | `tool_choice`, thinking configuration, effort, and speed invalidate parts of the cache (**Verified**). | `model`, `parallel_tool_calls`, `text.format`, `reasoning.effort`, and `text.verbosity` change the prefix (**Verified**). | `thinking_level` and `generation_config` (**Verified**). |

Only Anthropic's prefix check is documented to normalise anything ("The API compares parsed JSON, not its text"). Nothing says the caches normalise. For samsin this means the request builder must be byte-deterministic given the records. Records should keep tool arguments as the exact JSON text, or as an order-preserving structure, not as a Go map re-encoded on every rebuild.

## 3. Do providers accept client-made IDs, and are IDs tied to reasoning?

### Anthropic

- **Verified: format.** A `tool_use.id` in a request must match `^[a-zA-Z0-9_-]+$`, and so must `tool_result.tool_use_id`. Server tool IDs must match `^srvtoolu_[a-zA-Z0-9_]+$`. [Messages API reference, create]
- **Verified: client-made IDs are a documented pattern.** The preserved-thinking guide tells apps to write a tool call themselves, with an ID such as `"toolu_app_agents_md_1"`. It also says a turn from another provider's model "goes at the end, as `text` and `tool_use` content" and that Claude's earlier thinking stays valid. [change-tools-or-instructions; preserved-thinking]
- **Verified: what the signature binds.** "The models with preserved thinking record a fingerprint of each thinking block's prefix in its `signature`." The prefix is `system`, `tools`, and every earlier message. "So does changing text before a thinking block in its own message." The check "looks only at content, not at sessions, IDs, or users". Here "IDs" sits next to sessions and users. **Likely** it means request or session IDs, not `tool_use.id`, which is message content. [prefix-checks]
- **Likely: consequence.** A turn that returns `[thinking1, tool_use X]` has thinking1 first in its message, so X is not in thinking1's prefix. Replaying it as Y keeps thinking1 valid. thinking2 is then produced after Y and stays valid as long as Y never changes. A later change of the ID, including a different app deriving a different one, invalidates every thinking block after the call. The outcome is a 400 on Fable 5.2, Mythos 5.2, and Mythos 5.1, and "possible 400" or silent stale reasoning on Opus 5.5, Sonnet 5.5, Haiku 5.5, and Fable 5.1. [prefix-checks]
- **Unknown.** Can a response with client tools hold `[thinking, tool_use, thinking, tool_use]`? If it can, the second thinking block is bound to the original ID. Server tools do produce `server_tool_use` with a result block inside the same assistant turn, which thinking can follow. Those IDs must be kept as provider data in any case. Experiment A3.

### OpenAI Responses (stateless)

- **Verified: format.** In input, `function_call` needs `call_id`, `name`, and `arguments`; `id` is optional. `function_call_output.call_id` "Must be 1–64 characters". The docs set no prefix or character-set rule. [Responses create reference]
- **Verified.** With `store: false`, reasoning items carry `encrypted_content` by default. The `include: ["reasoning.encrypted_content"]` value is legacy but still accepted. Reasoning items returned with function calls must be passed back with the tool outputs, in their original order, with each message's `phase` kept. [reasoning]
- **Verified.** On GPT-6.2 and later, reasoning items are removed with reason `prefix_mismatch` when "the history before the reasoning item" changed, such as a rewritten tool result. Appending after the item does not trigger it. Other reasons are `end_user_mismatch` (`safety_identifier` differs), `model_mismatch`, `organization_mismatch`, and `turn_boundary`. Removals show in the response's `input_transformations`. [reasoning; keep-prefix-unchanged]
- **Likely.** The same argument as for Anthropic applies. A reasoning item precedes the function call it led to, so a made-up `call_id` from the first replay on does not invalidate it. A `call_id` that changes later invalidates reasoning that came after it.
- **Unknown, with secondary evidence: pairing by item `id`.** The error "Item 'rs_…' of type 'reasoning' was provided without its required following item" is widely reported. In the OpenAI developer forum thread (2025, no staff reply), posters found the reasoning item is paired with the following item by that item's `id` (`fc_…` or `msg_…`). One wrote that you must "populate the complete item, including its ID". Two posters (Oct and Dec 2025) reported that `store=false` made it work without IDs, but could not confirm the model saw the reasoning. This bears on whether samsin must store OpenAI's `fc_` and `msg_` item IDs as opaque data alongside the reasoning. Experiment O2.

### OpenAI Chat Completions

- **Likely (from memory and the 2026-12-20 note).** Reasoning does not round-trip in Chat Completions, so there is nothing for an ID to be bound to. `tool_calls[].id` and `tool_call_id` are free strings matched by equality. GPT-6 Astra and GPT-6.1 Sol cannot do function calling in Chat Completions [2026-12-20 note], so Chat Completions matters only for older models.

### Gemini

- **Verified.** In generateContent, `FunctionCall.id` is "Optional. Unique identifier of the function call." and `FunctionResponse.id` is "Optional. The identifier of the function call this response is for." [API reference] **From memory:** the rest of the description says the client populates the response ID to match the call's ID.
- **Verified: generateContent signatures.** A signature sits on a part, such as the first `functionCall` of a step. Only the current turn is validated: the first `functionCall` of each step in it must carry its signature, or the request gets a 400 (Gemini 3 and 4). Earlier turns are not validated. For injected or transferred calls, the dummy values `"context_engineering_is_the_way_to_go"` or `"skip_thought_signature_validator"` skip validation. [thought-signatures, generateContent]
- **Verified: Interactions.** Results match calls through `function_result.call_id` = `function_call.id`. In stateless mode, model steps go back "exactly as received". [function-calling] The thinking guide says signatures "never appear on user inputs, model outputs, or standard function calls". The caching page, by contrast, lists `signature` on `function_call` steps. The two pages disagree. [thinking; caching]
- **Unknown.** The docs don't say whether a signature fingerprints content before it the way Anthropic's does, or whether a changed function call ID affects it. If a signature sits on the `functionCall` part itself (generateContent), changing that part's `id` might be detected. Experiment G2.

## 4. Seeing a cache hit in the response

- **Anthropic (Verified).** `usage.cache_read_input_tokens`, `usage.cache_creation_input_tokens` (split by TTL in `usage.cache_creation`), and `usage.input_tokens`, which counts only tokens after the last breakpoint. When streaming, these arrive in `message_start`. With the beta header `thinking-binding-controls-2026-08-01`, the response also has `input_transformations`, which lists thinking blocks dropped or let through with a reason such as `prefix_binding_mismatch`. [prompt-caching; fix-bound-to-a-different-conversation]
- **OpenAI Responses (Verified).** `usage.input_tokens_details.cached_tokens` for reads, and `cache_write_tokens` with `cache_write_tokens_details.ttl_30m_tokens` and `ttl_12h_tokens`. Reasoning removals appear in `input_transformations`. "Prompt Cache Diagnostics" via `prompt_cache_options.comparison_response_id` reports the first difference on a best-effort basis. **Unknown** whether that works with `store: false`. [prompt-caching; keep-prefix-unchanged]
- **OpenAI Chat Completions (from memory).** `usage.prompt_tokens_details.cached_tokens`.
- **Gemini (Verified).** generateContent: `usageMetadata.cachedContentTokenCount`. Interactions: `usage.total_cached_tokens`, against `usage.total_input_tokens`. [caching]

## 5. Lifetime, minimum size, opt-in

- **Anthropic (Verified).** Opt-in: a top-level `cache_control` for automatic caching, or block breakpoints (at most 4). TTL is 5 minutes by default, refreshed on use, or 1 hour at 2× the write price. It is measured from the start of the request. Minimum 512 tokens on Fable 5.x, Mythos 5.x, Opus 5/5.5, Sonnet 5.5, and Haiku 5.5. Below the minimum, nothing is cached and no error is returned. Writes cost 1.25× and reads 0.1×. [prompt-caching]
- **OpenAI (Verified).** Automatic. GPT-5.6 and later: minimum 1,024 visible tokens; TTL `30m` by default, or `12h` (Responses only); explicit `prompt_cache_breakpoint` is optional. Earlier models: `prompt_cache_retention` of `in_memory` (about 5–10 minutes) or `24h`; minimum and step depend on the model (GPT-5.5 uses 2,048-token steps; older models report `cached_tokens` in multiples of 128). Hits depend on routing. Before 5.6, use a stable `prompt_cache_key` and keep under about 15 requests per minute per key. [prompt-caching]
- **Gemini (Verified).** Implicit and automatic on 2.5 and later. Minimum 4,096 tokens on Gemini 4 and 3.6/3.8 Flash, 2,048 on 2.5. Retention is best effort, up to 24 hours. Gemini 4 always recomputes at least the last 2,050 tokens at full price, so a test must use a prefix well above that. Explicit `cachedContents` exists only for generateContent on Gemini 3 and 2.5. [caching]

## 6. Other rules a rebuild-from-records design must respect

- **Determinism across apps (Likely, from the Anthropic and OpenAI prefix checks).** The ID derivation, and the rendering of every field that reaches the request, must be specified so that two apps produce the same request from the same records. Cache sharing across apps is rare, because caches are per organization or workspace and apps usually use different keys. The thinking prefix check, though, compares content and ignores the account for most models, so a mismatch shows up there first.
- **Opaque reasoning data from another provider or model (Verified for Anthropic).** Keep sending a conversation's whole history when switching models. A thinking block the receiving model can't read is dropped without error and without charge, and is read again when the conversation switches back. Some models' blocks (Fable 5.2, Mythos 5.2, Sonnet 5.5, Haiku 5.5) work only in the organization that produced them. A turn from another provider goes in as plain `text` and `tool_use`. Apps that switch models in one conversation still get a cache miss: the model is part of OpenAI's prefix (Verified), and Anthropic caches are per model (**Likely**, from memory). [preserved-thinking]
- **OpenAI reasoning across models (Verified).** Reasoning carries over only within a model family. Across families "the API omits incompatible reasoning". A change of `safety_identifier` drops reasoning on GPT-6.2 and later, so an app must send the same value, or none, on every turn of a conversation. [reasoning]
- **Gemini model switch (Verified).** "Still resend the previous model's thought blocks … the backend manages compatibility." [thinking]
- **System prompt and tools are part of the prefix (Verified, all three).** samsin must store, or deterministically derive, the exact `system` and `tools` each conversation started with. On Anthropic, changes must be appended as `role: "system"` messages or `tool_addition` blocks. On OpenAI they go in as `developer` messages, `additional_tools` items, or `configuration_update` items. Rebuilding `tools` from an app's current tool list breaks both the cache and preserved thinking. [change-tools-or-instructions; keep-prefix-unchanged]
- **Deleting content (Verified, Anthropic).** When a secret is removed from history, every thinking block after its first appearance must be removed too. [change-tools-or-instructions]

## What only an experiment can settle

All of these need real API keys, so they are for Markus to run or to approve. Each prefix should be at least 5,000 tokens (above every minimum and Gemini 4's 2,050-token trailing window). Run each step within the TTL.

**A1. Anthropic cache with made-up IDs.** Use Opus 5.5 and a top-level `cache_control`.

1. Send request 1 with a long system prompt and one tool. Get a `tool_use` with ID X.
2. Send request 2, replaying the turn with ID `samsin_<rkey>` and its result.
3. Send request 3 with the same history plus one more user turn.
4. Repeat steps 1–3 with the original X as a control.
5. Expect: request 2 has `cache_read_input_tokens` equal to the request-1 prefix in both runs, and request 3 reads everything up to request 2's end in both runs.

**A2. Anthropic preserved thinking with made-up IDs.**

1. Run A1 with the header `thinking-binding-controls-2026-08-01` and `prefix_mismatch_behavior: "error"`.
2. Use a prompt that forces thinking and two tool rounds.
3. Expect no 400 and an empty `input_transformations`.
4. Then, on turn 4, change the ID for round 1 to a different made-up value. Expect a 400 "bound to a different conversation" naming the thinking after round 1. That confirms `tool_use.id` is part of the fingerprint.

**A3. Anthropic interleaving.** Ask for several tool calls with adaptive thinking. Check whether any response holds a thinking block after a `tool_use` in the same `content` array. If one does, repeat A2's swap on that turn.

**A4. Anthropic key order.**

1. Replay a `tool_use` whose `input` keys are in a different order from the original.
2. Check `cache_read_input_tokens` on the next two requests: the change should cost one miss, then hits.
3. Check that `input_transformations` stays empty, as the prefix check compares parsed JSON.

**O1. OpenAI cache with made-up `call_id`.** Use the Responses API with `store: false`, a GPT-6.x model, and the default `include`.

1. Make three requests as in A1, with made-up `call_id` values that are at most 64 characters and contain `_` and `-`.
2. Compare `input_tokens_details.cached_tokens` against a control run that uses the original IDs.

**O2. OpenAI reasoning pairing.** Using O1's conversation, replay the reasoning item (with `id` and `encrypted_content`) followed by the `function_call`, in four variants:

- (a) original `id` and original `call_id`
- (b) original `id` and made-up `call_id`
- (c) no `id` and made-up `call_id`
- (d) made-up `id` and made-up `call_id`

For each variant, record any 400 error ("without its required following item"), the `input_transformations` entries, and `cached_tokens`. This decides whether samsin must store OpenAI's item IDs.

**O3. OpenAI prefix check.**

1. On a GPT-6.2+ model, after two tool rounds with made-up IDs, change the round-1 `call_id`.
2. Expect a `prefix_mismatch` entry for later reasoning items in `input_transformations`.

**G1. Gemini cache with made-up IDs.** Use Interactions with `store: false`, and generateContent separately.

1. Make three requests as in A1, with a made-up `id` and a matching `call_id` (or `functionResponse.id`).
2. Compare `usage.total_cached_tokens` (or `cachedContentTokenCount`) against a control run that uses the original IDs. Look closely at request 2: a larger cache read in the control run would mean generated tokens are cached ("long-decode continuations").

**G2. Gemini signature binding.** On Gemini 3 or 4 generateContent, replay a current-turn `functionCall` with its original `thoughtSignature` but a changed `id`. Record whether the request succeeds. Repeat with changed `args` key order.

**X1. Two-app determinism.**

1. Build the request for the same stored conversation with two independent implementations (for example a Go app and a script).
2. Diff the request bodies byte for byte.
3. Send both and confirm the second gets a full cache read.

## Sources

Official, Anthropic (read with the Claude platform docs tool on 2026-12-21):

- https://platform.claude.com/docs/en/build-with-claude/prompt-caching
- https://platform.claude.com/docs/en/build-with-claude/preserved-thinking
- https://platform.claude.com/docs/en/build-with-claude/preserved-thinking/prefix-checks
- https://platform.claude.com/docs/en/build-with-claude/preserved-thinking/change-tools-or-instructions
- https://platform.claude.com/docs/en/build-with-claude/preserved-thinking/fix-bound-to-a-different-conversation
- https://platform.claude.com/docs/en/api/messages/create (ID patterns)

Official, OpenAI (fetched 2026-12-21):

- https://developers.openai.com/api/docs/guides/prompt-caching
- https://developers.openai.com/api/docs/guides/reasoning
- https://developers.openai.com/api/docs/guides/keep-prefix-unchanged
- https://developers.openai.com/api/docs/guides/function-calling
- https://developers.openai.com/api/reference/resources/responses/methods/create (only the first 100,000 characters were read)

Official, Google (fetched 2026-12-21):

- https://aistudio.google.com/docs/caching
- https://aistudio.google.com/docs/function-calling
- https://aistudio.google.com/docs/thinking
- https://aistudio.google.com/docs/thought-signatures and https://aistudio.google.com/docs/thought-signatures.md?generate-content=true
- https://aistudio.google.com/api-reference/caching (FunctionCall and FunctionResponse descriptions, truncated)

Secondary:

- OpenAI Developer Community, "How to solve BadRequestError 400 Item 'rs_…' of type 'reasoning' was provided without its required following item", 2025: https://community.openai.com/t/how-to-solve-badrequesterror-400-item-rs-of-type-reasoning-was-provided-without-its-required-following-item-error-in-responses-api/1151686 (user posts, no staff answer)
- `docs/research/provider-conversation-formats-2026-12-20.md`, for Chat Completions limits on GPT-6 models
