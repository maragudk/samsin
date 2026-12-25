# Muse Glimmer 1.0

`meta-models/Muse-Glimmer-30B`, an open-weight model by Meta. Its name leaves out the version; `meta-models/Muse-Glimmer-1.5-30B` is [another model](muse-glimmer-1-5.md), and needs the opposite of what this one needs.

**Where it was tried.** A server of our own at Modal, the app `samsin-glimmer1`: vLLM 0.35.0 on one A100 with 80 GB, with the parsers `muse` for reasoning and for tool calls, the model unquantized, and the chat template that comes with it. Nothing here was measured at a host.

The prototype ran it, as `modal:meta-models/Muse-Glimmer-30B`: in probes on 2026-12-23, and in its tests with real models on 2026-12-23 and 2026-12-24, where it passes everything. The counts are in [the research note][g10].

The rules for every model are in the [README](README.md).

## In short

- **Store** the thought's text, the text, and the calls, in the order they came. Nothing is opaque.
- **Send** a text that stands before a tool call in a message of its own, before the message with the call. In one message with the call, the template leaves the text out.
- **Watch for** the parser. vLLM's other parser for this model, `muse_glimmer`, changes string arguments before the app sees them.

## A text beside a call

- **In one message with the call, the text is dropped from the prompt.** A colour named only in such a text was "unknown" in 22 of 22 answers. **Measured**, 2026-12-23.
- **In a message of its own before the call, it is seen**: the colour was right in 14 of 14 answers with a thought in the history. The model went on from the tool's result as before, 6 of 6. The prototype does this for this model alone, by its exact name. **Measured**, 2026-12-23.
- **The model often stops after such a text.** Asked to say something and then call a tool, it gave the text beside the call in 8 of 22 answers, stopped after the text with no call in 11, and wrote the call inside the text in 3. **Measured**, 2026-12-23.
- **A call written inside the text is no call.** The server finds none, the text has the call's markup in it, and no tool runs. The record holds what came. An app can only show it.

## Reasoning

- **A thought is plain text in `message.reasoning`**, and goes back as `reasoning`. The prototype's test of the prompt's size shows that it arrives. **Measured**, 2026-12-23.
- **Every thought sent is in the prompt**, those of finished turns too. **Measured** in the rendered prompt, 2026-12-23.
- **It can skip its reasoning.** After a short history without any thought it answered an easy question without thinking in 14 of 17 tries. With a thought in the history it always thought, 16 of 16. **Measured**, 2026-12-23.
- **So after Claude, GPT, or Gemini it thinks less often.** Their thoughts are not sent to it, and for a puzzle after one of them it did not think in 7 of 26 tries, and answered rightly all the same. **Measured**, 2026-12-24.
- **Another model's thought is used as its own**: a harbour named only in a made-up thought was given in 5 of 6 answers, and never without it. **Measured**, 2026-12-23.
- **Reasoning left out in the middle of a turn is not refused**, and the answer was right in 8 of 8. **Measured**, 2026-12-23.
- **`reasoning_effort` does nothing**, and gives no error. The prompt said "Reasoning strength: high" whatever was sent; the template reads `reasoning_strength` from `chat_template_kwargs`. The prototype sends this model no effort. **Measured** in the rendered prompt, 2026-12-23.

## Tool calls

- **Results are matched by order.** A result stands under the tool's name in the prompt, with no ID, so two calls to one tool can only be told apart by their order. **Read** in the template ([Glimmer 1.5 beside 1.0][muse]); the swap was measured on 1.5, not on 1.0.
- **The call's ID is not in the prompt**: other IDs gave the same prompt and the same cache read, 3 of 3. So did arguments with other spacing. **Measured**, 2026-12-23.
- **Two calls in one answer work when the model is told that it may**: 6 of 6 with a system prompt that said so, 4 of 6 without. Told only to read two pages "at once if you can", it made one call at a time, 3 of 3. **Measured**, 2026-12-23.
- **With the parser `muse_glimmer`, a string argument that looks like something else is changed.** Asked to save the text `79110`, the arguments came back as `{"text": 79110}`. `1.50` became `1.5`, `true` lost its quotes, and `NaN` became `{"text": NaN}`, which is not JSON. The record would then hold, byte for byte, something the model did not write, and nothing in it could tell. With the parser `muse`, all eleven values came back as strings. **Measured**, 2026-12-23, 3 runs for each value.

## What the template adds

**Today's date, if there is no system message.** The prototype sends none, so the date is in every prompt, and the first request after midnight reads nothing from the cache. With a system message the date had no effect. **Measured**, 2026-12-23.

## Images

An image from the person was seen in 3 of 3 answers, and in the prototype's tests. **Measured**, 2026-12-23.

## The cache

- **A follow-up reads up to the end of the last prompt, not of the last answer**, in blocks of 64 tokens. **Measured**, 2026-12-23 and 2026-12-24.
- **What breaks it near the start of the prompt**: tools in another order, another reasoning strength, and another date. Each read at most 448 of 1,586 tokens, 3 runs each. Without the earlier reasoning it is read up to the first thought. **Measured**, 2026-12-23.
- **It is gone when the server stops**, ten minutes after its last request came in.

## Answers that are cut off

A cut-off answer ends with a `finish_reason` of `length`, with the thought in its own field, 3 of 3. **Measured**, 2026-12-23.

## What fails without an error

- A text in one message with its call: the model never sees it again.
- An effort: ignored.
- The other parser: arguments changed before the app gets them.
- A new day: the cache is missed, though the request's bytes are the same.
- A promise with no call after it: an ordinary answer, and the person has to ask again.

## Not tried

Video and sound, streaming, failed tool results, and the model at any host. Whether it gives the wrong result when two results are swapped was not asked; the prototype sends them in the order of their calls.

[g10]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-10-on-our-own-vllm
[muse]: ../research/muse-open-weight-models-2026-12-23.md#how-it-differs-from-10-for-us
