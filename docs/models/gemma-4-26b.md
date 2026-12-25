# Gemma 4 26B A4B

`google/gemma-4-26B-A4B-it`, an open-weight model by Google under Apache 2.0, with 25.2 billion parameters, of which it uses 3.8 billion for each token.

**Where it was tried.** A server of our own at Modal, the app `samsin-gemma4-26b`: vLLM 0.35.0 on one A100 with 80 GB, with the parsers `gemma4`, the model at revision `4d7ae49` in bfloat16, unquantized. Requests went to Chat Completions at `reasoning_effort` high. Only the caching experiments ran it, on 2026-12-22, in their fifth run: 1,139 requests. The prototype can open it, as `modal:google/gemma-4-26B-A4B-it`, and one of its tests with real models does, since 2026-12-25: the one for a text between a call and its result.

**Its chat template is that of [Gemma 4 12B](gemma-4-12b.md), byte for byte**, and what the template does is the same: the thoughts of finished turns are dropped, a text beside a call is moved, a call's arguments are sorted, and the order of results counts. The probes gave the same results, in 4 of 4 conversations each. This file has what differs, which is therefore the model and not the template. **Measured**, 2026-12-22 ([beside the 12B][c14]).

## What differs from the 12B

| | Gemma 4 12B | Gemma 4 26B A4B |
|---|---|---|
| Open turn with its reasoning: right | 13 of 16 | 46 of 48 |
| Open turn without its reasoning: right | 1 of 16 | 48 of 48 |
| Open turn with Inkling 2 Mini's thoughts as reasoning, left out, as text: right | 16, 3, and 11 of 24 | 19, 36, and 6 of 36 |
| Sound | Taken | Refused with a 400 |
| Size of a cache block | 256 tokens | 128 tokens |
| Tokens a second, alone | About 26 | About 120 |
| A start | 76 to 131 seconds | 96 to 219 seconds |
| Follow-ups that read nothing after a long answer | 2 of 31 | 0 of 36 |

- **It does without the thoughts of an open turn.** Without them it thinks anew, every time. With them it thought more, not less, in 3 of 3 conversations. Why is **Unknown**.
- **With another model's thoughts in an open turn it writes much more**, and then runs into the limit: 16 of 36 answers were cut off at 6,000 tokens. Sent again with a limit of 24,000, it was right in 15 of 16. No answer was wrong. Leave room for a long answer.
- **As text, another model's thought misleads it more than the 12B**: the template moves the text behind the tool's result, and it called the tool again in 26 of 36 tries.
- **It loses a result as the 12B does**, if a text by the assistant stands between it and its call: the result was missing from the prompt in 6 of 6 requests, and the model named six different boats, none of them right, without a thought. With the text before the call, where the prototype now puts it (rule 18), the answer was right in 6 of 6. **Measured**, 2026-12-25, at `reasoning_effort` low ([tool calls](gemma-4-12b.md#tool-calls)).
- **It thinks long in general.** It reached a limit of 6,000 tokens in 26 of 659 answers, and never wrote a text before a tool call, in 125 answers with calls.
- **A cut-off thought comes back as the answer's text**, as with the 12B: in 15 of its 26 cut-off answers, every time the cut fell inside the thought ([running a model ourselves][c10]).
- **A call without an ID gets a 400**, 14 of 14.
- **A sound is refused**: the model "does not have an audio tower". An app must leave the sound out, which means that a conversation with a sound cannot go on with this model.

## The server

- **The idle time counts from the last request that came in**, also while the server is still answering. An answer that took longer was lost with a 502, 2 of 2. With an `exit_grace_period` of five minutes, answers of 164 to 234 seconds came back whole, 4 of 4. Two of about 285 seconds lost their end ([running a model ourselves][c10]).
- **A download of the weights must be committed to the volume**, or the server fails to start for as long as requests come in.

## Not tried

Video, which the model takes as frames by its card. Turns by any model but Inkling 2 Mini. And all that was not tried on the 12B.

[c10]: ../research/prompt-caching-experiments-2026-12-22.md#10-running-a-model-ourselves
[c14]: ../research/prompt-caching-experiments-2026-12-22.md#14-gemma-4-26b-a4b-beside-the-12b
