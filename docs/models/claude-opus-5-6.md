# Claude Opus 5.6

**Where it was tried.** Anthropic's own Messages API, version `2026-10-21`, with the beta header `thinking-binding-controls-2026-08-01`, adaptive thinking, and effort medium. Only the caching experiments ran it, on 2026-12-22, in 3 conversations, each probed; the experiments on built-in tools sent it 3 requests to look at shapes. The prototype's client never sent it a request. There it would be `anthropic:claude-opus-5-6`.

**In everything measured it behaves as [Claude Sonnet 5.6](claude-sonnet-5-6.md)**, and for what the four Claude models share, see [Claude Haiku 5.5](claude-haiku-5-5.md). **Measured**, 2026-12-22 ([rejection and distrust][c2], [what must be identical][c4], [reasoning left out][c5]):

- **It refuses a request whose earlier history differs** while a later thought is still sent: a changed call ID, 3 of 3, and a changed system prompt, tool description, first message, first tool result, or first answer.
- **It refuses one thought left out of the middle**, and accepts all thoughts left out.
- **It accepts other providers' turns in between.** Taking turns with GPT-6.3 Astra and Gemini 4 Carbon, every request was answered with nothing reported, 2 runs.
- **One changed byte in a signature is refused**, 1 of 1.
- **A signature** is 888 to 1,552 characters, about 1,100 in the middle.
- **One request that tried to get a thought after a tool call was refused**, with the stop reason `refusal`, category `reasoning_extraction`.

**Not tried on Opus**: the order of two results, which Haiku and Sonnet match by ID; switching to another Claude model; and all that was not tried on Haiku.

[c2]: ../research/prompt-caching-experiments-2026-12-22.md#2-rejection-and-distrust
[c4]: ../research/prompt-caching-experiments-2026-12-22.md#4-what-must-be-identical
[c5]: ../research/prompt-caching-experiments-2026-12-22.md#5-other-providers-in-between-and-reasoning-left-out
