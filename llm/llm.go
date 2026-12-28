// Package llm holds what samsin needs from a language model, whoever provides it, and the rules for turning the parts
// of a conversation into a request.
//
// # From parts to a request
//
// A provider keeps nothing between requests, so each request holds the whole conversation. Two apps that continue the
// same conversation must build the same request from the same records. Otherwise the provider's prompt cache misses,
// and some providers refuse a request whose earlier content has changed. These are the rules of this program. Some are
// also in docs/spec.md, under "Data": 2, 7, that text is not re-encoded or trimmed in 8, that the type is the record's
// and the model must take it in 9, and that the message in 17 is not stored. [NewRequest] follows 1 to 6, and a [Model]
// follows 7 to 18 when it writes the request in its provider's own format. A [Part] has the text of a blob that is text
// by rule 9, so a model sees a [File] only for the others.
//
//  1. The parts go in the order of the chain. None is moved, but the results in rule 5, and what rules 12 and 18 name.
//  2. A part's opaque data goes only to the provider of the model that produced the part. For all others it is left out.
//  3. A thought goes only to the provider it came from if it has opaque data, or if it came from Anthropic, OpenAI, or
//     Google. For all others the whole thought is left out, since its readable text is then at most a summary. Google puts
//     its opaque data on what comes after the thought, and OpenAI on the last of several, so some of theirs have none. Any other thought
//     is reasoning in plain text, and stays, whichever model thought it. A message that has nothing but opaque data is
//     left out like a thought.
//  4. A part whose kind is not known is left out. If it has opaque data, its provider is sent no opaque data at all, so
//     that it gets all the reasoning that came from it, or none. Rules 2 and 3 then go for that provider too. The same
//     goes for opaque data in a form that this app cannot put back in its place.
//  5. After that, consecutive parts with the same [Role] make one message. A message by the person ends where the
//     assistant's begins, and the results of tools are a message of their own. In it they go in the order of their calls,
//     also where they are stored in another. Some models go by the order and not by the ID, and take the result of one
//     call for that of another to the same tool: those of OpenAI, Inkling 2 Mini, and both versions of Muse Glimmer.
//  6. The tool set is the one on offer now, with its tools in the order of the record.
//  7. A tool call's ID is the record key of its part, and its result carries the same ID. The provider's own ID is not
//     stored, and never sent.
//  8. Text, a tool call's arguments, and a tool's schema are sent as they are stored. They are not decoded and encoded
//     again, trimmed, or shortened.
//  9. A blob has the type that its record gives beside it, whatever type is inside the blob, which is up to the PDS. A
//     record that gives none is not valid, and its conversation cannot go on. A blob of type text/plain that is UTF-8
//     is text too long for the record, or a file that is text, and goes as text. So does any blob that holds a tool
//     call's arguments. Every other blob is a file, and goes with its bytes as stored and its type, in lower case and
//     without parameters, in the place of its part. If its record gives it a name, that goes with it as it stands,
//     where the provider has a field for the name of such a file, and otherwise not at all. It is never put into a
//     text. Only Google has a field for that of an image, the one kind of file that any model is sent. If the model
//     cannot take the type, the conversation cannot go on with that model. That does not go for an image within a
//     thought, which is sent to no other provider. A file that a tool returned goes to no model yet.
//  10. A failed result is sent as failed where the provider has a way to say so. Its text says what went wrong either
//     way.
//  11. A model that does not take reasoning as plain text is not sent such thoughts. Anthropic, OpenAI, and Google do not,
//     so they are sent a thought only with their own opaque data. A model that does is sent them as reasoning, not as text.
//  12. Where a message by the assistant cannot hold a file, a file from the assistant goes in a message by the person, in
//     its place, after a text that says whose it is. If it comes after a tool call in its message, it goes before the first
//     call, since nothing may stand between a call and its result. Only Google takes a file in a message by the assistant.
//  13. A text that a provider refuses because it is empty or only space is left out for that provider.
//  14. Where a provider takes a tool call's arguments as JSON, and not as text, arguments that are not a JSON object go as
//     the text of the member "invalid" in one, and empty arguments go as an empty object. The same goes for servers that
//     take text but read it as JSON.
//  15. Google refuses a tool call without opaque data of its own in a turn that is not finished. The first call of a message
//     that has none gets the text that Google documents for a call by another model, in every request.
//  16. A text that the assistant said directly before a tool call goes in one message with the call, where the provider has
//     such messages. Muse Glimmer 1.5 needs that: it takes a text in a message of its own for the end of a turn, and then
//     often stops where it should call a tool. Only where the model would otherwise not be shown the text does it go in a
//     message of its own before the call. Muse Glimmer 1.0 needs that.
//  17. There is no system message, but for a model that needs one from its maker, for example to think at all. That one goes
//     with each request to the model, word for word as the maker publishes it. It is a setting of the request, and is not in
//     the records. No model in the prototype needs that.
//  18. A text or a thought that came after a tool call in the same answer goes before the call, for a provider that refuses
//     anything between the call and its result, or then leaves the result out of the prompt. DeepSeek's model at Modal
//     refuses it, and both sizes of Gemma 4 lose the result.
package llm

