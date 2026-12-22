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

	for _, provider := range []string{anthropic, openai, google} {
		t.Run("should build valid JSON, the same every time, for "+provider, func(t *testing.T) {
			first := build(provider, stored(provider), settings{Model: "m", MaxOutput: 9})
			is.True(t, json.Valid([]byte(first)))
			is.Equal(t, first, build(provider, stored(provider), settings{Model: "m", MaxOutput: 9}))
		})

		t.Run("should leave out the thoughts and signatures of other providers for "+provider, func(t *testing.T) {
			other := map[string]string{anthropic: openai, openai: google, google: anthropic}[provider]
			got := string(build(provider, stored(other), settings{Model: "m", MaxOutput: 9}))
			is.True(t, !strings.Contains(got, "c2ln"))
			is.True(t, !strings.Contains(got, "Look it up."))
			is.True(t, strings.Contains(got, key1))
		})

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
