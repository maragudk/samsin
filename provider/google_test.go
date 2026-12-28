package provider_test

import (
	"errors"
	"strings"
	"testing"

	"maragu.dev/is"

	"maragu.dev/samsin/llm"
)

func TestGoogle(t *testing.T) {
	const (
		kettle      = "google:gemini-kettle"
		googleHello = `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"Hello."}]}}]}`
	)

	t.Run("is sent all parts it can use, byte for byte, and its own opaque data only", func(t *testing.T) {
		builds(t, kettle, googleHello,
			`{"tools":[{"functionDeclarations":[{"name":"boil","description":"Boil water.","parametersJsonSchema":{"type":"object", "properties":{"litres":{"type":"number"}}}},{"name":"whistle","parametersJsonSchema":{"type":"object"}}]}],`,
			`"generationConfig":{"maxOutputTokens":16000,"thinkingConfig":{"thinkingLevel":"medium","includeThoughts":true}},`,
			`"contents":[`,
			"{\"role\":\"user\",\"parts\":[{\"text\":\" \\\"Tea\\\" <now> & \u00e9\u2028 \"},{\"inlineData\":{\"mimeType\":\"image/png\",\"data\":\"cG90\",\"displayName\":\"My \\\"pot\\\".png\"}}]},",
			`{"role":"model","parts":[{"text":"  Boiling.\n"},{"functionCall":{"id":"p05","name":"boil","args":{ "litres":1.0,  "a":"\u00e9\/" }},"thoughtSignature":"skip_thought_signature_validator"}]},`,
			`{"role":"user","parts":[{"functionResponse":{"id":"p05","name":"boil","response":{"error":"No water."}}}]},`,
			`{"role":"model","parts":[{"text":"There is no water."}]},`,
			`{"role":"user","parts":[{"text":"Now there is."}]},`,
			`{"role":"model","parts":[{"functionCall":{"id":"p11","name":"boil","args":{"litres":2}},"thoughtSignature":"c2lnLWc="},{"functionCall":{"id":"p12","name":"whistle","args":{}}}]},`,
			`{"role":"user","parts":[{"functionResponse":{"id":"p11","name":"boil","response":{"output":"Hot."}}},{"functionResponse":{"id":"p12","name":"whistle","response":{"output":""}}}]},`,
			`{"role":"model","parts":[{"inlineData":{"mimeType":"image/jpeg","data":"Y3Vw"},"thoughtSignature":"c2lnLWk="}]},`,
			`{"role":"user","parts":[{"text":"Nice cup."}]},`,
			`{"role":"model","parts":[{"text":"\n\n"},{"functionCall":{"id":"p19","name":"whistle","args":{"invalid":"whistle!"}},"thoughtSignature":"skip_thought_signature_validator"}]},`,
			`{"role":"user","parts":[{"functionResponse":{"id":"p19","name":"whistle","response":{"output":"Fweee."}}}]}`,
			`]}`)
	})

	t.Run("gives the pieces of an answer, byte for byte", func(t *testing.T) {
		pieces, err := answers(t, kettle, `{"candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[
			{"text":" Hm.\n","thought":true},
			{"inlineData":{"mimeType":"image/jpeg","data":"c2tldGNo"},"thought":true},
			{"text":" \u00e9\n"},
			{"inlineData":{"mimeType":"image/png","data":"Y3Vw"},"thoughtSignature":"c2lnLWk="},
			{"functionCall":{"id":"x1","name":"boil","args":{ "b": 1.0,"a":"\u00e9\/"}},"thoughtSignature":"c2ln+/=="},
			{"functionCall":{"id":"x2","name":"whistle"}},
			{"text":""},
			{"text":"","thoughtSignature":"bGFzdA=="}]}}]}`)
		is.NotError(t, err)
		samePieces(t, []llm.Piece{
			{Kind: llm.Thought, Clear: text(" Hm.\n")},
			{Kind: llm.Thought, Clear: file("image/jpeg", "sketch")},
			{Kind: llm.Message, Clear: text(" \u00e9\n")},
			{Kind: llm.Message, Clear: file("image/png", "cup"), Opaque: "c2lnLWk="},
			{Kind: llm.ToolCall, Tool: "boil", Clear: text(`{ "b": 1.0,"a":"\u00e9\/"}`), Opaque: "c2ln+/=="},
			{Kind: llm.ToolCall, Tool: "whistle", Clear: text(`{}`)},
			{Kind: llm.Message, Opaque: "bGFzdA=="},
		}, pieces)
	})

	t.Run("is sent each signature on the part it came with, thoughts and empty texts included", func(t *testing.T) {
		w := &wire{responses: []response{ok(googleHello)}}
		m := open(t, w, kettle)
		_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
			{Key: "1", Kind: llm.Thought, Model: m.Info(), Clear: text("Hm."), Opaque: "dGhvdWdodA=="},
			{Key: "2", Kind: llm.Thought, Model: m.Info(), Clear: file("image/png", "cup"), Opaque: "c2tldGNo"},
			{Key: "3", Kind: llm.Message, Model: m.Info(), Clear: text("")},
			{Key: "4", Kind: llm.Message, Model: m.Info(), Opaque: "bGFzdA=="},
		}, nil))
		is.NotError(t, err)
		is.True(t, strings.HasSuffix(w.bodies[0], `"parts":[{"text":"Hm.","thought":true,"thoughtSignature":"dGhvdWdodA=="},`+
			`{"inlineData":{"mimeType":"image/png","data":"Y3Vw"},"thought":true,"thoughtSignature":"c2tldGNo"},{"text":"","thoughtSignature":"bGFzdA=="}]}]}`), w.bodies[0])
	})

	t.Run("is not asked for thoughts if the model has none", func(t *testing.T) {
		w := &wire{lookUp: `{"displayName":"Gemini Cup"}`, responses: []response{ok(googleHello)}}
		m := open(t, w, kettle)
		_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), history(), nil))
		is.NotError(t, err)
		is.True(t, strings.Contains(w.bodies[0], `"generationConfig":{"maxOutputTokens":16000},`), w.bodies[0])
	})

	t.Run("gives nothing of an answer that was cut off", func(t *testing.T) {
		for _, reason := range []string{"MAX_TOKENS", "CONTINUATION"} {
			pieces, err := answers(t, kettle, `{"candidates":[{"finishReason":"`+reason+`","content":{"parts":[{"text":"Once upon a"}]}}]}`)
			is.True(t, errors.Is(err, llm.ErrCutOff))
			is.Equal(t, 0, len(pieces))
		}
	})

	t.Run("gives a refusal with its reason", func(t *testing.T) {
		_, err := answers(t, kettle, `{"candidates":[{"finishReason":"IMAGE_SAFETY","finishMessage":"The kettle is hot."}]}`)
		is.Equal(t, "The kettle is hot.", refusal(t, err))
		_, err = answers(t, kettle, `{"promptFeedback":{"blockReason":"SAFETY"}}`)
		is.Equal(t, "SAFETY", refusal(t, err))
	})

	t.Run("fails on what it does not know, so that nothing goes missing unseen", func(t *testing.T) {
		for _, body := range []string{
			`{"candidates":[{"finishReason":"MALFORMED_FUNCTION_CALL"}]}`,
			`{"candidates":[{"finishReason":"STOP"},{"finishReason":"STOP"}]}`,
			`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"Tea.","interpretiveDance":{}}]}}]}`,
			`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"Tea.","inlineData":{"mimeType":"image/png","data":"Y3Vw"}}]}}]}`,
			`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"interpretiveDance":{}}]}}]}`,
			`{"candidates":[{"finishReason":"STOP","content":{"parts":[{"interpretiveDance":{},"thoughtSignature":"c2ln"}]}}]}`,
			`<html>`,
		} {
			_, err := answers(t, kettle, body)
			is.True(t, err != nil, body)
		}
	})
}
