# GPT-6.3 Astra

**Where it was tried.** OpenAI's own Responses API, with `store: false`, at effort medium. Only the caching experiments ran it, on 2026-12-22, in 3 conversations, each probed. The prototype's client never sent it a request. There it would be `openai:gpt-6.3-astra`.

**In everything measured it behaves as [GPT-6.2 Sol](gpt-6-2-sol.md)**, and for what the three GPT models share, see [GPT-6 Luna](gpt-6-luna.md). **Measured**, 2026-12-22 ([rejection and distrust][c2], [least to store][c3], [what must be identical][c4], [reasoning left out][c5]):

- **It removes reasoning made after anything that changed**, with a 200 and the reason `prefix_mismatch` in `input_transformations`: a changed `call_id`, 3 of 3, a message without its `phase`, 3 of 3, and the changes in Sol's table.
- **One reasoning item left out at the start or in the middle takes every later one with it.** All of them left out is accepted.
- **It accepts other providers' turns in between.** Taking turns with Claude Opus 5.6 and Gemini 4 Carbon, every request was answered with nothing reported, 2 runs.
- **The opaque data** of a reasoning item is 2,596 to 3,704 characters, about 2,980 in the middle.

**Not tried on Astra**: the order of two results. Luna and Sol go by the order and not by the ID, so Astra **Likely** does too, and the prototype sends results in the order of their calls to every model. Switching to another GPT model was not tried either, nor anything that was not tried on Luna.

[c2]: ../research/prompt-caching-experiments-2026-12-22.md#2-rejection-and-distrust
[c3]: ../research/prompt-caching-experiments-2026-12-22.md#3-the-least-to-store
[c4]: ../research/prompt-caching-experiments-2026-12-22.md#4-what-must-be-identical
[c5]: ../research/prompt-caching-experiments-2026-12-22.md#5-other-providers-in-between-and-reasoning-left-out
