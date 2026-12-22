"""Serves Google's Gemma 4 26B A4B with vLLM on a GPU of our own at Modal. See README.md.

    modal run experiments/modal/gemma4_26b.py::download
    modal deploy experiments/modal/gemma4_26b.py
"""

import socket
import subprocess
import time

import modal

NAME = "samsin-gemma4-26b"
MODEL = "google/gemma-4-26B-A4B-it"
REVISION = "4d7ae4984b7db7de8f8457170b3f1a419ee76d52"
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
    .env({"HF_HOME": "/volume/huggingface", "VLLM_CACHE_ROOT": "/volume/vllm"})
)


@app.function(image=image, volumes={"/volume": volume}, timeout=60 * 60)
def download():
    """Puts the weights in the volume. It needs no GPU, and runs once."""
    from huggingface_hub import snapshot_download

    snapshot_download(MODEL, revision=REVISION)
    # Without this the app can stop before the largest file, of 50 GB, is in the volume, and the server then never starts.
    volume.commit()


# Modal's proxy asks every request for a proxy token, and answers 401 itself without one. There is one container at most,
# and none when idle.
@app.server(
    image=image,
    # The weights are 52 GB, unquantized, and the L40S has 48.
    gpu="A100-80GB",
    volumes={"/volume": volume},
    port=PORT,
    unauthenticated=False,
    min_containers=0,
    max_containers=1,
    scaledown_window=2 * 60,
    # Modal counts the idle time from the last request that came in, also while the server still answers it. This lets the
    # server finish before it stops, and is as long as the caching experiments wait for an answer.
    exit_grace_period=5 * 60,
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
        # A server that dies while it starts ends the container at once, instead of holding the GPU until the timeout.
        while self.process.poll() is None:
            try:
                socket.create_connection(("127.0.0.1", PORT), timeout=1).close()
                return
            except OSError:
                time.sleep(1)
        raise RuntimeError(f"vLLM ended with {self.process.returncode} before it took requests")

    @modal.exit()
    def stop(self):
        self.process.terminate()
