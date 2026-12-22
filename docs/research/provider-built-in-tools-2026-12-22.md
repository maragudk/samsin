# Built-in tools of the model providers

samsin stores the whole set of tools a model was offered. Each tool has a required `name`, an optional `description`, and a required `schema`. A builder raised the concern that some providers offer tools of their own, sent as a type with settings and no JSON Schema, which would not fit. maragubot had a research sub-agent check this against the providers' documentation. What follows is its report. Nothing was run against a real API.

## How these claims were checked

- **Verified**: read in official documentation on 2026-12-22. The tag in square brackets points to the list of sources.
- **Likely**: inferred; the reasoning is given.
- **Unknown**: the documentation read does not settle it.

JSON examples are from the documentation, some shortened. Shortened strings end in `...`.

## Summary

**Do built-in tools fit `name` + `description` + `schema`?** No. The concern is right for all three providers.

- **Built-in tool declarations have no JSON Schema for their arguments, with two exceptions found.** OpenAI's client-run `tool_search` takes one in `parameters`. Anthropic's MCP toolset can hold a pinned copy of the server's tools, schemas included. Everything else is a `type` with settings. Anthropic says of its bash and text editor tools that the schema is built into the model and can't be modified.
- **Many have no name.** Most Anthropic entries have a fixed `name`, but its computer, browser, and MCP toolsets do not. OpenAI's and Gemini's built-in tools have none, apart from an optional server name on Gemini's MCP entry.
- **One entry can stand for many tools.** An MCP server, a computer or browser toolset, and Anthropic's code execution each give the model several tools. Calls then carry names that are not in the entry.
- **There are two groups by who runs them.** The app runs bash, text editor, memory, computer use, apply patch, and local shell. The provider runs web search, code execution, file search, URL fetching, and remote MCP. The app never executes those, but it receives the calls, and usually has to send them back.
- **Calls and results of provider-run tools have their own shapes**, often with opaque fields. Anthropic rejects a search result whose `encrypted_content` is missing or changed. Gemini puts a `signature` on both call and result. OpenAI's hosted search and code items hold the call and the result in one item.
- **Built-in and function tools can be mixed** on all three (preview on Gemini). Adding or removing a built-in tool changes the cached prefix.
- **Some declarations carry secrets.** OpenAI's MCP entry has the OAuth token inside the tool. Gemini's has HTTP headers.
- **Two kinds of tool the app defines itself don't fit either.** OpenAI's `custom` tool takes free text, with an optional grammar and no JSON Schema. Its `namespace` groups several functions under one name.

| | Declared by | Name | Description | Schema | Opaque data on call or result |
|---|---|---|---|---|---|
| Anthropic, app-run | dated `type` + settings | fixed; none on toolsets | no | no | no |
| Anthropic, provider-run | `type` (dated, except MCP) + settings | fixed; none on MCP | only in a pinned MCP list | only in a pinned MCP list | yes, on some results |
| OpenAI Responses, built-in | `type` + settings | no | only on MCP (of the server) and client tool search | only on client tool search | only on `program` items, in what was read |
| Gemini Interactions, built-in | `type` + settings | only on MCP, optional | no | no | yes, `signature` |

## 1. Anthropic (Messages API)

### What exists and who runs it

**Verified.** [a-ref]

| Tool | Current `type` values | Runs on |
|---|---|---|
| Web search | `web_search_20260318`, `_20260209`, `_20250305` | Anthropic |
| Web fetch | `web_fetch_20260318`, `_20260309`, `_20260209`, `_20250910` | Anthropic |
| Code execution | `code_execution_20260521`, `_20260120`, `_20250825` | Anthropic |
| Advisor (beta) | `advisor_20260301` | Anthropic |
| Tool search | `tool_search_tool_regex_20251119`, `tool_search_tool_bm25_20251119` | Anthropic |
| MCP connector (beta) | `mcp_toolset` | Anthropic calls the remote server |
| Memory | `memory_20250818` | the app |
| Bash | `bash_20250124` | the app |
| Text editor | `text_editor_20250728`, `_20250124` | the app |
| Computer use | `computer_toolset_20260801`; beta `computer_20251124`, `computer_20250124` | the app |
| Browser use | `browser_toolset_20260801` | the app |
| Wait | `wait_20261101` | the app |

