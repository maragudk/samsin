# Claude Haiku 5.5

**Where it was tried.** Anthropic's own Messages API, version `2026-10-21`, with the beta header `thinking-binding-controls-2026-08-01`. Nothing here is known of the same model at Bedrock or Vertex.

- The caching experiments, 2026-12-22: 2 conversations, each probed.
- The experiments on built-in tools, 2026-12-22: 398 requests.
- The prototype's tests with real models, 2026-12-23 and 2026-12-24. It is in every one of them, as `anthropic:claude-haiku-5-5`.

All ran with adaptive thinking, shown as summaries, at effort medium.

The rules for every model are in the [README](README.md). The other Claude files point here for what the four models share.

## In short

- **Store** each thought's `signature` as its opaque data, and the tool call's arguments as the JSON text received.
- **Send back** every thought with its signature, or no thought at all. Keep everything before a thought as it was.
- **Watch for** what Haiku lets pass. Where Sonnet 5.6, Opus 5.6, and Fable 5.2 refuse a request, Haiku accepts it and says what did not match in one field of the response.

## Reasoning

- **A thought is a `thinking` block, with readable text and a `signature`.** The text is a summary. The signature is the opaque data, 1,044 to 2,936 characters here, about 1,340 in the middle. **Measured**, 2026-12-22 ([least to store][c3]).
- **The signature is all that must be kept.** With the readable text of every thought sent empty, the request passed with the same token count and a full cache read. **Measured** on all four Claude models, 2026-12-22 ([least to store][c3]).
- **The readable text is not checked.** With other text in its place, the request was accepted with a full cache read, 2 of 2. So an app cannot rely on that text as what the model thought. **Measured**, 2026-12-22.
- **One changed byte in a signature is refused** with a 400, 1 of 1. **Measured**, 2026-12-22.
- **All thoughts may be left out**, in a finished turn and in an open one. It costs one cache miss from the first thought left out, and the next request reads in full again. **Measured**, 2026-12-22 ([reasoning left out][c5]).
- **One thought may be left out too**: the oldest, one in the middle, or the newest. The three larger models refuse the middle one. **Measured**, 2026-12-22 ([reasoning left out][c5]).
- **Another Claude model's thoughts are removed, not refused.** Sent Sonnet 5.6's thoughts, Haiku removed them with the reason `model_binding_mismatch`, 2 of 2 runs. So an app sends Anthropic all of Anthropic's opaque data, whichever model made it. **Measured**, 2026-12-22 ([other providers in between][c5]).
- **A redacted thought** is a `redacted_thinking` block with no readable text. The prototype keeps the whole block as the opaque data, and sends it back as it is. **Read**; the notes count no such block in a run.

In the prototype, if any stored thought has opaque data in a form that cannot go back into its block, no thought is sent at all.

## What must stay the same

A thought is bound to what came before it. Haiku allows a difference and reports each later thought as `thinking_mismatch_allowed` in `input_transformations`, a field that is in the response only with the beta header. **Measured**, 2026-12-22, 2 conversations ([what must be identical][c4], [rejection and distrust][c2]).

| Change before a thought that is still sent | Haiku 5.5 |
|---|---|
| The ID of an earlier call | Allowed and reported, full cache read |
| The system prompt, or a tool's description | Allowed, whole cache missed |
| The first message reworded | Allowed, whole cache missed |
| The first tool result, or the first answer, reworded | Allowed, miss from there |
| One space added to the end of a tool result | Accepted, nothing reported, miss from there |
| The members of a call's arguments in another order | Accepted, nothing reported, miss from there |
| Two consecutive messages by the person sent as two, not as one with two texts | Accepted, nothing reported, whole cache missed |

These had no effect: spacing inside a call's arguments, the spacing of the whole request, a message as a plain string, each tool result in a message of its own, a tool result as a list with one text, and `is_error: false`.

With `thinking.block_binding.prefix_mismatch_behavior` set to `drop_block`, all four Claude models answered 200 and removed every thought made after the change, with the reason `prefix_binding_mismatch`. The cache was then read only up to the first removed thought. **Measured**, 2026-12-22.

## Tool calls