import (
	"context"
	"errors"
	"slices"
)

// Info about a model, as its record holds it.
type Info struct {
	// Name is how the provider knows the model, exactly as sent to it.
	Name string
	// DisplayName is optional.
	DisplayName string
	// Provider is how the model is reached.
	Provider string
}

// Model that can continue a conversation.
type Model interface {
	Info() Info

	// Takes reports whether the model can be sent a [File] of the MIME type. Every model takes text. Finding out can take a
	// request, which can fail.
	Takes(ctx context.Context, mimeType string) (bool, error)

	// Answer the request. The pieces are in the order the model produced them, as far as the provider tells it, each with its
	// text and opaque data exactly as the provider sent them. An answer that holds tool calls is followed by another
	// request, with their results.
	//
	// The error is [ErrCutOff] if the provider stopped the answer before its end, for example at a limit on its length.
	// The pieces are then of no use. It is a [RefusedError] if the provider stopped the answer, or did not let it begin,
	// because of what was said. A model that says in its own words that it will not answer gives an ordinary answer.
	Answer(ctx context.Context, req Request) ([]Piece, error)
}

// ErrCutOff means that an answer ended before the model was done.
var ErrCutOff = errors.New("the answer was cut off")

// RefusedError means that a provider would not have its model answer. Sending the same request again seldom helps, but
// another model may answer it.
type RefusedError struct {
	// Reason is what the provider says about it, or empty.
	Reason string
}

func (e *RefusedError) Error() string {
	if e.Reason == "" {
		return "the provider refused to answer, and does not say why"
	}
	return "the provider refused to answer: " + e.Reason
}

// Kind of a part.
type Kind string

const (
	Message    Kind = "message"
	Thought    Kind = "thought"
	ToolCall   Kind = "toolCall"
	ToolResult Kind = "toolResult"
)

// Known reports whether the kind is one of those above.
func (k Kind) Known() bool {
	switch k {
	case Message, Thought, ToolCall, ToolResult:
		return true
	}
	return false
}

// Content is text, or a file if File is set.
type Content struct {
	Text string
	File *File
	// Name of the file that the content came from, or empty if it came from none, or nobody said. It is as its record has
	// it, so it may be anything that another app wrote. A text has one if the file was a text.
	Name string
}

// File with its bytes as stored.
type File struct {
	// MIMEType is what the file is taken for and sent as, whatever its bytes look like.
	MIMEType string
	Data     []byte
}

// Piece of an answer. It becomes one part of the conversation.
type Piece struct {
	// Kind is one of [Message], [Thought], and [ToolCall].
	Kind Kind
	// Tool is the name of the tool in a [ToolCall].
	Tool string
	// Clear content is what the message says, the text of the thought, or the arguments of the tool call as JSON. It is nil
	// if the provider sent none, as for a thought that only the provider can read.
	Clear *Content
	// Opaque data exactly as received, or empty if the provider sent none.
	Opaque string
}