A new dated type is released when a tool's behavior, schema, or model support changes. So the type string identifies which schema the model saw. (**Verified** [a-ref])

### Declarations

All **Verified**.

```json
{ "type": "web_search_20250305", "name": "web_search", "max_uses": 5,
  "allowed_domains": ["example.com"],
  "user_location": { "type": "approximate", "city": "San Francisco", "country": "US" } }

{ "type": "code_execution_20250825", "name": "code_execution" }

{ "type": "bash_20250124", "name": "bash" }

{ "type": "text_editor_20250728", "name": "str_replace_based_edit_tool", "max_characters": 10000 }

{ "type": "computer_toolset_20260801" }

{ "type": "mcp_toolset", "mcp_server_name": "example-mcp",
  "default_config": { "enabled": true }, "configs": { "delete_all": { "enabled": false } } }
```

- The bash tool "is schema-less: you don't provide an `input_schema`, because the schema is built into Claude's model and can't be modified". The text editor page says the same. [a-bash; a-edit]
- For code execution, "Both fields are fixed". [a-code]
- A computer or browser toolset entry "takes no `name`, because the dated `type` fixes the member names". The computer toolset has 17 members, such as `screenshot` and `left_click`. [a-ref; a-computer]
- `mcp_toolset` works only with a matching entry in a separate top-level `mcp_servers` array, which holds the URL and token: [a-mcp]

```json
{ "type": "url", "url": "https://example-server.modelcontextprotocol.io/sse",
  "name": "example-mcp", "authorization_token": "YOUR_TOKEN" }
```

- Some tools also need an `anthropic-beta` header. [a-ref]
- Ordinary function tools accept fields beyond name, description, and schema: `cache_control`, `strict`, `defer_loading`, `allowed_callers`, `input_examples`, and `eager_input_streaming`. [a-ref]

### Calls and results: tools the app runs

**Verified.** Bash, text editor, memory, and the older computer tool use the ordinary `tool_use` and `tool_result` blocks. [a-how]

```json
{ "type": "tool_use", "id": "toolu_01A09q90qw90lq917835lq9", "name": "bash", "input": { "command": "ls *.py" } }
```

The computer and browser toolsets add a field. `name` is the member, and `toolset_name` is required on the result too. A result that omits it is rejected. The app must dispatch on the pair, because a custom tool may share a member's name. [a-computer; a-ref]

```json
{ "type": "tool_use", "id": "toolu_01Hq...", "name": "left_click", "toolset_name": "computer",
  "input": { "coordinate": [640, 60] } }

{ "type": "tool_result", "tool_use_id": "toolu_01Hq...", "toolset_name": "computer",
  "content": [{ "type": "text", "text": "OK" }] }
```

### Calls and results: tools Anthropic runs

**Verified.** The call is a `server_tool_use` block. The result is a block of a type specific to the tool. Both are normally in the same assistant message. The app never writes a `tool_result` for them. [a-server]

Web search [a-search]:

```json
{ "type": "server_tool_use", "id": "srvtoolu_01WYG3ziw53XMcoyKL4XcZmE", "name": "web_search",
  "input": { "query": "claude shannon birth date" } }

{ "type": "web_search_tool_result", "tool_use_id": "srvtoolu_01WYG3ziw53XMcoyKL4XcZmE",
  "content": [{ "type": "web_search_result", "url": "https://en.wikipedia.org/wiki/Claude_Shannon",
    "title": "Claude Shannon - Wikipedia", "encrypted_content": "EqgfCioIARgB...", "page_age": "April 30, 2025" }] }
```

The answer's text blocks then carry citations, each with an `encrypted_index` that "must be passed back". So opaque data also sits inside ordinary message text blocks, not only on tool blocks.

Code execution, declared as `code_execution`, is called as `bash_code_execution` or `text_editor_code_execution` [a-code]:

```json
{ "type": "server_tool_use", "id": "srvtoolu_01B3...", "name": "bash_code_execution",
  "input": { "command": "ls -la | head -5" } }

{ "type": "bash_code_execution_tool_result", "tool_use_id": "srvtoolu_01B3...",
  "content": { "type": "bash_code_execution_result", "stdout": "total 24...", "stderr": "", "return_code": 0, "content": [] } }
```

MCP connector [a-mcp]:

