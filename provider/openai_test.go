package provider_test

import (
	"errors"
	"strings"
	"testing"

	"maragu.dev/is"

	"maragu.dev/samsin/llm"
)

const openAIHello = `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Hello."}]}]}`

func TestOpenAI(t *testing.T) {
	const kettle = "openai:gpt-kettle"

	t.Run("is sent all parts it can use, byte for byte, and its own opaque data only", func(t *testing.T) {
		builds(t, kettle, openAIHello,
			`{"model":"gpt-kettle","store":false,"max_output_tokens":16000,"reasoning":{"effort":"medium","summary":"auto"},`,
			`"tools":[{"type":"function","name":"boil","description":"Boil water.","parameters":{"type":"object", "properties":{"litres":{"type":"number"}}},"strict":false},{"type":"function","name":"whistle","parameters":{"type":"object"},"strict":false}],`,
			`"input":[`,
			"{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\" \\\"Tea\\\" <now> & \u00e9\u2028 \"},",
			`{"type":"input_image","image_url":"data:image/png;base64,cG90"}]},`,
			`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"  Boiling.\n"}]},`,
			`{"type":"function_call","call_id":"p05","name":"boil","arguments":"{ \"litres\":1.0,  \"a\":\"\\u00e9\\/\" }"},`,
			`{"type":"function_call_output","call_id":"p05","output":"No water."},`,
			`{"type":"reasoning","summary":[{"type":"summary_text","text":"GPT's summary."}],"encrypted_content":"c2lnLW8="},`,
			`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"There is no water."}],"phase":"final_answer"},`,
			`{"type":"message","role":"user","content":[{"type":"input_text","text":"Now there is."}]},`,
			`{"type":"function_call","call_id":"p11","name":"boil","arguments":"{\"litres\":2}"},`,
			`{"type":"function_call","call_id":"p12","name":"whistle","arguments":"{}"},`,
			`{"type":"function_call_output","call_id":"p11","output":"Hot."},`,
			`{"type":"function_call_output","call_id":"p12","output":""},`,
			`{"type":"message","role":"user","content":[{"type":"input_text","text":"This file is from you, the assistant:"},{"type":"input_image","image_url":"data:image/jpeg;base64,Y3Vw"}]},`,
			`{"type":"message","role":"user","content":[{"type":"input_text","text":"Nice cup."}]},`,
			`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"\n\n"}]},`,
			`{"type":"function_call","call_id":"p19","name":"whistle","arguments":"whistle!"},`,
			`{"type":"function_call_output","call_id":"p19","output":"Fweee."}`,
			`]}`)
	})

	t.Run("gives the pieces of an answer, byte for byte, and takes them back", func(t *testing.T) {
		pieces, err := answers(t, kettle, `{"status":"completed","incomplete_details":null,"error":null,"output":[
			{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"c2ln+/=="},
			{"type":"message","id":"msg_1","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":" \u00e9\n"}]},
			{"type":"function_call","id":"fc_1","call_id":"call_1","name":"boil","arguments":"{ \"b\": 1.0,\"a\":\"\\u00e9\\/\"}"},
			{"type":"message","id":"msg_2","role":"assistant","content":[{"type":"refusal","refusal":"I only do tea."}]}]}`)
		is.NotError(t, err)
		samePieces(t, []llm.Piece{
			{Kind: llm.Thought, Opaque: "c2ln+/=="},
			{Kind: llm.Message, Clear: text(" \u00e9\n"), Opaque: `{"phase":"commentary"}`},
			{Kind: llm.ToolCall, Tool: "boil", Clear: text(`{ "b": 1.0,"a":"\u00e9\/"}`)},
			{Kind: llm.Message, Clear: text("I only do tea."), Opaque: `{"refusal":true}`},
		}, pieces)

		w := &wire{responses: []response{ok(openAIHello)}}
		m := open(t, w, kettle)
		var parts []llm.Part
		for _, p := range pieces {
			parts = append(parts, llm.Part{Key: "k", Kind: p.Kind, Model: m.Info(), Tool: p.Tool, Clear: p.Clear, Opaque: p.Opaque})
		}
		_, err = m.Answer(t.Context(), llm.NewRequest(m.Info(), parts, nil))
		is.NotError(t, err)
		is.True(t, strings.HasSuffix(w.bodies[0], `"input":[`+
			`{"type":"reasoning","summary":[],"encrypted_content":"c2ln+/=="},`+
			`{"type":"message","role":"assistant","content":[{"type":"output_text","text":" é\n"}],"phase":"commentary"},`+
			`{"type":"function_call","call_id":"k","name":"boil","arguments":"{ \"b\": 1.0,\"a\":\"\\u00e9\\/\"}"},`+
			`{"type":"message","role":"assistant","content":[{"type":"refusal","refusal":"I only do tea."}]}]}`), w.bodies[0])
	})

	t.Run("gives each summary of a thought as it came, and takes them back as one item", func(t *testing.T) {
		pieces, err := answers(t, kettle, `{"status":"completed","output":[{"type":"reasoning","summary":[{"type":"summary_text","text":"One.\n"},{"type":"summary_text","text":"Two."}],"encrypted_content":"c2ln"}]}`)
		is.NotError(t, err)
		samePieces(t, []llm.Piece{{Kind: llm.Thought, Clear: text("One.\n")}, {Kind: llm.Thought, Clear: text("Two."), Opaque: "c2ln"}}, pieces)

		w := &wire{responses: []response{ok(openAIHello)}}
		m := open(t, w, kettle)
		_, err = m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
			{Key: "1", Kind: llm.Thought, Model: m.Info(), Clear: pieces[0].Clear},
			{Key: "2", Kind: llm.Thought, Model: m.Info(), Clear: pieces[1].Clear, Opaque: pieces[1].Opaque},
		}, nil))
		is.NotError(t, err)
		is.True(t, strings.HasSuffix(w.bodies[0], `"input":[{"type":"reasoning","summary":[{"type":"summary_text","text":"One.\n"},{"type":"summary_text","text":"Two."}],"encrypted_content":"c2ln"}]}`), w.bodies[0])
	})

	t.Run("is sent no phase and no thought when a phase is in a form of another app's", func(t *testing.T) {
		w := &wire{responses: []response{ok(openAIHello)}}
		m := open(t, w, kettle)
		_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
			{Key: "1", Kind: llm.Thought, Model: m.Info(), Opaque: "c2ln"},
			{Key: "2", Kind: llm.Message, Model: m.Info(), Clear: text("Tea."), Opaque: "final_answer"},
		}, nil))
		is.NotError(t, err)
		is.True(t, strings.HasSuffix(w.bodies[0], `"input":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Tea."}]}]}`), w.bodies[0])
	})

	t.Run("gives nothing of an answer that was cut off", func(t *testing.T) {
		pieces, err := answers(t, kettle, `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"message","content":[{"type":"output_text","text":"Once upon a"}]}]}`)
		is.True(t, errors.Is(err, llm.ErrCutOff))
		is.Equal(t, 0, len(pieces))
	})

	t.Run("gives a refusal with its reason", func(t *testing.T) {
		_, err := answers(t, kettle, `{"status":"incomplete","incomplete_details":{"reason":"content_filter"},"output":[]}`)
		is.Equal(t, "its content filter stopped the answer", refusal(t, err))
	})

	t.Run("fails on what it does not know, so that nothing goes missing unseen", func(t *testing.T) {
		for _, body := range []string{
			`{"status":"failed","error":{"message":"Out of tea."},"output":[]}`,
			`{"status":"completed","output":[{"type":"interpretive_dance"}]}`,
			`{"status":"completed","output":[{"type":"reasoning","summary":[],"content":[{"type":"reasoning_text","text":"Hm."}],"encrypted_content":"c2ln"}]}`,
			`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Tea.","annotations":[{"title":"On tea"}]}]}]}`,
			`{"status":"completed","output":[{"type":"message","content":[{"type":"interpretive_dance"}]}]}`,
			`<html>`,
		} {
			_, err := answers(t, kettle, body)
			is.True(t, err != nil, body)
		}
	})
}
