# The open-weight Muse models

Markus asked on 2026-12-23 for research on "the open weight model offerings from Muse". Muse is Meta's model family, made by Meta Superintelligence Labs. Most of it is closed. Three models have open weights: Muse Glimmer 30B, Muse Glimmer 1.5 30B, and Muse Spark Open. Nothing here was tested against a running model. The chat templates were downloaded and run on a made-up conversation, which is marked where it matters.

**Verified** means read on the publisher's page, the model card or its files, a server's source, documentation, or pull request, or a provider's page. **Likely** means inferred, and says from what. **Unknown** means not found.

| | Muse Glimmer 1.5 30B | Muse Glimmer 30B (1.0) | Muse Spark Open |
|---|---|---|---|
| Hugging Face name, under `meta-models/` | `Muse-Glimmer-1.5-30B` | `Muse-Glimmer-30B` | `Muse-Spark-Open-816B-A42B` |
| Released | 2026-12-18 | 2026-08-10 | 2026-10-15 |
| Parameters | 29.8 billion, dense | 29.8 billion, dense | 816 billion, 42 billion active |
| Context | 1,048,576 tokens | 131,072 tokens | 1M tokens |
| Input | text, image, video | text, image | text, image, video, audio |
| Output | text | text | text |
| License | Apache 2.0, no gate | Apache 2.0, no gate | Muse Model License, behind a form |
| Unquantized weights | 59.6 GB | 59.6 GB | 1.64 TB |
| Smallest official weights | 16.0 GB (INT4) | 16.8 GB (GGUF) | 533 GB (NVFP4) |
| Fits one GPU unquantized | yes, 80 GB | yes, 80 GB | no |

**In short, for samsin:**

- Reasoning is plain text in a field of its own, with no signature. It cannot be turned off.
- The templates keep all earlier reasoning, unlike Gemma 4's.
- Tool calls can be parallel. Text beside a call is a separate `commentary` message, which Glimmer 1.5 and Spark Open keep and Glimmer 1.0 drops.
- Glimmer 1.5 is five days old. Released vLLM does not fully support it, and the open parser bugs touch what samsin stores.

## 1. Publisher and line-up

**Verified.** The publisher is `meta-models` on Hugging Face, a verified organization named "Meta Inc.", with 14 repositories. They are the three models above and their quantizations and drafters. A drafter is a small model that guesses tokens ahead to speed up the main one; it is not a chat model.

The parameter counts are from the weights files (29,776,626,688 for both Glimmers). The cards say about 29.6 billion.

**Official quantizations. Verified**, sizes from the file listings:

| Model | Repository suffix | Size | For |
|---|---|---|---|
| Glimmer 1.5 | `-NVFP4` | 17.4 GB | vLLM and SGLang on NVIDIA Blackwell |
| Glimmer 1.5 | `-GGUF` | 15.7 GB, and 1.7 GB for images | llama.cpp |
| Glimmer 1.5 | `-INT4` | 16.0 GB | Makers of other engines. vLLM and SGLang cannot load it |
| Glimmer 1.5 | `-ExecuTorch` | several exports | Meta's own `muse-inference` |
| Glimmer 1.0 | `-GGUF` | 16.8 or 19.7 GB, and 1.4 GB for images | llama.cpp |
| Glimmer 1.0 | `-ExecuTorch-PTE` | several exports | ExecuTorch |
| Spark Open | `-NVFP4` | 533 GB | Multi-GPU servers |

The 4-bit forms of Glimmer 1.5 were trained for that precision. Meta gives an average accuracy loss of 1.3% for NVFP4 and 2.0% for INT4.

**Licenses. Verified.**

- **Both Glimmers** are Apache 2.0, and the cards name commercial use as intended. The cards also link a usage policy. No account or acceptance is needed to download.
- **Spark Open** has the Muse Model License. It allows commercial use, changes, and redistribution, with conditions:
  - A product that uses it must show "Built with Muse Spark Open" in its interface, documentation, website, or settings.
  - Whoever sells access to models as a service, and has over 20 million US dollars in yearly revenue with affiliates, needs a separate agreement with Meta.
  - A usage policy applies.
  - The Hugging Face form asks for full name, date of birth, country, affiliation, and job title. Access is set to manual approval.

  An app that sends requests to a provider does not download the weights. Whether the "Built with" rule reaches such an app is **Unknown**.

**Closed Muse models. Verified** on Meta's price page: Muse Wonder, Muse Spark 1.1 to 1.3, Muse Ember, Muse Image, Muse Video, and the Muse voice models are API only. In August Meta was reported to promise an open Muse Spark 1.2, and some press calls Spark Open by that name. No announcement of a further open model was found.