```json
{ "type": "mcp_tool_use", "id": "mcptoolu_014Q...", "name": "echo", "server_name": "example-mcp",
  "input": { "param1": "value1" } }

{ "type": "mcp_tool_result", "tool_use_id": "mcptoolu_014Q...", "is_error": false,
  "content": [{ "type": "text", "text": "Hello" }] }
```

With the two newer MCP beta headers, a response can start with an `mcp_tool_listing` block. It holds the names, descriptions, and input schemas the server returned. An app can also pin that list in the toolset's own `tools` field. Without either, the request does not show which tools the model was offered. [a-mcp]

Other opaque results:

- The advisor returns `advisor_redacted_result` with `encrypted_content` for most advisor models. [a-advisor]
- Code execution has an `encrypted_code_execution_result` variant with `encrypted_stdout`. [a-create]

### What must be sent back

- **Verified.** For web search, send the assistant's blocks back "exactly as you received them". "If `encrypted_content` is missing or modified, the request fails with a 400 validation error." [a-search]
- **Verified.** A call without its result is an error once the turn is over: "`web_fetch` tool use with id … was found without a corresponding `web_fetch_tool_result` block". [a-server]
- **Verified.** Two cases leave a call without its result for a while. In one, the response ends with `pause_turn`, and the app sends it back as it is. In the other, the model called a server tool and an app-run tool together. The server tool's result then arrives in the next response, after the app's own results. Calls and results pair by ID, not position. The same `tools` must be sent, or the request fails. [a-server]
- **Verified.** Code execution returns a `container` with an ID at the top level of the response. The app sends it back in a top-level `container` parameter to keep files. Containers expire 30 days after creation. [a-code]
- **Verified.** With `response_inclusion: "excluded"`, Anthropic itself leaves out searches that finished inside a completed code execution call. The app then never sees them. [a-search]
- **Unknown.** Whether an app may remove an old call and its result together. No page read forbids it. It would change the prefix, so on models with preserved thinking it would invalidate later thinking blocks (**Likely**, from [a-prefix]).
- **Verified** pattern, **Unknown** use. A server tool ID must match `^srvtoolu_[a-zA-Z0-9_]+$` [a-create]. The documentation does not say whether an app may make one up. This matters because samsin sends a call's record key as its ID. The note of 2026-12-21 on tool call IDs takes these IDs as ones to keep.

### Mixing and caching

- **Verified.** Built-in tools go in `tools` "alongside any user-defined tools". [a-ref]
- **Verified.** Changing tool definitions invalidates the whole cache. Turning web search or web fetch on or off invalidates the system and message caches, but not the tools cache. Bash, text editor, and memory have "no special caching interaction". [a-cache]
- **Verified.** On models with preserved thinking, adding the web search tool can make a later request fail with a 400. [a-cache]
- **Verified.** A beta lets an app add a tool mid-conversation in a `tool_addition` block. Its definition can be an Anthropic tool or an `mcp_toolset`, but not the computer or browser toolset. [a-mid]
- **Likely.** Order matters, since the cache is a hash of the prefix and `tools` come first. No page read speaks of the order of built-in tools as such.

## 2. OpenAI

### What exists and who runs it (Responses API)

**Verified** from the `tools` parameter in the API reference. [o-ref]

| Tool | `type` | Runs on |
|---|---|---|
| Web search | `web_search`, older `web_search_preview` | OpenAI |
| File search | `file_search` | OpenAI |
| Code interpreter | `code_interpreter` | OpenAI |
| Image generation | `image_generation` | OpenAI |
| Remote MCP and connectors | `mcp` | OpenAI calls the remote server |
| Programmatic tool calling | `programmatic_tool_calling` | OpenAI runs the program, which can call the app's functions |
| Shell | `shell` | OpenAI, or the app with `environment.type: "local"` |
| Tool search | `tool_search` | OpenAI or the app, by `execution` |
| Video read | `video_read` | OpenAI or the app, by `execution` |
| Computer use | `computer`, older `computer_use_preview` | the app |
| Apply patch | `apply_patch` | the app |
| Clock | `clock` | not stated in the reference |

Three further types are defined by the app: `function`, `custom`, and `namespace`.

### Declarations

All **Verified**. [o-search; o-code; o-file; o-shell; o-patch; o-mcp]

