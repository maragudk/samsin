# Open-weight models by shape

Markus asked on 2026-12-23 for "a broad open weight representation to see if they differ from our perspective". This note compares the current open-weight chat models by how their answers map onto stored records and back into a request. How well they perform is left out. For the survey itself no model was run. Four of its candidates were run afterwards, and the section [Tried](#tried) says what was measured.

**How it was done.** About 70 models' metadata, cards, and chat templates were downloaded from Hugging Face. The Jinja templates were run on one made-up conversation: a turn with a single call and then two calls at once, an answer, a second question, and an open turn, with a thought in every answer. Kimi K3, Qwen4, and ERNIE have Python encoders instead, which were read and not run. The source of vLLM 0.35.0 was read where a server does more than fill in the template.

**Verified** means read in the publisher's files, a server's source or documentation, or a provider's page, or seen by running a template. **Likely** means inferred, and says from what. **Unknown** means not found. A template shows what a prompt would be, not how a model behaves.

## Summary

Most families match a shape samsin has tested. They either keep all earlier thoughts, as Qwen4 does, or drop those of finished turns, as Gemma 4 does. Five things are new:

1. **Kimi K2.x: the tool's name is only in the call's ID.** Its prompt shows a call as its ID and its arguments. With samsin's own ID the name of the called tool disappears from the prompt. This conflicts with the spec's rule on IDs. Kimi K3 no longer does it.
2. **DeepSeek's own API refuses missing reasoning.** A request with tools gets a 400 if earlier reasoning is not sent back. A turn by a model whose reasoning is opaque has none to send.
3. **gpt-oss: channels, with code of its own in vLLM.** Sent back, a text beside a call moves in front of the thought. Without streaming, vLLM rewrites the arguments. The date is always in the prompt.
4. **Mistral: thoughts inside `content`, as a list, and a rule on IDs.** The list is what Mistral's own API returns. vLLM cuts longer IDs to nine characters.
5. **Cohere and Muse Glimmer 1.0: text beside a call is dropped** when it is sent back. Muse Glimmer 1.5 keeps it, but takes it for the end of a turn if it is not in the same message as the call. Cohere's models can also return citations.

Hetzner has one chat model shape samsin has not run, Bienenelfe 1, and it looks like Gemma's.

## The families

"Created" is the date the Hugging Face repository was created, which can be some days before the release. Sizes are the parameter counts in the weights files, or the maker's figure where the files give none. **Verified** on Hugging Face.

| Family | Current flagship | Smallest current model that calls tools |
|---|---|---|
| Mistral | `mistralai/Mistral-Large-4-1T-A52B`, 1T, own license, 2026-09-30. Newest: `mistralai/NemoChonk-Flash-422B-A24B-Preview`, 2026-12-16 | `mistralai/Ministral-3-3B-Instruct-2512`, 3.8B, and `-Reasoning-2512`, Apache 2.0, 2025-10-31 |
| DeepSeek | `deepseek-ai/DeepSeek-V4-Pro-0813`, 1.65T, MIT, 2026-08-13 | `deepseek-ai/DeepSeek-V4.1-Flash-1214`, 763B, MIT, 2026-12-12 |
| OpenAI | `openai/gpt-oss-120b`, 117B, Apache 2.0, 2025-08-04 | `openai/gpt-oss-20b`, 21B, the same |
| Moonshot, Kimi | `moonshotai/Kimi-K3.1-Pro`, 2.78T, own license, 2026-11-02 | `moonshotai/Kimi-Linear-48B-A3B-Instruct`, 49B, MIT, 2025-10-30, without reasoning |
| Microsoft | No current large one. `microsoft/Phi-4-reasoning-vision-15B`, 15B, MIT, 2026-01-23, has no tools in its template | `microsoft/Aion-1.0-Instruct-2.3B`, 2.3B, MIT, 2026-11-18 |
| IBM, Granite | `ibm-granite/granite-4.2-30b`, 29B, Apache 2.0, 2026-08-07 | `ibm-granite/granite-4.2-3b`, 3.7B, the same |
| Cohere | `CohereLabs/command-a-plus-05-2026-bf16`, 219B, Apache 2.0, 2026-05-11 | `CohereLabs/North-Mini-Code-1.0`, 30.5B, Apache 2.0, 2026-06-05 |
| NVIDIA, Nemotron | `nvidia/NVIDIA-Nemotron-3-Ultra-550B-A55B-BF16`, 561B, OpenMDW 1.1, 2026-06-03 | `nvidia/NVIDIA-Nemotron-3.5-Bolt-E2B-BF16`, 5.1B, OpenMDW 1.1, 2026-11-18 |
| Z.AI, GLM | `zai-org/GLM-5.4`, 754B, own license, 2026-12-01 | `zai-org/GLM-5.3-Flash`, 321B, MIT, 2026-08-25 |
| Aleph Alpha | `Aleph-Alpha/Bienenelfe-1.1`, 75B, Apache 2.0, 2026-11-20 | `Aleph-Alpha/Bienenelfe-Mini`, 12B, Apache 2.0, 2026-11-24 |
| Amazon | `Amazon-FMR/Ergo`, 1.1T, own license, 2026-11-23 | none smaller found |
| MiniMax | `MiniMaxAI/MiniMax-M3`, 427B, own license, 2026-06-02 | `MiniMaxAI/MiniMax-M3.1-Flash`, 221B, 2026-10-17 |
| Tencent | `tencent/Hy4`, 774B, own license, 2026-10-29 | `tencent/Hy4-flash`, 220B, 2026-11-17 |
| Reflection | `reflection/Beam-1.0-501B-A23B`, 501B, Apache 2.0, 2026-10-07 | none smaller found |
| Liquid AI | `LiquidAI/LFM2.5-24B-A2B`, 24B, own license, 2026-10-12 | `LiquidAI/LFM3-1.7B`, 1.7B, 2026-10-23 |

- **xAI** has only `grok-1` and `grok-2` there, the latter from 2025-08-22, without a chat template. **Verified.** The open Grok 3 it promised was not found.
- **Apple** has research models only, and no general chat model that calls tools was seen in its list. **Likely**; the cards were not read one by one.
- **OpenAI** has nothing newer than gpt-oss. **Verified** in its repository list.
- **Meta** is in the [Muse note](muse-open-weight-models-2026-12-23.md).
- **Kolibri 1**, named in vLLM's documentation, is Bienenelfe 1 under an earlier name: the old address redirects. **Verified.**

## The six points

The first four rows are models that were tested before this note, and the fifth is Muse Glimmer 1.0 as it was when tried. The other rows are **Verified** from templates, encoders, or cards unless marked. "Kept" and "dropped" are about the thoughts of finished turns. The thoughts of an open turn are kept by every reasoning model in the table, by DeepSeek only when tools are offered.

| Model | Reasoning | Earlier reasoning | Tool calls | The template adds | Inputs | Other |
|---|---|---|---|---|---|---|
| **Qwen4 35B** (tested) | Own field; can be off | Kept | XML-like; parallel; ID not in prompt | Effort line | Text, image, video | `developer` becomes `system` |
| **GLM 5.3 Flash** (tested) | Own field; cannot be off at Hetzner | Kept | XML-like; parallel; often text beside; ID not in prompt | Effort | Text, image | |
| **Gemma 4 12B, 26B** (tested) | Own field; can be off | Dropped; a server flag keeps those of answers with calls | Own format; parallel; text beside moves behind the result | Nothing seen | Text, image, video; sound on the 12B | |
| **Inkling 2 Mini** (tested) | Own field | Kept | Parallel; ID not in prompt | Effort | Text, image | |
| **Muse Glimmer 1.0** (tried, see below) | Own field; no setting turns it off, but the model often skips it | Kept | XML-like, one message per call; text beside **dropped** | Date, if no system message | Text, image | Messages addressed to a recipient |
| **gpt-oss** | `analysis` channel, own field in vLLM; low, medium, high; cannot be off | **Dropped** up to the last final answer | JSON in a `commentary` message; **one call per answer**; text beside is `commentary` | **Identity, date, knowledge cutoff, always** | Text | System prompt becomes a `developer` message; built-in `browser` and `python` |
| **Mistral** Large 4, Small 4, Ministral 3 Reasoning | `[THINK]` tokens; own field in vLLM, **list in `content`** at Mistral | Kept | Name and JSON; parallel; ID not in prompt from tokenizer version 13 | Large 4 and Small 4: a settings block with the effort. Small 4 and Ministral 3 Instruct: a long default prompt with the date if there is no system message | Text, image | Ministral 3 Reasoning is told to think by a system prompt |
| **DeepSeek V4.1** | `<think>`; own field; can be off | **Kept with tools, dropped without** | XML-like; typed as string or not; results sorted by call | Effort line | Text, image | `latest_reminder` role; tool namespaces |
| **Kimi K2.6, K2.7 Code** | `<think>`; own field | K2.6 dropped, K2.7 kept | **ID and JSON, no name**; parallel; results headed by the ID | Nothing seen | Text, image | |
| **Kimi K3, K3.1** | Own channel; low, high, max | Kept, and must be sent back by the card | XML-like, with name and number; ID only used to sort results | Effort message | Text, image | Tools can be added in mid-conversation |
| **Cohere** Command A+, North Mini Code | Thinking block; own field; can be off | Kept | JSON list; parallel; **IDs replaced by 0, 1, 2**; text beside **dropped** | Safety rules, name, and tool list, always | Text; image on Command A+ | Documents and citations |
| **Granite 4.2** | `<think>`; can be off | Dropped; a flag keeps them | XML-like; parallel | Nothing seen | Text | |
| **Nemotron 3, 3.5** | `<think>`; can be off | Dropped; a flag keeps them. Cascade 3 keeps | XML-like; Bolt uses Gemma's format | Nothing seen | Text; Nano Omni also image, video, sound | Bolt is made from Gemma 4 |
| **Bienenelfe 1, 1.1, Mini** | `<think>`; can be off; the model may answer without | Dropped; a flag keeps them | JSON in tags; parallel | Effort text, always | Text | `developer` messages dropped |
| **Aion 1.0** | None | – | JSON in tags; parallel | **Name, cutoff, date, always** | Text | `developer` messages dropped |
| **MiniMax M3.1 Flash** | `<mm:think>` | Kept | XML-like, nested; parallel | Identity and thinking rules, always | Text, image | System prompt becomes a `developer` message |
| **Ergo** | Own block | Kept | JSON; parallel; results sorted | A default prompt if there is no system message | Text | |
| **Hy4** | `<think>` | Kept with tools, dropped without | XML-like; results sorted | Effort | Text, image (**Likely**, from its Hugging Face tag) | |
| **Beam 1.0** | `analysis` channel | Kept | XML-like in channels; text beside **dropped** | Identity, effort | Text | `developer` message, as gpt-oss |
| **LFM3** | `<think>`; can be off | Dropped; a flag keeps them | XML-like; parallel | Nothing seen | Text; Omni also image, video, sound | |

Three more were checked and add no shape: GLM 5.4 and Qwen3.8 2.4T keep thoughts, and Step 5 does too.

**One thing holds for all of them on vLLM.** Except for gpt-oss, vLLM decodes a call's arguments before the template sees them, so their spacing never reaches the model. **Verified** in source.

## Grouped by shape

### Like Qwen4, GLM, and Inkling: all thoughts kept

Mistral on our own vLLM, apart from its IDs. Kimi K3 and K3.1, Ergo, MiniMax M3, GLM 5.4, Qwen3.8 2.4T, Nemotron Cascade 3, Step 5, Ling 3.2, MiniCPM5, Nanbeige 4.3, and K2 Horizon. DeepSeek and Hy4 belong here when tools are offered. They should need nothing new from the records (**Likely**, from the templates).

### Like Gemma 4: thoughts of finished turns dropped

Bienenelfe, Granite 4.2, Nemotron 3 and 3.5, LFM3, EXAONE 4.5, Step 3.7, and Solar Open2. Each new message by the person should therefore miss the cache from the last turn's first thought (**Likely**, from Gemma). Granite, most Nemotrons, Bienenelfe, and LFM3 have a flag that keeps every thought, where Gemma's keeps only some.

### No reasoning

Ministral 3 Instruct, Kimi Linear, Aion, and Jamba2. An answer is text and calls, which the records already hold. Kimi Linear also has the ID shape below.

### New: Kimi K2.x, the name inside the ID

**Verified** by running K2.6's template. With Kimi's ID a call reads `functions.read_page:0` and then the arguments. With a record key it reads `3n56a6b22252b` and then the arguments, and nothing says which tool was called. The result is headed `Return of 3n56a6b22252b`.

- vLLM's blog says the model expects `functions.name:number` for every call in the history, and may otherwise write malformed IDs itself, which vLLM's parser then failed on. That was in October 2025.
- It also says Moonshot's own API renames all IDs in the history. Whether other hosts do is **Unknown**.
- **Why it matters.** The spec says an app sends a call's record key as its ID "to every provider" and "never another". For this family the rule loses information. The stored name is enough to build the ID Kimi expects, so the records can stay as they are. The rule would need an exception, which is for Markus to decide.
- IDs also count for the cache here, unlike in the tested models (**Likely**, since they are in the prompt).

### New: DeepSeek, where leaving reasoning out is refused

**Verified** in DeepSeek's documentation: with `tools` in the request, "the `reasoning_content` must be fully passed back to the API in all subsequent requests — even for turns where the model did not perform a tool call", or "the API will return a 400 error". Without `tools`, reasoning sent back is ignored.

- **Why it matters.** The spec lets an app send a provider all its reasoning or none. (It says nothing of that since 2026-12-25; it is the prototype's rule 4.) Here "none" fails when tools are on offer.
- A conversation that began with Claude, GPT, or Gemini has no plain reasoning to send. Whether DeepSeek takes such turns, or takes them with an empty `reasoning_content`, is **Unknown**. This is the most useful thing to test.
- The refusal is the API's. The published encoder does not require reasoning, so other hosts are **Likely** to accept its absence. Modal's endpoint does (**Verified**, see [Tried](#tried)).
- Offering tools or not changes whether earlier thoughts are in the prompt, so it changes the cache too.

### New: gpt-oss, channels with their own code in vLLM

vLLM does not use this model's template. **Verified** in the source of 0.35.0; none of it was run.

- **Order.** For a message with calls, vLLM writes the text, then the thought, then the calls. The model **Likely** writes the thought first, so the prompt parts from the answer there and the cache misses.
- **Arguments are rewritten without streaming.** vLLM decodes and encodes them again, and turns letters outside ASCII into escapes: `København` becomes `K\u00f8benhavn`. With streaming they arrive as the model wrote them. The stored text therefore depends on whether the app streamed.
- **Arguments go back exactly as sent**, so here their spacing and escapes do reach the model.
- **Several thoughts in one answer** are joined with a line break without streaming, and with nothing between them with it.
- **The date is in every prompt**, so the cache should miss after midnight (**Likely**). The server setting `VLLM_SYSTEM_START_DATE` fixes it. A request cannot.
- **Built-in tools.** `browser` and `python` are configured on the server and used through the Responses API. In Chat Completions, a call the model makes to one of them is left out of the answer.
- Reasoning effort `none` is an error.

### New: Mistral, thoughts as chunks and a rule on IDs

- **At Mistral's own API** `content` is a plain string without reasoning, and with it a list of `thinking` and `text` chunks. **Verified** in its documentation, which says to send the whole message back. An app needs a second way to read and build an answer. The records can hold it: a chunk becomes a thought or a message.
- **IDs.** Mistral's published library accepts only nine letters and digits for tokenizers before version 13, and any non-empty ID after. The current models use 13 and 15. vLLM still cuts longer IDs to their last nine characters. IDs are not in the prompt for these versions, and it did no harm when tried (**Verified** for Ministral 3, see [Tried](#tried)). Whether Mistral's API takes a 13-character ID is **Unknown**.
- **Ministral 3 Reasoning** has its instruction to think in a file, `SYSTEM_PROMPT.txt`, which the app is expected to send. Without it, or with another system message, it did not think (**Verified**, see [Tried](#tried)). Its chat template puts the instruction in when there is no system message, but Mistral's own tokenizer, which vLLM is told to use, does not.

### New: text beside a call is dropped, and citations

- **Cohere, Muse Glimmer 1.0, and Beam** leave out the text of a message that has calls. The record keeps it, but the model does not see it again.
- **Cohere's citations** tie a stretch of the answer to a document or a tool result. vLLM returns them through its Cohere endpoint, not in plain Chat Completions. **Verified** in source. samsin's records have no place made for them. An app that uses Chat Completions never meets them.

### Small things worth knowing

- **Phi-4-mini, SmolLM3, and Olmo 3 Think leave earlier calls out of the prompt**, and all but SmolLM3 the tools too, if used with their own templates. vLLM has a separate template for some models. They are poor choices for a test.
- **A `developer` message is dropped without an error** by Bienenelfe, GLM, Cohere, and Aion, and refused by Qwen3.5 and Inkling. samsin should send its instructions as `system`.
- **Fixed text at the start** (Cohere, MiniMax, Beam, Bienenelfe) does not change between requests, so it does not hurt the cache.

## Where each can be reached

### Hetzner

**Verified** on its documentation and product page. Prices are euros per million tokens, without VAT.

| Model | Input | Cached | Output | Tested |
|---|---|---|---|---|
| `Qwen/Qwen4-35B-A3B` | 0.055 | 0.010 | 0.33 | yes |
| `zai-org/GLM-5.3-Flash` | 0.10 | 0.025 | 0.40 | yes |
| `zai-org/GLM-5.3` | 0.63 | 0.158 | 2.52 | no; same template behaviour as Flash |
| `Aleph-Alpha/Bienenelfe-1` | 0.07 | 0.018 | 0.28 | no |

BGE M3 is for embeddings. Unknown fields in a request are ignored without an error, and so are OpenAI's built-in tools. Whether Hetzner keeps Bienenelfe's earlier thoughts is **Unknown**.

### On our own vLLM 0.35.0, one GPU

All the models here are in vLLM 0.35.0's list of architectures. That they fit is **Likely**, from the size of their weights.

| Model | Weights | GPU | Parsers |
|---|---|---|---|
| `openai/gpt-oss-20b` | 13.8 GB | L40S | `--tool-call-parser openai --reasoning-parser openai_gptoss` |
| `mistralai/Ministral-3-14B-Reasoning-2512` | 27.9 GB | L40S | `mistral` for both, with `--tokenizer-mode mistral --config-format mistral --load-format mistral` |
| `mistralai/Ministral-3-3B-Reasoning-2512` | 7.7 GB | L40S | the same |
| `CohereLabs/North-Mini-Code-1.0-w4a16` | 19.3 GB | L40S | `cohere_command4` for both, and the package `cohere_melody` |
| `ibm-granite/granite-4.2-3b` | 7.3 GB | L40S | `granite_toolcall_parser`, `granite_thinking_parser` |
| `nvidia/NVIDIA-Nemotron-3.5-Bolt-E2B-BF16` | 10.2 GB | L40S | `gemma4` for both |
| `meta-models/Muse-Glimmer-30B` | 59.6 GB | A100 80 GB | `muse` for both; `muse_glimmer` spoils string arguments, see below |

All need `--enable-auto-tool-choice`. At Modal an L40S costs 1.99 US dollars an hour and an A100 with 80 GB 2.69, by the earlier notes.

**These do not fit that setup:**

- **Kimi Linear** is 98 GB, too large for one A100.
- **NemoChonk Nano** is 63 GB, but its card asks for Mistral's own fork of vLLM.
- **Aion** and **Bienenelfe 1.1 and Mini** are not in 0.35.0's list.
- **DeepSeek, Kimi K2 and K3, Ergo, Hy4, MiniMax, and Beam** need several GPUs.

### Hosted

Hosts are **Verified** as listed by Hugging Face. Prices are **Verified** on the provider's page, in US dollars per million tokens, input, cached, and output.

| Model | Where | Price |
|---|---|---|
| gpt-oss-20b | DeepInfra; also Amazon Bedrock, CoreWeave, Parasail | 0.03, 0.015, 0.14 |
| DeepSeek V4.1 Flash | DeepSeek, as `deepseek-flash`; also DeepInfra, Fireworks, Cloudflare, and others | 0.30, 0.006, 1.20; half outside peak hours |
| Kimi K2.6 | DeepInfra; also CoreWeave, DigitalOcean, Parasail | 0.75, 0.15, 3.50 |
| Mistral 5 Nano (NemoChonk) | Mistral | 0.105, 0.0125, 0.30 |
| Mistral Large 4 | Mistral | 0.70, 0.07, 2.10 |
| Ministral 3 3B | Mistral | 0.10, none given, 0.10 |
| Kimi K3.1 Pro | DeepInfra, Fireworks, Baseten, Nebius, and others | not looked up |
| Command A+ | Cohere | not looked up |
| Nemotron 3.5 Lightning | DeepInfra, Fireworks, CoreWeave | not looked up |
| Granite 4.2 8B | CoreWeave | not looked up |

## Proposed short list

These are options, not a decision. The first four each show something nothing tested so far has shown.

**A. gpt-oss-20b on our own vLLM, L40S.** Channels, one call at a time, the date, and the only model whose arguments reach it exactly as sent.
- *It would show:* whether the text and thought really change places, what that does to the cache, and whether streamed and unstreamed arguments differ.
- *Why our own:* at a host we could not see the prompt. It is also the only one of the first four on Modal's credits.

**B. DeepSeek V4.1 Flash at DeepSeek's API.** The one provider found that refuses missing plain reasoning.
- *It would show:* whether a conversation begun with Claude or Gemini can continue there, and what must be sent in place of a missing thought.
- *Why there:* the rule is the API's, not the model's. It needs a new account.

**C. Kimi K2.6 at DeepInfra.** The one shape that conflicts with a rule in the spec.
- *It would show:* whether Kimi still calls the right tools when the history has samsin's IDs, against IDs rebuilt from the stored name.
- *Against:* it is an older model, and K3 fixed this. If the host renames IDs, the test shows nothing. It needs a new account.
- *Without a test:* the finding is firm enough from the template to decide on the spec's wording.

**D. Mistral 5 Nano at Mistral's API.** Thoughts as chunks in `content` (**Likely** for this model: the documentation's examples use Mistral Large 4).
- *It would show:* whether a 13-character ID is accepted, and that chunks can be stored and rebuilt.
- *Against:* it is a preview, a week old. Mistral Large 4 is the settled choice at seven times the price, still small for a test. It needs a new account.
- *Alternative:* Ministral 3 Reasoning on an L40S runs on Modal's credits, but vLLM hides the chunks, and most of the ID rule.

**E. Text beside a call dropped: Glimmer 1.0 or North Mini Code.** One is enough.
- *Muse Glimmer 1.0, on an A100.* It adds the format in which every message has a recipient, which leads to Glimmer 1.5, and represents Meta.
- *North Mini Code in 4 bits, on an L40S.* It is cheaper by 0.70 dollars an hour, and adds replaced IDs and, through another endpoint, citations. It needs an extra package.
- With A done, Glimmer 1.0 adds less, since gpt-oss covers messages in channels. For breadth of makers it is still the stronger one.

**F. Bienenelfe 1 at Hetzner.** No new shape is expected, but the key exists and it costs cents. It would show a host's treatment of a model whose template drops thoughts, and adds a European maker.

**If few are wanted:** A and B cover the most new ground. F costs almost nothing beside them. Granite, Nemotron, LFM3, and the other large models can wait, since each matches a shape already tested.

## Tried

From the short list above Markus chose three: Muse Glimmer 1.0 (from E), DeepSeek (B), and Mistral (D). Muse Glimmer 1.5 came the day after. He then preferred models at Modal to new accounts at DeepSeek and Mistral. **Verified** here means measured on 2026-12-23, or on the date given, against the running model, with the number of runs. The requests were made as samsin makes them: from stored parts, with record keys as call IDs. There was no system message, but where one is named.

### Muse Glimmer 1.0 on our own vLLM

`meta-models/Muse-Glimmer-30B`, unquantized, on vLLM 0.35.0 with an A100 of 80 GB. The server is in [experiments/modal](../../experiments/modal). In the prototype it is `modal:meta-models/Muse-Glimmer-30B`.

**It differs in one way that matters: it is not shown a text it said beside a tool call.** The records hold everything as they are. One rule for building a request was added.

**Text beside a call**

- **There is no `commentary` message. Verified**, 22 answers that were asked to say something and then call a tool. The model addressed the text to `user`, as it does an answer, and ended it with "end of message" instead of "end of turn".
- **It comes back as ordinary `content` next to `tool_calls`. Verified**, 8 of the 22. Samsin stores a thought, a message, and a call, in that order, and nothing is lost.
- **In 11 of the 22 the model stopped after the text** and made no call. The answer is then a promise, and the person has to ask again. That is the model, not the format.
- **In 3 of the 22 the model wrote the call inside the text.** The server then finds no call, and the text the app gets has the call's markup in it. The record holds what was received, but no tool runs. An app can only show it.
- **Sent back in the same message, the text is dropped. Verified** in the rendered prompt and by asking: a colour named only in such a text was "unknown" in 22 of 22 answers. Inkling 2 Mini named it in 6 of 6.
- **Sent back in a message of its own before the call, it is seen. Verified**: the colour was right in 14 of 14 answers with a thought in the history. Without any thought in the history the model often did not think, and was right in 4 of 8. The model went on from the tool's result as before, 6 of 6. Samsin now does this for Glimmer.

**Arguments that look like numbers**

- **With vLLM's parser `muse_glimmer` a string argument changes. Verified**, 3 runs for each value. Asked to save the text `79110`, the arguments came back as `{"text": 79110}`. `1.50` became `1.5`, `1e5` became `100000.0`, ` 42 ` became `42`, `null` and `true` lost their quotes, and `{"a": 1}` became an object. `NaN` became `{"text": NaN}`, which is not JSON at all. `007` survived.
- **With the parser `muse`, also in 0.35.0, all eleven values came back as strings. Verified**, 3 runs each. Inkling's parser had them right too, 3 runs each. Our server uses `muse`.
- **Why it matters.** The change is made by the server before samsin sees the answer. The record then holds, byte for byte, something the model did not write. Nothing in the records can tell.

**Calls and IDs**

- **Two calls in one answer work. Verified**: 6 of 6 when the system prompt said that it is possible, 4 of 6 without. Told only to read two pages "at once if you can", it made one call at a time, 3 of 3.
- **The call's ID is not in the prompt. Verified**: other IDs give the same prompt and the same cache read, 3 of 3. So do arguments with other spacing, 3 of 3.

**The cache**

- **A follow-up reads up to the end of the last prompt**, in blocks of 64 tokens, and not the last answer. **Verified**, 3 conversations and 5 returns to Glimmer in each of two runs of the prototype's live test.
- **What breaks it near the start of the prompt**: tools in another order, another reasoning strength, and another date. **Verified**, 3 runs each, which read at most 448 of 1,586 tokens. Without the earlier reasoning it is read up to the first thought.
- **The date is in the prompt if there is no system message. Verified.** Samsin sends none, so the first request after midnight reads nothing. With a system message the date had no effect on the cache.

**Reasoning**

- **Earlier thoughts are in the prompt, those of finished turns too. Verified** in the rendered prompt.
- **`reasoning_effort` does nothing. Verified** in the prompt, which said "Reasoning strength: high" all the same. The template reads `reasoning_strength` from `chat_template_kwargs`. The server gives no error. Samsin sends Glimmer no effort.
- **It can skip its reasoning. Verified**: after a short history without any thought it answered an easy question without thinking in 14 of 17 tries. With a thought in the history it always thought, 16 of 16, and for a puzzle too, 24 of 24. **Corrected on 2026-12-24**: for the second puzzle of the live tests, after Claude, GPT, or Gemini, it did not think in 7 of 26 tries, and answered right all the same. The live tests no longer ask for a thought there. So a conversation begun with Claude or GPT, whose thoughts are left out, can get fewer thoughts from Glimmer.
- **Another model's thought is used as its own. Verified**: a harbour named only in a made-up thought was given in 5 of 6 answers, and never without the thought, 6 of 6.
- **Left out in the middle of a turn, nothing is refused. Verified**, and the answer was right in 8 of 8, as it was with its own reasoning and with another model's. Inkling did the same.
- **A thought with nothing after it gets an empty answer behind it in the prompt. Verified** in the rendered prompt. It would take an answer that is only a thought.

**Images and cut-off answers.** An image from the person was seen in 3 of 3 answers. A cut-off answer ends with `length`, with the thought in its own field, 3 of 3.

**In the prototype's tests it passed everything. Verified**, three runs: ten pairs, six pairs with an image, and the restart. It is a full member of them.

### Muse Glimmer 1.5 on our own vLLM

`meta-models/Muse-Glimmer-1.5-30B`, unquantized, on a nightly build of vLLM of 2026-12-24 with an A100 of 80 GB, and with the `muse` parsers. Measured on 2026-12-24, with an effort of `low` as the prototype sends, but where another is named. In the prototype it is `modal:meta-models/Muse-Glimmer-1.5-30B`.

**The records hold what the server gives as they are, and it needs no code of its own.** It is sent what most models are sent. What the server leaves out is under "Text beside a call". But the exception that Glimmer 1.0 needs, a text before a call in a message of its own, does harm here.

**Text beside a call**

- **It says something beside nearly every first call. Verified**: in 87 of 91 answers with calls to ordinary questions that did not ask for it, at the efforts `low` and `xhigh`, and in 36 of 36 where it was asked to. In none of these did it stop after the remark. 1.0 did in 11 of 22.
- **It comes back as `content` beside `tool_calls`**, with the thought in `reasoning`. **Verified**, the same answers. vLLM 0.35.0 does the same, 36 of 36.
- **Sent back in the same message it is a remark**, addressed to `commentary`. **Verified** in the rendered prompt. Asked about it later, the model named the colour in it in 16 of 16 answers, with and without a thought in the history.
- **Sent as a message of its own, as for 1.0, it is an answer to `user` that ended the turn. Verified** in the rendered prompt. The model sees it just as well, 16 of 16. But after three such turns it stopped after its next remark in 8 of 20 tries, with no call, and once more it called a tool after an answer to `user`. With the same history in one message each it stopped in 0 of 20.
- **A remark between two calls is lost by the server. Verified**, 16 of 16. Told to say which page it reads before each of two calls, the model wrote remark, call, remark, call. The response had both calls and only the first remark, with no error. Streamed, all four came, in their order, 8 of 8. It did not happen in the 91 answers to ordinary questions. The prototype does not stream, so its records then lack the second remark, and nothing in them can tell.
- **Two remarks in a row come back as one text with nothing between them**, "…as requested.My conclusion is…". **Verified**, on the nightly build.
- **The order of a thought and a remark can be lost.** The model can write thought, remark, thought, remark, call. The response has one `reasoning` and one `content`, so the records have the whole thought first. **Verified**, in 3 of 72 answers, each to a question that asked for remarks. Streamed, the order is there, **Verified** in 2 answers.

**Calls and results**

- **Several calls in one answer work without being told. Verified**: 50 of 50 questions that needed two to four.
- **Two calls to the same tool are told apart by order alone. Verified**: with the two results swapped, each still with its right ID, the model gave the wrong page's boat in 6 of 6 answers. In the order of the calls it was right in 6 of 6.
- **That is not only Glimmer. Verified**, 10 answers each through the prototype's client, with the results stored in the other order: GPT-6 Luna, GPT-6.2 Sol, and Inkling 2 Mini gave the wrong page's boat in 10 of 10. For the two from OpenAI it was the same with IDs that look like OpenAI's own. Claude Haiku 5.5, Claude Sonnet 5.6, Gemini Helium, Qwen4 35B, and DeepSeek V4.1 Flash were right in 10 of 10. In the order of the calls all eight were right, 10 of 10. The first three get the ID and go by the order all the same.
- **So the prototype now sends results in the order of their calls**, to every model. It also runs the calls in their order and writes the results so, but the spec does not say that an app must, and the example records in `examples/` have the later call's result first.
- **The call's ID is not in the prompt. Verified**: other IDs give the same cache read, 3 of 3. So do arguments with other spacing, 3 of 3.
- **Strings that look like numbers stay strings. Verified** with the eleven values that were tried on 1.0, 3 runs each. A string with the format's own closing tag in it is cut at the tag, 3 of 3.

**The date and the cache**

- **Today's date is always near the start of the prompt**, before the tools, with or without a system message. **Verified** in the rendered prompt, and the model knew it, 3 of 3.
- **Another date means that nothing is read from the cache. Verified**, 3 of 3. So the first request after midnight reads nothing, though its bytes are the same. The server puts in its own date, so a request rebuilt from the records on another day has another prompt.
- **The request can set the date**, with `"chat_template_kwargs": {"current_date": "2026-12-20"}`. **Verified**, 3 of 3. An empty one leaves the date out. The prompt is then the same on every day, and the model answers that it does not know the date, 3 of 3. The prototype sets nothing.
- **A follow-up reads up to the end of the last prompt**, and not the last answer, 9 of 9, as with 1.0. **Verified**. The rebuilt prompt was the same, token for token, as what the model had been given and had written, 4 of 4. So that is the server, and not the records.
- **Tools in another order and another effort break it near the start. Verified**, 3 of 3 each: at most 704 of about 1,830 tokens were read. Without the earlier thoughts it read 1,600 of about 1,790, and so not past the first thought (**Likely**, from the lengths).

**Reasoning**

- **`reasoning_effort` works. Verified** in the prompt: `low`, `medium`, `high`, and `xhigh` become a strength of 8, 32, 256, and 512. With none sent it is `xhigh`. Any other, `none`, `minimal`, and `max` too, is refused with a 400. The prototype sends `low`.
- **It always thought. Verified**, 48 of 48: with thoughts in the history, with none, and with no history. 1.0 often did not without one.
- **Another model's thought is used as its own. Verified**: a number named only in a made-up thought was given in 8 of 8 answers, and never without it. It is also wary: of a harbour in a made-up thought that had nothing to do with the talk, it said that it did not know, 12 of 12. Its reasoning called it a trap in the two answers whose reasoning was read.
- **Left out in the middle of a turn, nothing is refused. Verified**, and the next call was right, 6 of 6.
- **The server takes a thought as `reasoning`, and ignores `reasoning_content` without an error. Verified** in the rendered prompt.
- **A thought with nothing after it stays as it is**, without the empty answer that 1.0 gets. **Verified** in the rendered prompt.

**Text that is changed.** The template puts a space into `<|`, `<image>`, and `<video>` in any text. **Verified** in the rendered prompt. The records and the request hold the text as it was.

**Images**

- **They are seen rightly on the nightly build. Verified**: the harbour in 36 of 36 answers, the places of six discs in 12 of 12, and 48 grids of letters.
- **vLLM 0.35.0 ignores the setting that 1.5 has for the place of an image's parts**, `use_ij_pos_encoding`. **Verified** in the source: it swaps height and width in one of the two ways it encodes a place, as 1.0 needs. It gives no error.
- **No image was misread because of it. Verified**, with the same images and as many answers: the harbour, the grids, and the discs, of which one was placed 0.08 of the picture off instead of at most 0.03. A harder image may show it. So a test that asks what is in an image would not notice a server without the setting.
- **On both, some answers ended after a few rows of a grid**, 4 of 48 on the nightly and 4 of 48 on 0.35.0. The thoughts had read the whole grid right. That is the model.
- **0.35.0 does not start on this GPU with the flags of our server. Verified**, several starts: "No available memory for the cache blocks". It starts with `--limit-mm-per-prompt '{"video": 0}'`.

**Cut-off answers** end with `length`, 9 of 9, also within a call, which is then left out of the response.

**In the prototype's tests it passed everything. Verified**, two runs: twelve pairs, two of them with 1.0, six pairs with an image, the restart, and the smaller ones, 23 cases in each run and none in a second attempt. It is a full member of them.

### Ministral 3 Reasoning on our own vLLM

**Taken out of the prototype on 2026-12-24, and its server at Modal is removed.** Markus decided it: the small Ministral 3 models are probably not representative of open-weight models. They skip tool calls, begin calls by mistake, and think in circles, which made the runs with real models unreliable and expensive. All that was measured stays below. What it says of the server, the client, and the live tests was so until that day. The deployment file, `experiments/modal/mistral_ministral3.py`, is in git at commit `e1909fd`, as is what the client did for this model.

Two sizes were tried, both Apache 2.0 and unquantized, on vLLM 0.35.0 with an L40S and Mistral's own tokenizer: `mistralai/Ministral-3-3B-Reasoning-2512`, 7.7 GB, and then `mistralai/Ministral-3-14B-Reasoning-2512`, 28 GB. They share the system message and the format, and the server treats them alike. The server had the 14B last, in the prototype as `modal:mistralai/Ministral-3-14B-Reasoning-2512`. Where two counts are given, the first is the 3B's and the second the 14B's.

**It differs in one way that matters: it thinks only if a system message tells it to.** The records hold everything as they are. Two rules for building a request were added for it, 17 and 18. The other expected difference, the IDs, does no harm. **Neither size is reliable enough to be in every live test.**

**The system message**

- **Without one it does not think. Verified**: 0 of 14 and 0 of 14 first answers had a thought, with and without tools. With "You are helpful." it was 0 of 12 and 0 of 12.
- **With the one that Mistral publishes beside the weights it does. Verified**: 130 of 130 and 180 of 180 first answers, with the example thought sent as a chunk of type `thinking`. As plain text with `[THINK]` in it, 11 of 12 each.
- **With it, the model calls tools less often. Verified**: asked for two calls at once, it made none in 8 of 30 and 14 of 30 answers. Without it, or with "You are helpful.", it made both in 13 of 13 and 13 of 13.
- **There is no setting for it.** Every `reasoning_effort`, `none` too, is refused with a 400. **Verified**, once for each of four values with each size.
- **Samsin sent Mistral's message to this model, word for word, in every request, and did not store it.** The spec has since settled it so for any model that needs such a message from its maker. (Since 2026-12-25 it says only that the message is not stored; that it is sent word for word is the prototype's rule 17.) No model in the prototype needs one now, as rule 17 in `llm/llm.go` says. All apps have to do the same: one that sent another message, or none, would get no thoughts and lose the whole cache: 0 tokens read of about 1,690, 3 of 3.

**Calls and IDs**

- **vLLM cuts an ID to its last nine characters, and the result still belongs to its call. Verified**: two results sent in the wrong order were put in the order of their calls in the prompt.
- **The model sees no ID. Verified** in the rendered prompt. Other IDs give the same prompt and the same cache read, 3 of 3.
- **Two calls whose IDs end in the same nine characters are refused. Verified**, once with each size: 400, "Duplicate tool call id". Record keys cannot do that within one answer. They are times in microseconds, and the last nine characters come round again only after about nine and a half hours.
- **A message by the assistant between a call and its result is refused. Verified**, twice with each size: 400, "Not the same number of function calls and responses". A model can say something after a call in the same answer. Samsin put that before the call for this model (rule 18), and the model saw it, 3 of 3.
- **Two calls in one answer work. Verified**: 21 of 30 and 14 of 30 when asked for two at once. In 8 and 14 it made none, and in 1 and 2 it made one.
- **String arguments stay strings. Verified**: eleven values that look like something else, 3 runs each. There was a call in 25 and 32 of the 33 answers, and never did a string become a number, a boolean, or an object. The model often copied more or less than the value, which is the model.

**Text, reasoning, and the cache**

- **A thought comes back in a field of its own, `reasoning`, as from the other models on vLLM. Verified.** The chunks of Mistral's own API are not seen.
- **All earlier thoughts are in the prompt**, those of finished turns too, and a text beside a call. **Verified** in the rendered prompt. A text and a call sent as two messages give the same prompt as one.
- **Another model's thought is used as its own. Verified**: a code named only in a made-up thought was given in 24 of 24 and 24 of 24 answers.
- **Reasoning left out, or empty, is not refused. Verified**, 3 of 3 in each of eight cases: left out or empty, in the middle of a turn or after it, with or without tools. In the middle of a turn the 3B was right in 18 of 18, with it and without.
- **A follow-up reads the last answer too, and not only the last prompt. Verified**, 8 of 8 and 8 of 8: the answer sent back gave exactly the tokens that the model had written. Glimmer's did not.
- **What breaks the cache at the start**: tools in another order, and another system message. **Verified**, 3 runs each. Without the earlier reasoning it is read up to the first thought. There is no date in the prompt.
- **A cut-off answer** ends with `length`, with the thought in its own field, 3 of 3. **An image** from the person was seen: a plain red one in 3 of 3 and 2 of 3 answers, and a plain green one in 0 of 3 and 2 of 3. In the prototype's tests with a picture of a harbour both were right every time.

**In the prototype's tests the format holds, and both sizes are too unreliable. Verified**, three runs of each size against the same five models as the others:

| Check | 3B | 14B |
|---|---|---|
| Another model goes on, and the first one after it: ten pairs | 22 of 30 | 21 of 30 |
| Another model sees the image: six pairs | 18 of 18 | 18 of 18 |
| The same requests after a restart | 1 of 3 | 0 of 3 |
| A text beside a call is seen, by asking for it | 0 of 3 | 3 of 3 |

- **The 3B** did not give the calculator the right numbers, or did not call it, in 4 of its 8 failures of the first check. In the other 4 it did not give what was asked from the conversation. The text beside a call is in its prompt, but it found it in only 11 of 24 further answers, and in 16 of 24 when the text was sent as a message of its own.
- **The 14B reads a conversation well, and often does not call a tool.** As the second model it passed 14 of 15. As the first it passed 7 of 15: in 7 the calculator was not called with the right numbers, and in 1 there was no answer within the ten minutes that the prototype waits. The restart check failed twice because there were too few calls to check, and once for the ten minutes. The text beside a call was found in 24 of 24 further answers.
- **It is slow.** On 2026-12-24 one answer alone was written at 25.5 to 27.9 tokens a second, and one among up to 24 at 22 to 23. It often wrote 4,000 to 10,000 tokens of thought for the puzzles in the test, at 18 to 25 tokens a second. The temperature of 0.7 that Mistral recommends made it worse: 9 of 12 puzzles were not done after 6,000 tokens, against 4 of 12 at the server's 1.0.
- **No failure came from the records or from the form of a request.** When a model did its part, all checks passed: the IDs, the same start of the conversation byte for byte, and the cache.

So the 14B was only in the live tests that do not need it to call a tool: an image, a text beside a call, and a thought in the prompt.

**Answers that do not end, measured on 2026-12-24.** The live test for a thought in the prompt failed once: no answer within the ten minutes that the client waits. The server had started, and wrote at 25.5 to 27.9 tokens a second all that time, about 16,000 tokens. The very requests of the live tests were then sent again, many times each. There are two causes, and both are the model.

- **It begins a call by mistake, and thinks where the tool's name should be. Verified**: in 25 of 150 answers to the request that failed, the first token was `[TOOL_CALLS]` and not `[THINK]`, and then came the thinking, as plain text. None of the 25 had ended after 600 tokens. The server's parser takes all of it as the name of a tool, and streams nothing. The model gives that first token a probability of 0.14 for this request, 0.008 for the same one with a long thought, 0.003 for a later question about an image, and next to nothing for a first question, with tools or without.
- **With `"strict": true` on each tool this does not happen. Verified**: vLLM then allows only the names and arguments of the tools on offer. For the same request, 85 of 550 answers still began with a call, and every one was a real call that ended. The prompt is the same with and without it, token for token, and so is the cache. The model still calls a tool that nobody asked for.
- **It thinks in circles. Verified**: with `strict`, 3 of 400 answers to that request and 1 of 150 to the one about an image had not ended after 4,000 tokens, and none of 450 to three others. One repeated "Okay." without end, and others said again and again that they were about to answer. Two answers in an earlier run, without `strict`, came to 16,000 tokens, after 702 and 706 seconds.
- **The server stops neither by itself.** It takes `thinking_token_budget`, and ignored it without an error as it is deployed. **Verified**, once. It also has `repetition_detection`, which was not tried, and would not find thinking that goes on in new words.

Samsin then sent `strict` to this model, and a limit of 10,000 tokens instead of 16,000, which the server could write in ten minutes. An answer that reached it was cut off, and the program asks again after any such answer.

The model also misses what is in front of it now and then: in the same runs it said that it had not been told a colour, which was in the text beside a call, in 5 of 150 answers, and once in 150 that it saw no image. The live tests now ask up to three times.

**The live tests with it after that. Verified**: ten runs of its nine cases, and six of the whole suite, 144 of 144. No answer was cut off in them, and none needed a second attempt.

### DeepSeek V4.1 Flash 1214, hosted by Modal

`deepseek-ai/DeepSeek-V4.1-Flash-1214`. Its weights are published under the MIT license, but they are 510 GB, and no single GPU at Modal holds them. vLLM's recipe asks for two B200 or four H200, about 15 or 20 US dollars an hour. So it was tried at Modal's own hosted endpoint, which is paid per token: 0.25 US dollars per million in, 0.005 cached, and 1.00 out. In the prototype it is `modal:deepseek-ai/DeepSeek-V4.1-Flash-1214`.

**It differs in one way that matters: thoughts have another name, and under the usual one they are ignored without an error.** The records hold everything as they are. Rule 18 was added for it and Ministral 3. Nothing here refuses a request for missing reasoning.

**Reasoning**

- **A thought comes back as `reasoning_content`, and only goes back as `reasoning_content`. Verified**, 3 runs in each of four cases. A long thought sent as `reasoning`, the name that vLLM uses, gave a prompt of 437 tokens, the same as without it. As `reasoning_content` it gave 609. An app that has the name wrong loses every thought and is told nothing. A live test compares the two sizes for Qwen4, Inkling 2 Mini, Glimmer, and this one.
- **Earlier reasoning is not required. Verified**: left out, empty, or `null`, with and without tools, in the middle of a turn and after it, 3 of 3 in each of twelve cases. All 36 answers were right.
- **A conversation begun with another model goes on. Verified**, 15 of 15, after Haiku 5.5, Luna, Helium, Qwen4, and Inkling 2 Mini. The first three have no reasoning that could be sent.
- **With tools, all earlier reasoning is in the prompt. Without tools, none of it is**, not even in the middle of a turn. **Verified** by the size of the prompt. Samsin always offers tools. An app that stops offering them changes the prompt from the first thought on.
- **Another model's thought reaches the model, which does not always trust it. Verified**: a code named only in a made-up thought was given in 4 of 8 answers, and in 0 of 8 without the thought. When the question allowed "unknown" as an answer, it was 0 of 6.

**The prompt.** It cannot be seen, but its size is reported. For nine made-up requests it was exactly what DeepSeek's published encoder gives. **Verified.** So nothing is added, such as a date, and the encoder shows the rest (**Likely**): call IDs are not in the prompt, and a text beside a call is.

**Calls**

- **Made-up IDs of 13 characters are taken. Verified** in every request. Results in the wrong order still belonged to their calls, 3 of 3.
- **A call without its result is refused with a 400, and so is a message by the assistant between the two. Verified**, 3 of 3 each. Samsin now puts a text that came after a call before it (rule 18), and the model saw it, 3 of 3.
- Two calls at once: 6 of 6. A text and a call in one answer: 6 of 6, and the text was seen again, 6 of 6. String arguments that look like numbers: 33 of 33 unchanged. **Verified.**

**The cache**

- **It is read in blocks of 256 tokens, and often missed. Verified**: 35 of 48 follow-ups read it, and 12 of 15 returns in the prototype's test. The same request sent again at once read nothing, 6 of 6. There are probably several servers behind the address (**Likely**).
- **Modal's header `Modal-Routing-Affinity-Key` made no difference**: 18 of 24 with it, 17 of 24 without. Samsin does not send it.
- What is written to the cache is not reported.

**Images** were seen in 6 of 6 answers, and a cut-off answer ends with `length`, 3 of 3. `reasoning_effort` takes `none`, which turns reasoning off, `low`, `medium`, `high`, and `max`.

**In the prototype's tests it passed everything. Verified**, three runs: ten pairs, six pairs with an image, the restart, and the text beside a call. It is a full member of them, but for the cache, which is not checked, as at Hetzner.

**What a hosted endpoint cannot show, compared with a server of ours**

- The prompt itself, and what the model wrote before the server took it apart. A fault like that of `muse_glimmer` could only be seen by its effects.
- What serves the model. The answer has fields that SGLang uses (**Likely**), and no version is given.
- That it stays the same. A server, a parser, or the weights can change without notice, and nothing can be pinned.
- What DeepSeek's own API does, see the next section.

### Not tried: the providers' own APIs

Nothing was sent to DeepSeek's or Mistral's API, since there is no account at either. What this note says about them is from their documentation, and stays unverified:

- **DeepSeek**: that a request with tools gets a 400 without the earlier `reasoning_content`, and whether an empty one, or a conversation begun at another provider, is taken. Modal's endpoint takes all of these, so if DeepSeek refuses them, it is a rule of its API, and not of the model.
- **Mistral**: that thoughts come as chunks in `content`. Its API description also has an optional `signature` on a thought, "to replay some reasoning blocks across turns", which would be opaque data in the spec's sense. Whether a 13-character ID is taken is unknown.

## Unknown

- Whether DeepSeek's own API accepts an empty `reasoning_content`, or turns by other providers without one.
- Whether hosts rename Kimi K2's IDs.
- Whether Mistral's API still insists on nine characters.
- Whether gpt-oss often writes text beside a call. The reordering matters only then.
- What Hetzner does with Bienenelfe's earlier thoughts.
- How hosts other than our own vLLM treat gpt-oss's text, order, and date.
- The template of Apertus 1.5, which is behind a form. That of the 2025 version puts calls and results inside one assistant message and takes thoughts only in a format of its own.

## Sources

All fetched on 2026-12-23. Pages marked * were read through a tool that summarizes them.

**Models.** Cards, templates, encoders, and file sizes at `https://huggingface.co/<name>`, for the names in the tables. Read closely:

- https://huggingface.co/openai/gpt-oss-20b
- https://huggingface.co/deepseek-ai/DeepSeek-V4.1-Flash-1214 (`encoding/README.md`)
- https://huggingface.co/moonshotai/Kimi-K2.6 and https://huggingface.co/moonshotai/Kimi-K3.1-Pro (`encoding_k3.py`)
- https://huggingface.co/moonshotai/Kimi-K2-Instruct/blob/main/docs/tool_call_guidance.md
- https://huggingface.co/mistralai/NemoChonk-Nano-95B-A7B-Preview and https://huggingface.co/mistralai/Ministral-3-14B-Reasoning-2512
- https://huggingface.co/CohereLabs/North-Mini-Code-1.0
- https://huggingface.co/Aleph-Alpha/Bienenelfe-1
- https://huggingface.co/Qwen/Qwen4-35B-A3B (`encoding_qwen4.py`)
- https://huggingface.co/microsoft/Aion-1.0-Instruct-2.3B

**Servers**

- vLLM 0.35.0: https://github.com/vllm-project/vllm/tree/v0.35.0. For gpt-oss, `vllm/parser/harmony.py` and `vllm/entrypoints/openai/parser/harmony_utils.py`. For Mistral, `vllm/tokenizers/mistral.py`. For Cohere, `vllm/renderers/cohere.py` and `vllm/parser/cohere_command.py`. Also `docs/features/tool_calling.md`, `docs/features/reasoning_outputs.md`, and `docs/usage/security.md`
- mistral-common, `main` and `v1.13.0`: https://github.com/mistralai/mistral-common
- https://vllm.ai/blog/2025-10-28-Kimi-K2-Accuracy *

**Providers**

- https://docs.hetzner.com/ai/inference-api/models/models-and-licences *
- https://docs.hetzner.com/ai/inference-api/api-usage/compatibility *
- https://www.hetzner.com/ai/inference-api/
- https://api-docs.deepseek.com/guides/thinking_mode
- https://api-docs.deepseek.com/quick_start/pricing *
- https://docs.mistral.ai/capabilities/reasoning
- https://docs.mistral.ai/inference/pricing *
- https://deepinfra.com/openai/gpt-oss-20b * and https://deepinfra.com/moonshotai/Kimi-K2.6 *
