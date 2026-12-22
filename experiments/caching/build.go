package main

import (
	"cmp"
	"encoding/base64"
	"strings"
)

const toolName = "read_page"

// toolSchema is the schema of the tool's arguments. additional is the value of additionalProperties, if any.
func toolSchema(additional raw) raw {
	return obj(
		"type", str("object"),
		"properties", obj(
			"book", obj("type", str("string"), "description", str("The title of the book.")),
			"page", obj("type", str("integer"), "description", str("The page number.")),
		),
		"required", arr(str("book"), str("page")),
		"additionalProperties", additional,
	)
}

// turnRole is the role a group of pieces is sent under, where the assistant's role is named assistant.
func turnRole(group []piece, assistant string) string {
	if group[0].By == byAssistant && group[0].Kind != kindToolResult {
		return assistant
	}
	return "user"
}

func buildAnthropic(c *conversation, s settings) raw {
	var messages []raw
	for _, group := range c.groups() {
		role := turnRole(group, "assistant")
		var blocks []raw
		for _, p := range group {
			if s.Verbatim && p.Provider == anthropic && p.Original != nil {
				blocks = append(blocks, raw(p.Original))
				continue
			}
			switch p.Kind {
			case kindMessage:
				blocks = append(blocks, obj("type", str("text"), "text", str(p.Clear)))
			case kindThought:
				if p.Provider != anthropic {
					continue
				}
				text := p.Clear
				if s.NoThoughtText {
					text = ""
				}
				blocks = append(blocks, obj("type", str("thinking"), "thinking", str(text), "signature", str(p.Opaque)))
			case kindToolCall:
				blocks = append(blocks, obj("type", str("tool_use"), "id", str(s.callID(p)), "name", str(p.Name), "input", raw(p.Clear)))
			case kindToolResult:
				content := str(p.Clear)
				if s.ResultAsBlocks {
					content = arr(obj("type", str("text"), "text", str(p.Clear)))
				}
				var isError raw
				if s.ExplicitNotError {
					isError = "false"
				}
				blocks = append(blocks, obj("type", str("tool_result"), "tool_use_id", str(s.callID(c.byKey(p.Call))), "content", content, "is_error", isError))
			}
		}
		byThePerson := group[0].By == byPerson
		switch {
		case len(blocks) == 0:
		case byThePerson && s.ContentAsString && len(blocks) == 1:
			messages = append(messages, obj("role", str(role), "content", str(group[0].Clear)))
		case byThePerson && s.OtherGrouping || group[0].Kind == kindToolResult && s.SplitResults:
			for _, block := range blocks {
				messages = append(messages, obj("role", str(role), "content", arr(block)))
			}
		default:
			messages = append(messages, obj("role", str(role), "content", arr(blocks...)))
		}
	}

	var binding raw
	if s.OnMismatch != "" {
		binding = obj("prefix_mismatch_behavior", str(s.OnMismatch))
	}

	return obj(
		"model", str(s.Model),
		"max_tokens", num(s.MaxOutput),
		"cache_control", obj("type", str("ephemeral")),
		"thinking", obj("type", str("adaptive"), "display", str("summarized"), "block_binding", binding),
		"output_config", obj("effort", str("medium")),
		"tools", arr(obj("name", str(toolName), "description", str(c.ToolDescription), "input_schema", toolSchema(""))),
		"system", str(c.System),
		"messages", arr(messages...),
	)
}

