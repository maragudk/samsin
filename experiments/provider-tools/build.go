package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The ways to send a provider a call that another provider's own tool made, and its result.
const (
	// foreignFunction sends them as a call and a result of a function tool, with the record key as the ID.
	foreignFunction = "function"
	// foreignText sends them as text that the assistant said.
	foreignText = "text"
	// foreignLeftOut does not send them.
	foreignLeftOut = "left-out"
)

// settings say how a request is built from the pieces of a conversation. They are the app's, and no record holds them.
type settings struct {
	Model     string
	MaxOutput int
	System    string
	// BuiltIn are the provider's own tools as the app declares them. They are used where the tool set does not hold
	// them: with the candidate that leaves them out, and when the conversation comes from another provider.
	BuiltIn []raw
	// Include is what OpenAI is asked to add to its response, and ToolConfig Google's toolConfig.
	Include    []string
	ToolConfig raw

	// Undeclared leaves the provider's own tools out of the tools that are declared.
	Undeclared bool
	// LeaveOut leaves out the calls and results of tools that the provider ran.
	LeaveOut bool
	// Assemble puts such calls and results together from what the parts hold, even where the provider's item is stored
	// whole.
	Assemble bool
	// IDs is the ID that a call put together gets: "" for the record key after the provider's prefix, "bare" for the
	// record key alone, "none", or "provider" for the provider's own ID, where the call's opaque content holds it.
	IDs string
	// Foreign is how the calls and results of another provider's own tools are sent. "" is foreignFunction.
	Foreign string
	// Own sends this provider's calls and results the way another provider's are sent, as Foreign says.
	Own bool
}

// id is the ID of a call that is put together: the record key of its part, or what s says instead.
func (s settings) id(prefix string, call piece) raw {
	switch s.IDs {
	case "bare":
		return str(call.Key)
	case "none":
		return ""
	case "provider":
		if id := valueOf(call.Sealed, "id"); id != "" {
			return id
		}
	}
	return str(prefix + call.Key)
}

// build is the request body for the next answer by the model in s, from the pieces of a conversation and what the
// model is offered.
func build(pieces []piece, o offer, s settings) (raw, error) {
	appRun(pieces, providerOf(s.Model), o, s)
	switch provider := providerOf(s.Model); provider {
	case openai:
		return buildOpenAI(pieces, o, s)
	case anthropic:
		return buildAnthropic(pieces, o, s)
	case google:
		return buildGoogle(pieces, o, s)
	case hetzner:
		return buildChat(pieces, o, s)
	default:
		return "", fmt.Errorf("no builder for %q", provider)
	}
}

// declared is the tools to declare to a provider: the whole list as it was sent before, if the tool set holds that, or
// else the functions in the provider's form and then the provider's own tools.
func declared(provider string, o offer, s settings) raw {
	if o.Sent != "" && o.Provider == provider && !s.Undeclared {
		return o.Sent
	}
	var tools []raw
	for _, f := range o.Functions {
		switch provider {
		case openai:
			tools = append(tools, obj("type", str("function"), "name", str(f.Name), "description", str(f.Description), "parameters", raw(f.Schema)))
		case anthropic:
			tools = append(tools, obj("name", str(f.Name), "description", str(f.Description), "input_schema", raw(f.Schema)))
		case google:
			tools = append(tools, obj("name", str(f.Name), "description", str(f.Description), "parametersJsonSchema", raw(f.Schema)))
		case hetzner:
			tools = append(tools, obj("type", str("function"), "function", obj("name", str(f.Name), "description", str(f.Description), "parameters", raw(f.Schema))))
		}
	}
	if provider == google && len(tools) > 0 {
		// Google takes all functions as one entry.
		tools = []raw{obj("functionDeclarations", arr(tools...))}
	}
	if !s.Undeclared {
		tools = append(tools, builtIn(provider, o, s)...)
	}
	if len(tools) == 0 {
		return ""
	}
	return arr(tools...)
}

// builtIn is the provider's own tools as they are declared: from the tool set if it holds them, or else from the app's
// settings.
func builtIn(provider string, o offer, s settings) []raw {
	if o.Provider == provider && len(o.BuiltIn) > 0 {
		return o.BuiltIn
	}
	return s.BuiltIn
}

// appRun marks the calls of a provider's own tools that the app runs and that are stored as ordinary tool calls, by
// the names that the declarations give those tools.
func appRun(pieces []piece, provider string, o offer, s settings) {
	var names []string
	for _, declaration := range builtIn(provider, o, s) {
		if name := cmp.Or(stringOf(string(declaration), "name"), stringOf(string(declaration), "type")); name != "" {
			names = append(names, name)
		}
	}
	for i, p := range pieces {
		if p.What == pieceCall && p.Run == runApp && p.Provider == provider && slices.Contains(names, p.Name) {
			pieces[i].Run = runBuiltIn
		}
	}
}

// resultOf is the result of the call with the given key, or nil.
func resultOf(pieces []piece, key string) *piece {
	for i, p := range pieces {
		if p.What == pieceResult && p.Call == key {
			return &pieces[i]
		}
	}
	return nil
}

func callOf(pieces []piece, key string) piece {
	for _, p := range pieces {
		if p.Key == key {
			return p
		}
	}
	return piece{}
}

var notInName = regexp.MustCompile(`[^a-zA-Z0-9_]`)

// asFunction is a call of a provider's own tool in the terms of a function tool: a name that every provider takes, and
// arguments that are a JSON object.
func asFunction(p piece) (name string, arguments raw) {
	name = strings.ToLower(notInName.ReplaceAllString(p.Name, "_"))
	if isObject(p.Clear) {
		return name, raw(p.Clear)
	}
	return name, obj("input", str(p.Clear))
}

// asText is a call of a provider's own tool, and its result, as text.
func asText(p piece, result *piece) string {
	if p.What == pieceItem {
		return p.Clear
	}
	text := "[" + p.Name + "] " + p.Clear
	if result != nil {
		text += "\n[result] " + result.Clear
	}
	return text
}

// outputOf is the text of a result to send as the output of a function tool.
func outputOf(result *piece) string {
	if result == nil || result.Clear == "" {
		return "(no result was stored)"
	}
	return result.Clear
}

// foreign is whether a piece that came from a provider's own tool is sent the way another provider's are.
func (s settings) foreign(p piece, provider string) bool {
	return p.Provider != provider || s.Own
}

// turns gathers blocks into messages: consecutive blocks of one role make one message.
type turns struct {
	messages []raw
	role     string
	blocks   []raw
	// message makes a message of a role and its blocks.
	message func(role string, blocks []raw) raw
}

func (t *turns) add(role string, block raw) {
	if role != t.role {
		t.flush()
		t.role = role
	}
	t.blocks = append(t.blocks, block)
}

func (t *turns) flush() {
	if len(t.blocks) > 0 {
		t.messages = append(t.messages, t.message(t.role, t.blocks))
	}
	t.blocks = nil
}
