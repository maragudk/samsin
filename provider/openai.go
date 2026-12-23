package provider

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"maragu.dev/samsin/llm"
)

// openOpenAI for the Responses API, with nothing stored at OpenAI.
func openOpenAI(ctx context.Context, m *Model) error {
	const base = "https://api.openai.com/v1/"
	m.url = base + "responses"
	m.authorize = bearer
	m.build, m.parse = buildOpenAI, parseOpenAI
	m.images = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}
	return m.lookUp(ctx, base+"models/"+url.PathEscape(m.info.Name), &struct{}{})
}

func bearer(header http.Header, key string) {
	header.Set("Authorization", "Bearer "+key)
}

// openAIMessage is what a message by a model of OpenAI needs besides its text, as it is kept in the opaque data.
type openAIMessage struct {
	// Phase of the answer that the message belongs to.
	Phase string `json:"phase,omitempty"`
	// Refusal is true if the text came as a refusal.
	Refusal bool `json:"refusal,omitempty"`
}

func buildOpenAI(name string, req llm.Request, s settings) (raw, error) {
	var items []raw
	for _, m := range withFilesByPerson(req.Messages) {
		if m.Role == llm.RolePerson {
			var contents []raw
			for _, p := range m.Parts {
				switch {
				case p.Clear == nil:
				case p.Clear.File != nil:
					contents = append(contents, obj(member{"type", str("input_image")}, member{"image_url", dataURL(p.Clear.File)}))
				default:
					contents = append(contents, obj(member{"type", str("input_text")}, member{"text", str(p.Clear.Text)}))
				}
			}
			if len(contents) > 0 {
				items = append(items, obj(member{"type", str("message")}, member{"role", str("user")}, member{"content", arr(contents...)}))
			}
			continue
		}

		for _, p := range m.Parts {
			switch p.Kind {
			case llm.Message:
				if p.Clear == nil {
					continue
				}
				var rest openAIMessage
				if err := json.Unmarshal([]byte(p.Opaque), &rest); err != nil {
					// Another app may keep it in another form. The model takes a message without it.
					rest = openAIMessage{}
				}
				content := obj(member{"type", str("output_text")}, member{"text", str(p.Clear.Text)})
				if rest.Refusal {
					content = obj(member{"type", str("refusal")}, member{"refusal", str(p.Clear.Text)})
				}
				items = append(items, obj(member{"type", str("message")}, member{"role", str("assistant")}, member{"content", arr(content)}, member{"phase", optional(rest.Phase)}))
			case llm.Thought:
				if p.Opaque == "" {
					continue
				}
				var summary []raw
				if p.Clear != nil {
					summary = append(summary, obj(member{"type", str("summary_text")}, member{"text", str(p.Clear.Text)}))
				}
				items = append(items, obj(member{"type", str("reasoning")}, member{"summary", arr(summary...)}, member{"encrypted_content", str(p.Opaque)}))
			case llm.ToolCall:
				items = append(items, obj(member{"type", str("function_call")}, member{"call_id", str(p.Key)}, member{"name", str(p.Tool)}, member{"arguments", str(clearText(p))}))
			case llm.ToolResult:
				if err := checkResult(p); err != nil {
					return "", err
				}
				items = append(items, obj(member{"type", str("function_call_output")}, member{"call_id", str(p.Call)}, member{"output", str(clearText(p))}))
			}
		}
	}

	var tools, reasoning, limit raw
	if len(req.Tools) > 0 {
		var list []raw
		for _, t := range req.Tools {
			// A strict tool has to follow rules that a tool from elsewhere may not.
			list = append(list, obj(member{"type", str("function")}, member{"name", str(t.Name)}, member{"description", optional(t.Description)}, member{"parameters", raw(t.Schema)}, member{"strict", "false"}))
		}
		tools = arr(list...)
	}
	if s.effort {
		reasoning = obj(member{"effort", str("medium")}, member{"summary", str("auto")})
	}
	if s.limit {
		limit = num(maxOutput)
	}
	return obj(
		member{"model", str(name)},
		member{"store", "false"},
		member{"max_output_tokens", limit},
		member{"reasoning", reasoning},
		member{"tools", tools},
		member{"input", arr(items...)},
	), nil
}

func parseOpenAI(body []byte) (answer, error) {
	var res struct {
		Status     string
		Error      struct{ Message string }
		Incomplete struct{ Reason string } `json:"incomplete_details"`
		Output     []struct {
			Type, Name, Arguments, Phase string
			Encrypted                    string `json:"encrypted_content"`
			Summary                      []struct{ Text string }
			Content                      []struct{ Type, Text, Refusal string }
		}
		Transformations []struct{ Type, ID, Reason string } `json:"input_transformations"`
		Usage           struct {
			Input       int `json:"input_tokens"`
			InputDetail struct {
				Read  int `json:"cached_tokens"`
				Write int `json:"cache_write_tokens"`
			} `json:"input_tokens_details"`
			Output int `json:"output_tokens"`
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return answer{}, fmt.Errorf("error reading the answer: %w", err)
	}
	a := answer{usage: usage{
		input: res.Usage.Input, cached: res.Usage.InputDetail.Read, written: res.Usage.InputDetail.Write, output: res.Usage.Output,
	}}
	for _, t := range res.Transformations {
		a.removed = append(a.removed, strings.TrimSpace(strings.Join([]string{t.Type, t.ID, t.Reason}, " ")))
	}

	switch reason := cmp.Or(res.Incomplete.Reason, res.Status); reason {
	case "completed":
	case "max_output_tokens":
		return a, llm.ErrCutOff
	case "content_filter":
		return a, &llm.RefusedError{Reason: "its content filter stopped the answer"}
	default:
		return a, fmt.Errorf("the answer ended in a way I do not know, %q: %v", reason, res.Error.Message)
	}

	for _, item := range res.Output {
		switch item.Type {
		case "message":
			for _, content := range item.Content {
				rest := openAIMessage{Phase: item.Phase}
				text := content.Text
				switch content.Type {
				case "output_text":
				case "refusal":
					rest.Refusal, text = true, content.Refusal
				default:
					return a, errUnknownContent(content.Type)
				}
				piece := llm.Piece{Kind: llm.Message, Clear: &llm.Content{Text: text}}
				if rest != (openAIMessage{}) {
					opaque, err := json.Marshal(rest)
					if err != nil {
						return a, fmt.Errorf("error encoding what a message needs besides its text: %w", err)
					}
					piece.Opaque = string(opaque)
				}
				a.pieces = append(a.pieces, piece)
			}
		case "reasoning":
			piece := llm.Piece{Kind: llm.Thought, Opaque: item.Encrypted}
			var summaries []string
			for _, summary := range item.Summary {
				summaries = append(summaries, summary.Text)
			}
			if len(summaries) > 0 {
				piece.Clear = &llm.Content{Text: strings.Join(summaries, "\n\n")}
			}
			if piece.Clear != nil || piece.Opaque != "" {
				a.pieces = append(a.pieces, piece)
			}
		case "function_call":
			a.pieces = append(a.pieces, llm.Piece{Kind: llm.ToolCall, Tool: item.Name, Clear: &llm.Content{Text: item.Arguments}})
		default:
			return a, errUnknownContent(item.Type)
		}
	}
	return a, nil
}
