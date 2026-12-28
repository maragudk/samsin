//go:build testnet

package space_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"hegel.dev/go/hegel"
	"maragu.dev/is"

	"maragu.dev/samsin/llm"
	"maragu.dev/samsin/pdstest"
	"maragu.dev/samsin/space"
)

var (
	anvil = llm.Info{Name: "anvil-1", DisplayName: "Anvil", Provider: "acme"}
	tools = []llm.Tool{{Name: "drop", Description: "Drop it.", Schema: `{ "type":"object" }`}, {Name: "ring", Schema: `{}`}}
)

func text(s string) *llm.Content { return &llm.Content{Text: s} }

func logIn(t *testing.T, a pdstest.Account) *space.Account {
	t.Helper()
	account, err := space.LogIn(t.Context(), space.LogInOptions{Host: a.Host, Handle: a.Handle, Password: a.Password, Log: slog.New(slog.DiscardHandler)})
	is.NotError(t, err)
	return account
}

func newSpace(t *testing.T) (pdstest.Account, *space.Space) {
	t.Helper()
	a := pdstest.NewAccount(t)
	s, err := logIn(t, a).CreateSpace(t.Context())
	is.NotError(t, err)
	is.NotError(t, s.CreateAssistant(t.Context(), "Pip"))
	is.NotError(t, s.CreatePersona(t.Context(), "Robin"))
	return a, s
}

func newConversation(t *testing.T) (pdstest.Account, *space.Space, *space.Conversation) {
	t.Helper()
	a, s := newSpace(t)
	c, err := s.StartConversation(t.Context(), "")
	is.NotError(t, err)
	return a, s, c
}

func count(t *testing.T, a pdstest.Account, collection string) int {
	t.Helper()
	n := 0
	for _, r := range a.Records(t, a.Space(t)) {
		if r.Collection == collection {
			n++
		}
	}
	return n
}

// writeRaw writes a record as another app would, without samsin's checks, and returns its key.
func writeRaw(t *testing.T, a pdstest.Account, collection string, record map[string]any) string {
	t.Helper()
	status, body := pdstest.Post(t, a.Token, "com.atproto.space.createRecord", map[string]any{
		"space": a.Space(t), "repo": a.DID, "collection": collection, "record": record,
	})
	is.Equal(t, http.StatusOK, status, string(body))
	var res struct{ URI string }
	is.NotError(t, json.Unmarshal(body, &res))
	return res.URI[strings.LastIndex(res.URI, "/")+1:]
}

// lastPart as it is in the Space.
func lastPart(t *testing.T, c *space.Conversation) (space.Record, map[string]any) {
	t.Helper()
	records, err := c.Records(t.Context())
	is.NotError(t, err)
	last := records[len(records)-1]
	var value map[string]any
	is.NotError(t, json.Unmarshal(last.Value, &value))
	return last, value
}

func TestLogIn(t *testing.T) {
	t.Run("fails with the wrong password", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		_, err := space.LogIn(t.Context(), space.LogInOptions{Host: a.Host, Handle: a.Handle, Password: "password1", Log: slog.New(slog.DiscardHandler)})
		is.True(t, err != nil)
	})

	t.Run("needs no log", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		_, err := space.LogIn(t.Context(), space.LogInOptions{Host: a.Host, Handle: a.Handle, Password: a.Password})
		is.NotError(t, err)
	})

	t.Run("logs requests without credentials", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		var b strings.Builder
		log := slog.New(slog.NewTextHandler(&b, &slog.HandlerOptions{Level: slog.LevelDebug}))
		account, err := space.LogIn(t.Context(), space.LogInOptions{Host: a.Host, Handle: a.Handle, Password: a.Password, Log: log})
		is.NotError(t, err)
		_, err = account.Spaces(t.Context())
		is.NotError(t, err)
		is.True(t, strings.Contains(b.String(), "com.atproto.space.listSpaces"), b.String())
		is.True(t, !strings.Contains(b.String(), a.Password), b.String())
		is.True(t, !strings.Contains(b.String(), "eyJ"), b.String()) // How a token starts.
	})
}

func TestAccount_Spaces(t *testing.T) {
	t.Run("finds the Spaces with their names", func(t *testing.T) {
		a, s := newSpace(t)
		_, err := logIn(t, a).CreateSpace(t.Context())
		is.NotError(t, err)

		spaces, err := logIn(t, a).Spaces(t.Context())
		is.NotError(t, err)
		is.Equal(t, 2, len(spaces))
		i := slices.IndexFunc(spaces, func(other *space.Space) bool { return other.Address == s.Address })
		is.Equal(t, "Pip", spaces[i].AssistantName)
		is.Equal(t, "Robin", spaces[i].PersonName)
		is.Equal(t, "", spaces[1-i].AssistantName)
	})
}

func TestSpace_CreateAssistant(t *testing.T) {
	t.Run("refuses a name that is longer than the Lexicon allows, and writes nothing", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		s, err := logIn(t, a).CreateSpace(t.Context())
		is.NotError(t, err)
		is.True(t, s.CreateAssistant(t.Context(), strings.Repeat("a", 65)) != nil)
		is.Equal(t, 0, len(a.Records(t, s.Address)))
	})
}

