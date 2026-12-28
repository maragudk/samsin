# An independent reader of the example conversation (check 5)

On 2026-12-23 a fresh agent was given only the Lexicon files and the made-up account of the example conversation on the local test network, and wrote its own reader. It reproduced the conversation: 41 records, 34 parts in one chain (20 messages, 4 thoughts, 5 tool calls, 5 tool results, one of them failed), 3 blobs with matching hashes. The lead compared those counts with what the prototype itself reads from the same Space, and they agree. The agent was not perfectly blind: its context came with this repository's `AGENTS.md` and recent commit titles, which it says it did not use. Below are its findings, as it wrote them, on where the Lexicons did not tell it enough.

---

# Findings: reading the Space from its Lexicons alone

Part numbers are those in `transcript.txt`. `fetch.py` reads the Space, `reader.py` writes the transcript and checks the data.

## Result

I could reproduce one conversation: 34 parts in one unbroken chain, with no branches.

| Record type | Count |
|---|---|
| `assistant` | 1 |
| `persona` | 1 |
| `model` | 3 |
| `tools` | 1 |
| `conversation.meta` | 1 |
| `conversation.part` | 34 |

Three blobs: two PNG images and one text file.

Parts by kind: 20 messages (9 by Robin, 11 by Pip), 4 thoughts, 5 tool calls, and 5 tool results, one of them failed.

## Where the Lexicons did not say enough, and I guessed or inferred