- **A call is a `tool_use` block**, and its ID is the record key. Its `input` is a JSON object, which the prototype stores as the text received and sends back as that text.
- **Each call says who made it**, `"caller": {"type": "direct"}`. The prototype knows that one value and fails on any other. **Measured**, 2026-12-23 ([diary, Step 21][d21]).
- **Results are matched by ID.** With the results of two calls to one tool stored in the other order, Haiku named the right one in 10 of 10 answers. **Measured**, 2026-12-24 ([order of results][order]).
- **A result follows its call directly.** No message may stand between the two, and a call without a result is refused with a 400. **Read** in Anthropic's documentation ([what may stand between][slow]); the prototype's tests saw the refusal of a missing result, 2026-12-23.
- **A text beside a call** is a text block in the same message, and Haiku sees it again. **Measured** in the prototype's tests, 2026-12-24.
- **A failed result** carries `is_error: true`.
- **A text that is empty or only space is refused** by the API. The prototype leaves it out.
- **A tool that Anthropic runs itself**, such as web search, cannot have the record key as its call's ID: 400 in 8 of 8 probes, "String should match pattern '^srvtoolu_[a-zA-Z0-9_]+$'". Left out of a later request, such a call got a 400 in 4 of 4 with search. The prototype has no such tools. **Measured**, 2026-12-22 ([built-in tools][tools]).

## Images

- **In**: JPEG, PNG, GIF, and WebP, as base64 in an `image` block. The prototype asks Anthropic's list of models whether the model takes images. Haiku saw an image from the person, also when another model had been asked about it first, and one that Google's image model had made. **Measured** in the prototype's tests, 2026-12-23 and 2026-12-24.
- **A file from the assistant** cannot stand in a message by the assistant. It goes in a message by the person, after the text "This file is from you, the assistant:".
- **Out**: none. **Read**.

## The cache

- **It is read and written only when asked.** The prototype puts `"cache_control": {"type": "ephemeral"}` at the top of each request.
- **The response gives three counts**: `cache_read_input_tokens`, `cache_creation_input_tokens`, and `input_tokens`, which leaves the other two out.
- **Each request read all that the one before it had read and written.** **Measured**, 2026-12-22, with made-up IDs as with Anthropic's own ([IDs and the cache][c1]).
- **The model's answer is not cached** until the app sends it back.
- **The least that is cached** is 512 tokens by the documentation. 505 were not cached, 1 run, and 543 and 544 were, 2 runs. **Measured**, 2026-12-22 ([minimum and lifetime][cmin]).
- **It lasts 5 minutes** by the documentation, and was gone after 6 idle minutes, 2 of 2. **Measured**, 2026-12-22.
- **Coming back after another provider's turns**, Haiku read more than a third of its earlier prompt in every pair of the prototype's tests, and nearly all of it by the builder's account. **Measured**, 2026-12-23 ([diary, Step 21][d21]).

## What the prototype sends

`thinking` of type `adaptive` with `display: "summarized"`, `output_config.effort` of `medium`, and `max_tokens` of 16,000. It takes from Anthropic's list of models whether the model has an effort and which kind of thinking.

## What fails without an error

- **A difference in earlier history.** The request is answered, and only `input_transformations` says that thoughts no longer match. Without the beta header nothing says it.
- **Another Claude model's thoughts** are removed, and the same field is the only place that says so.
- **A reordered argument or a trailing space** is reported nowhere. Only the cache figures show it.

## Not tried

At Anthropic's API: images and the cache, another effort or thinking setting, failed tool results and the cache, compaction, streaming, and a thought in plain text sent as text. A thought after a tool call in the same answer never came, in 64 tries over 8 models, so what a made-up ID does to it is **Unknown** ([rejection and distrust][c2]).

[c1]: ../research/prompt-caching-experiments-2026-12-22.md#1-made-up-ids-and-the-cache
[c2]: ../research/prompt-caching-experiments-2026-12-22.md#2-rejection-and-distrust
[c3]: ../research/prompt-caching-experiments-2026-12-22.md#3-the-least-to-store
[c4]: ../research/prompt-caching-experiments-2026-12-22.md#4-what-must-be-identical
[c5]: ../research/prompt-caching-experiments-2026-12-22.md#5-other-providers-in-between-and-reasoning-left-out
[cmin]: ../research/prompt-caching-experiments-2026-12-22.md#cache-minimum-and-lifetime
[order]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-15-on-our-own-vllm
[slow]: ../research/slow-tools-and-multiple-results-2026-12-24.md#1-what-may-stand-between-a-call-and-its-result
[tools]: ../research/provider-tools-design-experiments-2026-12-22.md#facts-settled-by-trying
[d21]: ../diary/2026-12-20-cli-prototype.md#step-21-real-models-over-plain-http
