"""Serves Meta's Muse Glimmer 1.5 30B with vLLM on a GPU of our own at Modal. See README.md.

    modal run experiments/modal/glimmer15.py::download
    modal deploy experiments/modal/glimmer15.py
"""

import socket
import subprocess
import time

import modal

NAME = "samsin-glimmer15"
MODEL = "meta-models/Muse-Glimmer-1.5-30B"
REVISION = "4bc2b4050e6e7ea0d989131dbe55d7eb5b1a72aa"
PORT = 8000

app = modal.App(NAME)

# The weights, and what vLLM compiles, so that a container that starts does neither again.
volume = modal.Volume.from_name(NAME, create_if_missing=True)

image = (
    # vllm/vllm-openai:nightly-82b5942db880fba1fd35c972430a595aee493556, of 2026-12-24. Release 0.35.0 ignores the
    # model's setting for where the parts of an image are, use_ij_pos_encoding, without an error. With this model and these
    # flags it also runs out of the GPU's memory while it starts, unless it is told to take no video.
    modal.Image.from_registry(
        "vllm/vllm-openai@sha256:b1c67f3e2b6921e829381cb6ba65cb1e3a781eed5f4cd73d71af134b4a64e52e",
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
    # Without this the app can stop before the weights are in the volume, and the server then never starts.
    volume.commit()


# Modal's proxy asks every request for a proxy token, and answers 401 itself without one. There is one container at most,
# and none when idle.
@app.server(
    image=image,
    # The weights are 60 GB, unquantized.
    gpu="A100-80GB",
    volumes={"/volume": volume},
    port=PORT,
    unauthenticated=False,
    min_containers=0,
    max_containers=1,
    # Long enough to stay warm, with its prompt cache, through a few minutes without a request.
    scaledown_window=10 * 60,
    # Modal counts the idle time from the last request that came in, also while the server still answers it. This gives the
    # server time to finish a long answer before it stops.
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
                # Not muse_glimmer, which vLLM also has: Meta says that it does not apply to 1.5.
                "--reasoning-parser", "muse",
                "--enable-auto-tool-choice",
                "--tool-call-parser", "muse",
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
