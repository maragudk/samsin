# How AI providers represent a conversation

On 2026-12-20, before designing Lexicons, the lead (maragubot) asked how Anthropic, OpenAI, and Google each represent a session, what each requires back verbatim to continue one, what is lost when switching providers, which vendor-neutral formats exist, and what Markus's Go library gai can carry. What follows is a research sub-agent's report as delivered, with its own confidence markers.

## How these claims were checked

Each claim is tagged **[V]** (the sub-agent checked it in current official docs; URL given) or **[M]** (from memory, not checked).

Main sources:

- Anthropic thinking: platform.claude.com/docs/en/build-with-claude/thinking
- Anthropic preserved thinking: …/preserved-thinking and …/preserved-thinking/prefix-checks
- Anthropic server tools: …/agents-and-tools/tool-use/server-tools
- OpenAI: developers.openai.com/api/docs/guides/{reasoning, function-calling, image-generation, conversation-state}
- Gemini: aistudio.google.com/docs/{thought-signatures.md?generate-content=true, thinking, image-generation.md?generate-content=true, interactions-overview.md, docs.md}

**Big news:** Google now calls `generateContent` "legacy". Since June 2026 its default is the **Interactions API**, which is built from `steps` [V docs.md]. The table below describes generateContent, because its shape is well documented. Interactions has step types `user_input`, `model_output`, `thought` (with a required `signature`), `function_call`, and `function_result`. It is stateful with `store`/`previous_interaction_id`, or stateless with `store=false` and the full history resent. `system_instruction` and `tools` must be sent again on every turn [V interactions-overview]. The sub-agent could not verify its full field schema.

## Comparison

| Concept | Anthropic Messages | OpenAI Responses | Gemini generateContent |
|---|---|---|---|
| Unit / roles | `messages[]` of `user`/`assistant`, each holding content blocks [M] | flat `input[]` of typed items: `message`, `function_call`, `reasoning`, … [V] | `contents[]` of `user`/`model`, each holding `parts[]` [M] |
| System prompt | top-level `system`; select models also accept mid-conversation `role:"system"` messages [V preserved-thinking] | `instructions` (applies to that request only; not carried over by `previous_response_id`), or a `developer` message [V conversation-state] | `systemInstruction` [M] |
| Person text | `text` block [M] | `input_text` [M] | `{text}` [M] |
| AI text | `text` block, which can carry citations [M] | `message` item with `output_text`; has a `phase` that must be kept [V] | `{text}` [M] |
| Image in | `image` block with `source` = base64, url, or file_id [M; gai uses base64] | `input_image` with `image_url` (a URL or data URL) or `file_id` [M] | `inlineData{mimeType,data}` or `fileData{fileUri}` [M] |
| Image out | none natively; code execution writes files you download through the Files API [V by absence, partial] | built-in `image_generation` tool. The image arrives as an `image_generation_call` item: `id`, `status`, `revised_prompt`, `result` (base64). Later turns refer to it by `id` [V] | native `inlineData` part from image models (`gemini-3-pro-image`, `gemini-3.1-flash-image`, `gemini-nano-banana-3`, …). Interim "thought images" are marked `thought:true` [V] |
| Tool call | `tool_use{id,name,input}`; parallel calls allowed [V] | `function_call{id,call_id,name,arguments(JSON string)}`; parallel calls allowed [V] | `functionCall{id,name,args}`. In a parallel batch, only the first call carries the signature [V] |
| Tool result | `tool_result{tool_use_id,content,is_error}` in the next **user** message, with only results in that message; content can hold images [V / images M] | `function_call_output{call_id,output}`; output is a string or an array of image/file objects [V] | `functionResponse{id,name,response}` in a user turn. Order must be FC1+sig, FC2, then FR1, FR2; interleaving them gives a 400 [V]. Images in responses: Gemini 3 [M] |
| Built-in tool | `server_tool_use` (`srvtoolu_` id) plus `*_tool_result` in the same assistant turn; `pause_turn`; a `container` id must go back [V] | typed call items, for example `web_search_call`, `image_generation_call` [V partial] | `executableCode` and `codeExecutionResult` parts; search shows up as `groundingMetadata` [M]. Interactions has `google_search_call`/`_result` steps that carry signatures [V thinking] |
| Reasoning | `thinking{thinking,signature}` and `redacted_thinking{data}`. Text is a summary at most. Display defaults to `"omitted"` on 4.7+, giving empty text, but the signature still holds the encrypted full reasoning [V] | `reasoning{id,summary[],encrypted_content}`, opaque. `encrypted_content` comes back by default when `store=false` [V] | `thought:true` summary parts, plus `thoughtSignature` on any part (the first functionCall, or the last part) [V] |
| Metadata | `id`, `model`, `stop_reason` (including `pause_turn`, `refusal`), `usage`, `container`, `input_transformations` (beta) [V partial] | `id`, `model`, `status`, `usage`, `input_transformations` [V partial] | `responseId`, `modelVersion`, `finishReason`, `usageMetadata` [M] |
| Server state | none; stateless only [M] | `store` (30 days), `previous_response_id`, Conversations API; fully stateless also works [V] | none in generateContent [M]. Interactions keeps stored history 1 day (free) or 55 days (paid) [V] |

