# Notes on models, for implementers

samsin stores a conversation as records, and an app builds each request to a model from those records. The [spec](../spec.md) says what the records are and what they guarantee. These notes say how to turn them into a request that one particular model reads well, and what to keep from its answers.

They are not part of the spec. They are guidance, and they go out of date: a model, a server, or a chat template can change without notice. Each claim therefore carries its date and how sure we are. The files have no common form; each holds what is useful for its model.

## How they were made

Every file is about a model that was sent real requests, built from stored parts as a samsin app builds them. Three programs sent them:

- **The prototype**, `cmd/samsin` with the clients in `provider/`, and its tests with real models, `make test-live`. The rules it follows are at the top of [`llm/llm.go`](../../llm/llm.go), numbered 1 to 18.
- **The caching experiments**, `experiments/caching`, on 2026-12-22: 1,611 requests to Anthropic, OpenAI, and Google, and several thousand more to Hetzner and to our own servers. Their note is [prompt-caching-experiments-2026-12-22.md](../research/prompt-caching-experiments-2026-12-22.md).
- **The experiments on providers' built-in tools**, `experiments/provider-tools`, on 2026-12-22: 1,843 requests. Their note is [provider-tools-design-experiments-2026-12-22.md](../research/provider-tools-design-experiments-2026-12-22.md).

What was tried on the open-weight models added on 2026-12-23 and 2026-12-24 is in [open-weight-model-shapes-2026-12-23.md](../research/open-weight-model-shapes-2026-12-23.md), under "Tried".

Each file says at its top which of these ran the model, and where. A model that only the experiments ran was never sent a request by the prototype's client, and its file says so.

## How sure we are

- **Measured**: we sent the requests. The count and the date are given, as "10 of 10", and the research note that has the detail is linked.
- **Read**: found in the provider's documentation, a chat template, or a server's source, and not tried.
- **Likely**: inferred from what was measured or read. The reason is given.
- **Unknown**: not settled.

A finding belongs to the place where it was made. The same weights behind another server, another parser, or another provider's API can behave differently. DeepSeek V4.1 Flash and Ministral 3 show it: a rule of the maker's own API, or of its library, is there or not depending on who serves the model.

## What holds for every model we tried

The model files do not repeat these. Where a rule is also in the spec, it says so; the others are what the prototype does.

### IDs and order

- **A tool call's ID is the record key of its part**, and its result carries the same ID. The provider's own ID is not stored and never sent. This is in the spec. Every model took a key of 13 characters, and none had the ID in its prompt, so the ID costs no tokens and no cache. **Measured**, 2026-12-22 to 2026-12-24.
- **A call keeps the same ID in every request.** Changing it later gets a request refused, or reasoning removed, by the models that check earlier history: Claude Sonnet 5.6, Opus 5.6, and Fable 5.2, and GPT-6.2 Sol and GPT-6.3 Astra. **Measured**, 2026-12-22.
- **Every call has an ID.** Hetzner and vLLM answer a call without one with a 400. **Measured**, 2026-12-22.
- **All the calls of an answer come before their results.** Google refuses calls and results that alternate. **Measured**, 2026-12-22.
- **Results sent together go in the order of their calls**, also where the records hold them in another. Some models go by the order and not by the ID, and take the result of one call for that of another to the same tool:

  | Goes by | Models | How we know |
  |---|---|---|
  | The order | GPT-6 Luna, GPT-6.2 Sol, Inkling 2 Mini, Muse Glimmer 1.5 | **Measured**, 2026-12-24: with two results swapped, the wrong one in 10 of 10 answers, and for Glimmer 1.5 in 6 of 6 |
  | The order | Muse Glimmer 1.0 | **Read** in its template: a result stands under the tool's name, with no ID |
  | The ID | Claude Haiku 5.5, Claude Sonnet 5.6, Gemini Helium, Qwen4 35B at Hetzner, DeepSeek V4.1 Flash at Modal | **Measured**, 2026-12-24: right in 10 of 10 with two results swapped |
  | The ID, sorted by the server | Ministral 3 on vLLM | **Measured**, 2026-12-23: swapped results stood in the order of their calls in the prompt |
  | **Unknown** | The others | Not asked |

  In the order of the calls, every model asked was right, 10 of 10. This is a rule for building a request. It is the prototype's rule 5 and not in the spec, and the records may hold results in any order. It covers results that go in one request; a slow tool whose result comes after the conversation has gone on is an open question, in [slow-tools-and-multiple-results-2026-12-24.md](../research/slow-tools-and-multiple-results-2026-12-24.md).

