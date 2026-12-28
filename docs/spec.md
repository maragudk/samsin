# Spec

This document holds only what Markus and maragubot have explicitly agreed to write here. Nothing is added or changed without that agreement. Keep it concise.

## Data

- **An assistant is named, long-lived, and belongs to a person.** It has no account of its own. Each assistant has one private Space in the person's account, and everything about that assistant lives there, including every conversation with it.
- **A conversation is made of parts, and each part is its own record.** A part is one piece of one kind: a message, a thought, a tool call, or a tool result. More kinds can be added later. Its content takes one of two forms: text held in the record, or a blob beside it, which can be longer text, an image, audio, video, or any other file. A part is written once and never changed. There is no stored turn: a turn is a run of consecutive parts by the same participant.
- **A record says what a blob is.** Beside the blob it gives the blob's type, and an app goes by that, whatever type the PDS gave the blob.
- **A blob can carry the name of the file it came from.** It is the bare name, without a path.
- **An answer that was cut off is not stored.** The app asks again.
- **An answer that the provider refused to finish is not stored.** The app shows the refusal. A model that declines in its own words has given an answer, and that is stored.
- **Each part names the part before it.** That chain is the order of the conversation. Rewinding, editing, and regenerating all write a new part that names an earlier one, which starts a branch. Nothing is deleted to do so, and earlier branches stay readable.
- **A person can delete a conversation with all its parts.** Deleting removes it for good, and is a separate act from rewinding.
- **Every part is by a participant: the person, or one of their assistants.** A part by an assistant is written into the person's account and names the assistant. The result of a tool call belongs to the turn of the assistant that made the call. Tool calls and their results are always by an assistant.
- **Every part names its model, which is what produced it.** A model is a record of its own, with a name, how it is identified, and a provider, how it is reached. A person's model is named `brain`, from the provider `human`. A model record is written once and never changed, and lives in the same Space as the parts that name it. A tool call and its result name the model that made the call. An assistant's model can differ from one part to the next. The provider `local` is for a model that runs on the person's own machine. A model on a rented server names whoever runs the machine.
- **A part by an assistant names its tool set, which is the tools the model was offered when it produced the part.** A tool set is a record of its own, with each tool's name, its description if it has one, and the shape of its arguments. It is written once and never changed, and lives in the same Space as the parts that name it. A tool call and its result name the set the call was chosen from. A part produced with no tools on offer names none.
- **An assistant is its name, its conversations, and its memory.** Its instructions are part of its memory, which the person can read and edit. An assistant is not tied to a model.
- **A person has a profile that all their assistants can draw on.** It says who the person is and how they like to work. It is private, and lives in a Space of the person's own, apart from any assistant's Space.
- **A person has a persona with each assistant.** It is a record in that assistant's Space, and says who the person is to that assistant, which can differ from one assistant to the next. It is apart from the profile. A part by the person names their persona.
- **A conversation has a record of its own.** Its key identifies the conversation, and the conversation's parts refer to it. A summary that stands in for earlier history is a part by the assistant.
- **A part can carry opaque data, which is meant only for the provider of the model that produced it.** It is kept exactly as received, and sent back only to that provider. Continuing with a different provider leaves it out, and the part's readable content still counts.
- **A tool call's ID is the record key of its part.** An app sends that ID to every provider, from the first time it sends the call back, and never another.
- **A part's text is stored exactly as the provider sent it.** A tool call's arguments are the JSON text received, with its members in that order and its spacing. An app does not decode and re-encode them, and does not trim or shorten any text, a thought's included.
- **A system message that a model needs from its maker is not stored.** It is a setting of the request, not part of the conversation.
- **Changing model or provider continues the same conversation.** It is not a branch. Each provider is sent the parts it can use, in a form it accepts, and the rest are left out. The records stay whole. A conversation can be continued only with a model that can take every kind of content in it, such as images or audio.

## Lexicons

- **While they are experimental, the Lexicons are named under `org.samsin.alpha`.** The Space types are `org.samsin.alpha.space.assistant` and `org.samsin.alpha.space.person`. The records are `org.samsin.alpha.assistant`, `org.samsin.alpha.persona`, `org.samsin.alpha.model`, `org.samsin.alpha.tools`, `org.samsin.alpha.conversation.meta`, `org.samsin.alpha.conversation.part`, and `org.samsin.alpha.profile`. Definitions that several of them share are in `org.samsin.alpha.defs`. When they are stable, `alpha` is dropped, with no stage in between.
