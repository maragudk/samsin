# Ministral 3 Reasoning

**Taken out of the prototype on 2026-12-24, and its server at Modal is removed.** Markus decided it: the small Ministral 3 models are probably not representative of open-weight models. They skip tool calls, begin calls by mistake, and think in circles, which made runs with real models unreliable and expensive. What was measured is kept here, since much of it belongs to Mistral's library and not to these two models. What this file says of the prototype was so until that day. The server's file and the client's code for this model are in git at commit `e1909fd`.

**Where it was tried.** A server of our own at Modal: vLLM 0.35.0 on one L40S, with Mistral's own tokenizer and the parsers `mistral`, both models unquantized. Two sizes, `mistralai/Ministral-3-3B-Reasoning-2512` and then `mistralai/Ministral-3-14B-Reasoning-2512`, both Apache 2.0. In the prototype the 14B was `modal:mistralai/Ministral-3-14B-Reasoning-2512`. Measured on 2026-12-23 and 2026-12-24. Where two counts are given, the first is the 3B's and the second the 14B's. The detail is in [the research note][m3].

**Nothing was sent to Mistral's own API.** There thoughts come as chunks inside `content`, by its documentation, which vLLM hides.

The rules for every model are in the [README](README.md).

## It thinks only if a system message tells it to

- **Without a system message it does not think**: 0 of 14 and 0 of 14 first answers had a thought. With "You are helpful." it was 0 of 12 and 0 of 12.
- **With the one that Mistral publishes beside the weights, `SYSTEM_PROMPT.txt`, it does**: 130 of 130 and 180 of 180.
- **With it, the model calls tools less often.** Asked for two calls at once, it made none in 8 of 30 and 14 of 30 answers. Without it, it made both in 13 of 13 and 13 of 13.
- **No setting does the same.** Every `reasoning_effort`, `none` too, is refused with a 400.
- **Every app has to send the same message.** One that sent another, or none, would get no thoughts and lose the whole cache: 0 tokens read of about 1,690, 3 of 3.

The prototype sent Mistral's message word for word with every request, and did not store it. The spec has since settled that such a message is not stored. That it goes word for word with every request is the prototype's own rule 17. The model's chat template would put the instruction in by itself, but Mistral's tokenizer, which vLLM is told to use, does not.

## What Mistral's library refuses

vLLM used Mistral's own library to check a request, and the strictness is the library's. It **Likely** applies to any Mistral model served with that tokenizer ([what may stand between][slow]).

- **A message by the assistant between a call and its result**: 400, "Not the same number of function calls and responses", twice with each size. The prototype put a text that came after a call before it, and the model saw it, 3 of 3.
- **A call without its result.** **Read** by running the library.
- **Two calls whose IDs end in the same nine characters**: 400, "Duplicate tool call id", once with each size. vLLM cuts an ID to its last nine characters. Record keys are times in microseconds, and their last nine characters come round again only after about nine and a half hours, so calls of one answer cannot collide.

## Tool calls

- **A result belongs to its call by ID, cut to nine characters**: two results sent in the wrong order stood in the order of their calls in the prompt.
- **The model sees no ID.** Other IDs gave the same prompt and the same cache read, 3 of 3.
- **Two calls in one answer**: 21 of 30 and 14 of 30 when asked for two at once.
- **A string that looks like a number stays a string**, in every call that came.
- **A text beside a call is in the prompt**, in one message with the call or in two, with the same prompt either way. The 14B found it when asked, 24 of 24; the 3B in 11 of 24.

## Reasoning and the cache

- **A thought comes back as `reasoning`**, as from the other models on vLLM, and every thought sent is in the prompt.
- **Another model's thought is used as its own**: 24 of 24 and 24 of 24.
- **Reasoning left out, or empty, is not refused**: 3 of 3 in each of eight cases.
- **A follow-up reads the last answer too, and not only the last prompt**, 8 of 8 and 8 of 8. The Glimmers' servers did not.
- **What breaks the cache at the start**: tools in another order, and another system message. There is no date in the prompt.

## Answers that do not end

Measured on the 14B, 2026-12-24. Both causes are the model.

- **It begins a call by mistake, and thinks where the tool's name should be.** In 25 of 150 answers to one request the first token began a tool call, and then came the thinking, as plain text. None had ended after 600 tokens. The server's parser takes all of it for the name of a tool, and streams nothing.
- **With `"strict": true` on each tool this does not happen.** vLLM then allows only the names and arguments of the tools on offer: 85 of 550 answers still began with a call, and each was a real call that ended. The prompt and the cache are the same with it and without. The model still calls a tool that nobody asked for.
- **It thinks in circles**, in 3 of 400 answers to one request with `strict`. Two answers came to 16,000 tokens after about 700 seconds.
- **The server stops neither.** It took `thinking_token_budget` and ignored it without an error.

The prototype then sent `strict`, and a limit of 10,000 tokens, which the server could write within the ten minutes that the client waits. After that the tests with it passed, 144 of 144.

## Why it was not reliable enough

Three runs of the prototype's main test, where one model continues after another:

| | 3B | 14B |
|---|---|---|
| Ten pairs with other models | 22 of 30 | 21 of 30 |
| Another model sees the image, six pairs | 18 of 18 | 18 of 18 |
| The same requests after a restart | 1 of 3 | 0 of 3 |

No failure came from the records or from the form of a request. The 14B read a conversation well and often did not call a tool; the 3B often gave the calculator the wrong numbers, or missed what was asked from the conversation. The 14B wrote 25 to 28 tokens a second alone, and often 4,000 to 10,000 tokens of thought for a puzzle.

[m3]: ../research/open-weight-model-shapes-2026-12-23.md#ministral-3-reasoning-on-our-own-vllm
[slow]: ../research/slow-tools-and-multiple-results-2026-12-24.md#1-what-may-stand-between-a-call-and-its-result
