//go:build testnet

package chat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"maragu.dev/is"

	"maragu.dev/samsin/chat"
	"maragu.dev/samsin/llm"
	"maragu.dev/samsin/pdstest"
	"maragu.dev/samsin/space"
	"maragu.dev/samsin/tool"
)

// parrot is a model that answers with what answer gives for a request. It takes only images of type image/png.
type parrot struct {
	name   string
	answer func(req llm.Request) ([]llm.Piece, error)
	sent   []llm.Request
}

func (p *parrot) Info() llm.Info { return llm.Info{Name: p.name, Provider: "local"} }

func (p *parrot) Takes(_ context.Context, mimeType string) (bool, error) {
	return mimeType == "image/png", nil
}

func (p *parrot) Answer(_ context.Context, req llm.Request) ([]llm.Piece, error) {
	p.sent = append(p.sent, req)
	return p.answer(req)
}

func says(text string) func(llm.Request) ([]llm.Piece, error) {
	return func(llm.Request) ([]llm.Piece, error) { return []llm.Piece{message(text)}, nil }
}

func message(text string) llm.Piece {
	return llm.Piece{Kind: llm.Message, Clear: &llm.Content{Text: text}}
}

func call(name, args string) llm.Piece {
	return llm.Piece{Kind: llm.ToolCall, Tool: name, Clear: &llm.Content{Text: args}}
}

// inOrder gives each answer once.
func inOrder(answers ...func(llm.Request) ([]llm.Piece, error)) func(llm.Request) ([]llm.Piece, error) {
	return func(req llm.Request) ([]llm.Piece, error) {
		answer := answers[0]
		answers = answers[1:]
		return answer(req)
	}
}

func fails(err error) func(llm.Request) ([]llm.Piece, error) {
	return func(llm.Request) ([]llm.Piece, error) { return nil, err }
}

const harbourPath = "../testdata/media/harbour.png"

func options(t *testing.T, a pdstest.Account, models ...llm.Model) chat.Options {
	t.Helper()
	account, err := space.LogIn(t.Context(), space.LogInOptions{Host: a.Host, Handle: a.Handle, Password: a.Password, Log: slog.New(slog.DiscardHandler)})
	is.NotError(t, err)
	return chat.Options{Account: account, Models: models, Tools: tool.All(), Assistant: "Pip", Person: "Robin"}
}

// through a proxy to the PDS, which has the handler answer each request for a blob.
func through(t *testing.T, a pdstest.Account, opts chat.Options, blob http.HandlerFunc) chat.Options {
	t.Helper()
	target, err := url.Parse(a.Host)
	is.NotError(t, err)
	forward := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasSuffix(req.URL.Path, "getBlob") {
			blob(w, req)
			return
		}
		forward.ServeHTTP(w, req)
	}))
	t.Cleanup(proxy.Close)
	a.Host = proxy.URL
	opts.Account = options(t, a).Account
	return opts
}

// run with the lines typed, and return what was printed.
func run(t *testing.T, opts chat.Options, lines ...string) string {
	t.Helper()
	var out strings.Builder
	opts.In, opts.Out = strings.NewReader(strings.Join(lines, "\n")), &out
	is.NotError(t, chat.Run(t.Context(), opts), out.String())
	return out.String()
}

func contains(t *testing.T, out, want string) {
	t.Helper()
	is.True(t, strings.Contains(out, want), fmt.Sprintf("want %q in:\n%v", want, out))
}

// parts of the account's latest conversation.
func parts(t *testing.T, a pdstest.Account) []llm.Part {
	t.Helper()
	spaces, err := options(t, a).Account.Spaces(t.Context())
	is.NotError(t, err)
	conversations, err := spaces[0].Conversations(t.Context())
	is.NotError(t, err)
	c, err := spaces[0].OpenConversation(t.Context(), conversations[0].Key)
	is.NotError(t, err)
	return c.Parts()
}

