# Provider tools experiments

This program tries out ways of storing the model providers' built-in tools, such as web search, code execution, and a shell, in samsin's records. It has a short made-up conversation with a real model that uses one of its provider's own tools, writes what comes back as records in the shape of a candidate design, reads the records back, and builds every next request from them. For each request it prints the tokens used, what the provider read from its cache, and what the provider said it removed, and it adds the cost to a ledger.

The findings are in [docs/research/provider-tools-design-experiments-2026-12-22.md](../../docs/research/provider-tools-design-experiments-2026-12-22.md).

It sends real requests and spends real money. It is no part of `make test`, apart from its unit tests, which need no network and no keys.

## What it needs

- A file `.env` in the repository root with the keys of the providers you use, one `NAME=value` per line: `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GOOGLE_API_KEY`, and `HETZNER_API_KEY`. Another file can be named with `-env`. The two experiments that send nothing, `secrets` and `examples`, need no such file.
- A directory outside every repository for the output, named with `-out`. The program follows links, and refuses a directory that has a `.git` or a `go.mod` in it or in any directory above it. That covers this repository, and the one that a worktree of it lies in.

## How to run it

Run from the repository root. Every run names an experiment and the output directory, and most name a model:

```sh
go run ./experiments/provider-tools -exp conversation -model claude-sonnet-5-6 -tool search -out ../samsin-provider-tools
```

| Experiment | What it does | Example |
|---|---|---|
| `conversation` | Has the conversation with each model named, once for each candidate and run. Before the second turn it sends the probes: the next request built in other ways, one request each. | `-exp conversation -model gpt-6.2-sol -tool code -candidate plain,kinds,kinds-id,item -think` |
| `cross` | Starts the conversation at the first model, and goes on with it at each of the others, from the records. Each of the others gets what the first provider's tool did in three ways: as a function call and its result, as text, and left out. With `item` records only text is tried. It is for `search` and `code`, and refuses `-tool shell`. | `-exp cross -model gpt-6-luna,claude-haiku-5-5,gemini-helium,Qwen/Qwen4-35B-A3B -tool code -candidate kinds,item` |
| `secrets` | Writes the tool set that each candidate would hold for a tool whose declaration carries a secret, with a stand-in for the secret left out, and prints the records. It sends nothing. | `-exp secrets` |
| `examples` | Writes the records that each candidate makes of the made-up answers in `testdata/`, and prints where they are. It sends nothing. | `-exp examples` |
| `raw` | Sends the file named with `-body` to the model's provider as it is, and prints the path of the response. It refuses a body that names another model than `-model`, since the cost is counted at that model's prices. | `-exp raw -model gpt-6.2-sol -body ../request.json` |
| `models` | Prints the names of the models that the provider of the given model lists, to check that the ones used here are current. | `-exp models -model gemini-helium` |

The models are `claude-haiku-5-5`, `claude-sonnet-5-6`, `claude-opus-5-6`, `gpt-6-luna`, `gpt-6.2-sol`, `gemini-helium`, `gemini-4-neon`, and `Qwen/Qwen4-35B-A3B`. The last is an open-weight model that Hetzner serves. It knows only function tools, so it has no tool of its own and is of use only as a later model in `cross`.

The tools are `search`, `code`, and `shell`. OpenAI and Anthropic have all three; Google has `search` and `code`. How each is declared is in `app` in `scenario.go`.

The conversation has three turns. The first needs the provider's tool. The second needs the function tool `read_page`, and something from the first turn. With `code` that is something only the tool's output holds; with `search` and `shell` the model's first answer holds it too, so a right answer there does not show that the model was given the output. The third needs nothing. The program checks each answer and prints `ok`, `wrong`, or, where a model says it can no longer see the code's output, `unseen`.

The flags:

- `-exp`: the experiment.
- `-model`: the model, or several with commas between. `conversation` runs each in turn. In `cross` the first starts and the others go on. `raw` and `models` use the first.
- `-tool search`: the kind of tool: `search`, `code`, or `shell`.
- `-candidate plain,kinds,item`: the candidates to try, with commas between. `kinds-id` is the fourth.
- `-runs 3`: how many times each conversation is had.
- `-probes=false`: leave out the probes in `conversation`.
- `-think`: add to the first turn a sum to work out without tools, so that a model that thinks only when it must leaves a thought beside the tool's call.
- `-body`: for `raw`, the file with the request body.
- `-env .env`: the file with the keys.
- `-out`: the output directory. It is required.
- `-budget 12`: see below.
- `-lexicons experiments/provider-tools/candidates`: the directory with the candidates' Lexicon sketches. `examples` looks for the made-up answers in `testdata` beside it.

