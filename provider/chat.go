package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"

	"maragu.dev/samsin/llm"
)

// openHetzner for the Chat Completions API of Hetzner.
func openHetzner(ctx context.Context, m *Model) error {
	const base = "https://inference.hetzner.com/v1/"
	openChat(m, base, chatFormat{reasoning: "reasoning"})
	m.images = append(m.images, "image/bmp", "image/tiff")

	var res struct{ Data []struct{ ID string } }
	if err := m.lookUp(ctx, base+"models", &res); err != nil {
		return err
	}
	var names []string
	for _, model := range res.Data {
		if model.ID == m.info.Name {
			return nil
		}
		names = append(names, model.ID)
	}
	return fmt.Errorf("hetzner has no model %v. It has %v", m.info.Name, names)
}

// openModal for the Chat Completions API of a server of our own, at the address.
func openModal(m *Model, address string) error {
	openChat(m, address+"/v1/", chatFormat{
		reasoning: "reasoning",
		// Its chat template leaves out the text of a message that has calls.
		textApart: m.info.Name == "meta-models/Muse-Glimmer-30B",
	})
	m.starts = true
	return nil
}

// openDeepSeek for DeepSeek's Chat Completions API.
func openDeepSeek(ctx context.Context, m *Model) error {
	const base = "https://api.deepseek.com/"
	openChat(m, base, chatFormat{reasoning: "reasoning_content"})

	var res struct {
		Data []struct {
			ID, Name        string
			InputModalities []string `json:"input_modalities"`
		}
	}
	if err := m.lookUp(ctx, base+"models", &res); err != nil {
		return err
	}
	var names []string
	for _, model := range res.Data {
		if model.ID == m.info.Name {
			m.info.DisplayName = model.Name
			m.takesImages = new(slices.Contains(model.InputModalities, "image"))
			return nil
		}
		names = append(names, model.ID)
	}
	return fmt.Errorf("deepseek has no model %v. It has %v", m.info.Name, names)
}

// openMistral for Mistral's Chat Completions API.
func openMistral(ctx context.Context, m *Model) error {
	const base = "https://api.mistral.ai/v1/"
	openChat(m, base, chatFormat{cacheKey: true})

	var res struct{ Capabilities struct{ Vision bool } }
	if err := m.lookUp(ctx, base+"models/"+url.PathEscape(m.info.Name), &res); err != nil {
		return err
	}
	m.takesImages = new(res.Capabilities.Vision)
	return nil
}

// chatFormat is what differs between servers that take Chat Completions.
type chatFormat struct {
	// reasoning is the member of a message that holds a thought. If it is empty, thoughts are in the content.
	reasoning string
	// cacheKey tells the server which requests belong to the same conversation, so that they find the same cache.
	cacheKey bool
	// textApart puts a text that comes before a call in a message of its own.
	textApart bool
}

func openChat(m *Model, base string, format chatFormat) {
	m.url = base + "chat/completions"
	m.authorize = bearer
	m.build, m.parse = format.build, format.parse
	m.images = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}
	m.askImages = true
}

// build puts the assistant's parts in as few messages as they fit in. A message holds at most one thought, then at most
// one text, and then calls, so parts in another order start another message.
func (f chatFormat) build(name string, req llm.Request, s settings) (raw, error) {
	var messages []raw
	for _, m := range withFilesByPerson(req.Messages) {
		switch m.Role {
		case llm.RolePerson:
			var contents []raw
			for _, p := range m.Parts {
				switch {
				case p.Clear == nil:
				case p.Clear.File != nil:
					contents = append(contents, obj(member{"type", str("image_url")}, member{"image_url", obj(member{"url", dataURL(p.Clear.File)})}))
				default:
					contents = append(contents, textChunk(p.Clear.Text))
				}
			}
			if len(contents) > 0 {
				messages = append(messages, obj(member{"role", str("user")}, member{"content", arr(contents...)}))
			}

		case llm.RoleTools:
			for _, p := range m.Parts {
				if err := checkResult(p); err != nil {
					return "", err
				}
				messages = append(messages, obj(member{"role", str("tool")}, member{"tool_call_id", str(p.Call)}, member{"content", str(clearText(p))}))
			}

		case llm.RoleAssistant:
			if f.reasoning == "" {
				messages = append(messages, assistantInChunks(m.Parts)...)
			} else {
				messages = append(messages, f.assistant(m.Parts)...)
			}
		}
	}

	var cacheKey, tools, limit, effort raw
	if f.cacheKey && len(req.Messages) > 0 {
		// The first part is the same in every request of a conversation, and in every branch of it.
		cacheKey = str(req.Messages[0].Parts[0].Key)
	}
	if len(req.Tools) > 0 {
		var items []raw
		for _, t := range req.Tools {
			items = append(items, obj(member{"type", str("function")}, member{"function", obj(member{"name", str(t.Name)}, member{"description", optional(t.Description)}, member{"parameters", raw(t.Schema)})}))
		}
		tools = arr(items...)
	}
	if s.limit {
		limit = num(maxOutput)
	}
	if s.effort {
		// Not every one of these models knows a medium effort.
		effort = str("low")
	}
	return obj(
		member{"model", str(name)},
		member{"prompt_cache_key", cacheKey},
		member{"max_tokens", limit},
		member{"reasoning_effort", effort},
		member{"tools", tools},
		member{"messages", arr(messages...)},
	), nil
}

