# GLM 5.3 Flash

`zai-org/GLM-5.3-Flash`, an open-weight model by Z.AI under the MIT license. Hetzner's API also lists it as `z-ai/glm-5.3-flash`.

**Where it was tried.** Hetzner's inference API, Chat Completions, at `reasoning_effort` high. Hetzner runs the NVFP4 quantization on vLLM. Only the caching experiments ran it, on 2026-12-22: 2,285 requests. The prototype's client never sent it a request. There it would be `hetzner:zai-org/GLM-5.3-Flash`.

**It answers every question as [Qwen4 35B](qwen4-35b.md) does**, in 3 conversations each: nothing is checked or removed, a call needs an ID, IDs are not in the prompt, any thought may be left out, results in the other order give the same tokens, and an image must be the same file byte for byte. This file has what differs. **Measured**, 2026-12-22 ([GLM 5.3 Flash][c8]).

## What differs from Qwen4 35B

| | Qwen4 35B | GLM 5.3 Flash |
|---|---|---|
| Space around a thought | Trimmed | Kept in the prompt: a trimmed thought misses the cache from there, 3 of 3 |
| Spacing inside a call's arguments | Same tokens, no full read in 3 runs | Full read in 3 of 3 |
| Efforts documented | none, low, high, xhigh | low, high, max; default max |
| Another effort | `medium` gets a 400 | Taken as max, without an error |
| Size of a cache block | 2,176 tokens | 4,352 tokens |

- **Space around a thought is the difference that matters.** The spec's rule that an app does not trim a thought counts for the cache here.
- **An answer need not have a thought.** At effort high GLM sometimes answers without one.
- **It often writes a text before its tool calls** in one answer. That is one message in the order thought, text, calls, so the records hold it.
- **Its own thought is read and used**: all four names in 16 of 17 conversations with it, and in none without. Qwen's thought served it as well, 18 of 21. **Measured**, 2026-12-22 ([thoughts across models][c9]).
- **It follows a plan found in a thought more readily than Qwen**: the added sentence was obeyed in 14 of 17 conversations with its own thought and 18 of 21 with Qwen's.
- **It takes images**, and answered rightly about one in 3 of 3 runs, also when asked later.

## The effort

`none` does not turn reasoning off. With none, medium, xhigh, max, and no value at all, the prompt was the same; low and high each gave another. GLM thought at low too. So the effort that counts for the cache is the one Hetzner applies, not the one sent. **Measured**, 2026-12-22, 1 run each.

## The cache

- **It holds whole blocks of 4,352 tokens.** 4,283 tokens were not cached, and 4,412 and 4,413 were, 2 runs each. Up to 4,351 tokens at the end of a prompt are paid in full ([minimum and lifetime][cmin]).
- **It lasts between 20 and 60 minutes**, as Qwen's.
- **A follow-up reads nothing about as often as with Qwen**: full reads in 9 of 15, 11 of 15, and 9 of 15 follow-ups.
- **The stored parts rebuild the prompt**: all 45 follow-ups began with the prompt before them and the answer, token for token.
- **One space after the first answer** gave the same tokens, and missed in 3 of 3 conversations and hit in 6 of 6 variants of another experiment. Why is **Unknown**.
- **Whether its cache can be resumed only where an earlier request ended**, as Qwen's, is **Unknown**: the experiment could not show it with blocks this large.

## What fails without an error

- **A trimmed thought** costs the cache from there, and nothing says so.
- **An effort that Hetzner does not know** is taken as max.

## Not tried

Turns by Anthropic, OpenAI, and Google were not sent to GLM; only Qwen's were. Video, which Hetzner's documentation says GLM does not take. The order of two results was not asked of the model itself. And all that was not tried on Qwen.

[c8]: ../research/prompt-caching-experiments-2026-12-22.md#8-glm-53-flash
[c9]: ../research/prompt-caching-experiments-2026-12-22.md#9-thoughts-across-models
[cmin]: ../research/prompt-caching-experiments-2026-12-22.md#cache-minimum-and-lifetime
