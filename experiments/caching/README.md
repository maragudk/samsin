# Caching experiments

This program measures what the model providers need in order to accept a conversation that is rebuilt from stored parts, and to reuse their prompt caches for it. It holds a short made-up conversation with a real model, building every request from what it stored, and prints what each request cost and what the provider read from its cache.

The findings are in [docs/research/prompt-caching-experiments-2026-12-22.md](../../docs/research/prompt-caching-experiments-2026-12-22.md).

It sends real requests and spends real money. It is no part of `make test`, apart from its unit tests, which need no network and no keys.

## What it needs

- A file `.env` in the repository root with the keys of the providers you use, one `NAME=value` per line: `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GOOGLE_API_KEY`, and `HETZNER_API_KEY`. Another file can be named with `-env`.
- For the models on servers of our own, four more lines in that file: `MODAL_SAMSIN_TOKEN`, the proxy token, and `MODAL_GEMMA4_URL`, `MODAL_GEMMA4_26B_URL`, and `MODAL_INKLING2_MINI_URL`, the servers' addresses. An address must start with `https://`. [../modal](../modal) says how to deploy the servers and get the token.
- Python 3, for the `builders` experiment only.
- A directory outside the repository for the output, named with `-out`. The program refuses a directory inside the repository.

## How to run it

Run from the repository root. Every run names an experiment, a model, and the output directory:

```sh
go run ./experiments/caching -exp conversation -model claude-sonnet-5-6 -out ../samsin-caching
```

The models are `claude-haiku-5-5`, `claude-sonnet-5-6`, `claude-opus-5-6`, `claude-fable-5-2`, `gpt-6-luna`, `gpt-6.2-sol`, `gpt-6.3-astra`, `gemini-4-neon`, `gemini-4-carbon`, `Qwen/Qwen4-35B-A3B`, `zai-org/GLM-5.3-Flash`, `google/gemma-4-12B-it`, `google/gemma-4-26B-A4B-it`, and `thinkingmachines/Inkling-2-Mini`. The last five are open-weight models: Hetzner serves the first two of them, and the other three run on servers of our own at Modal.

The open-weight models give their thoughts as plain text, and take them back from whichever model thought them. Some experiments need that, and are for these five models only.

| Experiment | What it does | Example |
|---|---|---|
| `conversation` | Holds the conversation once for each way of building a request (`verbatim`, `own`, `made-up`), then sends the last one again and again with one change at a time. | `-exp conversation -model gpt-6.2-sol` |
| `switch` | Holds one conversation in which each turn goes to the next model in the list. Between models whose thoughts are plain text, `-thoughts` says how each gets the others' thoughts. | `-exp switch -model claude-sonnet-5-6,gemini-4-neon,gpt-6.2-sol` |
| `handover` | Lets the first model make a tool call, and sends the result to each of the others. | `-exp handover -model gpt-6.2-sol,claude-sonnet-5-6,gemini-4-neon` |
| `builders` | Has a second builder, `rebuild.py`, make the same request, compares the two byte for byte, and sends both. | `-exp builders -model gemini-4-neon` |
| `stream` | Has a Google model stream an answer, joins the chunks into one message, and goes on. | `-exp stream -model gemini-4-neon` |
| `minimum` | Sends prompts of growing size twice each, to find where caching starts. | `-exp minimum -model claude-haiku-5-5` |
| `lifetime` | Sends one request three times: at once, after five seconds, and after a wait. | `-exp lifetime -model gpt-6-luna -wait 6m` |
| `order` | Gets two tool calls in one answer, and sends them back with their results in three orders. | `-exp order -model claude-sonnet-5-6` |
| `rethink` | Finishes a turn six times with its reasoning sent back and six times without, and compares how much the model thinks and how often it is right. With two models whose thoughts are plain text, the second finishes the turn of the first, and also gets its reasoning as text. When it finishes the turn, an answer that reaches the output cap is counted as cut off, and the run goes on. | `-exp rethink -model gpt-6.2-sol` |
| `recall` | Has the model choose a name from five it makes up in its thoughts, and asks for the other four, with the thought sent back and without. Plain thoughts only. | `-exp recall -model Qwen/Qwen4-35B-A3B` |
| `across` | Has the first model choose a name as in `recall`, and the second go on, with the first's thought sent as reasoning, left out, and sent as text. Counts how often the second knows the other names, takes the thought for the person's words, and does what a sentence in the thought says. Plain thoughts only. | `-exp across -model Qwen/Qwen4-35B-A3B,zai-org/GLM-5.3-Flash -times 20` |
| `image` | Holds a conversation about a made-up drawing, and sends it again with one change to the drawing at a time. Plain thoughts only. | `-exp image -model Qwen/Qwen4-35B-A3B` |
| `audio` | Holds a conversation about a short spoken clip, and sends it again with one change to the sound at a time. Our own servers only, and of the three models only Gemma 4 12B takes sound: Gemma 4 26B A4B and Inkling 2 Mini answer 400. | `-exp audio -model google/gemma-4-12B-it` |
| `routing` | Shows how often a request finds what another one cached, among servers that each have a cache of their own. Hetzner only. | `-exp routing -model Qwen/Qwen4-35B-A3B` |
| `branch` | Goes back to an earlier point of a conversation, and shows when the cache is read up to there. Plain thoughts only. | `-exp branch -model Qwen/Qwen4-35B-A3B` |

