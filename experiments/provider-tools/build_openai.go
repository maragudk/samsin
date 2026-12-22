package main

import "fmt"

func buildOpenAI(pieces []piece, o offer, s settings) (raw, error) {
	items := []raw{obj("type", str("message"), "role", str("developer"), "content", arr(obj("type", str("input_text"), "text", str(s.System))))}
	say := func(text string) raw {
		return obj("type", str("message"), "role", str("assistant"), "content", arr(obj("type", str("output_text"), "text", str(text), "annotations", arr())))
	}
	for _, p := range pieces {
		own := p.Provider == openai
		switch {
		case p.ByPerson:
			items = append(items, obj("type", str("message"), "role", str("user"), "content", arr(obj("type", str("input_text"), "text", str(p.Clear)))))
		case p.What == pieceMessage:
			var phase raw
			annotations := arr()
			if own {
				phase = valueOf(p.Sealed, "phase")
				if stored := valueOf(p.Sealed, "annotations"); stored != "" {
					annotations = stored
				}
			}
			items = append(items, obj("type", str("message"), "role", str("assistant"),
				"content", arr(obj("type", str("output_text"), "text", str(p.Clear), "annotations", annotations)), "phase", phase))
		case p.What == pieceThought:
			if !own || valueOf(p.Sealed, "encrypted_content") == "" {
				continue
			}
			var summary []raw
			if p.Clear != "" {
				summary = append(summary, obj("type", str("summary_text"), "text", str(p.Clear)))
			}
			items = append(items, obj("type", str("reasoning"), "summary", arr(summary...), "encrypted_content", valueOf(p.Sealed, "encrypted_content")))

		case p.What == pieceCall && p.Run == runProvider && !s.foreign(p, openai):
			result := resultOf(pieces, p.Key)
			switch {
			case s.LeaveOut:
			case p.Whole != "" && !s.Assemble:
				items = append(items, raw(p.Whole))
			case p.ProviderType == "web_search_call":
				items = append(items, obj("type", str(p.ProviderType), "id", s.id("ws_", p.Key), "status", str("completed"), "action", raw(p.Clear)))
			case p.ProviderType == "code_interpreter_call":
				var outputs []raw
				if result != nil {
					outputs = append(outputs, obj("type", str("logs"), "logs", str(result.Clear)))
				}
				items = append(items, obj("type", str(p.ProviderType), "id", s.id("ci_", p.Key), "status", str("completed"),
					"code", str(p.Clear), "container_id", valueOf(p.Sealed, "container_id"), "outputs", arr(outputs...)))
			default:
				return "", fmt.Errorf("part %s: no way to put a %q together", p.Key, p.ProviderType)
			}
		case p.What == pieceItem && !s.foreign(p, openai):
			if !s.LeaveOut {
				items = append(items, raw(p.Whole))
			}
		case p.What == pieceCall && p.Run == runProvider, p.What == pieceItem:
			result := resultOf(pieces, p.Key)
			switch {
			case s.Foreign == foreignLeftOut:
			case s.Foreign == foreignText || p.What == pieceItem:
				items = append(items, say(asText(p, result)))
			default:
				name, arguments := asFunction(p)
				items = append(items, obj("type", str("function_call"), "call_id", str(p.Key), "name", str(name), "arguments", str(string(arguments))),
					obj("type", str("function_call_output"), "call_id", str(p.Key), "output", str(outputOf(result))))
			}
		case p.What == pieceResult && p.Run == runProvider:
			// It went with its call.

		case p.What == pieceCall && p.Run == runBuiltIn && own:
			if p.Whole != "" && !s.Assemble {
				// The call keeps the provider's form, and gets the record key as its ID, as every call does.
				items = append(items, with(p.Whole, "call_id", str(p.Key)))
				continue
			}
			content := "action"
			if p.Name == "apply_patch" {
				content = "operation"
			}
			items = append(items, obj("type", str(p.Name+"_call"), "call_id", str(p.Key), content, raw(p.Clear), "status", str("completed")))
		case p.What == pieceCall:
			name, arguments := asFunction(p)
			if p.Run == runApp {
				name, arguments = p.Name, raw(p.Clear)
			}
			items = append(items, obj("type", str("function_call"), "call_id", str(p.Key), "name", str(name), "arguments", str(string(arguments))))
		case p.What == pieceResult:
			call := callOf(pieces, p.Call)
			switch {
			case call.Run == runBuiltIn && call.Provider == openai && call.Name == "apply_patch":
				items = append(items, obj("type", str("apply_patch_call_output"), "call_id", str(p.Call), "status", str("completed"), "output", str(p.Clear)))
			case call.Run == runBuiltIn && call.Provider == openai:
				items = append(items, obj("type", str(call.Name+"_call_output"), "call_id", str(p.Call), "output", raw(p.Clear)))
			default:
				items = append(items, obj("type", str("function_call_output"), "call_id", str(p.Call), "output", str(p.Clear)))
			}
		}
	}

	include := []raw{str("reasoning.encrypted_content")}
	for _, name := range s.Include {
		include = append(include, str(name))
	}
	return obj(
		"model", str(s.Model),
		"store", raw("false"),
		"max_output_tokens", num(s.MaxOutput),
		"reasoning", obj("effort", str("medium"), "summary", str("auto")),
		"include", arr(include...),
		"tools", declared(openai, o, s),
		"input", arr(items...),
	), nil
}