func TestConversation_AppendAnswer(t *testing.T) {
	t.Run("writes one record for a model and one for a tool set, however often they are used", func(t *testing.T) {
		a, s, c := newConversation(t)
		for range 2 {
			_, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
			is.NotError(t, err)
		}
		again, err := logIn(t, a).Spaces(t.Context())
		is.NotError(t, err)
		c, err = again[0].OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		_, err = c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
		is.NotError(t, err)
		is.Equal(t, 1, count(t, a, "org.samsin.alpha.model"))
		is.Equal(t, 1, count(t, a, "org.samsin.alpha.tools"))
		is.Equal(t, s.Address, again[0].Address)
	})

	t.Run("writes another record for a model or a tool set that differs", func(t *testing.T) {
		a, _, c := newConversation(t)
		renamed, other := anvil, slices.Clone(tools)
		renamed.DisplayName = "Anvil, the first"
		other[0].Schema = `{"type":"object"}`
		reversed := []llm.Tool{tools[1], tools[0]}
		for _, m := range []llm.Info{anvil, renamed} {
			for _, set := range [][]llm.Tool{tools, other, reversed} {
				_, err := c.AppendAnswer(t.Context(), m, set, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
				is.NotError(t, err)
			}
		}
		is.Equal(t, 2, count(t, a, "org.samsin.alpha.model"))
		is.Equal(t, 3, count(t, a, "org.samsin.alpha.tools"))
	})

	t.Run("holds a schema that is too long for the record in a blob, and finds that set again", func(t *testing.T) {
		a, _, c := newConversation(t)
		long := []llm.Tool{{Name: "drop", Schema: `{"description":"` + strings.Repeat("d", 20480) + `"}`}}
		for range 2 {
			_, err := c.AppendAnswer(t.Context(), anvil, long, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
			is.NotError(t, err)
		}
		is.Equal(t, 1, count(t, a, "org.samsin.alpha.tools"))
	})

	t.Run("names no tool set when no tools were offered", func(t *testing.T) {
		a, _, c := newConversation(t)
		_, err := c.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
		is.NotError(t, err)
		_, value := lastPart(t, c)
		is.True(t, value["tools"] == nil)
		is.Equal(t, 0, count(t, a, "org.samsin.alpha.tools"))
	})

	t.Run("writes nothing of an answer with a piece that breaks a rule", func(t *testing.T) {
		for name, piece := range map[string]llm.Piece{
			"a thought with neither text nor opaque data": {Kind: llm.Thought},
			"a tool name longer than the Lexicon allows":  {Kind: llm.ToolCall, Tool: strings.Repeat("n", 257), Clear: text(`{}`)},
			"a tool call without a name":                  {Kind: llm.ToolCall, Clear: text(`{}`)},
			"a kind that no model makes":                  {Kind: llm.ToolResult, Clear: text("42")},
		} {
			t.Run(name, func(t *testing.T) {
				a, _, c := newConversation(t)
				_, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}, piece})
				is.True(t, err != nil)
				is.Equal(t, 0, len(c.Parts()))
				is.Equal(t, 0, count(t, a, "org.samsin.alpha.conversation.part"))
			})
		}
	})

	t.Run("refuses a tool call when no tools were offered", func(t *testing.T) {
		_, _, c := newConversation(t)
		_, err := c.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.ToolCall, Tool: "drop", Clear: text(`{}`)}})
		is.True(t, err != nil)
	})

	t.Run("holds text in the record up to the limit, and in a blob over it", func(t *testing.T) {
		_, _, c := newConversation(t)
		// Two bytes a letter, so that the limit is in bytes.
		for _, test := range []struct{ text, opaque, form string }{
			{strings.Repeat("ø", 10240), strings.Repeat("å", 10240), "org.samsin.alpha.defs#text"},
			{strings.Repeat("ø", 10240) + "!", strings.Repeat("å", 10240) + "!", "org.samsin.alpha.defs#blob"},
		} {
			parts, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Message, Clear: text(test.text), Opaque: test.opaque}})
			is.NotError(t, err)
			is.Equal(t, test.text, parts[0].Clear.Text)
			is.Equal(t, test.opaque, parts[0].Opaque)
			_, value := lastPart(t, c)
			is.Equal(t, test.form, value["clearContent"].(map[string]any)["$type"].(string))
			is.Equal(t, test.form, value["opaqueContent"].(map[string]any)["$type"].(string))
		}
	})
}

// blobForms in the record of a part or a tool set, each with what it says of its blob, wherever they are in it.
func blobForms(value any) []map[string]any {
	var forms []map[string]any
	switch v := value.(type) {
	case map[string]any:
		if v["$type"] == "org.samsin.alpha.defs#blob" {
			return []map[string]any{v}
		}
		for _, name := range slices.Sorted(maps.Keys(v)) {
			forms = append(forms, blobForms(v[name])...)
		}
	case []any:
		for _, item := range v {
			forms = append(forms, blobForms(item)...)
		}
	}
	return forms
}

// types that the last part gives each of its blobs: the record's own, and the one inside the blob.
func types(t *testing.T, c *space.Conversation) string {
	t.Helper()
	_, value := lastPart(t, c)
	var types []string
	for _, form := range blobForms(value) {
		types = append(types, fmt.Sprintf("%v, inside %v", form["mimeType"], form["blob"].(map[string]any)["mimeType"]))
	}
	return strings.Join(types, "; ")
}

