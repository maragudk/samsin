package provider

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"maragu.dev/samsin/llm"
)

// openAnthropic for the Messages API.
func openAnthropic(ctx context.Context, m *Model) error {
	const base = "https://api.anthropic.com/v1/"
	m.url = base + "messages"
	m.authorize = func(header http.Header, key string) {
		header.Set("X-Api-Key", key)
		header.Set("Anthropic-Version", "2026-10-21")
		// This makes the response say which thoughts were removed from the request. It does not change what the model gets.
		header.Set("Anthropic-Beta", "thinking-binding-controls-2026-08-01")
	}
	m.build, m.parse = buildAnthropic, parseAnthropic

	type supported struct{ Supported bool }
	var res struct {
		DisplayName  string `json:"display_name"`
		Capabilities struct {
			Effort, Thinking struct {
				Supported bool
				Types     struct{ Adaptive, Enabled supported }
			}
			ImageInput supported `json:"image_input"`
		}
	}
	if err := m.lookUp(ctx, base+"models/"+url.PathEscape(m.info.Name), &res); err != nil {
		return err
	}
	m.info.DisplayName = res.DisplayName
	m.settings.effort = res.Capabilities.Effort.Supported
	switch types := res.Capabilities.Thinking.Types; {
	case types.Adaptive.Supported:
		m.settings.thinking = "adaptive"
	case types.Enabled.Supported:
		m.settings.thinking = "enabled"
	}
	if res.Capabilities.ImageInput.Supported {
		m.images = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}
	}
	return nil
}

func buildAnthropic(name string, req llm.Request, s settings) (raw, error) {
	// A redacted thought is a block of its own form, and a signature is not JSON. Another app may keep a thought in another
	// form. It cannot go back then, and so none of them can.
	withholdThoughts := hasPart(req, func(p llm.Part) bool {
		if p.Kind != llm.Thought || !strings.HasPrefix(p.Opaque, "{") {
			return false
		}
		var block struct{ Type, Data string }
		return !isObject(p.Opaque) || json.Unmarshal([]byte(p.Opaque), &block) != nil || block.Type != "redacted_thinking" || block.Data == ""
	})

	var messages []raw
	for _, m := range withFilesByPerson(req.Messages) {
		var blocks []raw
		for _, p := range m.Parts {
			if p.Kind == llm.Thought && withholdThoughts {
				continue
			}
			block, err := anthropicBlock(p)
			if err != nil {
				return "", err
			}
			if block != "" {
				blocks = append(blocks, block)
			}
		}
		if len(blocks) == 0 {
			continue
		}
		role := "user"
		if m.Role == llm.RoleAssistant {
			role = "assistant"
		}
		messages = append(messages, obj(member{"role", str(role)}, member{"content", arr(blocks...)}))
	}

	var tools raw
	if len(req.Tools) > 0 {
		var list []raw
		for _, t := range req.Tools {
			list = append(list, obj(member{"name", str(t.Name)}, member{"description", optional(t.Description)}, member{"input_schema", raw(t.Schema)}))
		}
		tools = arr(list...)
	}

	var thinking, effort raw
	switch s.thinking {
	case "adaptive":
		thinking = obj(member{"type", str("adaptive")}, member{"display", str("summarized")})
	case "enabled":
		thinking = obj(member{"type", str("enabled")}, member{"budget_tokens", num(4000)})
	}
	if s.effort {
		effort = obj(member{"effort", str("medium")})
	}

	return obj(
		member{"model", str(name)},
		member{"max_tokens", num(maxOutput)},
		// The cache is read and written only when asked for. This puts the marker at the end of the request.
		member{"cache_control", obj(member{"type", str("ephemeral")})},
		member{"thinking", thinking},
		member{"output_config", effort},
		member{"tools", tools},
		member{"messages", arr(messages...)},
	), nil
}

// anthropicBlock for the part, or nothing if it is left out.
func anthropicBlock(p llm.Part) (raw, error) {
	switch p.Kind {
	case llm.Message:
		switch {
		case p.Clear == nil:
			return "", nil
		case p.Clear.File != nil:
			return obj(member{"type", str("image")}, member{"source", obj(
				member{"type", str("base64")},
				member{"media_type", str(p.Clear.File.MIMEType)},
				member{"data", str(base64.StdEncoding.EncodeToString(p.Clear.File.Data))},
			)}), nil
		case strings.TrimSpace(p.Clear.Text) == "":
			// The API refuses a text that is only space.
			return "", nil
		}
		return obj(member{"type", str("text")}, member{"text", str(p.Clear.Text)}), nil

	case llm.Thought:
		switch {
		case p.Opaque == "":
			return "", nil
		case strings.HasPrefix(p.Opaque, "{"):
			return raw(p.Opaque), nil
		}
		return obj(member{"type", str("thinking")}, member{"thinking", str(clearText(p))}, member{"signature", str(p.Opaque)}), nil

	case llm.ToolCall:
		return obj(member{"type", str("tool_use")}, member{"id", str(p.Key)}, member{"name", str(p.Tool)}, member{"input", argsObject(clearText(p))}), nil

	case llm.ToolResult:
		if err := checkResult(p); err != nil {
			return "", err
		}
		var failed raw
		if p.Failed {
			failed = "true"
		}
		return obj(member{"type", str("tool_result")}, member{"tool_use_id", str(p.Call)}, member{"content", str(clearText(p))}, member{"is_error", failed}), nil
	}
	return "", fmt.Errorf("the part %v is of the unknown kind %q", p.Key, p.Kind)
}

