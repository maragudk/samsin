package provider

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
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

// openModal for the Chat Completions API of a server of our own, or of a model that Modal hosts, at the address.
func openModal(m *Model, address string) error {
	format := chatFormat{reasoning: "reasoning"}
	m.starts = true
	switch m.info.Name {
	case "deepseek-ai/DeepSeek-V4.1-Flash-1214":
		// Modal hosts this one, so there is no server to start. It ignores the usual member without an error.
		format.reasoning = "reasoning_content"
		format.callsLast = true
		m.starts = false
	case "meta-models/Muse-Glimmer-30B":
		// It is not shown the text of a message that has calls. An effort does nothing.
		format.textApart = true
		m.settings.effort = false
	case "mistralai/Ministral-3-14B-Reasoning-2512":
		// This is SYSTEM_PROMPT.txt, which Mistral publishes with the weights. The model thinks only if it is told to, and
		// refuses every effort. The thought is not one the model had, but shows it the form.
		// UNDECIDED: whether an app sends such a message is not agreed yet, see rule 17 in [llm].
		format.system = arr(
			obj(member{"type", str("text")}, member{"text", str("# HOW YOU SHOULD THINK AND ANSWER\n\n" +
				"First draft your thinking process (inner monologue) until you arrive at a response. " +
				"Format your response using Markdown, and use LaTeX for any mathematical equations. " +
				"Write both your thoughts and the response in the same language as the input.\n\n" +
				"Your thinking process must follow the template below:")}),
			obj(member{"type", str("thinking")}, member{"thinking", str("Your thoughts or/and draft, like working through an exercise on scratch paper. " +
				"Be as casual and as long as you want until you are confident to generate the response to the user.")}),
			obj(member{"type", str("text")}, member{"text", str("Here, provide a self-contained response.")}),
		)
		format.callsLast = true
		m.settings.effort = false
		// It sometimes begins a tool call by mistake, and then thinks in the place of the tool's name until the limit. This
		// makes the server allow only a call of a tool on offer. The prompt is the same with and without it.
		format.strict = true
		// It can also think in circles. The server writes at least 18 tokens a second, so this many within the client's
		// timeout. The answer is then cut off, which is a reason to ask again, and a timeout is not.
		format.maxOutput = 10_000
	}
	openChat(m, address+"/v1/", format)
	return nil
}

// chatFormat is what differs between servers that take Chat Completions.
type chatFormat struct {
	// reasoning is the member of a message that holds a thought.
	reasoning string
	// system is the content of the system message that the model needs in order to think, if it needs one.
	system raw
	// textApart puts a text that comes before a call in a message of its own.
	textApart bool
	// callsLast puts what comes after a call before it, since the provider refuses it between the call and its result.
	callsLast bool
	// strict asks the server to let the model write only calls that fit the tools on offer.
	strict bool
	// maxOutput is the most tokens in an answer, or zero for the usual [maxOutput].
	maxOutput int
}

func openChat(m *Model, base string, format chatFormat) {
	m.url = base + "chat/completions"
	m.authorize = bearer
	m.build, m.parse = format.build, format.parse
	m.images = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}
	m.askImages = true
}

// build puts the assistant's parts in as few messages as they fit in. A message holds at most one thought, then at most
// one text, and then calls, so parts in another order start another message. With textApart, so does a call after a text.
func (f chatFormat) build(name string, req llm.Request, s settings) (raw, error) {
	var messages []raw
	if f.system != "" {
		messages = append(messages, obj(member{"role", str("system")}, member{"content", f.system}))
	}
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
					contents = append(contents, obj(member{"type", str("text")}, member{"text", str(p.Clear.Text)}))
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
			var thought, text raw
			var calls []raw
			flush := func() {
				if thought == "" && text == "" && len(calls) == 0 {
					return
				}
				var list raw
				if len(calls) > 0 {
					list = arr(calls...)
				}
				messages = append(messages, obj(member{"role", str("assistant")}, member{f.reasoning, thought}, member{"content", text}, member{"tool_calls", list}))
				thought, text, calls = "", "", nil
			}
			parts := m.Parts
			if f.callsLast {
				rank := map[llm.Kind]int{llm.ToolCall: 1}
				parts = slices.Clone(parts)
				slices.SortStableFunc(parts, func(a, b llm.Part) int { return rank[a.Kind] - rank[b.Kind] })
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
					calls = append(calls, obj(member{"id", str(p.Key)}, member{"type", str("function")}, member{"function", obj(member{"name", str(p.Tool)}, member{"arguments", str(string(argsObject(clearText(p))))})}))
				}
			}
			flush()
		}
	}

	var tools, limit, effort, strict raw
	if f.strict {
		strict = "true"
	}
	if len(req.Tools) > 0 {
		var list []raw
		for _, t := range req.Tools {
			list = append(list, obj(member{"type", str("function")}, member{"function", obj(member{"name", str(t.Name)}, member{"description", optional(t.Description)}, member{"parameters", raw(t.Schema)}, member{"strict", strict})}))
		}
		tools = arr(list...)
	}
	if s.limit {
		limit = num(cmp.Or(f.maxOutput, maxOutput))
	}
	if s.effort {
		// Not every one of these models knows a medium effort.
		effort = str("low")
	}
	return obj(
		member{"model", str(name)},
		member{"max_tokens", limit},
		member{"reasoning_effort", effort},
		member{"tools", tools},
		member{"messages", arr(messages...)},
	), nil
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
	case "length":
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
		Content, Reasoning, Refusal string
		ReasoningContent            string `json:"reasoning_content"`
		Calls                       []struct {
			Type     string
			Function struct{ Name, Arguments string }
		} `json:"tool_calls"`
	}
	if err := json.Unmarshal(choice.Message, &message); err != nil {
		return a, fmt.Errorf("error reading the answer: %w", err)
	}
	// Only one of the two can be there, by the check above.
	if thought := message.Reasoning + message.ReasoningContent; thought != "" {
		a.pieces = append(a.pieces, llm.Piece{Kind: llm.Thought, Clear: &llm.Content{Text: thought}})
	}
	for _, text := range []string{message.Content, message.Refusal} {
		if text != "" {
			a.pieces = append(a.pieces, llm.Piece{Kind: llm.Message, Clear: &llm.Content{Text: text}})
		}
	}
	for _, call := range message.Calls {
		if call.Type != "function" {
			return a, errUnknownContent(call.Type)
		}
		a.pieces = append(a.pieces, llm.Piece{Kind: llm.ToolCall, Tool: call.Function.Name, Clear: &llm.Content{Text: call.Function.Arguments}})
	}
	return a, a.checkCalls(choice.FinishReason == "tool_calls")
}
