# Record designs for providers' built-in tools, tried against the APIs

The [note of 2026-12-22 on built-in tools](provider-built-in-tools-2026-12-22.md) found, from documentation alone, that the providers' own tools do not fit samsin's tool set, and listed what a few real requests would settle. Later the same day a builder wrote a program that tries three candidate record designs for these tools against the real APIs: 1,843 requests, 7.16 US dollars. This note says what the program measured, gives the builder's recommendation, and ends with the questions that are Markus's to decide.

Nothing here is the design. Nothing in the spec or the Lexicons is changed. The candidates' Lexicon sketches are named under `org.samsin.sketch`, live in the experiment's directory, and are published nowhere. The earlier note describes the tools and their documented shapes, and this note does not repeat it.

**Terms.** A *provider-run tool* is one that the provider defines and runs itself, such as web search and code execution: the app receives the call and the result, and runs nothing. An *app-run built-in tool* is one that the provider defines and the app runs: OpenAI's `shell` and Anthropic's `bash`. A *function tool* is an ordinary tool that the app defines, as today's tool set holds it. An *item* is one element of a provider's answer: an output item at OpenAI, a content block at Anthropic, a part at Google. *Sealed* data is what only the provider can read: Anthropic's `encrypted_content`, `encrypted_stdout`, and `signature`, OpenAI's `encrypted_content`, and Google's `thoughtSignature`. An ellipsis in a shape, as in `ws_…`, stands for a value; no record quoted below is shortened.

**Markers.** Each claim carries one:

- **Verified**: the program ran it. The number of runs and the model are given. A run is one complete conversation unless the claim says requests.
- **Likely**: inferred from what was run; the reasoning is given.
- **Unknown**: not settled.
- **From the docs**: read in the providers' documentation for the earlier note, and not tried here.

## Summary