1. **Who a tool result is "by".** `part.by` is "the participant this part is by". On every `toolResult` it is the assistant, though a tool produced the output. The `model` field explains the same oddity for itself ("a tool call and its result name the model that made the call"); `by` has no such sentence. I ignored `by` on results and printed "Tool X returns".
2. **Where one model response ends.** Nothing groups parts into responses. Parts 12 to 15 (thought, message, two calls) look like one response, but so could any run of assistant parts. Equal or near-equal `createdAt` values and shared commits (`rev` in `listRepoOps`) hint at it, but the Lexicons promise neither. I printed parts singly and claim no grouping. A program that must rebuild provider requests would have to guess.
3. **Parallel tool calls.** Parts 14 and 15 are two calls in a row, followed by results 16 and 17. The chain is linear, so call 15 has call 14 as its `parent`. That they were made at once is my inference from there being no result between them (and from the text of part 13). The Lexicons do not describe the case. `toolResult.call` made the pairing certain.
4. **Text and an image together.** Parts 28 ("A clock, from memory.") and 29 (an image) are two consecutive messages. They are probably one answer, but no field says so.
5. **A blob: long text or a file?** (Since 2026-12-25 the record gives the blob's type beside it, whatever the PDS made of the bytes. What is asked here, a long message or a text file, is still open. Since 2026-12-28 a blob can also carry the name of the file it came from, and the prototype gives one to every file whose name a record can hold, and to no long text. No rule says that a blob without a name is no file.) `defs#blob` is used both for text too long for a record and for a file handed over, and "its MIME type says what it is". For part 25 (`text/plain`, a tool result) I assumed the blob is the output itself. In a message, a `text/plain` blob could be a long message or an attached text file, and I could not tell which. No such message occurs here. There is also no field for a file name or a text alternative.
6. **Which end of the chain is current.** With branches, the Lexicons do not say which branch is the live one or how to order siblings. It did not arise. My reader would take siblings in record-key order.
7. **Thought with only opaque content.** Part 12 has `opaqueContent` and no `clearContent`. The Lexicon allows this explicitly. I printed "(no readable content)". Nothing says whether the person ever saw that a thought was there.
8. **Encoding of `opaqueContent`.** The Lexicon does not give one, which fits "exactly as received". The values look like base64. See the surprises below.
9. **Interrupted or retried answers.** Part 31 says "My first answer was cut off. This is the second, and the only one that was stored." The Lexicons say that unseen retries of a *tool* are not written, but say nothing on discarded *model* answers, and there is no marker on the part. The only evidence is the assistant's own sentence.
10. **System prompt and settings.** No field holds a system prompt or sampling settings, and nothing says they are left out. I assumed that a reader is not meant to expect them.
11. **`tools` when unchanged.** I took "the tools the model was offered" to be restated on every assistant part, and printed the set once. All assistant parts name the same set.

## Where the data surprised me

1. **`provider: "standin"`** on model `pendulum-2b` (parts 33 and 34) is not among the `knownValues`. That is allowed, since `knownValues` is open, but the provider's meaning is not documented. The other model, `clockwork-7b`, is from `local`.
2. **The model changes between parts 31 and 33** with nothing in the conversation marking it. The change is visible only because each part names its model, which is enough.
3. **The opaque data is readable.** Although it is described as data only the provider can read, base64-decoding gives, for example, `sealed: two sums at once` (part 12). I decoded it out of curiosity as a check, and left it out of the transcript: the Lexicon says it is not for me.
4. **The assistant calls itself a script** standing in for a model. The records are well formed, but the "models" are evidently test doubles.
5. **No title** on the conversation. The field is optional.
6. **The clock result** (part 9) gives 09:45:28 +01:00, which agrees with that part's `createdAt` in UTC.
7. All parts were written within half a second or so, faster than a person types. This is a scripted conversation.

I found no violation of the Lexicons in the things I checked: reference targets, their CIDs and collections; content present on every part; text length; one result for each call; called tools being in the offered set; no `tools` on a person's parts. I did not run a full Lexicon validator, and I compared CIDs with those the server reports, not by re-encoding the records. For blobs I did recompute the hashes, and they match.

There was nothing I could not interpret, except the meaning of the opaque data to its provider.

## What the Lexicons could not tell me about reaching the data

1. The method names came from the task, prior knowledge of atproto, and probing the server: `listSpaces`, then `listRecords`, `listBlobs`, and `getBlob`, all under `com.atproto.space`. The server's error messages named the missing parameters.
2. `listRecords` needs both `space` and `repo`, and `repo` is the DID of the member who wrote the records. The Space Lexicon says "the person it belongs to", so I assumed that the account's own repo holds everything. The assistant's parts are in the person's repo too. `listRepos`, which should list the writers, answered `UpstreamFailure` ("Upstream service unreachable"), so **I could not confirm that no one else has written to the Space**. No reference points at another repo.
3. An ordinary password session was enough. No delegation token or Space credential was needed for the account's own repo.
4. Addresses have the form `at:space/{spaceDid}/{spaceType}/{skey}/{authorDid}/{collection}/{rkey}`, not `at://`. The Lexicons say only `at-uri`. The published AT URI specification does not cover this form yet; the permissioned data proposal (0016) does, and says it is valid as `at-uri`. A reader written against the older specification would reject every reference here.
5. Records come grouped by collection, newest first within each, and in pages. I did not rely on that order.
6. `listRepoOps` shows 41 writes for 41 records, each with no previous version, which agrees with "written once and never changed".

## Confidence

**High** that the transcript is the stored conversation, complete and in order. The chain of parents starts at one part, reaches all 34, and never forks; every `strongRef` CID matches; record-key order agrees with the chain; every tool call has exactly one result; every blob is used. The order did not depend on time.

**Lower** that it is everything that happened. A stored conversation cannot show what was not stored: the cut-off first answer mentioned in part 31, any system prompt, and any tool retries. I also could not rule out records by another member (see above). How the parts were grouped into responses is inferred at best.

## Limits

- I read no file outside the two folders. One long command output was saved by my tool harness to a file outside them; I did not open it, and printed the data again in shorter form.
- Apart from the local servers I contacted only atproto.com and raw.githubusercontent.com, for the AT URI specification, the `listRecords` Lexicon, and proposal 0016.
- Against the PDS I made only reads, apart from logging in, which creates a session. My session's project instructions and git log were in my context from the start and mention samsin in general terms (that it is a CLI prototype with a second stand-in provider, for example). I did not use them to interpret the data, but this reader was not perfectly blind.
