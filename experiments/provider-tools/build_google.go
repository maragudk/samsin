package main

import "fmt"

func buildGoogle(pieces []piece, o offer, s settings) (raw, error) {
	t := turns{message: func(role string, blocks []raw) raw { return obj("role", str(role), "parts", arr(blocks...)) }}
	for _, p := range pieces {
		own := p.Provider == google
		var signature raw
		if own {
			signature = valueOf(p.Sealed, "thoughtSignature")
		}
		switch {
		case p.ByPerson:
			t.add("user", obj("text", str(p.Clear)))
		case p.What == pieceMessage:
			t.add("model", obj("text", str(p.Clear), "thoughtSignature", signature))
		case p.What == pieceThought:
			// The readable thoughts are not sent back. What Google needs is the signature on the part after them.

		case (p.What == pieceCall || p.What == pieceResult) && p.Run == runProvider && !s.foreign(p, google):
			name := p.Name
			if p.What == pieceResult {
				name = callOf(pieces, p.Call).Name
			}
			switch {
			case s.LeaveOut:
			case p.Whole != "" && !s.Assemble:
				t.add("model", raw(p.Whole))
			case p.ProviderType == "toolCall":
				t.add("model", obj("toolCall", obj("toolType", str(name), "args", raw(p.Clear), "id", s.id("", p)), "thoughtSignature", signature))
			case p.ProviderType == "toolResponse":
				t.add("model", obj("toolResponse", obj("toolType", str(name), "response", raw(p.Clear), "id", s.id("", callOf(pieces, p.Call))), "thoughtSignature", signature))
			case p.ProviderType == "executableCode":
				t.add("model", obj("executableCode", obj("language", str("PYTHON"), "code", str(p.Clear), "id", s.id("", p)), "thoughtSignature", signature))
			case p.ProviderType == "codeExecutionResult":
				outcome := "OUTCOME_OK"
				if p.Failed {
					outcome = "OUTCOME_FAILED"
				}
				t.add("model", obj("codeExecutionResult", obj("outcome", str(outcome), "output", str(p.Clear), "id", s.id("", callOf(pieces, p.Call))), "thoughtSignature", signature))
			default:
				return "", fmt.Errorf("part %s: no way to put a %q together", p.Key, p.ProviderType)
			}
		case p.What == pieceItem && !s.foreign(p, google):
			if !s.LeaveOut {
				t.add("model", raw(p.Whole))
			}
		case p.What == pieceCall && p.Run == runProvider, p.What == pieceItem:
			result := resultOf(pieces, p.Key)
			switch {
			case s.Foreign == foreignLeftOut:
			case s.Foreign == foreignText || p.What == pieceItem:
				t.add("model", obj("text", str(asText(p, result))))
			default:
				name, arguments := asFunction(p)
				t.add("model", obj("functionCall", obj("id", str(p.Key), "name", str(name), "args", arguments)))
				t.add("user", obj("functionResponse", obj("id", str(p.Key), "name", str(name), "response", obj("output", str(outputOf(result))))))
			}
		case p.What == pieceResult && p.Run == runProvider:
			// It went with its call.

		case p.What == pieceCall:
			name, arguments := asFunction(p)
			if p.Run == runApp {
				name, arguments = p.Name, raw(p.Clear)
			}
			t.add("model", obj("functionCall", obj("id", str(p.Key), "name", str(name), "args", arguments), "thoughtSignature", signature))
		case p.What == pieceResult:
			call := callOf(pieces, p.Call)
			name, _ := asFunction(call)
			if call.Run == runApp {
				name = call.Name
			}
			t.add("user", obj("functionResponse", obj("id", str(p.Call), "name", str(name), "response", obj("output", str(p.Clear)))))
		}
	}
	t.flush()

	toolConfig := s.ToolConfig
	if s.Undeclared {
		toolConfig = ""
	}
	return obj(
		"systemInstruction", obj("parts", arr(obj("text", str(s.System)))),
		"tools", declared(google, o, s),
		"toolConfig", toolConfig,
		"generationConfig", obj("maxOutputTokens", num(s.MaxOutput), "thinkingConfig", obj("thinkingLevel", str("medium"), "includeThoughts", raw("true"))),
		"contents", arr(t.messages...),
	), nil
}
