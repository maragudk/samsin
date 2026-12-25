# Claude Sonnet 5.6

**Where it was tried.** Anthropic's own Messages API, version `2026-10-21`, with the beta header `thinking-binding-controls-2026-08-01`, adaptive thinking, and effort medium.

- The caching experiments, 2026-12-22: 3 conversations, each probed.
- The experiments on built-in tools, 2026-12-22: 260 requests.
- The prototype's tests with real models, 2026-12-23 and 2026-12-24, as `anthropic:claude-sonnet-5-6`. It is there because it checks earlier history, in pairs with GPT-6.2 Sol, Inkling 2 Mini, and Gemini Helium, and in the test of a restart.

What it stores, sends, and caches is as in [Claude Haiku 5.5](claude-haiku-5-5.md). This file has what differs. The rules for every model are in the [README](README.md).

## It refuses what Haiku allows

A thought is bound to everything before it. If that differs from when the thought was made, and the thought is still sent, Sonnet answers with a 400. **Measured**, 2026-12-22, 3 runs each ([rejection and distrust][c2], [what must be identical][c4]).

| Change before a thought that is still sent | Sonnet 5.6 |
|---|---|
| The ID of an earlier call | Refused |
| The system prompt, or a tool's description | Refused |
| The first message, the first tool result, or the first answer reworded | Refused |
| One thought from the middle left out | Refused |
| One space added to the end of a tool result | Accepted, nothing reported, miss from there |
| The members of a call's arguments in another order | Accepted, nothing reported, miss from there |
| Two consecutive messages by the person sent as two | Accepted, nothing reported, whole cache missed |

The error names the place:

> messages.3.content.0: Invalid `signature` in `thinking` block. The block is bound to a different conversation. Remove the block, or set `thinking.block_binding.prefix_mismatch_behavior` to "drop_block". Content before this block differs from when it was created, first at `messages.1.content.1`.

For a thought left out of the middle it is: "The `thinking` block that preceded this one when it was created is missing from this request."

**What still works**

- **Leaving out all thoughts**, in a finished turn or an open one. It costs one miss: 2,069 of 2,939 tokens were read, and 2,935 in the next request. **Measured**, 2026-12-22 ([reasoning left out][c5]).
- **Leaving out the oldest thought, or the newest.** **Measured**, 2026-12-22.
- **`drop_block`.** With that setting the request is answered, every thought after the change is removed with the reason `prefix_binding_mismatch`, and the cache is read up to the first of them, 2,259 of 2,984 tokens. **Measured**, 2026-12-22.
- **A new ID for the newest call of an open turn**, whose result is being sent for the first time. A thought made before a call does not depend on the call's ID, which is why record keys work from the first time a call is sent back. **Measured**, 2026-12-22.

So for this model an app either has the conversation exactly as it was sent, or sends no thoughts.

## Other things measured on Sonnet

- **Haiku's thoughts are let through.** Sent Haiku 5.5's thoughts, Sonnet reported nothing, and read its own cache again, 2 of 2. **Measured**, 2026-12-22 ([other providers in between][c5]).
- **Other providers' turns in between do no harm.** Taking turns with Gemini 4 Neon and GPT-6.2 Sol, every request was answered with nothing reported, and Sonnet's second turn read all 7,208 tokens that its first had cached, 2 runs. In the prototype's tests it reported nothing left out. **Measured**, 2026-12-22 and 2026-12-23.
- **A call made by another provider's model is accepted** in an open turn, 2 runs each way. **Measured**, 2026-12-22.
- **Results are matched by ID**: right in 10 of 10 with two results stored in the other order. **Measured**, 2026-12-24 ([order of results][order]).
- **The order of calls and results is free**, as far as the API goes. Results in the other order from their calls were accepted, and so was call 1, result 1, call 2, result 2, 2 runs each. **Measured**, 2026-12-22 ([what must be identical][c4]).
- **A signature** is 884 to 2,476 characters, about 1,090 in the middle. **Measured**, 2026-12-22.
- **Without its reasoning it thinks a little more**: 103 thinking tokens on average against 46, over 6 answers each way in 1 run. **Likely**, on that weak evidence.
- **It refused to be led into thinking after a tool call.** Two requests that tried to get a thought after a call in the same answer ended with the stop reason `refusal`, category `reasoning_extraction`. The attempt was stopped. **Measured**, 2026-12-22 ([rejection and distrust][c2]).

## Tools that Anthropic runs itself

The prototype has none. **Measured**, 2026-12-22, 3 of 3 runs each for search and for code execution, unless a count is given ([built-in tools][tools]):

- **The record key cannot be the ID of such a call**: 400, bare in 6 of 6 probes for each tool, and with Anthropic's prefix in 3 of 3 runs.
- **Such a call cannot be left out, or sent as a function call or as text**, while a thought of the same answer is sent: 400.
- **The tool must stay declared**: 400 without it.
- With Anthropic's own ID kept, everything was accepted with a full cache read.

## What fails without an error

Little, since this model refuses where Haiku reports. A reordered argument, a trailing space, and messages grouped another way are accepted and reported nowhere; only the cache figures show them.

## Not tried

As for [Haiku 5.5](claude-haiku-5-5.md#not-tried).

[c2]: ../research/prompt-caching-experiments-2026-12-22.md#2-rejection-and-distrust
[c4]: ../research/prompt-caching-experiments-2026-12-22.md#4-what-must-be-identical
[c5]: ../research/prompt-caching-experiments-2026-12-22.md#5-other-providers-in-between-and-reasoning-left-out
[order]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-15-on-our-own-vllm
[tools]: ../research/provider-tools-design-experiments-2026-12-22.md#facts-settled-by-trying
