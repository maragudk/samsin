# Models at Modal

Five open-weight models, each served by vLLM on a GPU that we rent from [Modal](https://modal.com) by the second. The experiments in [../caching](../caching) send their requests to the first three. Their findings are in [docs/research/prompt-caching-experiments-2026-12-22.md](../../docs/research/prompt-caching-experiments-2026-12-22.md). What was tried on Muse Glimmer 1.0 and 1.5 is in [docs/research/open-weight-model-shapes-2026-12-23.md](../../docs/research/open-weight-model-shapes-2026-12-23.md), with what was tried on Ministral 3, whose server was removed on 2026-12-24.

A running server costs real money, 2.10 to 2.80 US dollars an hour. It stops by itself after its last request came in: about two minutes after for the two Gemma servers, and about ten for Inkling 2 Mini and the two Muse Glimmer servers.

Modal also hosts a sixth model for us, DeepSeek V4.1 Flash 1214, on servers that are not ours. It is paid per token, and has [a section of its own](#deepseek-hosted-by-modal). Everything else here is about our own servers.

## What is here

| File | Modal app, and its volume | Model | GPU | US dollars an hour, for the GPU |
|---|---|---|---|---|
| `gemma4.py` | `samsin-gemma4` | `google/gemma-4-12B-it` | L40S, 48 GB | 1.99 |
| `gemma4_26b.py` | `samsin-gemma4-26b` | `google/gemma-4-26B-A4B-it` | A100, 80 GB | 2.69 |
| `inkling2_mini.py` | `samsin-inkling2-mini` | `thinkingmachines/Inkling-2-Mini` | L40S, 48 GB | 1.99 |
| `glimmer1.py` | `samsin-glimmer1` | `meta-models/Muse-Glimmer-30B` | A100, 80 GB | 2.69 |
| `glimmer15.py` | `samsin-glimmer15` | `meta-models/Muse-Glimmer-1.5-30B` | A100, 80 GB | 2.69 |

Each file is a Modal app of its own, with a volume of the same name for the weights and for what vLLM compiles. Each runs on one GPU, with an image of vLLM that is pinned by its digest: the nightly build of 2026-12-24 for Muse Glimmer 1.5, and 0.35.0 for the others. Each file pins the revision of its model. The weights of Gemma 4 26B A4B are 52 GB and those of each Muse Glimmer are 60 GB, more than an L40S holds, so they run on an A100 with 80 GB. The image for Gemma 4 12B also has the packages that vLLM needs to take sound; the other models take none.

The servers speak the OpenAI Chat Completions API, at `/v1/chat/completions`. They take prompts of up to 65,536 tokens, return the model's thoughts apart from its answer, and report what they read from the prompt cache.

Muse Glimmer 1.5 is on a nightly build because vLLM 0.35.0 ignores one of the model's settings for images, `use_ij_pos_encoding`, and gives no error. With this model, 0.35.0 also runs out of the GPU's memory while it starts, since it keeps room for video. It starts with `--limit-mm-per-prompt '{"video": 0}'`. Before you move to a release, check that its source reads that setting.

## What you need

- The `modal` command, logged in to the workspace `maragu`.
- A proxy token, to send requests. See below.

None of the models needs a Hugging Face token.

## How to deploy

Run from the repository root:

```sh
modal run experiments/modal/gemma4.py::download
modal deploy experiments/modal/gemma4.py
```

The first command puts the weights in the volume. It runs on a machine without a GPU, takes two to five minutes, and is needed once. The second deploys the server and prints its address. Do the same with `gemma4_26b.py`, `inkling2_mini.py`, `glimmer1.py`, and `glimmer15.py`.

Each download ends with `volume.commit()`. Without it the app can stop before the weights are in the volume, as happened with the 26B's largest file, of 50 GB. The server then fails to start, about once a minute for as long as requests come in.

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

The caching experiments and `make test-live` read the token and the addresses from `.env` in the repository root, which git ignores. The program itself takes them from the environment:

```
MODAL_SAMSIN_TOKEN=<token ID>.<secret>
MODAL_GEMMA4_URL=https://<address that deploy printed>
MODAL_GEMMA4_26B_URL=https://<address that deploy printed>
MODAL_INKLING2_MINI_URL=https://<address that deploy printed>
MODAL_GLIMMER1_URL=https://<address that deploy printed>
MODAL_GLIMMER15_URL=https://<address that deploy printed>
MODAL_DEEPSEEK_FLASH_1214_URL=https://<service_url of the endpoint>
```

An address is given without the path.

To a request with no token, or a wrong one, the proxy itself answers 401, `{"error":"proxy auth required"}`, and no container starts. Never set `unauthenticated=True`: anybody with the address could then start the GPU.

## Starting and stopping

A server scales to zero. Some time after the last request came in, its container stops, and the next request starts a new one. There is one container at most. Add no setting that keeps one warm for good.

That time is `scaledown_window`: two minutes for the two Gemma servers, and ten for Inkling 2 Mini and the two Muse Glimmer servers, which are for the tests with real models and have to stay warm through a run. The ten idle minutes cost about 0.35 US dollars each time on an L40S, and about 0.45 on the A100 that each Muse Glimmer has.

A start took 76 to 138 seconds for Gemma 4 12B and Inkling 2 Mini, and 96 to 219 seconds for Gemma 4 26B A4B. The first start of Muse Glimmer 1.5 took 202 seconds.

Modal counts that time from the moment a request comes in, also while the server is still answering it. Without a grace period, an answer that takes longer, with no other request coming in, is lost. With two minutes, the container stopped, and the client got a 502 between 127 and 171 seconds after it asked. Each server therefore sets `exit_grace_period` to five minutes, so that a stopping container first finishes what it is answering. That was tested on Gemma 4 26B only. It worked for answers that took up to 234 seconds. The end of an answer of 145 kB, 34,000 tokens, was still lost. Gemma 4 12B writes about 26 tokens a second, so a long answer takes it up to four minutes, and 13 tries at one were lost in one run of the experiments, before its server had the setting.

While a container starts, a request gets a 503 at once. Modal does not hold it. The client must ask again every couple of seconds until the server answers, as the caching experiments do.

The prompt cache lives in the GPU's memory, so it is gone when the container stops. A conversation that waits longer than `scaledown_window` between requests reads nothing afterwards.

```sh
modal container list
```

This shows what runs. An empty list means that nothing costs GPU money.

## What it costs

The L40S costs 1.99 US dollars an hour, and about 2.10 with the processor and the memory. The A100 with 80 GB costs 2.69, and about 2.80. Modal charges for the time a container runs: the start and the idle minutes at the end count, and time scaled to zero does not.

```sh
modal billing report --for today -r h --show-resources
```

## DeepSeek, hosted by Modal

DeepSeek V4.1 Flash 1214 is 510 GB, too large for a single GPU. Modal's hosted endpoint, `samsin-deepseek-flash-1214`, has it for 0.25 US dollars per million tokens in, 0.005 cached, and 1.00 out. There is nothing to deploy, start, or keep warm, and it costs nothing when it is not used. Modal says that the credits in a plan do not pay for it.

```sh
modal endpoint create --shared --name samsin-deepseek-flash-1214 --model deepseek-ai/DeepSeek-V4.1-Flash-1214
modal endpoint info samsin-deepseek-flash-1214 --json
```

The second command shows its address, `service_url`. It takes the same proxy token as our servers. To remove it: `modal endpoint stop samsin-deepseek-flash-1214`.

## Logs

```sh
modal server logs samsin-gemma4/Server
modal server logs samsin-gemma4-26b/Server
modal server logs samsin-inkling2-mini/Server
modal server logs samsin-glimmer1/Server
modal server logs samsin-glimmer15/Server
```

vLLM logs no prompts by default, and nothing in the five files turns that on.

## Changing a server

The experiments' results hold for what is pinned. A new model revision, a new image, or another flag to `vllm serve` can change the prompt the model is given, and with it what is cached. After such a change, deploy again and run the experiments again before you trust the earlier numbers.

## How to remove everything

Stop the endpoint and the apps, delete the volumes, and delete the token:

```sh
modal endpoint stop samsin-deepseek-flash-1214
modal app stop samsin-gemma4
modal app stop samsin-gemma4-26b
modal app stop samsin-inkling2-mini
modal app stop samsin-glimmer1
modal app stop samsin-glimmer15
modal volume delete samsin-gemma4
modal volume delete samsin-gemma4-26b
modal volume delete samsin-inkling2-mini
modal volume delete samsin-glimmer1
modal volume delete samsin-glimmer15
modal workspace proxy-tokens list
modal workspace proxy-tokens delete <token ID of samsin-experiments>
```

Then remove the seven lines from `.env`.
