# Gemini 4 Neon

**Where it was tried.** Google's own Gemini API, the method `generateContent`, at `thinkingLevel` medium. Nothing here is known of the Interactions API or of Vertex. Only the caching experiments ran it, on 2026-12-22: 3 conversations with record keys as IDs, 2 with Google's IDs, and 1 with everything sent back verbatim. The prototype's client never sent it a request. There it would be `google:gemini-4-neon`; the model the prototype's tests run is [Gemini Helium](gemini-helium.md).

The rules for every model are in the [README](README.md). The other Gemini files point here for what was measured at this API.

## In short

- **Store** the `thoughtSignature` on the part it came with, which is often the tool call and not the thought.
- **Send back** every signature in its place. In a turn that is not finished, a call without one is refused.
- **Watch for** how little is checked. A damaged signature, a changed ID, and a missing ID are all accepted.

## Reasoning

- **The opaque data is a `thoughtSignature`, and it comes on what follows the thought.** It was on the function call, on the first one only when an answer held two, or on the text of an answer. **Measured**, 2026-12-22 ([least to store][c3]).
- **So a stored thought of Google's often has no opaque data.** It looks like a thought in plain text, and only the provider's name says that it is a summary. The prototype goes by the name. **Measured**, 2026-12-23 ([diary, Step 21][d21]).
- **The readable thoughts are not needed.** Sent back or not, the token count and the cache read were the same, 20,338 tokens. The prototype sends a thought back only if it carries a signature itself. **Measured**, 2026-12-22.
- **In a turn that is not finished, a function call without a signature is refused**, whether another provider's model made the call or the signature was left out. **Measured**, 2026-12-22 ([reasoning left out][c5]):

  > Function call is missing a thought_signature in functionCall parts. This is required for tools to work correctly, and missing thought_signature may lead to degraded model performance.

- **A documented dummy gets such a call accepted**: `skip_thought_signature_validator`, or `context_engineering_is_the_way_to_go`. Both worked, 2 runs each way. The prototype puts the first on the first call of a message that has no signature, in every request. **Measured**, 2026-12-22.
- **All reasoning may be left out once the turn is finished**, and not before. **Measured**, 2026-12-22.
- **A signature is 340 to 8,188 characters**, mostly 1,200 to 1,400. **Measured**, 2026-12-22.
- **Without its reasoning it thinks a little more**: 755 thinking tokens on average against 680, over 6 answers each way in 1 run. **Likely**, on that weak evidence.
- **Streamed, the signature of an answer arrives on a last chunk with empty text**, 4 of 4. Joined into one text with that signature, the answer was accepted and shared a cache with the chunks sent apart. The prototype does not stream. **Measured**, 2026-12-22.

## Tool calls

- **A call is a `functionCall` part** with an `id`, a `name`, and `args`, a JSON object. The prototype stores the object as the text received, and Google writes it with line breaks. Arguments that are missing or `null` are stored as `{}`.
- **The ID does not matter to Google.** A changed ID, and no IDs at all, changed nothing, 3 of 3. The prototype sends the record key all the same. **Measured**, 2026-12-22 ([rejection and distrust][c2]).
- **All calls come first, then all results.** Call 1, result 1, call 2, result 2 was refused with the 400 above, since the second call then begins a step without a signature, 2 of 2. Results in the other order from their calls were accepted, 2 of 2. **Measured**, 2026-12-22 ([what must be identical][c4]).
- **A result is a `functionResponse`** with the call's `id`, the tool's `name`, and a `response` object. The prototype puts the text under `output`, or under `error` for a failed result.
- **That member name counts for the cache.** With `result` for `output`, the cache missed from there. **Measured**, 2026-12-22.
- **The order of a call's arguments does not count**, nor their spacing, nor how the person's messages are grouped. **Measured**, 2026-12-22.

## Images

- **In**: JPEG, PNG, WebP, HEIC, and HEIF, as `inlineData`. The prototype takes every Google model to see images and does not ask.
- **A file from the assistant can stand in a message by the assistant.** Google's is the only API of those tried that allows it.
- **The name of a file** goes as `displayName` in `inlineData`. Neon takes it, and did not know the name when asked, 2 of 2. **Measured**, 2026-12-28 ([README](README.md#bytes)).
- **Out**: from Google's image models, as in [Gemini 3.1 Flash Lite Image](gemini-3-1-flash-lite-image.md).

Of these, only the name was tried on Neon.

## The cache

- **It works by itself and promises nothing.** The response gives the read as `cachedContentTokenCount`, and no figure for what was written.
- **A request read the prompt of the one before it, less about 2,050 tokens at its end**, which Google always charged in full. **Measured**, 2026-12-22 ([IDs and the cache][c1]).
- **It sometimes misses for no reason an app can see.** Neon once read nothing for an identical request sent straight after the first, and once read 1,417 tokens short. **Measured**, 2026-12-22.
- **The least that is cached** is 4,096 tokens by the documentation. 2,425 and 2,430 were not cached, and 3,278 and 3,279 were, with 1,206 and 1,207 read. **Measured**, 2026-12-22 ([minimum and lifetime][cmin]).
- **It lasts up to 24 hours** by the documentation, as a best effort. After 6 idle minutes it was still there in 1 run; the other run never read it at all. **Measured**, 2026-12-22.
- **What breaks it** is other text: the system prompt, a tool's description, or the first message, which miss the whole cache; and from the change on, a reworded tool result or answer, and one space at the end of a tool result. **Measured**, 2026-12-22 ([what must be identical][c4]).
- **The model's answer is not cached** until the app sends it back.

## What the prototype sends

`thinkingConfig` with `thinkingLevel` of `medium` and `includeThoughts: true`, if Google's list of models says that the model thinks, and `maxOutputTokens` of 16,000. A tool's schema goes as `parametersJsonSchema`.

## What fails without an error

- **One changed byte in a signature is accepted**, 2 of 2. The request then counted as many tokens as if that part's reasoning had been left out. **Measured**, 2026-12-22 ([least to store][c3]).
- **Nothing in earlier history is checked**, and nothing is reported. Neon and Carbon were each sent the other's signatures, and nothing was said, 2 runs.
- **A cache miss** can be Google's best effort or a fault of the app, and the response does not say which.

## Not tried

At Google's API: images and the cache, another thinking level, failed tool results and the cache, the Interactions API, compaction, and a thought in plain text sent as text. Whether Neon matches two results by ID was not asked; Helium does.

[c1]: ../research/prompt-caching-experiments-2026-12-22.md#1-made-up-ids-and-the-cache
[c2]: ../research/prompt-caching-experiments-2026-12-22.md#2-rejection-and-distrust
[c3]: ../research/prompt-caching-experiments-2026-12-22.md#3-the-least-to-store
[c4]: ../research/prompt-caching-experiments-2026-12-22.md#4-what-must-be-identical
[c5]: ../research/prompt-caching-experiments-2026-12-22.md#5-other-providers-in-between-and-reasoning-left-out
[cmin]: ../research/prompt-caching-experiments-2026-12-22.md#cache-minimum-and-lifetime
[d21]: ../diary/2026-12-20-cli-prototype.md#step-21-real-models-over-plain-http
