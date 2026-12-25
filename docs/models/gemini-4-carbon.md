# Gemini 4 Carbon

**Where it was tried.** Google's own Gemini API, the method `generateContent`, at `thinkingLevel` medium. Only the caching experiments ran it, on 2026-12-22: 2 conversations with record keys as IDs and 2 with Google's IDs. The prototype's client never sent it a request. There it would be `google:gemini-4-carbon`.

**In everything measured it behaves as [Gemini 4 Neon](gemini-4-neon.md).** A changed ID and no IDs at all had no effect, 2 of 2 each; a changed byte in a signature was accepted, 2 of 2; and Neon's signatures sent to it drew no word. **Measured**, 2026-12-22 ([rejection and distrust][c2], [least to store][c3]).

Two things stand out. Both are **Measured**, 2026-12-22.

- **Its opaque data can be large.** A signature was 320 to 23,232 characters, mostly 1,200 to 1,400. The largest came with an answer that thought for about 4,500 tokens. A part's text holds 20,480 bytes, so such a signature has to go in a blob ([least to store][c3]).
- **Its cache missed more often**, with Google's IDs as with record keys, so the IDs are not the cause ([IDs and the cache][c1]):
  - It read nothing at the third request of one conversation with record keys, 0 of 10,928 tokens.
  - It read nothing at the third and fourth requests of one conversation with Google's IDs, 0 of 10,862 and of 14,134.
  - Coming back after turns by Claude Opus 5.6 and GPT-6.3 Astra, it missed once in 2 runs.
  - Spacing inside a call's arguments, which had no effect elsewhere, came with one miss that is not explained.

An app cannot tell such a miss from one it caused. The prototype's test asks a Google model once more before it counts a miss as a failure.

**Not tried on Carbon**: the order of two calls and their results, the two dummy signatures, streaming, and all that was not tried on Neon.

[c1]: ../research/prompt-caching-experiments-2026-12-22.md#1-made-up-ids-and-the-cache
[c2]: ../research/prompt-caching-experiments-2026-12-22.md#2-rejection-and-distrust
[c3]: ../research/prompt-caching-experiments-2026-12-22.md#3-the-least-to-store
