# Slow tools, and several results for one call

Markus asked on 2026-12-24: "Does that mean that tool calls and conversation can't interleave if the tool isn't instant?" He then asked for research into "what other people have done. Also, whether a tool can have multiple results."

**How it was done.** Documentation and source were downloaded and read on 2026-12-24. No model was called. Two things were run locally: the chat templates of 15 open-weight models, and Mistral's own request validator, both on made-up conversations.

**Verified** means read in the provider's or project's own documentation or source, or seen by running that template or validator. **Measured before** means measured by samsin against a running model, in [open-weight-model-shapes-2026-12-23.md](open-weight-model-shapes-2026-12-23.md), the diary, or the brief for this note. **Likely** means inferred, and says from what. **Unknown** means not found.

## Summary

**No, they can interleave, but each provider wants it said in its own way.** What samsin measured so far is the rule for an ordinary call. Anthropic and OpenAI now both have a documented form for a slow one, and the two are opposites:

- **Anthropic** wants a result at once that says `status: "running"`, and takes the outcome later as a second result for the same call. This is several results for one call, by design.
- **OpenAI** wants no result until there is one. The tool is marked `async: true`, the conversation goes on, and the outcome comes later under the call's ID.
- **Google** has it in the Live API only. `generateContent` does not.
- **Mistral's validator** refuses every form of it. **DeepSeek** documents none.
- **One form should fit all of them** (**Likely**, not measured by samsin): an ordinary, final result that says "started", and later an ordinary message with the outcome. Claude Code, Letta, Deep Agents, and Pydantic AI's background tools do this. Its cost is that the outcome is then formally a message by the user, not a tool's result.

**Several results for one call** are documented by Anthropic (after a running result, with an answer by Claude between them) and by Google's Live API (`willContinue`). OpenAI does not say what happens. Mistral's validator refuses them.

**Two traps.** Gemma 4's template drops a late result without an error. And an app that puts the outcome in the place of an earlier placeholder changes history that was already sent, which breaks the cache and can fail Anthropic's check on earlier thinking.

## 1. What may stand between a call and its result

### Ordinary calls

| API | Must the result follow directly? | Message by the person between | Another answer between | Error |
|---|---|---|---|---|
| Anthropic Messages | Yes. **Verified** [a-handle] | No | No | 400, "tool_use ids were found without tool_result blocks immediately after" |
| OpenAI Responses | A call with no result is refused. **Measured before.** OpenAI wrote in 2025 that this API "forces a function response immediately after the function call" [o-notes] | **Unknown** for a plain request. With mid-turn steering, OpenAI itself puts the person's message before the result. **Verified** [o-steer] | **Unknown** | Not in the documentation |
| OpenAI Chat Completions | **Unknown.** The reference states no order [o-chat] | **Unknown** | **Unknown** | Not in the documentation |
| Google `generateContent` | A call with no result is refused. **Measured before.** For parallel calls, all calls come first and then all results. **Verified** [g-sig] | **Unknown** | **Unknown** | 400 for calls and results that alternate |
| Google Interactions, stateless | The history must hold the call and its result, with the model's steps "exactly as received". Order is not stated. **Verified** [g-fc] | **Unknown** | **Unknown** | Not found |
| Mistral, its validator | Yes. **Verified**, run | No | No | See below |
| Mistral's hosted API | The documented flows all have the result directly after the call. **Verified** [m-fc] | **Unknown** | **Unknown** | Not found |
| DeepSeek, Anthropic format | Yes. **Verified** [d-anth] | No | No | Not stated |
| DeepSeek, Chat Completions | Every example has it directly after. No rule is stated. **Verified** [d-tool] | **Unknown** | At Modal, a text between is refused. **Measured before** | At Modal: 400, "insufficient tool messages following tool_calls message" |
| vLLM | The server has no rule of its own that was found. The model's template or tokenizer decides. **Likely**, from the templates below and earlier measurements | Depends on the model | Depends on the model | Depends on the model |