## What must round-trip verbatim

### Anthropic

- Every assistant turn exactly as returned, in order. That includes `thinking` blocks with empty text, their `signature`, `redacted_thinking.data`, the `server_tool_use` and result blocks, and every paused `pause_turn` response [V].
- On "preserved thinking" models (Opus/Sonnet/Haiku 5.5, Fable/Mythos 5.x), each signature fingerprints its prefix: `system`, `tools`, and all earlier messages.
  - Changing any of them, or dropping a thinking block from the middle, gives a 400 "bound to a different conversation", or the block is silently allowed through, depending on the model.
  - `thinking.block_binding.prefix_mismatch_behavior` (beta) can be set to `error` or `drop_block`.
  - **So the record must store `system` and the `tools` definitions verbatim, once per conversation, and add updates only as new messages at the end** [V prefix-checks].
- Thinking blocks from some models (Sonnet/Haiku 5.5, Fable 5.2) are bound to one account. In another account they are dropped silently [V].

### OpenAI Responses

- Every `output` item in its original order: `reasoning` items with `id` and `encrypted_content`, message `phase`, `function_call` `call_id`s, and `image_generation_call` `id`s [V].
- Reasoning items must go back together with the tool outputs [V].
- Editing history before a reasoning item can make the API drop that item; the response reports this in `input_transformations` [V].

### Gemini

- Each `thoughtSignature` must go back in the same part it arrived in.
- On Gemini 3 and 4, a missing signature on the first `functionCall` of any step in the current turn gives a 400 [V].
- Signatures on text or image parts are optional, but quality may drop without them [V].
- In Interactions, `thought` steps must be resent unchanged [V].

## Switching providers

- **Opaque reasoning cannot cross providers.** Drop foreign signatures, `encrypted_content`, and redacted data, and keep any readable summary only as display text [M; implied by V docs].
- **Anthropic** says another provider's turn should be appended as plain `text` and `tool_use` blocks. Claude's earlier thinking stays valid [V preserved-thinking]. Unreadable Claude blocks after a model switch are dropped without error, and the docs say not to delete them from your history [V].
- **Gemini** rejects foreign or injected function calls that lack a signature. The documented workaround is the dummy value `skip_thought_signature_validator` or `context_engineering_is_the_way_to_go` [V].
- **Tool call IDs:** Anthropic uses `toolu_` / `srvtoolu_`, OpenAI uses `call_…` plus an item `id`, and Gemini's `id` is optional and may be missing. Keep a neutral id and map it per provider. Anthropic restricts the ID character set [M].
- **Built-in tool calls and results** (search, code execution, OpenAI image calls) cannot be replayed to another provider. Flatten them to text or images, or to a synthetic function call and result [M].
- **Images the model produced** are re-sent as user-side or plain image input. OpenAI's reference by `id` works only within OpenAI [M].

## Neutral formats

- **OTel GenAI** (`semantic-conventions-genai` repo, checked out at its 2026-12-19 head) [V, JSON schema]:
  - A message is `{role, parts[], name, finish_reason}`.
  - Parts: `text`, `reasoning{content}`, `tool_call{id,name,arguments}`, `tool_call_response{id,response}`, `server_tool_call`, `server_tool_call_response`, `blob{mime_type,modality,content}`, `file{file_id}`, `uri`, `compaction`, `transcription`, plus generic or `_OTHER`.
  - Every part allows `additionalProperties`. There is **no signature field**: it is built for telemetry, not replay.