// The PDS can give a long text the type of a file, and refuses a record that says otherwise of the blob itself.
func TestLongText(t *testing.T) {
	accept := func([]llm.Part) error { return nil }
	long := "BMW makes cars. " + strings.Repeat("W", 20480)

	t.Run("can be the same in every place of a conversation, in one blob with one type at the PDS", func(t *testing.T) {
		a, s, c := newConversation(t)
		_, err := c.AppendByPerson(t.Context(), accept, *text(long))
		is.NotError(t, err)
		parts, err := c.AppendAnswer(t.Context(), anvil, []llm.Tool{{Name: "drop", Schema: long}}, []llm.Piece{
			{Kind: llm.Thought, Clear: text(long), Opaque: long},
			{Kind: llm.Message, Clear: text(long), Opaque: long},
			{Kind: llm.ToolCall, Tool: "drop", Clear: text(long), Opaque: long},
		})
		is.NotError(t, err)
		is.Equal(t, "application/json, inside image/bmp; application/octet-stream, inside image/bmp", types(t, c))
		_, err = c.AppendResult(t.Context(), parts[2].Key, long, false)
		is.NotError(t, err)
		is.Equal(t, "text/plain, inside image/bmp", types(t, c))

		spaces, err := logIn(t, a).Spaces(t.Context())
		is.NotError(t, err)
		reopened, err := spaces[0].OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, 5, len(reopened.Parts()))
		for i, p := range reopened.Parts() {
			is.True(t, p.Clear.File == nil && p.Clear.Text == long, fmt.Sprint(i))
			is.Equal(t, i >= 1 && i <= 3, p.Opaque == long)
		}
		is.Equal(t, s.Address, spaces[0].Address)
	})

	t.Run("can be the same in clear and opaque content, when the PDS takes each for what it is sent as", func(t *testing.T) {
		_, _, c := newConversation(t)
		same := strings.Repeat("s", 20481)
		_, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Message, Clear: text(same), Opaque: same}})
		is.NotError(t, err)
		is.Equal(t, "text/plain, inside text/plain; application/octet-stream, inside text/plain", types(t, c))
	})

	t.Run("does not make a text of an image within a thought", func(t *testing.T) {
		_, s, c := newConversation(t)
		clock, err := os.ReadFile("../standin/demo/clock.png")
		is.NotError(t, err)
		_, err = c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Thought, Clear: &llm.Content{File: &llm.File{MIMEType: "image/png", Data: clock}}}})
		is.NotError(t, err)
		reopened, err := s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, "image/png", reopened.Parts()[0].Clear.File.MIMEType)
		is.Equal(t, string(clock), string(reopened.Parts()[0].Clear.File.Data))
	})
}

// If the same bytes were uploaded before, as another type, and no record names them yet, the PDS keeps that type, and
// answers the second upload with the new one.
func TestBytesUploadedBeforeAsAnotherType(t *testing.T) {
	accept := func([]llm.Part) error { return nil }
	long := func(word string) string { return strings.Repeat(word+" ", 6000) }

	t.Run("are named as the type that the PDS has", func(t *testing.T) {
		a, s, c := newConversation(t)
		a.Upload(t, []byte(long("hello")), "application/json")
		is.Equal(t, "text/plain", a.Upload(t, []byte(long("hello")), "text/plain")["mimeType"].(string))
		_, err := c.AppendByPerson(t.Context(), accept, *text(long("hello")))
		is.NotError(t, err)
		is.Equal(t, "text/plain, inside application/json", types(t, c))
		reopened, err := s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, long("hello"), reopened.Parts()[0].Clear.Text)
	})

	t.Run("are told apart from the other blobs of the same answer", func(t *testing.T) {
		a, s, c := newConversation(t)
		a.Upload(t, []byte(long("two")), "text/markdown")
		a.Upload(t, []byte(long("three")), "application/json")
		a.Upload(t, []byte(long("five")), "text/markdown")
		words := []string{"one", "two", "three", "four", "five"}
		var pieces []llm.Piece
		for _, word := range words {
			pieces = append(pieces, llm.Piece{Kind: llm.Message, Clear: text(long(word))})
		}
		_, err := c.AppendAnswer(t.Context(), anvil, nil, pieces)
		is.NotError(t, err)

		records, err := c.Records(t.Context())
		is.NotError(t, err)
		is.Equal(t, 6, len(records))
		for i, inside := range []string{"text/plain", "text/markdown", "application/json", "text/plain", "text/markdown"} {
			var value map[string]any
			is.NotError(t, json.Unmarshal(records[i+1].Value, &value))
			form := blobForms(value)[0]
			is.Equal(t, "text/plain", form["mimeType"].(string))
			is.Equal(t, inside, form["blob"].(map[string]any)["mimeType"].(string))
		}
		reopened, err := s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, 1, reopened.Ends)
		for i, p := range reopened.Parts() {
			is.Equal(t, long(words[i]), p.Clear.Text)
		}
	})

	t.Run("can be a tool's schema, and that set is found again", func(t *testing.T) {
		a, _, c := newConversation(t)
		set := []llm.Tool{{Name: "drop", Schema: long("schema")}}
		a.Upload(t, []byte(long("schema")), "text/markdown")
		for range 2 {
			_, err := c.AppendAnswer(t.Context(), anvil, set, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
			is.NotError(t, err)
			spaces, err := logIn(t, a).Spaces(t.Context())
			is.NotError(t, err)
			c, err = spaces[0].OpenConversation(t.Context(), c.Key)
			is.NotError(t, err)
		}
		var sets []string
		for _, r := range a.Records(t, a.Space(t)) {
			if r.Collection == "org.samsin.alpha.tools" {
				sets = append(sets, string(r.Value))
			}
		}
		is.Equal(t, 1, len(sets))
		is.True(t, strings.Contains(sets[0], `"mimeType":"application/json"`) && strings.Contains(sets[0], `"mimeType":"text/markdown"`), sets[0])
	})
}

