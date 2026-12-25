# Gemini Helium

**Where it was tried.** Google's own Gemini API, the method `generateContent`, at `thinkingLevel` medium.

- The prototype's tests with real models, 2026-12-23 and 2026-12-24. It is in every one of them, as `google:gemini-helium`.
- The experiments on built-in tools, 2026-12-22: 316 requests.

The caching experiments did not run Helium. They ran [Gemini 4 Neon](gemini-4-neon.md) and Carbon at the same API, and that file has what to store and send. The prototype treats Helium as it would treat them, and Helium passes all its tests. What follows was measured on Helium itself. The rules for every model are in the [README](README.md).

## Measured on Helium

- **A function call without its `thoughtSignature` is refused**, as on Neon: 400, "Function call is missing a thought_signature in functionCall parts", in 4 of 4 conversations of a program that had dropped it by mistake. **Measured**, 2026-12-22 ([built-in tools][tools-method]).
- **A call by another model is accepted with the dummy signature.** The prototype's test of the order of results sends two calls by another model, in a turn that is not finished, and Helium answers. **Measured**, 2026-12-24.
- **Results are matched by ID.** With the results of two calls to one tool stored in the other order, Helium named the right one in 10 of 10 answers. **Measured**, 2026-12-24 ([order of results][order]).
- **Any ID is taken, or none**, also for calls to tools that Google runs itself: 8 of 8 probes for web search and for code. **Measured**, 2026-12-22 ([built-in tools][tools]).
- **`additionalProperties` in a tool's `parameters` is refused.** It happened in 3 conversations of the experiments' program. The prototype sends a schema as `parametersJsonSchema` instead, as stored, and Helium took the prototype's tools. **Measured**, 2026-12-22 and 2026-12-23.
- **A text beside a call is seen again**, and so is an image from the person, also when another model was asked about it first. **Measured** in the prototype's tests, 2026-12-24.
- **Conversations go on across providers.** Helium continued after Claude, GPT, Qwen4 35B, Inkling 2 Mini, both Muse Glimmers, and DeepSeek, and each of them after Helium. **Measured** in the prototype's tests, 2026-12-23 and 2026-12-24.

## The cache

- **Coming back after another provider's turn, it read about 3,900 of 6,000 tokens.** **Measured**, 2026-12-23 ([diary, Step 21][d21]).
- **In the experiments on built-in tools it read 0.59 to 0.65 of the prompt before**, whichever way the records were built. **Measured**, 2026-12-22.
- **With Google's web search on offer, an unchanged request read nothing**, 4 of 4. Why is **Unknown**.
- **A miss is tried once more** in the prototype's test before it fails, since Google promises no more than its best.

## Not tried on Helium

Everything in Neon's file that is not named above: what a changed signature does, the least that is cached and how long, streaming, and what breaks the cache. They are **Likely** as on Neon, since the API is the same, and were not measured.

[order]: ../research/open-weight-model-shapes-2026-12-23.md#muse-glimmer-15-on-our-own-vllm
[tools]: ../research/provider-tools-design-experiments-2026-12-22.md#facts-settled-by-trying
[tools-method]: ../research/provider-tools-design-experiments-2026-12-22.md#method
[d21]: ../diary/2026-12-20-cli-prototype.md#step-21-real-models-over-plain-http
