# The providers' Go SDKs, and whether they keep samsin's rules

Markus asked on 2026-12-23 whether the prototype, a Go command-line program, could use the providers' own SDKs, which of them GAI uses, and whether newer versions exist, including new major versions on new module paths. This note answers that, and checks each SDK at its newest version against the rules in [`docs/spec.md`](../spec.md) and the [caching experiments](prompt-caching-experiments-2026-12-22.md).

## Summary

| Provider | Module | In GAI | Newest, 2026-12-23 | Released | Go | Keeps the rules? |
|---|---|---|---|---|---|---|
| Anthropic | `github.com/anthropics/anthropic-sdk-go/v2` | v1.84.0, on the old path | **v2.27.0** | 2026-12-22 | 1.25 | Reading: yes. Sending: a call's arguments keep their order and numbers but lose their spacing, unless the app supplies the request body itself |
| OpenAI | `github.com/openai/openai-go/v4` | v3.88.0, on `/v3` | **v4.15.0** | 2026-12-20 | 1.26.0 | Yes. A reasoning item needs one workaround to go without an `id` |
| Google | `google.golang.org/genai` | v1.75.0 | **v1.85.0** | 2026-12-18 | 1.25.0 | No. A call's arguments are decoded into a map when read, and the received text is lost |
| Hetzner, our vLLM servers | `github.com/openai/openai-go/v4` with a base URL | v3.88.0, with a `BaseURL` option | **v4.15.0** | 2026-12-20 | 1.26.0 | Yes, with the non-standard members read and written as extra fields |

- **GAI is a major version behind on two of the three.** Anthropic's v2 sends API version `2026-10-21`, the one our experiments used; v1 sends `2023-06-01`.
- **Google has no new module path, but a breaking change inside v1.** From v1.78.0 the Gemini API defaults to `v1` instead of `v1beta`. Our experiments used `v1beta`.
- **The only SDK that cannot keep a rule by its own means is Google's.** The way out is to read the response body beside the SDK, in the HTTP client.
- **All three take an HTTP client from the caller**, so every request and response can be logged as it was on the wire. OpenAI's v4 has one exception, for plain HTTP to the same machine.

## What was checked, and how

- **Versions.** The Go module proxy, `/@latest` and `/@v/list`, for each module and for its later major versions until one did not exist; the version tab on pkg.go.dev; and the releases on GitHub. The three agreed for the current modules.
- **Rules.** The source of each SDK at its newest version, and a small test program that called each SDK with a made-up HTTP client. That client returned prepared responses and kept the request it was given. Nothing was sent to any model API, so what the providers accept is taken from the experiments, not tested here.

The arguments in the test were chosen to show any change. They have members out of alphabetical order, uneven spacing, `<`, `>`, and `&`, one letter written both plainly and as an escape, a 20-digit integer, `1.0`, and `1e2`:

```json
{"b": 1,  "a":"x <y> & é \u00e9 \/ ", "n": 12345678901234567890, "f":1.0, "p": 1e2}
```

**Markers.** **Verified**: read in source, documentation, or the proxy, or seen in the test program. **Likely**: inferred, with the reason. **Unknown**: not settled.

## Which SDKs GAI uses