// Records by another app, which can say something else of a blob than this program would.
func TestTheTypeOfABlob(t *testing.T) {
	long := strings.Repeat("W", 20480)
	clock, err := os.ReadFile("../standin/demo/clock.png")
	is.NotError(t, err)

	for _, test := range []struct {
		name     string
		kind     string
		data     string
		uploaded string
		beside   string
		want     string // The type of the file, or empty for text.
	}{
		{"is the one the record gives, for text", "message", "BMW. " + long, "text/plain", "text/plain", ""},
		{"is the one the record gives, for a thought", "thought", "BMW. " + long, "text/plain", "text/plain", ""},
		{"is the one the record gives, for a file", "message", "Hello. " + long, "text/plain", "text/csv", "text/csv"},
		{"is the one the record gives, for a thought that is a drawing", "thought", "<svg/>" + long, "text/plain", "image/svg+xml", "image/svg+xml"},
		{"can have parameters, and be in another case", "message", "BMW. " + long, "text/plain", "Text/Plain; charset=utf-8", ""},
		{"is in lower case and without parameters, for a file", "message", string(clock), "image/png", "Image/PNG; name=clock", "image/png"},
		{"is as the record gives it if it is no type", "message", string(clock), "image/png", "A clock", "A clock"},
		{"is no text if the bytes are not", "message", "\xff" + long, "text/plain", "text/plain", "text/plain"},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, s, c := newConversation(t)
			_, err := c.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.Message, Clear: text("Here:")}})
			is.NotError(t, err)
			before, value := lastPart(t, c)
			form := map[string]any{"$type": "org.samsin.alpha.defs#blob", "blob": a.Upload(t, []byte(test.data), test.uploaded), "mimeType": test.beside}
			value["parent"] = map[string]any{"uri": before.URI, "cid": before.CID}
			value["kind"] = map[string]any{"$type": "org.samsin.alpha.conversation.part#" + test.kind}
			value["clearContent"] = form
			writeRaw(t, a, "org.samsin.alpha.conversation.part", value)

			c, err = s.OpenConversation(t.Context(), c.Key)
			is.NotError(t, err)
			clear := c.Parts()[1].Clear
			if test.want == "" {
				is.True(t, clear.File == nil && clear.Text == test.data)
				return
			}
			is.True(t, clear.File != nil, "it was read as text")
			is.Equal(t, test.want, clear.File.MIMEType)
			is.True(t, string(clear.File.Data) == test.data)
		})
	}
}

// Records by another app that leave out what the Lexicon requires of a content, or have nothing in it.
func TestContentThatIsNotValid(t *testing.T) {
	inBlob := func(change func(form map[string]any)) func(*testing.T, pdstest.Account) map[string]any {
		return func(t *testing.T, a pdstest.Account) map[string]any {
			form := map[string]any{"$type": "org.samsin.alpha.defs#blob", "blob": a.Upload(t, []byte("Hello."), "text/plain"), "mimeType": "text/plain"}
			change(form)
			return form
		}
	}
	withoutType := func(form map[string]any) { delete(form, "mimeType") }
	withEmptyType := func(form map[string]any) { form["mimeType"] = "" }

	for _, form := range []struct {
		name string
		make func(*testing.T, pdstest.Account) map[string]any
	}{
		{"a blob without a type beside it", inBlob(withoutType)},
		{"a blob with an empty type beside it", inBlob(withEmptyType)},
		{"a blob form without a blob", inBlob(func(form map[string]any) { delete(form, "blob") })},
		{"a text form without a text", func(*testing.T, pdstest.Account) map[string]any {
			return map[string]any{"$type": "org.samsin.alpha.defs#text"}
		}},
	} {
		for _, place := range []struct{ name, kind, field string }{
			{"the clear content of a message", "org.samsin.alpha.conversation.part#message", "clearContent"},
			{"the clear content of a thought", "org.samsin.alpha.conversation.part#thought", "clearContent"},
			{"the clear content of a tool call", "org.samsin.alpha.conversation.part#toolCall", "clearContent"},
			{"the opaque content of a message", "org.samsin.alpha.conversation.part#message", "opaqueContent"},
			{"the opaque content of a kind that is not known", "com.example.dance", "opaqueContent"},
		} {
			t.Run(form.name+" stops only its own conversation, in "+place.name, func(t *testing.T) {
				a, s, c := newConversation(t)
				other, err := s.StartConversation(t.Context(), "")
				is.NotError(t, err)
				for _, c := range []*space.Conversation{c, other} {
					_, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Message, Clear: text("Here:")}})
					is.NotError(t, err)
				}
				before, value := lastPart(t, c)
				value["parent"] = map[string]any{"uri": before.URI, "cid": before.CID}
				value["kind"] = map[string]any{"$type": place.kind, "name": "drop"}
				value[place.field] = form.make(t, a)
				key := writeRaw(t, a, "org.samsin.alpha.conversation.part", value)

				_, err = s.OpenConversation(t.Context(), c.Key)
				is.True(t, err != nil && strings.Contains(err.Error(), key) && strings.Contains(err.Error(), "the Lexicon requires"), fmt.Sprint(err))
				_, err = s.OpenConversation(t.Context(), other.Key)
				is.NotError(t, err)
				conversations, err := s.Conversations(t.Context())
				is.NotError(t, err)
				is.Equal(t, 2, len(conversations))
			})
		}
	}

	t.Run("a tool set with such a schema is not used again, and stops no conversation", func(t *testing.T) {
		long := []llm.Tool{{Name: "drop", Schema: strings.Repeat("d", 20481)}}
		for name, change := range map[string]func(map[string]any){"without a type": withoutType, "with an empty type": withEmptyType} {
			t.Run(name, func(t *testing.T) {
				a, s, c := newConversation(t)
				schema := map[string]any{"$type": "org.samsin.alpha.defs#blob", "blob": a.Upload(t, []byte(long[0].Schema), "application/json"), "mimeType": "application/json"}
				change(schema)
				key := writeRaw(t, a, "org.samsin.alpha.tools", map[string]any{
					"$type": "org.samsin.alpha.tools", "createdAt": "2026-12-21T09:31:00.000Z",
					"tools": []any{map[string]any{"name": "drop", "schema": schema}},
				})
				for range 2 {
					_, err := c.AppendAnswer(t.Context(), anvil, long, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
					is.NotError(t, err)
				}
				is.Equal(t, 2, count(t, a, "org.samsin.alpha.tools"))

				last, value := lastPart(t, c)
				set := value["tools"].(map[string]any)
				uri := set["uri"].(string)
				is.True(t, !strings.HasSuffix(uri, "/"+key), "the set that is not valid was used")
				records := a.Records(t, a.Space(t))
				i := slices.IndexFunc(records, func(r pdstest.Record) bool { return r.RKey == key })
				value["tools"] = map[string]any{"uri": uri[:strings.LastIndex(uri, "/")+1] + key, "cid": records[i].CID}
				value["parent"] = map[string]any{"uri": last.URI, "cid": last.CID}
				writeRaw(t, a, "org.samsin.alpha.conversation.part", value)
				reopened, err := s.OpenConversation(t.Context(), c.Key)
				is.NotError(t, err)
				is.Equal(t, 3, len(reopened.Parts()))
			})
		}
	})
}