// Part of a conversation, as read from its record.
type Part struct {
	// Key of the record. For a [ToolCall] it is the ID of the call, for every provider.
	Key  string
	Kind Kind
	// ByPerson is true for the person's parts, and false for the assistant's.
	ByPerson bool
	// Model that produced the part.
	Model Info
	// Tool is the name of the tool in a [ToolCall], and in a [ToolResult].
	Tool string
	// Call is the ID of the call that a [ToolResult] belongs to.
	Call string
	// Failed is true for a [ToolResult] that says what went wrong.
	Failed bool
	// Clear content, or nil if there is none.
	Clear *Content
	// Opaque data, or empty if there is none.
	Opaque string
}

// Tool that a model can call.
type Tool struct {
	Name string
	// Description is optional.
	Description string
	// Schema of the arguments, a JSON Schema as JSON text.
	Schema string
}

// Role that a message in a request has.
type Role string

const (
	RolePerson    Role = "person"
	RoleAssistant Role = "assistant"
	RoleTools     Role = "tools"
)

// ConversationMessage is a run of parts that a request holds as one message.
type ConversationMessage struct {
	Role  Role
	Parts []Part
}

// Request to a model. [NewRequest] makes one.
type Request struct {
	Messages []ConversationMessage
	Tools    []Tool
}

// NewRequest to the model for what comes after the parts, which are in the order of the chain. The rules are in the
// package documentation.
func NewRequest(model Info, parts []Part, tools []Tool) Request {
	req := Request{Tools: tools}
	withholdOpaque := slices.ContainsFunc(parts, func(p Part) bool {
		return !p.Kind.Known() && p.Opaque != "" && canReadOpaque(model, p)
	})
	for _, p := range parts {
		if !p.Kind.Known() {
			continue
		}
		if p.Kind == Thought && givesSummaries(p.Model.Provider) && p.Model.Provider != model.Provider {
			continue
		}
		if p.Opaque != "" && (withholdOpaque || !canReadOpaque(model, p)) {
			if p.Kind == Thought || p.Kind == Message && p.Clear == nil {
				continue
			}
			p.Opaque = ""
		}

		role := RoleAssistant
		switch {
		case p.ByPerson:
			role = RolePerson
		case p.Kind == ToolResult:
			role = RoleTools
		}

		if n := len(req.Messages); n == 0 || req.Messages[n-1].Role != role {
			req.Messages = append(req.Messages, ConversationMessage{Role: role})
		}
		last := &req.Messages[len(req.Messages)-1]
		last.Parts = append(last.Parts, p)
	}

	// order of each call, by its ID.
	order := map[string]int{}
	for _, m := range req.Messages {
		for _, p := range m.Parts {
			if p.Kind == ToolCall {
				order[p.Key] = len(order)
			}
		}
		if m.Role == RoleTools {
			slices.SortStableFunc(m.Parts, func(a, b Part) int { return order[a.Call] - order[b.Call] })
		}
	}
	return req
}

// canReadOpaque reports whether the part's opaque data may be sent to the model.
func canReadOpaque(model Info, p Part) bool {
	return model.Provider == p.Model.Provider
}

// givesSummaries reports whether the readable thoughts that the provider gives are at most summaries of the reasoning.
func givesSummaries(provider string) bool {
	return provider == "anthropic" || provider == "openai" || provider == "google"
}

// Untakable returns the MIME type of the first file in the parts that the model cannot take, or an empty string if it
// can take them all. A file within a thought does not count. No model takes a file as the result of a tool.
func Untakable(ctx context.Context, model Model, parts []Part) (string, error) {
	for _, p := range parts {
		if p.Kind == Thought || p.Clear == nil || p.Clear.File == nil {
			continue
		}
		if p.Kind == ToolResult {
			return p.Clear.File.MIMEType, nil
		}
		takes, err := model.Takes(ctx, p.Clear.File.MIMEType)
		if err != nil {
			return "", err
		}
		if !takes {
			return p.Clear.File.MIMEType, nil
		}
	}
	return "", nil
}
