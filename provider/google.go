package provider

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"maragu.dev/samsin/llm"
)

// openGoogle for the method generateContent of the Gemini API.
func openGoogle(ctx context.Context, m *Model) error {
	address := "https://generativelanguage.googleapis.com/v1beta/models/" + url.PathEscape(m.info.Name)
	m.url = address + ":generateContent"
	m.authorize = func(header http.Header, key string) { header.Set("X-Goog-Api-Key", key) }
	m.build, m.parse = buildGoogle, parseGoogle
	m.images = []string{"image/jpeg", "image/png", "image/webp", "image/heic", "image/heif"}

	var res struct {
		DisplayName string
		Thinking    bool
	}
	if err := m.lookUp(ctx, address, &res); err != nil {
		return err
	}
	m.info.DisplayName = res.DisplayName
	if res.Thinking {
		m.settings.thinking = "thoughts"
	}
	m.settings.effort = res.Thinking
	return nil
}

func buildGoogle(_ string, req llm.Request, s settings) (raw, error) {
	var contents []raw
	for _, m := range req.Messages {
		role := "user"
		if m.Role == llm.RoleAssistant {
			role = "model"
		}
		var parts []raw
		isFirstCall := true
		for _, p := range m.Parts {
			signature := optional(p.Opaque)
			switch p.Kind {
			case llm.Message:
				if p.Clear != nil && p.Clear.File != nil {
					parts = append(parts, obj(member{"inlineData", inlineData(p.Clear)}, member{"thoughtSignature", signature}))
					continue
				}
				// A signature can come on an empty text. Without one, an empty text is not taken.
				if text := clearText(p); text != "" || signature != "" {
					parts = append(parts, obj(member{"text", str(text)}, member{"thoughtSignature", signature}))
				}
			case llm.Thought:
				// The readable thoughts are not needed. All that Google asks for is each signature, on the part it came with.
				if signature == "" {
					continue
				}
				content := member{"text", str(clearText(p))}
				if p.Clear != nil && p.Clear.File != nil {
					content = member{"inlineData", inlineData(p.Clear)}
				}
				parts = append(parts, obj(content, member{"thought", "true"}, member{"thoughtSignature", signature}))
			case llm.ToolCall:
				if isFirstCall && signature == "" {
					// Another provider's model made the call. Google documents this text for it, and refuses such a call
					// without one in a turn that is not finished.
					signature = str("skip_thought_signature_validator")
				}
				isFirstCall = false
				parts = append(parts, obj(member{"functionCall", obj(member{"id", str(p.Key)}, member{"name", str(p.Tool)}, member{"args", argsObject(clearText(p))})}, member{"thoughtSignature", signature}))
			case llm.ToolResult:
				if err := checkResult(p); err != nil {
					return "", err
				}
				name := "output"
				if p.Failed {
					name = "error"
				}
				parts = append(parts, obj(member{"functionResponse", obj(member{"id", str(p.Call)}, member{"name", str(p.Tool)}, member{"response", obj(member{name, str(clearText(p))})})}))
			}
		}
		if len(parts) > 0 {
			contents = append(contents, obj(member{"role", str(role)}, member{"parts", arr(parts...)}))
		}
	}

	var tools, limit, thinking, level raw
	if len(req.Tools) > 0 {
		var list []raw
		for _, t := range req.Tools {
			list = append(list, obj(member{"name", str(t.Name)}, member{"description", optional(t.Description)}, member{"parametersJsonSchema", raw(t.Schema)}))
		}
		tools = arr(obj(member{"functionDeclarations", arr(list...)}))
	}
	if s.limit {
		limit = num(maxOutput)
	}
	if s.effort {
		level = str("medium")
	}
	if s.thinking != "" {
		thinking = obj(member{"thinkingLevel", level}, member{"includeThoughts", "true"})
	}
	return obj(
		member{"tools", tools},
		member{"generationConfig", obj(member{"maxOutputTokens", limit}, member{"thinkingConfig", thinking})},
		member{"contents", arr(contents...)},
	), nil
}

