# DeepSeek V4.1 Flash 1214

`deepseek-ai/DeepSeek-V4.1-Flash-1214`, an open-weight model under the MIT license. Its weights are 510 GB, more than one GPU at Modal holds.

**Where it was tried.** Modal's own hosted endpoint, `samsin-deepseek-flash-1214`, paid per token, over Chat Completions. It is not a server of ours: the prompt cannot be seen, what serves the model is not said, and no version can be pinned. A server, a parser, or the weights can change without notice.

**It was not tried at DeepSeek's own API**, and what that API's documentation says is not true of this endpoint. See [the last section](#deepseeks-own-api-is-another-matter).

The prototype ran it, as `modal:deepseek-ai/DeepSeek-V4.1-Flash-1214`: in probes on 2026-12-23, and in its tests with real models on 2026-12-23 and 2026-12-24, where it passes everything but for the cache, which is not checked. The counts are in [the research note][ds].

The rules for every model are in the [README](README.md).

## In short

- **Store** the thought's text. Nothing is opaque.
- **Send** a thought back as `reasoning_content`, and never as `reasoning`.
- **Send** nothing between a call and its result. A text or a thought that came after a call in the same answer goes before the call.
- **Watch for** the name of the thought. Under the wrong name every thought is lost, and nothing says so.

## Reasoning

- **A thought comes back as `reasoning_content`, and only goes back under that name.** A long thought sent as `reasoning`, the name that vLLM uses, gave a prompt of 437 tokens, the same as without it. As `reasoning_content` it gave 609. 3 runs in each of four cases. **Measured**, 2026-12-23.
- **The size of the prompt is the way to check it.** A model seldom shows whether it saw a thought. The prototype's test sends a short thought and a long one, and fails unless the second prompt is larger.
- **Earlier reasoning is not required.** Left out, empty, or `null`, with tools and without, in the middle of a turn and after it: 3 of 3 in each of twelve cases, and all 36 answers were right. **Measured**, 2026-12-23.
- **A conversation begun with another model goes on**, 15 of 15, after Claude Haiku 5.5, GPT-6 Luna, Gemini Helium, Qwen4 35B, and Inkling 2 Mini. The first three have no reasoning that could be sent. **Measured**, 2026-12-23.
- **With tools on offer, all earlier reasoning is in the prompt. Without tools, none of it is**, not even in the middle of a turn. The prototype always offers tools. An app that stops offering them changes the prompt from the first thought on. **Measured** by the size of the prompt, 2026-12-23.
- **Another model's thought reaches it, and it does not always trust it.** A code named only in a made-up thought was given in 4 of 8 answers, and in 0 of 8 without the thought. When the question allowed "unknown" as an answer, it was 0 of 6. **Measured**, 2026-12-23.

## Tool calls

- **A text by the assistant between a call and its result is refused** with a 400, "insufficient tool messages following tool_calls message", 3 of 3. A model can say something after a call in the same answer, and records can hold that order. The prototype then puts the text or the thought before the call for this model, and the model saw it, 3 of 3. **Measured**, 2026-12-23.
- **A call without its result is refused** with a 400, 3 of 3. Hetzner and our server for Inkling 2 Mini accept that. **Measured**, 2026-12-23.
- **Results are matched by ID.** Results in the wrong order still belonged to their calls, 3 of 3, and with the results of two calls to one tool stored the other way round it named the right one in 10 of 10 answers. **Measured**, 2026-12-23 and 2026-12-24 ([order of results][order]).
- **A text beside a call is seen again**, 6 of 6, and two calls in one answer came in 6 of 6. **Measured**, 2026-12-23.
- **A string that looks like a number stays a string**, 33 of 33. **Measured**, 2026-12-23.
- **The ID is not in the prompt.** **Likely**, from DeepSeek's published encoder, which gave exactly the endpoint's token counts for nine made-up requests.

## What the endpoint adds

Nothing, such as a date. For nine made-up requests the size of the prompt was exactly what DeepSeek's published encoder gives. **Measured**, 2026-12-23.

## Images

An image from the person was seen in 6 of 6 answers, and in the prototype's tests. **Measured**, 2026-12-23.

## The cache

- **It is read in blocks of 256 tokens, and often missed.** 35 of 48 follow-ups read it, and 12 of 15 returns in the prototype's test. The same request sent again at once read nothing, 6 of 6. There are **Likely** several servers behind the address. **Measured**, 2026-12-23.
- **Modal's header `Modal-Routing-Affinity-Key` made no difference**: 18 of 24 with it, 17 of 24 without. The prototype does not send it.
- **What is written to the cache is not reported**, only what is read.

So the prototype's tests do not ask this model for a cache read.

## Settings

`reasoning_effort` takes `none`, which turns reasoning off, `low`, `medium`, `high`, and `max`. The prototype sends `low` and `max_tokens` of 16,000. A cut-off answer ends with a `finish_reason` of `length`, 3 of 3. **Measured**, 2026-12-23.

## What fails without an error

- A thought sent as `reasoning`: ignored.
- Tools no longer offered: earlier reasoning leaves the prompt.
- A cache miss: by the endpoint's choice of server as often as by anything the app did.
- A change at Modal: nothing announces it.

## DeepSeek's own API is another matter

Nothing was sent to it. Its documentation says that with tools in a request, earlier `reasoning_content` "must be fully passed back", or "the API will return a 400 error". **Read** ([DeepSeek, where leaving reasoning out is refused][ds-own]). Modal's endpoint takes all of that without an error, so if DeepSeek refuses it, the rule is its API's and not the model's. A conversation begun with Claude, GPT, or Gemini has no plain reasoning to send. Whether DeepSeek's API takes such turns is **Unknown**.

[ds]: ../research/open-weight-model-shapes-2026-12-23.md#deepseek-v41-flash-1214-hosted-by-modal
[ds-own]: ../research/open-weight-model-shapes-2026-12-23.md#new-deepseek-where-leaving-reasoning-out-is-refused
[order]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-15-on-our-own-vllm