func TestConversation_AppendByPerson(t *testing.T) {
	accept := func([]llm.Part) error { return nil }

	t.Run("keeps the type that a file is given, whatever the PDS makes of the bytes", func(t *testing.T) {
		_, _, c := newConversation(t)
		clock, err := os.ReadFile("../standin/demo/clock.png")
		is.NotError(t, err)
		parts, err := c.AppendByPerson(t.Context(), accept, llm.Content{File: &llm.File{MIMEType: "image/x-clock", Data: clock}})
		is.NotError(t, err)
		is.Equal(t, "image/x-clock", parts[0].Clear.File.MIMEType)
		is.Equal(t, "image/x-clock, inside image/png", types(t, c))
	})

	t.Run("keeps the name of a file, also of one that is text, and gives none to a long text", func(t *testing.T) {
		_, s, c := newConversation(t)
		_, err := c.AppendByPerson(t.Context(), accept,
			llm.Content{Name: "My cl\u00f6ck.png", File: &llm.File{MIMEType: "image/png", Data: []byte("tick")}},
			llm.Content{Name: "notes.txt", File: &llm.File{MIMEType: "text/plain", Data: []byte("tock")}},
			llm.Content{File: &llm.File{MIMEType: "image/png", Data: []byte("cuckoo")}},
			llm.Content{Text: strings.Repeat("W", 20481)})
		is.NotError(t, err)
		reopened, err := s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		for _, c := range []*space.Conversation{c, reopened} {
			var names []string
			for _, p := range c.Parts() {
				names = append(names, p.Clear.Name)
			}
			is.EqualSlice(t, []string{"My cl\u00f6ck.png", "notes.txt", "", ""}, names)
			is.Equal(t, "tock", c.Parts()[1].Clear.Text)
		}

		// What was read can be written into another conversation, and is the same there.
		other, err := s.StartConversation(t.Context(), "")
		is.NotError(t, err)
		for _, p := range reopened.Parts() {
			copies, err := other.AppendByPerson(t.Context(), accept, *p.Clear)
			is.NotError(t, err)
			is.True(t, reflect.DeepEqual(p.Clear, copies[0].Clear), p.Clear.Name)
		}
		_, err = other.AppendByPerson(t.Context(), accept, llm.Content{Name: "notes.txt", Text: "\xe6"})
		is.True(t, errors.Is(err, space.ErrUnstorable), fmt.Sprint(err))

		records, err := c.Records(t.Context())
		is.NotError(t, err)
		for i, want := range []any{"My cl\u00f6ck.png", "notes.txt", nil, nil} {
			var value map[string]any
			is.NotError(t, json.Unmarshal(records[i+1].Value, &value))
			name, isThere := blobForms(value)[0]["name"]
			is.Equal(t, want, name)
			is.Equal(t, want != nil, isThere)
		}
	})

	t.Run("refuses a name that has a path or is too long, and writes nothing", func(t *testing.T) {
		a, _, c := newConversation(t)
		for _, name := range []string{"photos/clock.png", `photos\clock.png`, strings.Repeat("x", 256)} {
			_, err := c.AppendByPerson(t.Context(), accept, llm.Content{Name: name, File: &llm.File{MIMEType: "image/png", Data: []byte("tick")}})
			is.True(t, err != nil, name)
		}
		is.Equal(t, 0, count(t, a, "org.samsin.alpha.conversation.part"))
	})

	t.Run("refuses a file without a type, and writes nothing", func(t *testing.T) {
		a, _, c := newConversation(t)
		_, err := c.AppendByPerson(t.Context(), accept, llm.Content{File: &llm.File{Data: []byte("What am I?")}})
		is.True(t, errors.Is(err, space.ErrUnstorable), fmt.Sprint(err))
		is.Equal(t, 0, count(t, a, "org.samsin.alpha.conversation.part"))
	})

	t.Run("refuses a file that is larger than the PDS allows, and writes nothing", func(t *testing.T) {
		a, _, c := newConversation(t)
		_, err := c.AppendByPerson(t.Context(), accept, llm.Content{File: &llm.File{MIMEType: "video/mp4", Data: make([]byte, 5*1024*1024+1)}})
		is.True(t, errors.Is(err, space.ErrUnstorable), fmt.Sprint(err))
		is.Equal(t, 0, count(t, a, "org.samsin.alpha.conversation.part"))
	})

	t.Run("writes nothing when the content is not accepted", func(t *testing.T) {
		a, _, c := newConversation(t)
		no := errors.New("no")
		_, err := c.AppendByPerson(t.Context(), func([]llm.Part) error { return no }, *text("Hello."))
		is.Error(t, no, err)
		is.Equal(t, 0, len(c.Parts()))
		is.Equal(t, 0, count(t, a, "org.samsin.alpha.conversation.part"))
	})
}