**Other things called Muse.** The question asks for open-weight models, and only Meta's fit well.

- **Microsoft Muse** (`microsoft/wham`, February 2025) generates video game footage and controller actions. It is not a chat model. **Likely** still the current release; only the repository's date was checked.
- **MuseTalk** (`TMElyralab/MuseTalk`, 2024, MIT) makes a face's lips follow speech. It is not a chat model.
- **Google's Muse** (an image generator) and **Sudowrite's Muse** (for fiction) are known from memory as closed. Neither was checked, since one search returned only Meta's.

## 2. Modalities

**Verified** from the cards.

- **Glimmer 1.5** takes text, images, and video. The card says audio is not supported.
- **Glimmer 1.0** takes text and images. Video is handled as single frames and is not what it was trained for. No audio.
- **Spark Open** takes text, images, video, and audio. In vLLM the sound inside a video is ignored and must be sent as a separate audio part.
- All three write text only.

A host can offer less than the model does. Fireworks lists only text and images for Spark Open.

## 3. What matters for samsin's records

### The format

**Verified** from the templates. An answer is a run of messages, each addressed to a recipient. Spark Open's template is behind the gate, so two ungated copies were read (`unsloth` and `mlx-community`). They are identical to each other.

| Recipient | Meaning | Where it should arrive in Chat Completions |
|---|---|---|
| `self` | reasoning | `reasoning` or `reasoning_content` |
| `commentary` | text to the person before or between calls | `content` |
| a tool's name | one tool call | `tool_calls` |
| `user` | the answer, which ends the turn | `content` |

Glimmer 1.0 has no `commentary`. The special tokens are `<|start|>`, `<|message|>`, `<|eom|>` (end of message), and `<|eot|>` (end of turn). There are also placeholders for media. The roles are `system`, `user`, `assistant`, and `tool`; 1.5 and Spark Open also take `developer`.

### Reasoning

- **It is plain text, with nothing opaque. Verified** in the templates and in vLLM's parser. vLLM returns it in `reasoning`. SGLang's example reads `reasoning_content`.
- **It cannot be turned off. Verified** for 1.5 (SGLang) and Spark Open (Hugging Face). `reasoning_effort` is `low`, `medium`, `high`, or `xhigh`, by default `xhigh`. On those two, any other value is an error. Glimmer 1.0 has the same levels, set as "Reasoning strength", and its template defaults to `high`.
- **Earlier reasoning is kept. Verified** by running all three templates on a conversation with two calls in one turn and a second question after it. Every thought sent was in the prompt, those of the finished turn too. So Muse behaves like Inkling 2 Mini here, not like Gemma 4. samsin's rule to send all reasoning or none fits.
- **Another model's thoughts go in the same way**, since the template takes any text. What Muse does with them is **Unknown**.
- **Separate thoughts in one answer can be merged. Verified** in source: vLLM 0.35.0's Python parser joins several `self` messages with nothing between them. The template writes one thought per assistant message, before its text and calls.

### Tool calls

- **The format is XML-like**, which Meta calls ATEM: `<atem:invoke name="…">` with one `<atem:parameter>` per argument. The server turns it into the usual `tool_calls` with JSON arguments. **Verified.**
- **Parallel calls work**, each as a message of its own. **Verified** in the 1.5 template's instructions, and a vLLM pull request reports real 1.5 turns with 2 to 3 calls. Glimmer 1.0's template renders several calls but does not tell the model it may make them.
- **The argument JSON is made by the server, not the model. Verified** in source. vLLM builds it from the parameters. When samsin sends it back, vLLM decodes it again, since the templates refuse a string. The spacing samsin preserves therefore never reaches the model. Storing it exactly is still right, and does no harm.
- **The call's ID never reaches the model. Verified** in the templates. It is only used to find the tool's name for a result. samsin's own IDs should therefore not affect the cache (**Likely**).

### Things that can change or lose text

- **Glimmer 1.0 drops text beside a tool call. Verified** by running its template: with a call in the message, `content` is left out of the prompt. The record keeps the text, but the model does not see it again.
- **1.5 and Spark Open change some text on the way in. Verified** in the templates: `<|` becomes `< |`, and `<image>` and `<video>` get a space. This guards against forged control tokens. It happens in the prompt, not in what samsin stores.
- **The date is in the system message. Verified** in the 1.5 and Spark Open templates. Unless the request sets `current_date` through `chat_template_kwargs`, the server's date is used. The start of the prompt then changes each day, so the cache should miss after midnight (**Likely**). Glimmer 1.0 does this only when no system message is sent.

## 4. How to run it

### Servers

**Verified** from release tags, pull requests, and documentation.

