package standin_test

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"maragu.dev/is"

	"maragu.dev/samsin/llm"
	"maragu.dev/samsin/standin"
)

func load(t *testing.T, script string) (standin.Script, error) {
	t.Helper()
	return standin.LoadScript(fstest.MapFS{
		"songs/script.json": {Data: []byte(script)},
		"songs/notes.png":   {Data: []byte("do re mi")},
	}, "songs/script.json")
}

func newModel(t *testing.T) (*standin.Model, *[]string) {
	t.Helper()
	s, err := load(t, `{"turns": [
	{"person": "sing", "answers": [
		{"cutOff": true},
		{"cutOff": true},
		{"pieces": [{"kind": "thought", "opaque": "la"}, {"kind": "toolCall", "tool": "tune", "text": "{ \"key\": \"C\" }"}]},
		{"cutOff": true},
		{"pieces": [{"kind": "message", "text": "La."}, {"kind": "message", "file": "notes.png", "mimeType": "image/png"}]}
	]},
	{"person": "<image/png>", "answers": [{"pieces": [{"kind": "message", "text": "Nice."}]}]}
]}`)
	is.NotError(t, err)
	var sent []string
	return standin.NewModel(llm.Info{Name: "kazoo-1", Provider: "local"}, s, func(body []byte) {
		sent = append(sent, string(body))
	}), &sent
}

func person(content llm.Content) llm.ConversationMessage {
	return llm.ConversationMessage{Role: llm.RolePerson, Parts: []llm.Part{{Kind: llm.Message, ByPerson: true, Clear: &content}}}
}

func request(messages ...llm.ConversationMessage) llm.Request {
	return llm.Request{Messages: messages}
}

func TestModel_Answer(t *testing.T) {
	sing := person(llm.Content{Text: "sing"})
	call := llm.ConversationMessage{Role: llm.RoleAssistant, Parts: []llm.Part{{Key: "3n56a424bc22b", Kind: llm.ToolCall, Tool: "tune", Clear: &llm.Content{Text: `{ "key": "C" }`}, Opaque: "la"}}}
	result := llm.ConversationMessage{Role: llm.RoleTools, Parts: []llm.Part{{Key: "3n56a424bc22c", Kind: llm.ToolResult, Tool: "tune", Call: "3n56a424bc22b", Failed: true, Clear: &llm.Content{Text: "off key"}}}}

	t.Run("follows the script by what is in the request, and gives cut-off answers first", func(t *testing.T) {
		m, _ := newModel(t)

		for range 2 {
			_, err := m.Answer(t.Context(), request(sing))
			is.True(t, errors.Is(err, llm.ErrCutOff))
		}
		pieces, err := m.Answer(t.Context(), request(sing))
		is.NotError(t, err)
		is.Equal(t, 2, len(pieces))
		is.Equal(t, "la", pieces[0].Opaque)
		is.True(t, pieces[0].Clear == nil)
		is.Equal(t, `{ "key": "C" }`, pieces[1].Clear.Text)

		_, err = m.Answer(t.Context(), request(sing, call, result))
		is.True(t, errors.Is(err, llm.ErrCutOff))
		pieces, err = m.Answer(t.Context(), request(sing, call, result))
		is.NotError(t, err)
		is.Equal(t, "La.", pieces[0].Clear.Text)
		is.Equal(t, "do re mi", string(pieces[1].Clear.File.Data))
	})

	t.Run("starts over when it is sent the same request after a whole answer", func(t *testing.T) {
		m, _ := newModel(t)
		for range 2 {
			for range 2 {
				_, err := m.Answer(t.Context(), request(sing))
				is.True(t, errors.Is(err, llm.ErrCutOff))
			}
			_, err := m.Answer(t.Context(), request(sing))
			is.NotError(t, err)
		}
	})

	t.Run("finds its place without having seen what came before", func(t *testing.T) {
		m, _ := newModel(t)
		_, err := m.Answer(t.Context(), request(sing, call, result))
		is.True(t, errors.Is(err, llm.ErrCutOff))
		_, err = m.Answer(t.Context(), request(sing, call, result))
		is.NotError(t, err)
	})

	t.Run("finds a file by its type", func(t *testing.T) {
		m, _ := newModel(t)
		pieces, err := m.Answer(t.Context(), request(person(llm.Content{File: &llm.File{MIMEType: "image/png"}})))
		is.NotError(t, err)
		is.Equal(t, "Nice.", pieces[0].Clear.Text)
	})

	t.Run("fails on what is not in the script", func(t *testing.T) {
		m, _ := newModel(t)
		_, err := m.Answer(t.Context(), request(person(llm.Content{Text: "dance"})))
		is.True(t, err != nil && strings.Contains(err.Error(), "dance"))
		_, err = m.Answer(t.Context(), request(sing, call, result, call, result))
		is.True(t, err != nil && !errors.Is(err, llm.ErrCutOff))
		_, err = m.Answer(t.Context(), request())
		is.True(t, err != nil)
	})

	t.Run("reports everything it was sent, as it was sent", func(t *testing.T) {
		m, sent := newModel(t)
		req := request(sing, person(llm.Content{Name: "hi.png", File: &llm.File{MIMEType: "image/png", Data: []byte("hi")}}), call, result)
		req.Tools = []llm.Tool{{Name: "tune", Description: "Find a tune.", Schema: `{ "type":"object" }`}}
		_, _ = m.Answer(t.Context(), req)
		is.EqualSlice(t, []string{`{"model":"kazoo-1",` +
			`"tools":[{"name":"tune","description":"Find a tune.","schema":"{ \"type\":\"object\" }"}],` +
			`"messages":[{"role":"person","parts":[{"kind":"message","text":"sing"}]},` +
			`{"role":"person","parts":[{"kind":"message","name":"hi.png","mimeType":"image/png","data":"aGk="}]},` +
			`{"role":"assistant","parts":[{"kind":"toolCall","id":"3n56a424bc22b","tool":"tune","text":"{ \"key\": \"C\" }","opaque":"la"}]},` +
			`{"role":"tools","parts":[{"kind":"toolResult","id":"3n56a424bc22b","tool":"tune","failed":true,"text":"off key"}]}]}`}, *sent)
	})
}

func TestLoadScript(t *testing.T) {
	for name, script := range map[string]string{
		"a turn without answers":               `{"turns": [{"person": "hi"}]}`,
		"a turn that ends in a cut-off answer": `{"turns": [{"person": "hi", "answers": [{"cutOff": true}]}]}`,
		"a file that is not there":             `{"turns": [{"person": "hi", "answers": [{"pieces": [{"kind": "message", "file": "lost.png"}]}]}]}`,
		"a misspelt member":                    `{"turns": [{"persson": "hi"}]}`,
	} {
		t.Run("fails on "+name, func(t *testing.T) {
			_, err := load(t, script)
			is.True(t, err != nil)
		})
	}
}

func TestDemo(t *testing.T) {
	t.Run("has an answer to anything", func(t *testing.T) {
		s, err := standin.Demo()
		is.NotError(t, err)
		m := standin.NewModel(llm.Info{Name: "kazoo-1"}, s, func([]byte) {})
		pieces, err := m.Answer(t.Context(), request(person(llm.Content{Text: "What is the airspeed of an unladen swallow?"})))
		is.NotError(t, err)
		is.True(t, len(pieces) > 0)
	})
}
