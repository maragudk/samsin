package main

// buildChat is a request to a server that knows only function tools, and whose models think in plain text. Whatever a
// provider's own tool did goes in the way Foreign says, since no such server can take it otherwise.
func buildChat(pieces []piece, o offer, s settings) (raw, error) {
	messages := []raw{obj("role", str("system"), "content", str(s.System))}
	// An answer's text and its calls go into one message.
	var content raw
	var calls []raw
	flush := func() {
		if content != "" || len(calls) > 0 {
			var list raw
			if len(calls) > 0 {
				list = arr(calls...)
			}
			messages = append(messages, obj("role", str("assistant"), "content", content, "tool_calls", list))
		}
		content, calls = "", nil
	}
	call := func(key, name string, arguments raw) {
		calls = append(calls, obj("id", str(key), "type", str("function"), "function", obj("name", str(name), "arguments", str(string(arguments)))))
	}
	text := func(s string) {
		flush()
		content = str(s)
	}
	for _, p := range pieces {
		switch {
		case p.ByPerson:
			flush()
			messages = append(messages, obj("role", str("user"), "content", str(p.Clear)))
		case p.What == pieceMessage:
			text(p.Clear)
		case p.What == pieceThought:
			// No thought is sent: Chat Completions has no place for one.
		case p.What == pieceCall && p.Run == runProvider, p.What == pieceItem:
			result := resultOf(pieces, p.Key)
			switch {
			case s.Foreign == foreignLeftOut:
			case s.Foreign == foreignText || p.What == pieceItem:
				text(asText(p, result))
			default:
				name, arguments := asFunction(p)
				call(p.Key, name, arguments)
				flush()
				messages = append(messages, obj("role", str("tool"), "tool_call_id", str(p.Key), "content", str(outputOf(result))))
			}
		case p.What == pieceResult && p.Run == runProvider:
			// It went with its call.
		case p.What == pieceCall:
			name, arguments := asFunction(p)
			if p.Run == runApp {
				name, arguments = p.Name, raw(p.Clear)
			}
			call(p.Key, name, arguments)
		case p.What == pieceResult:
			flush()
			messages = append(messages, obj("role", str("tool"), "tool_call_id", str(p.Call), "content", str(p.Clear)))
		}
	}
	flush()

	return obj("model", str(s.Model), "max_tokens", num(s.MaxOutput), "reasoning_effort", str("high"),
		"tools", declared(hetzner, offer{Functions: o.Functions}, settings{}), "messages", arr(messages...)), nil
}
