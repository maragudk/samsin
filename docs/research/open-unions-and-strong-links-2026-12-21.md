# Open unions, strong links, and blobs in indigo and goat

Found on 2026-12-21 by the builder who extended the Lexicon test suite to `org.samsin.alpha.conversation.part` and `org.samsin.alpha.persona`. Versions: indigo `v0.0.0-20261218033857-1d18feb38224`, goat 0.2.11. Confidence markers: **verified** means checked by running code or reading the source at those versions; **unverified** means from memory or inference.

## Where `com.atproto.repo.strongRef` comes from

- **indigo's `lexicon.BaseCatalog` starts empty and knows no `com.atproto` Lexicon** (verified: `atproto/lexicon/catalog.go`; validating a part against a catalog of samsin's files alone fails with "schema not found in catalog: com.atproto.repo.strongRef#main").
- **No Go package in indigo embeds the atproto Lexicons.** The module has a `lexicons/` directory with the JSON files, `com/atproto/repo/strongRef.json` among them, but no Go file there (verified: `find lexicons -name '*.go'` finds nothing). So a Go program that validates offline has to bring the file itself. samsin copies it, unmodified, into `atprotolex/`.
- **The file is identical in indigo and in the atproto repository** (verified: `diff` of indigo's copy against `lexicons/com/atproto/repo/strongRef.json` at atproto commit `3cacbcf`). It last changed upstream in `a7c42cf`, on 2023-09-07.
- **goat resolves it over the network.** It does not embed it (verified: the goat binary holds no string `"com.atproto.repo.strongRef"`). With the network denied by `sandbox-exec`, `goat lex validate -c lexicons` fails on every part with "NSID resolution mechanism failed: lookup _lexicon.repo.atproto.com ...: connect: operation not permitted" (verified). So `goat lex validate` needs the network for any samsin part, and the Go validator does not.

## What an open union does with a `$type` it does not list

samsin's three unions (`kind`, `clearContent`, `opaqueContent`) are open: they do not set `closed`. indigo's `validateUnion` (verified: `atproto/lexicon/validation.go`) does this with the member's `$type`:

1. A `$type` that is missing or not a string is rejected.
2. A `$type` the union lists is checked against that definition.
3. In a closed union, any other `$type` is rejected.
4. In an open union, indigo looks the `$type` up in the whole catalog. If it finds a definition, the member is checked against it, whether or not the union lists it. A record definition found that way is rejected, as "unhandled schema type: lexicon.SchemaRecord".
5. If it finds nothing, the member is accepted without any check. The flag `lexicon.StrictRecursiveValidation` turns this into a rejection; samsin's `Validate` passes no flags.

goat gives the same verdict as indigo on every case below (verified, with the network allowed):

| `kind` in an otherwise valid part | indigo | goat |
|---|---|---|
| `{"$type": "org.samsin.alpha.conversation.part#summary"}` | accepted | accepted |
| `{"$type": "com.example.kind", "anything": 42}` | accepted | accepted |
| `{"$type": "org.samsin.alpha.conversation.part#toolcall"}` (misspelt, no `name`) | accepted | accepted |
| `{"$type": "#toolCall"}` (short form, no `name`) | accepted | accepted |
| `{"$type": "org.samsin.alpha.conversation.part#text", "text": "…"}` | accepted | accepted |
| `{"$type": "org.samsin.alpha.conversation.part#text"}` (no `text`) | rejected | rejected |
| `{"$type": "org.samsin.alpha.assistant"}` | rejected | rejected |
| `{"name": "x"}` (no `$type`) | rejected | rejected |

Unknown forms of `clearContent` and `opaqueContent` behave the same way: `#video` and `com.example.sealed` are accepted.

**The two disagree where goat can fetch a Lexicon that the Go validator does not have.** goat resolves an unknown `$type` over the network, so it rejects `{"$type": "app.bsky.feed.post"}` as a kind ("unhandled schema type: lexicon.SchemaRecord"), while samsin's `Validate`, which has only samsin's Lexicons and the strong link, accepts it unchecked (both verified). Which verdict a validator gives for another app's `$type` depends on which Lexicons it has, and for goat on whether it is online.

What follows (inference from the above, verified only for indigo and goat):

- **A kind added later is accepted by a validator that predates it**, unchecked. So "more kinds can be added later" holds for these validators: an older app accepts a part of a new kind, and has to decide for itself what to do with a kind it does not know.
- **A misspelt `$type` is accepted too**, and so is the short form `#toolCall`, which a record must not use (`$type` in data is always the full NSID with fragment). Neither is checked against the tool call's definition, so a tool call without a name passes when its `$type` is misspelt.
- **For indigo, the union's list of refs does not restrict anything.** Any definition in the catalog is accepted as a member, checked against its own schema. Removing a ref from an open union changes no verdict while the definition stays in the file, which is why the planted-fault test does not plant that kind of fault.
- **What the TypeScript implementation (`@atproto/lexicon`) does with an unknown member of an open union** is not checked here (unverified). From memory it also accepts it.

## Blobs and `accept: ["*/*"]`

- **Any non-empty MIME type passes `*/*`, even one that is not a MIME type**, such as `not a MIME type` (verified: `atproto/lexicon/mimetype.go`, `acceptableMimeType`, and goat agrees).
- **An empty MIME type is rejected, but only because `accept` is there.** `acceptableMimeType` returns false for an empty value, and with no `accept` list at all no check runs (verified: `SchemaBlob.Validate` checks `accept` only when the list is non-empty). So `accept: ["*/*"]` is not the same as leaving `accept` out.

## Addresses

- **The `at-uri` format accepts addresses that name no record**: an account alone (`at://did:plc:…`), a collection (`at://did:plc:…/org.samsin.alpha.model`), or a Space (`at:space/did:plc:…/org.samsin.alpha.space.assistant/<key>`) (verified: `syntax.ParseAnyATURI`, and goat agrees for the account case).
- **It accepts a handle as the authority** of an `at://` address (verified).
- **Both `at://` and `at:space/` addresses pass**, in plain fields and in the `uri` of a strong link (verified).
