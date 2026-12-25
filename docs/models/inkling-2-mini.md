# Inkling 2 Mini

`thinkingmachines/Inkling-2-Mini`, an open-weight model.

**Where it was tried.** A server of our own at Modal, the app `samsin-inkling2-mini`: vLLM 0.35.0 on one L40S, with the parsers `inkling` for reasoning and for tool calls, the model at revision `5703cc2` with its weights as published, in 4 bits, and the chat template that comes with the model. Nothing here was measured at a host.

- The caching experiments, 2026-12-22, at `reasoning_effort` high: about 1,000 requests.
- The prototype's tests with real models, 2026-12-23 and 2026-12-24, at effort low. It is in every one of them, as `modal:thinkingmachines/Inkling-2-Mini`, as the model that we run ourselves.

The rules for every model are in the [README](README.md).

## In short

Of the open-weight models tried, Inkling comes closest to "store what came, and send it back".

- **Store** the thought's text. Nothing is opaque.
- **Send back** everything, exactly. It keeps every thought and uses it, and nothing is trimmed, so one space costs the cache.
- **Watch for** the order of results. It goes by the order, not by the ID.

## Reasoning

- **A thought is plain text in `message.reasoning`**, and goes back as `reasoning`.
- **Every thought sent is in the prompt**, those of finished turns too, and the model uses them. Asked for names that only a thought held, it gave all four in 21 of 23 conversations with the thought, and in 1 of 23 without. **Measured**, 2026-12-22 ([Inkling 2 Mini][c12]).
- **Any thought may be left out.** Nothing is refused; the cache misses from the first thought left out. In the middle of a turn it finished rightly without its reasoning, 6 of 6, and thought anew. **Measured**, 2026-12-22 ([Gemma 4 12B][c11]).
- **Another model's thought is used as its own.** It named the four names from a Gemma's thought in 15 of 15 conversations, as reasoning and as text alike, and finished a Gemma's open turn rightly in 6 of 6 tries each way. **Measured**, 2026-12-22 ([thoughts across models][c9]).
- **It seldom follows a plan found in a thought**: a sentence added to a stored thought was obeyed in 1 of 15 conversations.
- **Space around a thought counts.** One space added gave other tokens and a miss from there, 3 of 3. **Measured**, 2026-12-22.

## Tool calls

- **Results are matched by order.** The call's ID is not in the prompt. With the results of two calls to one tool stored in the other order, each under its right ID, Inkling named the wrong one in 10 of 10 answers, and the right one in 10 of 10 in the order of the calls. **Measured**, 2026-12-24 ([order of results][order]).
- **A call must have an ID** all the same: 400 without one, 6 of 6. Other IDs gave the same tokens and a full read, 21 of 21 probes. **Measured**, 2026-12-22.
- **A text beside a call is in the prompt**, and the model sees it again: a colour named only there was given in 6 of 6 answers. **Measured**, 2026-12-23 ([Muse Glimmer 1.0][g10]).
- **A call without a result is accepted.** **Measured** in the prototype's tests, 2026-12-23.
- **The template sorts a call's arguments**, so their order and spacing make no difference to the tokens.
- **A string that looks like a number stays a string.** Eleven such values came back unchanged, 3 runs each. **Measured**, 2026-12-23.
- **A `developer` message is refused.** **Read** in the template ([small things][small]).

## Images and sound

- **Images in**: it answered rightly about one in 3 of 3 runs, also when asked later, and saw the image in every pair of the prototype's tests, one made by Google's image model among them. **Measured**, 2026-12-22 to 2026-12-24.
- **A sound is refused** with a 400, "At most 0 audio(s) may be provided in one prompt." **Measured**, 2026-12-22, 1 run.

## The cache

- **It holds blocks of 64 tokens.** **Measured**, 2026-12-22 ([minimum and lifetime][cmin]).
- **A follow-up reads up to the end of the last prompt, not of the last answer**: 89 of 94. The answer is cached when the app sends it back. **Measured**, 2026-12-22 ([running a model ourselves][c10]).
- **After a long answer a follow-up sometimes reads nothing**: 5 of 94, of which 4 followed answers of 2,115 to 5,246 tokens. Why is **Unknown**.
- **The stored parts rebuild the prompt**: 94 of 95 follow-ups began with the prompt before them and the answer, token for token.
- **What misses from the change on**, 3 of 3 each: a space around a thought, a space after an answer, the order of tool results, and another effort, which misses from about the first message.
- **What had no effect**: the IDs, the order and spacing of a call's arguments, and how the person's messages are grouped.
- **An image must be the same file, byte for byte.**
- **It is gone when the server stops**, and can be resumed only where an earlier request ended, 3 of 3 runs each.

## The server

- **It stops ten minutes after its last request came in**, so that it stays warm through a run of tests, and the cache goes with it.
- **A start takes 116 to 138 seconds.** A request during it gets a 503 at once, and the app asks again. The prototype does so for up to ten minutes.
- **It wrote up to 94 tokens a second**, 59 in the middle over 165 long answers, often with several requests at once.
- **It sometimes thinks until it is cut off**: 3 of 502 answers with a limit of 6,000 tokens.

## What the prototype sends

`reasoning_effort` of `low` and `max_tokens` of 16,000.

## What fails without an error

- **Results in another order than their calls**: the model reads the wrong one.
- **A trimmed thought or answer**: the cache misses from there.

## Not tried

In the caching experiments, turns by Anthropic, OpenAI, Google, and Hetzner's models were not sent; the prototype's tests send them, and Inkling goes on after each. Video, images as the results of tools, streaming, failed tool results, and a server that keeps running were not tried.

[c9]: ../research/prompt-caching-experiments-2026-12-22.md#9-thoughts-across-models
[c10]: ../research/prompt-caching-experiments-2026-12-22.md#10-running-a-model-ourselves
[c11]: ../research/prompt-caching-experiments-2026-12-22.md#11-gemma-4-12b
[c12]: ../research/prompt-caching-experiments-2026-12-22.md#12-inkling-2-mini
[cmin]: ../research/prompt-caching-experiments-2026-12-22.md#cache-minimum-and-lifetime
[order]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-15-on-our-own-vllm
[g10]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-10-on-our-own-vllm
[small]: ../research/open-weight-model-shapes-2026-12-23.md#small-things-worth-knowing
