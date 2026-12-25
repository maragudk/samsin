package provider_test

import (
	"errors"
	"strings"
	"testing"

	"maragu.dev/is"

	"maragu.dev/samsin/llm"
)

func TestChat(t *testing.T) {
	const kettle = "hetzner:kettle"

	t.Run("is sent all parts it can use, byte for byte, and thoughts in plain text as reasoning", func(t *testing.T) {
		builds(t, kettle, chatHello,
			`{"model":"kettle","max_tokens":16000,"reasoning_effort":"low",`,
			`"tools":[{"type":"function","function":{"name":"boil","description":"Boil water.","parameters":{"type":"object", "properties":{"litres":{"type":"number"}}}}},{"type":"function","function":{"name":"whistle","parameters":{"type":"object"}}}],`,
			`"messages":[`,
			"{\"role\":\"user\",\"content\":[{\"type\":\"text\",\"text\":\" \\\"Tea\\\" <now> & \u00e9\u2028 \"},",
			`{"type":"image_url","image_url":{"url":"data:image/png;base64,cG90"}}]},`,
			`{"role":"assistant","content":"  Boiling.\n","tool_calls":[{"id":"p05","type":"function","function":{"name":"boil","arguments":"{ \"litres\":1.0,  \"a\":\"\\u00e9\\/\" }"}}]},`,
			`{"role":"tool","tool_call_id":"p05","content":"No water."},`,
			`{"role":"assistant","content":"There is no water."},`,
			`{"role":"user","content":[{"type":"text","text":"Now there is."}]},`,
			`{"role":"assistant","tool_calls":[{"id":"p11","type":"function","function":{"name":"boil","arguments":"{\"litres\":2}"}},{"id":"p12","type":"function","function":{"name":"whistle","arguments":"{}"}}]},`,
			`{"role":"tool","tool_call_id":"p11","content":"Hot."},{"role":"tool","tool_call_id":"p12","content":""},`,
			`{"role":"user","content":[{"type":"text","text":"This file is from you, the assistant:"},{"type":"image_url","image_url":{"url":"data:image/jpeg;base64,Y3Vw"}}]},`,
			`{"role":"user","content":[{"type":"text","text":"Nice cup."}]},`,
			`{"role":"assistant","reasoning":" Qwen's own words. ","content":"\n\n","tool_calls":[{"id":"p19","type":"function","function":{"name":"whistle","arguments":"{\"invalid\":\"whistle!\"}"}}]},`,
			`{"role":"tool","tool_call_id":"p19","content":"Fweee."}`,
			`]}`)
	})

	t.Run("starts another message for what cannot follow in the same", func(t *testing.T) {
		w := &wire{responses: []response{ok(chatHello)}}
		m := open(t, w, kettle)
		part := func(kind llm.Kind, s string) llm.Part {
			return llm.Part{Key: s, Kind: kind, Model: m.Info(), Tool: "boil", Clear: text(s)}
		}
		_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
			part(llm.Message, "1"), part(llm.Message, "2"), part(llm.Thought, "3"), part(llm.Thought, "4"), part(llm.ToolCall, "{}"), part(llm.Message, "5"),
		}, nil))
		is.NotError(t, err)
		is.True(t, strings.HasSuffix(w.bodies[0], `"messages":[{"role":"assistant","content":"1"},{"role":"assistant","content":"2"},{"role":"assistant","reasoning":"3"},`+
			`{"role":"assistant","reasoning":"4","tool_calls":[{"id":"{}","type":"function","function":{"name":"boil","arguments":"{}"}}]},{"role":"assistant","content":"5"}]}`), w.bodies[0])
	})

	t.Run("puts a text in a message before its calls for Muse Glimmer 1.0, which is not shown a text beside a call, and not for 1.5, which takes such a message for the end of a turn", func(t *testing.T) {
		for name, want := range map[string]string{
			"modal:meta-models/Muse-Glimmer-30B":     `{"role":"assistant","reasoning":"1","content":"2"},{"role":"assistant","tool_calls":[{"id":"{}",`,
			"modal:meta-models/Muse-Glimmer-1.5-30B": `{"role":"assistant","reasoning":"1","content":"2","tool_calls":[{"id":"{}",`,
			"modal:google/gemma-4-12B-it":            `{"role":"assistant","reasoning":"1","content":"2","tool_calls":[{"id":"{}",`,
		} {
			w := &wire{responses: []response{ok(chatHello)}}
			m := open(t, w, name)
			part := func(kind llm.Kind, s string) llm.Part {
				return llm.Part{Key: s, Kind: kind, Model: m.Info(), Tool: "boil", Clear: text(s)}
			}
			_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{part(llm.Thought, "1"), part(llm.Message, "2"), part(llm.ToolCall, "{}")}, nil))
			is.NotError(t, err)
			is.True(t, strings.Contains(w.bodies[0], `"messages":[`+want), w.bodies[0])
		}
	})

	t.Run("puts what was said after a call before it, for a model that refuses it between the call and its result, or loses the result", func(t *testing.T) {
		said, called := `{"role":"assistant","content":"2"`, `"tool_calls":[{"id":"1","type":"function","function":{"name":"boil","arguments":"{}"}}]}`
		for name, want := range map[string]string{
			"modal:deepseek-ai/DeepSeek-V4.1-Flash-1214": said + "," + called,
			"modal:google/gemma-4-12B-it":                said + "," + called,
			"modal:google/gemma-4-26B-A4B-it":            said + "," + called,
			"modal:thinkingmachines/Inkling-2-Mini":      `{"role":"assistant",` + called + "," + said + "}",
		} {
			w := &wire{responses: []response{ok(chatHello)}}
			m := open(t, w, name)
			_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
				{Key: "1", Kind: llm.ToolCall, Model: m.Info(), Tool: "boil", Clear: text("{}")},
				{Key: "2", Kind: llm.Message, Model: m.Info(), Clear: text("2")},
				{Key: "3", Kind: llm.ToolResult, Model: m.Info(), Tool: "boil", Call: "1", Clear: text("Hot.")},
			}, nil))
			is.NotError(t, err)
			is.True(t, strings.HasSuffix(w.bodies[0], want+`,{"role":"tool","tool_call_id":"1","content":"Hot."}]}`), w.bodies[0])
		}
	})

	t.Run("has thoughts under another name for DeepSeek at Modal, which ignores them under the usual one", func(t *testing.T) {
		w := &wire{responses: []response{ok(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Yes.","reasoning_content":"Hm."}}]}`)}}
		m := open(t, w, "modal:deepseek-ai/DeepSeek-V4.1-Flash-1214")
		pieces, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
			{Key: "1", Kind: llm.Thought, Model: m.Info(), Clear: text("Tea.")}, {Key: "2", Kind: llm.Message, Model: m.Info(), Clear: text("Tea?")},
		}, nil))
		is.NotError(t, err)
		samePieces(t, []llm.Piece{{Kind: llm.Thought, Clear: text("Hm.")}, {Kind: llm.Message, Clear: text("Yes.")}}, pieces)
		is.True(t, strings.Contains(w.bodies[0], `"messages":[{"role":"assistant","reasoning_content":"Tea.","content":"Tea?"}]`), w.bodies[0])
	})

	t.Run("sends no effort to a model that does nothing with it", func(t *testing.T) {
		for name, want := range map[string]bool{
			"modal:meta-models/Muse-Glimmer-30B":     false,
			"modal:meta-models/Muse-Glimmer-1.5-30B": true,
			"modal:google/gemma-4-12B-it":            true,
		} {
			w := &wire{responses: []response{ok(chatHello)}}
			m := open(t, w, name)
			_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), history(), nil))
			is.NotError(t, err)
			is.Equal(t, want, strings.Contains(w.bodies[0], `"reasoning_effort":`), w.bodies[0])
		}
	})

	t.Run("gives the pieces of an answer, byte for byte", func(t *testing.T) {
		pieces, err := answers(t, kettle, `{"choices":[{"finish_reason":"tool_calls","message":{
			"role":"assistant","refusal":null,"annotations":[],"reasoning":" Hm.\n","content":" \u00e9\n",
			"tool_calls":[{"id":"chatcmpl-1","type":"function","function":{"name":"boil","arguments":"{ \"b\": 1.0,\"a\":\"\\u00e9\\/\"}"}}]}}]}`)
		is.NotError(t, err)
		samePieces(t, []llm.Piece{
			{Kind: llm.Thought, Clear: text(" Hm.\n")},
			{Kind: llm.Message, Clear: text(" \u00e9\n")},
			{Kind: llm.ToolCall, Tool: "boil", Clear: text(`{ "b": 1.0,"a":"\u00e9\/"}`)},
		}, pieces)
	})

	t.Run("gives nothing of an answer that was cut off, whose thought can come back as its text", func(t *testing.T) {
		pieces, err := answers(t, kettle, `{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":"The user wants tea, so I should"}}]}`)
		is.True(t, errors.Is(err, llm.ErrCutOff))
		is.Equal(t, 0, len(pieces))
	})

	t.Run("gives a refusal with its reason, or as a message if the model says it", func(t *testing.T) {
		_, err := answers(t, kettle, `{"choices":[{"finish_reason":"content_filter","message":{"role":"assistant","content":null}}]}`)
		is.Equal(t, "a content filter stopped the answer", refusal(t, err))
		pieces, err := answers(t, kettle, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":null,"refusal":"I only do tea."}}]}`)
		is.NotError(t, err)
		samePieces(t, []llm.Piece{{Kind: llm.Message, Clear: text("I only do tea.")}}, pieces)
	})

	t.Run("fails on what it does not know, so that nothing goes missing unseen", func(t *testing.T) {
		for _, body := range []string{
			`{"choices":[]}`,
			`{"choices":[{"finish_reason":"nap","message":{}}]}`,
			`{"choices":[{"finish_reason":"tool_calls","message":{"content":"I will boil water."}}]}`,
			`{"choices":[{"finish_reason":"stop","message":{"interpretive_dance":"swan lake"}}]}`,
			`{"choices":[{"finish_reason":"stop","message":{"tool_calls":[{"type":"dance"}]}}]}`,
			`<html>`,
		} {
			_, err := answers(t, kettle, body)
			is.True(t, err != nil, body)
		}
	})
}
