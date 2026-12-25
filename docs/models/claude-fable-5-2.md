# Claude Fable 5.2

**Where it was tried.** Anthropic's own Messages API, version `2026-10-21`, with the beta header `thinking-binding-controls-2026-08-01`, adaptive thinking, and effort medium. Only the caching experiments ran it, on 2026-12-22, in 2 conversations, each probed. It was not run with everything sent back verbatim, as the other three Claude models were. The prototype's client never sent it a request. There it would be `anthropic:claude-fable-5-2`.

**In everything measured it behaves as [Claude Sonnet 5.6](claude-sonnet-5-6.md)**, and for what the four Claude models share, see [Claude Haiku 5.5](claude-haiku-5-5.md). **Measured**, 2026-12-22 ([rejection and distrust][c2], [what must be identical][c4], [reasoning left out][c5]):

- **It refuses a request whose earlier history differs** while a later thought is still sent: a changed ID of the first call, 2 of 2, and a changed system prompt, tool description, first message, first tool result, or first answer.
- **A changed ID of the last call was accepted**, 2 of 2, where Sonnet and Opus refused it. In Fable's conversations no thought came after that call, so nothing was bound to it. The rule is the same.
- **It refuses one thought left out of the middle**, and accepts all thoughts left out.
- **One changed byte in a signature is refused**, 2 of 2.
- **Other text in the place of a thought's readable text is accepted**, with a full cache read, 2 of 2.
- **A signature** is 960 to 1,424 characters, about 1,080 in the middle.

**Not tried on Fable**: the order of two results, other providers' turns in between, switching to another Claude model, and all that was not tried on Haiku.

[c2]: ../research/prompt-caching-experiments-2026-12-22.md#2-rejection-and-distrust
[c4]: ../research/prompt-caching-experiments-2026-12-22.md#4-what-must-be-identical
[c5]: ../research/prompt-caching-experiments-2026-12-22.md#5-other-providers-in-between-and-reasoning-left-out
