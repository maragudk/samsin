# Gemini 3.1 Flash Lite Image

**Where it was tried.** Google's own Gemini API, the method `generateContent`. Only the prototype ran it, as `google:gemini-3.1-flash-lite-image`: in its test that a model makes an image, on 2026-12-23 and 2026-12-24, and in a trial of the whole prototype on 2026-12-24. No experiment probed it, so little here has a count.

It is the one model here that makes images. For the API in general, see [Gemini 4 Neon](gemini-4-neon.md). The rules for every model are in the [README](README.md).

## What an app has to do

- **Store the image as received.** It comes as an `inlineData` part, base64 with a MIME type. The prototype stores the decoded bytes as a message whose content is a blob, and the test compares them with the response byte for byte. **Measured**, 2026-12-23.
- **Store the opaque data of the image, and expect it to be large.** The `thoughtSignature` comes on the image part. One was 733,264 bytes, for a JPEG of 391,147. It cannot be text in the record, which holds 20,480 bytes, so it goes in a blob. **Measured**, 2026-12-23 ([diary, Step 21][d21]).
- **Send the image back in a message by the assistant**, with its signature. Google's API allows a file there. The model then went on from its own picture and said what was in it. **Measured**, 2026-12-23.
- **For any other provider**, the image goes in a message by the person, after the text "This file is from you, the assistant:", and the signature is left out. Claude Haiku 5.5 and Inkling 2 Mini were sent it that way, with the bytes as stored. **Measured**, 2026-12-23. Both named what was in it, but the person's words had said so already, so the test shows only that the bytes went.
- **Be ready for a setting to be refused.** The diary records that image models refuse settings that other models take, with the error "Thinking level MEDIUM is not supported for this model". The prototype drops the setting that the error names and asks again. That this error came from this model is **Likely**: its wording is Google's, and the diary does not name the model ([diary, Step 21][d21]).

## Images within a thought

Google's image models can return interim images marked as thoughts. **Read** ([provider formats][formats]). The prototype stores such a part as a thought whose content is a blob, and sends it to no other provider. Whether this model returned one in a run is **Unknown**.

## Unknown

Its cache, whether it calls tools, what it does with reasoning left out, and which image formats it returns besides the JPEG that was seen.

[d21]: ../diary/2026-12-20-cli-prototype.md#step-21-real-models-over-plain-http
[formats]: ../research/provider-conversation-formats-2026-12-20.md
