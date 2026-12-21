# How indigo and goat count graphemes, and the limits that depend on it

Found on 2026-12-21 by the builder of the Lexicon test suite, while writing a property test of the two-limit name fields (`maxGraphemes` and `maxLength`). Confidence markers: **verified** means checked by running code or reading the source at the version named; **unverified** means from memory or inference.

## Which counter, which Unicode

- **indigo counts graphemes with `github.com/rivo/uniseg` v0.4.7** (verified: `atproto/lexicon/language.go`, `SchemaString.Validate`, calls `uniseg.GraphemeClusterCount`, at indigo `v0.0.0-20261218033857-1d18feb38224`). Its README says it follows Unicode 15.0.0, and it has no Indic conjunct properties (verified: no `InCB` or `GB9c` anywhere in the module).
- **goat uses the same code** (verified by result: `goat lex validate -c lexicons` with goat 0.2.11 rejects a title of 128 "क्ष" with "string length (graphemes) outside specified range: 256", the same count indigo gives).
- **`github.com/clipperhouse/uax29/v2` v2.7.0 follows Unicode 17.0.0 and implements rule GB9c** (verified: `graphemes/trie.go` names `Public/17.0.0/ucd`, and `graphemes/splitfunc.go` tracks `incbState` for GB9c). The test suite counts with it, independently of the validator.
- **GB9c arrived in Unicode 15.1** (unverified, from memory: UAX #29 revision for Unicode 15.1, September 2023). It keeps an Indic conjunct, consonant + virama + consonant, in one grapheme.
- **What the TypeScript reference implementation counts by** is not checked here (unverified). A PDS or another app that validates with a different counter can disagree with indigo near the limit.

## What disagrees

Counts measured with both libraries (verified):

| Text | Bytes | uniseg (indigo, goat) | uax29 (Unicode 17) |
|---|---|---|---|
| क्ष | 9 | 2 | 1 |
| क्षि | 12 | 2 | 1 |
| नमस्ते | 18 | 4 | 3 |
| स्त्री | 18 | 3 | 1 |
| ஸ்ரீ (Tamil) | 12 | 2 | 2 |
| ခ္ခ (Myanmar, with U+1039) | 9 | 2 | 1 |
| emoji ZWJ sequences, flags, keycaps, skin tones | 7 to 35 | 1 | 1 |

They agreed on every emoji sequence, Hangul, Thai, Tamil, Kannada, and combining-mark case tried, and on 100,000 random strings of up to six characters from all of Unicode. The disagreements found are all conjuncts joined by a virama: the Devanagari, Bengali, Gujarati, Oriya, Telugu, and Malayalam viramas (U+094D, U+09CD, U+0ACD, U+0B4D, U+0C4D, U+0D4D), and the Myanmar virama (U+1039), all verified with uax29 v2.7.0. In each, indigo counts more graphemes than current Unicode, so it rejects some Devanagari text that is within the grapheme limit by Unicode 17. For example, 22 copies of "स्त्री" (22 graphemes, 396 bytes) are rejected as an assistant name: indigo counts 66 graphemes against the limit of 64.

## Where the byte limit bites first

With the limits at ten bytes per grapheme (64 and 640, 128 and 1,280), the shortest values within the grapheme limit and rejected by the byte limit (verified against the validator):

| Text, repeated | Bytes per grapheme | Rejected from (name, displayName) | Rejected from (title) |
|---|---|---|---|
| one letter carrying combining marks (degenerate) | any | 1 grapheme, 641 bytes | 1 grapheme, 1,281 bytes |
| 👩🏻‍❤️‍💋‍👨🏼 kiss, two skin tones | 35 | 19 graphemes, 665 bytes | 37 graphemes, 1,295 bytes |
| 👩🏻‍❤️‍👨🏼 couple with heart, two skin tones | 28 | 23, 644 | 46, 1,288 |
| 🏴󠁧󠁢󠁳󠁣󠁴󠁿 Scotland flag | 28 | 23, 644 | 46, 1,288 |
| 👨‍👩‍👧‍👦 family of four | 25 | 26, 650 | 52, 1,300 |
| 🧑🏿‍🚀 astronaut, skin tone | 15 | 43, 645 | 86, 1,290 |

Counted by Unicode 15.0, as indigo and goat count, text in any script without long emoji sequences stays under ten bytes per grapheme in every case tried, so the grapheme limit is reached first (verified for the scripts in the table above). Counted by Unicode 17.0 it does not: one Devanagari cluster such as स्त्री is 18 bytes, so a validator that counts by current Unicode would reject 36 of them (36 graphemes, 648 bytes) as a name on the byte limit (inferred from the counts, not run against such a validator).

## Sources

- indigo `atproto/lexicon/language.go` and `validation.go`, in the Go module cache at the version above.
- `github.com/rivo/uniseg` v0.4.7 `README.md`.
- `github.com/clipperhouse/uax29/v2` v2.7.0 `graphemes/trie.go` and `graphemes/splitfunc.go`.
- The test `TestValidator_Validate` in `/lexicons/lexicons_test.go`, which records the Devanagari disagreement and fails when indigo catches up.