```json
{ "type": "web_search", "search_context_size": "low", "filters": { "allowed_domains": ["www.who.int"] } }

{ "type": "code_interpreter", "container": { "type": "auto", "memory_limit": "4g" } }

{ "type": "file_search", "vector_store_ids": ["<vector_store_id>"] }

{ "type": "computer" }

{ "type": "apply_patch" }

{ "type": "shell", "environment": { "type": "local" } }

{ "type": "mcp", "server_label": "stripe", "server_url": "https://mcp.stripe.com",
  "authorization": "$STRIPE_OAUTH_ACCESS_TOKEN", "require_approval": "never" }
```

- None has a `name` or an argument schema. For `apply_patch`, "you don't provide an input schema; the model knows how to construct `operation` objects". [o-patch]
- `mcp` has a label and an optional `server_description`, which describe the server and not its tools. [o-ref]
- `tool_search` with `execution: "client"` is the exception. It takes a `description` and a `parameters` schema. [o-ref]
- **Secrets can sit inside the entry.** `mcp` has `authorization` and `headers`. Hosted `shell` can have `domain_secrets` with raw values. OpenAI does not store `authorization`, so it must be sent on every request. [o-mcp; o-shell; o-ref]
- **Settings can refer to things that expire or belong to one account:** vector store IDs, and container IDs. A code interpreter container expires after 20 minutes without use. [o-code; o-file]

The two app-defined shapes that don't fit name, description, and schema [o-ref; o-fn]:

```json
{ "type": "custom", "name": "code_exec", "description": "...",
  "format": { "type": "grammar", "syntax": "lark", "definition": "..." } }

{ "type": "namespace", "name": "crm", "description": "...", "tools": [ { "type": "function", "name": "..." } ] }
```

(The `custom` example is put together from the field list in the reference.) A custom tool's call holds free text, not JSON. [o-fn]

### Calls and results: tools OpenAI runs

**Verified.** Call and result share one output item, for web search, file search, code interpreter, image generation, and MCP. These items have an `id` but no `call_id`, and only MCP has a tool `name`. [o-ref]

```json
{ "type": "web_search_call", "id": "ws_67c9...", "status": "completed",
  "action": { "type": "search", "query": "latest news about AI" } }

{ "type": "code_interpreter_call", "id": "...", "container_id": "cntr_...", "status": "completed",
  "code": "print(1)", "outputs": [{ "type": "logs", "logs": "1\n" }] }

{ "type": "mcp_call", "id": "mcp_68a6...", "server_label": "openai_docs", "name": "search_openai_docs",
  "arguments": "{\"query\":\"Responses API streaming\",\"limit\":1}", "output": "{\"hits\":[...]}",
  "error": null, "approval_request_id": null }
```

(The `code_interpreter_call` example is put together from the field list in the reference; the other two are from the guides.)

- **Results are partly left out by default.** File search results come only with `include: ["file_search_call.results"]`. The same parameter has `web_search_call.results`, `web_search_call.action.sources`, and `code_interpreter_call.outputs`. [o-file; o-ref]
- Citations are `annotations` on the answer's text, without opaque fields in the examples. [o-search]
- **MCP adds more items.** `mcp_list_tools` holds the server's tools with names, descriptions, and schemas. While it stays in context, OpenAI does not fetch the list again. If approval is needed, which is the default, the model's `mcp_approval_request` is answered with an `mcp_approval_response`. [o-mcp]
- **Hosted shell is different:** a `shell_call` and a separate `shell_call_output`, paired by `call_id`. [o-shell]
- Programmatic tool calling returns a `program` item with an "opaque program replay fingerprint that must be round-tripped". [o-ref]

### Calls and results: tools the app runs

**Verified.** Each has its own pair of item types, joined by `call_id` (1 to 64 characters on the output items for computer and shell). None is a `function_call`. [o-computer; o-shell; o-patch; o-ref]

```json
{ "type": "computer_call", "call_id": "call_002", "status": "completed",
  "actions": [{ "type": "click", "button": "left", "x": 405, "y": 157 }, { "type": "type", "text": "penguin" }] }
{ "type": "computer_call_output", "call_id": "call_002",
  "output": { "type": "computer_screenshot", "image_url": "..." } }

{ "type": "shell_call", "call_id": "call_9d14...", "status": "in_progress",
  "action": { "commands": ["ls -l"], "timeout_ms": 120000, "max_output_length": 4096 } }
{ "type": "shell_call_output", "call_id": "call_9d14...", "max_output_length": 4096,
  "output": [{ "stdout": "...", "stderr": "...", "outcome": { "type": "exit", "exit_code": 0 } }] }

{ "type": "apply_patch_call", "id": "apc_08f3...", "call_id": "call_Rjsq...", "status": "completed",
  "operation": { "type": "update_file", "path": "lib/fib.py", "diff": "..." } }
{ "type": "apply_patch_call_output", "call_id": "call_Rjsq...", "status": "completed" }
```

