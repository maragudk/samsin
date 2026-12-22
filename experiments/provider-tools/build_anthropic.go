package main

import "fmt"

func buildAnthropic(pieces []piece, o offer, s settings) (raw, error) {
	t := turns{message: func(role string, blocks []raw) raw { return obj("role", str(role), "content", arr(blocks...)) }}
	// caller is who made a call: the model itself, or the code that another call ran.
	caller := func(p piece) raw {
		if p.Caller == "" {
			return obj("type", str("direct"))
		}
		return obj("type", str("code_execution_20260120"), "tool_id", s.id("srvtoolu_", callOf(pieces, p.Caller)))
	}
	for _, p := range pieces {
		own := p.Provider == anthropic
		switch {
		case p.ByPerson:
			t.add("user", obj("type", str("text"), "text", str(p.Clear)))
		case p.What == pieceMessage:
			if p.Clear == "" {
				continue
			}
			var citations raw
			if own {
				citations = valueOf(p.Sealed, "citations")
			}
			t.add("assistant", obj("type", str("text"), "text", str(p.Clear), "citations", citations))
		case p.What == pieceThought:
			switch {
			case !own:
			case valueOf(p.Sealed, "signature") != "":
				t.add("assistant", obj("type", str("thinking"), "thinking", str(p.Clear), "signature", valueOf(p.Sealed, "signature")))
			case valueOf(p.Sealed, "data") != "":
				t.add("assistant", obj("type", str("redacted_thinking"), "data", valueOf(p.Sealed, "data")))
			}

		case (p.What == pieceCall || p.What == pieceResult) && p.Run == runProvider && !s.foreign(p, anthropic):
			switch {
			case s.LeaveOut:
			case p.Whole != "":
				t.add("assistant", raw(p.Whole))
			case p.What == pieceCall:
				t.add("assistant", obj("type", str("server_tool_use"), "id", s.id("srvtoolu_", p), "name", str(p.Name), "input", raw(p.Clear), "caller", caller(p)))
			case p.ProviderType == "web_search_tool_result":
				content := raw(p.Clear)
				if !p.Failed {
					// What can be read and what is encrypted are joined again, result by result.
					var readable []struct {
						URL, Title string
						PageAge    *string `json:"page_age"`
					}
					var sealed []string
					if err := unmarshal(p.Clear, &readable); err != nil {
						return "", fmt.Errorf("part %s: %w", p.Key, err)
					}
					if err := unmarshal(string(valueOf(p.Sealed, "encrypted_content")), &sealed); err != nil || len(sealed) != len(readable) {
						return "", fmt.Errorf("part %s: the encrypted results do not match the readable ones", p.Key)
					}
					var results []raw
					for i, result := range readable {
						age := raw("null")
						if result.PageAge != nil {
							age = str(*result.PageAge)
						}
						results = append(results, obj("type", str("web_search_result"), "title", str(result.Title), "url", str(result.URL),
							"encrypted_content", str(sealed[i]), "page_age", age))
					}
					content = arr(results...)
				}
				t.add("assistant", obj("type", str(p.ProviderType), "tool_use_id", s.id("srvtoolu_", callOf(pieces, p.Call)), "content", content, "caller", caller(callOf(pieces, p.Call))))
			default:
				content := raw(p.Clear)
				if sealed := valueOf(p.Sealed, "encrypted_stdout"); sealed != "" {
					// The encrypted output goes back in its place, after the type.
					fields := members(p.Clear)
					if len(fields) == 0 {
						return "", fmt.Errorf("part %s: the result has no readable members to join the encrypted output with", p.Key)
					}
					pairs := []any{fields[0].name, fields[0].value, "encrypted_stdout", sealed}
					for _, m := range fields[1:] {
						pairs = append(pairs, m.name, m.value)
					}
					content = obj(pairs...)
				}
				t.add("assistant", obj("type", str(p.ProviderType), "tool_use_id", s.id("srvtoolu_", callOf(pieces, p.Call)), "content", content))
			}
		case p.What == pieceItem && !s.foreign(p, anthropic):
			if !s.LeaveOut {
				t.add("assistant", raw(p.Whole))
			}
		case p.What == pieceCall && p.Run == runProvider, p.What == pieceItem:
			result := resultOf(pieces, p.Key)
			switch {
			case s.Foreign == foreignLeftOut:
			case s.Foreign == foreignText || p.What == pieceItem:
				t.add("assistant", obj("type", str("text"), "text", str(asText(p, result))))
			default:
				name, arguments := asFunction(p)
				t.add("assistant", obj("type", str("tool_use"), "id", str(p.Key), "name", str(name), "input", arguments))
				t.add("user", obj("type", str("tool_result"), "tool_use_id", str(p.Key), "content", str(outputOf(result))))
			}
		case p.What == pieceResult && p.Run == runProvider:
			// It went with its call.

		case p.What == pieceCall:
			name, arguments := asFunction(p)
			if p.Run == runApp || own {
				name, arguments = p.Name, raw(p.Clear)
			}
			t.add("assistant", obj("type", str("tool_use"), "id", str(p.Key), "name", str(name), "input", arguments))
		case p.What == pieceResult:
			var failed raw
			if p.Failed {
				failed = "true"
			}
			t.add("user", obj("type", str("tool_result"), "tool_use_id", str(p.Call), "content", str(p.Clear), "is_error", failed))
		}
	}
	t.flush()

	return obj(
		"model", str(s.Model),
		"max_tokens", num(s.MaxOutput),
		"cache_control", obj("type", str("ephemeral")),
		"thinking", obj("type", str("adaptive"), "display", str("summarized")),
		"output_config", obj("effort", str("medium")),
		"tools", declared(anthropic, o, s),
		"system", str(s.System),
		"messages", arr(t.messages...),
	), nil
}