func TestConversation_AppendResult(t *testing.T) {
	t.Run("refuses text that is not UTF-8", func(t *testing.T) {
		_, _, c := newConversation(t)
		parts, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.ToolCall, Tool: "drop", Clear: text(`{}`)}})
		is.NotError(t, err)
		_, err = c.AppendResult(t.Context(), parts[0].Key, "\xe6", false)
		is.True(t, errors.Is(err, space.ErrUnstorable))
	})
}

// A text has no name by the Lexicon, so what another app puts there under that word is its own business.
func TestTextWithANameOfAnotherKind(t *testing.T) {
	a, s, c := newConversation(t)
	_, err := c.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
	is.NotError(t, err)
	before, value := lastPart(t, c)
	value["parent"] = map[string]any{"uri": before.URI, "cid": before.CID}
	value["clearContent"] = map[string]any{"$type": "org.samsin.alpha.defs#text", "text": "Clong.", "name": 42}
	writeRaw(t, a, "org.samsin.alpha.conversation.part", value)
	reopened, err := s.OpenConversation(t.Context(), c.Key)
	is.NotError(t, err)
	is.True(t, reflect.DeepEqual(text("Clong."), reopened.Parts()[1].Clear))
	conversations, err := s.Conversations(t.Context())
	is.NotError(t, err)
	is.Equal(t, "Clang.", conversations[0].Start)

	value["clearContent"] = map[string]any{"$type": "org.samsin.alpha.defs#blob", "blob": a.Upload(t, []byte("Clong."), "text/plain"), "mimeType": "text/plain", "name": 42}
	writeRaw(t, a, "org.samsin.alpha.conversation.part", value)
	_, err = s.OpenConversation(t.Context(), c.Key)
	is.True(t, err != nil && strings.Contains(err.Error(), "the name of the blob is not a text"), fmt.Sprint(err))
}

// The connection to the PDS can break after a write was sent, and then the program is not told what became of it.
func TestBrokenConnection(t *testing.T) {
	clang := []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}, {Kind: llm.Message, Clear: text("Clong.")}}

	// setup returns a conversation through a proxy to the PDS, which hands each request to the hook that is set.
	setup := func(t *testing.T) (pdstest.Account, *space.Space, *space.Conversation, *func(w http.ResponseWriter, req *http.Request, forward http.Handler)) {
		t.Helper()
		a := pdstest.NewAccount(t)
		target, err := url.Parse(a.Host)
		is.NotError(t, err)
		var hook func(w http.ResponseWriter, req *http.Request, forward http.Handler)
		forward := httputil.NewSingleHostReverseProxy(target)
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if hook == nil {
				forward.ServeHTTP(w, req)
				return
			}
			hook(w, req, forward)
		}))
		t.Cleanup(proxy.Close)
		through := a
		through.Host = proxy.URL
		s, err := logIn(t, through).CreateSpace(t.Context())
		is.NotError(t, err)
		is.NotError(t, s.CreateAssistant(t.Context(), "Pip"))
		c, err := s.StartConversation(t.Context(), "")
		is.NotError(t, err)
		// The model's record is there already, so the next write is the one of the parts.
		_, err = c.AppendAnswer(t.Context(), anvil, nil, clang[:1])
		is.NotError(t, err)
		return a, s, c, &hook
	}
	isWrite := func(req *http.Request) bool { return strings.HasSuffix(req.URL.Path, "applyWrites") }

	t.Run("a write that was stored counts, though the answer to it was lost", func(t *testing.T) {
		_, s, c, hook := setup(t)
		*hook = func(w http.ResponseWriter, req *http.Request, forward http.Handler) {
			if isWrite(req) {
				forward.ServeHTTP(httptest.NewRecorder(), req)
				panic(http.ErrAbortHandler)
			}
			forward.ServeHTTP(w, req)
		}
		_, err := c.AppendAnswer(t.Context(), anvil, nil, clang)
		is.NotError(t, err)
		*hook = nil
		_, err = c.AppendAnswer(t.Context(), anvil, nil, clang)
		is.NotError(t, err)
		c, err = s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, 5, len(c.Parts()))
		is.Equal(t, 1, c.Ends)
	})

	t.Run("a write that never arrived is an error, and can be made again", func(t *testing.T) {
		_, s, c, hook := setup(t)
		*hook = func(w http.ResponseWriter, req *http.Request, forward http.Handler) {
			if isWrite(req) {
				panic(http.ErrAbortHandler)
			}
			forward.ServeHTTP(w, req)
		}
		_, err := c.AppendAnswer(t.Context(), anvil, nil, clang)
		is.True(t, err != nil)
		*hook = nil
		_, err = c.AppendAnswer(t.Context(), anvil, nil, clang)
		is.NotError(t, err)
		c, err = s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, 3, len(c.Parts()))
		is.Equal(t, 1, c.Ends)
	})

	t.Run("nothing more is written while it is not known, so that no branch starts", func(t *testing.T) {
		_, s, c, hook := setup(t)
		broken := false
		*hook = func(w http.ResponseWriter, req *http.Request, forward http.Handler) {
			if isWrite(req) {
				broken = true
				forward.ServeHTTP(httptest.NewRecorder(), req)
			}
			if broken {
				panic(http.ErrAbortHandler)
			}
			forward.ServeHTTP(w, req)
		}
		_, err := c.AppendAnswer(t.Context(), anvil, nil, clang)
		is.True(t, err != nil)
		*hook = nil
		_, err = c.AppendAnswer(t.Context(), anvil, nil, clang)
		is.True(t, err != nil)
		c, err = s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, 3, len(c.Parts()))
		_, err = c.AppendAnswer(t.Context(), anvil, nil, clang)
		is.NotError(t, err)
		c, err = s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, 5, len(c.Parts()))
		is.Equal(t, 1, c.Ends)
	})
}