- **Vercel AI SDK `ModelMessage`:**
  - Roles are system, user, assistant, and tool. Parts are `text`, `file{data|url|reference, mediaType}` (an assistant `file` is model-generated output), `tool-call`, `tool-result` with a typed `output` (`text`, `json`, `content` with file-data/url), and `custom` [V ai-sdk.dev].
  - It also has the `reasoning` part, with signatures and encrypted content carried in `providerOptions`, and the `providerExecuted` flag on built-in calls [M].
  - **Closest to what we need.**
- **LangChain v1 `content_blocks`:** `text`, `reasoning` (Anthropic `signature` goes in `extras`), `image`/`audio`/`video`/`file`, `tool_call`, `server_tool_call`, `server_tool_result`, `non_standard`, `refusal` [V docs.langchain.com].
- **Open Responses:** dated OpenAPI documents exist (openresponses.org/openapi/2026-01-15 and 2026-04-24). They are OpenAI-Responses-shaped items, with `reasoning.encrypted_content` and a `compaction` item [V via search, schema not read in full].
- **ACP:** a UI streaming protocol. Content blocks are text, image, audio, resource, and resource_link, with no opaque reasoning [V content page]. Not a storage format.

## Neutral superset (minimum)

- **Conversation header:** a verbatim system prompt and verbatim tool definitions, kept as an immutable snapshot. Later changes go in as appended "instruction" entries.
- **Turn record:** role (person, ai, tool, system-instruction), plus the provider, model id, response id, stop reason, usage, and timestamp.
- **Part kinds:**
  - `text`
  - `media{mime, inline bytes | blob ref | uri}`, in either direction
  - `tool_call{id, name, args}`
  - `tool_result{call_id, parts[], is_error}`
  - `builtin_tool_call` and `builtin_tool_result` (opaque, with a text/media rendering)
  - `reasoning{summary?, opaque}`
- **Every part** carries an optional `provider_payload{provider, model, account?, raw JSON}`. It holds signatures, `encrypted_content`, `redacted_thinking`, `thoughtSignature`, `phase`, item ids, and the raw native block. It is replayed only when the target provider (and, for Anthropic, the model family and account) matches; otherwise it is dropped.
- **Order inside a turn** must be preserved exactly.

## gai findings

Repo: `/Users/maragubot/Developer/gai`, on `main` at a495533.

- **Core types** in `/Users/maragubot/Developer/gai/chat_complete.go`:
  - `Message{Role, Parts}`; `MessageRole` is only `user` or `model`.
  - `Part{Type, Data, MIMEType}`, plus unexported text, toolCall, and toolResult.
  - `PartType` values: `text`, `data`, `thought`, `tool_call`, `tool_result`.
  - `ToolCall{ID, Name, Args json.RawMessage}`.
  - `ToolResult{ID, Name, Content string, Err}`, with the comment "TODO tool result can be string but also other types, such as image!".
  - `ChatCompleteRequest.System *string`.
  - The response's `Meta` holds only `Usage` and `FinishReason`: no model id and no response id.
- **Clients** in `/Users/maragubot/Developer/gai/clients/{anthropic,openai,google}/chat_complete.go`:
  - **OpenAI uses Chat Completions**, not Responses, so reasoning is neither returned nor accepted. Chat Completions cannot do function calling with GPT-6 Astra or GPT-6.1 Sol [V reasoning guide].
- **Reasoning:**
  - Anthropic and Google emit `ThoughtPart` (text only). The Anthropic `signature`, `redacted_thinking`, and Gemini's `thoughtSignature` are all **dropped**.
  - Passing a thought part back as input returns an error (`errThoughtRoundTripUnsupported`, issues #250 and #256).
  - Because of this, Gemini 3+ multi-step tool calls without signatures should get the documented 400 (the sub-agent's inference; it did not run it).
- **Unmerged branch `worktree-thought-signature-roundtrip`** (`.claude/worktrees/thought-signature-roundtrip`) fixes much of this:
  - It adds `Part.Metadata PartMetadata{Source string, Data []byte}`, an opaque envelope keyed by the client's package path that other clients ignore.
  - It adds lossless `Part.MarshalJSON`/`UnmarshalJSON`.
  - It plumbs the Anthropic and Google signatures through.
  - This matches the `provider_payload` idea above.
- **Images:**
  - Image input works as a `DataPart`: base64 for Anthropic, a data URL for OpenAI, `InlineData` for Google.
  - **There is no image output.** The Google output loop handles only text, thought, and functionCall, so `inlineData` images are discarded. Nothing handles OpenAI image-generation items.
- **Other gaps:**
  - no built-in or server tool parts
  - tool results are text only
  - no mid-conversation system or instruction role
  - no per-part provider identity on `main`
