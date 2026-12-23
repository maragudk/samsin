//go:build testnet

package space_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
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

// The PDS can give a long text the type of a file.
func TestTextThatStartsLikeAFile(t *testing.T) {
	long := "BM" + strings.Repeat("W", 20480)

	t.Run("is stored where the kind of the part says that it is text", func(t *testing.T) {
		_, s, c := newConversation(t)
		_, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{
			{Kind: llm.Thought, Clear: text(long), Opaque: long},
			{Kind: llm.ToolCall, Tool: "drop", Clear: text(long)},
		})
		is.NotError(t, err)
		reopened, err := s.OpenConversation(t.Context(), c.Key)
		is.NotError(t, err)
		is.Equal(t, long, reopened.Parts()[0].Clear.Text)
		is.Equal(t, long, reopened.Parts()[0].Opaque)
		is.Equal(t, long, reopened.Parts()[1].Clear.Text)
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

	t.Run("is refused where it would be read as a file", func(t *testing.T) {
		_, _, c := newConversation(t)
		_, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Message, Clear: text(long)}})
		is.True(t, errors.Is(err, space.ErrUnstorable))
		is.Equal(t, 0, len(c.Parts()))
	})

	// The PDS refuses a record that gives the same blob two types.
	t.Run("is refused when the same long text is both clear and opaque", func(t *testing.T) {
		_, _, c := newConversation(t)
		same := strings.Repeat("s", 20481)
		_, err := c.AppendAnswer(t.Context(), anvil, tools, []llm.Piece{{Kind: llm.Message, Clear: text(same), Opaque: same}})
		is.True(t, errors.Is(err, space.ErrUnstorable))
		is.Equal(t, 0, len(c.Parts()))
	})
}

func TestConversation_AppendByPerson(t *testing.T) {
	accept := func([]llm.Part) error { return nil }

	t.Run("takes the type of a file from the PDS, which looks at the bytes", func(t *testing.T) {
		_, _, c := newConversation(t)
		clock, err := os.ReadFile("../standin/demo/clock.png")
		is.NotError(t, err)
		parts, err := c.AppendByPerson(t.Context(), accept, llm.Content{File: &llm.File{MIMEType: "image/jpeg", Data: clock}})
		is.NotError(t, err)
		is.Equal(t, "image/png", parts[0].Clear.File.MIMEType)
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
