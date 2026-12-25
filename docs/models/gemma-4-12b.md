# Gemma 4 12B

`google/gemma-4-12B-it`, an open-weight model by Google.

**Where it was tried.** A server of our own at Modal, the app `samsin-gemma4`: vLLM 0.35.0 on one L40S, with the parsers `gemma4` for reasoning and for tool calls, the model at revision `43c9d01` in bfloat16, and the chat template that comes with the model. Requests went to Chat Completions at `reasoning_effort` high. Nothing here was measured at a host, or through Google's own API.

Only the caching experiments ran it, on 2026-12-22, in their fourth and fifth runs: about 1,100 requests, and 264 more by hand. The prototype can open it, as `modal:google/gemma-4-12B-it`. One of its tests with real models does, since 2026-12-25: the one for a text between a call and its result.

The rules for every model are in the [README](README.md). [Gemma 4 26B A4B](gemma-4-26b.md) has the same template, byte for byte, and points here.

## In short

- **Store** the thought's text. Nothing is opaque.
- **Send back** every thought as reasoning, and above all those of a turn that is not finished. Without them the 12B finished the turn rightly in 1 of 16 tries.
- **Watch for** the template. It drops thoughts, moves text, and can drop a tool's result, all without an error.

## Reasoning

- **A thought is plain text in `message.reasoning`**, and goes back as `reasoning` or `reasoning_content`.
- **The template drops the thoughts of finished turns.** After each new message by the person, the prompt holds no thought from before it, in 6 of 6 conversations. Google's model card asks for this. **Measured**, 2026-12-22 ([Gemma 4 12B][c11]).
- **So the model cannot use an earlier thought**, its own or another model's. Asked for names that only a thought held, the prompts with the thought and without it were identical, 20 of 20. Sent as text in a message, another model's thought was used, 12 of 13. **Measured**, 2026-12-22 ([thoughts across models][c9]).
- **In an open turn the thoughts count, and the 12B needs them.** Asked to finish a turn after the last tool result, it was right in 13 of 16 tries with its reasoning. Without it, it was right in 1 of 16, and did not think at all. No server refuses such a request. **Measured**, 2026-12-22 ([Gemma 4 12B][c11]).
- **Another model's thoughts serve it in an open turn too**: with Inkling 2 Mini's as reasoning it was right in 16 of 24 tries, and without them in 3 of 24. No answer was wrong with them; the rest were cut off or called the tool again. **Measured**, 2026-12-22 ([beside the 26B][c14]).
- **A thought sent as text misleads it.** The template moves the text behind the tool's result, and the model then called the tool again, in 11 of 24 tries. Send a thought as reasoning. **Measured**, 2026-12-22.
- **The server can be asked to keep thoughts**, with `"chat_template_kwargs": {"preserve_thinking": true}`. It then keeps those of answers that made tool calls, and still drops those of plain answers. **Measured**, 2026-12-22, 3 conversations.

## Tool calls

- **A call must have an ID**: 400 without one, 8 of 8. The ID is not in the prompt: other IDs gave the same tokens and a full read, 28 of 28 probes. **Measured**, 2026-12-22.
- **The order of results counts.** With two calls in one answer, the results in the other order were accepted, and the prompt parted at the first result. Hetzner's server sorts them, and this one does not. Whether the model then reads the wrong result was not asked. **Measured**, 2026-12-22.
- **Call 1, result 1, call 2, result 2 is accepted**, 4 of 4.
- **A text beside a call is moved behind the call and its result.** Gemma wrote such a text in 3 of about 95 answers with calls, and the prompt parted there each time. The parts are stored in the order they came. **Measured**, 2026-12-22.
- **A result is dropped without an error if a text by the assistant stands between it and its call.** The prompt ended with the call and the text, and the model made up what the tool had said: asked which boat was on a page of a logbook, it named six different boats and never the right one. The result was missing from the prompt in 6 of 6 requests. With nothing between, and with the text before the call, it was in the prompt and the answer was right, 6 of 6 each. **Measured**, 2026-12-25, through the prototype at `reasoning_effort` low.
- **So the prototype puts such a text before the call** (rule 18 in `llm/llm.go`). The result was then in the prompt, and the answer right, 6 of 6. **Measured**, 2026-12-25.
- **A message by the person between the two does the same.** **Read** by running the template of the 26B, which is the same ([what may stand between][slow]). The prototype never sends one there.
- **The template sorts a call's arguments**, so their order and spacing make no difference to the tokens.

## Images and sound

