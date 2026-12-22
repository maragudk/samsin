package main

import (
	"encoding/json"
	"strings"
	"testing"

	"maragu.dev/is"
)

func stored(provider string) *conversation {
	c := &conversation{System: "Be brief. <Never> run & hide.", ToolDescription: "Read a page."}
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: "What is on page 3? \u2028 \"æ\""})
	c.add(piece{By: byAssistant, Provider: provider, Kind: kindThought, Clear: "Look it up.", Opaque: "c2ln"})
	call := c.add(piece{By: byAssistant, Provider: provider, Kind: kindToolCall, Name: "read_page", Clear: `{"page":3,"book":"tides"}`, ProviderID: "theirs_1", Opaque: opaqueIf(provider == google)})
	second := c.add(piece{By: byAssistant, Provider: provider, Kind: kindToolCall, Name: "read_page", Clear: `{"page":4,"book":"tides"}`, ProviderID: "theirs_2"})
	c.add(piece{By: byAssistant, Kind: kindToolResult, Call: call.Key, Clear: "Seventeen boats."})
	c.add(piece{By: byAssistant, Kind: kindToolResult, Call: second.Key, Clear: "A drawing of a whale."})
	c.add(piece{By: byAssistant, Provider: provider, Kind: kindMessage, Clear: "Boats, and a whale.", Phase: "final_answer"})
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Thanks."})
	return c
}

// storedOpen is what stored has, by a model whose reasoning is plain text and has no opaque data.
func storedOpen() *conversation {
	c := stored(hetzner)
	c.Pieces[1].Opaque = ""
	return c
}

func opaqueIf(yes bool) string {
	if yes {
		return "c2ln"
	}
	return ""
}