(The `computer_call_output` is put together from the reference.) A computer call can also carry `pending_safety_checks`, which the app returns as `acknowledged_safety_checks`. [o-ref]

### What must be sent back

- **Verified.** With stateless requests to a reasoning model, "preserve every item in the response's `output` array". [o-state]
- **Verified.** On newer models, changing or removing earlier history makes the API drop the reasoning items after it. [o-prefix]
- **Unknown.** Whether leaving out a finished `web_search_call` or `file_search_call` gives an error.
- **Unknown.** Whether a replayed `web_search_call` without results gives the model the search content again. No page read says so, and the item has no encrypted field for it.

### Mixing and caching

- **Verified.** Functions can be called in parallel "when built-in tools are also available", but built-in tools can't be part of the parallel batch. [o-fn] One documented limit: hosted `video_read` can't be combined with tools that hand off to the client. [o-ref]
- **Verified.** Changes to "tool names, descriptions, schemas, ordering, or tool-specific instructions" change the cached prefix. The advice is to keep definitions and order fixed. [o-cache] That built-in tools count here too is **Likely**: the text doesn't single them out.
- **Verified.** Tools can be added mid-conversation with an `additional_tools` input item. Its `tools` accept built-in types as well as functions. [o-cache; o-ref]

### Chat Completions

- **Verified.** `tools` accepts only `function` and `custom`. [o-chat]
- **Verified.** Web search is a top-level `web_search_options` object, not a tool entry. It works only with specialized search models, now `gpt-5-search-api`, which always search before answering. Results show as `url_citation` annotations on the message. [o-chat; o-search]
- **Verified.** The shell tool is not available there. [o-shell] The usage tables on the code interpreter, file search, and apply patch pages list Chat Completions among the APIs, but its reference has no such types. The reference is taken as right here (**Likely**).

## 3. Google (Gemini API)

Google now recommends the Interactions API and calls `generateContent` legacy. Both are covered. The `ai.google.dev` addresses redirect to `aistudio.google.com`.

### What exists and who runs it

**Verified.** [g-tools; g-comb; g-ref]

| Tool | Interactions `type` | Runs on |
|---|---|---|
| Google Search | `google_search` | Google |
| Google Maps | `google_maps` | Google |
| URL context | `url_context` | Google |
| Code execution | `code_execution` | Google |
| File search | `file_search` | Google |
| Remote MCP | `mcp_server` | Google calls the remote server (**Likely**, from the step types) |
| Tool retrieval (preview) | `tool_search` | Google, in the server-side form |
| Computer use | `computer_use` | the app |

### Declarations

**Verified.** Interactions API [g-search; g-url; g-code; g-file; g-computer; g-fn]:

```json
{ "type": "google_search" }
{ "type": "url_context" }
{ "type": "code_execution" }
{ "type": "file_search", "file_search_store_names": ["fileSearchStores/..."], "metadata_filter": "author = \"Robert Graves\"" }
{ "type": "computer_use", "environment": "browser", "enable_prompt_injection_detection": true }
{ "type": "mcp_server", "name": "weather", "url": "https://gemini-api-demos.uc.r.appspot.com/mcp" }
```

`mcp_server` also takes `headers`, which can hold authentication tokens, and `allowed_tools`. [g-fn]

`generateContent` has no `type`. The key is the tool, and functions sit in a group of their own [g-comb-gc]:

```json
"tools": [ { "googleSearch": {} }, { "codeExecution": {} }, { "functionDeclarations": [ { "name": "getWeather" } ] } ],
"toolConfig": { "includeServerSideToolInvocations": true }
```

### Calls and results

**Verified.** In Interactions, each provider-run tool has its own pair of step types, matched by `id` and `call_id`. Each step of the Google-run tools except MCP can carry a `signature`, "a signature hash for backend validation". [g-ref]