## The candidates

A candidate is one way of holding the providers' tools in records. They are in `candidates.go`, and the note describes them.

| Candidate | In short | Lexicons |
|---|---|---|
| `plain` | The tool set holds the function tools only. A call of a provider's tool is a tool call part with the provider's item as opaque content. | the repository's, unchanged |
| `kinds` | A second kind of tool in the set, and two kinds of part for a call and a result of a tool that the provider ran. The ID sent is the record key, after the provider's prefix. | the sketch in `candidates/kinds/` |
| `kinds-id` | `kinds`, with the provider's own ID of such a call kept in opaque content and sent back to that provider. | the same sketch |
| `item` | The tool set also holds the whole list of tools as sent, and whatever the provider did is one part of a new kind with the provider's item as opaque content. | the sketch in `candidates/item/` |

The sketches are Lexicon files named under `org.samsin.sketch.kinds` and `org.samsin.sketch.item`. They are experiments, not samsin's Lexicons, and are published nowhere. Check them with:

```sh
goat lex lint --lint-level info experiments/provider-tools/candidates/kinds
goat lex lint --lint-level info experiments/provider-tools/candidates/item
```

Every record is checked against its candidate's Lexicons before it is written, and a record of the repository's own Lexicons against the rules in `lexicons.CheckRules` too; the sketches have no such rules. A record that fails ends the run.

## Where the output goes

Everything is written under the directory given with `-out`:

- A group directory for each conversation, named `conversation-<model>-<tool>-<candidate>-<run>-<date>-<time>`, or `cross-<first model>-<tool>-<candidate>-<run>-<date>-<time>`, or `raw-<date>-<time>`. It holds each request and response in full, as `NNN-<model>-<label>.req.json` and `.res.json`, where `NNN` counts the requests of the run and a slash in a name is written as an underscore.
- In each group directory, a directory `records`: the conversation as JSON files, one for each record, under `model`, `tools`, and `conversation.part`, with the record key as the file's name. Text that is longer than a record holds, 20,480 bytes, is a file under `blobs`. In `cross` each way of going on at each later model has a copy of its own, `records-<model>-<way>`.
- `results.jsonl`, the ledger: one line per request, with its usage, its cost, and what the provider reported. A checked answer adds a line with a `note`.
- `findings.jsonl`: one line per request of `conversation` and `cross`, with the tool, the candidate, the run, the turn or probe, the status, the cache read, and what was reported. It also holds `think`, whether the first turn held the sum, and on the request that ended a turn `check`, whether the answer held what it should.
- `secrets` and `examples`: the records those two experiments write.

The files hold whole conversations and the providers' opaque data, so they stay out of the repository.

## How keys are kept out of files

The program reads every `NAME=value` line of the `-env` file, and treats every value as a key, whether these experiments use it or not. For a name that ends in `_TOKEN` and a value with a dot in it, each half counts as a key too.

- A key goes into a request header, and nowhere else.
- Before the program writes a file or a line of the ledger, it looks for every key in what it is about to write, also where JSON text spells the key with escapes. If it finds one, it refuses to write and the run ends.
- It follows no redirect, since a redirect would take the key along to another address.
- A response with status 401 or 403 is not written down, since it can quote a part of the key.
- It sends nothing to a provider whose key is missing.

## The budget

Before each request the program adds up the cost of every line in the ledger, and stops when the sum has reached `-budget`, 12 US dollars by default. The sum counts earlier runs with the same `-out`. The cost is computed from the usage in each response and the prices in `provider.go`, published on 2026-12-22, plus the providers' fees for web searches and for a code container. It is an estimate, not a bill, and it counts some fees that are not charged. A response without usage figures is counted as more than it can have cost.

The check is not safe when several processes share one output directory: a request that is under way is not in the ledger yet, so together they can pass the budget. Give each process a directory of its own.