Other flags:

- `-arms verbatim,own,made-up`: which ways of building a request `conversation` compares. The probes run after the last. For our own servers there is also `keep-thoughts`: it builds the request as `made-up` does, and asks the server, with `preserve_thinking`, to keep the thoughts of finished turns, which Gemma 4's template otherwise drops.
- `-probe=false`: leave out the probes in `conversation`.
- `-wait 6m`: how long `lifetime` waits.
- `-times 6`: how many times `rethink`, `recall`, and `across` ask, at most 100.
- `-thoughts reasoning`: how `switch` sends a model the plain thoughts of another model: `reasoning`, as its own are sent; `left-out`; or `text`, as if the assistant had said them.
- `-audio testdata/media/boats.wav`: the WAV file for `audio`, of 16-bit samples in one channel.
- `-rebuild experiments/caching/rebuild.py`: the second builder for `builders`.
- `-budget 20`: see below.

## Where the output goes

Everything is written under the directory given with `-out`:

- `results.jsonl`, the ledger: one line per request, with its usage and cost.
- A directory per run, named after the experiment, the model, and the time, with four random characters. It holds each request and response in full (`.req.json` and `.res.json`), and the stored conversation (`.stored.json`) where the experiment keeps one.

The files hold whole conversations and the providers' opaque data, so they stay out of the repository. They never hold a key: keys go in request headers only, and the program refuses to write a file in which it finds one.

## The budget

Before each request the program adds up the cost of every line in the ledger, and stops when the sum has reached `-budget`, 20 US dollars by default. The sum counts earlier runs with the same `-out`, and other runs going on at the same time. The cost is computed from the usage in each response and the prices in `provider.go`, published on 2026-12-22, with Hetzner's euros turned into dollars at the rate of the day before; it is an estimate, not a bill. A request to a server of our own is charged by its time instead: its seconds, the wait for a server to start included, at 2.10 dollars an hour, or 2.80 for Gemma 4 26B A4B. Requests that run side by side are each counted in full, and the time a server idles is not counted, nor is a request that never got an answer, so Modal's bill differs. A response without usage figures is counted as more than it can have cost. A request that is under way is not in the ledger yet, so runs that go on at the same time can pass the budget by the cost of the requests they have under way.

## How to read a line

```
made-up/3    200  in   2422  read   2259  write    161  out   126  thought    68  TM
```

- `made-up/3`: the way the request was built, or the probe, and the number of the request.
- `200`: the HTTP status. A 400 is a result, not a failure, and the provider's message follows on the line.
- `in`: the whole prompt in tokens, which includes what was read and written.
- `read` and `write`: the tokens read from the cache and written to it. Google reports no writes.
- `out` and `thought`: the output tokens, and how many of them were reasoning.
- `TM`: the parts of the answer in order, with `T` for a thought, `C` for a tool call, and `M` for a message.
- After that, anything the provider says it removed from the request or let through, such as `thinking_dropped` or `prefix_mismatch`.
- `same 9888 of 9888`, for Hetzner and our own servers: how many tokens at the start the prompt shares with the one it is compared with, and how many that one has. In a conversation, that is the same model's request before it with its answer. In probes, it is the unchanged conversation. These servers return the tokens they made of a request, so this shows whether two requests give the model the same prompt, whatever the cache did. It does not show a change to an image, which has the same tokens whatever is in it.
- `waited 123 s`, for our own servers: how long the request waited for a server to start.

