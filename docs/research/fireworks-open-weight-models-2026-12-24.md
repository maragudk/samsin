# Open-weight models at Fireworks AI

Markus has a key for Fireworks AI. This note says which open-weight models can be tested there without renting a GPU, how its API looks from samsin's side, and which shapes from the [survey of open-weight models](open-weight-model-shapes-2026-12-23.md) it could show.

**How it was done.** Fireworks' public documentation, price page, and model pages were downloaded and read on 2026-12-24. The list of models is the data inside its public model page, 339 entries. No key was used and no model was called. The published chat templates of six candidates were run on a made-up conversation, and the encoder of Kimi K3.1 was read.

**Verified** means read in Fireworks' pages or a publisher's files, or seen by running a template. **Likely** means inferred, and says from what. **Unknown** means not found. Letters in brackets point to the [sources](#sources).

## Summary

1. **The two shapes we most wanted are not there per token.** Kimi K2.6 and K2.7 left serverless on 2026-09-25, and gpt-oss-120b on 2026-11-20. Both need a dedicated deployment, from 8 US dollars an hour for one GPU.
2. **No current Mistral, and nothing by Cohere, IBM, or Aleph Alpha.**
3. **Fireworks can show the prompt.** With `raw_output: true` the answer has the prompt as the model saw it, and the model's text before calls are taken out of it. No other hosted endpoint in our notes does this. It removes the main objection to testing at a host.
4. **What it can show per token:** MiniMax, Kimi K3.1, Nemotron, Hy4, and Muse Spark Open, which are untested, and DeepSeek V4.1 Flash 1214 and Inkling 2 Mini, which we have elsewhere and can compare.
5. **A model costs cents.** By estimate, one run with MiniMax M3.1 Flash, Nemotron 3.5 Lightning, and DeepSeek together is 0.07 to 0.20 US dollars. Kimi K3.1 Pro alone is 0.44 to 1.28.

## 1. The models

### Per token, with tool calls

All **Verified** [list, price], unless marked. The name in a request is `accounts/fireworks/models/` and then the name below. Prices are US dollars per million tokens at the standard tier: input, cached input, output. Context is in tokens.

| Name | Family and size | Price | Reasoning | Images | Context |
|---|---|---|---|---|---|
| `nemotron-lightning-3p5-30b-a3b` | NVIDIA, 33B | 0.05, 0.01, 0.20 | Yes, can be set | No | 262,144 |
| `hy4-flash` | Tencent, 220B | 0.07, 0.003, 0.281 | Yes, by the survey | Yes | 524,288 |
| `minimax-m3p1-flash` | MiniMax, 428B by Fireworks, 221B in our survey | 0.15, 0.015, 0.60 | Always on, low to max | Yes | 1,048,576 |
| `deepseek-v4p1-flash-1214` | DeepSeek, 755B | 0.15, 0.003, 0.60 | Yes, can be off | Yes | 1,048,576 |
| `glm-5p3-flash` | Z.AI, 320B | 0.15, 0.03, 0.50 | Yes, by the survey | Yes | 1,048,576 |
| `inkling-2-mini` | Thinking Machines, 26B | 0.15, 0.015, 0.50 | Yes, by the survey | Yes | 1,048,576 |
| `inkling-2-small` | Thinking Machines, 594B | 0.30, 0.03, 1.00 | Yes (**Likely**, from its template) | Yes | 1,048,576 |
| `deepseek-v4p1-flash`, `deepseek-v4p1-flash-1017` | DeepSeek, 755B, older versions | 0.30, 0.006, 1.20 | Yes, can be off | Yes | 1,048,576 |
| `minimax-m3` | MiniMax, 428B | 0.30, 0.06, 1.20 | The model can decide by itself | No, by the list | 512,000 |
| `nemotron-3-ultra-nvfp4` | NVIDIA, 549B | 0.60, 0.12, 2.40 | Yes | No | 262,144 |
| `muse-spark-open` | Meta, 816B | 1.25, 0.15, 4.25 | Always on, by the [Muse note](muse-open-weight-models-2026-12-23.md) | Yes | 1,048,576 |
| `glm-5p3` | Z.AI, 743B | 1.40, 0.26, 4.40 | Yes, by the survey | No | 1,048,576 |
| `qwen3p8-max` | Qwen, 2.4T | 2.00, 0.25, 6.00 | Yes, can be off | Yes | Not given |
| `kimi-k3p1-pro` | Moonshot, 2.78T | 2.00, 0.20, 10.00 | Yes | Yes | 1,048,576 |
| `kimi-k3` | Moonshot, 2.81T | 3.00, 0.30, 15.00 | Yes, can be off | Yes | 1,048,576 |

**Offered per token, but probably not open weights (Likely):**

- `minimax-m4` (0.80, 0.05, 3.10) and `qwen4-max` (1.50, 0.075, 4.50): their pages at Fireworks link to no weights, and `MiniMaxAI/MiniMax-M4` and `Qwen/Qwen4-Max` could not be opened at Hugging Face.
- `ember-1` (3.00, 0.30, 15.00): Fireworks' own, built on Kimi K3. No link to weights.

Also there: `ultramarine-1-flash`, an add-on to another model, listed without tool calls, and models for embeddings, reranking, and decisions.

**Other names and prices. Verified** [modes, price, spot]. `service_tier: "priority"` costs more. Flex costs half, for DeepSeek and GLM, under names such as `accounts/fireworks/routers/glm-5p3-flash-flex`. Spot costs half, but needs 500 dollars spent or added.

**Models leave fast. Verified** [log]. Fireworks promises at least two weeks' notice. In 2026 it took models off serverless in at least seven rounds. A live test there will need a new model now and then.

### Only on a dedicated deployment

**Verified** as listed, and as not serverless [list, log]:

| Family | Names | Note |
|---|---|---|
| gpt-oss | `gpt-oss-120b`, `gpt-oss-20b` | The 20B is listed as **not** supporting function calling |
| Kimi K2 | `kimi-k2p6`, `kimi-k2p7-code`, and older | About 1T parameters |
| Mistral | `mistral-large-3-fp8`, `devstral-small-2-24b-instruct-2512`, Ministral 3 Instruct | Large 3 is of December 2025. Large 4 and NemoChonk are missing |
| Muse Glimmer 1.0 | `muse-glimmer-30b` | Per token only with an adapter of one's own. Glimmer 1.5 is not in the list |
| Others | `gemma-4-26b-a4b-it`, `qwen4-35b-a3b`, `beam-1p0-501b-a23b`, `step-5-preview-fp8` | |

- **gpt-oss-120b is contradicted.** The price page still shows it at 0.15, 0.015, 0.60. The changelog removed it on 2026-11-20, the documentation's price table lacks it, and its own page says that serverless is not supported. It is **Likely** gone. One request would tell.
- **Price. Verified** [site]: per GPU and hour, H100 or H200 8.00, B200 13.00, B300 15.00, billed by the second. Starting up is free. By default a deployment stops after one idle hour, and it can be set to five minutes, as in Fireworks' own example.
- **gpt-oss-120b** fits one H100 by its page, so about 8 dollars an hour (**Likely**; which GPUs Fireworks would pick is **Unknown**).
- **Kimi K2.6** has 1.03T parameters. At 4 bits that is over 510 GB, so at least four H200, or 32 dollars an hour (**Likely**, by arithmetic; the real number is probably higher).

## 2. The API from samsin's side

### Endpoints

**Verified** [chat, resp, anth]. All are under `https://api.fireworks.ai/inference`:

| Endpoint | Format | Reasoning in the answer |
|---|---|---|
| `/v1/chat/completions` | OpenAI's Chat Completions | `reasoning_content`, beside `content` |
| `/v1/responses` | OpenAI's Responses | `reasoning` items with `summary_text`. Stores by default |
| `/v1/messages` | Anthropic's Messages | `thinking` blocks |
| `/v1/completions` | Raw text, no template | In the text |

Chat Completions fits our client. The other two would hide more of the model's own form.

### Reasoning

- **It comes back and goes back as `reasoning_content`. Verified** [reason]. It is split from `content` by the server. No setting to change that was found.
- **The name that vLLM uses, `reasoning`, is probably refused.** A message has a closed list of members, and `reasoning` is not in it (**Verified** [chat]). Unknown members of a request get `400 Extra inputs are not permitted` (**Verified** [nim]). That the same goes for a member of a message is **Likely**. At Modal the wrong name lost every thought without an error.
- **Leaving it out is not documented as an error.** The guide says it "MUST" be sent between calls, and also that without it the model just "will not have access". A refusal is therefore not expected (**Likely**).
- **`reasoning_history` decides which earlier thoughts reach the model. Verified** [chat]: `disabled`, `interleaved` (only those after the person's last message), or `preserved`. Unset, the model's default applies. Which of the current models take it is **Unknown** for MiniMax M3.1, Hy4, Muse, Inkling, and Kimi K3: the table lists older ones. For training, Nemotron has both modes, with `interleaved` as default (**Verified** [hist]).
- **`reasoning_effort`** takes `low`, `medium`, `high`, `xhigh`, `max`, `none`, a number, or a boolean. **Verified.** What each does depends on the model:
  - DeepSeek V4.1: `medium` and `xhigh` become `high`, which is also the default.
  - Kimi K3: `medium` becomes `high`, and the default is `max`.
  - A model that cannot stop thinking refuses `none` with a 400.
  - Samsin sends `low`, which the documentation names for DeepSeek, Kimi K3, and MiniMax M3.1. For Nemotron, Hy4, Muse, and Inkling it is **Unknown**.

### Tool calls

- **IDs:** a string or null, with no length or pattern given. **Verified** [chat]. Whether a 13-character record key is taken is **Likely**, from that. Fireworks' own examples have `functions.calculator:0` for Kimi K2 and `call_` with 24 characters for GLM.
- **Does it rename Kimi K2's IDs? Unknown**, but its guide has a hint. It prints a real prompt for Kimi K2 Thinking, where the call has the ID and no name, and the result is headed `Return of None`. The ID of the result was lost there (**Verified** [reason]; the example is old, and may have been fixed).
- **Parallel calls:** `parallel_tool_calls` exists. "Some models support" it, and which ones is not listed. **Verified** [tools].
- **`strict`** is in the schema of a tool without a word on what it does. **Verified** [chat].
- **Arguments** may be sent as a string or as an object. **Verified.** Whether the string reaches the template as sent is **Unknown**.
- **A call without a result, or a text between the two: not documented. Unknown.** What the templates do is in [section 3](#3-the-untested-shapes).
- **`allowed_tools`** in `tool_choice` limits the tools without changing the prompt, so the cache is kept. **Verified.**

### Seeing and setting the prompt

- **`raw_output: true`** returns, for each answer, **Verified** [chat, reason]:
  - `prompt_fragments` and `prompt_token_ids`: the prompt "as seen by the model".
  - `completion`: the text "before any tool calls are parsed".
  - `grammar`: what limited the output, if anything did.
- `echo: true` returns the prompt with the answer, and `return_token_ids` the tokens.
- That these work on serverless is **Likely**: the guide's examples name models that were serverless, and no limit is mentioned.
- **The template cannot be set.** No member for it was found, and `chat_template_kwargs` is translated or dropped: only the switches for thinking have an effect. **Verified** [nim]. So Muse's `current_date` cannot be set (**Likely**).
- **An app can bypass the template** by sending `prompt_token_ids` in place of messages, or by using `/v1/completions`. **Verified** [chat].

### The prompt cache

- **Automatic, on for every serverless model, with no fee for writing. Verified** [cache, over, site].
- **Reported** as `usage.prompt_tokens_details.cached_tokens`, and in the header `fireworks-cached-prompt-tokens`. In the Messages format it is `cache_read_input_tokens`, and what is written is always given as 0. **Verified** [chat, over, anth].
- **Price:** half of the input price unless listed. For the models above it is 2 to 20 percent of it. **Verified** [price].
- **It lasts** at least some minutes, and up to hours. **Verified.** The size of its blocks is **Unknown**.
- **To hit it more often,** send the same `prompt_cache_key`, or the header `x-session-affinity`, throughout a conversation. **Verified.** Samsin sends neither. The conversation's record key would do, and is the same for every app.

### Limits and defaults

- **Without `max_tokens` an answer stops at 2,048 tokens. Verified** [text]. Samsin has to send a limit, or thinking models will be cut off.
- **New account:** 10 requests a minute without a payment method or credits, up to 6,000 with both. **Verified** [quota]. A whole live run sends requests in parallel, so it needs credits. Token limits are per model and grow with use. Where they start is **Unknown**.
- **Images:** at most 120 per request and 10 MB as base64. PNG, JPEG, GIF, BMP, TIFF, and PPM are listed, **WebP is not. Verified** [vision]. Our client offers WebP to every Chat Completions server.
- **Precision:** serverless models run in a mix of 8, 4, and 16 bits, set per model. **Verified** [quality]. The mix for a given model is not published there.

### Data

- **Prompts and answers are not stored** with Chat Completions and Messages. The exception is the cache. One page says it is in memory for several minutes, another that it is deleted within 24 hours. **Verified** [data, retain].
- **The Responses API stores for up to 30 days** unless `store` is `false`. **Verified** [data].
- Fireworks says that it trains no general model on the content, and that it adapts a "speculator", which speeds up answers, "under a setting you control". Where that setting is was not found. **Verified** [retain].

## 3. The untested shapes

The columns "Result matched" and "Text between" come from running the published templates, so they are **Verified** for the template. Fireworks may use code of its own, which it says it checks against the publisher's.

| Model | Earlier thoughts | Text beside a call | Result matched to its call | Text between call and result | Date |
|---|---|---|---|---|---|
| MiniMax M3.1 Flash | Kept | Kept | By order only | **Template stops with an error** | No |
| Nemotron 3.5 Lightning, 3 Ultra | **Dropped**, an empty `<think></think>` in their place | Kept | By order only | Kept | No |
| Hy4 Flash | Kept with tools | Kept | Sorted by ID | Kept | No |
| Muse Spark Open | Kept | Kept, as `commentary` | By the tool's name and order | Kept, as an answer to the person | **Always** |
| Inkling 2 Small | Kept | Kept | By the tool's name and order | Kept | No |
| Kimi K3.1 Pro (encoder read, not run) | Kept, by the survey | Not checked | Sorted by ID, then by name and number | Not checked | Not checked |
| Kimi K2.6 (dedicated only) | Dropped | Kept | By the ID in the prompt | Kept | No |

**Results by order only are worth a rule.** For MiniMax, Nemotron, Muse, and Inkling, two results sent in the wrong order stay in the wrong order. With two calls to the same tool, nothing in the prompt tells them apart. An app that sends results as they arrive would swap them without an error.

### What each family would show at Fireworks

- **Kimi K2.x, the missing tool name:** not without 32 dollars an hour or more. DeepInfra has K2.6 per token, by the survey.
- **Kimi K3.1 Pro:** a family we have not run, with calls in a channel of their own. Our IDs should be enough, since the encoder uses them only to sort (**Likely**). `raw_output` would confirm it. It does not show K2's problem.
- **gpt-oss:** only on a dedicated GPU. Our own vLLM is cheaper, at 1.99 an hour for the 20B, and shows vLLM's own code for it. Fireworks' code for it is another, so results would not carry over.
- **Mistral, larger than Ministral 3:** only Large 3, a year old, at 675B in 8 bits. That needs several GPUs. The thoughts inside `content` are a matter of Mistral's own API, and no other host would show them.
- **Cohere, Granite, Bienenelfe:** not there.
- **MiniMax M3.1 Flash:** the strictest template seen here. It should refuse a text between a call and its result, or Fireworks handles it before the template. It also always puts an identity and rules for thinking first.
- **Nemotron 3.5 Lightning:** the Gemma 4 shape, which no live test covers. Each new message by the person changes the prompt from the last turn's first thought on. So the cache should be read only up to there (**Likely**). With `reasoning_history: "preserved"` it might not. That switch is new to us: a setting of the request that decides whether stored thoughts count.
- **Muse Spark Open:** `commentary` and the date, as Glimmer 1.5, which is being tried. It adds little beside it.
- **Hy4 Flash:** the DeepSeek shape, by another maker.
- **DeepSeek V4.1 Flash 1214, a second host:** the same weights as at Modal. It shows whether hosts differ: in the refusal of a text between a call and its result, in how often the cache is read (35 of 48 at Modal), and in the effort. Here the prompt can be seen too.
- **Inkling 2 Mini, a second host:** the only model where we could compare a host with a server of our own, prompt against prompt.

### What the endpoint still hides

- Which server and which parsers run, and their versions.
- The precision, and when any of this changes.
- Whether something was changed before the template. `raw_output` shows the result, not the reason.

## 4. Proposed short list

Options, not a decision.

### How the cost was estimated

An earlier builder counted about 905 requests of the live tests at the paid providers: 3.2 million input tokens, of which 1.3 million cached, and 152,000 output tokens. That is about 3,500 in and 170 out for each request.

A model that joins all the live tests as DeepSeek did is in about 20 cases: ten pairs, six pairs with an image, the restart, and two or three on text and thoughts. By reading the tests, that is about 50 requests to it.

- **Low:** 50 requests, 3,500 tokens in, 170 out.
- **High:** 75 requests, for repeated attempts, 3,500 in, and 1,000 out, since open models often think longer.
- Both count nothing as cached, so they err high there. The tokens of images are not counted apart.

The other half of each pair is paid at the other providers. At about 0.42 dollars for a whole run of some 100 cases, 16 more pairs add about 0.07 for each new model (**Likely**, by proportion).

| Model | Low, US dollars | High, US dollars |
|---|---|---|
| Nemotron 3.5 Lightning | 0.01 | 0.03 |
| Hy4 Flash | 0.02 | 0.04 |
| Inkling 2 Mini | 0.03 | 0.08 |
| MiniMax M3.1 Flash | 0.03 | 0.08 |
| DeepSeek V4.1 Flash 1214 | 0.03 | 0.08 |
| Muse Spark Open | 0.26 | 0.65 |
| Kimi K3.1 Pro | 0.44 | 1.28 |

### The options

**A. MiniMax M3.1 Flash.** A new maker, the strictest template, and results matched by order only. It takes images, so it can be in every test.

**B. Nemotron 3.5 Lightning.** The only cheap one that drops earlier thoughts, and the place to try `reasoning_history`. It takes no images, so it would miss those six pairs. At 33B it may be too weak for the puzzles, as Ministral 3 was (**Unknown**).

**C. Kimi K3.1 Pro.** A widely used family, and the only untested one with a format of its own for calls. It costs more than all the others together. A few requests by hand with `raw_output`, for some cents, would answer the question of shape. It need not be in every run.

**D. DeepSeek V4.1 Flash 1214 at Fireworks.** No new shape, but the first look at one model at two hosts. It could take the place of Modal's in the tests if its cache is read more reliably.

**E. gpt-oss, not at Fireworks.** Run the 20B on our own vLLM, as option A of the survey says. It is the largest shape still open, and Modal's credits end on 2026-12-31.

**The smallest set** for every untested shape that Fireworks has per token is **A, B, and C**, with C by hand. A and B cost about 0.04 to 0.11 dollars a run at Fireworks, and about 0.14 more at the others. D is worth 0.03 to 0.08 for the comparison. **Kimi K2.x, gpt-oss, Mistral's chunks, and Cohere stay uncovered** and need another way.

**Leave out:** Muse Spark Open while Glimmer 1.5 is tried, Hy4 Flash as a repeat of DeepSeek's shape, and MiniMax M4, Qwen4 Max, and Ember-1, which are probably not open.

**First, before any of it:** one request to each candidate with `raw_output: true`, a stored thought, two calls with our IDs, and a text between a call and its result. It costs about a cent for each cheap model, and answers most of what is unknown below.

## Unknown

- Whether a text between a call and its result, or a call without one, is refused, and with what error.
- Whether 13-character IDs are taken and reach the template unchanged, and whether Kimi's are renamed.
- Whether `raw_output` works for every serverless model.
- What `strict` does, and which models call tools in parallel.
- Which current models take `reasoning_history`, and what `low` does for Nemotron, Hy4, Muse, and Inkling.
- Whether gpt-oss-120b still answers per token, against the changelog.
- Whether arguments and string values that look like numbers come back unchanged.
- The block size of the cache, and the token limits a new account starts with.
- The GPUs, and so the price, of a dedicated gpt-oss-120b or Kimi K2.6.

## Sources

All fetched on 2026-12-24.

**Fireworks**

- [list] https://fireworks.ai/models, with the data inside the page, and the pages `https://fireworks.ai/models/fireworks/<name>/` of the candidates
- [site] https://fireworks.ai/pricing
- [price] https://docs.fireworks.ai/serverless/pricing.md
- [over] https://docs.fireworks.ai/serverless/overview.md
- [modes] https://docs.fireworks.ai/serverless/serverless-modes.md
- [spot] https://docs.fireworks.ai/guides/spot-serverless.md
- [log] https://docs.fireworks.ai/updates/changelog.md
- [chat] https://docs.fireworks.ai/api-reference/post-chatcompletions.md
- [reason] https://docs.fireworks.ai/guides/reasoning.md
- [hist] https://docs.fireworks.ai/fine-tuning/thinking-history.md
- [tools] https://docs.fireworks.ai/guides/function-calling.md
- [cache] https://docs.fireworks.ai/guides/prompt-caching.md
- [text] https://docs.fireworks.ai/guides/querying-text-models.md
- [vision] https://docs.fireworks.ai/guides/querying-vision-language-models.md
- [nim] https://docs.fireworks.ai/tools-sdks/nim-compatibility.md
- [resp] https://docs.fireworks.ai/guides/response-api.md
- [anth] https://docs.fireworks.ai/tools-sdks/anthropic-compatibility.md
- [quota] https://docs.fireworks.ai/guides/quotas_usage/account-quotas.md and https://docs.fireworks.ai/serverless/rate-limits.md
- [data] https://docs.fireworks.ai/guides/security_compliance/data_handling.md
- [retain] https://docs.fireworks.ai/accounts/data-retention.md
- [quality] https://docs.fireworks.ai/models/model-quality.md
- Dedicated deployments: https://docs.fireworks.ai/guides/ondemand-deployments.md and https://docs.fireworks.ai/getting-started/ondemand-quickstart (the second through the documentation's search)

**Templates and encoders**, `chat_template.jinja` unless named

- https://huggingface.co/MiniMaxAI/MiniMax-M3.1-Flash and https://huggingface.co/MiniMaxAI/MiniMax-M3
- https://huggingface.co/nvidia/NVIDIA-Nemotron-3.5-Lightning-30B-A3B-BF16 and https://huggingface.co/nvidia/NVIDIA-Nemotron-3-Ultra-550B-A55B-NVFP4
- https://huggingface.co/tencent/Hy4-flash
- https://huggingface.co/thinkingmachines/Inkling-2-Small
- https://huggingface.co/moonshotai/Kimi-K2.6 and https://huggingface.co/moonshotai/Kimi-K3.1-Pro (`encoding_k3.py`)
- https://huggingface.co/unsloth/Muse-Spark-Open-816B-A42B, an ungated copy, since Meta's own files are behind a form

**samsin:** the live tests in [cmd/samsin/main_live_test.go](../../cmd/samsin/main_live_test.go). The token counts are from the report of the builder who wrote the provider clients, which is not in the repository.
