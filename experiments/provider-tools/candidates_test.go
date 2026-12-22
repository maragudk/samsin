package main

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"maragu.dev/is"
)

// rebuilt has a model answer with what the fixture holds, writes that as records of the candidate, and builds the next
// request from the records. It returns the items of the answer that came from a tool the provider ran, and what the
// request holds in the place of the answer.
func rebuilt(t *testing.T, name, model, tool, fixture string) (ran []item, sent []json.RawMessage) {
	t.Helper()

	body, err := os.ReadFile("testdata/" + fixture + ".json")
	is.NotError(t, err)
	r, err := providers[providerOf(model)].parse(body)
	is.NotError(t, err)

	sc := newScenario(tool, "MADEUPNONCE1", 1, false)
	s, err := app(model, tool, sc)
	is.NotError(t, err)
	conv, err := newConversation(t.TempDir(), candidates[name], "candidates")
	is.NotError(t, err)
	is.NotError(t, conv.say(sc.turns[0]))
	provider := providerOf(model)
	is.NotError(t, conv.offered(provider, []function{readPage}, s.BuiltIn, declared(provider, offer{Functions: []function{readPage}}, s)))
	calls, err := conv.answer(model, r.Items)
	is.NotError(t, err)
	for _, call := range calls {
		is.NotError(t, conv.result(model, call.call, sc.run(provider, call.item)))
	}

	pieces, err := conv.pieces()
	is.NotError(t, err)
	o, err := conv.offer(provider)
	is.NotError(t, err)
	s.IDs = conv.c.ids
	req, err := build(pieces, o, s)
	is.NotError(t, err)
	is.True(t, json.Valid([]byte(req)), "the request is not JSON")

	for _, it := range r.Items {
		if it.Run == runProvider {
			ran = append(ran, it)
		}
	}
	var parsed struct {
		Input    []json.RawMessage
		Messages []struct{ Content []json.RawMessage }
		Contents []struct{ Parts []json.RawMessage }
	}
	is.NotError(t, json.Unmarshal([]byte(req), &parsed))
	switch provider {
	case openai:
		// After the instructions and what the person said.
		sent = parsed.Input[2:]
	case anthropic:
		sent = parsed.Messages[1].Content
	case google:
		sent = parsed.Contents[1].Parts
	}
	return ran, sent
}

