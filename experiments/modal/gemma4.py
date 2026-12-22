"""Serves Google's Gemma 4 12B with vLLM on a GPU of our own at Modal. See README.md.

    modal run experiments/modal/gemma4.py::download
    modal deploy experiments/modal/gemma4.py
"""

import subprocess

import modal

NAME = "samsin-gemma4"
MODEL = "google/gemma-4-12B-it"
REVISION = "43c9d014b231474fa7212dbb48a762566c2b255d"
PORT = 8000

app = modal.App(NAME)

# The weights, and what vLLM compiles, so that a container that starts does neither again.
volume = modal.Volume.from_name(NAME, create_if_missing=True)

image = (
    # vllm/vllm-openai:v0.35.0
    modal.Image.from_registry(
        "vllm/vllm-openai@sha256:626d4b152473e627bf5e90e91e4e37a654e9e3701c27926e89acec55a6cc3c56",
        setup_dockerfile_commands=["RUN ln -sf /usr/bin/python3 /usr/local/bin/python"],
    )
    .entrypoint([])
    # What vLLM needs to take audio.
    .run_commands("uv pip install --system av==19.1.0 soundfile==0.14.0 soxr==1.2.0")
    .env({"HF_HOME": "/volume/huggingface", "VLLM_CACHE_ROOT": "/volume/vllm"})
)


@app.function(image=image, volumes={"/volume": volume}, timeout=60 * 60)
def download():
    """Puts the weights in the volume. It needs no GPU, and runs once."""
    from huggingface_hub import snapshot_download

    snapshot_download(MODEL, revision=REVISION)


# Modal's proxy asks every request for a proxy token, and answers 401 itself without one, since unauthenticated is not
# set. With no target_concurrency there is one container at most, and with no min_containers there is none when idle.
@app.server(
    image=image,
    gpu="L40S",
    volumes={"/volume": volume},
    port=PORT,
    min_containers=0,
    scaledown_window=2 * 60,
    startup_timeout=20 * 60,
    # The container needs nothing else at Modal, and only the weights it has.
    restrict_modal_access=True,
    env={"HF_HUB_OFFLINE": "1"},
)
class Server:
    @modal.enter()
    def start(self):
        self.process = subprocess.Popen(
            [
                "vllm", "serve", MODEL,
                "--revision", REVISION,
                "--host", "0.0.0.0",
                "--port", str(PORT),
                "--max-model-len", "65536",
                "--reasoning-parser", "gemma4",
                "--enable-auto-tool-choice",
                "--tool-call-parser", "gemma4",
                # Reports what was read from the prefix cache, which is on by default.
                "--enable-prompt-tokens-details",
            ]
        )  # fmt: skip

    @modal.exit()
    def stop(self):
        self.process.terminate()