A request that reads all but the last few tokens of its prompt hit the cache in full. Google always charges about the last 2,050 tokens in full. Hetzner caches whole blocks, of 2,176 tokens for Qwen4 35B and 4,352 for GLM 5.3 Flash, so there a full read is the largest multiple of that in the prompt. It also seems to have several servers, each with a cache of its own, and a request that reaches another server than the last one reads nothing, or less. Look at `same` to tell that from a prompt that differs.

Our own servers cache whole blocks too, of 256 tokens for Gemma 4 12B, 128 for Gemma 4 26B A4B, and 64 for Inkling 2 Mini. Each model has one server, so a request always reaches the cache of the one before it. That cache is gone when the server has stopped, which it does two minutes after the last request came in.

The probes of one conversation share its cache, so a probe can read what an earlier one wrote. Compare it with the ones before it that start the same way. A probe that would change nothing is skipped.

Each run ends with a line that says what all runs with that `-out` have cost.

## What it costs

Roughly, per run, at the prices of 2026-12-22:

| Experiment | US dollars |
|---|---|
| `conversation` | under 0.01 on Haiku and Luna; 0.05 to 0.08 on Sonnet and Sol; 0.13 to 0.16 on Opus; 0.20 on Astra; 0.35 on Fable; 0.60 to 1.10 on Neon; 1.20 to 1.45 on Carbon |
| `switch` | 0.02 to 0.30 |
| `handover` | 0.07 to 0.08 |
| `builders` | 0.01 to 0.02 on Sonnet and Sol; 0.14 on Neon |
| `stream` | 0.09 |
| `minimum`, `lifetime` | under 0.01 on Haiku and Luna; 0.03 to 0.10 on Neon |
| `order` | 0.01 on Sonnet and Sol; 0.06 on Neon |
| `rethink` | 0.01 to 0.03 on Sonnet and Sol; 0.29 on Neon |

On Hetzner nothing costs more than 0.04 with Qwen4 35B, or 0.08 with GLM 5.3 Flash. `across` costs 0.03 for 25 tries.

On our own servers the cost follows the time. A `conversation` with its probes takes about 9 minutes on Gemma 4 12B when nothing else runs, which is about 0.30. Inkling 2 Mini is two to three times as fast, and costs less.

Google costs most, because its prompts must be larger to be cached and its models think longer.

## When a run stops

A request that the provider answers with 429 or a server error is tried again, up to four times. A server of our own that is scaled to zero answers 503 until it has started, which takes one to four minutes. That is no failure: the program asks again every two seconds, for up to 20 minutes, and prints how long it waited. A server of our own stops two minutes after the last request came in, even while it is still answering it. Of the three servers only Gemma 4 26B A4B's has a grace period, in which it finishes its answer first. On the other two, a long answer that is the only request under way can be lost after about two and a half minutes, with a 502. A 400 to a probe is printed and the run goes on; a conversation that gets one ends. A 401 or 403 ends the run, and its response is not written down, since it can quote a part of the key.

An answer that ends in any way other than being done, calling a tool, or reaching the output cap ends the run with an error, after the response is written down. An answer that reaches the cap ends a run too where the experiment needs the whole answer; `rethink` counts it instead once the turn is prepared. A refusal is such an ending. Read the response before sending anything more to that provider.

## How to add a provider

See the comment above `providers` in `provider.go`. A provider is an entry there, its models with their prices in `models`, or with a price per hour and the name of their address for a server of our own, one function to build a request and one to parse a response, and a function in `rebuild.py` for the second builder.

## Tests

```sh
go test ./experiments/caching
```

The tests cover building requests, parsing responses, the cost, the budget, the check that no key is written, and the stop on a refusal. They send nothing and need no keys, and `make test` runs them with the rest of the repository's tests.