func buildOpenAI(c *conversation, s settings) raw {
	items := []raw{obj("type", str("message"), "role", str("developer"), "content", arr(obj("type", str("input_text"), "text", str(c.System))))}
	for i, p := range c.Pieces {
		if s.Verbatim && p.Provider == openai && p.Original != nil {
			items = append(items, raw(p.Original))
			continue
		}

		itemID := func(prefix string) raw {
			switch {
			case s.ItemIDs == "own" && p.ItemID != "":
				return str(p.ItemID)
			case s.ItemIDs == "made-up":
				return str(prefix + p.Key)
			}
			return ""
		}

		switch p.Kind {
		case kindMessage:
			if p.By == byPerson {
				if s.OtherGrouping && i+1 < len(c.Pieces) && c.Pieces[i+1].By == byPerson {
					items = append(items, obj("type", str("message"), "role", str("user"), "content", arr(
						obj("type", str("input_text"), "text", str(p.Clear)),
						obj("type", str("input_text"), "text", str(c.Pieces[i+1].Clear)))))
					continue
				}
				if s.OtherGrouping && i > 0 && c.Pieces[i-1].By == byPerson {
					continue
				}
				content := arr(obj("type", str("input_text"), "text", str(p.Clear)))
				if s.ContentAsString {
					content = str(p.Clear)
				}
				items = append(items, obj("type", str("message"), "role", str("user"), "content", content))
				continue
			}
			var phase raw
			if p.Phase != "" && !s.NoPhase {
				phase = str(p.Phase)
			}
			content := arr(obj("type", str("output_text"), "text", str(p.Clear)))
			if s.ContentAsString {
				content = str(p.Clear)
			}
			items = append(items, obj("type", str("message"), "id", itemID("msg_"), "role", str("assistant"), "content", content, "phase", phase))
		case kindThought:
			if p.Provider != openai {
				continue
			}
			var summary []raw
			if p.Clear != "" && !s.NoSummary {
				summary = append(summary, obj("type", str("summary_text"), "text", str(p.Clear)))
			}
			items = append(items, obj("type", str("reasoning"), "id", itemID("rs_"), "summary", arr(summary...), "encrypted_content", str(p.Opaque)))
		case kindToolCall:
			items = append(items, obj("type", str("function_call"), "id", itemID("fc_"), "call_id", str(s.callID(p)), "name", str(p.Name), "arguments", str(p.Clear)))
		case kindToolResult:
			items = append(items, obj("type", str("function_call_output"), "call_id", str(s.callID(c.byKey(p.Call))), "output", str(p.Clear)))
		}
	}

	return obj(
		"model", str(s.Model),
		"store", raw("false"),
		"max_output_tokens", num(s.MaxOutput),
		"reasoning", obj("effort", str("medium"), "summary", str("auto")),
		"tools", arr(obj("type", str("function"), "name", str(toolName), "description", str(c.ToolDescription), "parameters", toolSchema("false"), "strict", raw("true"))),
		"input", arr(items...),
	)
}

func buildGoogle(c *conversation, s settings) raw {
	resultName := cmp.Or(s.ResultName, "output")
	var contents []raw
	for _, group := range c.groups() {
		var parts []raw
		firstCall := true
		for _, p := range group {
			if s.Verbatim && p.Provider == google && p.Original != nil {
				parts = append(parts, raw(p.Original))
				continue
			}
			var signature raw
			if p.Opaque != "" && p.Provider == google {
				signature = str(p.Opaque)
			}
			switch p.Kind {
			case kindMessage:
				parts = append(parts, obj("text", str(p.Clear), "thoughtSignature", signature))
			case kindThought:
				if p.Provider != google || !s.ThoughtSummaries {
					continue
				}
				parts = append(parts, obj("text", str(p.Clear), "thought", raw("true"), "thoughtSignature", signature))
			case kindToolCall:
				if signature == "" && firstCall && s.DummySignature != "" {
					signature = str(s.DummySignature)
				}
				firstCall = false
				id := str(s.callID(p))
				if s.NoCallIDs || s.callID(p) == "" {
					id = ""
				}
				parts = append(parts, obj("functionCall", obj("id", id, "name", str(p.Name), "args", raw(p.Clear)), "thoughtSignature", signature))
			case kindToolResult:
				call := c.byKey(p.Call)
				id := str(s.callID(call))
				if s.NoCallIDs || s.callID(call) == "" {
					id = ""
				}
				parts = append(parts, obj("functionResponse", obj("id", id, "name", str(call.Name), "response", obj(resultName, str(p.Clear)))))
			}
		}
		if group[0].By == byPerson && s.OtherGrouping || group[0].Kind == kindToolResult && s.SplitResults {
			for _, part := range parts {
				contents = append(contents, obj("role", str("user"), "parts", arr(part)))
			}
			continue
		}
		if len(parts) > 0 {
			contents = append(contents, obj("role", str(turnRole(group, "model")), "parts", arr(parts...)))
		}
	}

	return obj(
		"systemInstruction", obj("parts", arr(obj("text", str(c.System)))),
		"tools", arr(obj("functionDeclarations", arr(obj("name", str(toolName), "description", str(c.ToolDescription), "parameters", toolSchema(""))))),
		"generationConfig", obj("maxOutputTokens", num(s.MaxOutput), "thinkingConfig", obj("thinkingLevel", str("medium"), "includeThoughts", raw("true"))),
		"contents", arr(contents...),
	)
}

