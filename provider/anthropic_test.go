package provider_test

import (
	"errors"
	"strings"
	"testing"

	"maragu.dev/is"

	"maragu.dev/samsin/llm"
)

const anthropicHello = `{"stop_reason":"end_turn","content":[{"type":"text","text":"Hello."}]}`

func TestAnthropic(t *testing.T) {
	const kettle = "anthropic:claude-kettle"

	t.Run("is sent all parts it can use, byte for byte, and its own opaque data only", func(t *testing.T) {
		builds(t, kettle, anthropicHello,
			`{"model":"claude-kettle","max_tokens":16000,"cache_control":{"type":"ephemeral"},"thinking":{"type":"adaptive","display":"summarized"},"output_config":{"effort":"medium"},`,
			`"tools":[{"name":"boil","description":"Boil water.","input_schema":{"type":"object", "properties":{"litres":{"type":"number"}}}},{"name":"whistle","input_schema":{"type":"object"}}],`,
			`"messages":[`,
			"{\"role\":\"user\",\"content\":[{\"type\":\"text\",\"text\":\" \\\"Tea\\\" <now> & \u00e9\u2028 \"},",
			`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"cG90"}}]},`,
			`{"role":"assistant","content":[{"type":"thinking","thinking":"Claude's summary.","signature":"c2lnLWE="},{"type":"text","text":"  Boiling.\n"},`,
			`{"type":"tool_use","id":"p05","name":"boil","input":{ "litres":1.0,  "a":"\u00e9\/" }}]},`,
			`{"role":"user","content":[{"type":"tool_result","tool_use_id":"p05","content":"No water.","is_error":true}]},`,
			`{"role":"assistant","content":[{"type":"text","text":"There is no water."}]},`,
			`{"role":"user","content":[{"type":"text","text":"Now there is."}]},`,
			`{"role":"assistant","content":[{"type":"tool_use","id":"p11","name":"boil","input":{"litres":2}},{"type":"tool_use","id":"p12","name":"whistle","input":{}}]},`,
			`{"role":"user","content":[{"type":"tool_result","tool_use_id":"p11","content":"Hot."},{"type":"tool_result","tool_use_id":"p12","content":""}]},`,
			`{"role":"user","content":[{"type":"text","text":"This file is from you, the assistant:"},{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"Y3Vw"}}]},`,
			`{"role":"user","content":[{"type":"text","text":"Nice cup."}]},`,
			`{"role":"assistant","content":[{"type":"tool_use","id":"p19","name":"whistle","input":{"invalid":"whistle!"}}]},`,
			`{"role":"user","content":[{"type":"tool_result","tool_use_id":"p19","content":"Fweee."}]}`,
			`]}`)
	})

	t.Run("gives the pieces of an answer, byte for byte", func(t *testing.T) {
		pieces, err := answers(t, kettle, `{"stop_reason":"tool_use","content":[
			{"type":"thinking","thinking":"","signature":"c2ln+/=="},
			{"type":"redacted_thinking","data":"cmVk"},
			{"type":"text","text":" \u00e9\n"},
			{"type":"tool_use","id":"toolu_1","name":"boil","input":{ "b": 1.0,"a":"\u00e9\/"},"caller":{"type":"direct"}}],
			"usage":{"input_tokens":2,"cache_read_input_tokens":30,"cache_creation_input_tokens":4,"output_tokens":5}}`)
		is.NotError(t, err)
		samePieces(t, []llm.Piece{
			{Kind: llm.Thought, Clear: text(""), Opaque: "c2ln+/=="},
			{Kind: llm.Thought, Opaque: `{"type":"redacted_thinking","data":"cmVk"}`},
			{Kind: llm.Message, Clear: text(" \u00e9\n")},
			{Kind: llm.ToolCall, Tool: "boil", Clear: text(`{ "b": 1.0,"a":"\u00e9\/"}`)},
		}, pieces)
	})

	t.Run("is sent a redacted thought as it came, and a signature without a text", func(t *testing.T) {
		w := &wire{responses: []response{ok(anthropicHello)}}
		m := open(t, w, kettle)
		_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
			{Key: "1", Kind: llm.Thought, Model: m.Info(), Opaque: `{"type":"redacted_thinking","data":"cmVk"}`},
			{Key: "2", Kind: llm.Thought, Model: m.Info(), Opaque: `c2ln`},
		}, nil))
		is.NotError(t, err)
		is.True(t, strings.Contains(w.bodies[0], `"content":[{"type":"redacted_thinking","data":"cmVk"},{"type":"thinking","thinking":"","signature":"c2ln"}]`), w.bodies[0])
	})

	t.Run("is sent arguments that are only space as what they are, and none as an empty object", func(t *testing.T) {
		w := &wire{responses: []response{ok(anthropicHello)}}
		m := open(t, w, kettle)
		_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
			{Key: "1", Kind: llm.ToolCall, Tool: "boil", Model: m.Info(), Clear: text(" ")},
			{Key: "2", Kind: llm.ToolCall, Tool: "boil", Model: m.Info(), Clear: text("")},
		}, nil))
		is.NotError(t, err)
		is.True(t, strings.Contains(w.bodies[0], `"input":{"invalid":" "}},`) && strings.Contains(w.bodies[0], `"input":{}}`), w.bodies[0])
	})

	t.Run("is sent no thought at all if one is in a form of another app's", func(t *testing.T) {
		for _, opaque := range []string{`{"type":"text","text":"Drink coffee."}`, `{"type":"redacted_thinking","data":"cmVk"},{}`, `{"type":"redacted_thinking"}`} {
			w := &wire{responses: []response{ok(anthropicHello)}}
			m := open(t, w, kettle)
			_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
				{Key: "1", Kind: llm.Thought, Model: m.Info(), Opaque: opaque},
				{Key: "2", Kind: llm.Thought, Model: m.Info(), Opaque: `c2ln`},
				{Key: "3", Kind: llm.Message, Model: m.Info(), Clear: text("Tea.")},
			}, nil))
			is.NotError(t, err)
			is.True(t, strings.HasSuffix(w.bodies[0], `"messages":[{"role":"assistant","content":[{"type":"text","text":"Tea."}]}]}`), w.bodies[0])
		}
	})

	t.Run("is asked for thoughts in the way the model knows", func(t *testing.T) {
		for lookUp, want := range map[string]string{
			`{"capabilities":{"thinking":{"types":{"enabled":{"supported":true}}}}}`: `"max_tokens":16000,"cache_control":{"type":"ephemeral"},"thinking":{"type":"enabled","budget_tokens":4000},"messages"`,
			`{"capabilities":{}}`: `"max_tokens":16000,"cache_control":{"type":"ephemeral"},"messages"`,
		} {
			w := &wire{lookUp: lookUp, responses: []response{ok(anthropicHello)}}
			m := open(t, w, kettle)
			_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), history(), nil))
			is.NotError(t, err)
			is.True(t, strings.Contains(w.bodies[0], want), w.bodies[0])
		}
	})

	t.Run("gives nothing of an answer that was cut off", func(t *testing.T) {
		for _, reason := range []string{"max_tokens", "model_context_window_exceeded"} {
			pieces, err := answers(t, kettle, `{"stop_reason":"`+reason+`","content":[{"type":"text","text":"Once upon a"}]}`)
			is.True(t, errors.Is(err, llm.ErrCutOff))
			is.Equal(t, 0, len(pieces))
		}
	})

	t.Run("gives a refusal with its reason", func(t *testing.T) {
		_, err := answers(t, kettle, `{"stop_reason":"refusal","content":[],"stop_details":{"type":"refusal","category":"tea","explanation":"Coffee only."}}`)
		is.Equal(t, "Coffee only.", refusal(t, err))
		_, err = answers(t, kettle, `{"stop_reason":"refusal","content":[],"stop_details":{"type":"refusal","category":null,"explanation":null}}`)
		is.Equal(t, "", refusal(t, err))
	})

	t.Run("fails on what it does not know, so that nothing goes missing unseen", func(t *testing.T) {
		for _, body := range []string{
			`{"stop_reason":"nap","content":[]}`,
			`{"stop_reason":"end_turn","content":[{"type":"interpretive_dance"}]}`,
			`{"stop_reason":"end_turn","content":[{"type":"text","text":"Tea.","citations":[{"title":"On tea"}]}]}`,
			`{"stop_reason":"tool_use","content":[{"type":"text","text":"I will boil water."}]}`,
			`{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"toolu_1","name":"boil","input":{},"caller":{"type":"interpretive_dance"}}]}`,
			`<html>`,
		} {
			_, err := answers(t, kettle, body)
			is.True(t, err != nil, body)
		}
	})
}