func TestConversation_OpenCalls(t *testing.T) {
	t.Run("are the calls at the end that have no result, also after the conversation is opened again", func(t *testing.T) {
		_, s, c := newConversation(t)
		parts, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{
			{Kind: llm.ToolCall, Tool: "drop", Clear: text(`{}`)}, {Kind: llm.ToolCall, Tool: "ring", Clear: text(`{}`)},
		})
		is.NotError(t, err)
		is.Equal(t, 2, len(c.OpenCalls()))
		_, err = c.AppendResult(t.Context(), parts[0].Key, "Ouch.", false)
		is.NotError(t, err)

		c, err = s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, 1, len(c.OpenCalls()))
		is.Equal(t, parts[1].Key, c.OpenCalls()[0].Key)

		result, err := c.AppendResult(t.Context(), parts[1].Key, "", true)
		is.NotError(t, err)
		is.Equal(t, "ring", result.Tool)
		is.Equal(t, 0, len(c.OpenCalls()))
	})

	t.Run("are found wherever they are in the answer", func(t *testing.T) {
		_, _, c := newConversation(t)
		parts, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{
			{Kind: llm.ToolCall, Tool: "drop", Clear: text(`{}`)}, {Kind: llm.Thought, Clear: text("And then?")},
			{Kind: llm.ToolCall, Tool: "ring", Clear: text(`{}`)}, {Kind: llm.Message, Clear: text("Watch out.")},
		})
		is.NotError(t, err)
		is.Equal(t, 2, len(c.OpenCalls()))
		for i, call := range c.OpenCalls() {
			is.Equal(t, parts[2*i].Key, call.Key)
			_, err = c.AppendResult(t.Context(), call.Key, "Clang.", false)
			is.NotError(t, err)
		}
		is.Equal(t, 0, len(c.OpenCalls()))
	})

	t.Run("cannot be answered under another key", func(t *testing.T) {
		_, _, c := newConversation(t)
		_, err := c.AppendResult(t.Context(), "3n56a424bc22b", "Ouch.", false)
		is.True(t, err != nil)
	})
}