func TestBuild(t *testing.T) {
	const key1, key2 = "3n56a6b22252b", "3n56a6b22262b"

	t.Run("should build Anthropic messages with made-up IDs, results together, and arguments in their stored order", func(t *testing.T) {
		got := field(t, build(anthropic, stored(anthropic), settings{Model: "m", MaxOutput: 9}), "messages")
		is.Equal(t, `[{"role":"user","content":[{"type":"text","text":"What is on page 3?   \"æ\""}]},`+
			`{"role":"assistant","content":[{"type":"thinking","thinking":"Look it up.","signature":"c2ln"},`+
			`{"type":"tool_use","id":"`+key1+`","name":"read_page","input":{"page":3,"book":"tides"}},`+
			`{"type":"tool_use","id":"`+key2+`","name":"read_page","input":{"page":4,"book":"tides"}}]},`+
			`{"role":"user","content":[{"type":"tool_result","tool_use_id":"`+key1+`","content":"Seventeen boats."},`+
			`{"type":"tool_result","tool_use_id":"`+key2+`","content":"A drawing of a whale."}]},`+
			`{"role":"assistant","content":[{"type":"text","text":"Boats, and a whale."}]},`+
			`{"role":"user","content":[{"type":"text","text":"Thanks."}]}]`, got)
	})

	t.Run("should build OpenAI items with made-up IDs and no item IDs", func(t *testing.T) {
		got := field(t, build(openai, stored(openai), settings{Model: "m", MaxOutput: 9}), "input")
		is.Equal(t, `[{"type":"message","role":"developer","content":[{"type":"input_text","text":"Be brief. <Never> run & hide."}]},`+
			`{"type":"message","role":"user","content":[{"type":"input_text","text":"What is on page 3?   \"æ\""}]},`+
			`{"type":"reasoning","summary":[{"type":"summary_text","text":"Look it up."}],"encrypted_content":"c2ln"},`+
			`{"type":"function_call","call_id":"`+key1+`","name":"read_page","arguments":"{\"page\":3,\"book\":\"tides\"}"},`+
			`{"type":"function_call","call_id":"`+key2+`","name":"read_page","arguments":"{\"page\":4,\"book\":\"tides\"}"},`+
			`{"type":"function_call_output","call_id":"`+key1+`","output":"Seventeen boats."},`+
			`{"type":"function_call_output","call_id":"`+key2+`","output":"A drawing of a whale."},`+
			`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Boats, and a whale."}],"phase":"final_answer"},`+
			`{"type":"message","role":"user","content":[{"type":"input_text","text":"Thanks."}]}]`, got)
	})

	t.Run("should build Google contents with made-up IDs and the signature on the first call only", func(t *testing.T) {
		got := field(t, build(google, stored(google), settings{Model: "m", MaxOutput: 9}), "contents")
		is.Equal(t, `[{"role":"user","parts":[{"text":"What is on page 3?   \"æ\""}]},`+
			`{"role":"model","parts":[{"functionCall":{"id":"`+key1+`","name":"read_page","args":{"page":3,"book":"tides"}},"thoughtSignature":"c2ln"},`+
			`{"functionCall":{"id":"`+key2+`","name":"read_page","args":{"page":4,"book":"tides"}}}]},`+
			`{"role":"user","parts":[{"functionResponse":{"id":"`+key1+`","name":"read_page","response":{"output":"Seventeen boats."}}},`+
			`{"functionResponse":{"id":"`+key2+`","name":"read_page","response":{"output":"A drawing of a whale."}}}]},`+
			`{"role":"model","parts":[{"text":"Boats, and a whale."}]},`+
			`{"role":"user","parts":[{"text":"Thanks."}]}]`, got)
	})

	t.Run("should build Hetzner messages with the thought in the message of the calls, and each result in its own", func(t *testing.T) {
		got := field(t, build(hetzner, storedOpen(), settings{Model: "m", MaxOutput: 9}), "messages")
		is.Equal(t, `[{"role":"system","content":"Be brief. <Never> run & hide."},`+
			`{"role":"user","content":[{"type":"text","text":"What is on page 3?   \"æ\""}]},`+
			`{"role":"assistant","reasoning":"Look it up.","tool_calls":[`+
			`{"id":"`+key1+`","type":"function","function":{"name":"read_page","arguments":"{\"page\":3,\"book\":\"tides\"}"}},`+
			`{"id":"`+key2+`","type":"function","function":{"name":"read_page","arguments":"{\"page\":4,\"book\":\"tides\"}"}}]},`+
			`{"role":"tool","tool_call_id":"`+key1+`","content":"Seventeen boats."},`+
			`{"role":"tool","tool_call_id":"`+key2+`","content":"A drawing of a whale."},`+
			`{"role":"assistant","content":"Boats, and a whale."},`+
			`{"role":"user","content":[{"type":"text","text":"Thanks."}]}]`, got)
	})

	t.Run("should start another Hetzner message when an answer's pieces are not in the order thought, text, calls", func(t *testing.T) {
		c := &conversation{}
		c.add(piece{By: byAssistant, Provider: openai, Kind: kindMessage, Clear: "One moment."})
		c.add(piece{By: byAssistant, Provider: openai, Kind: kindThought, Clear: "Look it up.", Opaque: "c2ln"})
		c.add(piece{By: byAssistant, Provider: openai, Kind: kindMessage, Clear: "Here it is."})
		c.add(piece{By: byAssistant, Provider: openai, Kind: kindToolCall, Name: "read_page", Clear: `{}`})
		c.add(piece{By: byAssistant, Provider: openai, Kind: kindMessage, Clear: "There."})
		got := field(t, build(hetzner, c, settings{Model: "m", MaxOutput: 9}), "messages")
		is.Equal(t, `[{"role":"system","content":""},{"role":"assistant","content":"One moment."},`+
			`{"role":"assistant","content":"Here it is.","tool_calls":[{"id":"3n56a6b22262b","type":"function","function":{"name":"read_page","arguments":"{}"}}]},`+
			`{"role":"assistant","content":"There."}]`, got)
	})

	for _, test := range []struct{ name, way, expected string }{
		{"as its reasoning", thoughtsAsReasoning, `{"role":"assistant","reasoning":"Look it up.","tool_calls":[`},
		{"not at all", thoughtsLeftOut, `{"role":"assistant","tool_calls":[`},
		{"as a text it said", thoughtsAsText, `{"role":"assistant","content":"Look it up.","tool_calls":[`},
	} {
		t.Run("should send Hetzner the thought of the model named, and no other's, "+test.name, func(t *testing.T) {
			c := storedOpen()
			c.Pieces[1].Model = "whale-1"
			c.add(piece{By: byAssistant, Provider: hetzner, Model: "gull-2", Kind: kindThought, Clear: "Be polite."})
			c.add(piece{By: byAssistant, Provider: hetzner, Model: "gull-2", Kind: kindMessage, Clear: "Bye."})
			got := field(t, build(hetzner, c, settings{Model: "gull-2", MaxOutput: 9, Thoughts: map[string]string{"whale-1": test.way}}), "messages")
			is.True(t, strings.Contains(got, test.expected), got)
			is.True(t, strings.Contains(got, `{"role":"assistant","reasoning":"Be polite.","content":"Bye."}`), got)
		})
	}

	t.Run("should send Hetzner a thought that goes as text in a message of its own before the answer", func(t *testing.T) {
		c := &conversation{}
		c.add(piece{By: byAssistant, Provider: hetzner, Model: "whale-1", Kind: kindThought, Clear: "Be polite."})
		c.add(piece{By: byAssistant, Provider: hetzner, Model: "whale-1", Kind: kindMessage, Clear: "Bye."})
		got := field(t, build(hetzner, c, settings{Model: "gull-2", MaxOutput: 9, Thoughts: map[string]string{"whale-1": thoughtsAsText}}), "messages")
		is.Equal(t, `[{"role":"system","content":""},{"role":"assistant","content":"Be polite."},{"role":"assistant","content":"Bye."}]`, got)
	})

	t.Run("should send an image to Hetzner as a data URL, in one message with the texts around it", func(t *testing.T) {
		c := &conversation{}
		c.add(piece{By: byPerson, Kind: kindMessage, MIME: "image/png", Blob: []byte("whale")})
		c.add(piece{By: byPerson, Kind: kindMessage, Clear: "What is it?"})
		got := field(t, build(hetzner, c, settings{Model: "m", MaxOutput: 9}), "messages")
		is.Equal(t, `[{"role":"system","content":""},{"role":"user","content":[`+
			`{"type":"image_url","image_url":{"url":"data:image/png;base64,d2hhbGU="}},{"type":"text","text":"What is it?"}]}]`, got)
	})

	t.Run("should send Hetzner's own message back as it came when told to", func(t *testing.T) {
		const original = `{"content":"Hello.","role":"assistant","refusal":null,"reasoning":"Greet."}`
		a, err := parseChat(hetzner)([]byte(`{"choices":[{"finish_reason":"stop","message":` + original + `}]}`))
		is.NotError(t, err)
		c := &conversation{}
		for _, p := range a.Pieces {
			c.add(p)
		}
		got := field(t, build(hetzner, c, settings{Model: "m", MaxOutput: 9, Verbatim: true}), "messages")
		is.Equal(t, `[{"role":"system","content":""},`+original+`]`, got)
	})

	t.Run("should send a plain thought to a model at another provider that takes plain thoughts", func(t *testing.T) {
		c := storedOpen()
		is.Equal(t, field(t, build(hetzner, c, settings{Model: "m", MaxOutput: 9}), "messages"), field(t, build(modal, c, settings{Model: "m", MaxOutput: 9}), "messages"))
	})

	t.Run("should send a sound as its bytes and format, or as a data URL when told to", func(t *testing.T) {
		c := &conversation{}
		c.add(piece{By: byPerson, Kind: kindMessage, MIME: "audio/wav", Blob: []byte("whale")})
		got := field(t, build(modal, c, settings{Model: "m", MaxOutput: 9}), "messages")
		is.Equal(t, `[{"role":"system","content":""},{"role":"user","content":[{"type":"input_audio","input_audio":{"data":"d2hhbGU=","format":"wav"}}]}]`, got)
		got = field(t, build(modal, c, settings{Model: "m", MaxOutput: 9, AudioAsURL: true}), "messages")
		is.Equal(t, `[{"role":"system","content":""},{"role":"user","content":[{"type":"audio_url","audio_url":{"url":"data:audio/wav;base64,d2hhbGU="}}]}]`, got)
	})

	t.Run("should ask for the thoughts of finished turns only when told to", func(t *testing.T) {
		c := storedOpen()
		is.Equal(t, "", field(t, build(modal, c, settings{Model: "m", MaxOutput: 9}), "chat_template_kwargs"))
		is.Equal(t, `{"preserve_thinking":true}`, field(t, build(modal, c, settings{Model: "m", MaxOutput: 9, KeepThoughts: true}), "chat_template_kwargs"))
	})

	for _, provider := range []string{anthropic, openai, google, hetzner, modal} {
		t.Run("should build valid JSON, the same every time, for "+provider, func(t *testing.T) {
			first := build(provider, stored(provider), settings{Model: "m", MaxOutput: 9})
			is.True(t, json.Valid([]byte(first)))
			is.Equal(t, first, build(provider, stored(provider), settings{Model: "m", MaxOutput: 9}))
		})

		for _, other := range []string{anthropic, openai, google, hetzner, modal} {
			if other == provider || plainThoughts(other) && plainThoughts(provider) {
				continue
			}
			t.Run("should leave out the thoughts and signatures of "+other+" for "+provider, func(t *testing.T) {
				got := string(build(provider, stored(other), settings{Model: "m", MaxOutput: 9}))
				is.True(t, !strings.Contains(got, "c2ln"))
				is.True(t, !strings.Contains(got, "Look it up."))
				is.True(t, strings.Contains(got, key1))
			})
		}

		t.Run("should use the provider's own IDs when told to for "+provider, func(t *testing.T) {
			got := string(build(provider, stored(provider), settings{Model: "m", MaxOutput: 9, OwnIDs: true}))
			is.True(t, strings.Contains(got, "theirs_1"))
			is.True(t, !strings.Contains(got, key1))
		})
	}
}

// field is one member of a request, as text.
func field(t *testing.T, body raw, name string) string {
	t.Helper()
	var members map[string]json.RawMessage
	is.NotError(t, json.Unmarshal([]byte(body), &members))
	return string(members[name])
}
