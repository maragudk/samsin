## Specific instructions for this project

Read `docs/spec.md` at the start of work. It holds only what Markus and maragubot have explicitly agreed, so use the `spec` skill before proposing or making any change to it.

Lexicons are part of the spec, in two layers, and Markus takes part in all Lexicon design. The design rules are entries in `docs/spec.md`. The Lexicon files under `lexicons/` are treated the same way as the spec: no field, name, required flag, or limit is added or changed without his explicit agreement, reached the way the `spec` skill describes. A rule is agreed in prose before the files that follow from it. A builder or other sub-agent that needs a Lexicon to change says so in its report, with a proposal, and does not change it.

## Memory

Agent memory for this project. Use the `memory` skill before adding, changing, or removing entries.

### Goals and values before design detail

When defining work with Markus, settle goals and values first, and only then move to schemas, record shapes, or other design choices. On 2026-12-20, three questions into defining the first task, he said "You're getting a bit too concrete already. Let's talk about goals and values first", after being offered design options for the Lexicons. The reach beyond task definition is maragubot's inference, not something he said.

### The spec is expected to change as we learn

Treat spec entries as the current agreement, not as frozen. When work or research shows an entry is wrong or in the way, propose a change to Markus through the `spec` skill instead of working around it. On 2026-12-21, after eight design rules had gone in, he said "I'd like to note that we may change the spec as we learn things." The Lexicons are experimental for the same reason.

### Do not publish Lexicons until Markus explicitly accepts

Never publish samsin Lexicons to the network or to any directory: no `goat lex publish`, no `_lexicon` DNS records, no `com.atproto.lexicon.schema` records in a public atproto repo, no submission to Lexicon directories. On 2026-12-21, when agreeing to the `temp` marker in the names, Markus said "let's make sure we don't publish anything to public repos or directories until I explicitly accept." He confirmed this means atproto repos and directories only: committing Lexicon files to the public GitHub repository is fine, and the whole design process is public on purpose. A published Lexicon cannot change its constraints, so this is irreversible. Keep this entry until he says publishing is accepted; a general go-ahead for other work does not count.