Quotes:

- **Anthropic**: "Tool result blocks must immediately follow their corresponding tool use blocks in the message history. You cannot include any messages between the assistant's tool use message and the user's tool result message. With async tools, this rule applies to a call's first `tool_result` block." In the message with the results, those come first and any text after them.
- **Google**: "When the API returns parallel function calls 'FC1 + signature, FC2', the user response expected is 'FC1+ signature, FC2, FR1, FR2'. If you have them interleaved as 'FC1 + signature, FR1, FC2, FR2' the API will return a 400 error."
- **DeepSeek, Anthropic format**: "the immediately following message must have the `user` role and include a `tool_result` for every tool call".

**Text after a call in the same answer.** With an OpenAI async tool this is the point: "The response can contain both the async call and an answer." **Verified** [o-async]. For ordinary calls no provider's rule was found. Samsin's rule 18 moves such a text before the call for DeepSeek's model at Modal, as it did for Ministral 3 until that was taken out of the prototype on 2026-12-24, and leaves it in place for the others. (On 2026-12-25 it was extended to both sizes of Gemma 4, see below the table.)

### Open-weight models

The templates were run on seven shapes. "Shown" means that the text is in the prompt in the order sent. It does not mean that the model handles it well.

| Shape | 12 templates | gpt-oss-20b, MiniMax-M2 | Gemma 4 26B | Mistral's validator |
|---|---|---|---|---|
| A call with no result, then the person | accepted | accepted | accepted | refused |
| A call, a text by the assistant, the result | shown | **refused** | **result dropped, no error** | refused |
| A call, the person, an answer, then the result | shown | **refused** | **result dropped, no error** | refused |
| Two results for one call, side by side | shown | shown | shown | refused |
| A result, more conversation, a second result for the call | shown | **refused** | **second result dropped, no error** | refused |
| A result, more conversation, the outcome as a message by the person | shown | shown | shown | accepted |
| Two calls, a result for one, then the person | shown, but Llama 3.3 refuses two calls | shown | shown | refused |

All **Verified** by running them. The 12 are Qwen3 8B, DeepSeek V3.1, DeepSeek V4.1 Flash 1214, Muse Glimmer 1.0, Ministral 3 14B, Kimi K2.6, Nemotron 3 Nano, Inkling 2 Mini, Llama 3.3 70B, GLM-4.7, GLM-5, and North Mini Code 1.0. Qwen4 has no template to run.

- **gpt-oss and MiniMax-M2** say: "Message has tool role, but there was no previous assistant message with a tool call!"
- **Mistral's validator** (`mistral-common` 1.13.1, all six versions of its rules) says "Not the same number of function calls and responses", "Unexpected role 'tool' after role 'user'", "Duplicate tool call id … in tool results", or "Unexpected tool call id … in tool results". The template beside the Ministral weights would accept all seven shapes. The strictness is in Mistral's library, which vLLM used in our tests.
- **A call with no result is not accepted by every vLLM server**, as samsin had measured with other models: Mistral's validator refuses it.
- **So Ministral's strictness is not a quirk of that one model.** The rules belong to the library, not to the 14B. **Likely** they apply to any Mistral model served with Mistral's own tokenizer. Whether Mistral's hosted API applies them is **Unknown**.
- **A server can be stricter than the template.** DeepSeek's template shows a text between a call and its result; Modal's endpoint refuses it.

