package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"
)

// function is an ordinary tool, as today's tool set holds it.
type function struct {
	Name, Description string
	// Schema is the JSON Schema of the arguments, as JSON text.
	Schema string
}

// draft is a part to write for an item, before the store gives it its place in the conversation.
type draft struct {
	// kind is the name of the part's kind, and members what the kind holds beside its $type.
	kind    string
	members map[string]any
	// clear and opaque are the two contents. Either can be "".
	clear, opaque string
	// answers is whether the part is the result of the draft before it, for an item that is a call and its result in one.
	answers bool
}

// candidate is one way of holding providers' own tools in records. The three differ in what the tool set holds, in the
// kinds of part they write for a call and a result of such a tool, and in what goes into the opaque content.
type candidate struct {
	name string
	// ns is what the names of its Lexicons start with, and sketches the directory with its Lexicon sketches under the
	// candidates directory. A candidate that changes no Lexicon has no sketches.
	ns, sketches string
	// ids is the ID that a call put together gets, as in [settings].
	ids string
	// toolSet is the tool set record for what a provider was offered: the functions, the provider's own tools as it
	// declares them, and the whole list as sent. It is nil if the candidate writes no set for these.
	toolSet func(s *store, provider string, functions []function, builtIn []raw, sent raw) (map[string]any, error)
	// write is the parts for one item that came from a tool the provider defined. call is the part of the call that a
	// result answers, and caller the part of the call whose code made a call.
	write func(it item, call, caller *ref) ([]draft, error)
	// read says how a part of this candidate goes back into a request.
	read func(p part) piece
	// offers is what a tool set record of this candidate holds.
	offers func(s *store, record json.RawMessage) (offer, error)
}

// offer is what a tool set record says a model was offered.
type offer struct {
	Functions []function
	// Provider is the provider that BuiltIn and Sent are for, or "".
	Provider string
	// BuiltIn are the provider's declarations of its own tools, where the candidate holds them one by one.
	BuiltIn []raw
	// Sent is the whole list of tools as sent to the provider, where the candidate holds that.
	Sent raw
}

// The kinds of piece, which are the same for every candidate.
const (
	pieceMessage = "message"
	pieceThought = "thought"
	pieceCall    = "call"
	pieceResult  = "result"
	// pieceItem is something the provider did that is stored whole, with no call and result told apart.
	pieceItem = "item"
)

// piece is a part as a request is built from it, in the same terms for every candidate.
type piece struct {
	part
	// What is one of the kinds of piece.
	What string
	// Run is who runs the tool of a call or a result.
	Run string
	// Whole is the provider's item as it was sent, if the candidate keeps that. Otherwise the item is put together from
	// the part's kind, its clear content, and Sealed.
	Whole string
	// Sealed is what only the provider can read, as a JSON object with the provider's own names for its members.
	Sealed string
}

var candidates = map[string]candidate{
	"plain": plain,
	"kinds": kinds(false),
	// kinds-id is kinds with one change: the provider's own ID of a call is kept in the call's opaque content, and
	// goes back to that provider in place of the record key.
	"kinds-id": kinds(true),
	// item keeps what the provider sent. The tool set holds, beside the readable list of function tools, the whole list of
	// tools as the provider was sent it. Whatever the provider did on its side is one part of a new kind, with the
	// provider's item as opaque content and the app's own account of it as clear content. A call of a provider's tool that
	// the app runs is a tool call part with the item as opaque content.
	"item": candidate{
		name: "item", ns: "org.samsin.sketch.item", sketches: "item",
		toolSet: func(s *store, provider string, functions []function, builtIn []raw, sent raw) (map[string]any, error) {
			tools, err := s.tools(functions, false)
			if err != nil {
				return nil, err
			}
			if len(tools) == 0 && len(builtIn) == 0 {
				return nil, nil
			}
			set := map[string]any{"tools": append([]any{}, tools...)}
			if len(builtIn) > 0 {
				content, err := s.content(string(sent), "application/json")
				if err != nil {
					return nil, err
				}
				set["sent"] = map[string]any{"provider": provider, "tools": content}
			}
			return set, nil
		},
		write: func(it item, _, _ *ref) ([]draft, error) {
			if it.Run == runBuiltIn {
				return []draft{{kind: "toolCall", members: map[string]any{"name": it.Name}, clear: it.Clear, opaque: string(it.Whole)}}, nil
			}
			return []draft{{kind: "providerItem", members: map[string]any{"providerType": it.Type}, clear: account(it), opaque: string(it.Whole)}}, nil
		},
		read: func(p part) piece {
			out := plain.read(p)
			if p.Kind == "providerItem" {
				out.What, out.Run, out.Whole = pieceItem, runProvider, p.Opaque
			}
			return out
		},
		offers: func(s *store, record json.RawMessage) (offer, error) {
			o, err := plain.offers(s, record)
			if err != nil {
				return offer{}, err
			}
			var set struct {
				Sent *struct {
					Provider string
					Tools    json.RawMessage
				}
			}
			if err := json.Unmarshal(record, &set); err != nil {
				return offer{}, err
			}
			if set.Sent != nil {
				sent, err := s.read(set.Sent.Tools)
				if err != nil {
					return offer{}, err
				}
				o.Provider, o.Sent = set.Sent.Provider, raw(sent)
			}
			return o, nil
		},
	},
}

