## Specific instructions for this project

Read `docs/spec.md` at the start of work. It holds only what Markus and maragubot have explicitly agreed, so use the `spec` skill before proposing or making any change to it.

Lexicons are part of the spec, in two layers, and Markus takes part in all Lexicon design. The design rules are entries in `docs/spec.md`. The Lexicon files under `lexicons/` are treated the same way as the spec: no field, name, required flag, or limit is added or changed without his explicit agreement, reached the way the `spec` skill describes. A rule is agreed in prose before the files that follow from it. A builder or other sub-agent that needs a Lexicon to change says so in its report, with a proposal, and does not change it.

Research goes in `docs/research/`, one note per topic, named `<topic>-<YYYY-MM-DD>.md`. When a sub-agent does research, its findings are saved there with their sources and confidence markers, not left in the conversation. Markus asked for this on 2026-12-21, as in his s4ql project.

## Memory

Agent memory for this project. Use the `memory` skill before adding, changing, or removing entries.

### Goals and values before design detail

When defining work with Markus, settle goals and values first, and only then move to schemas, record shapes, or other design choices. On 2026-12-20, three questions into defining the first task, he said "You're getting a bit too concrete already. Let's talk about goals and values first", after being offered design options for the Lexicons. The reach beyond task definition is maragubot's inference, not something he said.

### The spec is expected to change as we learn

Treat spec entries as the current agreement, not as frozen. When work or research shows an entry is wrong or in the way, propose a change to Markus through the `spec` skill instead of working around it. On 2026-12-21, after eight design rules had gone in, he said "I'd like to note that we may change the spec as we learn things." The Lexicons are experimental for the same reason.

### Do not publish Lexicons until Markus explicitly accepts

Never publish samsin Lexicons to the network or to any directory: no `goat lex publish`, no `_lexicon` DNS records, no `com.atproto.lexicon.schema` records in a public atproto repo, no submission to Lexicon directories. On 2026-12-21, when agreeing to the `temp` marker in the names, Markus said "let's make sure we don't publish anything to public repos or directories until I explicitly accept." He confirmed this means atproto repos and directories only: committing Lexicon files to the public GitHub repository is fine, and the whole design process is public on purpose. A published Lexicon cannot change its constraints, so this is irreversible. Keep this entry until he says publishing is accepted; a general go-ahead for other work does not count.

### Markus's email address is public

Do not scrub Markus's email address from conversation exports, diary entries, research notes, or anything else committed here, and do not check for it before pushing. On 2026-12-21, after maragubot reported checking a trace for it before pushing to the public repository, he said "My email address is public, make a memory note of that." This is about files in this repository; it is not a statement about sending the address to outside services.

### Other projects' Lexicon designs stay out of ours

Do not copy other projects' Lexicons into this repository, do not show their designs to Markus, and do not model samsin's Lexicons on them. On 2026-12-21, after research had turned up similar efforts (gel.chat, Languid) and their Lexicon files had been fetched, he had the copies removed and said "I don't want their designs to guide ours, and I don't want to see them." Earlier the same day: "I have my own taste and opinions that I want to shape the design with." Facts about the protocol, the PDS, and provider APIs are still fair research. maragubot's reading: when a design question comes up, argue from samsin's values and those facts, not from what another project did.

### Merging into main is at maragubot's discretion for now

Commit, merge into `main`, and push when the work is in a good state, without asking first and without a pull request. On 2026-12-21, asked whether to commit and push the prototype branch, Markus said "Merge into main when you like at this stage." Earlier that day he had the teaser site merged straight into `main`. maragubot's reading: "this stage" is the early one, with design work and a prototype and nobody depending on `main`; when that changes, ask again. It does not cover publishing Lexicons, which has its own entry above.

### samsin is on Bluesky

The project's account is `samsin.org`, at https://bsky.app/profile/samsin.org. Markus set it up and mentioned it on 2026-12-21. maragubot's reading: it is his to post from, so do not post there or change it unless he asks.

### samsin.org is for the open spec, samsin.ai for the app

Write `/site/`, which is www.samsin.org, about the open spec: the atproto design, the Lexicons, and what they make possible. The assistant app gets its own site at samsin.ai, which was not live on 2026-12-22, when Markus said so after the copy on samsin.org had been written as a teaser for the app. maragubot's reading: text that sells the app belongs on samsin.ai, and samsin.org only says that the app is coming.

### The app in `../samsin-ai` is private, and stays out of this repository

Keep details of the web app out of this repository: its code, design, plans, and anything learned from its folder do not go into files, commits, diary entries, research notes, or conversation exports here. On 2026-12-22 Markus said the web app "has started in ../samsin-ai (in worktree) but that one is private and commercial, so keep details out of here." This repository is public. maragubot's reading: do not read that folder from sessions here unless he asks, and when the open design needs something from the app's side, state the need without the app's details.

### Inkling 2 Mini on Modal is part of every real-model test

When a test or experiment runs against real models, include Inkling 2 Mini on our own Modal server (`experiments/modal/`, app `samsin-inkling2-mini` in the `maragu` workspace) beside the paid providers. On 2026-12-23 Markus said: "I think we should always try Inkling 2 on Modal as part of all tests. Maybe set cooldown a little longer. I have 400 USD Modal credits that expire end of month." maragubot's reading: a model we run ourselves is the case the hosted providers cannot show, so it belongs in every run; the apps must still scale to zero; and spend at Modal needs no asking, as the entry on Modal spend says.

### Only frontier open-weight models are worth testing

When proposing open-weight models to test, propose current frontier ones only, and leave out older or small models even when their format is unusual. On 2026-12-24, offered gpt-oss-20b for its channel format, Markus said: "I don't want gpt-oss, way too old. I'm interested in frontier open weight models only." The same day he had Ministral 3 removed as "not representative", and declined more models at Fireworks: "I don't think we would learn much new." maragubot's reading: the aim is to know how the models people will actually use differ for stored conversations, so a quirk of an old or weak model is not a reason to test it.

### Only Markus talks to other humans

Never open, comment on, or react to an issue, pull request, or discussion in a project that is not ours, and never contact anyone outside on the project's behalf. On 2026-12-25, asking for research into a PDS behaviour that might call for an upstream issue, Markus said: "never open such an upstream issue yourself, that's impolite. Only I talk to other humans." When something upstream looks worth raising, keep a note of it in `docs/research/` or `docs/TODO.md`, with a draft he can use, and tell him. Sub-agents and builders are told the same. maragubot's reading: this covers anything a person outside would receive from us, such as issues, comments, emails, forum posts, and social posts; reading public pages is fine.

### Do not ask about Modal spend

Set no spending ceiling for Modal in a builder's brief, and do not stop to ask Markus before GPU time is used there. On 2026-12-25, after several briefs had told builders to stop and ask at a Modal ceiling, he said: "Don't ask for Modal spend, I have spending limits in place." The limits are his, in the Modal workspace. maragubot's reading: this is about asking, not about waste, so apps still scale to zero, nothing is left running, and builders still report what a round cost. It says nothing about the paid model providers, where briefs keep a ceiling.