**Measured on 2026-12-25, both sizes of Gemma 4 on our running servers**, with a call, a text by the assistant, and the result: the result was missing from the prompt in 6 of 6 requests to each, no error was given, and the model made up the answer every time. With nothing between, and with the text before the call, it was in the prompt and the answer was right, 6 of 6 each. The prototype now puts such a text before the call for Gemma 4 too ([Gemma 4 12B](../models/gemma-4-12b.md#tool-calls)).

## 2. What providers offer for slow tools

| | How a slow call is marked | At once | Meanwhile | The outcome |
|---|---|---|---|---|
| Anthropic async tools | By the first result: `status: "running"` | That result, required | Answers, other calls, messages by the person | A second `tool_result` with the same ID, in a later user message |
| OpenAI async tools | `async: true` on the tool; the call comes back with `async: true` | Nothing | The same | `function_call_output` with the same `call_id`, in a later request |
| OpenAI Realtime | Automatic | Nothing; the server adds a placeholder of its own | The same | `function_call_output` |
| Google Live API | `behavior: NON_BLOCKING`, the default on the newer Live models | Nothing | The same | `FunctionResponse` with the ID, and `scheduling` |
| Google `generateContent` | None | – | – | – |
| Mistral, DeepSeek | None found | – | – | – |

### Anthropic: async tools

**Verified** [a-async, a-make, a-manage, a-errors, a-features]. Status stable, on a list of models that starts with Opus 4.8 and includes Haiku 5.5.

The history of a slow call:

```
user       Run the tests
assistant  tool_use run_tests (id 1)
user       tool_result (id 1, status "running"): Started job 12. The tests are still running.
assistant  tool_use wait (id 2)
user       tool_result (id 2): A result arrived.
           tool_result (id 1): 227 passed, 1 failed: test_login
```

Instead of `wait`, Claude can end its turn, the person can write, and the conversation goes on for as long as it likes. The rules that matter to samsin:

- **The provider keeps no state.** "It reads a call's state only from the conversation." So the records must be enough to tell a running call from a finished one.
- **A result without `status` is final**, whatever its text says. A later result is then refused.
- **A tool of Anthropic's own type, `wait_20261101`, must be in `tools`** in every request whose history has a running or late result, "even after every call has ended". Adding it later changes `tools` and loses the cache, so it should be there from the first request.
- **The slow tool must stay defined** in every later request too. Rule 6 sends the tools on offer now, so removing a tool from the set would make an old conversation fail with a 400.
- **Two results for one call need an answer by Claude between them.** Each message holds at most one result per call. Results come before any text in the message.
- **An abandoned call should be ended** with a `failed` result. The API does not require it, but "Claude might wait for a result that never arrives".
- **The cache holds**, since late results are added at the end. Editing an earlier result can fail the check on preserved thinking.
- **It does not work with** batches, compaction on demand, organizations set up for HIPAA, or Anthropic's own tool types such as bash.
- **An older model refuses it**: "does not support async tools". The fix given is to rewrite the calls as ordinary ones with one final result.
- **A late result can be a user message on its own.** Anthropic warns not to count it as approval by the person.

`pause_turn` is something else: it is for tools that Anthropic runs, when their loop reaches a limit. **Verified** [a-stop].

### OpenAI: async tools

**Verified** [o-async, o-ref]. For GPT-6 Astra and later, in the Responses API.

- **The call and the tool both carry `async: true`.** The input form of `function_call` has the field, so a stateless app can send it back. The guide's examples use `previous_response_id`; a stateless example was not found.
- **No placeholder.** For a question to the person the guide says: "Don't complete the tool call with an acknowledgment that you displayed the question; its result is the user's answer."
- **Waiting is an ordinary tool that the app defines.** The outcomes go before the wait tool's own result.
- **The person's answer can be a tool's result**: the guide has a tool that asks the person something while the model goes on.
- **What an older model does** with a call that has `async: true` is **Unknown**.

**Background mode** is not this. It runs the model's answer in the background, and an ordinary tool call still ends the answer and waits. **Verified** [o-bg].

**Realtime.** OpenAI writes that without a placeholder "the model sometimes hallucinates the content of a nonexistent function response", so the server adds "placeholder responses with content we've evaluated and tuned". **Verified** [o-notes]. It is the best evidence found that a bare open call is risky with a model not trained for it.

### Google

- **Live API. Verified** [g-live, g-ref]. `scheduling` says when the model takes up the result: `INTERRUPT` at once, `WHEN_IDLE` when it is done talking (the default), or `SILENT`, which only adds it to the context. Some thinking levels do not support scheduling. The session is kept by the server, so there is no history that the app sends.
- **`generateContent`. Verified** [g-ref]: `behavior` is "currently only supported by the BidiGenerateContent method", which is the Live API. `scheduling` and `willContinue` are fields of the shared type, and are "ignored otherwise".
- **Slow tools can bring made-up results here too.** For Live Duplex, Google says to keep tools under about 20 seconds, since slower ones "can cause filler speech or made-up answers". **Verified** [g-live].

### MCP

- **Tasks** are an extension since the 2026-07-28 revision. The server answers a call with a task ID, and the client polls `tasks/get` until it is `completed`, `failed`, or `cancelled`. The final answer holds what the call would have returned. **Verified** [mcp-tasks].
- **Progress notifications** carry a number and an optional text while a request is open. They are not results. **Verified** [mcp-progress].
- **What the model is shown is left to the host.** The proposal calls notifying the model "a host application concern". **Verified** [mcp-1686].
- The proposal also reports a problem with polling by the model: it calls the `get` tool once, ends its turn "claiming to be 'waiting'", and "cannot resume until receiving a new user message". **Verified** [mcp-1686].

## 3. What frameworks and products do

| Project | Stored history for a slow tool | How it becomes a valid request |
|---|---|---|
| Claude Code, Agent SDK | The call, a result that "holds only a placeholder" with a task ID, and later a user message whose origin is `task-notification` | Valid as it is. An MCP call past two minutes is moved to this by itself |
| Letta | A receipt with a task ID as the result; a notification "injected into the conversation" when done | Valid as it is |
| LangChain Deep Agents | A task ID as the result, tools to check, update, cancel, and list, and a notification as a `HumanMessage` with metadata | Valid as it is. Task IDs are also kept apart from the messages, so that compaction does not lose them |
| Pydantic AI, background tools | A "started" result with a task ID; later a part of its own kind that names the call | The later part is sent as framed text that says a tool wrote it |
| Pydantic AI, deferred tools | The run ends with the call open. The app stores the conversation with the open requests | Waits for the result. A new message on top is an error unless the app closes the calls |
| Vercel AI SDK | For Anthropic, `running` and then the outcome under the same ID. For OpenAI, the open call and the outcome later | The providers' own async tools. Otherwise an open call gives `MissingToolResultsError`, or is left out with `ignoreIncompleteToolCalls` |
| Google ADK | A first result, for example "pending", and later results with the same call ID, all as events | **Only the last result is sent**, in the place directly after the call. If the newest event is such a result, everything between the call and it is left out of that request |
| OpenAI Agents SDK | Approvals: the run pauses and its state is saved with the open call | Open calls are removed before sending, but the source can keep those with `async: true`. No option on `function_tool` for async calls was found |
| LangGraph | `interrupt()` saves the state at the call and waits without limit | The call is not sent until it has a result. A new message on top gives `INVALID_CHAT_HISTORY` |

All **Verified** [f-*].

The patterns, in short:

1. **Placeholder, then a message.** The most common one for work that goes on beside the conversation. It needs nothing from the provider. The message has to be marked as not written by the person. Claude Code, Deep Agents, and Pydantic AI do that in their own data; for Letta it was not found.
2. **Placeholder, then a tool that fetches.** The outcome is an ordinary result of a second call. It is valid everywhere, but the model has to remember to ask.
3. **The provider's own async form.** The newest, and different for each provider.
4. **Pause.** The usual one for approvals. The conversation stops until the answer comes, and a new message is refused, or closes the call.
5. **Repair.** Pydantic AI adds a result to a call that never got one: "The tool call was interrupted before a result was produced." The text has no time in it, so the same history always gives the same request and keeps the cache. **Verified** [f-pyd-hist].

## 4. Several results for one call

| | Accepted? |
|---|---|
| Anthropic | **Yes**, if every result but the last is `running` and Claude answers between them. **No** after a final result, or side by side: "each tool_use must have a single result". **Verified** [a-errors] |
| OpenAI Responses | **Unknown.** The guide always shows one. Nothing says that a second is refused |
| Google Live API | **Yes**, for `NON_BLOCKING` calls. `willContinue` turns "the function call into a generator". After `false`, "future responses will not be considered". **Verified** [g-ref] |
| Google `generateContent` | **Unknown.** `willContinue` is ignored there |
| Mistral's validator | **No. Verified**, run |
| DeepSeek | **Unknown** |
| vLLM with other models | Side by side, all 15 templates show both. Later in the conversation, 12 do. **Verified**, run |

- **Amending a result.** No provider documents one that replaces another. An Anthropic late result adds to what came before. After the final one, Anthropic says to return more output "from a later tool call".
- **Progress for the person only.** In the Vercel AI SDK a tool can yield several values. Only the last is the result, and the earlier ones go to the screen, not to the model. MCP's progress is alike. **Verified** [f-ai, mcp-progress].
- **Progress for the model costs a request** each time at Anthropic, which advises collecting updates into one. **Verified** [a-manage].

## 5. What follows for a store of conversation records

These are options, not a proposal. Nothing here is agreed.

**What the records can already say.** A `toolResult` names its call, and every part names the part before it. So a result can stand anywhere later in the chain, and several can name one call. Nothing says whether a result is final, that a call is still running, or that a message was written by neither the person nor the model.

**A sentence in the spec to look at.** "The result of a tool call belongs to the turn of the assistant that made the call", and a turn is "a run of consecutive parts by the same participant". A result that comes after a message by the person cannot be in that turn.

### The cases

| Case | Anthropic | OpenAI | Google `generateContent` | Mistral's library | Other open models |
|---|---|---|---|---|---|
| A. A call still running, and the person writes | A `running` result, made up by the app or stored | The open call, with `async: true` | Needs a made-up result | Needs a made-up result | Accepted open; what the model does is unknown |
| B. A call that never got a result | A `failed` result | A made-up result | A made-up result | A made-up result | Either |
| C. A placeholder, then the outcome | Both results, the first `running` | **Unknown** as two outputs. As a message, or the open call with only the outcome | As a message | As a message | As a message; as a second result it depends on the template |
| D. Several results over time | Yes, with answers between | **Unknown** | **Unknown** | No; join them, or send later ones as messages | Depends on the template |
| E. Conversation between a call and its outcome | Yes, by A and C | Yes, with `async: true` | Only by a placeholder and a message | The same | Depends on the template |

"A made-up result" is one that the app writes into the request and that is in no record. "As a message" is an ordinary user message with the outcome. That it works for Google is **Likely**, since it has only ordinary parts; it is what the frameworks above send to every provider.

### Options

**1. Tools must be quick, or the conversation waits.** A call without a result blocks the next message, or is closed by it.
- For: no new form; every provider accepts it.
- Against: the person waits. An outcome that comes after the call was closed has no place.

**2. A placeholder is an ordinary result, and the outcome is a new part of another kind.**
- For: one request shape for every provider. The templates and Mistral's validator took it here, and the frameworks above send it to the others; samsin has not measured it. It never changes what was already sent. It is what most products do.
- Against: the outcome needs an author. Every part is by the person or an assistant, and this is by neither in the usual sense. In a request it goes as a user message, which models can take as the person's words. Anthropic warns that Claude can also mistake outside text in a user message for the result of a running call.

**3. The outcome is a later result for the same call, and each provider gets its own form.**
- For: the records say what happened. It fits Anthropic's and OpenAI's own forms, which their models support.
- Against: the most rules. Someone must know from the records whether the first result was final. Mistral, gpt-oss, MiniMax, Google, and older models at Anthropic need a fallback, which is the message of option 2. Anthropic's `wait` tool, its calls, and their results need a place or a rule.

**4. The outcome stands in for the placeholder in the request.** Google ADK does this.
- For: valid everywhere, as one call with one result.
- Against: it changes history that was already sent. The cache is lost from there on, and at Anthropic an edit before a thinking block can fail the prefix check. Answers given in between then seem to know the outcome, or contradict it.

**5. No placeholder is stored; the app makes one up for providers that need it.** Fits with option 3.
- For: the records hold only what happened. OpenAI and Anthropic can both be served from them.
- Against: every app must make up the same text, byte for byte, or lose the cache. The text becomes part of the rules, as with rule 12. It must stay in later requests even after the outcome has come.

### Questions that come with any of them

- **Who ends a call when the app that ran it is gone?** Another app can only see that there is no outcome. Providers do not track it.
- **Which branch gets the outcome?** The person can rewind while a tool runs. The result can then name the end of the old branch, or the new one, where the call may not exist.
- **Two writers.** The outcome and a message by the person can arrive together and name the same part before them. By the spec that is a branch.
- **Is progress stored at all?** Most frameworks show it and do not keep it.
- **Moving to another provider while a call runs.** An open call from OpenAI needs a made-up result at Anthropic. A `running` result from Anthropic has no known counterpart at OpenAI.

## Unknown, and what would need a measurement

1. **OpenAI**: an async call sent back from our own history (`store: false`), a message by the person, then the outcome. Also two outputs for one call, and `async: true` sent to a model before GPT-6 Astra.
2. **OpenAI**: an ordinary call, a message by the person, then its result, in one request.
3. **Anthropic**: the whole async form with record keys as IDs, and the cache after a late result. Whether the `wait` tool in every request makes Claude call it when nothing runs.
4. **Google**: a message or a text between a call and its result, and two results for one call, in `generateContent`.
5. **Open models on our vLLM**, Inkling 2 Mini among them: whether a model makes up a result for an open call, and whether it uses a late one. The templates only show that the text arrives.
6. **Placeholder and message everywhere**: whether each model uses the outcome, and whether it takes it as the person's words. This is the one shape that should work with all of them.
7. **Gemma 4**: that a late result is really lost on a running server. Answered on 2026-12-25 for a text by the assistant between a call and its result: it is. A message by the person there, and a second result, were not tried.
8. **DeepSeek's and Mistral's own APIs**: samsin has no account at either, so only Modal's endpoint and our own vLLM can be asked.

## Sources

All fetched on 2026-12-24. Source files are from the `main` branch on that day, except vLLM's at v0.35.0.

Anthropic, under https://platform.claude.com/docs/en/:

- [a-handle] agents-and-tools/tool-use/handle-tool-calls
- [a-async] agents-and-tools/tool-use/async-tools
- [a-make] agents-and-tools/tool-use/make-tool-calls-async
- [a-manage] agents-and-tools/tool-use/manage-async-tool-calls
- [a-errors] agents-and-tools/tool-use/async-tool-errors
- [a-features] agents-and-tools/tool-use/async-tools-with-other-features
- [a-safe] agents-and-tools/tool-use/handle-async-tool-output-safely, for the two warnings about user messages
- [a-stop] build-with-claude/handling-stop-reasons

OpenAI:

- [o-async] https://developers.openai.com/api/docs/guides/async-tool-calling
- [o-ref] https://developers.openai.com/api/reference/resources/responses/methods/create
- [o-chat] https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create
- [o-steer] https://developers.openai.com/api/docs/guides/steering
- [o-bg] https://developers.openai.com/api/docs/guides/background
- [o-prefix] https://developers.openai.com/api/docs/guides/keep-prefix-unchanged, on changed history
- [o-notes] https://developers.openai.com/blog/realtime-api (from 2025, so older than async tools in the Responses API)

Google:

- [g-fc] https://aistudio.google.com/docs/function-calling, also with `?generate-content=true`
- [g-sig] https://aistudio.google.com/docs/thought-signatures?generate-content=true
- [g-live] https://aistudio.google.com/docs/live-api/tools and https://aistudio.google.com/docs/live-api/duplex
- [g-ref] https://aistudio.google.com/api-reference/caching and https://aistudio.google.com/api-reference/generate-content (`FunctionResponse`, `FunctionDeclaration`)
- https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/live-api/asynchronous-function-calling

Mistral, DeepSeek, vLLM, and templates:

- [m-fc] https://docs.mistral.ai/inference/conversations/function-calling
- https://github.com/mistralai/mistral-common, `src/mistral_common/protocol/instruct/validator.py`; run as version 1.13.1
- [d-anth] https://api-docs.deepseek.com/guides/anthropic_api/
- [d-tool] https://api-docs.deepseek.com/guides/tool_calls/
- https://github.com/vllm-project/vllm, `vllm/entrypoints/openai/responses/utils.py` and `vllm/tokenizers/mistral.py`
- `chat_template.jinja` or `tokenizer_config.json` on https://huggingface.co of Qwen/Qwen3-8B, deepseek-ai/DeepSeek-V3.1, deepseek-ai/DeepSeek-V4.1-Flash-1214, meta-models/Muse-Glimmer-30B, mistralai/Ministral-3-14B-Reasoning-2512, moonshotai/Kimi-K2.6, nvidia/NVIDIA-Nemotron-3-Nano-30B-A3B-BF16, thinkingmachines/Inkling-2-Mini, unsloth/Llama-3.3-70B-Instruct (a copy by Unsloth), zai-org/GLM-4.7, zai-org/GLM-5, CohereLabs/North-Mini-Code-1.0, openai/gpt-oss-20b, MiniMaxAI/MiniMax-M2, and google/gemma-4-26B-A4B-it

MCP, under https://modelcontextprotocol.io/:

- [mcp-tasks] extensions/tasks/overview
- [mcp-progress] specification/2026-07-28/basic/patterns/progress
- [mcp-1686] seps/1686-tasks (kept there as a historical record)

Frameworks:

- [f-cc] https://code.claude.com/docs/en/agent-sdk/typescript, https://code.claude.com/docs/en/mcp, https://code.claude.com/docs/en/interactive-mode, https://code.claude.com/docs/en/sub-agents
- [f-letta] https://docs.letta.com/configuration/subagents
- [f-deep] https://docs.langchain.com/oss/python/deepagents/async-subagents
- [f-lang] https://docs.langchain.com/oss/python/langgraph/interrupts and https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CHAT_HISTORY
- [f-pyd-bg] https://pydantic.dev/docs/ai/harness/background-tools
- [f-pyd-def] https://pydantic.dev/docs/ai/deferred-tools
- [f-pyd-hist] https://pydantic.dev/docs/ai/core-concepts/message-history
- [f-ai] https://ai-sdk.dev/providers/ai-sdk-providers/anthropic, https://ai-sdk.dev/providers/ai-sdk-providers/openai, https://ai-sdk.dev/docs/ai-sdk-core/tools-and-tool-calling, https://ai-sdk.dev/docs/troubleshooting/missing-tool-results-error
- [f-adk] https://github.com/google/adk-docs, `docs/tools-custom/function-tools.md`; https://github.com/google/adk-python, `src/google/adk/flows/llm_flows/tools/_rearranger.py`
- [f-oai] https://github.com/openai/openai-agents-python, `docs/human_in_the_loop.md`, `docs/tools.md`, `src/agents/run_internal/items.py`

From this repository: `docs/spec.md`, `llm/llm.go`, `lexicons/org/samsin/alpha/conversation/part.json`, and `docs/research/open-weight-model-shapes-2026-12-23.md`.