// tools are the function tools as today's tool set holds them.
func (s *store) tools(functions []function, typed bool) ([]any, error) {
	var tools []any
	for _, f := range functions {
		schema, err := s.content(f.Schema, "application/json")
		if err != nil {
			return nil, err
		}
		tool := map[string]any{"name": f.Name, "description": f.Description, "schema": schema}
		if typed {
			tool["$type"] = s.ns + ".tools#tool"
		}
		tools = append(tools, tool)
	}
	return tools, nil
}

func readFunctions(s *store, tools []json.RawMessage) ([]function, []json.RawMessage, error) {
	var functions []function
	var others []json.RawMessage
	for _, tool := range tools {
		var t struct {
			Type              string `json:"$type"`
			Name, Description string
			Schema            json.RawMessage
		}
		if err := json.Unmarshal(tool, &t); err != nil {
			return nil, nil, err
		}
		if t.Type != "" && !strings.HasSuffix(t.Type, "#tool") {
			others = append(others, tool)
			continue
		}
		schema, err := s.read(t.Schema)
		if err != nil {
			return nil, nil, err
		}
		functions = append(functions, function{Name: t.Name, Description: t.Description, Schema: schema})
	}
	return functions, others, nil
}

// plain changes no Lexicon. The tool set holds the function tools only, and the app offers the provider's tools from its
// own settings. A call of a provider's tool is a tool call part, and its result a tool result part, with what anyone
// can read as clear content and the provider's item, whole, as opaque content.
var plain = candidate{
	name: "plain", ns: "org.samsin.alpha",
	toolSet: func(s *store, _ string, functions []function, _ []raw, _ raw) (map[string]any, error) {
		if len(functions) == 0 {
			return nil, nil
		}
		tools, err := s.tools(functions, false)
		return map[string]any{"tools": tools}, err
	},
	write: func(it item, call, _ *ref) ([]draft, error) {
		if it.Kind == kindResult {
			return []draft{{kind: "toolResult", members: resultMembers(call, it.Failed), clear: it.Clear, opaque: string(it.Whole)}}, nil
		}
		drafts := []draft{{kind: "toolCall", members: map[string]any{"name": it.Name}, clear: it.Clear, opaque: string(it.Whole)}}
		if it.Output != "" {
			drafts = append(drafts, draft{kind: "toolResult", members: map[string]any{}, clear: it.Output, answers: true})
		}
		return drafts, nil
	},
	read: func(p part) piece {
		out := piece{part: p}
		switch p.Kind {
		case "message":
			out.What, out.Sealed = pieceMessage, p.Opaque
		case "thought":
			out.What, out.Sealed = pieceThought, p.Opaque
		case "toolCall":
			out.What, out.Run = pieceCall, runApp
			// The opaque content of a function call is what is sealed. That of a provider's tool is the whole item.
			if out.ProviderType = typeOf(p.Opaque); out.ProviderType == "" {
				out.Sealed = p.Opaque
			} else {
				out.Whole, out.Run = p.Opaque, runOf(out.ProviderType)
			}
		case "toolResult":
			out.What, out.Run, out.Whole = pieceResult, runApp, p.Opaque
			if p.Opaque != "" {
				out.ProviderType, out.Run = typeOf(p.Opaque), runProvider
			}
		}
		return out
	},
	offers: func(s *store, record json.RawMessage) (offer, error) {
		var set struct{ Tools []json.RawMessage }
		if err := json.Unmarshal(record, &set); err != nil {
			return offer{}, err
		}
		functions, _, err := readFunctions(s, set.Tools)
		return offer{Functions: functions}, err
	},
}

