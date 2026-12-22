# Test media

Small files with made-up content, for tests that need a real image or a real sound. Nobody in them exists.

| File | What it is | Made by | When |
|---|---|---|---|
| `harbour.png` | A drawing of a harbour: three red rowing boats, a yellow lighthouse on a grey rock, and a white gull. 512 by 384 pixels, 64 colours. | Google's Nano Banana 3, `gemini-nano-banana-3`, with the `nanobanana` command | 2026-12-22 |
| `boats.wav` | A voice that says "Three boats came in this morning. The red one carries forty barrels of tar." 3.95 seconds, 16-bit samples, 16,000 a second, one channel. | Google's `gemini-3.8-flash-tts`, voice `Kore` | 2026-12-22 |

The prompt for `harbour.png`, with `-aspect 4:3 -size 1K`:

> A simple flat illustration for children of a small harbour seen from above: exactly three red rowing boats side by side on calm turquoise water, one yellow lighthouse on a grey rock to the right, and one white gull in the sky. No people, no text, no letters, no logos.

The prompt for `boats.wav` was the sentence itself, and nothing else.

Both were made smaller afterwards with `ffmpeg`: the drawing from 1152 by 864 pixels and to 64 colours, and the sound from 24,000 samples a second, with the silence around it cut off.