// same is whether two JSON texts say the same, whatever the order of their members and their spacing.
func same(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func contains(sent []json.RawMessage, whole []byte) bool {
	for _, s := range sent {
		if same(s, whole) {
			return true
		}
	}
	return false
}

var fixtures = []struct{ model, tool, fixture string }{
	{"gpt-6-luna", toolSearch, "openai-search"},
	{"gpt-6-luna", toolCode, "openai-code"},
	{"claude-haiku-5-5", toolSearch, "anthropic-search"},
	{"claude-haiku-5-5", toolCode, "anthropic-code"},
	{"gemini-helium", toolSearch, "google-search"},
	{"gemini-helium", toolCode, "google-code"},
}

func TestCandidates(t *testing.T) {
	for _, f := range fixtures {
		for _, name := range []string{"plain", "item", "kinds-id"} {
			t.Run(name+" sends back to "+f.fixture+" what the provider's tool made, as it came", func(t *testing.T) {
				ran, sent := rebuilt(t, name, f.model, f.tool, f.fixture)
				is.True(t, len(ran) > 0)
				for _, it := range ran {
					is.True(t, contains(sent, it.Whole), "missing or changed: "+string(it.Whole))
				}
			})
		}

		t.Run("kinds sends back to "+f.fixture+" what the provider's tool made, with record keys for IDs", func(t *testing.T) {
			ran, sent := rebuilt(t, "kinds", f.model, f.tool, f.fixture)
			all := string(mustJSON(t, sent))
			// The ID of OpenAI's container is not the ID of a call, and stays.
			is.True(t, !regexp.MustCompile(`"(id|tool_use_id|tool_id)":"[a-z_]*madeup`).MatchString(all), "a provider's ID is still there")
			key := regexp.MustCompile(`"(id|tool_use_id|tool_id)":"(ws_|ci_|srvtoolu_)?3n56a6b[2-7a-z]{4}2b"`)
			var calls int
			for _, it := range ran {
				if it.Kind == kindCall {
					calls++
				}
			}
			is.True(t, len(key.FindAllString(all, -1)) >= calls, "not every call has a record key for its ID")
		})
	}

	t.Run("a call of a provider's tool that the app runs comes back in the provider's form with the record key", func(t *testing.T) {
		for _, name := range []string{"plain", "kinds", "item"} {
			_, sent := rebuilt(t, name, "gpt-6-luna", toolShell, "openai-shell")
			is.Equal(t, 2, len(sent))
			var call, output struct {
				Type   string
				CallID string `json:"call_id"`
			}
			is.NotError(t, json.Unmarshal(sent[0], &call))
			is.NotError(t, json.Unmarshal(sent[1], &output))
			is.Equal(t, "shell_call", call.Type)
			is.Equal(t, "shell_call_output", output.Type)
			is.True(t, strings.HasPrefix(call.CallID, "3n56a6b"))
			is.Equal(t, call.CallID, output.CallID)

			_, sent = rebuilt(t, name, "claude-haiku-5-5", toolShell, "anthropic-shell")
			var use struct{ Type, ID, Name string }
			is.NotError(t, json.Unmarshal(sent[len(sent)-1], &use))
			is.Equal(t, "tool_use", use.Type)
			is.Equal(t, "bash", use.Name)
			is.True(t, strings.HasPrefix(use.ID, "3n56a6b"))
		}
	})

	t.Run("a signature that is longer than a record's text goes into a blob and comes back whole", func(t *testing.T) {
		body, err := os.ReadFile("testdata/google-search.json")
		is.NotError(t, err)
		long := strings.Repeat("s", maxText+1)
		body = []byte(strings.Replace(string(body), "made-up-thoughtsignature-2", long, 1))
		r, err := parseGoogle(body)
		is.NotError(t, err)

		for _, name := range []string{"plain", "kinds", "item"} {
			conv, err := newConversation(t.TempDir(), candidates[name], "candidates")
			is.NotError(t, err)
			is.NotError(t, conv.say("Hello."))
			_, err = conv.answer("gemini-helium", r.Items)
			is.NotError(t, err)
			pieces, err := conv.pieces()
			is.NotError(t, err)
			req, err := build(pieces, offer{}, settings{Model: "gemini-helium"})
			is.NotError(t, err)
			is.True(t, strings.Contains(string(req), long), name)
		}
	})
}

func TestBuild(t *testing.T) {
	for _, f := range fixtures {
		t.Run("gives another provider what the tool of "+f.fixture+" did as a function call, as text, or not at all", func(t *testing.T) {
			body, err := os.ReadFile("testdata/" + f.fixture + ".json")
			is.NotError(t, err)
			r, err := providers[providerOf(f.model)].parse(body)
			is.NotError(t, err)
			conv, err := newConversation(t.TempDir(), candidates["kinds"], "candidates")
			is.NotError(t, err)
			is.NotError(t, conv.say("Hello."))
			_, err = conv.answer(f.model, r.Items)
			is.NotError(t, err)
			pieces, err := conv.pieces()
			is.NotError(t, err)

			for _, second := range []string{"gpt-6-luna", "claude-haiku-5-5", "gemini-helium", "Qwen/Qwen4-35B-A3B"} {
				if providerOf(second) == providerOf(f.model) {
					continue
				}
				function, err := build(pieces, offer{}, settings{Model: second, Foreign: foreignFunction})
				is.NotError(t, err)
				is.True(t, json.Valid([]byte(function)))
				text, err := build(pieces, offer{}, settings{Model: second, Foreign: foreignText})
				is.NotError(t, err)
				is.True(t, json.Valid([]byte(text)))
				leftOut, err := build(pieces, offer{}, settings{Model: second, Foreign: foreignLeftOut})
				is.NotError(t, err)
				is.True(t, json.Valid([]byte(leftOut)))

				// Nothing that only the first provider can read goes to the second.
				for _, req := range []raw{function, text, leftOut} {
					is.True(t, !strings.Contains(string(req), "made-up-"), second+" is sent sealed data: "+string(req))
				}
				is.True(t, len(function) > len(leftOut))
				is.True(t, len(text) > len(leftOut))
			}
		})
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	is.NotError(t, err)
	return data
}