```json
{ "type": "google_search_call", "id": "search_call_19201",
  "arguments": { "query": "Who won the men's 100m in Paris 2024?" } }
{ "type": "google_search_result", "call_id": "search_call_19201",
  "result": [{ "title": "...", "url": "https://olympics.com/...", "snippet": "..." }] }

{ "type": "code_execution_call", "id": "code_call_71021", "arguments": { "code": "print(sum(range(1, 11)))" } }
{ "type": "code_execution_result", "call_id": "code_call_71021", "result": "55\n" }

{ "type": "file_search_call", "id": "file_call_88192" }
{ "type": "file_search_result", "call_id": "file_call_88192" }

{ "type": "mcp_server_tool_call", "id": "mcp_call_29012", "server_name": "financial_mcp_server",
  "name": "calculate_tax", "arguments": { "income": 120000 } }
{ "type": "mcp_server_tool_result", "call_id": "mcp_call_29012", "server_name": "financial_mcp_server",
  "name": "calculate_tax", "result": { "tax_due": 32400 } }
```

- **File search shows neither arguments nor results.** The readable part is empty. [g-comb; g-ref]
- **The pages disagree on Google Search.** The guide shows `arguments.queries` and a result holding only `search_suggestions`, an HTML snippet. The reference example shows `query` and results with title, URL, and snippet. What a real response holds is **Unknown**. [g-search; g-ref]
- Computer use returns ordinary `function_call` steps with names such as `click`, which the app answers with `function_result`. The names come from the tool, not from the request. [g-computer]

In `generateContent` [g-comb-gc; g-search-gc; g-code-gc]:

- By default a search shows only as `groundingMetadata` beside the answer, not as a call and a result.
- With `includeServerSideToolInvocations`, the parts are there:

```json
{ "thoughtSignature": "...", "toolCall": { "toolType": "GOOGLE_SEARCH_WEB", "id": "a7b3k9p2",
    "args": { "queries": ["northernmost city in the United States"] } } }
{ "thoughtSignature": "...", "toolResponse": { "toolType": "GOOGLE_SEARCH_WEB", "id": "a7b3k9p2",
    "response": { "search_suggestions": "..." } } }
```

- Code execution uses `executableCode` and `codeExecutionResult` parts instead.

### What must be sent back

- **Verified.** In stateless Interactions, the app must resend all model-generated steps "exactly as received", with both `id` and `signature`. [g-text; g-comb]
- **Verified.** For tool retrieval, leaving out the steps or their signature gives a 400. [g-fn]
- **Verified.** In `generateContent` with tool combination, "if you don't return the thought signatures for all parts in every turn, the model will error out". [g-comb-gc]
- **Unknown.** Whether an old search call and result can be left out in Interactions without an error. The caching page says stripping signatures breaks replay and prefix matching. [g-cache]

### Mixing and caching

- **Verified.** Built-in tools and functions can be combined on Gemini 3 and 4, in preview. The function calling mode is then `validated`; `auto` is not supported. In `generateContent` the flag above must be set. [g-comb; g-comb-gc]
- **Verified.** Google puts tools in an order of its own before caching. `code_execution`, `google_search`, and `url_context` come first, with the model configuration. Then come `file_search`, `google_maps`, and `computer_use`; then deferred tools by name; then functions in array order; then MCP tools; then the system instruction. [g-cache]
- **Verified.** Adding, removing, or reordering non-deferred tools invalidates the system instruction and the history. [g-cache] Whether moving a built-in tool within the array matters, given that fixed order, is **Unknown**.
- **Verified.** Built-in tools and MCP servers can't be added or removed mid-conversation; only functions can. [g-mid]

## 4. vLLM

- **Verified.** The tool calling page covers function tools with a JSON Schema. The Responses API also accepts namespaces, custom tools, and `additional_tools`. Custom tools' `format` is not enforced. [v-tools]
- **Verified.** There is something of the built-in kind, for gpt-oss models. The person running the server starts it with `--tool-server`, which names MCP tool servers, or `demo` for a browser and a Python interpreter. vLLM's example for `openai/gpt-oss-20b` then declares: [v-cli; v-mcp]

```json
{ "type": "mcp", "server_label": "code_interpreter", "server_url": "http://localhost:8888" }
```

