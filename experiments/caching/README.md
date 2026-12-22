# Caching experiments

This program measures what the model providers need in order to accept a conversation that is rebuilt from stored parts, and to reuse their prompt caches for it. It holds a short made-up conversation with a real model, building every request from what it stored, and prints what each request cost and what the provider read from its cache.

The findings are in [docs/research/prompt-caching-experiments-2026-12-22.md](../../docs/research/prompt-caching-experiments-2026-12-22.md).

It sends real requests and spends real money. It is no part of `make test`, apart from its unit tests, which need no network and no keys.

## What it needs

- A file `.env` in the repository root with the keys of the providers you use, one `NAME=value` per line: `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GOOGLE_API_KEY`, and `HETZNER_API_KEY`. Another file can be named with `-env`.
- Python 3, for the `builders` experiment only.
- A directory outside the repository for the output, named with `-out`. The program refuses a directory inside the repository.

## How to run it

Run from the repository root. Every run names an experiment, a model, and the output directory:

```sh
go run ./experiments/caching -exp conversation -model claude-sonnet-5-6 -out ../samsin-caching
```

The models are `claude-haiku-5-5`, `claude-sonnet-5-6`, `claude-opus-5-6`, `claude-fable-5-2`, `gpt-6-luna`, `gpt-6.2-sol`, `gpt-6.3-astra`, `gemini-4-neon`, `gemini-4-carbon`, `Qwen/Qwen4-35B-A3B`, and `zai-org/GLM-5.3-Flash`. The last two are open-weight models served by Hetzner.

| Experiment | What it does | Example |
|---|---|---|
| `conversation` | Holds the conversation once for each way of building a request (`verbatim`, `own`, `made-up`), then sends the last one again and again with one change at a time. | `-exp conversation -model gpt-6.2-sol` |
| `switch` | Holds one conversation in which each turn goes to the next model in the list. With two models at Hetzner, `-thoughts` says how each gets the other's thoughts. | `-exp switch -model claude-sonnet-5-6,gemini-4-neon,gpt-6.2-sol` |
| `handover` | Lets the first model make a tool call, and sends the result to each of the others. | `-exp handover -model gpt-6.2-sol,claude-sonnet-5-6,gemini-4-neon` |
| `builders` | Has a second builder, `rebuild.py`, make the same request, compares the two byte for byte, and sends both. | `-exp builders -model gemini-4-neon` |
| `stream` | Has a Google model stream an answer, joins the chunks into one message, and goes on. | `-exp stream -model gemini-4-neon` |
| `minimum` | Sends prompts of growing size twice each, to find where caching starts. | `-exp minimum -model claude-haiku-5-5` |
| `lifetime` | Sends one request three times: at once, after five seconds, and after a wait. | `-exp lifetime -model gpt-6-luna -wait 6m` |
| `order` | Gets two tool calls in one answer, and sends them back with their results in three orders. | `-exp order -model claude-sonnet-5-6` |
| `rethink` | Finishes a turn six times with its reasoning sent back and six times without, and compares how much the model thinks and how often it is right. With two models at Hetzner, the second finishes the turn of the first, and also gets its reasoning as text. | `-exp rethink -model gpt-6.2-sol` |
| `recall` | Has the model choose a name from five it makes up in its thoughts, and asks for the other four, with the thought sent back and without. Hetzner only. | `-exp recall -model Qwen/Qwen4-35B-A3B` |
| `across` | Has the first model choose a name as in `recall`, and the second go on, with the first's thought sent as reasoning, left out, and sent as text. Counts how often the second knows the other names, takes the thought for the person's words, and does what a sentence in the thought says. Hetzner only. | `-exp across -model Qwen/Qwen4-35B-A3B,zai-org/GLM-5.3-Flash -times 20` |
| `image` | Holds a conversation about a made-up drawing, and sends it again with one change to the drawing at a time. Hetzner only. | `-exp image -model Qwen/Qwen4-35B-A3B` |
| `routing` | Shows how often a request finds what another one cached, among servers that each have a cache of their own. Hetzner only. | `-exp routing -model Qwen/Qwen4-35B-A3B` |
| `branch` | Goes back to an earlier point of a conversation, and shows when the cache is read up to there. Hetzner only. | `-exp branch -model Qwen/Qwen4-35B-A3B` |

Other flags:

- `-arms verbatim,own,made-up`: which ways of building a request `conversation` compares. The probes run after the last.
- `-probe=false`: leave out the probes in `conversation`.
- `-wait 6m`: how long `lifetime` waits.
- `-times 6`: how many times `rethink`, `recall`, and `across` ask, at most 100.
- `-thoughts reasoning`: how `switch` sends a model at Hetzner the thoughts of another model there: `reasoning`, as its own are sent; `left-out`; or `text`, as if the assistant had said them.
- `-rebuild experiments/caching/rebuild.py`: the second builder for `builders`.
- `-budget 20`: see below.

## Where the output goes

Everything is written under the directory given with `-out`:

- `results.jsonl`, the ledger: one line per request, with its usage and cost.
- A directory per run, named after the experiment, the model, and the time, with four random characters. It holds each request and response in full (`.req.json` and `.res.json`), and the stored conversation (`.stored.json`) where the experiment keeps one.

The files hold whole conversations and the providers' opaque data, so they stay out of the repository. They never hold a key: keys go in request headers only, and the program refuses to write a file in which it finds one.

## The budget

Before each request the program adds up the cost of every line in the ledger, and stops when the sum has reached `-budget`, 20 US dollars by default. The sum counts earlier runs with the same `-out`, and other runs going on at the same time. The cost is computed from the usage in each response and the prices in `provider.go`, published on 2026-12-22, with Hetzner's euros turned into dollars at the rate of the day before; it is an estimate, not a bill. A response without usage figures is counted as more than it can have cost. A request that is under way is not in the ledger yet, so runs that go on at the same time can pass the budget by the cost of the requests they have under way.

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
- `same 9888 of 9888`, for Hetzner only: how many tokens at the start the prompt shares with the one it is compared with, and how many that one has. In a conversation, that is the same model's request before it with its answer. In probes, it is the unchanged conversation. Hetzner's servers return the tokens they made of a request, so this shows whether two requests give the model the same prompt, whatever the cache did. It does not show a change to an image, which has the same tokens whatever is in it.

A request that reads all but the last few tokens of its prompt hit the cache in full. Google always charges about the last 2,050 tokens in full. Hetzner caches whole blocks, of 2,176 tokens for Qwen4 35B and 4,352 for GLM 5.3 Flash, so there a full read is the largest multiple of that in the prompt. It also seems to have several servers, each with a cache of its own, and a request that reaches another server than the last one reads nothing, or less. Look at `same` to tell that from a prompt that differs.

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

Google costs most, because its prompts must be larger to be cached and its models think longer.

## When a run stops

A request that the provider answers with 429 or a server error is tried again, up to four times. A 400 to a probe is printed and the run goes on; a conversation that gets one ends. A 401 or 403 ends the run, and its response is not written down, since it can quote a part of the key.

An answer that ends in any way other than being done, calling a tool, or reaching the output cap ends the run with an error, after the response is written down. A refusal is such an ending. Read the response before sending anything more to that provider.

## How to add a provider

See the comment above `providers` in `provider.go`. A provider is an entry there, its models with their prices in `models`, one function to build a request and one to parse a response, and a function in `rebuild.py` for the second builder.

## Tests

```sh
go test ./experiments/caching
```

The tests cover building requests, parsing responses, the cost, the budget, the check that no key is written, and the stop on a refusal. They send nothing and need no keys, and `make test` runs them with the rest of the repository's tests.
