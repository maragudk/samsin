# GPT-6 Luna

**Where it was tried.** OpenAI's own Responses API, with `store: false`, so that nothing is kept at OpenAI, at effort medium. Nothing here is known of Chat Completions.

- The caching experiments, 2026-12-22: 2 conversations, each probed.
- The experiments on built-in tools, 2026-12-22: 392 requests.
- The prototype's tests with real models, 2026-12-23 and 2026-12-24. It is in every one of them, as `openai:gpt-6-luna`.

The rules for every model are in the [README](README.md). The other GPT files point here for what the three models share.

## In short

- **Store** a reasoning item's `encrypted_content` as opaque data, and a message's `phase`.
- **Send back** results in the order of their calls. Luna goes by the order, not by the ID.
- **Watch for** nothing being checked. Luna reports no difference in earlier history; GPT-6.2 Sol and GPT-6.3 Astra remove reasoning for it.

## Reasoning

- **Reasoning is an item of type `reasoning`**, with a list of readable summaries and one `encrypted_content`. The prototype makes each summary a thought of its own and puts the opaque data on the last. An item without a summary becomes a thought with opaque data only. Joining the summaries with line breaks would add text that the model never wrote.
- **The `encrypted_content` is all that must be kept**, 2,616 to 9,508 characters here, about 3,920 in the middle. The summaries are not needed: without them the cache was read in full. **Measured**, 2026-12-22 ([least to store][c3]).
- **A reasoning item is sent back without an `id`.** With a made-up one it is refused: "Encrypted content item_id did not match the target item id." 8 of 8 runs over the three models. **Measured**, 2026-12-22.
- **One changed byte in the opaque data is refused**, "could not be verified", 1 of 1. **Measured**, 2026-12-22.
- **Any reasoning may be left out**: all of it, in a finished turn or an open one, or one item from anywhere. **Measured**, 2026-12-22 ([reasoning left out][c5]).
- **Another GPT model's reasoning is removed, not refused.** Luna and Sol each removed the other's with the reason `model_mismatch`, and read their own cache again, 2 of 2 runs. So an app sends OpenAI all of OpenAI's opaque data. **Measured**, 2026-12-22.

## Messages have a phase

A message by the assistant comes with a `phase`, `commentary` or `final_answer`. Sol and Astra need it back, and Luna does not: without it they removed later reasoning, and Luna did nothing. **Measured**, 2026-12-22 ([least to store][c3]).

The prototype keeps it as the message's opaque data, as the JSON object `{"phase":"final_answer"}`. If the text came as a refusal, the object also has `"refusal":true`, and the text goes back as a refusal. A message from another provider is sent without a phase, and nothing was removed for that. If any message's opaque data is in a form the prototype cannot read, it sends OpenAI no reasoning at all.

## Tool calls

- **A call is an item of type `function_call`.** Its `call_id` is the record key, and its `arguments` are a string, stored and sent as received. OpenAI's own item `id` is not stored.
- **Results are matched by order, not by ID.** With the results of two calls to one tool stored in the other order, each under its right ID, Luna named the wrong one in 10 of 10 answers. IDs that look like OpenAI's own made no difference. In the order of the calls it was right in 10 of 10. **Measured**, 2026-12-24 ([order of results][order]).
- **A call without a result is refused.** **Measured** in the prototype's tests, 2026-12-23.
- **A text beside a call** is a message item before the call, and Luna sees it again. **Measured** in the prototype's tests, 2026-12-24.
- **A failed result** has no mark of its own. Its text says what went wrong.
- **Tools are sent with `"strict": false`**, since a strict tool has to follow rules that a schema from elsewhere may not.
- **A tool that OpenAI runs itself** cannot have the bare record key as its call's ID: 400, "Expected an ID that begins with 'ws'", in 7 of 7 probes with web search and 8 of 8 with code. The prototype has no such tools. **Measured**, 2026-12-22 ([built-in tools][tools]).

## Images

- **In**: JPEG, PNG, GIF, and WebP, as a data URL in an `input_image`. The prototype takes every OpenAI model to see images and does not ask. Luna saw an image from the person, also when another model had been asked about it first. **Measured** in the prototype's tests, 2026-12-23 and 2026-12-24.
- **A file from the assistant** goes in a message by the person, after the text "This file is from you, the assistant:".
- **Out**: only through OpenAI's own image tool, which the prototype does not have. **Read**.

## The cache

- **It works by itself**, and the response gives the read as `input_tokens_details.cached_tokens`.
- **Each request read all that the one before it had read and written.** **Measured**, 2026-12-22 ([IDs and the cache][c1]).
- **The model's answer is not cached** until the app sends it back.
- **The least that is cached** is 1,024 tokens by the documentation. 1,010 were not cached, and 1,197 and 1,201 were, 2 runs each. **Measured**, 2026-12-22 ([minimum and lifetime][cmin]).
- **It lasts 30 minutes** by the documentation, and was still there after 6 idle minutes, 2 of 2. **Measured**, 2026-12-22.
- **What breaks it**, on Luna with nothing else lost: another system prompt or tool description, which misses the whole cache; and from the change on, a reworded message, tool result, or answer, one space at the end of a tool result, the members of a call's arguments in another order, and two consecutive messages by the person sent as two. **Measured**, 2026-12-22 ([what must be identical][c4]).
- **These had no effect**: spacing inside a call's arguments, the spacing of the whole request, and a message as a plain string.

## What the prototype sends

`store: false`, `reasoning` with an effort of `medium` and `summary: "auto"`, and `max_output_tokens` of 16,000.

## What fails without an error

- **Results in another order than their calls.** The request is accepted, and the model reads the wrong result.
- **Any difference in earlier history.** A changed call ID got a 200 with nothing reported and a full cache read, 2 of 2. Other differences show only in the cache figures.
- **Another GPT model's reasoning** is removed, and only `input_transformations` in the response says so.

## Not tried

At OpenAI's API: images and the cache, another effort, failed tool results and the cache, compaction, streaming, Chat Completions, and a thought in plain text sent as text.

[c1]: ../research/prompt-caching-experiments-2026-12-22.md#1-made-up-ids-and-the-cache
[c3]: ../research/prompt-caching-experiments-2026-12-22.md#3-the-least-to-store
[c4]: ../research/prompt-caching-experiments-2026-12-22.md#4-what-must-be-identical
[c5]: ../research/prompt-caching-experiments-2026-12-22.md#5-other-providers-in-between-and-reasoning-left-out
[cmin]: ../research/prompt-caching-experiments-2026-12-22.md#cache-minimum-and-lifetime
[order]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-15-on-our-own-vllm
[tools]: ../research/provider-tools-design-experiments-2026-12-22.md#facts-settled-by-trying