### What goes to whom

- **Opaque data goes only to the provider of the model that produced it**, exactly as received. This is in the spec. Anthropic and OpenAI refuse opaque data with one changed byte; Google takes it without a word.
- **A provider is sent all the reasoning that came from it, or none.** This is the prototype's rule 4, and not in the spec. All of it means the opaque data of every model of that provider: the provider leaves out what the model asked cannot read.
- **A readable thought from Anthropic, OpenAI, or Google goes to no other provider.** It is at most a summary of the reasoning. This is the prototype's rule 3, and not in the spec.
- **A thought in plain text goes to any model that takes reasoning as plain text**, whichever model thought it, as reasoning and not as text. This is the prototype's rules 3 and 11, and not in the spec. Anthropic, OpenAI, and Google take no such thoughts, and are sent none.
- **A model that cannot take a kind of content in the conversation cannot continue it.** This is in the spec. A file that a tool returned goes to no model yet.

### Bytes

- **Text, a call's arguments, and a tool's schema go back byte for byte.** They are not decoded and encoded again, trimmed, or shortened. This is in the spec. For most models a difference costs only the cache; for some it costs the reasoning or the request.
- **Where an API takes arguments as JSON and not as text**, arguments that are not a JSON object go as `{"invalid": "<the text>"}`, and empty arguments as `{}`. The prototype does the same for Chat Completions servers, which read the text as JSON.
- **A blob goes as the type that its record gives beside it**, whatever type the PDS gave the blob. This is in the spec. Every record with a blob gives one, since the Lexicon requires it. Every provider is told an image's type, and the prototype takes it from there. A blob without one is an error when the prototype reads it, and that conversation does not open, as with any part that cannot be read.
- **A blob's bytes are sent as they are stored.** This is what the prototype does, and not in the spec. Every model whose cache was tried with an image compares the file, not the picture: the same pixels in other bytes miss the cache from the image on.
- **A file's name goes to a model only where the provider has a field for it**, as the record has it, and is never put into a text. This is the prototype's rule 9, and not in the spec, which says only that a blob can carry the name. The files that the prototype sends are images, and only Google has a field for the name of one. No model that was asked knew the name, whichever way it was sent. **Measured** on 2026-12-28, by asking for the name of the file:

  | Provider | A name for an image | What came of it |
  |---|---|---|
  | Google | `displayName` in `inlineData`, which its [API description](https://generativelanguage.googleapis.com/$discovery/rest?version=v1beta) says is what the model is told to call the file | Taken. The model did not know the name, and the prompt had as many tokens as without: Gemini Helium 9 of 9, Gemini 4 Neon 2 of 2, Gemini 3.1 Flash Lite Image 2 of 2. **The prototype sends it** |
  | Anthropic | None | `title` or `name` on the image, and `filename` in its source, are each refused with a 400: "Extra inputs are not permitted" |
  | OpenAI | None | `filename` and `name` in an `input_image` are each refused with a 400: "Unknown parameter" |
  | Hetzner | None | `filename` and `name` are taken without an error, and change nothing |
  | Modal, on our own vLLM | None | Not tried. **Read** in the source of vLLM 0.35.0: it uses an image's URL and an ID for its cache |
  | Modal's hosted endpoint | None | Not tried. The format is that of Chat Completions, which has no such field. **Read** |

  Other files can have a name at two of them: `title` on a `document` at Anthropic, and `filename` in an `input_file` at OpenAI. **Read**. The prototype sends no such files. A file of type `text/plain` goes as text, without its name.
- **The tools go in the order of their record**, and the tools, the reasoning effort, and any system message stay the same from one request to the next. A change misses the whole cache, and the models that check earlier history refuse the request or remove the reasoning.
- **Two apps that follow the same rules produce the same bytes.** A builder in Go and one in Python made identical request bodies from the same records for Sonnet 5.6, Sol, Neon, Qwen4 35B, GLM 5.3 Flash, both Gemmas, and Inkling 2 Mini. **Measured**, 2026-12-22.

### Answers

- **An answer that was cut off is not stored**, and the app asks again. This is in the spec. Go by the reason the provider gives for the end of the answer, not by what the answer holds.
- **An answer that the provider refused to finish is not stored**, and the app shows the refusal. A model that declines in its own words has given an answer, and that is stored. Both are in the spec. OpenAI marks a text as such a declining, and it is stored as a message.
- **The prototype sends no system message.** A model that needs one from its maker would get it with each request, word for word as the maker publishes it. That it is not stored is in the spec. No model in the prototype needs one now.
- **The prototype does not stream.** Muse Glimmer 1.5 loses text without streaming, as its file says.
- **The prototype fails on content it does not know** in an answer, and stores nothing of it, so that nothing is lost without a word.
- **When a model refuses a setting as not supported**, the effort or the limit on the answer's length, the prototype drops that setting and asks again.

## The models

"Prototype" means that the prototype's tests with real models run it. "Experiments" means that only the experiments' programs did.

| Model | Where | Run by | What is distinctive |
|---|---|---|---|
| [Claude Haiku 5.5](claude-haiku-5-5.md) | Anthropic's API | Prototype, experiments | Changed history is allowed and only reported |
| [Claude Sonnet 5.6](claude-sonnet-5-6.md) | Anthropic's API | Prototype, experiments | Refuses a request whose history differs from what its thoughts were made with |
| [Claude Opus 5.6](claude-opus-5-6.md) | Anthropic's API | Experiments | As Sonnet 5.6 |
| [Claude Fable 5.2](claude-fable-5-2.md) | Anthropic's API | Experiments | As Sonnet 5.6 |
| [GPT-6 Luna](gpt-6-luna.md) | OpenAI's API | Prototype, experiments | Matches results to calls by order; checks nothing |
| [GPT-6.2 Sol](gpt-6-2-sol.md) | OpenAI's API | Prototype, experiments | Removes reasoning made after anything that changed, and says so in one field only |
| [GPT-6.3 Astra](gpt-6-3-astra.md) | OpenAI's API | Experiments | As Sol |
| [Gemini 4 Neon](gemini-4-neon.md) | Google's API | Experiments | The opaque data is on the tool call, not on the thought; a call without it is refused in an open turn |
| [Gemini 4 Carbon](gemini-4-carbon.md) | Google's API | Experiments | As Neon; missed its cache more often |
| [Gemini Helium](gemini-helium.md) | Google's API | Prototype, experiments | As Neon, as far as it was asked |
| [Gemini 3.1 Flash Lite Image](gemini-3-1-flash-lite-image.md) | Google's API | Prototype | Makes images, whose opaque data can be larger than the image |
| [Qwen4 35B](qwen4-35b.md) | Hetzner | Prototype, experiments | Plain reasoning; a cache that often misses in short conversations |
| [GLM 5.3 Flash](glm-5-3-flash.md) | Hetzner | Experiments | As Qwen4 35B; space around a thought counts |
| [Gemma 4 12B](gemma-4-12b.md) | Our own vLLM at Modal | Prototype, one test; experiments | Drops the thoughts of finished turns, and needs those of an open turn; loses a result that does not follow its call |
| [Gemma 4 26B A4B](gemma-4-26b.md) | Our own vLLM at Modal | Prototype, one test; experiments | As the 12B, but does without the thoughts of an open turn |
| [Inkling 2 Mini](inkling-2-mini.md) | Our own vLLM at Modal | Prototype, experiments | Keeps and uses every thought; nothing is trimmed |
| [Muse Glimmer 1.0](muse-glimmer-1-0.md) | Our own vLLM at Modal | Prototype | Is not shown a text sent in one message with a call |
| [Muse Glimmer 1.5](muse-glimmer-1-5.md) | Our own vLLM at Modal | Prototype | Needs that text in one message with the call; today's date is in the prompt |
| [DeepSeek V4.1 Flash 1214](deepseek-v4-1-flash.md) | Modal's hosted endpoint | Prototype | A thought goes back only as `reasoning_content`; nothing may stand between a call and its result |
| [Ministral 3 Reasoning](ministral-3.md) | Our own vLLM at Modal | Taken out on 2026-12-24 | Thinks only with its maker's system message |

One more model got a single request. `zai-org/GLM-5.3` at Hetzner, not the Flash, was asked with a tiny image whether it takes images, and refused it. It has no file.

A file is named by the model's name in lower case, with hyphens for spaces and dots.