// kinds adds a second kind of tool to the tool set, which holds the provider's declaration, and two kinds of part, for
// a call and a result of a tool that the provider ran. Clear content is what anyone can read, opaque content only what
// nobody else can, and the ID of a call is the record key of its part. The provider's item is put together again from
// these when it is sent back.
func kinds(providerIDs bool) candidate {
	c := candidate{
		name: "kinds", ns: "org.samsin.sketch.kinds", sketches: "kinds",
		toolSet: func(s *store, provider string, functions []function, builtIn []raw, _ raw) (map[string]any, error) {
			tools, err := s.tools(functions, true)
			if err != nil {
				return nil, err
			}
			for _, declaration := range builtIn {
				content, err := s.content(string(declaration), "application/json")
				if err != nil {
					return nil, err
				}
				tools = append(tools, map[string]any{"$type": s.ns + ".tools#providerTool", "provider": provider, "declaration": content})
			}
			if len(tools) == 0 {
				return nil, nil
			}
			return map[string]any{"tools": tools}, nil
		},
		write: func(it item, call, caller *ref) ([]draft, error) {
			switch {
			case it.Kind == kindResult:
				members := resultMembers(call, it.Failed)
				members["providerType"] = it.Type
				return []draft{{kind: "providerResult", members: members, clear: it.Clear, opaque: it.Sealed}}, nil
			case it.Run == runBuiltIn:
				// The app runs it, so it is an ordinary tool call, and the tool set says that the name is the provider's.
				return []draft{{kind: "toolCall", members: map[string]any{"name": it.Name}, clear: it.Clear}}, nil
			}
			members := map[string]any{"name": it.Name, "providerType": it.Type}
			if caller != nil {
				members["caller"] = caller.value()
			}
			drafts := []draft{{kind: "providerCall", members: members, clear: it.Clear, opaque: it.Sealed}}
			if it.Output != "" {
				drafts = append(drafts, draft{kind: "providerResult", members: map[string]any{}, clear: it.Output, answers: true})
			}
			return drafts, nil
		},
		read: func(p part) piece {
			out := piece{part: p, Sealed: p.Opaque}
			switch p.Kind {
			case "message":
				out.What = pieceMessage
			case "thought":
				out.What = pieceThought
			case "toolCall":
				out.What, out.Run = pieceCall, runApp
			case "toolResult":
				out.What, out.Run = pieceResult, runApp
			case "providerCall":
				out.What, out.Run = pieceCall, runProvider
			case "providerResult":
				out.What, out.Run = pieceResult, runProvider
			}
			return out
		},
		offers: func(s *store, record json.RawMessage) (offer, error) {
			var set struct{ Tools []json.RawMessage }
			if err := json.Unmarshal(record, &set); err != nil {
				return offer{}, err
			}
			functions, others, err := readFunctions(s, set.Tools)
			if err != nil {
				return offer{}, err
			}
			o := offer{Functions: functions}
			for _, other := range others {
				var t struct {
					Provider    string
					Declaration json.RawMessage
				}
				if err := json.Unmarshal(other, &t); err != nil {
					return offer{}, err
				}
				declaration, err := s.read(t.Declaration)
				if err != nil {
					return offer{}, err
				}
				o.Provider, o.BuiltIn = t.Provider, append(o.BuiltIn, raw(declaration))
			}
			return o, nil
		}}
	if providerIDs {
		write := c.write
		c.name, c.ids = "kinds-id", "provider"
		c.write = func(it item, call, caller *ref) ([]draft, error) {
			if it.Kind == kindCall && it.Run == runProvider && it.ID != "" {
				it.Sealed = string(with(cmp.Or(it.Sealed, "{}"), "id", str(it.ID)))
			}
			return write(it, call, caller)
		}
	}
	return c
}

func resultMembers(call *ref, failed bool) map[string]any {
	members := map[string]any{}
	if call != nil {
		members["call"] = call.value()
	}
	if failed {
		members["failed"] = true
	}
	return members
}

// account is the app's own account, in text, of something a provider did on its side.
func account(it item) string {
	var b strings.Builder
	if it.Kind == kindResult {
		fmt.Fprintf(&b, "[result of %s]", cmp.Or(it.Name, it.Type))
	} else {
		fmt.Fprintf(&b, "[%s]", it.Name)
	}
	if it.Clear != "" {
		b.WriteString(" " + it.Clear)
	}
	if it.Output != "" {
		b.WriteString("\n[output] " + it.Output)
	}
	return b.String()
}

// typeOf is the provider's type of an item that is stored whole. Google's parts have no type, and are known by the
// member that holds them.
func typeOf(whole string) string {
	var members map[string]json.RawMessage
	if json.Unmarshal([]byte(whole), &members) != nil {
		return ""
	}
	var name string
	if json.Unmarshal(members["type"], &name) == nil && name != "" {
		return name
	}
	for _, name := range []string{"toolCall", "toolResponse", "executableCode", "codeExecutionResult", "functionCall"} {
		if _, ok := members[name]; ok {
			return name
		}
	}
	return ""
}

// runOf is who runs the tool that a provider's type of item belongs to.
func runOf(providerType string) string {
	switch providerType {
	case "shell_call", "apply_patch_call":
		return runBuiltIn
	case "tool_use", "function_call", "functionCall", "":
		return runApp
	}
	return runProvider
}
