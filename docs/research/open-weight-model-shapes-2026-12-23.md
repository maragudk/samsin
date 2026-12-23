# Open-weight models by shape

Markus asked on 2026-12-23 for "a broad open weight representation to see if they differ from our perspective". This note compares the current open-weight chat models by how their answers map onto stored records and back into a request. How well they perform is left out. No model was run and no request was sent to one.

**How it was done.** About 70 models' metadata, cards, and chat templates were downloaded from Hugging Face. The Jinja templates were run on one made-up conversation: a turn with a single call and then two calls at once, an answer, a second question, and an open turn, with a thought in every answer. Kimi K3, Qwen4, and ERNIE have Python encoders instead, which were read and not run. The source of vLLM 0.35.0 was read where a server does more than fill in the template.

**Verified** means read in the publisher's files, a server's source or documentation, or a provider's page, or seen by running a template. **Likely** means inferred, and says from what. **Unknown** means not found. A template shows what a prompt would be, not how a model behaves.

## Summary

Most families match a shape samsin has tested. They either keep all earlier thoughts, as Qwen4 does, or drop those of finished turns, as Gemma 4 does. Five things are new:

1. **Kimi K2.x: the tool's name is only in the call's ID.** Its prompt shows a call as its ID and its arguments. With samsin's own ID the name of the called tool disappears from the prompt. This conflicts with the spec's rule on IDs. Kimi K3 no longer does it.
2. **DeepSeek's own API refuses missing reasoning.** A request with tools gets a 400 if earlier reasoning is not sent back. A turn by a model whose reasoning is opaque has none to send.
3. **gpt-oss: channels, with code of its own in vLLM.** Sent back, a text beside a call moves in front of the thought. Without streaming, vLLM rewrites the arguments. The date is always in the prompt.
4. **Mistral: thoughts inside `content`, as a list, and a rule on IDs.** The list is what Mistral's own API returns. vLLM cuts longer IDs to nine characters.
5. **Cohere and Muse Glimmer 1.0: text beside a call is dropped** when it is sent back. Cohere's models can also return citations.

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

The first four rows are the tested models, and the fifth is Muse Glimmer 1.0 from its own note. The other rows are **Verified** from templates, encoders, or cards unless marked. "Kept" and "dropped" are about the thoughts of finished turns. The thoughts of an open turn are kept by every reasoning model in the table.

| Model | Reasoning | Earlier reasoning | Tool calls | The template adds | Inputs | Other |
|---|---|---|---|---|---|---|
| **Qwen4 35B** (tested) | Own field; can be off | Kept | XML-like; parallel; ID not in prompt | Effort line | Text, image, video | `developer` becomes `system` |
| **GLM 5.3 Flash** (tested) | Own field; cannot be off at Hetzner | Kept | XML-like; parallel; often text beside; ID not in prompt | Effort | Text, image | |
| **Gemma 4 12B, 26B** (tested) | Own field; can be off | Dropped; a server flag keeps those of answers with calls | Own format; parallel; text beside moves behind the result | Nothing seen | Text, image, video; sound on the 12B | |
| **Inkling 2 Mini** (tested) | Own field | Kept | Parallel; ID not in prompt | Effort | Text, image | |
| **Muse Glimmer 1.0** (on paper) | Own field; cannot be off | Kept | XML-like, one message per call; text beside **dropped** | Date, if no system message | Text, image | Messages addressed to a recipient |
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

- **Why it matters.** The spec lets an app send a provider all its reasoning or none. Here "none" fails when tools are on offer.
- A conversation that began with Claude, GPT, or Gemini has no plain reasoning to send. Whether DeepSeek takes such turns, or takes them with an empty `reasoning_content`, is **Unknown**. This is the most useful thing to test.
- The refusal is the API's. The published encoder does not require reasoning, so other hosts are **Likely** to accept its absence.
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
- **IDs.** Mistral's published library accepts only nine letters and digits for tokenizers before version 13, and any non-empty ID after. The current models use 13 and 15. vLLM still cuts longer IDs to their last nine characters. IDs are not in the prompt for these versions, so this should do no harm (**Likely**). Whether Mistral's API takes a 13-character ID is **Unknown**.
- **Ministral 3 Reasoning** has its instruction to think in a file, `SYSTEM_PROMPT.txt`, which the app is expected to send. With samsin's own system prompt it may not think (**Likely**).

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
| `meta-models/Muse-Glimmer-30B` | 59.6 GB | A100 80 GB | `muse_glimmer` for both |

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
- *Alternative:* Ministral 3 Reasoning on an L40S runs on Modal's credits, but vLLM hides both the chunks and the ID rule.

**E. Text beside a call dropped: Glimmer 1.0 or North Mini Code.** One is enough.
- *Muse Glimmer 1.0, on an A100.* It adds the format in which every message has a recipient, which leads to Glimmer 1.5, and represents Meta.
- *North Mini Code in 4 bits, on an L40S.* It is cheaper by 0.70 dollars an hour, and adds replaced IDs and, through another endpoint, citations. It needs an extra package.
- With A done, Glimmer 1.0 adds less, since gpt-oss covers messages in channels. For breadth of makers it is still the stronger one.

**F. Bienenelfe 1 at Hetzner.** No new shape is expected, but the key exists and it costs cents. It would show a host's treatment of a model whose template drops thoughts, and adds a European maker.

**If few are wanted:** A and B cover the most new ground. F costs almost nothing beside them. Granite, Nemotron, LFM3, and the other large models can wait, since each matches a shape already tested.

## Unknown

- Whether DeepSeek accepts an empty `reasoning_content`, or turns by other providers without one.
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
