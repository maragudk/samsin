package main

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"maragu.dev/is"
)

// rebuilt has a model answer with what the fixture holds, writes that as records of the candidate, and builds the next
// request from the records. It returns what the fixture holds as the model's work, taken from the fixture itself, and
// what the request holds, both in order.
func rebuilt(t *testing.T, name, model, tool, fixture string) (all, sent []json.RawMessage) {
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

	return answered(t, body), answered(t, []byte(req))
}

// answered is what a response or a request holds in order: the items of OpenAI, the blocks of Anthropic's messages, or
// the parts of Google's turns.
func answered(t *testing.T, body []byte) []json.RawMessage {
	t.Helper()
	var parsed struct {
		Output, Input, Content []json.RawMessage
		Messages               []struct{ Content []json.RawMessage }
		Contents               []struct{ Parts []json.RawMessage }
		Candidates             []struct {
			Content struct{ Parts []json.RawMessage }
		}
	}
	is.NotError(t, json.Unmarshal(body, &parsed))
	all := slices.Concat(parsed.Output, parsed.Input, parsed.Content)
	for _, m := range parsed.Messages {
		all = append(all, m.Content...)
	}
	for _, c := range parsed.Contents {
		all = append(all, c.Parts...)
	}
	for _, c := range parsed.Candidates {
		all = append(all, c.Content.Parts...)
	}
	return all
}

// ranByProvider are the items among all that a tool run by the provider made, in order.
func ranByProvider(all []json.RawMessage) []json.RawMessage {
	var ran []json.RawMessage
	for _, whole := range all {
		var it map[string]json.RawMessage
		if json.Unmarshal(whole, &it) != nil {
			continue
		}
		var kind string
		_ = json.Unmarshal(it["type"], &kind)
		_, call := it["toolCall"]
		_, response := it["toolResponse"]
		_, code := it["executableCode"]
		_, result := it["codeExecutionResult"]
		if call || response || code || result || kind == "web_search_call" || kind == "code_interpreter_call" ||
			kind == "server_tool_use" || strings.HasSuffix(kind, "_tool_result") {
			ran = append(ran, whole)
		}
	}
	return ran
}

// same is whether two JSON texts say the same, whatever the order of their members and their spacing.
func same(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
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
			t.Run(name+" sends back to "+f.fixture+" what the provider's tool made, as it came and in its order", func(t *testing.T) {
				all, sent := rebuilt(t, name, f.model, f.tool, f.fixture)
				ran, back := ranByProvider(all), ranByProvider(sent)
				is.True(t, len(ran) > 0)
				is.Equal(t, len(ran), len(back))
				for i := range ran {
					is.True(t, same(ran[i], back[i]), "changed: "+string(back[i]))
				}
			})
		}

		t.Run("kinds sends back to "+f.fixture+" what the provider's tool made, with a record key for each of the provider's IDs", func(t *testing.T) {
			all, sent := rebuilt(t, "kinds", f.model, f.tool, f.fixture)
			ran, back := ranByProvider(all), ranByProvider(sent)
			is.True(t, len(ran) > 0)
			is.Equal(t, len(ran), len(back))

			// Every ID of the provider has become one record key, the same wherever the ID stood: on the call, on its
			// result, and on a call that names its caller. Apart from that, nothing has changed.
			id := regexp.MustCompile(`"(id|tool_use_id|tool_id)":\s*"([^"]+)"`)
			key := regexp.MustCompile(`^(ws_|ci_|srvtoolu_)?3n56a6b[2-7a-z]{4}2b$`)
			keys := map[string]string{}
			for i := range ran {
				was, now := id.FindAllStringSubmatch(string(ran[i]), -1), id.FindAllStringSubmatch(string(back[i]), -1)
				is.Equal(t, len(was), len(now))
				text := string(back[i])
				for j := range was {
					is.True(t, key.MatchString(now[j][2]), now[j][2])
					if known, ok := keys[was[j][2]]; ok {
						is.Equal(t, known, now[j][2])
					}
					keys[was[j][2]] = now[j][2]
					text = strings.Replace(text, `"`+now[j][2]+`"`, `"`+was[j][2]+`"`, 1)
				}
				is.True(t, same(ran[i], []byte(text)), "changed: "+string(back[i]))
			}
			seen := map[string]bool{}
			for _, k := range keys {
				is.True(t, !seen[k], "two of the provider's IDs got one record key")
				seen[k] = true
			}
		})
	}

	t.Run("a call of a provider's tool that the app runs comes back in the provider's form with the record key, and its result after it", func(t *testing.T) {
		for _, name := range []string{"plain", "kinds", "item"} {
			_, sent := rebuilt(t, name, "gpt-6-luna", toolShell, "openai-shell")
			// After the instructions and what the person said.
			sent = sent[2:]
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
			var result struct {
				Type      string
				ToolUseID string `json:"tool_use_id"`
			}
			is.NotError(t, json.Unmarshal(sent[len(sent)-2], &use))
			is.NotError(t, json.Unmarshal(sent[len(sent)-1], &result))
			is.Equal(t, "tool_use", use.Type)
			is.Equal(t, "bash", use.Name)
			is.True(t, strings.HasPrefix(use.ID, "3n56a6b"))
			is.Equal(t, "tool_result", result.Type)
			is.Equal(t, use.ID, result.ToolUseID)
		}
	})

	t.Run("a signature that is longer than a record's text goes into a blob and comes back whole", func(t *testing.T) {
		body, err := os.ReadFile("testdata/google-search.json")
		is.NotError(t, err)
		long := strings.Repeat("s", maxText+1)
		body = []byte(strings.Replace(string(body), "made-up-thoughtsignature-2", long, 1))
		r, err := parseGoogle(body)
		is.NotError(t, err)
		offered, err := app("gemini-helium", toolSearch, newScenario(toolSearch, "MADEUPNONCE1", 1, false))
		is.NotError(t, err)

		for _, name := range []string{"plain", "kinds", "item"} {
			conv, err := newConversation(t.TempDir(), candidates[name], "candidates")
			is.NotError(t, err)
			is.NotError(t, conv.say("Hello."))
			is.NotError(t, conv.offered(google, []function{readPage}, offered.BuiltIn, declared(google, offer{Functions: []function{readPage}}, offered)))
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
				// Each form is what it says it is.
				calls := regexp.MustCompile(`"(function_call|tool_use|functionCall|tool_calls)"`)
				is.True(t, calls.MatchString(string(function)), second+": no function call")
				is.True(t, !calls.MatchString(string(text)), second+": a function call in the text form")
				is.True(t, !calls.MatchString(string(leftOut)), second+": a function call though left out")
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