- **Verified.** The environment variable `VLLM_GPT_OSS_SYSTEM_TOOL_MCP_LABELS` allows the labels `container`, `code_interpreter`, and `web_search_preview`. A label that isn't in the list is "completely ignored". So what the model was offered depends on the server's setup as well as the request. [v-env]
- **Unknown.** Whether other models can use this, and what the calls and results look like in vLLM's responses. Other servers for open-weight models were not checked.

## What this means for a stored tool set

Facts and options only. No choice is made here.

### What does not fit today

1. `schema` is required, and almost no built-in tool has one to store. The model does see a schema for some of them, but the provider doesn't send it in the response, and an app that wrote one would be storing something it did not send.
2. `name` is required, and OpenAI's and Gemini's built-in tools, and Anthropic's toolsets, have none.
3. `type` and settings have no place. The type matters for a rebuild: `web_search_20250305` and `web_search_20260318` share the name `web_search` and behave differently.
4. A call's `name` may not be in the set. Examples are `bash_code_execution` for `code_execution`, `left_click` for a computer toolset, and any MCP tool.
5. OpenAI's `custom` and `namespace` tools, and settings such as `strict` on ordinary functions, have the same problem without being built in.

### What a record would need, to hold a built-in tool exactly as sent

- The provider's own declaration, whole: its type and all its settings. JSON text would hold it, the way `schema` holds a JSON Schema today. Its meaning is specific to one provider, and for Gemini to one of two APIs.
- Its place in the order of the tools.
- For some tools, things that are sent outside `tools`: Anthropic's `mcp_servers`, `container`, and beta headers; Gemini's `toolConfig`; OpenAI's `include`; and Chat Completions' `web_search_options`.
- For MCP, the list of tools the server gave, if the record is to say what the model was offered. Anthropic (with a newer beta header) and OpenAI return it. No Gemini page read shows it returned.

Two limits on "exactly as sent":

- **Secrets.** An MCP declaration can hold an access token. Storing it as sent stores the token. Leaving it out means the stored tool is not exactly what was sent, and another app needs its own token.
- **References.** Container IDs, vector stores, and file search stores live in one provider account, and some expire. A stored reference is exact, but another app may not be able to use it.

Options, stated neutrally:

- Store the provider's declaration as JSON text in place of a schema, on a tool of a second kind.
- Store it for every tool, function tools included, beside or instead of the readable fields. This also covers `strict`, `custom`, and `namespace`.
- Make `schema` and `name` optional, and add a type and settings.
- Leave built-in tools out, and say that a set holds only the tools with a schema. The set is then not the whole set when an app uses built-in tools.
- Have apps offer only function tools. Search and code execution then run in the app. Anthropic says its trained-in client tools are called more reliably than custom tools doing the same thing. [a-how]

A built-in tool means nothing to another provider. When a conversation moves, the app has to leave the declaration out or replace it with its own.

### What a call and a result of a provider-run tool would need

- **The kind of block**, since a rebuild must produce `server_tool_use`, `mcp_tool_use`, `web_search_call`, or `google_search_call`, and not an ordinary function call. For results the type also varies by tool.
- **The call's content and the result's content**, in the provider's shape. For Anthropic web search, the readable and opaque data are mixed inside each result. For Gemini, a signature sits beside readable content. For Gemini file search, there is only the signature.
- **An answer to OpenAI's single item**, where one item is both the call and the result. It can be stored as one part or split in two. If split, the app must be able to join it again exactly.
- **Provider IDs.** An OpenAI hosted item has an `id` and no `call_id`. Anthropic's server tool IDs must start with `srvtoolu_`. Whether the providers accept IDs an app makes up for these is **Unknown**, and samsin's rule is that the record key is the ID.
- **A name for the MCP server** or toolset, next to the tool's name: `server_name`, `server_label`, or `toolset_name`.
- **Room for a call with no result yet**, whose result comes in a later response, as in Anthropic's mixed turns.
- **Opaque data on messages.** The answer after an Anthropic web search has citations with `encrypted_index`, so this reaches ordinary message parts as well.

When a conversation moves to another provider, the readable part of a call and result may be all that is useful, and in some cases there is little or none.

## What is still unknown

1. Whether finished provider-run calls and results can be left out later without an error, on each provider.
2. Whether Anthropic accepts a made-up `srvtoolu_` ID, and whether OpenAI accepts hosted items with a changed or missing `id`.
3. Whether OpenAI gives the model the search content again when a `web_search_call` is replayed without stored state.
4. What Gemini's search steps really contain, since the guide and the reference disagree.
5. Whether the order of built-in tools in Gemini's `tools` array affects the cache.

