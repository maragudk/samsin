# Muse Glimmer 1.5

`meta-models/Muse-Glimmer-1.5-30B`, an open-weight model by Meta.

**Where it was tried.** A server of our own at Modal, the app `samsin-glimmer15`: a nightly build of vLLM of 2026-12-24, pinned by its digest, on one A100 with 80 GB, with the parsers `muse` for reasoning and for tool calls, the model unquantized. Where vLLM 0.35.0 is named below, the same model was put on that version for a comparison. Nothing here was measured at a host.

The prototype ran it, as `modal:meta-models/Muse-Glimmer-1.5-30B`, on 2026-12-24: in probes, and in its tests with real models, where it passes everything. Requests had an effort of `low`, as the prototype sends, unless another is named. The counts are in [the research note][g15].

The rules for every model are in the [README](README.md).

## In short

- **Store** what the server gives. It needs no code of its own in the prototype.
- **Send** a text that stands before a tool call in one message with the call. This is the opposite of what [Muse Glimmer 1.0](muse-glimmer-1-0.md) needs, from the same records.
- **Watch for** three things: results must be in the order of their calls, today's date is in the prompt, and without streaming the server loses some text.

## A text beside a call

The model says something beside nearly every first call: in 87 of 91 answers with calls to ordinary questions.

- **In one message with the call, the text is a remark**, addressed to `commentary` in the prompt, and the model sees it: 16 of 16.
- **In a message of its own, as for 1.0, it is an answer to the person that ended the turn.** The model sees it just as well, 16 of 16, so asking for the text does not show the difference. What it does next does: after three such turns it stopped after its next remark, with no call, in 8 of 20 tries. With the same history in one message each, it stopped in 0 of 20.

**Measured**, 2026-12-24. The prototype's test for this reads the prompt that the server made, since the model's answer cannot tell.

A text after a call, or a thought between a text and its call, still goes to this model apart from the call. It writes neither without streaming, but records by other models can hold them.

## What the server loses without streaming

The prototype does not stream, so its records lack these, and nothing in them can tell. **Measured**, 2026-12-24.

- **A remark between two calls is lost.** Told to say which page it reads before each of two calls, the model wrote remark, call, remark, call. The response had both calls and only the first remark, with no error, 16 of 16. Streamed, all four came in their order, 8 of 8. It did not happen in the 91 answers to ordinary questions.
- **Two remarks in a row come back as one text** with nothing between them, "…as requested.My conclusion is…".
- **The order of a thought and a remark can be lost.** The model can write thought, remark, thought, remark, call. The response has one `reasoning` and one `content`, so the records have the whole thought first: 3 of 72 answers to questions that asked for remarks. Streamed, the order is there.

## Reasoning

- **A thought is plain text in `message.reasoning`.** The server takes it back as `reasoning`, and ignores `reasoning_content` without an error. **Measured** in the rendered prompt.
- **Every thought sent is in the prompt.** Without the earlier thoughts the cache read 1,600 of about 1,790 tokens, and so **Likely** no further than the first thought.
- **It always thought**, 48 of 48: with thoughts in the history, with none, and with no history. 1.0 often did not.
- **Another model's thought is used as its own, with some caution.** A number named only in a made-up thought was given in 8 of 8 answers, and never without it. Of a harbour in a made-up thought that had nothing to do with the talk, it said that it did not know, 12 of 12.
- **Reasoning left out in the middle of a turn is not refused**, and the next call was right, 6 of 6.

**Measured**, 2026-12-24.

## Tool calls

- **Results are matched by order alone.** The prompt has no IDs. With the results of two calls to one tool swapped, each still under its right ID, the model gave the wrong page's boat in 6 of 6 answers, and the right one in 6 of 6 in the order of the calls. Meta asks for results "in the order of the calls". **Measured**, 2026-12-24.
- **Several calls in one answer work without being told**: 50 of 50 questions that needed two to four.
- **Other IDs give the same cache read**, 3 of 3, and so do arguments with other spacing.
- **A string that looks like a number stays a string**, with the eleven values tried on 1.0, 3 runs each.
- **A string argument with the format's own closing tag in it is cut at the tag**, 3 of 3.

## What the template adds, and changes

- **Today's date, always**, near the start of the prompt, before the tools, with a system message or without. The server puts in its own date, so a request built from the same records on another day gives another prompt, and reads nothing from the cache, 3 of 3.
- **The request can set the date**, with `"chat_template_kwargs": {"current_date": "2026-12-20"}`, 3 of 3. An empty one leaves the date out; the prompt is then the same on every day, and the model says that it does not know the date. The prototype sets nothing.
- **A sentence about itself**, a knowledge cutoff, and what each recipient is for. **Read** in the template ([Glimmer 1.5 beside 1.0][muse]).
- **A space is put into `<|`, `<image>`, and `<video>`** in any text, in the prompt only. The records and the request hold the text as it was.

**Measured** in the rendered prompt, 2026-12-24, but where marked.

## Images

- **They are seen rightly on the nightly build**: a harbour in 36 of 36 answers, the places of six discs in 12 of 12.
- **vLLM 0.35.0 ignores a setting that this model has for images**, `use_ij_pos_encoding`, and gives no error. **Read** in its source. No image was misread because of it in the same tests, but a harder image may show it. A test that asks what is in an image would not notice a server without the setting.
- **Some answers about a grid of letters ended after a few rows**, 4 of 48, though the thought had read the whole grid. That is the model.
- **0.35.0 does not start with this model on this GPU** unless video is turned off, with `--limit-mm-per-prompt '{"video": 0}'`.

## The cache

- **A follow-up reads up to the end of the last prompt, not of the last answer**, 9 of 9. The rebuilt prompt was the same, token for token, as what the model had been given and had written, 4 of 4, so that is the server and not the records.
- **What breaks it near the start**: another date, which misses everything, and tools in another order or another effort, which read at most 704 of about 1,830 tokens, 3 of 3 each.

## Settings

**`reasoning_effort` works**: `low`, `medium`, `high`, and `xhigh` become a strength of 8, 32, 256, and 512 in the prompt. With none sent it is `xhigh`. Any other value, `none`, `minimal`, and `max` too, is refused with a 400. The prototype sends `low`.

## Answers that are cut off

They end with a `finish_reason` of `length`, 9 of 9, also within a call, which is then left out of the response.

## What fails without an error

- A text sent apart from its call: the model later stops where it should call a tool.
- Results in another order than their calls: the model reads the wrong one.
- A thought sent as `reasoning_content`: ignored.
- A remark between two calls, without streaming: lost.
- A new day: the cache is missed, though the request's bytes are the same.
- vLLM 0.35.0: the image setting is ignored.

## Not tried

Video, which the model takes, and sound. The model at any host. Whether the prototype should stream is open.

[g15]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-15-on-our-own-vllm
[muse]: ../research/muse-open-weight-models-2026-12-23.md#how-it-differs-from-10-for-us