// writeAfter the last part of the account's latest conversation a part that is as that one, but for the change. It is
// written as another app would, without samsin's checks.
func writeAfter(t *testing.T, a pdstest.Account, change func(part map[string]any)) {
	t.Helper()
	spaces, err := options(t, a).Account.Spaces(t.Context())
	is.NotError(t, err)
	conversations, err := spaces[0].Conversations(t.Context())
	is.NotError(t, err)
	c, err := spaces[0].OpenConversation(t.Context(), conversations[0].Key)
	is.NotError(t, err)
	records, err := c.Records(t.Context())
	is.NotError(t, err)
	last := records[len(records)-1]
	var part map[string]any
	is.NotError(t, json.Unmarshal(last.Value, &part))
	part["parent"] = map[string]any{"uri": last.URI, "cid": last.CID}
	change(part)
	status, body := pdstest.Post(t, a.Token, "com.atproto.space.createRecord", map[string]any{
		"space": a.Space(t), "repo": a.DID, "collection": part["$type"], "record": part,
	})
	is.Equal(t, http.StatusOK, status, string(body))
}

func kinds(parts []llm.Part) string {
	var b strings.Builder
	for _, p := range parts {
		if p.ByPerson {
			b.WriteString("person ")
		}
		if p.Failed {
			b.WriteString("failed ")
		}
		fmt.Fprintf(&b, "%v, ", p.Kind)
	}
	return strings.TrimSuffix(b.String(), ", ")
}

func TestRun_setup(t *testing.T) {
	t.Run("asks for the names on first use, and finds them after that", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly"})
		opts.Assistant, opts.Person = "", ""
		out := run(t, opts, "", "Pip", "Robin")
		contains(t, out, "assistant     Pip\nyou           Robin\n")

		out = run(t, opts)
		contains(t, out, "assistant     Pip\nyou           Robin\n")
		is.Equal(t, 3, len(a.Records(t, a.Space(t))))
	})

	t.Run("goes on in a Space that a first use left without an assistant", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly"})
		s, err := opts.Account.CreateSpace(t.Context())
		is.NotError(t, err)
		contains(t, run(t, opts), s.Address)
		is.Equal(t, s.Address, a.Space(t))
	})

	t.Run("does not write into a Space that others may read", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly", answer: says("Squawk.")})
		run(t, opts, "Hello.")
		status, body := pdstest.Post(t, a.Token, "com.atproto.space.updateSpace", map[string]any{
			"space": a.Space(t), "policy": map[string]any{"$type": "com.atproto.memberspace.policy"},
		})
		is.Equal(t, http.StatusOK, status, string(body))
		before := len(a.Records(t, a.Space(t)))

		var out strings.Builder
		opts.In, opts.Out = strings.NewReader("Psst."), &out
		err := chat.Run(t.Context(), opts)
		is.True(t, err != nil && strings.Contains(err.Error(), "others may read"), fmt.Sprint(err))
		is.Equal(t, before, len(a.Records(t, a.Space(t))))
	})

	t.Run("gives each assistant a Space of its own", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly", answer: says("Squawk.")})
		run(t, opts, "Hello, Pip.")
		opts.Assistant = "Pop"
		contains(t, run(t, opts), "assistant     Pop\n")

		opts.Assistant = ""
		out := run(t, opts, "Pip")
		contains(t, out, "Who do you want to talk to?")
		contains(t, out, "Robin: Hello, Pip.\nPip: Squawk.\n")
	})
}