// hasPart that is as asked for.
func hasPart(req llm.Request, isIt func(llm.Part) bool) bool {
	return slices.ContainsFunc(req.Messages, func(m llm.ConversationMessage) bool { return slices.ContainsFunc(m.Parts, isIt) })
}

// optional string, which is left out if it is empty.
func optional(s string) raw {
	if s == "" {
		return ""
	}
	return str(s)
}

func clearText(p llm.Part) string {
	if p.Clear == nil {
		return ""
	}
	return p.Clear.Text
}

func checkResult(p llm.Part) error {
	if p.Clear != nil && p.Clear.File != nil {
		return fmt.Errorf("the tool result %v is a file of type %v, and I can only send a model text as a result", p.Key, p.Clear.File.MIMEType)
	}
	return nil
}

func parseAnthropic(body []byte) (answer, error) {
	var res struct {
		Content         []json.RawMessage
		StopReason      string                                 `json:"stop_reason"`
		StopDetails     struct{ Category, Explanation string } `json:"stop_details"`
		Transformations []struct{ Type, Path, Reason string }  `json:"input_transformations"`
		Usage           struct {
			Input  int `json:"input_tokens"`
			Read   int `json:"cache_read_input_tokens"`
			Write  int `json:"cache_creation_input_tokens"`
			Output int `json:"output_tokens"`
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return answer{}, fmt.Errorf("error reading the answer: %w", err)
	}
	a := answer{usage: usage{
		input: res.Usage.Input + res.Usage.Read + res.Usage.Write, cached: res.Usage.Read, written: res.Usage.Write, output: res.Usage.Output,
	}}
	for _, t := range res.Transformations {
		a.removed = append(a.removed, strings.Join([]string{t.Type, t.Path, t.Reason}, " "))
	}

	switch res.StopReason {
	case "end_turn", "tool_use":
	case "max_tokens", "model_context_window_exceeded":
		return a, llm.ErrCutOff
	case "refusal":
		return a, &llm.RefusedError{Reason: cmp.Or(res.StopDetails.Explanation, res.StopDetails.Category)}
	default:
		return a, fmt.Errorf("the answer ended in a way I do not know, %q", res.StopReason)
	}

	for _, content := range res.Content {
		var block struct {
			Type, Text, Thinking, Signature, Name string
			Input                                 json.RawMessage
			Caller                                struct{ Type string }
		}
		if err := json.Unmarshal(content, &block); err != nil {
			return a, fmt.Errorf("error reading the answer: %w", err)
		}
		if err := checkMembers(content, "type", "text", "thinking", "signature", "data", "id", "name", "input", "caller"); err != nil {
			return a, err
		}
		if block.Caller.Type != "" && block.Caller.Type != "direct" {
			// Something other than the model made the call, which a record cannot say.
			return a, errUnknownContent("a call by " + block.Caller.Type)
		}
		switch block.Type {
		case "text":
			a.pieces = append(a.pieces, llm.Piece{Kind: llm.Message, Clear: &llm.Content{Text: block.Text}})
		case "thinking":
			a.pieces = append(a.pieces, llm.Piece{Kind: llm.Thought, Clear: &llm.Content{Text: block.Thinking}, Opaque: block.Signature})
		case "redacted_thinking":
			a.pieces = append(a.pieces, llm.Piece{Kind: llm.Thought, Opaque: string(content)})
		case "tool_use":
			a.pieces = append(a.pieces, llm.Piece{Kind: llm.ToolCall, Tool: block.Name, Clear: &llm.Content{Text: string(block.Input)}})
		default:
			return a, errUnknownContent(block.Type)
		}
	}
	return a, a.checkCalls(res.StopReason == "tool_use")
}

// checkCalls of an answer that ended to have tools called, if so. Without one, the answer would pass for a finished one.
func (a answer) checkCalls(endedForCalls bool) error {
	if endedForCalls && !slices.ContainsFunc(a.pieces, func(p llm.Piece) bool { return p.Kind == llm.ToolCall }) {
		return errors.New("the answer ended to have a tool called, and calls none")
	}
	return nil
}