A few requests with real API keys would settle each of these.

## Sources

All fetched on 2026-12-22, as Markdown from the providers' own sites unless noted.

Anthropic:

- [a-ref] https://platform.claude.com/docs/en/agents-and-tools/tool-use/tool-reference
- [a-how] https://platform.claude.com/docs/en/agents-and-tools/tool-use/how-tool-use-works
- [a-server] https://platform.claude.com/docs/en/agents-and-tools/tool-use/server-tools
- [a-search] https://platform.claude.com/docs/en/agents-and-tools/tool-use/web-search-tool
- [a-code] https://platform.claude.com/docs/en/agents-and-tools/tool-use/code-execution-tool
- [a-bash] https://platform.claude.com/docs/en/agents-and-tools/tool-use/bash-tool
- [a-edit] https://platform.claude.com/docs/en/agents-and-tools/tool-use/text-editor-tool
- [a-computer] https://platform.claude.com/docs/en/agents-and-tools/tool-use/computer-use-tool
- [a-advisor] https://platform.claude.com/docs/en/agents-and-tools/tool-use/advisor-tool
- [a-mcp] https://platform.claude.com/docs/en/agents-and-tools/mcp-connector
- [a-cache] https://platform.claude.com/docs/en/agents-and-tools/tool-use/tool-use-with-prompt-caching
- [a-mid] https://platform.claude.com/docs/en/build-with-claude/mid-conversation-system-messages
- [a-prefix] https://platform.claude.com/docs/en/build-with-claude/preserved-thinking/prefix-checks
- [a-create] https://platform.claude.com/docs/en/api/messages/create

OpenAI:

- [o-ref] https://developers.openai.com/api/reference/resources/responses/methods/create
- [o-chat] https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create
- [o-search] https://developers.openai.com/api/docs/guides/tools-web-search
- [o-code] https://developers.openai.com/api/docs/guides/tools-code-interpreter
- [o-file] https://developers.openai.com/api/docs/guides/tools-file-search
- [o-computer] https://developers.openai.com/api/docs/guides/tools-computer-use
- [o-shell] https://developers.openai.com/api/docs/guides/tools-shell
- [o-patch] https://developers.openai.com/api/docs/guides/tools-apply-patch
- [o-mcp] https://developers.openai.com/api/docs/guides/tools-connectors-mcp
- [o-fn] https://developers.openai.com/api/docs/guides/function-calling
- [o-state] https://developers.openai.com/api/docs/guides/conversation-state
- [o-cache] https://developers.openai.com/api/docs/guides/prompt-caching
- [o-prefix] https://developers.openai.com/api/docs/guides/keep-prefix-unchanged

Google:

- [g-tools] https://aistudio.google.com/docs/tools
- [g-comb] https://aistudio.google.com/docs/tool-combination
- [g-comb-gc] https://aistudio.google.com/docs/tool-combination.md?generate-content=true
- [g-search] https://aistudio.google.com/docs/google-search
- [g-search-gc] https://aistudio.google.com/docs/google-search.md?generate-content=true
- [g-code] https://aistudio.google.com/docs/code-execution
- [g-code-gc] https://aistudio.google.com/docs/code-execution.md?generate-content=true
- [g-url] https://aistudio.google.com/docs/url-context
- [g-file] https://aistudio.google.com/docs/file-search
- [g-computer] https://aistudio.google.com/docs/computer-use
- [g-fn] https://aistudio.google.com/docs/function-calling
- [g-text] https://aistudio.google.com/docs/text-generation
- [g-cache] https://aistudio.google.com/docs/caching
- [g-mid] https://aistudio.google.com/docs/mid-conversation-instructions
- [g-ref] https://aistudio.google.com/api-reference/interactions-api

vLLM (HTML pages, "latest" version):

- [v-tools] https://docs.vllm.ai/en/latest/features/tool_calling/
- [v-cli] https://docs.vllm.ai/en/latest/cli/serve/
- [v-mcp] https://docs.vllm.ai/en/latest/examples/tool_calling/openai_responses_client_with_mcp_tools/
- [v-env] https://docs.vllm.ai/en/latest/configuration/env_vars/

From this repository: `docs/research/prompt-caching-and-tool-call-ids-2026-12-21.md`, for tool call IDs.
