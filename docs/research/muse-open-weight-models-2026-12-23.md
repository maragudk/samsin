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