// assistant messages for the parts. A message holds at most one thought, then at most one text, and then calls.
func (f chatFormat) assistant(parts []llm.Part) []raw {
	var messages []raw
	var thought, text raw
	var calls []raw
	flush := func() {
		if thought == "" && text == "" && len(calls) == 0 {
			return
		}
		messages = append(messages, obj(member{"role", str("assistant")}, member{f.reasoning, thought}, member{"content", text}, member{"tool_calls", list(calls)}))
		thought, text, calls = "", "", nil
	}
	for _, p := range parts {
		switch p.Kind {
		case llm.Thought:
			if p.Clear == nil {
				continue
			}
			flush()
			thought = str(p.Clear.Text)
		case llm.Message:
			if p.Clear == nil {
				continue
			}
			if text != "" || len(calls) > 0 {
				flush()
			}
			text = str(p.Clear.Text)
		case llm.ToolCall:
			if f.textApart && text != "" {
				flush()
			}
			calls = append(calls, chatCall(p))
		}
	}
	flush()
	return messages
}

// assistantInChunks are the assistant's messages for the parts, for a server that has thoughts and texts as chunks of the
// content, in any order. A message holds chunks, and then calls.
func assistantInChunks(parts []llm.Part) []raw {
	var messages, chunks, calls []raw
	var onlyText raw
	flush := func() {
		if len(chunks) == 0 && len(calls) == 0 {
			return
		}
		content := list(chunks)
		if len(chunks) == 1 && onlyText != "" {
			content = onlyText
		}
		messages = append(messages, obj(member{"role", str("assistant")}, member{"content", content}, member{"tool_calls", list(calls)}))
		chunks, calls, onlyText = nil, nil, ""
	}
	for _, p := range parts {
		if p.Kind == llm.ToolCall {
			calls = append(calls, chatCall(p))
			continue
		}
		if p.Clear == nil {
			continue
		}
		if len(calls) > 0 {
			flush()
		}
		text := textChunk(p.Clear.Text)
		if p.Kind == llm.Thought {
			chunks = append(chunks, obj(member{"type", str("thinking")}, member{"thinking", arr(text)}, member{"signature", optional(p.Opaque)}))
			continue
		}
		onlyText = str(p.Clear.Text)
		chunks = append(chunks, text)
	}
	flush()
	return messages
}

func textChunk(text string) raw {
	return obj(member{"type", str("text")}, member{"text", str(text)})
}

func chatCall(p llm.Part) raw {
	return obj(member{"id", str(p.Key)}, member{"type", str("function")}, member{"function", obj(member{"name", str(p.Tool)}, member{"arguments", str(string(argsObject(clearText(p))))})})
}

// list is a JSON array, or nothing if there is nothing in it.
func list(items []raw) raw {
	if len(items) == 0 {
		return ""
	}
	return arr(items...)
}