1. **Every candidate works at all three providers, with one exception.** A conversation that used web search, code execution, or a shell is accepted when rebuilt from the records, reads its cache, keeps its reasoning, and goes on, in `plain`, `kinds-id`, and `item` alike. **Verified**, 3 to 5 runs for each model, tool, and candidate; the table is under [Results](#results-at-one-provider).
2. **The exception is `kinds`, which gives a provider-run call the record key as its ID, and it fails at Anthropic only.** Sonnet 5.6 rejects the next request with a 400 in 3 of 3 search runs and 3 of 3 code runs. Haiku 5.5 accepts it and reports a mismatch on its thoughts. OpenAI and Google accept it. **Verified**.
3. **The cause is the ID, not the rebuilding.** `kinds-id` writes the same records as `kinds` and keeps the provider's own ID in the call's opaque content. Sonnet 5.6 accepts it in 3 of 3 search runs and 3 of 3 code runs, with a full cache read. **Verified**.
4. **For an app-run built-in tool the record key works as the ID**, at OpenAI (`shell_call.call_id`) and at Anthropic (`tool_use.id` for `bash`). **Verified**, 4 runs each on Sonnet 5.6, Sol, Haiku 5.5, and Luna, for each of three candidates; in 3 of the 4 on Sonnet 5.6 and on Sol the first turn was the one that needs thought.
5. **The provider's tool must stay declared.** With its calls sent back and the tool not declared, Sonnet 5.6 answers 400, Sol removes the reasoning, and every model misses its whole cache. **Verified**; counts under [Not declaring the tool](#not-declaring-the-tool).
6. **Anthropic takes a provider-run call back only as it came.** Leaving the call and its result out, or sending them as a function call or as text, is refused by Sonnet 5.6 in 3 of 3 runs each, while a thought of the same answer is sent. OpenAI and Google accept all of these. **Verified**.
7. **Another provider can be given what a provider-run tool did as a function call and result, or as text, and nothing sealed.** Every such request was accepted. With code, the second model had the output in either form and lacked it when it was left out. **Verified**, small models. Sonnet 5.6 disowned the output when it came as its own earlier text, in 2 of 2 runs, and used it as a function call and result.
8. **Little of a web search is readable.** OpenAI returns queries and addresses, Anthropic titles and addresses with the page text sealed, and Google queries and a block of HTML, with its sources outside the parts. **Verified**.
9. **Two things are stored by no candidate**: the request settings outside `tools` that these tools need, and Google's `groundingMetadata`, the only place where the sources of a Google search are. **Verified**, by reading the program.
10. **The builder's pick is `kinds-id`.** It is a recommendation, not a decision. The reasons are under [Comparison](#comparison-and-the-builders-pick).

## Method

**The program.** It is in [`experiments/provider-tools/`](../../experiments/provider-tools/README.md): Go, plain HTTP, no SDK. It has a short conversation with a model that uses one of the provider's own tools. It writes what comes back as JSON record files in a candidate's shape, each checked against that candidate's Lexicons before it is written. It reads the records back from disk, builds every next request from the records and the app's settings alone, and sends it.

**The scenario** is made up and harmless. A function tool, `read_page`, is always offered beside the provider's tool.

| Turn | Search | Code | Shell |
|---|---|---|---|
| 1, needs the provider's tool | the year Smeaton's lighthouse on the Eddystone rocks was first lit (1759) | characters 9 to 16 of the SHA-256 digest of a text that holds a random nonce | the output of `pwd` |
| 2, needs `read_page` and something from turn 1 | the lamps on a page, and the year again | the lamps, and the first four characters of the digest, or the word "unseen" | the lamps, and the directory again |
| 3 | "Thank you. Answer with the single word done." | the same | the same |

The program checks each answer and marks it right, wrong, or, for code, "unseen". For search it looks for the year, not the web address.

What a right answer to turn 2 shows differs by tool. With code, turn 2 asks for characters that only the tool's output holds, so a right answer shows that the model was given the output. With search and with a shell, what turn 2 asks for is in the model's own first answer too, so a right answer does not show that. Wherever this note says that a tool's result reached a model, it rests on the code runs.

No command that a model asks for is ever run: the program answers the shell call with a canned directory.

**A first turn that needs thought.** With the flag `-think`, turn 1 also asks for a sum to work out without tools, so that a model that thinks only when it must leaves a thought beside the tool's call. Without it, Sol returned no reasoning item next to a web search call. The `-think` runs are on Sonnet 5.6 and Sol.

**Models.**

| Provider | API | Model | Called below | Used for |
|---|---|---|---|---|
| Anthropic | Messages, version `2026-10-21`, beta header `thinking-binding-controls-2026-08-01` | `claude-haiku-5-5` | Haiku 5.5 | the bulk of the runs |
| Anthropic | the same | `claude-sonnet-5-6` | Sonnet 5.6 | a model that checks earlier history |
| OpenAI | Responses, `store: false` | `gpt-6-luna` | Luna | the bulk of the runs |
| OpenAI | the same | `gpt-6.2-sol` | Sol | a model that checks earlier history |
| Google | `generateContent` | `gemini-helium` | Helium | the bulk of the runs |
| Hetzner | Chat Completions | `Qwen/Qwen4-35B-A3B` | Qwen | a server that knows only function tools; second provider only |

Anthropic ran with adaptive thinking, summarized, at effort medium, and a top-level `cache_control`; OpenAI at effort medium with `include: ["reasoning.encrypted_content"]`; Google at `thinkingLevel` medium. The beta header adds `input_transformations` to Anthropic's responses and does not change what the model gets. The shapes were first explored with 3 requests on `claude-opus-5-6`, 4 on Sol, and 2 on `gemini-4-neon`. Google's Interactions API was not tried.

**How the tools were declared.**

| Provider | Search | Code | Shell |
|---|---|---|---|
| OpenAI | `{"type":"web_search","search_context_size":"low"}`, with `include: ["web_search_call.action.sources"]` | `{"type":"code_interpreter","container":{"type":"auto"}}`, with `include: ["code_interpreter_call.outputs"]` | `{"type":"shell","environment":{"type":"local"}}` |
| Anthropic | `{"type":"web_search_20260318","name":"web_search","max_uses":2}` | `{"type":"code_execution_20260521","name":"code_execution"}` | `{"type":"bash_20250124","name":"bash"}` |
| Google | `{"googleSearch":{}}`, with `toolConfig: {"includeServerSideToolInvocations": true}` | `{"codeExecution":{}}`, with the same `toolConfig` | none tested |

Anthropic's web search of that version filters dynamically by default: the model calls `code_execution`, and that code calls `web_search`. One search therefore makes two calls, one nested in the other.

**The four measures.**

- *Accepted*: every request of the conversation was answered with status 200.
- *Cache read*: the tokens a request read from the cache, as a share of the whole prompt of the request before it. 1.00 means all of it. The tables give the lowest share over the runs, at the second request of turn 2 and at turn 3.
- *Reasoning kept*: no 400, and nothing in `input_transformations`, the response field in which Anthropic and OpenAI report reasoning that they removed or let through although it did not match. Google has no such field, so for Helium this measure is acceptance alone.
- *Goes on*: turns 2 and 3 were answered, and the program marked the answers right. Only with code does that show that the model still had the tool's output, as said above.

**How a real cache miss was assured.** Each system prompt starts with a line that holds a random nonce, so no conversation shares a cache with another, and has enough made-up filler to pass the provider's minimum for caching. The first request of every conversation read 0 tokens at OpenAI and Google; at Anthropic the first search request reads what the server's own loop wrote within that request. That is from the builder's ledger, and the generated tables do not show it. The tables do show the second check: the probe that leaves the provider's tool undeclared read 0 in every accepted run at all three providers, where the unchanged request read the cache. **Verified**, with one gap: at Helium with search the unchanged request read 0 as well, in 4 of 4 runs, so there the comparison shows nothing.

**Probes.** Before turn 2, the program builds the first request of turn 2 from the same records in other ways, and sends each once: with the provider-run calls and results left out, with the tool undeclared, with both, with the calls and results as a function call and its output, with them as assistant text, and, from `kinds` records, with the bare record key as the ID and with no ID. An unchanged request comes first, to compare with. The first six are built from `plain` records, and the last two from `kinds` and `kinds-id` records. The probe that both leaves the calls out and leaves the tool undeclared showed nothing that the two alone did not, and has no table below. All but the unchanged and the undeclared request change only what a provider-run tool made. A shell conversation has nothing of the kind, so for a shell those probes sent the unchanged request again; they are not reported, and the program now skips them. The probes of one conversation share its cache.

**Runs left out.** Seven conversations at Helium with search failed through two bugs in the program, both since fixed, and are in no count below. It first sent `additionalProperties` in a function's `parameters`, which Google refused in 3 conversations. It then dropped the `thoughtSignature` of a function call, which Google refused in 4 with "Function call is missing a thought_signature in functionCall parts". The second is used below as a finding.

Nothing was refused by a model, no answer cited a provider's terms, and no answer stopped with `pause_turn`, in 1,843 requests. All 165 requests that a provider rejected got status 400; none got a 429 or a server error, so no rejection below is an outage in disguise.

## What the providers send

These are the shapes received in the conversations counted under [Results](#results-at-one-provider). **Verified**.

**OpenAI.**

- A search is one item, `web_search_call`, with `id` (`ws_…`), `status`, and `action`. A search action holds `type`, `queries`, `query`, and `sources`, a list of `{type: "url", url}`. Other actions are `open_page`, with a `url`, and `find_in_page`. The item holds no page text and nothing sealed. The answer's `output_text` carries `annotations` (`url_citation` with `start_index`, `end_index`, `title`, and `url`), and the message a `phase`.
- Code is one item, `code_interpreter_call`, with `id` (`ci_…`), `status`, `code`, `container_id` (`cntr_…`), and `outputs`, a list of `{type: "logs", logs}`. The call and its result are one item.
- A shell command is a `shell_call` with `id` (`sh_…`), `call_id` (`call_…`), `status`, `action` (`commands`, `max_output_length`, `timeout_ms`), and `environment`. The app answers with a `shell_call_output` that holds the `call_id` and a list of `{stdout, stderr, outcome}`.

**Anthropic.**

- A provider-run call is a `server_tool_use` block with `id` (`srvtoolu_…`), `name`, `input`, and `caller`. The caller is `{type: "direct"}`, or for a nested call `{type: "code_execution_20260120", tool_id}`, which names the call whose code made it.
- A search result is a `web_search_tool_result` with `tool_use_id`, `caller`, and a list of results, each with `title`, `url`, `page_age`, and `encrypted_content`. The page text is only in `encrypted_content`.
- The result of the code that searched is a `code_execution_tool_result` whose content has `encrypted_stdout`, `stderr`, and `return_code`. The result of plain code execution is a `bash_code_execution_tool_result` with a readable `stdout`. The call's name in that answer is `bash_code_execution`, not the declared `code_execution`.
- `thinking` blocks with a `signature` stand between these blocks, and some `text` blocks carry `citations`. The response has a `container` with `id` and `expires_at` beside the content.
- `bash` comes as an ordinary `tool_use` block with an ID that starts `toolu_`.

**Google.**

- A search is two parts: `toolCall`, with `toolType` (`GOOGLE_SEARCH_WEB`), `args` (the queries), and `id`; and `toolResponse`, with `toolType`, `id`, and a `response` that holds `search_suggestions`, a block of HTML. Each part has a `thoughtSignature`. The one on the `toolResponse` is 25 KB or more.
- Code is two parts: `executableCode`, with `language`, `code`, and `id`, and a `thoughtSignature`; and `codeExecutionResult`, with `outcome`, `output`, and `id`.
- The sources of a search are in no part. They come in `groundingMetadata` beside the content: `groundingChunks` with redirect addresses and site names, `groundingSupports`, `webSearchQueries`, and `searchEntryPoint`.

**Tokens.** These figures are the builder's, from the ledger, and are not in the generated tables. At OpenAI a declared web search tool adds about 4,400 input tokens to every request (6,102 against 1,666 on Luna). The search's content is billed as input on the request that searched, 8,300 to 12,700 tokens for a one-line question; it is not in the item, so it does not go back later. At Anthropic the request that searched cost 18,000 to 36,000 input tokens, and every later request about 10,000 to 11,000, because the sealed results go back each time.

## The candidates

The candidates differ in three things: what the tool set holds, which kinds of part they write for what a provider's tool did, and what goes into opaque content. They are in `candidates.go`, and the two that change a Lexicon have sketches under `experiments/provider-tools/candidates/`. Both sketches pass `goat lex lint --lint-level info`.

**What is the same in all of them.** A message and a thought have the text as clear content and, as opaque content, a JSON object with the provider's own member names: `signature`, `encrypted_content`, `thoughtSignature`, `phase`, `annotations`, and `citations`. That shape is the program's choice, after proposal P2 of the [caching note](prompt-caching-experiments-2026-12-22.md); the spec prescribes none. A function call and its result are as today, with the record key as the ID, and Google's `thoughtSignature` on a function call goes into the call's opaque content. No record in any candidate holds the request settings outside `tools`: OpenAI's `include`, Google's `toolConfig`, and Anthropic's `container` and beta header are the app's settings.

**The examples.** The records below were written by the program from a made-up Anthropic answer to the search scenario, so the sealed values are strings such as `made-up-encrypted-content-3` and the IDs are such as `srvtoolu_madeup03`. Each candidate shows the same two items, so that they can be compared: the nested `web_search` call and its result. They are long because every link is a full record address.

### `plain`: today's Lexicons, unchanged

The tool set holds the function tools only, and the app declares the provider's tools from its own settings. A provider-run call is a `toolCall` part: its `name` is the provider's, its clear content the readable arguments as received, and its opaque content the provider's item, whole. Its result is a `toolResult` part, with the readable result as clear content and the provider's result block, whole, as opaque content. OpenAI's code item holds its output inside the call, so its result part has clear content only; OpenAI's web search has no result part. To send a part back, the app sends its opaque content as it is.

An app-run built-in call is a `toolCall` too. Where the provider's item is not of its function-call type, as OpenAI's `shell_call`, the item is the opaque content, and it goes back with its `call_id` replaced by the record key.

It changes nothing in the Lexicons.

The tool set. The app also declared `{"type":"web_search_20260318","name":"web_search","max_uses":2}`, which the set does not hold:

```json
{
  "$type": "org.samsin.alpha.tools",
  "createdAt": "2026-12-22T22:45:37.251Z",
  "tools": [
    {
      "description": "Reads one page of one book in the harbour library, and returns its text.",
      "name": "read_page",
      "schema": {
        "$type": "org.samsin.alpha.defs#text",
        "text": "{\"type\":\"object\",\"properties\":{\"book\":{\"type\":\"string\"},\"page\":{\"type\":\"integer\"}},\"required\":[\"book\",\"page\"],\"additionalProperties\":false}"
      }
    }
  ]
}
```

The call:

```json
{
  "$type": "org.samsin.alpha.conversation.part",
  "by": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.assistant/self",
  "clearContent": {
    "$type": "org.samsin.alpha.defs#text",
    "text": "{\n        \"query\": \"Smeaton's Tower Eddystone lighthouse first lit year\"\n      }"
  },
  "conversation": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.conversation.meta/3n56a5tdd222b",
  "createdAt": "2026-12-22T22:45:37.252Z",
  "kind": {
    "$type": "org.samsin.alpha.conversation.part#toolCall",
    "name": "web_search"
  },
  "model": {
    "cid": "bafyreia6ju5ow4rcixmklqrrwgqsivousmndswzlriytifdsmdt3svc7vi",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.model/3n56a6b22262b"
  },
  "opaqueContent": {
    "$type": "org.samsin.alpha.defs#text",
    "text": "{\n      \"type\": \"server_tool_use\",\n      \"id\": \"srvtoolu_madeup03\",\n      \"name\": \"web_search\",\n      \"input\": {\n        \"query\": \"Smeaton's Tower Eddystone lighthouse first lit year\"\n      },\n      \"caller\": {\n        \"type\": \"code_execution_20260120\",\n        \"tool_id\": \"srvtoolu_madeup02\"\n      }\n    }"
  },
  "parent": {
    "cid": "bafyreibrpm22eggkkt6myvvm2oswbbdt5gfhz5aor7tuqc4exzm253qoj4",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.conversation.part/3n56a6b222a2b"
  },
  "tools": {
    "cid": "bafyreicfxjq22n2cnqyjjdfcu3xxqb2thqy26immph4rdbwjqfcqdrhely",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.tools/3n56a6b22252b"
  }
}
```

Its result:

```json
{
  "$type": "org.samsin.alpha.conversation.part",
  "by": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.assistant/self",
  "clearContent": {
    "$type": "org.samsin.alpha.defs#text",
    "text": "[{\"url\":\"https://www.theboxplymouth.com/outside-the-box/smeatons-tower/about-smeatons-tower\",\"title\":\"About Smeaton's Tower\",\"page_age\":\"352 days ago\"},{\"url\":\"https://theboxplymouth.com/plaque-honouring-father-of-civil-engineering-restored-to-smeatons-tower/\",\"title\":\"Plaque honouring ‘father of civil engineering’ restored to Smeaton’s Tower - The Box Plymouth\",\"page_age\":\"797 days ago\"}]"
  },
  "conversation": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.conversation.meta/3n56a5tdd222b",
  "createdAt": "2026-12-22T22:45:37.252Z",
  "kind": {
    "$type": "org.samsin.alpha.conversation.part#toolResult",
    "call": {
      "cid": "bafyreihbo62uxtbkjrdjoxfrjyczzp4df2b2y22jaerrn7b7lbhw2cza74",
      "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.conversation.part/3n56a6b222b2b"
    }
  },
  "model": {
    "cid": "bafyreia6ju5ow4rcixmklqrrwgqsivousmndswzlriytifdsmdt3svc7vi",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.model/3n56a6b22262b"
  },
  "opaqueContent": {
    "$type": "org.samsin.alpha.defs#text",
    "text": "{\n      \"type\": \"web_search_tool_result\",\n      \"tool_use_id\": \"srvtoolu_madeup03\",\n      \"content\": [\n        {\n          \"type\": \"web_search_result\",\n          \"title\": \"About Smeaton's Tower\",\n          \"url\": \"https://www.theboxplymouth.com/outside-the-box/smeatons-tower/about-smeatons-tower\",\n          \"encrypted_content\": \"made-up-encrypted-content-2\",\n          \"page_age\": \"352 days ago\"\n        },\n        {\n          \"type\": \"web_search_result\",\n          \"title\": \"Plaque honouring ‘father of civil engineering’ restored to Smeaton’s Tower - The Box Plymouth\",\n          \"url\": \"https://theboxplymouth.com/plaque-honouring-father-of-civil-engineering-restored-to-smeatons-tower/\",\n          \"encrypted_content\": \"made-up-encrypted-content-3\",\n          \"page_age\": \"797 days ago\"\n        }\n      ],\n      \"caller\": {\n        \"type\": \"code_execution_20260120\",\n        \"tool_id\": \"srvtoolu_madeup02\"\n      }\n    }"
  },
  "parent": {
    "cid": "bafyreihbo62uxtbkjrdjoxfrjyczzp4df2b2y22jaerrn7b7lbhw2cza74",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.conversation.part/3n56a6b222b2b"
  },
  "tools": {
    "cid": "bafyreicfxjq22n2cnqyjjdfcu3xxqb2thqy26immph4rdbwjqfcqdrhely",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.tools/3n56a6b22252b"
  }
}
```

What it bends:

- "A part by an assistant names its tool set, which is the tools the model was offered when it produced the part." The set is not the whole offer, and the call's name, `web_search`, is in no set.
- "A part can carry opaque data, which only the provider of the model that produced it can read." The opaque content repeats what the clear content says, and holds the titles and addresses that anyone can read.
- "A tool call's ID is the record key of its part." The provider's ID stays inside the opaque item and goes back to the provider. The record key is the ID only toward other providers.
- "A part's text is stored exactly as the provider sent it." The call's arguments are as received. The result's clear content is a list that the app made of three members of each result.
- The part Lexicon says of a `toolCall`: "The arguments are the part's clear content, as JSON." For the code tools of OpenAI and Google, `plain` writes the Python source as the clear content, which is not JSON. `lexicons.CheckRules` does not check this, so the records pass.
- A `toolCall` now means two things, and a reader can tell a call the provider ran from one the app ran only by looking into the opaque content.

### `kinds`: a second kind of tool, and two new kinds of part

The tool set gains a second kind of tool, `providerTool`, which holds the provider's name and the declaration exactly as sent, as JSON text. Two new kinds of part hold a provider-run call and its result: `providerCall`, with `name`, `providerType`, and `caller`, and `providerResult`, with `call`, `providerType`, and `failed`. A nested call names the part of the call whose code made it.

The split between the two contents is strict. Clear content is what anyone can read, with each value as received. Opaque content is only what is sealed, as a JSON object with the provider's member names. The app puts the provider's item together again from the kind, the clear content, and the opaque content when it sends the part back. The ID it sends is the record key after the provider's prefix: `ws_`, `ci_`, or `srvtoolu_`, and at Google the key alone. The provider's own ID is not kept.

| Provider's item | Parts | Clear content | Opaque content |
|---|---|---|---|
| OpenAI `web_search_call` | `providerCall` | the `action` object, as received | none |
| OpenAI `code_interpreter_call` | `providerCall` and `providerResult` | the code; the logs | `{"container_id":…}`; none |
| Anthropic `server_tool_use` | `providerCall` | `input`, as received | none |
| Anthropic `web_search_tool_result` | `providerResult` | a JSON list of `{url, title, page_age}`, written by the app | `{"encrypted_content":[…]}`, one string for each result |
| Anthropic `code_execution_tool_result`, `bash_code_execution_tool_result` | `providerResult` | the `content` object, written again without `encrypted_stdout` when it has one | `{"encrypted_stdout":…}`, or none |
| Google `toolCall` | `providerCall` | `args`, as received | `{"thoughtSignature":…}` |
| Google `toolResponse` | `providerResult` | `response`, as received | `{"thoughtSignature":…}` |
| Google `executableCode` | `providerCall` | the code | `{"thoughtSignature":…}` |
| Google `codeExecutionResult` | `providerResult` | the output | none seen |

An app-run built-in call is an ordinary `toolCall` with an ordinary `toolResult`, and has no opaque content. The `providerTool` in the set says that the name is the provider's, and the app builds the provider's form of the call from that.

What the sketch changes in the Lexicons:

- `tools`: the items of the `tools` array become a union of `#tool` and a new `#providerTool`. A `providerTool` requires `provider`, a string of at most 128 bytes, and `declaration`, which is text or a blob. Every tool in a set then carries a `$type`, as the members of a union do; today's tools carry none.
- `conversation.part`: the `kind` union gains `#providerCall` and `#providerResult`. A `providerCall` requires `name` (at most 256 bytes) and may have `providerType` (at most 256 bytes) and `caller`, a strong link to a part. A `providerResult` requires `call`, a strong link, and may have `providerType` and `failed`.

The tool set:

```json
{
  "$type": "org.samsin.sketch.kinds.tools",
  "createdAt": "2026-12-22T22:45:37.281Z",
  "tools": [
    {
      "$type": "org.samsin.sketch.kinds.tools#tool",
      "description": "Reads one page of one book in the harbour library, and returns its text.",
      "name": "read_page",
      "schema": {
        "$type": "org.samsin.sketch.kinds.defs#text",
        "text": "{\"type\":\"object\",\"properties\":{\"book\":{\"type\":\"string\"},\"page\":{\"type\":\"integer\"}},\"required\":[\"book\",\"page\"],\"additionalProperties\":false}"
      }
    },
    {
      "$type": "org.samsin.sketch.kinds.tools#providerTool",
      "declaration": {
        "$type": "org.samsin.sketch.kinds.defs#text",
        "text": "{\"type\":\"web_search_20260318\",\"name\":\"web_search\",\"max_uses\":2}"
      },
      "provider": "anthropic"
    }
  ]
}
```

The call. It has no opaque content, since nothing in it is sealed:

```json
{
  "$type": "org.samsin.sketch.kinds.conversation.part",
  "by": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.assistant/self",
  "clearContent": {
    "$type": "org.samsin.sketch.kinds.defs#text",
    "text": "{\n        \"query\": \"Smeaton's Tower Eddystone lighthouse first lit year\"\n      }"
  },
  "conversation": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.conversation.meta/3n56a5tdd222b",
  "createdAt": "2026-12-22T22:45:37.282Z",
  "kind": {
    "$type": "org.samsin.sketch.kinds.conversation.part#providerCall",
    "caller": {
      "cid": "bafyreih3bdydd2ysz6wkdlhatgo6wpboijvliipl4qqssnop3xrkadozlq",
      "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.conversation.part/3n56a6b222a2b"
    },
    "name": "web_search",
    "providerType": "server_tool_use"
  },
  "model": {
    "cid": "bafyreif5lumcsicyk5ax5v5gcgbfnd2eyyxe4iff7c4cc5jfagstovaw3e",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.model/3n56a6b22262b"
  },
  "parent": {
    "cid": "bafyreih3bdydd2ysz6wkdlhatgo6wpboijvliipl4qqssnop3xrkadozlq",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.conversation.part/3n56a6b222a2b"
  },
  "tools": {
    "cid": "bafyreie3f46qep3zmjzb5tuze27f7hvo7ltzixqsgmmehqmw6jz4p5yuhq",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.tools/3n56a6b22252b"
  }
}
```

Its result:

```json
{
  "$type": "org.samsin.sketch.kinds.conversation.part",
  "by": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.assistant/self",
  "clearContent": {
    "$type": "org.samsin.sketch.kinds.defs#text",
    "text": "[{\"url\":\"https://www.theboxplymouth.com/outside-the-box/smeatons-tower/about-smeatons-tower\",\"title\":\"About Smeaton's Tower\",\"page_age\":\"352 days ago\"},{\"url\":\"https://theboxplymouth.com/plaque-honouring-father-of-civil-engineering-restored-to-smeatons-tower/\",\"title\":\"Plaque honouring ‘father of civil engineering’ restored to Smeaton’s Tower - The Box Plymouth\",\"page_age\":\"797 days ago\"}]"
  },
  "conversation": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.conversation.meta/3n56a5tdd222b",
  "createdAt": "2026-12-22T22:45:37.282Z",
  "kind": {
    "$type": "org.samsin.sketch.kinds.conversation.part#providerResult",
    "call": {
      "cid": "bafyreifenk33cc2cxkvusuywp3bqv5spxzasn6hbbkfvm5gnlz54lhmc2e",
      "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.conversation.part/3n56a6b222b2b"
    },
    "providerType": "web_search_tool_result"
  },
  "model": {
    "cid": "bafyreif5lumcsicyk5ax5v5gcgbfnd2eyyxe4iff7c4cc5jfagstovaw3e",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.model/3n56a6b22262b"
  },
  "opaqueContent": {
    "$type": "org.samsin.sketch.kinds.defs#text",
    "text": "{\"encrypted_content\":[\"made-up-encrypted-content-2\",\"made-up-encrypted-content-3\"]}"
  },
  "parent": {
    "cid": "bafyreifenk33cc2cxkvusuywp3bqv5spxzasn6hbbkfvm5gnlz54lhmc2e",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.conversation.part/3n56a6b222b2b"
  },
  "tools": {
    "cid": "bafyreie3f46qep3zmjzb5tuze27f7hvo7ltzixqsgmmehqmw6jz4p5yuhq",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.kinds.tools/3n56a6b22252b"
  }
}
```

What it bends:

- "A part's text is stored exactly as the provider sent it." The result's clear content is a selection of each result's members, written anew. Each value is as received; the text as a whole is not what the provider sent. The opaque content is likewise an object that the app makes of the sealed members.
- "A tool call's ID is the record key of its part. An app sends that ID to every provider." The bare key is refused by OpenAI and Anthropic for these calls, so the candidate sends the key after a prefix. At Anthropic that fails, as the results show.
- "A tool set is a record of its own, with each tool's name, its description if it has one, and the shape of its arguments." A `providerTool` has none of the three as fields.
- The app must know how to split and rebuild every type of item of every provider. As built, the program does not store members that it takes to be constant, and writes them back from its code: `status: "completed"` on OpenAI's items, `language: "PYTHON"` on Google's code, and the `type` of each Anthropic search result. **Verified** by reading `build_openai.go`, `build_google.go`, and `build_anthropic.go`.
- The sketch has no place for the type of a caller. A `providerCall` links to the part of the call that made it, and Anthropic's `caller` also has a `type`, here `code_execution_20260120`, which the program assumes. A `kinds` design would have to hold that type somewhere. The assumption is not what failed at Anthropic: `kinds-id` builds the caller the same way, and Sonnet 5.6 accepted it with a full cache read.

### `kinds-id`: `kinds`, with the provider's ID kept

This candidate was added after the first runs showed why `kinds` failed at Anthropic. It is `kinds` with one change: the provider's own ID of a provider-run call is kept in the call's opaque content, and is sent back to that provider in place of the record key. Other providers are sent the record key. It uses the same Lexicon sketch as `kinds`.

Its tool set and its result part are the same as those of `kinds`. Its call part differs in one member, which `kinds` lacks:

```json
"opaqueContent": {
  "$type": "org.samsin.sketch.kinds.defs#text",
  "text": "{\"id\":\"srvtoolu_madeup03\"}"
}
```

What it bends, beyond `kinds`:

- "A tool call's ID is the record key of its part. An app sends that ID to every provider, from the first time it sends the call back, and never another." For a provider-run call, the provider that made it is sent its own ID.
- "A part can carry opaque data, which only the provider of the model that produced it can read." The ID is readable. It is in opaque content because it means something to that provider alone.

### `item`: the provider's item, whole

The tool set keeps the readable list of function tools and gains `sent`: the provider's name and the whole `tools` array exactly as it was sent, the provider's tools included. One new kind of part, `providerItem`, holds whatever the provider did on its side. Its opaque content is the provider's item, whole. Its clear content is the app's own short account of the item in text, such as `[web_search] {…}`, `[result of …] …`, and `[output] …`. To send a part back, the app sends its opaque content as it is. An app-run built-in call stays a `toolCall`, as in `plain`.

What the sketch changes in the Lexicons:

- `tools`: a new optional property `sent`, an object that requires `provider` (at most 128 bytes) and `tools`, which is text or a blob.
- `conversation.part`: the `kind` union gains `#providerItem`, which requires `providerType` (at most 256 bytes).

The tool set. The function tool is in it twice, once readable and once as sent:

```json
{
  "$type": "org.samsin.sketch.item.tools",
  "createdAt": "2026-12-22T22:45:37.336Z",
  "sent": {
    "provider": "anthropic",
    "tools": {
      "$type": "org.samsin.sketch.item.defs#text",
      "text": "[{\"name\":\"read_page\",\"description\":\"Reads one page of one book in the harbour library, and returns its text.\",\"input_schema\":{\"type\":\"object\",\"properties\":{\"book\":{\"type\":\"string\"},\"page\":{\"type\":\"integer\"}},\"required\":[\"book\",\"page\"],\"additionalProperties\":false}},{\"type\":\"web_search_20260318\",\"name\":\"web_search\",\"max_uses\":2}]"
    }
  },
  "tools": [
    {
      "description": "Reads one page of one book in the harbour library, and returns its text.",
      "name": "read_page",
      "schema": {
        "$type": "org.samsin.sketch.item.defs#text",
        "text": "{\"type\":\"object\",\"properties\":{\"book\":{\"type\":\"string\"},\"page\":{\"type\":\"integer\"}},\"required\":[\"book\",\"page\"],\"additionalProperties\":false}"
      }
    }
  ]
}
```

The call, as an item part:

```json
{
  "$type": "org.samsin.sketch.item.conversation.part",
  "by": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.assistant/self",
  "clearContent": {
    "$type": "org.samsin.sketch.item.defs#text",
    "text": "[web_search] {\n        \"query\": \"Smeaton's Tower Eddystone lighthouse first lit year\"\n      }"
  },
  "conversation": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.conversation.meta/3n56a5tdd222b",
  "createdAt": "2026-12-22T22:45:37.338Z",
  "kind": {
    "$type": "org.samsin.sketch.item.conversation.part#providerItem",
    "providerType": "server_tool_use"
  },
  "model": {
    "cid": "bafyreid4gakuwqwyrqmkzb5tb5ihw5m6q37hnbtzklu2ct4zco6gnlu2nm",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.model/3n56a6b22262b"
  },
  "opaqueContent": {
    "$type": "org.samsin.sketch.item.defs#text",
    "text": "{\n      \"type\": \"server_tool_use\",\n      \"id\": \"srvtoolu_madeup03\",\n      \"name\": \"web_search\",\n      \"input\": {\n        \"query\": \"Smeaton's Tower Eddystone lighthouse first lit year\"\n      },\n      \"caller\": {\n        \"type\": \"code_execution_20260120\",\n        \"tool_id\": \"srvtoolu_madeup02\"\n      }\n    }"
  },
  "parent": {
    "cid": "bafyreidpmfuuuoqhv5xkunwkatyuoarwxeapfahp4j65vapavfjl5aheee",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.conversation.part/3n56a6b222a2b"
  },
  "tools": {
    "cid": "bafyreidc5n7ubhgmpugyuyrcuoalggjddbdq37kagisjjsryhxfktezs3a",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.tools/3n56a6b22252b"
  }
}
```

Its result, as an item part:

```json
{
  "$type": "org.samsin.sketch.item.conversation.part",
  "by": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.assistant/self",
  "clearContent": {
    "$type": "org.samsin.sketch.item.defs#text",
    "text": "[result of web_search_tool_result] [{\"url\":\"https://www.theboxplymouth.com/outside-the-box/smeatons-tower/about-smeatons-tower\",\"title\":\"About Smeaton's Tower\",\"page_age\":\"352 days ago\"},{\"url\":\"https://theboxplymouth.com/plaque-honouring-father-of-civil-engineering-restored-to-smeatons-tower/\",\"title\":\"Plaque honouring ‘father of civil engineering’ restored to Smeaton’s Tower - The Box Plymouth\",\"page_age\":\"797 days ago\"}]"
  },
  "conversation": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.conversation.meta/3n56a5tdd222b",
  "createdAt": "2026-12-22T22:45:37.338Z",
  "kind": {
    "$type": "org.samsin.sketch.item.conversation.part#providerItem",
    "providerType": "web_search_tool_result"
  },
  "model": {
    "cid": "bafyreid4gakuwqwyrqmkzb5tb5ihw5m6q37hnbtzklu2ct4zco6gnlu2nm",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.model/3n56a6b22262b"
  },
  "opaqueContent": {
    "$type": "org.samsin.sketch.item.defs#text",
    "text": "{\n      \"type\": \"web_search_tool_result\",\n      \"tool_use_id\": \"srvtoolu_madeup03\",\n      \"content\": [\n        {\n          \"type\": \"web_search_result\",\n          \"title\": \"About Smeaton's Tower\",\n          \"url\": \"https://www.theboxplymouth.com/outside-the-box/smeatons-tower/about-smeatons-tower\",\n          \"encrypted_content\": \"made-up-encrypted-content-2\",\n          \"page_age\": \"352 days ago\"\n        },\n        {\n          \"type\": \"web_search_result\",\n          \"title\": \"Plaque honouring ‘father of civil engineering’ restored to Smeaton’s Tower - The Box Plymouth\",\n          \"url\": \"https://theboxplymouth.com/plaque-honouring-father-of-civil-engineering-restored-to-smeatons-tower/\",\n          \"encrypted_content\": \"made-up-encrypted-content-3\",\n          \"page_age\": \"797 days ago\"\n        }\n      ],\n      \"caller\": {\n        \"type\": \"code_execution_20260120\",\n        \"tool_id\": \"srvtoolu_madeup02\"\n      }\n    }"
  },
  "parent": {
    "cid": "bafyreifyrts5pmlctvciyxcgbxv6ujhfpprgpsfkefp37ycnm6htypj5z4",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.conversation.part/3n56a6b222b2b"
  },
  "tools": {
    "cid": "bafyreidc5n7ubhgmpugyuyrcuoalggjddbdq37kagisjjsryhxfktezs3a",
    "uri": "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.sketch.item.tools/3n56a6b22252b"
  }
}
```

What it bends:

- "A part's text is stored exactly as the provider sent it." The clear content is written by the app.
- "A part can carry opaque data, which only the provider of the model that produced it can read." The opaque content holds everything, readable or not.
- "A tool call's ID is the record key of its part." As in `plain`, the provider's ID goes back to the provider inside the item.
- The kind does not say whether a part is a call or a result, and no field links a result to its call. Another provider can therefore be given only the text.

### Rebuilding, checked offline

The program's tests rebuild a request from the records of made-up answers shaped like the real ones, for six pairs of provider and tool: search and code at each of the three providers. With `plain`, `item`, and `kinds-id`, every provider-run item in the rebuilt request is the same JSON value as the one received, the order of members and the spacing aside. So the split that `kinds` makes loses nothing for these six shapes. **Verified**, by `TestCandidates` in `candidates_test.go`.

### Sizes

The opaque content of provider-run parts stayed under 3 KB, with two exceptions. An Anthropic search result reached 23 KB with 9 to 10 results, and was a blob in about a third of the result parts. Google's signature on a `toolResponse` was 25 KB or more, and always a blob. Both pass the 20,480 bytes that a record's text holds, in every candidate. These sizes are the builder's, from the stored records, and are not in the generated tables.

## Results at one provider

Each cell gives the conversations that were accepted throughout and went on rightly, of those run. `kinds-id` was not run with a shell: no call there is provider-run, so its records are those of `kinds`.

| Model | Tool | `plain` | `kinds` | `kinds-id` | `item` |
|---|---|---|---|---|---|
| Haiku 5.5 | search | 4 of 4 | 4 of 4, mismatch reported | 4 of 4 | 4 of 4 |
| Haiku 5.5 | code | 4 of 4 | 4 of 4, mismatch reported | 4 of 4 | 4 of 4 |
| Haiku 5.5 | shell | 4 of 4 | 4 of 4 | | 4 of 4 |
| Sonnet 5.6 | search | 3 of 3 | 0 of 3 | 3 of 3 | 3 of 3 |
| Sonnet 5.6 | code | 3 of 3 | 0 of 3 | 3 of 3 | 3 of 3 |
| Sonnet 5.6 | shell | 4 of 4 | 4 of 4 | | 4 of 4 |
| Luna | search | 4 of 4 | 4 of 4 | 3 of 3 | 4 of 4 |
| Luna | code | 4 of 4 | 4 of 4 | 4 of 4 | 4 of 4 |
| Luna | shell | 4 of 4 | 4 of 4 | | 4 of 4 |
| Sol | search | 5 of 5 | 5 of 5 | 4 of 4 | 4 of 4 |
| Sol | code | 4 of 4 | 4 of 4 | 4 of 4 | 4 of 4 |
| Sol | shell | 4 of 4 | 4 of 4 | | 4 of 4 |
| Helium | search | 4 of 4 | 4 of 4 | 3 of 3 | 3 of 3 |
| Helium | code | 4 of 4 | 4 of 4 | 4 of 4 | 4 of 4 |

All of it is **Verified**. What the cells leave out:

- **Sonnet 5.6 with `kinds`.** The first request of turn 2 got a 400 in all 6 conversations: "Invalid `signature` in `thinking` block. The block is bound to a different conversation." The request held the call, with `srvtoolu_` and the record key as its ID, and a thought from the same answer. In all Sonnet 5.6 runs with search and code the model thought beside the call; 1 run of each used the plain first turn and 2 used `-think`.
- **Haiku 5.5 with `kinds`.** It answered 200, and 12 of 16 requests with search and 12 of 16 with code carried `thinking_mismatch_allowed` with the reason `prefix_binding_mismatch`. With `plain`, `kinds-id`, and `item` no request carried one, nor did any with a shell.
- **Sol.** `input_transformations` was empty in every request, `kinds` with `ws_` or `ci_` and the record key included. With search and `-think`, the reasoning item stood after the search call in the same answer, in 4 runs each of `plain` and `kinds` and 3 each of `kinds-id` and `item`. With code the reasoning came before the call, so only search shows that reasoning made after a call is kept when the call's ID changes. The other run in each cell used the plain first turn.
- **Cache read.** It was 1.00 at both points in every accepted conversation at Anthropic and OpenAI, with one apparent exception: Haiku 5.5 with search shows 0.51 at the second request of turn 2 in 1 run of 4 with `kinds`, and 0.50 in 1 of 4 with `kinds-id`. In both runs the model searched again in the first request of turn 2, so Anthropic's usage for that request counts the prompt once for each pass of its own loop, about 22,000 tokens where the prompt was about 11,000. The next request read 11,525 of 11,686 tokens and 11,086 of 11,221: all but what was new. So the share is low because of how it is measured, and nothing missed the cache. **Verified**, from the ledger. Helium read 0.59 to 0.65 through Google's implicit cache, for every candidate alike.
- **Answers.** Every answer of an accepted conversation was right but one: a first answer of Haiku 5.5 with code and `item`, where the model miscounted the characters.
- **Shell.** Sonnet 5.6 ran 1 conversation with the plain first turn and 3 with `-think` for each candidate; Sol the same.

So one candidate fails: `kinds`, with record keys as IDs, at Anthropic only, and only for calls that the provider ran.

## Facts settled by trying

Each probe is one request, sent in place of the first request of turn 2. The counts are requests, one to a conversation.

### Leaving out earlier provider-run calls and results

The tool stays declared.

| Model | Search | Code |
|---|---|---|
| Luna | accepted, 4 of 4, same cache read | accepted, 4 of 4, same cache read |
| Sol | accepted, 5 of 5, same cache read, nothing removed | accepted, 4 of 4, same cache read |
| Haiku 5.5 | 400, 4 of 4 | 400, 2 of 4; accepted, 2 of 4 |
| Sonnet 5.6 | 400, 3 of 3 | 400, 3 of 3 |
| Helium | accepted, 4 of 4 | accepted, 4 of 4 |

**Verified**. In 4 of Sol's 5 search conversations a reasoning item stood after the call that was left out, and it was kept. Haiku 5.5's error is "`thinking` or `redacted_thinking` blocks in the latest assistant message cannot be modified"; Sonnet 5.6's is the "bound to a different conversation" above. The two code requests that Haiku 5.5 accepted had, by the builder's account, no thought in that message; one of them carried a reported mismatch.

### Not declaring the tool

The calls and results are sent back, and the provider's tool is left out of `tools`.

| Model | Search | Code | Shell |
|---|---|---|---|
| Luna | accepted, 4 of 4, read 0 | accepted, 4 of 4, read 0 | accepted, 4 of 4, read 0 |
| Sol | accepted, 5 of 5, read 0; reasoning removed in 4 of 4 with `-think` | accepted, 4 of 4, read 0; reasoning removed in 3 of 3 with `-think` | accepted, 4 of 4, read 0; reasoning removed in 3 of 3 with `-think` |
| Haiku 5.5 | accepted, 4 of 4, read 0, mismatch reported in 4 | accepted, 4 of 4, read 0, mismatch reported in 4 | accepted, 4 of 4, read 0, mismatch reported in 1 |
| Sonnet 5.6 | 400, 3 of 3 | 400, 3 of 3 | 400, 3 of 3 with `-think`; accepted, 1 of 1 without, read 0 |
| Helium | accepted, 4 of 4, read 0 | accepted, 4 of 4, read 0 | |

**Verified**. Sol reports each removed item as `reasoning` with the reason `prefix_mismatch`. Sonnet 5.6's one accepted request came from a conversation without a thought. A changed list of tools misses the whole cache at all three providers; for Helium with search, see the gap under Method.

### Made-up IDs for provider-run calls

These probes use `kinds` and `kinds-id` records. The last two columns are the conversations themselves, from the table under Results.

| Provider and tool | The bare record key | No ID | Prefix and record key (`kinds`) | The provider's own ID (`plain`, `kinds-id`, `item`) |
|---|---|---|---|---|
| OpenAI, search | 400, Luna 7 of 7, Sol 9 of 9 | accepted, Luna 7 of 7, Sol 9 of 9 | accepted; reasoning after the call kept, Sol, 4 runs | accepted |
| OpenAI, code | 400, Luna 8 of 8, Sol 8 of 8 | 400, Luna 8 of 8, Sol 8 of 8 | accepted | accepted |
| Anthropic, search | 400, Haiku 5.5 8 of 8, Sonnet 5.6 6 of 6 | 400, the same counts | Sonnet 5.6: 400, 3 of 3. Haiku 5.5: accepted, mismatch reported | accepted |
| Anthropic, code | 400, Haiku 5.5 8 of 8, Sonnet 5.6 6 of 6 | 400, the same counts | Sonnet 5.6: 400, 3 of 3. Haiku 5.5: accepted, mismatch reported | accepted |
| Google, search and code | accepted, Helium 8 of 8 for each tool | accepted, Helium 8 of 8 for each tool | the first column: Google's IDs have no prefix | accepted |

**Verified**. At Google the bare key is what `kinds` sends anyway, so the 4 probes for each tool from `kinds` records repeat the unchanged request, and the 4 from `kinds-id` records put the record key in the place of Google's ID. Either way they say only that Google takes any ID, or none.

The errors:

- OpenAI, bare key: "Invalid 'input[N].id': '…'. Expected an ID that begins with 'ws'." For code it is `'ci'`.
- OpenAI, no ID on a `code_interpreter_call`: "Missing required parameter: 'input[N].id'."
- Anthropic, bare key: "server_tool_use.id: String should match pattern '^srvtoolu_[a-zA-Z0-9_]+$'".
- Anthropic, no ID: "server_tool_use.id: Field required".

For app-run built-in calls the record key is accepted as OpenAI's `shell_call.call_id` and as Anthropic's `tool_use.id` for `bash`, on Sonnet 5.6 and Sol with a thought before the call. **Verified**, the shell rows under Results.

The caching note left one case open: a thought made after a call, in the same answer, when the call's ID is changed. For provider-run calls this settles it: Anthropic refuses the changed ID or reports the mismatch, and OpenAI keeps the reasoning. For function calls the case is still open, since in the shell runs the thought came before the call.

### Sending the provider its own tool's work in another form

The provider-run call and its result are sent as a function call and output named after the tool, or as assistant text. The counts are the same for both forms.

| Model | Search | Code |
|---|---|---|
| Luna | accepted, 4 of 4 | accepted, 4 of 4 |
| Sol | accepted, 5 of 5; reasoning after the call removed in 4 of 4 with `-think` | accepted, 4 of 4, nothing removed |
| Haiku 5.5 | accepted, 4 of 4, mismatch reported in 4 | accepted, 4 of 4, mismatch reported in 3 |
| Sonnet 5.6 | 400, 3 of 3 | 400, 3 of 3 |
| Helium | accepted, 4 of 4 | accepted, 4 of 4 |

**Verified**. With code, Sol's reasoning came before the call, so nothing was there to remove.

### What must go back unchanged

To keep the conversation and its reasoning:

- **Anthropic**: every block of an assistant message that holds a thought, with the IDs of its `server_tool_use` blocks and its result blocks, and the declared tools. **Verified**, by the three sections above. A missing or changed `encrypted_content` fails with a 400. **From the docs**; changing sealed data was out of bounds for the experiment.
- **OpenAI**: the tool declarations, and the kind of each item. The `web_search_call` itself may be left out, or get a new ID that starts `ws_`. **Verified**, as above.
- **Google**: the `thoughtSignature` of a function call. Without it Helium answered 400, "Function call is missing a thought_signature in functionCall parts", in 4 conversations, which was the program's second bug. **Verified**. Nothing was tried on the provider-run parts beyond leaving them out whole and changing their IDs. Whether the signature of a `toolCall` may be left off is **Unknown**.

### What a provider leaves out unless asked

Three requests each, with the same shape every time, on Luna for OpenAI and on Helium for Google. **Verified**.

- **OpenAI.** Without `include: ["web_search_call.action.sources"]` a search action has only `type`, `queries`, and `query`, or `type` and `url`: no sources. Without `include: ["code_interpreter_call.outputs"]`, `outputs` is `null`.
- **Google.** Without `toolConfig.includeServerSideToolInvocations` a search answer has no `toolCall` or `toolResponse` part at all, only thoughts and text, with `groundingMetadata` beside them. The `executableCode` and `codeExecutionResult` parts came without the flag too.
- **Anthropic.** Nothing is left out by default, and the page text is always sealed.

## Across providers

Turn 1 goes to provider A with its tool, and turn 2 to provider B, built from the records. B is offered `read_page` and its own tool of the same kind; Qwen is offered `read_page` alone. A's tool work can reach B in three ways:

- as a *function call* and its result: the tool's name, the readable arguments, the readable result, and the record key as the ID;
- as *text* that the assistant said;
- *left out*.

`kinds` records allow all three. `item` records allow text, which is their clear content, or nothing. `plain` was not run across providers; its parts hold the same name and clear content as those of `kinds`, so **Likely** the same three ways are open to it. Sealed data never goes to B: a test builds each such request and finds no sealed value in it (`TestBuild`).

**Small models.** A was Luna, Haiku 5.5, or Helium, and B each of the other two and Qwen. No request was rejected. **Verified**, 3 or 4 runs for each pair with `kinds` and 1 or 2 with `item`.

| Tool | Records | Way | Answers of B |
|---|---|---|---|
| code | `kinds` | function call | right, 30 of 30 |
| code | `kinds` | text | right, 30 of 30 |
| code | `kinds` | left out | "unseen", 30 of 30 |
| code | `item` | text | right, 12 of 12 |
| search | `kinds` | function call | right, 27 of 27 |
| search | `kinds` | text | right, 27 of 27 |
| search | `kinds` | left out | right, 26 of 27 |
| search | `item` | text | right, 9 of 9 |

With code, the readable output is what carries over, and it carries over in either form. Left out, B cannot know the digest and says so. With search, B gave the year in all three ways, because A's own answer already held it; the one miss, Haiku 5.5 to Qwen, left the year out. The search rows therefore show that the requests were accepted and the conversation went on, not that the search's result reached B.

**Models that check history.** B was Sonnet 5.6 or Sol, with `kinds` records, 1 run for each pair and tool. Every request was accepted. **Verified**.

| From, to | Tool | Function call | Text | Left out |
|---|---|---|---|---|
| Haiku 5.5 to Sol | code | right | right | "unseen" |
| Helium to Sol | code | right | right | "unseen" |
| Helium to Sonnet 5.6 | code | right | "unseen" | "unseen" |
| Luna to Sonnet 5.6 | code | right | "unseen" | "unseen" |
| the same four pairs | search | right, 4 of 4 | right, 4 of 4 | right, 4 of 4 |

The search row shows acceptance only, as with the small models.

**Sonnet 5.6 disowned the text form.** Given another provider's code and output as its own earlier text, it answered "unseen" in 2 of 2 runs, and said why, for example:

> I never actually ran the code last time, so the "result" and the characters `6631189d` I gave you were made up and shouldn't be relied on.

Given the same as a function call and result, it answered rightly in 2 of 2. So a careful model may disown another provider's tool work when it arrives as text that it is said to have written. **Likely**: two runs, one model.

**A function call named like B's own tool was accepted.** Luna's `web_search`, sent to Anthropic as a function call while Anthropic's `web_search` was declared, was accepted on Haiku 5.5 in 3 runs and on Sonnet 5.6 in 1. **Verified**.

**A limit: the order of nested calls changes.** In the function-call and text forms built from `kinds` records, each result is placed straight after its call. Where one call ran inside another, as Anthropic's search inside its code execution, the provider's order is outer call, inner call, inner result, outer result, and B is given outer call, outer result, inner call, inner result. **Verified**, by reading the builders.

**What B can be given of a search is small in any design.** OpenAI returns queries and source addresses, and no page text. Anthropic returns titles and addresses readable, and the page text sealed. Google returns the queries and a block of suggestion HTML in the parts, and its sources only in `groundingMetadata`. **Verified**, by the shapes above.

## Secrets

Nothing was sent for this. The program wrote, with a stand-in for the secret, what each candidate would store.

**Where the secret is.** OpenAI's MCP tool carries a credential inside the declaration: `{"type":"mcp","server_label":…,"server_url":…,"authorization":…,"require_approval":…}`. Anthropic puts it outside `tools`, in a top-level `mcp_servers` entry with `authorization_token`. **From the docs**.

**What a record would hold.** The program takes the members it knows to be secrets out of a declaration before storing it. For the declaration above, with the stand-in `STAND-IN-NOT-A-SECRET` as `authorization`:

| Candidate | The tool set holds |
|---|---|
| `plain` | nothing about the tool |
| `kinds` | a `providerTool` whose declaration is `{"type":"mcp","server_label":"harbour","server_url":"https://mcp.example.com/harbour","require_approval":"never"}` |
| `item` | the whole list as sent, with the same declaration in it |

**Verified**, by `go run ./experiments/provider-tools -exp secrets`. In `kinds` and `item` the stored declaration is then no longer "exactly as sent", and the app must put the secret back from its own settings before it sends the declaration. Anthropic's token is in no candidate's records, since none holds what is outside `tools`.

**What a rule would say.** The builder's wording:

> **A tool set never holds a secret.** An app takes every credential out of a declaration before it stores it, and adds it again from its own settings when it sends the declaration.

Its weak point is that the app must know which members of which provider's declarations are secrets. The program's list is `authorization`, `authorization_token`, `headers`, and `api_key`. The earlier note names one that the list lacks: `domain_secrets` on OpenAI's hosted shell.

## Comparison and the builder's pick

This section is the builder's view, not a decision.

All the candidates work at all three providers when the provider's item, or at least its ID, goes back as it came. They differ in what the records say and in what an app must do.

- **`plain`** needs no Lexicon change and never rebuilds an item. Its records say less than what happened: the set is not the whole offer, and a reader cannot tell a call the provider ran from one the app ran without looking into opaque content.
- **`item`** is the least work for an app and the safest toward the provider, since the item goes back untouched. It gives up the most of what samsin's records are for: the clear content is written by the app, calls and results are not told apart, and another provider can be given only text.
- **`kinds`** says the most, and keeps opaque content to what nobody else can read. Its rebuilding was exact for all six shapes tested. It costs the most code for each provider, and with record keys as IDs it fails at Anthropic.
- **`kinds-id`** is `kinds` without that failure, at the price of an exception to the ID rule.

**The pick is `kinds-id`**: the new kind of tool and the two new kinds of part, with the provider's ID of a provider-run call kept in opaque content and sent back only to that provider. The reasons are those of the comparison: its records say the most, its opaque content holds what nobody else can read and the ID, its rebuilding was exact in every shape tested, and with the provider's ID kept it was accepted wherever it was tried. Its cost is the most code for each provider.

**One refinement to consider, which was not tested as such.** Let opaque content be the rest of the item: everything that the app did not lift into the clear content and the kind, in place of a fixed list of sealed members. A member that a provider adds later would then not be dropped, nor would the members that the program now writes back from its code.

**If no Lexicon change is wanted yet, `plain` works today.**

## Questions for Markus

1. **Does a tool set hold the provider's own tools?** In `plain` it does not, in `kinds` each is a `providerTool`, and in `item` the whole list is kept as sent. To go on with the reasoning, the provider's tool must be declared again, unchanged (Sonnet 5.6: 400 in 3 of 3 without it; Sol: reasoning removed). The to-do list records the decision of 2026-12-22 that a set is the whole set offered. A yes also needs a new sentence in the spec's entry on tool sets, since a provider's declaration has no name or argument shape to store.
2. **Do provider-run calls and results get kinds of their own, one kind for both, or today's `toolCall` and `toolResult`?** All three were accepted by the providers. The difference shows elsewhere: with a call and a result told apart, another provider can be given a function call and result, which Sonnet 5.6 used in 2 of 2 runs where it disowned text in 2 of 2; and in `plain` only the opaque content says who ran a call.
3. **What is the ID of a call that the provider ran?** The bare record key is refused by OpenAI and Anthropic. A prefix and the key works at OpenAI and fails at Anthropic (Sonnet 5.6: 400 in 6 of 6). The provider's own ID worked everywhere. The spec says the record key, "and never another". Wording that could follow that entry, proposed here and not agreed:

   > A call that the provider ran itself is the exception: the provider's own ID for it is kept as opaque data and sent back to that provider, and every other provider is sent the record key.

4. **Does clear content that is a selection of an item's members count as "stored exactly as the provider sent it"?** In `kinds`, and for results in `plain`, the readable part of an Anthropic search result is a list that the app writes from three members of each result. Each value is as received, and the rebuilt item was the same JSON value as the original in every shape tested. The alternatives seen are the app's own account in text (`item`), or no readable result.
5. **Where do the request settings outside `tools` live?** OpenAI's `include`, Google's `toolConfig`, and Anthropic's `container`, beta headers, and `mcp_servers` are in no record of any candidate. Without the two `include` values OpenAI returns no sources and no code output, and without Google's flag a search leaves no part at all. A second app that lacks them stores less than the first did. Whether changing them between requests costs the cache or the reasoning was not tested.
6. **Where do Google's `groundingMetadata` and the citations belong?** `groundingMetadata` is the only place where the sources of a Google search are, it comes beside the content and in no part, and no candidate stores it. Citations (`annotations` at OpenAI, `citations` at Anthropic) are readable but in the provider's shape, and every candidate keeps them in the message's opaque content.
7. **Is the secrets rule right, and where is the list of secret members kept?** The proposed sentence is under [Secrets](#secrets). It makes the stored declaration differ from what was sent, and it holds only as far as each app knows every secret member; the program's list of four already lacks one that the earlier note names.
8. **What does an app do with a part whose kind it does not know?** The `kind` union of `org.samsin.alpha.conversation.part` is open, so today's validator accepts a `providerCall` or a `providerItem` that it has never heard of ([open unions](open-unions-and-strong-links-2026-12-21.md)). New kinds can therefore be added without breaking older apps' validation. An older app that leaves such a part out when it builds a request is refused by Anthropic while a thought of that answer is sent (Sonnet 5.6: 400 in 3 of 3 for search and for code), and accepted by OpenAI and Google.

## What stays unknown, and what was not tested

- **Where Google's `groundingMetadata` belongs.** No candidate stores it as built.
- **Whether stored items still work later.** OpenAI's code container lives 20 minutes without use, and Anthropic's 30 days (**From the docs**). Every conversation here was minutes old. Whether an old `code_interpreter_call` with a dead `container_id`, or old `encrypted_content`, is still accepted is **Unknown**.
- **Whether OpenAI gives the model a search's content again** when the `web_search_call` is sent back, which the earlier note asked. The item holds no content, and the generated tables hold cache reads, not the size of each prompt.
- **The refinement to the pick**, opaque content as the rest of the item, was not built.
- **`plain` across providers** was not run.
- **Models.** Of the models that check history only Sonnet 5.6 and Sol were run: not Fable 5.2, Opus 5.6 beyond 3 exploratory requests, or Astra. `gemini-4-neon` got 2 exploratory requests.
- **Tools and APIs.** Google's Interactions API and its computer use; OpenAI's `apply_patch`; Anthropic's text editor; web fetch; file search; a real MCP server; and Anthropic's search without dynamic filtering (`allowed_callers: ["direct"]`).
- **Shapes of a turn.** Several provider tools in one turn; provider-run and app-run calls side by side in one answer; streaming; an answer that stops with `pause_turn`, which never occurred; and a refusal, which never occurred either, so how one would be stored was not exercised.
- **From the earlier note's list**: whether the order of built-in tools in Google's `tools` array affects the cache.
- **Two limits of the program.** Its budget check is not safe when several processes share one output directory; each run here had its own. And the 7.16 US dollars count Google's search fee once for each call, where Google charges for each query. The total still errs high, since Google's free searches are counted as charged.

## Cost

The program counts 1,843 requests and 7.16 US dollars, from the usage in each response at the list prices of 2026-12-22 plus the fees for searches and code containers. It is an estimate, not a bill: it counts some fees that were not charged, and Google's search fee by the call, not by the query. After the note's counts were made, 45 more requests on Haiku 5.5 and Luna, 0.04 dollars, checked that the program still worked once the review's findings were fixed; they are in no count in this note. By model: Haiku 5.5, 398 requests and 0.50 dollars; Sonnet 5.6, 260 and 1.27; `claude-opus-5-6`, 3 and 0.10; Luna, 392 and 1.10; Sol, 344 and 1.73; Helium, 316 and 2.41; `gemini-4-neon`, 2 and 0.03; Qwen, 128 and 0.02.

## Sources

- The program, its tests, and the made-up answers: [`experiments/provider-tools/`](../../experiments/provider-tools/README.md). The candidates are in `candidates.go`, the request builders in `build.go` and `build_*.go`, the scenario in `scenario.go`, the experiments and probes in `experiments.go`.
- The Lexicon sketches: `experiments/provider-tools/candidates/kinds/` and `experiments/provider-tools/candidates/item/`, compared here with `lexicons/org/samsin/alpha/`.
- The counts are from tables that the builder generated from the program's output. That output, with the full requests and responses, is kept outside the repository.
- The claims marked "From the docs" rest on the sources listed in the [note on built-in tools](provider-built-in-tools-2026-12-22.md).
- The rules quoted are from [`docs/spec.md`](../spec.md), and the decision on whole tool sets from [`docs/TODO.md`](../TODO.md).
- The earlier measurements on IDs, reasoning, and the cache are in the [caching note](prompt-caching-experiments-2026-12-22.md).