func TestSpace_OpenConversation(t *testing.T) {
	t.Run("fails for a conversation that is not there", func(t *testing.T) {
		_, s := newSpace(t)
		_, err := s.OpenConversation(t.Context(), "3n56a424bc22b")
		is.True(t, err != nil)
	})

	t.Run("goes on with the branch written last, and says that there are more", func(t *testing.T) {
		a, s, c := newConversation(t)
		_, err := c.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.Message, Clear: text("one")}, {Kind: llm.Message, Clear: text("two")}})
		is.NotError(t, err)
		_, two := lastPart(t, c)
		two["clearContent"] = map[string]any{"$type": "org.samsin.alpha.defs#text", "text": "another two"}
		writeRaw(t, a, "org.samsin.alpha.conversation.part", two)

		c, err = s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, 2, c.Ends)
		is.Equal(t, 2, len(c.Parts()))
		is.Equal(t, "another two", c.Parts()[1].Clear.Text)
	})

	t.Run("keeps a part of a kind it does not know in its place", func(t *testing.T) {
		a, s, c := newConversation(t)
		_, err := c.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.Message, Clear: text("one")}})
		is.NotError(t, err)
		one, value := lastPart(t, c)
		value["parent"] = map[string]any{"uri": one.URI, "cid": one.CID}
		value["kind"] = map[string]any{"$type": "com.example.dance", "call": "me"}
		value["clearContent"] = map[string]any{"$type": "com.example.steps", "text": 7}
		writeRaw(t, a, "org.samsin.alpha.conversation.part", value)

		c, err = s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, llm.Kind("com.example.dance"), c.Parts()[1].Kind)
		_, err = c.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.Message, Clear: text("three")}})
		is.NotError(t, err)
		c, err = s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, 3, len(c.Parts()))
		is.Equal(t, 1, c.Ends)
	})

	t.Run("fails when the record of a model has changed since", func(t *testing.T) {
		a, s, c := newConversation(t)
		_, err := c.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.Message, Clear: text("Clang."), Opaque: "sealed"}})
		is.NotError(t, err)
		_, value := lastPart(t, c)
		uri := value["model"].(map[string]any)["uri"].(string)
		status, body := pdstest.Post(t, a.Token, "com.atproto.space.putRecord", map[string]any{
			"space": s.Address, "repo": a.DID, "collection": "org.samsin.alpha.model", "rkey": uri[strings.LastIndex(uri, "/")+1:],
			"record": map[string]any{"$type": "org.samsin.alpha.model", "name": "teapot-418", "provider": "kitchen", "createdAt": "2026-12-21T09:31:00.000Z"},
		})
		is.Equal(t, http.StatusOK, status, string(body))

		_, err = s.OpenConversation(t.Context(), c.Key)
		is.True(t, err != nil && strings.Contains(err.Error(), "changed"), fmt.Sprint(err))
	})

	t.Run("fails when a tool result names something else than a call, or a call that has changed", func(t *testing.T) {
		a, s, c := newConversation(t)
		parts, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}, {Kind: llm.ToolCall, Tool: "drop", Clear: text(`{}`)}})
		is.NotError(t, err)
		_, err = c.AppendResult(t.Context(), parts[1].Key, "Ouch.", false)
		is.NotError(t, err)
		records, err := c.Records(t.Context())
		is.NotError(t, err)
		message, result := records[1], records[3]
		for name, call := range map[string]map[string]any{
			"a message": {"uri": message.URI, "cid": message.CID},
			"changed":   {"uri": records[2].URI, "cid": message.CID},
		} {
			t.Run(name, func(t *testing.T) {
				var value map[string]any
				is.NotError(t, json.Unmarshal(result.Value, &value))
				value["kind"].(map[string]any)["call"] = call
				writeRaw(t, a, "org.samsin.alpha.conversation.part", value)
				_, err := s.OpenConversation(t.Context(), c.Key)
				is.True(t, err != nil)
			})
		}
	})

	t.Run("is not stopped by a record in another conversation that cannot be read", func(t *testing.T) {
		a, s, c := newConversation(t)
		_, err := c.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
		is.NotError(t, err)
		_, value := lastPart(t, c)
		mine := value["conversation"]
		value["conversation"], value["parent"] = "at://did:plc:somewhere/else/entirely", "not a link"
		writeRaw(t, a, "org.samsin.alpha.conversation.part", value)
		writeRaw(t, a, "org.samsin.alpha.model", map[string]any{"$type": "org.samsin.alpha.model", "name": 7})
		value["conversation"] = 7
		writeRaw(t, a, "org.samsin.alpha.conversation.part", value)

		_, err = s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		conversations, err := s.Conversations(t.Context())
		is.NotError(t, err)
		is.Equal(t, 1, conversations[0].Parts)

		value["conversation"] = mine
		writeRaw(t, a, "org.samsin.alpha.conversation.part", value)
		_, err = s.OpenConversation(t.Context(), c.Key)
		is.True(t, err != nil)
	})

	t.Run("gives back any parts as they were when they were written", func(t *testing.T) {
		_, s := newSpace(t)
		drawText := hegel.Text().MaxSize(12)
		drawPieces := hegel.Lists(hegel.Composite(func(tc hegel.TestCase) llm.Piece {
			p := llm.Piece{Kind: hegel.Draw(tc, hegel.SampledFrom([]llm.Kind{llm.Message, llm.Thought, llm.ToolCall})), Clear: text(hegel.Draw(tc, drawText))}
			if p.Kind == llm.ToolCall {
				p.Tool = "drop"
			}
			if hegel.Draw(tc, hegel.Booleans()) {
				p.Opaque = hegel.Draw(tc, drawText)
			}
			return p
		})).MinSize(1).MaxSize(6)

		hegel.Test(t, func(ht *hegel.T) {
			c, err := s.StartConversation(t.Context(), "")
			if err != nil {
				ht.Fatal(err)
			}
			for range hegel.Draw(ht, hegel.Integers(1, 3)) {
				if _, err := c.AppendAnswer(t.Context(), anvil, tools, hegel.Draw(ht, drawPieces)); err != nil {
					ht.Fatal(err)
				}
			}
			reopened, err := s.OpenConversation(t.Context(), c.Key)
			if err != nil {
				ht.Fatal(err)
			}
			want, _ := json.Marshal(c.Parts())
			got, _ := json.Marshal(reopened.Parts())
			if string(want) != string(got) {
				ht.Fatalf("want %s, got %s", want, got)
			}
		}, hegel.WithTestCases(30))
	})
}

func TestSpace_Conversations(t *testing.T) {
	t.Run("lists one whose own record cannot be read, which cannot be opened", func(t *testing.T) {
		a, s := newSpace(t)
		_, err := s.StartConversation(t.Context(), "The first")
		is.NotError(t, err)
		key := writeRaw(t, a, "org.samsin.alpha.conversation.meta", map[string]any{"$type": "org.samsin.alpha.conversation.meta", "title": 7})

		conversations, err := s.Conversations(t.Context())
		is.NotError(t, err)
		is.Equal(t, 2, len(conversations))
		is.True(t, slices.ContainsFunc(conversations, func(c space.Summary) bool { return c.Key == key && c.Title == "" }))
		_, err = s.OpenConversation(t.Context(), key)
		is.True(t, err != nil && strings.Contains(err.Error(), key), fmt.Sprint(err))
	})

	t.Run("lists the one last written to first", func(t *testing.T) {
		_, s := newSpace(t)
		first, err := s.StartConversation(t.Context(), "The first")
		is.NotError(t, err)
		_, err = s.StartConversation(t.Context(), "")
		is.NotError(t, err)
		_, err = first.AppendAnswer(t.Context(), anvil, nil, []llm.Piece{{Kind: llm.Message, Clear: text("Clang.")}})
		is.NotError(t, err)

		conversations, err := s.Conversations(t.Context())
		is.NotError(t, err)
		is.Equal(t, 2, len(conversations))
		is.Equal(t, first.Key, conversations[0].Key)
		is.Equal(t, "The first", conversations[0].Title)
		is.Equal(t, "Clang.", conversations[0].Start)
		is.Equal(t, 1, conversations[0].Parts)
		is.Equal(t, 0, conversations[1].Parts)
	})
}
