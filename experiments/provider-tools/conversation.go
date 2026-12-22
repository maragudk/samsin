package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
)

// conversation writes one conversation into a store, in the shapes of one candidate, and reads it back.
type conversation struct {
	s *store
	c candidate
	// meta, assistant, and persona are the addresses that every part names.
	meta, assistant, persona string
	brain                    ref
	// models are the model records by the name of the model, and sets the tool set records by provider.
	models, sets map[string]ref
	// calls are the parts of the calls of tools that a provider defined, by the provider's ID of the call.
	calls map[string]ref
}

// newConversation in a new store under dir, with the records that parts name.
func newConversation(dir string, c candidate, sketches string) (*conversation, error) {
	if c.sketches != "" {
		sketches = filepath.Join(sketches, c.sketches)
	} else {
		sketches = ""
	}
	s, err := newStore(dir, c.ns, sketches)
	if err != nil {
		return nil, err
	}
	conv := &conversation{s: s, c: c, models: map[string]ref{}, sets: map[string]ref{}, calls: map[string]ref{},
		meta: s.uri("conversation.meta", "3n56a5tdd222b"), assistant: s.uri("assistant", "self"), persona: s.uri("persona", "self")}
	conv.brain, err = s.put("model", map[string]any{"name": "brain", "provider": "human"})
	return conv, err
}

// offered writes the tool set for what a provider is offered, once for each provider.
func (c *conversation) offered(provider string, functions []function, builtIn []raw, sent raw) error {
	if _, ok := c.sets[provider]; ok {
		return nil
	}
	record, err := c.c.toolSet(c.s, provider, functions, builtIn, sent)
	if err != nil || record == nil {
		return err
	}
	c.sets[provider], err = c.s.put("tools", record)
	return err
}

// add a part to the end of the conversation.
func (c *conversation) add(model string, d draft) (ref, error) {
	record := map[string]any{"conversation": c.meta, "by": c.persona, "model": c.brain.value()}
	if model != "" {
		provider := providerOf(model)
		if _, ok := c.models[model]; !ok {
			var err error
			if c.models[model], err = c.s.put("model", map[string]any{"name": model, "provider": provider}); err != nil {
				return ref{}, err
			}
		}
		record["by"], record["model"] = c.assistant, c.models[model].value()
		if set, ok := c.sets[provider]; ok {
			record["tools"] = set.value()
		}
	}
	if c.s.head != nil {
		record["parent"] = c.s.head.value()
	}
	kind := map[string]any{"$type": c.s.ns + ".conversation.part#" + d.kind}
	for name, value := range d.members {
		kind[name] = value
	}
	record["kind"] = kind
	for name, text := range map[string]string{"clearContent": d.clear, "opaqueContent": d.opaque} {
		if text == "" {
			continue
		}
		content, err := c.s.content(text, "text/plain")
		if err != nil {
			return ref{}, err
		}
		record[name] = content
	}
	written, err := c.s.put("conversation.part", record)
	if err != nil {
		return ref{}, err
	}
	c.s.head = &written
	return written, nil
}

// say adds a message by the person.
func (c *conversation) say(text string) error {
	_, err := c.add("", draft{kind: "message", clear: text})
	return err
}

// pending is a call that the app has to run.
type pending struct {
	call ref
	item item
}

// answer adds the items of a model's answer as parts, and returns the calls that the app has to run.
func (c *conversation) answer(model string, items []item) ([]pending, error) {
	var calls []pending
	for _, it := range items {
		switch {
		case it.Kind == kindMessage:
			// A message with neither text nor anything sealed is not a part.
			if it.Clear == "" && it.Sealed == "" {
				continue
			}
			if _, err := c.add(model, draft{kind: "message", clear: it.Clear, opaque: it.Sealed}); err != nil {
				return nil, err
			}
		case it.Kind == kindThought:
			if it.Clear == "" && it.Sealed == "" {
				continue
			}
			if _, err := c.add(model, draft{kind: "thought", clear: it.Clear, opaque: it.Sealed}); err != nil {
				return nil, err
			}
		case it.Kind == kindCall && (it.Run == runApp || it.Run == runBuiltIn && runOf(it.Type) == runApp):
			// A function call, or a call of a provider's tool that comes in the form of one.
			// What is sealed is Google's signature, which it wants back with the call.
			call, err := c.add(model, draft{kind: "toolCall", members: map[string]any{"name": it.Name}, clear: it.Clear, opaque: it.Sealed})
			if err != nil {
				return nil, err
			}
			calls = append(calls, pending{call: call, item: it})
		default:
			var call, caller *ref
			if it.Kind == kindResult {
				answered, ok := c.calls[it.ID]
				if !ok {
					return nil, fmt.Errorf("a result names the call %q, which is not in the conversation", it.ID)
				}
				call = &answered
			}
			if id := callerOf(it); id != "" {
				made, ok := c.calls[id]
				if !ok {
					return nil, fmt.Errorf("a call names its caller %q, which is not in the conversation", id)
				}
				caller = &made
			}
			drafts, err := c.c.write(it, call, caller)
			if err != nil {
				return nil, err
			}
			var first ref
			for i, d := range drafts {
				if d.answers {
					d.members["call"] = first.value()
				}
				written, err := c.add(model, d)
				if err != nil {
					return nil, err
				}
				if i == 0 {
					first = written
				}
			}
			if it.Kind == kindCall {
				c.calls[it.ID] = first
				if it.Run == runBuiltIn {
					calls = append(calls, pending{call: first, item: it})
				}
			}
		}
	}
	return calls, nil
}

// result adds the result of a call that the app ran.
func (c *conversation) result(model string, call ref, output string) error {
	_, err := c.add(model, draft{kind: "toolResult", members: resultMembers(&call, false), clear: output})
	return err
}

// callerOf is the provider's ID of the call whose code made the call it, or "". Only Anthropic has such calls.
func callerOf(it item) string {
	var block struct {
		Caller struct {
			ToolID string `json:"tool_id"`
		}
	}
	_ = json.Unmarshal(it.Whole, &block)
	return block.Caller.ToolID
}

// pieces reads the conversation back from its records, as a request is built from it.
func (c *conversation) pieces() ([]piece, error) {
	parts, err := c.s.parts()
	if err != nil {
		return nil, err
	}
	pieces := make([]piece, len(parts))
	for i, p := range parts {
		pieces[i] = c.c.read(p)
	}
	// The result of a call is run by whoever ran the call.
	for i, p := range pieces {
		if p.What != pieceResult || p.Call == "" {
			continue
		}
		if at := slices.IndexFunc(pieces, func(other piece) bool { return other.Key == p.Call }); at >= 0 {
			pieces[i].Run = pieces[at].Run
		}
	}
	return pieces, nil
}

// offer reads what a provider is offered from the tool set record written for it. If there is none for that provider,
// it is the functions of the last tool set that any part names, since another provider's own tools mean nothing to
// this one.
func (c *conversation) offer(provider string) (offer, error) {
	var record json.RawMessage
	if set, ok := c.sets[provider]; ok {
		if err := c.s.get(set.URI, &record); err != nil {
			return offer{}, err
		}
		return c.c.offers(c.s, record)
	}
	parts, err := c.s.parts()
	if err != nil {
		return offer{}, err
	}
	var last string
	for _, p := range parts {
		if p.Tools != "" {
			last = p.Tools
		}
	}
	if last == "" {
		return offer{}, nil
	}
	if err := c.s.get(last, &record); err != nil {
		return offer{}, err
	}
	o, err := c.c.offers(c.s, record)
	return offer{Functions: o.Functions}, err
}
