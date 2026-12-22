# Servers of our own at Modal

Two open-weight models, each served by vLLM on a GPU that we rent from [Modal](https://modal.com) by the second. The experiments in [../caching](../caching) send their requests to them. Their findings are in [docs/research/prompt-caching-experiments-2026-12-22.md](../../docs/research/prompt-caching-experiments-2026-12-22.md).

A running server costs real money, about 2.10 US dollars an hour. An idle one stops by itself after two minutes.

## What is here

| File | Modal app, and its volume | Model |
|---|---|---|
| `gemma4.py` | `samsin-gemma4` | `google/gemma-4-12B-it` |
| `inkling2_mini.py` | `samsin-inkling2-mini` | `thinkingmachines/Inkling-2-Mini` |

Each file is a Modal app of its own, with a volume of the same name for the weights and for what vLLM compiles. Both use the image of vLLM 0.35.0, pinned by its digest, on one L40S GPU with 48 GB of memory. Each file pins the revision of its model. The image for Gemma 4 also has the packages that vLLM needs to take sound.

The servers speak the OpenAI Chat Completions API, at `/v1/chat/completions`. They take prompts of up to 65,536 tokens, return the model's thoughts apart from its answer, and report what they read from the prompt cache.

## What you need

- The `modal` command, logged in to the workspace `maragu`.
- A proxy token, to send requests. See below.

Neither model needs a Hugging Face token.

## How to deploy

Run from the repository root:

```sh
modal run experiments/modal/gemma4.py::download
modal deploy experiments/modal/gemma4.py
```

The first command puts the weights in the volume. It runs on a machine without a GPU, takes about two minutes, and is needed once. The second deploys the server and prints its address. Do the same with `inkling2_mini.py`.

Deploying starts no GPU. A container starts with the first request.

## The proxy token

Modal's proxy asks every request for a proxy token. Create one:

```sh
modal workspace proxy-tokens create --name samsin-experiments
```

It prints a token ID, `wk-...`, and a secret, `ws-...`. The secret is shown this once. Tokens in this workspace are limited to environments, so allow the new one in `main`:

```sh
modal workspace proxy-tokens allow <token ID> main
```

Without that step, the right token gets a 401, "Webhook token not found".

A request carries the ID, a dot, and the secret:

```
Authorization: Bearer <token ID>.<secret>
```

The caching experiments read the token and the two addresses from `.env` in the repository root, which git ignores:

```
MODAL_SAMSIN_TOKEN=<token ID>.<secret>
MODAL_GEMMA4_URL=https://<address that deploy printed>
MODAL_INKLING2_MINI_URL=https://<address that deploy printed>
```

An address is given without the path.

To a request with no token, or a wrong one, the proxy itself answers 401, `{"error":"proxy auth required"}`, and no container starts. Never set `unauthenticated=True`: anybody with the address could then start the GPU.

## Starting and stopping

A server scales to zero. With no requests for two minutes its container stops, and the next request starts a new one, which takes about two minutes. There is one container at most. Add no setting that keeps one warm.

While a container starts, a request gets a 503 at once. Modal does not hold it. The client must ask again every couple of seconds until the server answers, as the caching experiments do.

The prompt cache lives in the GPU's memory, so it is gone when the container stops. A conversation that waits more than two minutes between requests reads nothing afterwards.

```sh
modal container list
```

This shows what runs. An empty list means that nothing costs GPU money.

## What it costs

The L40S costs 1.99 US dollars an hour, and about 2.10 with the processor and the memory. Modal charges for the time a container runs: the start and the two idle minutes at the end count, and time scaled to zero does not.

```sh
modal billing report --for today -r h --show-resources
```

## Logs

```sh
modal server logs samsin-gemma4/Server
modal server logs samsin-inkling2-mini/Server
```

vLLM logs no prompts by default, and nothing in the two files turns that on.

## Changing a server

The experiments' results hold for what is pinned. A new model revision, a new image, or another flag to `vllm serve` can change the prompt the model is given, and with it what is cached. After such a change, deploy again and run the experiments again before you trust the earlier numbers.

## How to remove everything

Stop the apps, delete the volumes, and delete the token:

```sh
modal app stop samsin-gemma4
modal app stop samsin-inkling2-mini
modal volume delete samsin-gemma4
modal volume delete samsin-inkling2-mini
modal workspace proxy-tokens list
modal workspace proxy-tokens delete <token ID of samsin-experiments>
```

Then remove the three lines from `.env`.
