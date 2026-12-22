package main

import (
	"testing"

	"maragu.dev/is"
)

func TestParse(t *testing.T) {
	t.Run("should take the pieces, the usage, and the transformations from an Anthropic response", func(t *testing.T) {
		got, err := parseAnthropic([]byte(`{"stop_reason":"tool_use","content":[
			{"type":"thinking","thinking":"Hm.","signature":"c2ln"},
			{"type":"tool_use","id":"toolu_1","name":"read_page","input":{"page":3,"book":"tides"}}],
			"input_transformations":[{"type":"thinking_dropped","path":"messages.1.content.0","reason":"prefix_binding_mismatch"}],
			"usage":{"input_tokens":2,"cache_read_input_tokens":30,"cache_creation_input_tokens":4,"output_tokens":5}}`))
		is.NotError(t, err)
		is.Equal(t, 2, len(got.Pieces))
		is.Equal(t, "c2ln", got.Pieces[0].Opaque)
		is.Equal(t, `{"page":3,"book":"tides"}`, got.Pieces[1].Clear)
		is.Equal(t, "toolu_1", got.Pieces[1].ProviderID)
		is.Equal(t, usage{Input: 36, Read: 30, Write: 4, Output: 5}, got.Usage)
		is.Equal(t, "thinking_dropped messages.1.content.0 prefix_binding_mismatch", got.Transformations[0])
	})

	t.Run("should take the pieces, the usage, and the transformations from an OpenAI response", func(t *testing.T) {
		got, err := parseOpenAI([]byte(`{"status":"completed","output":[
			{"type":"reasoning","id":"rs_1","summary":[{"type":"summary_text","text":"Hm."}],"encrypted_content":"c2ln"},
			{"type":"message","id":"msg_1","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":"One moment."}]},
			{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read_page","arguments":"{\"page\": 3}"}],
			"input_transformations":[{"type":"reasoning_dropped","id":"rs_0","reason":"prefix_mismatch"}],
			"usage":{"input_tokens":36,"input_tokens_details":{"cached_tokens":30,"cache_write_tokens":4},"output_tokens":5,"output_tokens_details":{"reasoning_tokens":3}}}`))
		is.NotError(t, err)
		is.Equal(t, 3, len(got.Pieces))
		is.Equal(t, "c2ln", got.Pieces[0].Opaque)
		is.Equal(t, "commentary", got.Pieces[1].Phase)
		is.Equal(t, `{"page": 3}`, got.Pieces[2].Clear)
		is.Equal(t, "call_1", got.Pieces[2].ProviderID)
		is.Equal(t, "fc_1", got.Pieces[2].ItemID)
		is.Equal(t, usage{Input: 36, Read: 30, Write: 4, Output: 5, Reasoning: 3}, got.Usage)
		is.Equal(t, "reasoning_dropped rs_0 prefix_mismatch", got.Transformations[0])
	})

	t.Run("should take the pieces and the usage from a Google response", func(t *testing.T) {
		got, err := parseGoogle([]byte(`{"candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[
			{"text":"Hm.","thought":true},
			{"functionCall":{"id":"x1","name":"read_page","args":{"page":3}},"thoughtSignature":"c2ln"}]}}],
			"usageMetadata":{"promptTokenCount":36,"cachedContentTokenCount":30,"candidatesTokenCount":5,"thoughtsTokenCount":3}}`))
		is.NotError(t, err)
		is.Equal(t, 2, len(got.Pieces))
		is.Equal(t, kindThought, got.Pieces[0].Kind)
		is.Equal(t, "c2ln", got.Pieces[1].Opaque)
		is.Equal(t, "x1", got.Pieces[1].ProviderID)
		is.Equal(t, usage{Input: 36, Read: 30, Output: 8, Reasoning: 3}, got.Usage)
	})

	t.Run("should take the pieces, the usage, and the tokens from a Hetzner response", func(t *testing.T) {
		got, err := parseChat(hetzner)([]byte(`{"id":"chatcmpl-1","prompt_token_ids":[7,8],"choices":[{"finish_reason":"tool_calls","token_ids":[9],"message":{
			"role":"assistant","refusal":null,"reasoning":"Hm.","content":"One moment.",
			"tool_calls":[{"id":"chatcmpl-tool-1","type":"function","function":{"name":"read_page","arguments":"{\"page\": 3}"}}]}}],
			"usage":{"prompt_tokens":36,"completion_tokens":5,"completion_tokens_details":{"reasoning_tokens":3},"prompt_tokens_details":{"cached_tokens":30,"created_cache_tokens":4}}}`))
		is.NotError(t, err)
		is.Equal(t, "TMC", shape(got.Pieces))
		is.Equal(t, "Hm.", got.Pieces[0].Clear)
		is.Equal(t, "", got.Pieces[0].Opaque)
		is.Equal(t, `{"page": 3}`, got.Pieces[2].Clear)
		is.Equal(t, "chatcmpl-tool-1", got.Pieces[2].ProviderID)
		is.Equal(t, usage{Input: 36, Read: 30, Write: 4, Output: 5, Reasoning: 3}, got.Usage)
		is.EqualSlice(t, []int{7, 8}, got.Prompt)
		is.EqualSlice(t, []int{9}, got.Output)
	})

	for _, provider := range []string{anthropic, openai, google, hetzner, modal} {
		t.Run("should fail on a kind of content it does not know from "+provider, func(t *testing.T) {
			body := map[string]string{
				anthropic: `{"content":[{"type":"interpretive_dance"}]}`,
				openai:    `{"output":[{"type":"interpretive_dance"}]}`,
				hetzner:   `{"choices":[{"message":{"role":"assistant","content":"Hello.","interpretive_dance":"A twirl."}}]}`,
				modal:     `{"choices":[{"message":{"role":"assistant","content":"Hello.","interpretive_dance":"A twirl."}}]}`,
				google:    `{"candidates":[{"content":{"parts":[{"interpretiveDance":{}}]}}]}`,
			}[provider]
			_, err := providers[provider].parse([]byte(body))
			is.True(t, err != nil)
		})
	}
}