**Verified**, from [`go.mod`](https://github.com/maragudk/gai/blob/main/go.mod) on `main`, at commit `a495533` of 2026-11-25:

| GAI package | Module | Version | API it calls |
|---|---|---|---|
| `clients/anthropic` | `github.com/anthropics/anthropic-sdk-go` | v1.84.0 | Messages |
| `clients/openai` | `github.com/openai/openai-go/v3` | v3.88.0 | Chat Completions |
| `clients/google` | `google.golang.org/genai` | v1.75.0 | generateContent, on the Gemini API or Vertex AI |

GAI does not use the Responses API; that is its open [issue 393](https://github.com/maragudk/gai/issues/393). `clients/openai` takes a `BaseURL`, so it can reach servers that copy OpenAI's API.

## Versions and module paths

All **Verified**.

| Module path | Newest | Released | Note |
|---|---|---|---|
| `github.com/anthropics/anthropic-sdk-go` | v1.84.0 | 2026-10-20 | The last v1. GAI has it |
| `github.com/anthropics/anthropic-sdk-go/v2` | v2.27.0 | 2026-12-22 | v2.0.0 was released 2026-10-21 |
| `github.com/anthropics/anthropic-sdk-go/v3` | none | | The proxy answers 404 |
| `github.com/openai/openai-go` | v1.12.0 | 2025-07-30 | |
| `github.com/openai/openai-go/v2` | v2.7.1 | 2025-09-30 | |
| `github.com/openai/openai-go/v3` | v3.111.0 | 2026-12-01 | GAI has v3.88.0, of 2026-10-26 |
| `github.com/openai/openai-go/v4` | v4.15.0 | 2026-12-20 | v4.0.0 was released 2026-12-02 |
| `github.com/openai/openai-go/v5` | none | | 404 |
| `google.golang.org/genai` | v1.85.0 | 2026-12-18 | GAI has v1.75.0, of 2026-10-14 |
| `google.golang.org/genai/v2`, `/v3`, `/v4` | none | | 404 |
| `github.com/google/generative-ai-go` | v0.20.1 | 2025-05-02 | Google's older SDK. Archived, its last release is titled "Deprecated". GAI does not use it |

The first request for Anthropic's `/v3` got an empty answer with status 200 while its version list said there was none; a second got a 404.

All three SDKs are released often: Anthropic's v2 reached its 27th minor version in two months.

### What changed in the new versions

**Anthropic v2** (**Verified**, [migration guide](https://platform.claude.com/docs/en/api/migration-2026-10-21)). It moves to API version `2026-10-21`. `temperature`, `top_p`, and `top_k` are gone from the SDK, and the API answers them with a 400. `MessageParam` is now a union with one type for each role.

**OpenAI v4** (**Verified**, `docs/MIGRATION_4.0.0.md` in the module). For the prototype two changes matter. A request with a key must use HTTPS. And a header set for one call now wins over one set as a typed parameter. Assistants, Threads, and Videos are removed.

**Google v1.78.0** (**Verified**, `CHANGELOG.md`). The default API version went from `v1beta` to `v1`. The changelog says this is a breaking change shipped in a minor version on purpose. The `-latest` model names, some preview models, context caching, and the Live API are not on `v1`. `APIVersion: "v1beta"` in the client's options restores the old behaviour. The README also warns that v2.0.0 will remove some arguments of the video methods.

## Findings per SDK

### Anthropic, v2.27.0

**Tool call arguments.**

- *Reading* is exact. `ToolUseBlock.Input` is a `json.RawMessage` (`message.go`, line 7341), and it held the received text byte for byte. **Verified**.
- *Sending* is not. `ToolUseBlockParam.Input` is an `any`, so a `json.RawMessage` can be given. The order of the members, the 20-digit integer, `1.0`, `1e2`, and `\u00e9` all came through. But the SDK removed the spaces between the members, and wrote `<`, `>`, and `&` as `\u003c`, `\u003e`, and `\u0026`. **Verified**. The same happened with the SDK's `param.Override` and with `option.WithJSONSet`, both given raw JSON.
- What it costs: the experiments found that spacing inside the arguments has no effect at Anthropic, on the cache or on acceptance. The escaped characters mean the same string to any JSON reader, so an effect is unlikely, but that was not measured (**Likely** none).

**Text and opaque data.** Text came back with its spaces and line break. When sent it is the same string, with the same three characters escaped. `signature` is a plain string both ways, and a thought can be sent with empty text and its signature. **Verified**.

**Unknown members.** `RawJSON()` on the message returned the whole body, byte for byte, and each content block has its own. `ToParam()` even kept a made-up member of a thought. Requests take unknown members through `SetExtraFields` and `option.WithJSONSet`, and beta headers through `option.WithHeaderAdd`. **Verified**. `input_transformations` has a typed member only in the `Beta` types; elsewhere it is read from `RawJSON()`.

**API surface.** Adaptive thinking, top-level `cache_control`, and the counts `cache_read_input_tokens` and `cache_creation_input_tokens` are typed. **Verified**.

**Streaming.** The arguments arrive as pieces of text, and the SDK's `Accumulate` joined them into exactly the received text. It also collects thoughts and signatures. **Verified**.

**HTTP.** `option.WithHTTPClient` and `option.WithMiddleware` are both there, and a client that refuses redirects was respected. Two defaults to know: failed requests are retried twice, which `option.WithMaxRetries(0)` turns off, and OpenTelemetry spans are on, without message content. **Verified**.

**Workaround for exact sending.** Either of two, both **Verified** to send the arguments byte for byte:

- `option.WithRequestBody` with a body the app has built. The SDK then does the address, key, headers, retries, and response, and the request types go unused. In streaming it only appends `"stream":true`.
- A middleware that swaps a placeholder for the arguments just before sending. It keeps the types, and is more awkward: every call needs a placeholder that can occur nowhere else.

### OpenAI, v4.15.0, Responses API

**Tool call arguments.** Exact both ways. `arguments` is a JSON string in OpenAI's API and a Go `string` in the SDK, so nothing decodes it. **Verified**.

**Text and opaque data.** Text, `encrypted_content`, and `phase` came back and went out unchanged. The message type `EasyInputMessageParam` takes a `phase` without an item ID. **Verified**.

**The reasoning item's `id`.** The experiments found that a reasoning item must be sent without an `id`. The SDK marks it as required, and sends `"id":""` when it is not set. This removes it, **Verified**:

```go
item.SetExtraFields(map[string]any{"id": param.Omit})
```

Whether OpenAI would accept the empty `id` was not tested.

**Unknown members.** `RawJSON()` gave back the body and each output item byte for byte. Raw JSON can stand in for a typed item through `param.Override`, and `option.WithJSONSet` and `SetExtraFields` add unknown members. `option.WithRequestBody` sends a body as given. **Verified**.

**API surface.** `store: false`, reasoning items, `input_transformations`, and the counts `cached_tokens` and `cache_write_tokens` are typed. **Verified**.

**Streaming.** The finished item in `response.output_item.done` had the exact arguments, and `response.completed` carries the whole response as raw JSON. The SDK's own comment warns that `encrypted_content` may be incomplete in `response.output_item.added`, so it should be read from the `done` event. **Verified**.

**HTTP.** A client and middleware can be supplied, and refusing redirects was respected. Two retries are the default. **Verified**. The exception for plain HTTP is described under Hetzner and vLLM.

### Google, genai v1.85.0

**Tool call arguments.** Not exact when read. `FunctionCall.Args` is a `map[string]any` (`types.go`), and every response passes through a map before it reaches the caller (`deserializeUnaryResponse` and `iterateResponseStream` in `api_client.go`). Encoded again, the test arguments became:

```json
{"a":"x \u003cy\u003e \u0026 é é / ","b":1,"f":1,"n":12345678901234567000,"p":100}
```

The members are sorted, the spacing and the escapes are gone, `1.0` became `1`, and **the long integer has another value**. **Verified**, streamed and not.

What it costs: the experiments found that Google does not count the order of the arguments for its cache and checks nothing. So this is not a cost at Google. It breaks the spec's rule that the arguments are stored as received, and it can change a value.

**Opaque data.** `ThoughtSignature` is a `[]byte`: the SDK decodes the base64 and encodes it again. The test signature came out the same on text, a function call, and an image. Any signature in standard base64 with padding will. **Verified** for that form; what Google's real signatures look like was not checked here.

**Unknown members.** They are lost from responses: a made-up member of a part did not survive, the types have no raw JSON, and `SDKHTTPResponse.Body` was empty. Requests take them through `HTTPOptions.ExtraBody` or `ExtrasRequestProvider`, a function that edits the body as a map. **Verified**. Set on the client instead of on the call, `ExtrasRequestProvider` was silently never called.

**API surface.** Thought signatures, inline image data as bytes, and `cachedContentTokenCount` are typed. **Verified**.

**HTTP.** `ClientConfig.HTTPClient` takes a client, and refusing redirects was respected. There is no middleware, so logging goes in the client's transport. There are no retries unless asked for. But the SDK continues an unfinished answer by itself, with further requests that are billed; `AutomaticContinuation` set to false turns it off. **Verified**.

**Workarounds.**

- *Reading*: the app's own HTTP transport keeps a copy of the body, and the app takes the arguments from there. The app then parses the response a second time and matches its calls to the SDK's, which leaves little for the SDK to do. **Likely** workable; the test program did not build it.
- *Sending*: `ExtrasRequestProvider`, set on the call, can put a `json.RawMessage` in place of the arguments. Order and numbers were then kept, with spacing removed and three characters escaped, as at Anthropic. **Verified**. It depends on the Go types inside the SDK's body map, which are not documented. For exact bytes the transport has to rewrite the body.

**The Interactions API.** The README now calls it the primary way to build with Gemini. The SDK has it as a separate, generated package. It does not solve the problem: `FunctionCallStep.Arguments` is a `map[string]any` too, and the test arguments came back changed in the same way. It does give the raw response body, in `HTTPMeta.Response`. **Verified**, not streamed. In its stream the arguments arrive as pieces of text (`ArgumentsDelta.Arguments` is a string), which should be exact (**Likely**, from the type). Our experiments covered generateContent only.

### Hetzner and vLLM, with OpenAI's SDK

The SDK's Chat Completions client with `option.WithBaseURL` fits. No other official SDK is needed.

| Need | How | |
|---|---|---|
| Arguments | A Go `string` both ways, exact | **Verified** |
| Read `message.reasoning` | `message.JSON.ExtraFields["reasoning"].Raw()`, then decode the JSON string. Exact | **Verified** |
| Send `reasoning` back | `SetExtraFields` on the assistant message. The same string, with `<`, `>`, and `&` escaped | **Verified** |
| `return_token_ids` | `SetExtraFields` on the request | **Verified** |
| `prompt_token_ids`, `token_ids`, `created_cache_tokens` | `JSON.ExtraFields` at the level where each stands | **Verified** |
| `cached_tokens`, `reasoning_effort` | Typed | **Verified** |
| Streamed reasoning | `ExtraFields` on each `Delta`. Exact | **Verified** |

**What breaks.**

- **The helpers drop reasoning without a word.** `message.ToParam()`, the usual way to send an answer back, leaves `reasoning` out, and `ChatCompletionAccumulator` does not collect it. An app must join the pieces and set the field itself. **Verified**. Forgetting this gives no error, and the experiments show the cost: without the reasoning of an open turn, Gemma 4 12B finished it rightly in 1 of 16 tries.
- **Plain HTTP with a key is refused**, before anything is sent, from v4 on. `option.WithUnsafeAllowHTTP` allows it only to the same machine, and then **the SDK ignores the caller's HTTP client**. Middleware still runs, so logging belongs there. Without a key, plain HTTP worked and used the caller's client. **Verified**. This affects a vLLM on one's own machine, or on a home network, that is given a key. A server reached over HTTPS is not affected.

## What this means for the prototype

Three ways are open. All of them keep the rules; they differ in how much of the SDK is left once they do.

**A. SDKs everywhere.** Four providers through three modules.

- Anthropic: the types for reading, and `WithRequestBody` or the small loss of spacing for sending. Whether that loss is acceptable is a question for Markus, since the spec names spacing.
- OpenAI, Hetzner, and vLLM: the types, with the workarounds above.
- Google: the SDK, plus a transport that keeps the body, plus a second parse.
- *For*: errors, retries, streaming, and new API members come from the providers. It answers Markus's question about SDKs most fully.
- *Against*: Google's part is awkward, and three SDKs change often.
- *Feeds back into GAI*: the most. Both major upgrades, thoughts with signatures ([issue 250](https://github.com/maragudk/gai/issues/250) and [issue 256](https://github.com/maragudk/gai/issues/256)), the Responses API (issue 393), and reasoning from open-weight servers.

**B. SDKs for Anthropic and OpenAI, plain HTTP for Google.** Hetzner and vLLM go through OpenAI's SDK.

- *For*: each SDK is used where it keeps the rules, and the Google part is one request type and one response type with `json.RawMessage` for the arguments. The experiments already call Google that way.
- *Against*: two styles in one program. Google's streaming, errors, and retries have to be written.
- *Feeds back into GAI*: the same as A for two providers. For Google, evidence that `genai` cannot give the arguments as received, and a pattern for going round it.

**C. Plain HTTP everywhere.** As the experiments do.

- *For*: the exact bytes are in the app's hands for every provider, in one style, with no dependency that moves. The experiments' code shows the request shapes.
- *Against*: streaming, errors, and retries are written four times. It does not try out the SDKs, which Markus suggested.
- *Feeds back into GAI*: the least directly, since GAI is built on the SDKs. It would still show what GAI's types need to hold.

**For GAI, whichever way is chosen.** All **Verified** in its source:

- Its `ToolCall.Args` is already a `json.RawMessage`, so its own type can hold the arguments as received. The Google client loses the text, by encoding the SDK's map; the other two keep it when reading.
- It has nowhere to put a `signature`, `encrypted_content`, `phase`, or `thoughtSignature`. The Anthropic client returns an error when given a thought, and the OpenAI client skips it.
- The OpenAI client neither reads nor sends `reasoning`.
- None of its clients takes an HTTP client from the caller.
- Moving `genai` past v1.77 changes its API version to `v1`, unless it sets one. It exports two preview models, `gemini-3-flash-preview` and `gemini-3.1-pro-preview`, and the changelog says that some preview models are not on `v1`. Whether these two are was not checked.

## Unknown

- Whether any provider treats `\u003c` differently from `<` in a request, for example in its cache. A run of the caching experiment with one escaped character would settle it.
- Whether OpenAI accepts a reasoning item with an empty `id`.
- Whether thought signatures and image output behave on Google's `v1` as they did on `v1beta`.
- Whether Google's real signatures always survive being decoded and encoded.
- How any of this behaves against the real APIs. The test program used prepared responses only.

## Sources

- Module proxy: `https://proxy.golang.org/<module>/@latest` and `/@v/list`, for the paths in the table of versions.
- pkg.go.dev, version tabs: [anthropic-sdk-go](https://pkg.go.dev/github.com/anthropics/anthropic-sdk-go?tab=versions), [anthropic-sdk-go/v2](https://pkg.go.dev/github.com/anthropics/anthropic-sdk-go/v2?tab=versions), [openai-go/v3](https://pkg.go.dev/github.com/openai/openai-go/v3?tab=versions), [openai-go/v4](https://pkg.go.dev/github.com/openai/openai-go/v4?tab=versions), [genai](https://pkg.go.dev/google.golang.org/genai?tab=versions).
- GitHub releases: [anthropics/anthropic-sdk-go](https://github.com/anthropics/anthropic-sdk-go/releases), [openai/openai-go](https://github.com/openai/openai-go/releases), [googleapis/go-genai](https://github.com/googleapis/go-genai/releases), [google/generative-ai-go](https://github.com/google/generative-ai-go/releases).
- Source of the three modules at the versions tested, as downloaded by Go. Anthropic: `message.go`, `messageutil.go`, `option/`, `packages/param/param.go`. OpenAI: `responses/response.go`, `streamaccumulator.go`, `option/unsafe_http.go`, `README.md`, `docs/MIGRATION_4.0.0.md`. Google: `types.go`, `api_client.go`, `models.go`, `common.go`, `CHANGELOG.md`, `README.md`, `interactions/`.
- Anthropic, [Migrating to API version 2026-10-21](https://platform.claude.com/docs/en/api/migration-2026-10-21).
- GAI, [source](https://github.com/maragudk/gai) and [open issues](https://github.com/maragudk/gai/issues).
- What the providers accept and cache: the [caching note](prompt-caching-experiments-2026-12-22.md).
- The test program was temporary and is not in the repository. The arguments it used are quoted above, so it can be written again.