// A conversation with a part that cannot be read does not keep the person from the others.
func TestRun_conversationThatCannotBeRead(t *testing.T) {
	// unreadable makes the account's latest conversation so, and returns the error that it gives from then on.
	unreadable := func(t *testing.T, a pdstest.Account) string {
		t.Helper()
		writeAfter(t, a, func(part map[string]any) {
			part["clearContent"] = map[string]any{"$type": "org.samsin.alpha.defs#hologram"}
		})
		return `"org.samsin.alpha.defs#hologram" is not a form this program knows`
	}

	t.Run("does not stop the program at the start, which begins another one", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly", answer: says("Squawk.")})
		run(t, opts, "First things first.", "/new Second thoughts", "Hello again.")
		reason := unreadable(t, a)

		out := run(t, opts, "/list", "Is anyone there?", "/open 3")
		contains(t, out, "error: error reading at:space/")
		contains(t, out, reason)
		contains(t, out, "The latest conversation cannot be read, so this is a new one. /list shows the others, and /open goes on with one of them.")
		contains(t, out, ", 0 parts\n")
		contains(t, out, "2 parts  First things first.")
		contains(t, out, "3 parts  Second thoughts")
		contains(t, out, "Robin: First things first.\nPip: Squawk.\n")

		// What was said there is the latest now, and can be read, so the program goes on with it.
		out = run(t, opts)
		is.True(t, !strings.Contains(out, "error"), out)
		contains(t, out, "Robin: Is anyone there?\nPip: Squawk.\n")
		is.Equal(t, "person message, message", kinds(parts(t, a)))
	})

	t.Run("does not stop the program when its own record is what cannot be read", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly", answer: says("Squawk.")})
		run(t, opts, "First things first.")
		status, body := pdstest.Post(t, a.Token, "com.atproto.space.createRecord", map[string]any{
			"space": a.Space(t), "repo": a.DID, "collection": "org.samsin.alpha.conversation.meta",
			"record": map[string]any{"$type": "org.samsin.alpha.conversation.meta", "title": 7},
		})
		is.Equal(t, http.StatusOK, status, string(body))

		out := run(t, opts, "/list")
		contains(t, out, "The latest conversation cannot be read")
		contains(t, out, "2 parts  First things first.")
	})

	t.Run("does not stop the program when the PDS no longer has one of its blobs", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly", answer: says("Squawk.")})
		run(t, opts, "/file "+harbourPath)
		opts = through(t, a, opts, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"BlobNotFound","message":"Blob not found"}`))
		})
		out := run(t, opts, "/list")
		contains(t, out, "The latest conversation cannot be read")
		contains(t, out, "2 parts  Squawk.\n")
	})

	t.Run("is not taken for one that the PDS fails to give, which stops the program and writes nothing", func(t *testing.T) {
		for name, answer := range map[string]http.HandlerFunc{
			"an error at the PDS":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
			"a connection that breaks": func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		} {
			t.Run(name, func(t *testing.T) {
				a := pdstest.NewAccount(t)
				opts := options(t, a, &parrot{name: "polly", answer: says("Squawk.")})
				run(t, opts, "/file "+harbourPath)
				before := len(a.Records(t, a.Space(t)))

				failing := through(t, a, opts, answer)
				failing.In, failing.Out = strings.NewReader("Hello?"), io.Discard
				err := chat.Run(t.Context(), failing)
				is.True(t, errors.Is(err, space.ErrUnavailable), fmt.Sprint(err))
				is.Equal(t, before, len(a.Records(t, a.Space(t))))
				contains(t, run(t, opts), `Robin: ["harbour.png", a file of type image/png`)
			})
		}
	})

	t.Run("leaves the person where they were when they open it", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		polly, molly := &parrot{name: "polly", answer: says("Squawk.")}, &parrot{name: "molly", answer: says("Tweet.")}
		opts := options(t, a, polly, molly)
		run(t, opts, "Hello again.")
		reason := unreadable(t, a)

		out := run(t, opts, "/model molly", "One.", "/list", "/open 2", "Two.")
		is.Equal(t, 2, strings.Count(out, reason), out) // At the start, and at /open.
		got := parts(t, a)
		is.Equal(t, "person message, message, person message, message", kinds(got))
		is.Equal(t, "One.", got[0].Clear.Text)
		is.Equal(t, "Two.", got[2].Clear.Text)
		is.Equal(t, "molly", got[3].Model.Name)
	})
}

func TestRun_turns(t *testing.T) {
	t.Run("asks again when an answer is cut off, and gives up after three times without storing anything of it", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p := &parrot{name: "polly", answer: inOrder(fails(llm.ErrCutOff), fails(llm.ErrCutOff), fails(llm.ErrCutOff), says("At last."))}
		out := run(t, options(t, a, p), "Hello?", "/raw")
		contains(t, out, "error: the answer was cut off 3 times")
		is.Equal(t, "person message", kinds(parts(t, a)))

		run(t, options(t, a, p), "/again")
		is.Equal(t, "person message, message", kinds(parts(t, a)))
		is.Equal(t, 4, len(p.sent))
	})

	t.Run("can ask again after an error, but not when there is nothing to answer", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p := &parrot{name: "polly", answer: inOrder(fails(errors.New("the cage is locked")), says("Free!"))}
		out := run(t, options(t, a, p), "/again", "Hello?", "/again", "/again")
		is.Equal(t, 2, strings.Count(out, "error: there is nothing to answer"), out)
		contains(t, out, "the cage is locked")
		is.Equal(t, "person message, message", kinds(parts(t, a)))
	})

	t.Run("shows a refusal, stores nothing of it, and goes on", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		refuses := &llm.RefusedError{Reason: "it is about the neighbours"}
		polly := &parrot{name: "polly", answer: inOrder(fails(refuses), says("Lovely weather."))}
		out := run(t, options(t, a, polly), "What do they do in there?", "And the weather?")
		contains(t, out, "the provider refused to answer: it is about the neighbours")
		is.True(t, !strings.Contains(out, "error:"), out)
		is.Equal(t, "person message, person message, message", kinds(parts(t, a)))
	})

	t.Run("stores nothing for an empty answer", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p := &parrot{name: "polly", answer: func(llm.Request) ([]llm.Piece, error) { return nil, nil }}
		contains(t, run(t, options(t, a, p), "Hello?"), "error: polly gave an empty answer")
		is.Equal(t, "person message", kinds(parts(t, a)))
	})

	t.Run("tells the model when it calls a tool that is not there", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p := &parrot{name: "polly", answer: inOrder(
			func(llm.Request) ([]llm.Piece, error) { return []llm.Piece{call("fly", `{}`)}, nil }, says("Oh."))}
		run(t, options(t, a, p), "Fly!")
		is.Equal(t, "person message, toolCall, failed toolResult, message", kinds(parts(t, a)))
		is.Equal(t, `there is no tool named "fly"`, parts(t, a)[2].Clear.Text)
	})

	t.Run("runs the calls that have no result yet before anything else", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p := &parrot{name: "polly", answer: says("Squawk.")}
		opts := options(t, a, p)
		run(t, opts, "Hello.")
		spaces, err := opts.Account.Spaces(t.Context())
		is.NotError(t, err)
		conversations, err := spaces[0].Conversations(t.Context())
		is.NotError(t, err)
		c, err := spaces[0].OpenConversation(t.Context(), conversations[0].Key)
		is.NotError(t, err)
		_, err = c.AppendAnswer(t.Context(), p.Info(), []llm.Tool{tool.All()[1].Tool}, []llm.Piece{call("calculate", `{"expression":"1+1"}`), call("calculate", `{"expression":"2+2"}`)})
		is.NotError(t, err)

		run(t, opts, "Are you there?")
		is.Equal(t, "person message, message, toolCall, toolCall, toolResult, toolResult, person message, message", kinds(parts(t, a)))
		is.Equal(t, "2", parts(t, a)[4].Clear.Text)
		is.Equal(t, "4", parts(t, a)[5].Clear.Text)
	})

	t.Run("runs a tool that is called before the end of an answer", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p := &parrot{name: "polly", answer: inOrder(func(llm.Request) ([]llm.Piece, error) {
			return []llm.Piece{call("calculate", `{"expression":"1+1"}`), message("Let me see.")}, nil
		}, says("Two."))}
		run(t, options(t, a, p), "What is one and one?")
		is.Equal(t, "person message, toolCall, message, toolResult, message", kinds(parts(t, a)))
	})

	t.Run("runs a tool again when its result could not be stored", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		target, err := url.Parse(a.Host)
		is.NotError(t, err)
		forward := httputil.NewSingleHostReverseProxy(target)
		refused := 0
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			b, _ := io.ReadAll(req.Body)
			req.Body = io.NopCloser(bytes.NewReader(b))
			if bytes.Contains(b, []byte("#toolResult")) && refused == 0 {
				refused++
				http.Error(w, "out of order", http.StatusServiceUnavailable)
				return
			}
			forward.ServeHTTP(w, req)
		}))
		t.Cleanup(proxy.Close)
		through := a
		through.Host = proxy.URL
		p := &parrot{name: "polly", answer: inOrder(
			func(llm.Request) ([]llm.Piece, error) {
				return []llm.Piece{call("calculate", `{"expression":"1+1"}`)}, nil
			}, says("Two."))}
		out := run(t, options(t, through, p), "What is one and one?", "/again")
		contains(t, out, "error: the result of calculate is not stored")
		is.Equal(t, 1, refused)
		is.Equal(t, "person message, toolCall, toolResult, message", kinds(parts(t, a)))
	})

	t.Run("stops a model that only calls tools", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p := &parrot{name: "polly", answer: func(llm.Request) ([]llm.Piece, error) { return []llm.Piece{call("current_time", `{}`)}, nil }}
		contains(t, run(t, options(t, a, p), "What time is it?"), "called tools 25 times in a row")
		is.Equal(t, 51, len(parts(t, a)))
	})
}

func TestRun_commands(t *testing.T) {

	t.Run("a file is refused, and not stored, when the model cannot take it", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		out := run(t, options(t, a, &parrot{name: "polly", answer: says("Squawk.")}), "/file ../testdata/media/boats.wav Listen!")
		contains(t, out, "error: polly cannot take a file of type audio/")
		is.Equal(t, 0, len(parts(t, a)))
	})

	t.Run("a text file that is not UTF-8 is refused, and not stored", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		path := filepath.Join(t.TempDir(), "notes.txt")
		is.NotError(t, os.WriteFile(path, []byte("bl\xe5b\xe6rgr\xf8d"), 0o600))
		out := run(t, options(t, a, &parrot{name: "polly", answer: says("Squawk.")}), "/file "+path)
		contains(t, out, "error: polly cannot take a file of type text/plain")
		is.Equal(t, 0, len(parts(t, a)))
	})

	t.Run("a text file is text, also when it starts like an image", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "notes.txt")
		is.NotError(t, os.WriteFile(path, []byte("BMW makes cars."), 0o600))
		p := &parrot{name: "polly", answer: says("Squawk.")}
		run(t, options(t, pdstest.NewAccount(t), p), "/file "+path)
		is.Equal(t, 1, len(p.sent))
		is.Equal(t, "BMW makes cars.", p.sent[0].Messages[0].Parts[0].Clear.Text)
	})

	t.Run("a sound with the name of an image is not taken for one", func(t *testing.T) {
		b, err := os.ReadFile("../testdata/media/boats.wav")
		is.NotError(t, err)
		path := filepath.Join(t.TempDir(), "boats.png")
		is.NotError(t, os.WriteFile(path, b, 0o600))
		p := &parrot{name: "polly", answer: says("Squawk.")}
		out := run(t, options(t, pdstest.NewAccount(t), p), "/file "+path)
		contains(t, out, "cannot take a file of type audio/wave")
		is.Equal(t, 0, len(p.sent))
	})

	t.Run("an image has the type of its bytes, whatever its name says", func(t *testing.T) {
		b, err := os.ReadFile(harbourPath)
		is.NotError(t, err)
		for _, name := range []string{"harbour.jpg", "harbour"} {
			path := filepath.Join(t.TempDir(), name)
			is.NotError(t, os.WriteFile(path, b, 0o600))
			p := &parrot{name: "polly", answer: says("Squawk.")}
			run(t, options(t, pdstest.NewAccount(t), p), "/file "+path)
			is.Equal(t, 1, len(p.sent), name)
			is.Equal(t, "image/png", p.sent[0].Messages[0].Parts[0].Clear.File.MIMEType)
		}
	})

	t.Run("a file goes before the message with it", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p := &parrot{name: "polly", answer: says("Squawk.")}
		run(t, options(t, a, p), "/file "+harbourPath+"   What is this? ")
		is.Equal(t, 1, len(p.sent))
		sent := p.sent[0].Messages[0].Parts
		is.Equal(t, "image/png", sent[0].Clear.File.MIMEType)
		is.Equal(t, "What is this?", sent[1].Clear.Text)
	})

	t.Run("a path can have spaces, in quotes or after backslashes", func(t *testing.T) {
		b, err := os.ReadFile(harbourPath)
		is.NotError(t, err)
		path := filepath.Join(t.TempDir(), "my harbour.png")
		is.NotError(t, os.WriteFile(path, b, 0o600))
		p := &parrot{name: "polly", answer: says("Squawk.")}
		run(t, options(t, pdstest.NewAccount(t), p), `/file "`+path+`"`, "/file "+strings.ReplaceAll(path, " ", `\ `)+" Again")
		is.Equal(t, 2, len(p.sent))
		is.Equal(t, 3, len(p.sent[1].Messages[2].Parts)+len(p.sent[1].Messages[0].Parts))
	})

	t.Run("a model that cannot take what is in the conversation cannot go on with it", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p, deaf := &parrot{name: "polly", answer: says("Squawk.")}, &textOnly{parrot{name: "deaf"}}
		out := run(t, options(t, a, p, deaf), "/file "+harbourPath, "/model deaf", "/new", "/model deaf", "/model dodo")
		contains(t, out, "error: deaf cannot go on with this conversation")
		contains(t, out, "model         deaf, from local")
		contains(t, out, "error: there is no model dodo")
	})

	t.Run("nothing is stored for a model that cannot take what is in the conversation", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		run(t, options(t, a, &parrot{name: "polly", answer: says("Squawk.")}), "/file "+harbourPath)
		out := run(t, options(t, a, &textOnly{parrot{name: "deaf"}}), "Are you there?")
		contains(t, out, "error: deaf cannot take a file of type image/png")
		is.Equal(t, "person message, message", kinds(parts(t, a)))
	})

	t.Run("a conversation goes on with the model that answered last", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		polly, molly := &parrot{name: "polly", answer: says("Squawk.")}, &parrot{name: "molly", answer: says("Tweet.")}
		run(t, options(t, a, polly, molly), "Hello.", "/model molly", "And you?")
		contains(t, run(t, options(t, a, polly, molly)), "model         molly, from local")
		opts := options(t, a, polly, molly)
		opts.Model = "polly"
		contains(t, run(t, opts), "model         polly, from local")
		contains(t, run(t, options(t, a, polly)), "(The last answer was by molly, from local, which I cannot reach.)")
	})

	t.Run("a model that is not listed is found by its provider and name, also when the conversation is opened again", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		polly, rook := &parrot{name: "polly", answer: says("Hello.")}, &parrot{name: "rook", answer: says("Caw.")}
		opts := options(t, a, polly)
		var asked []string
		opts.FindModel = func(_ context.Context, provider, name string) (llm.Model, error) {
			asked = append(asked, provider+" "+name)
			if name != "rook" {
				return nil, errors.New("no such bird")
			}
			return rook, nil
		}
		out := run(t, opts, "/model local:dodo", "/model local:rook", "Hello?", "/model polly", "/model local:rook", "/model")
		contains(t, out, "error: no such bird")
		contains(t, out, "* rook, from local")
		is.EqualSlice(t, []string{"local dodo", "local rook"}, asked)

		contains(t, run(t, opts), "model         rook, from local")
		is.Equal(t, 3, len(asked))

		opts.FindModel = nil
		contains(t, run(t, opts), "(The last answer was by rook, from local, which I cannot reach.)\n(there is no model rook from local)")
	})

	t.Run("conversations can be listed, and gone on with by number or key", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		p := &parrot{name: "polly", answer: says("Squawk.")}
		out := run(t, options(t, a, p), "First things first.", "/new Second thoughts", "Hello again.", "/list", "/open 2", "And another thing.")
		contains(t, out, "2 parts  First things first.")
		contains(t, out, "2 parts  Second thoughts")
		got := parts(t, a)
		is.Equal(t, 4, len(got))
		is.Equal(t, "First things first.", got[0].Clear.Text)
		contains(t, run(t, options(t, a, p), "/open 3n56a424bc22b"), "error: there is no conversation 3n56a424bc22b")
	})

	t.Run("the last file from the assistant can be saved, but not over another file", func(t *testing.T) {
		harbour, err := os.ReadFile(harbourPath)
		is.NotError(t, err)
		path := filepath.Join(t.TempDir(), "saved.png")
		p := &parrot{name: "polly", answer: func(llm.Request) ([]llm.Piece, error) {
			return []llm.Piece{{Kind: llm.Message, Clear: &llm.Content{File: &llm.File{MIMEType: "image/png", Data: harbour}}}}, nil
		}}
		out := run(t, options(t, pdstest.NewAccount(t), p), "/save "+path, "Draw.", "/save "+path+" please", "/save "+path, "/save "+path)
		contains(t, out, "error: a path with spaces goes in quotes")
		contains(t, out, "error: the assistant has not sent a file")
		contains(t, out, "Saved 65966 bytes of image/png")
		contains(t, out, "file exists")
		saved, err := os.ReadFile(path)
		is.NotError(t, err)
		is.True(t, string(harbour) == string(saved))
	})

	t.Run("without a path, the last file in the conversation is saved under the name it has", func(t *testing.T) {
		harbour, err := filepath.Abs(harbourPath)
		is.NotError(t, err)
		picture := llm.Piece{Kind: llm.Message, Clear: &llm.Content{File: &llm.File{MIMEType: "image/png", Data: []byte("a drawing")}}}
		p := &parrot{name: "polly", answer: inOrder(says("Squawk."), func(llm.Request) ([]llm.Piece, error) { return []llm.Piece{picture}, nil })}
		dir := t.TempDir()
		opts := options(t, pdstest.NewAccount(t), p)
		t.Chdir(dir)
		out := run(t, opts, "/save", "/file "+harbour, "/save", "/save", "Draw.", "/save", "/save drawing.png")
		contains(t, out, "error: there is no file in this conversation")
		contains(t, out, "Saved 65966 bytes of image/png to harbour.png")
		contains(t, out, "harbour.png: file exists")
		contains(t, out, "error: the last file has no name. Give it one, for example: /save drawing.png")
		contains(t, out, "Saved 9 bytes of image/png to drawing.png")
		files, err := os.ReadDir(dir)
		is.NotError(t, err)
		is.Equal(t, 2, len(files))
	})

	t.Run("with a path, what is saved is a file from the assistant, and no text that was one", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly", answer: func(llm.Request) ([]llm.Piece, error) {
			return []llm.Piece{{Kind: llm.Message, Clear: &llm.Content{File: &llm.File{MIMEType: "image/png", Data: []byte("a drawing")}}}}, nil
		}})
		run(t, opts, "Draw.")
		writeAfter(t, a, func(part map[string]any) {
			part["clearContent"] = map[string]any{"$type": "org.samsin.alpha.defs#blob", "blob": a.Upload(t, []byte("Boats: 3"), "text/plain"), "mimeType": "text/plain", "name": "notes.txt"}
		})
		t.Chdir(t.TempDir())
		out := run(t, opts, "/save drawing.png", "/save")
		contains(t, out, "Saved 9 bytes of image/png to drawing.png")
		contains(t, out, "Saved 8 bytes of text/plain to notes.txt")
	})

	t.Run("a name in a record that another app wrote does not lead out of the current folder", func(t *testing.T) {
		harbour, err := filepath.Abs(harbourPath)
		is.NotError(t, err)
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly", answer: says("Squawk.")})
		run(t, opts, "/file "+harbour)
		blob := parts(t, a)[0].Clear.File.Data

		outside := t.TempDir()
		inside := filepath.Join(outside, "current", "folder")
		is.NotError(t, os.MkdirAll(filepath.Join(inside, "photos"), 0o700))
		t.Chdir(inside)
		opts = options(t, a, &parrot{name: "polly", answer: says("Squawk.")})
		// The files anywhere in the outer folder.
		files := func() []string {
			var files []string
			is.NotError(t, filepath.WalkDir(outside, func(path string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					files = append(files, strings.TrimPrefix(path, outside))
				}
				return err
			}))
			return files
		}
		for _, name := range []string{
			"../harbour.png", "../../harbour.png", filepath.Join(outside, "harbour.png"), "photos/harbour.png", `..\harbour.png`,
			"..", ".", "...", ".zshenv", "harbour\n.png", "harbour\x1b[2J.png", "harbour\x00.png", "gnp.\u202eharbour",
		} {
			writeAfter(t, a, func(part map[string]any) {
				part["clearContent"] = map[string]any{"$type": "org.samsin.alpha.defs#blob", "blob": a.Upload(t, blob, "image/png"), "mimeType": "image/png", "name": name}
			})
			out := run(t, opts, "/save")
			is.Equal(t, 0, len(files()), fmt.Sprintf("%q led to %v", name, files()))
			contains(t, out, fmt.Sprintf("error: the last file is named %q, which is not safe as the name of a file here", name))
			contains(t, out, fmt.Sprintf("Pip: [%q, a file of type image/png", name))
		}

		out := run(t, opts, "/save harbour.png")
		contains(t, out, "Saved 65966 bytes of image/png to harbour.png")
		is.EqualSlice(t, []string{"/current/folder/harbour.png"}, files())
	})

	t.Run("a name that a record cannot hold is left out, and the person is told", func(t *testing.T) {
		harbour, err := os.ReadFile(harbourPath)
		is.NotError(t, err)
		// Each is the path of a folder on another platform.
		for _, name := range []string{`harbour\`, `harbour\..`} {
			path := filepath.Join(t.TempDir(), name)
			is.NotError(t, os.WriteFile(path, harbour, 0o600))
			a := pdstest.NewAccount(t)
			out := run(t, options(t, a, &parrot{name: "polly", answer: says("Squawk.")}), `/file "`+path+`"`)
			contains(t, out, "(The name of the file is not stored, since a record cannot hold it.)")
			is.Equal(t, "", parts(t, a)[0].Clear.Name)
		}
	})

	t.Run("what could control the terminal is not printed", func(t *testing.T) {
		out := run(t, options(t, pdstest.NewAccount(t), &parrot{name: "polly", answer: says("\x1b[2JBoo!\a")}), "Hello.")
		contains(t, out, "\ufffd[2JBoo!\ufffd")

		p := &parrot{name: "polly", answer: inOrder(
			func(llm.Request) ([]llm.Piece, error) { return nil, errors.New("\x1b[2J") },
			says("\u009b2J"))}
		opts := options(t, pdstest.NewAccount(t), p)
		opts.Assistant, opts.Person = "Pip\x1b[2J", "Robin\x1b[2J"
		out = run(t, opts, "Hello.", "/again", "/raw")
		is.True(t, !strings.ContainsAny(out, "\x1b\u009b"), out)
		contains(t, out, `"text": "\u009b2J"`)
	})

	t.Run("opaque data without clear content is shown as its size and the provider it is meant for", func(t *testing.T) {
		p := &parrot{name: "polly", answer: func(llm.Request) ([]llm.Piece, error) {
			return []llm.Piece{{Kind: llm.Thought, Opaque: "Feathers"}, message("Squawk.")}, nil
		}}
		out := run(t, options(t, pdstest.NewAccount(t), p), "Hello.")
		contains(t, out, "  thought: [8 bytes meant only for local]\nPip: Squawk.\n")
	})

	t.Run("a part of an unknown kind is only mentioned", func(t *testing.T) {
		a := pdstest.NewAccount(t)
		opts := options(t, a, &parrot{name: "polly", answer: says("Squawk.")})
		run(t, opts, "Hello.")
		records := a.Records(t, a.Space(t))
		i := slices.IndexFunc(records, func(r pdstest.Record) bool { return strings.Contains(string(r.Value), "Hello.") })
		var value map[string]any
		is.NotError(t, json.Unmarshal(records[i].Value, &value))
		value["kind"] = map[string]any{"$type": "com.example.dance"}
		status, body := pdstest.Post(t, a.Token, "com.atproto.space.createRecord", map[string]any{
			"space": a.Space(t), "repo": a.DID, "collection": records[i].Collection, "record": value,
		})
		is.Equal(t, http.StatusOK, status, string(body))

		out := run(t, opts)
		contains(t, out, "is of a kind I do not know, com.example.dance")
		is.True(t, !strings.Contains(out, "0 bytes"), out)
	})

	t.Run("an unknown command is not sent to the model", func(t *testing.T) {
		p := &parrot{name: "polly", answer: says("Squawk.")}
		contains(t, run(t, options(t, pdstest.NewAccount(t), p), "/dance"), "error: there is no command /dance")
		is.Equal(t, 0, len(p.sent))
	})
}

type textOnly struct{ parrot }

func (*textOnly) Takes(context.Context, string) (bool, error) { return false, nil }