func (f chatFormat) parse(body []byte) (answer, error) {
	var res struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      json.RawMessage
		}
		Usage struct {
			Input       int `json:"prompt_tokens"`
			InputDetail struct {
				Read  int `json:"cached_tokens"`
				Write int `json:"created_cache_tokens"`
			} `json:"prompt_tokens_details"`
			Output int `json:"completion_tokens"`
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return answer{}, fmt.Errorf("error reading the answer: %w", err)
	}
	a := answer{usage: usage{
		input: res.Usage.Input, cached: res.Usage.InputDetail.Read, written: res.Usage.InputDetail.Write, output: res.Usage.Output,
	}}
	if len(res.Choices) != 1 {
		return a, fmt.Errorf("the provider gave %v answers, and I asked for one", len(res.Choices))
	}

	choice := res.Choices[0]
	switch choice.FinishReason {
	case "stop", "tool_calls":
	case "length", "model_length", "insufficient_system_resource", "aborted":
		// What there is of the answer may be a thought that has come back as text.
		return a, llm.ErrCutOff
	case "content_filter":
		return a, &llm.RefusedError{Reason: "a content filter stopped the answer"}
	default:
		return a, fmt.Errorf("the answer ended in a way I do not know, %q", choice.FinishReason)
	}

	if err := checkMembers(choice.Message, "role", "content", f.reasoning, "tool_calls", "refusal"); err != nil {
		return a, err
	}
	var message struct {
		Content json.RawMessage
		Refusal string
		Calls   []struct {
			Type     string
			Function struct{ Name, Arguments string }
		} `json:"tool_calls"`
	}
	if err := json.Unmarshal(choice.Message, &message); err != nil {
		return a, fmt.Errorf("error reading the answer: %w", err)
	}
	if f.reasoning != "" {
		var members map[string]json.RawMessage
		var reasoning string
		if err := json.Unmarshal(choice.Message, &members); err != nil {
			return a, fmt.Errorf("error reading the answer: %w", err)
		}
		if thought := members[f.reasoning]; thought != nil {
			if err := json.Unmarshal(thought, &reasoning); err != nil {
				return a, fmt.Errorf("error reading the reasoning: %w", err)
			}
		}
		if reasoning != "" {
			a.pieces = append(a.pieces, llm.Piece{Kind: llm.Thought, Clear: &llm.Content{Text: reasoning}})
		}
	}
	contents, err := parseContent(message.Content)
	if err != nil {
		return a, err
	}
	a.pieces = append(a.pieces, contents...)
	if message.Refusal != "" {
		a.pieces = append(a.pieces, llm.Piece{Kind: llm.Message, Clear: &llm.Content{Text: message.Refusal}})
	}
	for _, call := range message.Calls {
		if call.Type != "function" && call.Type != "" {
			return a, errUnknownContent(call.Type)
		}
		a.pieces = append(a.pieces, llm.Piece{Kind: llm.ToolCall, Tool: call.Function.Name, Clear: &llm.Content{Text: call.Function.Arguments}})
	}
	return a, a.checkCalls(choice.FinishReason == "tool_calls")
}

// parseContent of a message, which is a text, or a list of chunks that are texts and thoughts.
func parseContent(content json.RawMessage) ([]llm.Piece, error) {
	if len(content) == 0 || content[0] != '[' {
		var text string
		if len(content) > 0 {
			if err := json.Unmarshal(content, &text); err != nil {
				return nil, fmt.Errorf("error reading the content of the answer: %w", err)
			}
		}
		if text == "" {
			return nil, nil
		}
		return []llm.Piece{{Kind: llm.Message, Clear: &llm.Content{Text: text}}}, nil
	}

	var chunks []json.RawMessage
	if err := json.Unmarshal(content, &chunks); err != nil {
		return nil, fmt.Errorf("error reading the content of the answer: %w", err)
	}
	type chunk struct {
		Type, Text, Signature string
		Thinking              []json.RawMessage
	}
	read := func(b json.RawMessage, kind string) (chunk, error) {
		var c chunk
		if err := json.Unmarshal(b, &c); err != nil {
			return c, fmt.Errorf("error reading the content of the answer: %w", err)
		}
		switch {
		case c.Type == "text":
			return c, checkMembers(b, "type", "text")
		case c.Type == "thinking" && c.Type == kind:
			return c, checkMembers(b, "type", "thinking", "signature", "closed")
		}
		return c, errUnknownContent(c.Type)
	}
	var pieces []llm.Piece
	for _, b := range chunks {
		c, err := read(b, "thinking")
		if err != nil {
			return nil, err
		}
		if c.Type == "text" {
			if c.Text != "" {
				pieces = append(pieces, llm.Piece{Kind: llm.Message, Clear: &llm.Content{Text: c.Text}})
			}
			continue
		}
		first := len(pieces)
		for _, b := range c.Thinking {
			thought, err := read(b, "text")
			if err != nil {
				return nil, err
			}
			if thought.Text != "" {
				pieces = append(pieces, llm.Piece{Kind: llm.Thought, Clear: &llm.Content{Text: thought.Text}})
			}
		}
		if c.Signature != "" {
			if len(pieces) == first {
				return nil, errUnknownContent("a signature without a thought")
			}
			pieces[len(pieces)-1].Opaque = c.Signature
		}
	}
	return pieces, nil
}
