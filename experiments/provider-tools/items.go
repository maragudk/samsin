package main

import (
	"encoding/json"
	"strings"
)

// The kinds of item in an answer.
const (
	kindMessage = "message"
	kindThought = "thought"
	kindCall    = "call"
	kindResult  = "result"
)

// Who defined a tool, and who runs it.
const (
	// runApp is an ordinary function tool: the app defined it and runs it.
	runApp = "app"
	// runBuiltIn is a tool that the provider defined and the app runs, such as a shell.
	runBuiltIn = "built-in"
	// runProvider is a tool that the provider defined and runs itself, such as web search.
	runProvider = "provider"
)

// The tools the experiments use, by what they do.
const (
	toolFunction = "function"
	toolSearch   = "search"
	toolCode     = "code"
	toolShell    = "shell"
)

// usage is what a request used, in the same terms for all providers.
type usage struct {
	// Input is the whole prompt: read from the cache, written to it, and neither.
	Input int `json:"input"`
	Read  int `json:"read"`
	Write int `json:"write"`
	// Output includes Reasoning, where the provider says how much that was.
	Output    int `json:"output"`
	Reasoning int `json:"reasoning"`
}

// item is one piece of an answer, in the same terms for all providers.
type item struct {
	Kind string
	// Run and Tool are set for a call and a result: who runs the tool, and which tool it is.
	Run, Tool string
	// Type is the provider's own type for the item, such as web_search_call or server_tool_use.
	Type string
	// Name is the tool's name as the provider gives it, or as its type fixes it.
	Name string
	// ID is the provider's ID of a call. On a result it is the ID of the call that the result answers.
	ID string
	// Clear is what anyone can read: the text, the thought, the arguments as JSON, or the output.
	Clear string
	// Output is the readable result inside an item that is both a call and its result, as OpenAI's are.
	Output string
	// Sealed is what only the provider can read, as a JSON object with the provider's own names for its members.
	// It is "" when the item has nothing of the kind.
	Sealed string
	// Whole is the item exactly as the provider sent it.
	Whole json.RawMessage
	// Failed is whether a result is a failure.
	Failed bool
}

// reply is what is taken from a response.
type reply struct {
	Status int
	Body   []byte
	Error  string
	Stop   string
	// StopDetails is what the provider said about why it stopped, if anything.
	StopDetails string
	// Refused is whether the model, or the provider for it, declined to answer.
	Refused         bool
	Items           []item
	Usage           usage
	Transformations []string
	// Beside is what the response holds beside its items: Anthropic's container, and Google's grounding metadata. It
	// is a JSON object, or "". No candidate has a place for it, so it reaches no record.
	Beside string
}

// shape is the kinds of the items of an answer in order: T for a thought, M for a message, C for a call to a function
// tool, B for a call to a built-in tool that the app runs, P for a call that the provider ran, and R for its result.
func shape(items []item) string {
	var b strings.Builder
	for _, it := range items {
		switch {
		case it.Kind == kindThought:
			b.WriteString("T")
		case it.Kind == kindMessage:
			b.WriteString("M")
		case it.Kind == kindCall && it.Run == runProvider:
			b.WriteString("P")
		case it.Kind == kindCall && it.Run == runBuiltIn:
			b.WriteString("B")
		case it.Kind == kindCall:
			b.WriteString("C")
		case it.Kind == kindResult:
			b.WriteString("R")
		}
	}
	return b.String()
}