// buildChat builds requests to the Chat Completions API of a provider whose models think in plain text. A message by the assistant holds at most one thought, one
// text, and then calls, so pieces in another order start another message.
func buildChat(provider string) func(c *conversation, s settings) raw {
	return func(c *conversation, s settings) raw { return chat(provider, c, s) }
}

func chat(provider string, c *conversation, s settings) raw {
	thoughtName := cmp.Or(s.ThoughtName, "reasoning")
	callID := func(call piece) raw {
		if s.NoCallIDs {
			return ""
		}
		return str(s.callID(call))
	}
	text := func(p piece) raw { return obj("type", str("text"), "text", str(p.Clear)) }

	messages := []raw{obj("role", str("system"), "content", str(c.System))}
	for _, group := range c.groups() {
		switch {
		case group[0].By == byPerson:
			var contents []raw
			for _, p := range group {
				if p.Blob == nil {
					contents = append(contents, text(p))
					continue
				}
				data := base64.StdEncoding.EncodeToString(p.Blob)
				url := str("data:" + p.MIME + ";base64," + data)
				if format, ok := strings.CutPrefix(p.MIME, "audio/"); ok {
					if s.AudioAsURL {
						contents = append(contents, obj("type", str("audio_url"), "audio_url", obj("url", url)))
						continue
					}
					contents = append(contents, obj("type", str("input_audio"), "input_audio", obj("data", str(data), "format", str(format))))
					continue
				}
				var detail raw
				if s.ImageDetail {
					detail = str("high")
				}
				contents = append(contents, obj("type", str("image_url"), "image_url", obj("url", url, "detail", detail)))
			}
			switch {
			case s.ContentAsString && len(group) == 1 && group[0].Blob == nil:
				messages = append(messages, obj("role", str("user"), "content", str(group[0].Clear)))
			case s.OtherGrouping:
				for _, content := range contents {
					messages = append(messages, obj("role", str("user"), "content", arr(content)))
				}
			default:
				messages = append(messages, obj("role", str("user"), "content", arr(contents...)))
			}

		case group[0].Kind == kindToolResult:
			for _, p := range group {
				content := str(p.Clear)
				if s.ResultAsBlocks {
					content = arr(text(p))
				}
				messages = append(messages, obj("role", str("tool"), "tool_call_id", callID(c.byKey(p.Call)), "content", content))
			}

		default:
			var thought, content, calls raw
			var callList []raw
			flush := func() {
				if len(callList) > 0 {
					calls = arr(callList...)
				}
				if thought != "" || content != "" || calls != "" {
					messages = append(messages, obj("role", str("assistant"), thoughtName, thought, "content", content, "tool_calls", calls))
				}
				thought, content, calls, callList = "", "", "", nil
			}
			for _, p := range group {
				if s.Verbatim && p.Provider == provider {
					if p.Original != nil {
						flush()
						messages = append(messages, raw(p.Original))
					}
					continue
				}
				kind := p.Kind
				if kind == kindThought && plainThoughts(p.Provider) && s.Thoughts[p.Model] == thoughtsAsText {
					kind = kindMessage
				}
				switch kind {
				case kindThought:
					if !plainThoughts(p.Provider) || s.Thoughts[p.Model] == thoughtsLeftOut {
						continue
					}
					if thought != "" || content != "" || len(callList) > 0 {
						flush()
					}
					thought = str(p.Clear)
				case kindMessage:
					if content != "" || len(callList) > 0 {
						flush()
					}
					content = str(p.Clear)
				case kindToolCall:
					callList = append(callList, obj("id", callID(p), "type", str("function"), "function", obj("name", str(p.Name), "arguments", str(p.Clear))))
				}
			}
			flush()
		}
	}

	var template raw
	if s.KeepThoughts {
		template = obj("preserve_thinking", raw("true"))
	}

	return obj(
		"model", str(s.Model),
		"max_tokens", num(s.MaxOutput),
		"chat_template_kwargs", template,
		"reasoning_effort", str(cmp.Or(s.Effort, "high")),
		// This adds the tokens of the prompt and the answer to the response. It does not change what the model gets.
		"return_token_ids", raw("true"),
		"tools", arr(obj("type", str("function"), "function", obj("name", str(toolName), "description", str(c.ToolDescription), "parameters", toolSchema("")))),
		"messages", arr(messages...),
	)
}