| Server | Glimmer 1.0 | Glimmer 1.5 | Spark Open |
|---|---|---|---|
| vLLM | 0.28.0 | 0.36.0, not released; nightly or image `vllm/vllm-openai:muse-glimmer-15` | 0.33.0 |
| SGLang | 0.5.18 | not in 1.0.1; image `lmsysorg/sglang:dev-muse-glimmer-15` | 0.5.23 |
| llama.cpp | since 2026-08-10 | images and video since 2026-12-18 | since 2026-10-15 |
| Ollama | listed by August | 0.40.25, tag `muse-glimmer-1.5` | not checked |
| Transformers | yes | images and video still an open pull request | yes |
| Hugging Face TGI | archived in March 2026, before any of them | same | same |

vLLM's flags:

- **Both Glimmers:** `--enable-auto-tool-choice --tool-call-parser muse_glimmer --reasoning-parser muse_glimmer`
- **Spark Open:** the same, with `muse` for both parsers.

SGLang calls its parsers `muse` for all three.

### Glimmer 1.5 on vLLM today

The project runs vLLM 0.35.0. A bug report shows 1.5 answering text on exactly that version, on an 80 GB A100. There are two problems with staying on it:

- **Images. Likely wrong.** 1.5 has a new way of encoding image positions, `use_ij_pos_encoding`. The code for it is on vLLM's `main` but not in 0.35.0.
- **Commentary. Likely lost.** In 0.35.0 the `muse_glimmer` parsers do not know the recipient `commentary` and treat it as a tool. On `main` they return it as `content`. This is from reading the source, not from a run. A vLLM pull request says 1.5 always writes commentary before a call, so it would matter often.

Open bugs on `main` as of 2026-12-23, each with a proposed fix:

