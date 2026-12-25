# GPT-6.2 Sol

**Where it was tried.** OpenAI's own Responses API, with `store: false`, at effort medium.

- The caching experiments, 2026-12-22: 3 conversations, each probed.
- The experiments on built-in tools, 2026-12-22: 344 requests.
- The prototype's tests with real models, 2026-12-23 and 2026-12-24, as `openai:gpt-6.2-sol`. It is there because it checks earlier history, in pairs with Claude Sonnet 5.6, Inkling 2 Mini, and Gemini Helium, and in the test of a restart.

What it stores, sends, and caches is as in [GPT-6 Luna](gpt-6-luna.md). This file has what differs. The rules for every model are in the [README](README.md).

## It removes reasoning where Luna does nothing

A reasoning item is bound to everything before it, earlier reasoning items included. If that differs, Sol answers with a 200, removes every reasoning item made after the difference, and reports each in `input_transformations` with the reason `prefix_mismatch`. The cache is missed from there as well. **Measured**, 2026-12-22, 3 runs each ([rejection and distrust][c2], [what must be identical][c4], [reasoning left out][c5]).

| Change | Sol |
|---|---|
| The `call_id` of an earlier call | Later reasoning removed |
| A message by the assistant without its `phase` | Later reasoning removed |
| The system prompt, or a tool's description | All reasoning removed, whole cache missed |
| A message, a tool result, or an answer reworded | Later reasoning removed |
| One space added to the end of a tool result | Later reasoning removed |
| The members of a call's arguments in another order | Later reasoning removed |
| Two consecutive messages by the person sent as two | Later reasoning removed |
| One reasoning item left out at the start or in the middle | Every later item removed |
| The newest reasoning item left out, or all of them | Accepted |

Spacing inside a call's arguments, and the spacing of the whole request, had no effect.

So an app that reads only the status never learns that the model has lost its reasoning. Read `input_transformations`.

## Other things measured on Sol

- **Results are matched by order, not by ID**: the wrong result in 10 of 10 answers with two results stored in the other order, also with IDs that look like OpenAI's own, and the right one in 10 of 10 in the order of the calls. **Measured**, 2026-12-24 ([order of results][order]).
- **The API accepts the other order all the same**, and call 1, result 1, call 2, result 2 as well, 2 runs each. **Measured**, 2026-12-22 ([what must be identical][c4]).
- **Luna's reasoning is removed** with the reason `model_mismatch`, and Sol reads its own cache again, 2 of 2. **Measured**, 2026-12-22.
- **Other providers' turns in between do no harm.** Taking turns with Claude Sonnet 5.6 and Gemini 4 Neon, every request was answered with nothing reported, and Sol's second turn read all 10,432 tokens that its first had cached, 2 runs. In the prototype's tests it reported nothing left out. **Measured**, 2026-12-22 and 2026-12-23.
- **A call made by another provider's model is accepted** in an open turn, Qwen4 35B's among them, 2 runs each way. **Measured**, 2026-12-22.
- **The opaque data** of a reasoning item is 2,724 to 4,836 characters, about 3,230 in the middle. **Measured**, 2026-12-22.
- **Without its reasoning it thinks a little more**: 44 thinking tokens on average against 27, over 6 answers each way in 1 run. **Likely**, on that weak evidence.
- **It thinks only when it must.** Beside a web search call it returned no reasoning item until the question also asked for a sum. **Measured**, 2026-12-22 ([built-in tools][tools]).

## Tools that OpenAI runs itself

The prototype has none. **Measured**, 2026-12-22 ([built-in tools][tools]):

- **The bare record key cannot be the ID of such a call**: 400 in 9 of 9 probes with web search and 8 of 8 with code. An ID with OpenAI's prefix before the key was accepted.
- **The tool must stay declared.** Without it Sol removed the reasoning, in 4 of 4 runs with search, and missed the whole cache.
- **A web search call may be left out** of a later request: accepted in 5 of 5, with the same cache read and nothing removed.

## Not tried

As for [Luna](gpt-6-luna.md#not-tried).

[c2]: ../research/prompt-caching-experiments-2026-12-22.md#2-rejection-and-distrust
[c4]: ../research/prompt-caching-experiments-2026-12-22.md#4-what-must-be-identical
[c5]: ../research/prompt-caching-experiments-2026-12-22.md#5-other-providers-in-between-and-reasoning-left-out
[order]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-15-on-our-own-vllm
[tools]: ../research/provider-tools-design-experiments-2026-12-22.md#facts-settled-by-trying