The runs behind the note were 1,843 requests and cost 7.16 US dollars by the count of that time, which took Google's search fee once for each call; the program now takes it for each query.

## How to read a line

A line looks like this; the numbers here are made up:

```
search/kinds/1/turn-2/1                        200  in   6100  read   5900  write    180  out   140  thought    60  TC
```

- `search/kinds/1/turn-2/1`: the tool, the candidate, the run, the turn or the probe, and the number of the request within it. In `cross` the model that started stands in front, as in `gpt-6-luna>code/kinds/1/function/1`, and the way of going on takes the place of the turn.
- `200`: the HTTP status. A 400 is a result, not a failure, and the provider's message follows on the line.
- `in`: the whole prompt in tokens, which includes what was read and written.
- `read` and `write`: the tokens read from the cache and written to it.
- `out` and `thought`: the output tokens, and how many of them were reasoning.
- `TC`: the items of the answer in order, with `T` for a thought, `M` for a message, `C` for a call of a function tool, `B` for a call of a built-in tool that the app runs, `P` for a call that the provider ran, and `R` for its result.
- After that, anything the provider says it removed from the request or let through, such as `prefix_mismatch`, and `REFUSED` for a refusal.

After the last request of a turn the program prints the check and the start of the answer.

The probes are `unchanged`, `left-out`, `undeclared`, `left-out-undeclared`, `as-function`, and `as-text`, built from `plain` records, and `ids-bare` and `ids-none`, built from `kinds` and `kinds-id` records. They are listed in `conversation` in `experiments.go`. All but `unchanged` and `undeclared` change only what a tool run by the provider made, and are skipped in a conversation that holds nothing of the kind, as with `shell`. The probes of one conversation share its cache, so a probe can read what an earlier one wrote.

A run of `conversation`, `cross`, or `raw` ends with a line that says what all runs with that `-out` have cost.

## When a run stops

A request that the provider answers with 429 or a server error is tried again, up to four times. A 400 to a probe is printed and the run goes on. A conversation that gets a 400 ends, and the run goes on with the next candidate. A 401 or 403 ends the run. In `cross`, a first model that answered without its tool is said so, and nothing goes on from that conversation.

A response that holds content the program does not know ends the run with an error, after the response is written down, so that nothing a provider sends goes missing unseen. So does a turn that has no answer after six requests.

**The stop file.** An ordinary refusal by a model is a result, and the ledger marks it `refused`. An answer that cites the provider's terms is different: a refusal that names the terms, a usage or acceptable-use policy, a violation, or what is not allowed or permitted, in its explanation, its stop reason, or its text; or a rejected request whose message names the terms, such a policy, or a violation. The program then writes `stopped-<provider>.txt` in the output directory, with what the provider said and the file that holds the response, and ends the run. A 401 or 403 that names the terms writes the file too, without what was said. While that file is there, or cannot be read, no run with that `-out` sends anything to that provider, `models` included. Read the response, and remove the file only when it is right to go on.

## No command is run

The program never runs a command that a model asks for. A call of a provider's shell is answered with a canned directory name, and a call of `read_page` with a made-up page. Code and searches run on the provider's side.

## How to extend it

- A candidate is an entry in `candidates` in `candidates.go`: what its tool set holds, the parts it writes for an item, and how a part of it goes back into a request. If it changes a Lexicon, it has a directory of sketches under `candidates/`.
- A probe is an entry in the list in `conversation` in `experiments.go`: a name, the candidate whose records it needs, whether it changes only what a provider-run tool made, and a change to the settings of a request.
- A tool of a provider is a case in `app` in `scenario.go`, a turn in `newScenario`, and what `parse.go` and the provider's `build_*.go` need to read and rebuild its items.

## Tests

```sh
go test ./experiments/provider-tools
```

The tests cover writing and reading the records of each candidate, building requests from them, giving another provider what a tool did without anything sealed, taking secrets out of a declaration, the cost, the check that no key is written, the refusal of an output directory inside a repository, the match on an answer that cites terms, and the stop that follows it. They work on the made-up answers in `testdata/`, send nothing, and need no keys, and `make test` runs them with the rest of the repository's tests.