// inlineData for a file, with its name if it has one. Google documents the name as what the model is told to call the file.
func inlineData(c *llm.Content) raw {
	return obj(
		member{"mimeType", str(c.File.MIMEType)},
		member{"data", str(base64.StdEncoding.EncodeToString(c.File.Data))},
		member{"displayName", optional(c.Name)},
	)
}

func parseGoogle(body []byte) (answer, error) {
	var res struct {
		Candidates []struct {
			FinishReason, FinishMessage string
			Content                     struct{ Parts []json.RawMessage }
		}
		PromptFeedback struct{ BlockReason, BlockReasonMessage string }
		UsageMetadata  struct {
			PromptTokenCount, CachedContentTokenCount, CandidatesTokenCount, ThoughtsTokenCount int
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return answer{}, fmt.Errorf("error reading the answer: %w", err)
	}
	u := res.UsageMetadata
	a := answer{usage: usage{input: u.PromptTokenCount, cached: u.CachedContentTokenCount, output: u.CandidatesTokenCount + u.ThoughtsTokenCount}}
	if len(res.Candidates) == 0 {
		if feedback := res.PromptFeedback; feedback.BlockReason != "" {
			return a, &llm.RefusedError{Reason: cmp.Or(feedback.BlockReasonMessage, feedback.BlockReason)}
		}
		return a, nil
	}

	if len(res.Candidates) > 1 {
		return a, fmt.Errorf("the provider gave %v answers, and I asked for one", len(res.Candidates))
	}
	candidate := res.Candidates[0]
	switch candidate.FinishReason {
	case "STOP":
	case "MAX_TOKENS", "CONTINUATION":
		return a, llm.ErrCutOff
	case "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "ESCALATION", "IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT", "IMAGE_RECITATION":
		return a, &llm.RefusedError{Reason: cmp.Or(candidate.FinishMessage, candidate.FinishReason)}
	default:
		return a, fmt.Errorf("the answer ended without being whole, %q: %v", candidate.FinishReason, candidate.FinishMessage)
	}

	for _, content := range candidate.Content.Parts {
		var part struct {
			Text             *string
			Thought          bool
			ThoughtSignature string
			InlineData       *struct {
				MIMEType string
				Data     []byte
			}
			FunctionCall *struct {
				Name string
				Args json.RawMessage
			}
		}
		if err := json.Unmarshal(content, &part); err != nil {
			return a, fmt.Errorf("error reading the answer: %w", err)
		}
		if err := checkMembers(content, "text", "thought", "thoughtSignature", "inlineData", "functionCall"); err != nil {
			return a, err
		}
		if part.FunctionCall != nil && part.InlineData != nil || part.Text != nil && *part.Text != "" && (part.FunctionCall != nil || part.InlineData != nil) {
			return a, errUnknownContent("several in one part")
		}
		piece := llm.Piece{Kind: llm.Message, Opaque: part.ThoughtSignature}
		if part.Thought {
			piece.Kind = llm.Thought
		}
		switch {
		case part.FunctionCall != nil:
			piece.Kind, piece.Tool = llm.ToolCall, part.FunctionCall.Name
			args := string(part.FunctionCall.Args)
			if args == "" || args == "null" {
				args = "{}"
			}
			piece.Clear = &llm.Content{Text: args}
		case part.InlineData != nil:
			piece.Clear = &llm.Content{File: &llm.File{MIMEType: part.InlineData.MIMEType, Data: part.InlineData.Data}}
		case part.Text != nil && *part.Text != "":
			piece.Clear = &llm.Content{Text: *part.Text}
		case part.Text == nil && piece.Opaque == "":
			return a, errUnknownContent("a part with nothing in it")
		case piece.Opaque == "":
			// An empty text with nothing beside it says nothing.
			continue
		}
		a.pieces = append(a.pieces, piece)
	}
	return a, nil
}