- **Images in**: it answered rightly about one in 3 of 3 runs, also when asked later. **Measured**, 2026-12-22.
- **Sound in**: a WAV file in a message, as `input_audio` or as a data URL. It is the only model here that takes sound. The server needs extra packages for it. **Measured**, 2026-12-22, 3 runs ([sound][c13]).
- **It hears badly in a long prompt.** With the text before the sound it wrote down a spoken sentence rightly in a short prompt, of up to 400 to 600 tokens depending on the wording; from about 1,050 tokens it never did, 0 of 8 at each of four lengths. The fault is not vLLM's: a second program failed at the same lengths, with the same wrong words. So a spoken message in a long conversation cannot be relied on. **Measured**, 2026-12-22.
- **Put the sound after its text.** Google's model card says so, and with the sound first one wording was answered rightly in 1 of 12.
- **Video** was not tried.

## The cache

The response gives the read and the write only if the server is started with `--enable-prompt-tokens-details`.

- **It holds blocks of 256 tokens.** 224 and 225 tokens were not cached, and 276 and 281 were. **Measured**, 2026-12-22 ([minimum and lifetime][cmin]).
- **Each new message by the person misses the cache from the first thought of the turn before**, since that thought is now dropped: 34 of 34 such follow-ups. The whole last turn is computed again. **Measured**, 2026-12-22.
- **A follow-up reads up to the end of the last prompt, not of the last answer**: 27 of 31. The answer is cached when the app sends it back. In 2 of the 31 it read nothing. **Measured**, 2026-12-22 ([running a model ourselves][c10]).
- **It is gone when the server stops.** Ours stops two minutes after its last request came in. A request after 5 seconds read 2,304 of 2,433 tokens; one after 4 minutes found a new server and read nothing, 3 of 3.
- **It can be resumed only where an earlier request ended**, 3 of 3 runs.
- **An image must be the same file, byte for byte**: none of 60 requests read past the same pixels in other bytes. **A sound need only have the same samples**: 60 of 60 read in full with other WAV bytes.
- **What misses from the change on**: another system prompt or tool description, a reworded message, result, or answer, one space after a tool result, the grouping of the person's messages, and the order of tool results.
- **What had no effect**: the IDs, the order and spacing of a call's arguments, an effort of low for high, a space after the first answer, and the thoughts of finished turns.

## Answers that are cut off

- **A thought can come back as the answer's text.** After a tool result the template opens the thought itself. If the answer is cut off before the thought ends, vLLM, without streaming, returns the thought as `content` and reports no reasoning tokens. It happened in 8 of 9 cut-off answers. An app that stored it would store a thought as a message. Go by `finish_reason`, which is `length`. **Measured**, 2026-12-22 ([running a model ourselves][c10]).
- **Gemma sometimes thinks until it is cut off**: 4 of 500 answers with a limit of 6,000 tokens.

## The server

- **A start takes 76 to 131 seconds**, and a request during it gets a 503 at once. The app asks again.
- **It writes about 26 tokens a second**, so a long answer takes up to four minutes. Before the server had a grace period, such an answer was lost with a 502 when the server stopped under it.
- **The effort only turns thinking on or off.** Low for high gave the same tokens. **Likely**, from the template; only low was tried.

## What fails without an error

- Reasoning left out of an open turn: the answer is wrong, and nothing is refused.
- A result with something between it and its call: dropped by the template.
- A text beside a call: moved behind the result.
- A cut-off thought: returned as text.
- A sound in a long prompt: misheard.

## Not tried

Turns by Anthropic, OpenAI, Google, and Hetzner's models; only Inkling 2 Mini's were sent. Video, images as the results of tools, streaming beyond one answer, failed tool results, and a server that keeps running.

[c9]: ../research/prompt-caching-experiments-2026-12-22.md#9-thoughts-across-models
[c10]: ../research/prompt-caching-experiments-2026-12-22.md#10-running-a-model-ourselves
[c11]: ../research/prompt-caching-experiments-2026-12-22.md#11-gemma-4-12b
[c13]: ../research/prompt-caching-experiments-2026-12-22.md#13-sound
[c14]: ../research/prompt-caching-experiments-2026-12-22.md#14-gemma-4-26b-a4b-beside-the-12b
[cmin]: ../research/prompt-caching-experiments-2026-12-22.md#cache-minimum-and-lifetime
[slow]: ../research/slow-tools-and-multiple-results-2026-12-24.md#1-what-may-stand-between-a-call-and-its-result