- **Argument types** (#76568). With `muse_glimmer`, a parameter declared as a string comes back as a number, boolean, or null if its text looks like one. A postal code `"79110"` arrives as `79110`. The parser `muse` gets it right.
- **Streaming loses the end of an answer** (#75878) when it could be the start of a header, such as "Send to". The same request without streaming is right.
- **Several calls in one large streamed chunk** (#76621) can lose all but the last. It did not happen at one token per chunk.
- **`response_format` is ignored** for plain answers (#75779).

These affect what samsin would store as received. The wrong text would come from the server, and the record would keep it faithfully. llama.cpp also has open reports of broken tool calls with 1.5 (#35250, #35393).

### Memory and GPUs

| Model and precision | Memory | Single GPU | Modal, US dollars an hour |
|---|---|---|---|
| Either Glimmer, unquantized | 72 GB minimum in vLLM's recipe for 1.5 | A100 80 GB | 2.69 |
| Glimmer 1.5, NVFP4 | 21 GB minimum in the recipe | L40S 48 GB | 1.99 |
| Glimmer 1.5, NVFP4, with full 4-bit support | the same | RTX PRO 6000 | 3.39 |
| Spark Open, NVFP4 | at least 700 GB, by its card | none; a node of 8 | |
| Spark Open, unquantized | 2 TB, by its card | none | |

- **A100 80 GB, unquantized: Verified** that it runs, from the bug report above, at a 32,768-token context. The recipe for 1.5 does not list the A100 among its tested GPUs. A 48 GB L40S is too small. This is the same GPU that Gemma 4 26B uses.
- **More context should fit. Likely.** By the architecture on the card, only 13 of 52 layers keep the whole context, at about 13 KB a token, or 1.7 GB for 128,000 tokens.
- **L40S with NVFP4: Likely.** The recipe verifies the RTX 4090, which has the same chip generation, and a vLLM pull request reports a run on an L4. On those chips only the weights are in 4 bits.

Modal's prices are per second on its page, multiplied by 3,600, without processor and memory.

## 5. Where it is hosted

**Verified** on the providers' pages unless marked. Prices are US dollars per million tokens.

| Model | Provider | Model name | Input | Cached | Output | Precision |
|---|---|---|---|---|---|---|
| Glimmer 1.5 | DeepInfra | `meta-models/Muse-Glimmer-1.5-30B` | 0.30 | 0.04 | 1.20 | 4-bit |
| Glimmer 1.5 | OpenRouter (DeepInfra, io.net, Inworld) | `meta/muse-glimmer-1.5` | 0.30 | | 1.20 | |
| Glimmer 1.0 | Together AI | `meta-models/Muse-Glimmer-30B` | 0.35 | 0.04 | 1.50 | FP8 |
| Glimmer 1.0 | OpenRouter (DeepInfra, Together) | `meta/muse-glimmer-30b` | from 0.30 | | from 1.20 | |
| Spark Open | Together AI | `meta-models/Muse-Spark-Open-816B-A42B` | 1.25 | 0.15 | 4.25 | NVFP4 |
| Spark Open | Fireworks | `accounts/fireworks/models/muse-spark-open` | 1.25 | 0.15 | 4.25 | |
| Spark Open | Modal, shared endpoint | shown in its dashboard | 1.25 | 0.15 | 4.25 | |
| Spark Open | OpenRouter (Modal, Together, Nebius, Fireworks, Baseten) | `meta/muse-spark-open` | 1.25 | | 4.25 | |

Empty cells were not on the page read.

- **Hetzner has no Muse model. Verified** in its documentation, which lists GLM 5.3, GLM 5.3 Flash, Qwen4 35B, Bienenelfe 1, and BGE M3.
- **Meta's own API does not list the open models. Verified** on its price page. It sells the closed ones.
- **Groq** has Spark Open in a limited preview, by Meta's developer page. That page also names the catalogs of Amazon, Google, and Microsoft.
- **OpenAI-compatible: Verified** for DeepInfra and Modal. Modal also takes Anthropic's Messages format. OpenRouter, Together, Fireworks, and Baseten: **Likely**, from their known APIs and a search result; their API pages were not read.
- **Prompt caching: Likely** wherever a cached price is given. Modal's documentation asks for the same `Modal-Routing-Affinity-Key` header value across a conversation to help it.
- **Reasoning is returned** by DeepInfra in `reasoning_content`, by its model page. Cloudflare, which passes Spark Open on from Fireworks, shows the same field. For the others the field is **Unknown**.
- **Whether a host passes earlier reasoning back to the model is Unknown** for all of them.
- **The EU:** OpenRouter says neither Glimmer 1.5 nor Spark Open can be routed within the EU.

## 6. Options for samsin's next test

The smallest is Glimmer, and its two versions are the same size. Glimmer 1.5 has the smallest official weights.

**Option A: Glimmer 1.5, unquantized, on our own vLLM at Modal.** An A100 80 GB, as for Gemma 4 26B.

- For: it is the current model, Apache 2.0, and a person could run it on their own machine. It tests something new for the records: `commentary` between calls. It keeps earlier reasoning, which gives a second case beside Inkling. Modal's credits can pay for the GPU.
- Against: it needs a nightly vLLM or the special image, while the other two servers run 0.35.0. The open parser bugs could be mistaken for faults in samsin.
- To watch: a string argument that looks like a number, text that ends in "to", text beside a call, and two calls in one answer. Set `current_date` to keep the cache.

**Option B: the same in NVFP4 on an L40S.** Cheaper by 0.70 dollars an hour, and closer to what people run at home. It has the same bugs, and is less certain to start. The model record could not say that the weights are in 4 bits, as already noted for Inkling.

**Option C: Glimmer 1.5 at DeepInfra.** No server to run, and cents for a test. It shows how a host returns and accepts reasoning. The weights are in 4 bits, the server is not ours to inspect, and Modal's credits do not apply.

**Option D: Spark Open on Modal's shared endpoint.** The only one that hears audio, and the strongest. It has been supported in released vLLM since 0.33.0, with a parser that lacks the Glimmer bugs above. A test costs little per token. But a person cannot realistically run it at home, and its license has conditions. Whether Modal's endpoint takes audio, and whether credits cover it, is **Unknown**.

**Glimmer 1.0** would run on vLLM 0.35.0 as it is, but 1.5 has replaced it and it drops text beside a call. It is the fallback if 1.5's support proves too unripe.

A and D cover the most ground together: one model a person can own, and one large one. If only one is wanted, A is closest to what samsin is for. Waiting for vLLM 0.36.0 would avoid the nightly build; its date is **Unknown**.

## Unknown

- How well either Glimmer follows another model's thoughts, or finishes another model's turn.
- Whether hosts keep the text beside a call, and how they join it with the answer.
- Whether `muse` instead of `muse_glimmer` is a safe way around the argument bug for 1.5. The bug report shows it keeps the types, and vLLM's recipe names `muse_glimmer`.
- The strength numbers behind `reasoning_effort` for Spark Open: the template and vLLM say 8, 32, 256, 512, and Hugging Face's article says 16, 64, 256, 512.

## Sources

All fetched on 2026-12-23. Pages marked * were read through a tool that summarizes them, not in full.

**Meta and Hugging Face**

- Models, cards, configurations, templates, and file sizes: https://huggingface.co/meta-models
- https://huggingface.co/meta-models/Muse-Glimmer-1.5-30B and its `GETTING_STARTED.md`
- https://huggingface.co/meta-models/Muse-Glimmer-30B
- https://huggingface.co/meta-models/Muse-Spark-Open-816B-A42B (card and license text; the other files are gated)
- Copies of Spark Open's template: https://huggingface.co/unsloth/Muse-Spark-Open-816B-A42B and https://huggingface.co/mlx-community/Muse-Spark-Open-816B-A42B-4bit
- https://research.meta.ai/blog/muse-glimmer-1-5 *
- https://research.meta.ai/blog/introducing-muse-glimmer-open-agentic-model *
- https://dev.meta.ai/resources/blog/build-with-muse-spark-open *
- https://dev.meta.ai/docs/pricing-rate-limits *
- https://huggingface.co/blog/meta-muse-spark-open *
- The promise of an open Muse Spark 1.2, seen only as a search result: https://www.constellationr.com/insights/news/meta-releases-open-weight-muse-glimmer-model-open-muse-spark-12-tap
- https://huggingface.co/microsoft/wham and https://huggingface.co/TMElyralab/MuseTalk (listing data only)

**Servers**

- vLLM source at `v0.35.0` and `main`, and release notes: https://github.com/vllm-project/vllm
- vLLM pull requests and issues: [#75696](https://github.com/vllm-project/vllm/pull/75696) (1.5 support, merged 2026-12-21), [#76568](https://github.com/vllm-project/vllm/issues/76568), [#76574](https://github.com/vllm-project/vllm/pull/76574), [#76621](https://github.com/vllm-project/vllm/pull/76621), [#75878](https://github.com/vllm-project/vllm/pull/75878), [#75779](https://github.com/vllm-project/vllm/issues/75779), [#76246](https://github.com/vllm-project/vllm/pull/76246)
- https://recipes.vllm.ai/meta-models/Muse-Glimmer-1.5-30B * (its source file in the repository was read directly)
- https://recipes.vllm.ai/meta-models/Muse-Spark-Open-816B-A42B *
- SGLang release tags, and its cookbook pages for Glimmer 1.5 and Spark Open: https://github.com/sgl-project/sglang/tree/main/docs/cookbook/autoregressive/Meta
- SGLang [#59635](https://github.com/sgl-project/sglang/pull/59635) (1.5 support, open)
- llama.cpp [#26841](https://github.com/ggml-org/llama.cpp/pull/26841), [#30616](https://github.com/ggml-org/llama.cpp/pull/30616), [#35153](https://github.com/ggml-org/llama.cpp/pull/35153), [#35250](https://github.com/ggml-org/llama.cpp/issues/35250), [#35393](https://github.com/ggml-org/llama.cpp/issues/35393)
- Transformers [#52262](https://github.com/huggingface/transformers/pull/52262) (open)
- https://github.com/ollama/ollama/releases/tag/v0.40.25 and https://ollama.com/library/muse-glimmer-1.5 *
- https://github.com/huggingface/text-generation-inference (archived)

**Providers**

- https://deepinfra.com/meta-models/Muse-Glimmer-1.5-30B *
- https://openrouter.ai/meta/muse-glimmer-1.5 *, https://openrouter.ai/meta/muse-glimmer-30b *, https://openrouter.ai/meta/muse-spark-open *
- https://docs.together.ai/docs/serverless-models *
- https://fireworks.ai/models/fireworks/muse-spark-open *
- https://developers.cloudflare.com/ai/models/meta/muse-spark-open/ *
- https://modal.com/pricing * and https://modal.com/docs/guide/model-apis *
- https://docs.hetzner.com/ai/inference-api/models/models-and-licences *

## Glimmer 1.5: can we run it? (2026-12-24)

Markus asked on 2026-12-24 to "check whether Glimmer 1.5 is something we could run". Nothing was deployed and no model was asked anything. Both chat templates were rendered on made-up conversations.

**It was run later the same day**, on the pinned nightly build (option B). What was measured is in [open-weight-model-shapes-2026-12-23.md](open-weight-model-shapes-2026-12-23.md#muse-glimmer-15-on-our-own-vllm). The runs contradict this section in these places, which are left as they were written:

- **vLLM 0.35.0 with the flags of `glimmer1.py` does not start on the A100 with 80 GB.** Video takes the memory for the cache. It starts when it is told to take no video.
- **Images on 0.35.0 were not seen to be wrong.** It does ignore the setting, but simple images and grids of letters came out right, and the places of discs nearly so.
- **A field named `reasoning_content` is ignored by the server.** The template takes both names, but only `reasoning` reaches it.
- **A remark stands in nearly every answer with calls**, 87 of 91. The user quoted below counted about 15% of the calls, and not of the answers.
- **A stream does keep the order** of thoughts, remarks, and calls. Without one, a remark between two calls is lost.

**Yes, today, on the A100 with 80 GB that Glimmer 1.0 uses, for 2.69 US dollars an hour.** For text, the vLLM 0.35.0 image we already pin should do, with the `muse` parsers our server already uses. For images and video it needs a nightly build. Waiting for vLLM 0.36.0 may not help: its release branch does not have the support.

This corrects two things above:

- **Commentary is lost on 0.35.0 only with the `muse_glimmer` parsers.** With `muse` it comes back as `content`. **Verified** in the source.
- **`muse` is the right parser for 1.5, not a way around a bug.** **Verified**: Meta's settings page says that `muse_glimmer` "doesn't apply to Muse Glimmer 1.5". vLLM's recipe still names `muse_glimmer`, and a pull request to change it is open ([#77332](https://github.com/vllm-project/vllm/pull/77332)).

### The model

**Verified** on Hugging Face, unless marked.

- **Name:** `meta-models/Muse-Glimmer-1.5-30B`, revision `4bc2b4050e6e7ea0d989131dbe55d7eb5b1a72aa`.
- **Weights:** 59.6 GB unquantized. Official 4-bit versions are `-NVFP4` (17.4 GB), `-GGUF` (15.7 GB, and 1.7 GB for images), `-INT4` (16.0 GB, which vLLM cannot load), and `-ExecuTorch`.
- **License:** Apache 2.0, not gated.
- **Released:** December 2026, by the card. The files were last changed on 2026-12-18, the release date given above.
- **Input:** text, images, and video. No audio.
- **Same architecture as 1.0.** The configuration differs only in the context length, the padding token, and two settings for images and video.

### What can serve it

| Server | State on 2026-12-24 | Parsers |
|---|---|---|
| vLLM 0.35.0, the latest release | Text works. Images do not have 1.5's position encoding | `muse` |
| vLLM 0.36.0 | Not released. Tags `rc0` and `rc1` exist, without 1.5's support | |
| vLLM nightly | Has the support. Images, and wheels marked `0.36.0rc1.dev…` | `muse` |
| vLLM's image `muse-glimmer-15` | Built 2026-12-21, and named in the recipe | `muse` |
| SGLang 1.0.1, the latest release | Not in it, by SGLang's own page. Image `lmsysorg/sglang:dev-muse-glimmer-15` | `muse` |
| llama.cpp | Text, images, and video, from the GGUF | built in |
| Ollama 0.40.25 | Yes, 19 GB by default, and a 65 GB unquantized one | built in |
| Meta's `muse-inference` | Yes, 0.1.0rc7, for one's own machine | built in |
| TGI | Archived, see above | |
| TensorRT-LLM | **Unknown**. A search of its issues found nothing on Glimmer | |

All **Verified** from release lists, tags, source, and the projects' pages, unless marked.

**On vLLM 0.35.0:**

- **Text: Verified** that others run it. A bug report has the unquantized model on 0.35.0 and an A100 with 80 GB ([#75779](https://github.com/vllm-project/vllm/issues/75779)), also with the `muse` reasoning parser. Meta's deployment page says "Use vLLM 0.35.0 or later". That our own server takes it is **Likely**.
- **Images: Likely wrong.** 0.35.0 does not read the setting `use_ij_pos_encoding`, so it would place image parts as 1.0 does. It would give no error. Meta's page does not mention this.
- **The `muse` parser is the same file in 0.35.0 and in the nightly. Verified.** A nightly gains nothing for tool calls or reasoning with these parsers.

**On 0.36.0:** the support ([#75696](https://github.com/vllm-project/vllm/pull/75696)) was merged into `main` on 2026-12-21. The branch `releases/v0.36.0` left `main` on about 2026-12-15 and does not contain it (**Verified**, by comparing commits). Unless it is added, 0.36.0 will come without it (**Likely**), although the recipe names 0.36.0 as the minimum. The release date is **Unknown**.

**The nightly to pin**, if images matter: `vllm/vllm-openai:nightly-82b5942db880fba1fd35c972430a595aee493556`, digest `sha256:b1c67f3e2b6921e829381cb6ba65cb1e3a781eed5f4cd73d71af134b4a64e52e`, of 2026-12-24. It contains the support, and has the same CUDA version, 13.2.1, as our pinned image. **Verified.**

**Flags:** those in `experiments/modal/glimmer1.py`, with the new name and revision. The chat template comes with the model. For text only, `--language-model-only` turns off images, so that none is misread.

**Open bugs.** All **Verified** as open, from their reports.

| Bug | With `muse` |
|---|---|
| A string argument becomes a number ([#76568](https://github.com/vllm-project/vllm/issues/76568)) | Not affected |
| The end of a streamed answer is lost ([#75878](https://github.com/vllm-project/vllm/pull/75878)) | Not affected |
| Calls are lost in one large streamed chunk ([#76621](https://github.com/vllm-project/vllm/pull/76621)) | Reported for `muse_glimmer` only |
| `response_format` is ignored (#75779) | Affected. Samsin does not depend on it, as far as this note knows |
| An argument name with `&`, `<`, `>`, or a quote comes back escaped ([#75744](https://github.com/vllm-project/vllm/pull/75744)) | Affected. Rare |
| The model writes other arguments inside a list argument, and the list comes back as a string ([#76845](https://github.com/vllm-project/vllm/pull/76845)) | Affected. The model's fault, seen in real output |

SGLang has an open fix for thoughts and unfinished calls that end up in the answer ([#59964](https://github.com/sgl-project/sglang/pull/59964)). llama.cpp's broken tool calls (#35250) should be fixed by [#35283](https://github.com/ggml-org/llama.cpp/pull/35283), merged on 2026-12-21, by a maintainer's comment. The garbage arguments in #35393 came only with the drafter on. Ollama merged a rewrite of its Glimmer parser on 2026-12-24, after 0.40.25.

### Which GPU

Modal's prices are **Verified** on its page, per second times 3,600, without processor and memory.

| GPU | US dollars an hour | Unquantized, 59.6 GB | NVFP4, 17.4 GB |
|---|---|---|---|
| L40S, 48 GB | 1.99 | Too small | **Likely** |
| A100, 80 GB | 2.69 | **Verified** by the bug report above | **Unknown** |
| RTX PRO 6000 | 3.39 | Supported, by the recipe | Supported, by the recipe |
| H100 | 4.29 | **Likely** | **Unknown** |
| H200 | 4.99 | Supported, by the recipe | Not listed |

- **The context has to be limited on 80 GB.** Meta suggests `131072`, and says a full conversation of 1M tokens needs about 14 GB beside the weights. Our server's 65,536 is within that.
- **NVFP4 on the L40S** is inferred from the recipe's tested RTX 4090, of the same chip generation. It needs vLLM's `main`: the changes for these weights came with #75696 (**Likely**; loading them on plain 0.35.0 was not checked).

### Where it is hosted

**Verified** from OpenRouter's data, unless marked. US dollars per million tokens.

| Provider | Input | Cached | Output | Precision |
|---|---|---|---|---|
| io.net | 0.27 | 0.037 | 1.10 | 4-bit |
| DeepInfra | 0.30 | 0.04 | 1.20 | 4-bit |
| Inworld | 0.30 | 0.04 | 1.20 | not stated |
| EmpirioLabs AI, by a price list only (**Likely**) | 0.15 | 0.012 | 0.60 | not stated |

- **Modal does not host it. Verified** with `modal endpoint library`: it has Glimmer 1.0, on a dedicated GPU and for text only, and Spark Open, shared.
- **Hetzner and Meta do not host it. Verified** in Hetzner's list. Meta's price page was read on 2026-12-23.

**What a host hides:** which server and parser it runs, so an argument changed by `muse_glimmer` could not be told from the model's own; the rendered prompt; whether earlier thoughts reach the model; the date it puts in; and when it changes any of this. The two hosts that say so run 4-bit weights.

### How it differs from 1.0 for us

**Verified** by rendering both templates, unless marked.

| | Glimmer 1.0 | Glimmer 1.5 |
|---|---|---|
| Text beside a call, sent back in the same message | Dropped | Kept, as a `commentary` message |
| The same text in a message of its own | Kept, as an answer to `user` | Kept, but as an answer that ended the turn |
| Earlier thoughts | All kept | All kept |
| A thought with nothing after it | An empty answer is added | Nothing is added |
| Name of the field for a thought | `reasoning_content` | `reasoning_content` or `reasoning` |
| Strength of reasoning | `reasoning_strength`, default `high` | `reasoning_effort`, default `xhigh`. Another value is an error |
| Date in the system message | Only when the app sends no system message | Always, before the app's own text. An empty `current_date` leaves it out |
| What the template adds to the app's system message | Strength, tools, recipients | Also "You are an open source large language model trained by Meta Superintelligence Labs", a knowledge cutoff, and what each recipient is for |
| A later system message | Gets the strength, tools, and recipients again | Stands as it is |
| Several calls in one answer | Rendered. Meta says not supported | The prompt explains how to |
| Format of a call and its result | XML-like, result under the tool's name | The same |
| `<\|`, `<image>`, and `<video>` in any text | As they are | A space is put in |
| Input | Text, images | Text, images, video |

There are no built-in tools. New, and unused by samsin: the role `developer`, tools grouped in namespaces, tools whose full description is loaded later through a `tool_search`, and a time stamp on a person's message.

**Two calls to the same tool can only be told apart by order**, in both versions: the prompt has the tool's name with each result, and no ID. Meta asks for the results "in the order of the calls". This matters if samsin sends results in the order they arrive.

**What a test would be expected to show that 1.0 did not:**

1. **Text beside a call survives in the same message.** Samsin's rule for 1.0, a message of its own, would be wrong for 1.5: the model would see a finished answer where it had said a passing remark. The prototype applies that rule by the exact name of 1.0, so 1.5 would not get it.
2. **Fewer turns that stop after "I'll look that up".** 1.0 did so in 11 of 22 tries. 1.5 has a separate recipient for such remarks (**Likely**).
3. **Two calls in one answer without being told** (**Likely**, from the prompt).
4. **The cache breaks at midnight with a system message too**, unless the app sets `current_date` (**Likely**, from the template). This is the one new demand on an app.
5. **The order of a remark and a thought may be lost.** The model can write a thought, a remark, and another thought before a call. The server returns one `content` and one `reasoning`. Whether a stream keeps the order is **Unknown**.

One user counted a remark on about 15% of the model's tool calls, and always on the first ([#75696](https://github.com/vllm-project/vllm/pull/75696), a comment).

So 1.5 fits the records as they are. It is a real case of text between calls, where 1.0 needed a rule of its own. No need for a new field was found.

### Options

**A. Run it now on vLLM 0.35.0, for text.** A copy of `glimmer1.py` with another name and revision, on the A100 at 2.69 an hour.

- For: the least work, the image we already pin, and the parser we already tested. Modal's credits pay for it until 2026-12-31.
- Against: images would be wrong without an error, so they must be turned off or left out of the tests. Another 60 GB in a volume.

**B. Run it now on a pinned nightly.** The same GPU and price.

- For: images and video too. The parser is the same as in A.
- Against: a build that nobody released, on one server while the others stay on 0.35.0. Fixes to the pin are ours to follow.

**C. NVFP4 on an L40S, on the nightly.** 1.99 an hour.

- For: cheaper, and what people run at home.
- Against: the least certain to start, and saves 0.70 an hour.

**D. Wait for a release.** Costs nothing.

- For: no pre-release.
- Against: 0.36.0 will likely not have it, so the wait may be for the version after, with no date. The credits end first. For text, A already uses a release.

**E. A hosted endpoint, such as DeepInfra.** Cents for a test.

- For: no server, and it shows how a host treats earlier thoughts.
- Against: everything listed as hidden above, 4-bit weights, a new account and key, and no credits.

**F. Skip it.** Costs nothing.

- For: 1.0 already covers the format, and Inkling 2 Mini already keeps text beside a call.
- Against: Meta's current model stays untested, and the points 1 to 5 stay inferred.

1.5 could also replace 1.0 instead of standing beside it. That would keep the cost of a full test run the same, and lose the only tested model that drops text beside a call.

### Unknown

- Whether it starts on our server as it is, how fast it answers, and how it reads another model's thoughts.
- Whether 0.36.0 will get the support after all, and when it comes.
- Whether a follow-up reads the last answer from the cache, which 1.0 did not.
- Whether the nightly starts at Modal.

### Sources

All fetched on 2026-12-24. Pages marked * were read through a tool that summarizes them.

- https://huggingface.co/meta-models/Muse-Glimmer-1.5-30B (card, `GETTING_STARTED.md`, configuration, and template), its quantized versions, and https://huggingface.co/meta-models/Muse-Glimmer-30B
- https://dev.meta.ai/docs/muse-glimmer/settings *, https://dev.meta.ai/docs/muse-glimmer/deploy *, https://dev.meta.ai/docs/muse-glimmer/prompting *
- https://github.com/meta-models/muse-inference
- vLLM: https://github.com/vllm-project/vllm (releases, tags, the branch `releases/v0.36.0`, the source at `v0.35.0` and `82b5942d`, the recipe for 1.5, and the issues and pull requests linked above), https://hub.docker.com/r/vllm/vllm-openai/tags, https://wheels.vllm.ai/nightly/vllm/
- SGLang: https://github.com/sgl-project/sglang/blob/main/docs/cookbook/autoregressive/Meta/MuseGlimmer1.5.mdx, and its releases
- llama.cpp issues [#35250](https://github.com/ggml-org/llama.cpp/issues/35250) and [#35393](https://github.com/ggml-org/llama.cpp/issues/35393)
- Ollama: https://ollama.com/library/muse-glimmer-1.5/tags, and [#20855](https://github.com/ollama/ollama/pull/20855)
- https://modal.com/pricing, and `modal endpoint library`
- https://openrouter.ai/api/v1/models/meta/muse-glimmer-1.5/endpoints
- https://getdeploying.com/llms/muse-glimmer-1.5
- https://docs.hetzner.com/ai/inference-api/models/models-and-licences
