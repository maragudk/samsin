package provider_test

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"maragu.dev/is"

	"maragu.dev/samsin/llm"
	"maragu.dev/samsin/provider"
)

// environ has a made-up key for each provider.
var environ = []string{
	"ANTHROPIC_API_KEY=key-of-anthropic",
	"OPENAI_API_KEY=key-of-openai",
	"GOOGLE_API_KEY=key-of-google",
	"HETZNER_API_KEY=key-of-hetzner",
	"MODAL_SAMSIN_TOKEN=key-of-modal",
	"MODAL_GEMMA4_URL=https://gemma4.example",
	"MODAL_GEMMA4_26B_URL=https://gemma4-26b.example/",
	"MODAL_INKLING2_MINI_URL=https://inkling2-mini.example",
	"MODAL_GLIMMER1_URL=https://glimmer1.example",
	"MODAL_GLIMMER15_URL=https://glimmer15.example",
	"MODAL_DEEPSEEK_FLASH_1214_URL=https://deepseek.example",
}

// lookUps are what the providers say about a model.
var lookUps = map[string]string{
	"anthropic": `{"display_name":"Claude Kettle 9","capabilities":{"effort":{"supported":true},"image_input":{"supported":true},"thinking":{"supported":true,"types":{"adaptive":{"supported":true},"enabled":{"supported":false}}}}}`,
	"openai":    `{"id":"gpt-kettle"}`,
	"google":    `{"displayName":"Gemini Kettle","thinking":true}`,
	"hetzner":   `{"data":[{"id":"tea/Kettle-1B"},{"id":"kettle"}]}`,
}

type response struct {
	status   int
	body     string
	location string
	broken   error // If set, reading the body fails.
}

func ok(body string) response { return response{status: http.StatusOK, body: body} }

// wire stands in for the network. It gives each response once, and keeps the requests.
type wire struct {
	lookUp    string
	failure   error // If set, no request gets through.
	hosts     []string
	responses []response
	requests  []*http.Request
	bodies    []string
}

func (w *wire) RoundTrip(req *http.Request) (*http.Response, error) {
	w.hosts = append(w.hosts, req.URL.Host)
	if w.failure != nil {
		return nil, w.failure
	}
	res := ok(w.lookUp)
	if req.Method == http.MethodPost {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		w.requests = append(w.requests, req)
		w.bodies = append(w.bodies, string(b))
		res = w.responses[0]
		w.responses = w.responses[1:]
	}
	var body io.Reader = strings.NewReader(res.body)
	if res.broken != nil {
		body = iotest.ErrReader(res.broken)
	}
	return &http.Response{StatusCode: res.status, Header: http.Header{"Location": {res.location}}, Body: io.NopCloser(body), Request: req}, nil
}

func open(t *testing.T, w *wire, name string) *provider.Model {
	t.Helper()
	providerName, name, _ := strings.Cut(name, ":")
	if w.lookUp == "" {
		w.lookUp = lookUps[providerName]
	}
	m, err := provider.Open(t.Context(), provider.Options{Provider: providerName, Name: name, Environ: environ, Transport: w})
	is.NotError(t, err)
	return m
}

func text(s string) *llm.Content { return &llm.Content{Text: s} }

func file(mimeType, data string) *llm.Content {
	return &llm.Content{File: &llm.File{MIMEType: mimeType, Data: []byte(data)}}
}

func named(name string, c *llm.Content) *llm.Content {
	c.Name = name
	return c
}

var tools = []llm.Tool{
	{Name: "boil", Description: "Boil water.", Schema: `{"type":"object", "properties":{"litres":{"type":"number"}}}`},
	{Name: "whistle", Schema: `{"type":"object"}`},
}

// history that all four kinds of API have had a part in. The texts are made so that a change to them shows.
func history() []llm.Part {
	var (
		brain  = llm.Info{Name: "brain", Provider: "human"}
		claude = llm.Info{Name: "claude-kettle", Provider: "anthropic"}
		gpt    = llm.Info{Name: "gpt-kettle", Provider: "openai"}
		gemini = llm.Info{Name: "gemini-kettle", Provider: "google"}
		qwen   = llm.Info{Name: "kettle", Provider: "hetzner"}
	)
	return []llm.Part{
		{Key: "p01", Kind: llm.Message, ByPerson: true, Model: brain, Clear: text(" \"Tea\" <now> & \u00e9\u2028 ")},
		{Key: "p02", Kind: llm.Message, ByPerson: true, Model: brain, Clear: named("My \"pot\".png", file("image/png", "pot"))},
		{Key: "p03", Kind: llm.Thought, Model: claude, Clear: text("Claude's summary."), Opaque: "c2lnLWE="},
		{Key: "p04", Kind: llm.Message, Model: claude, Clear: text("  Boiling.\n")},
		{Key: "p05", Kind: llm.ToolCall, Model: claude, Tool: "boil", Clear: text(`{ "litres":1.0,  "a":"\u00e9\/" }`)},
		{Key: "p06", Kind: llm.ToolResult, Model: claude, Tool: "boil", Call: "p05", Failed: true, Clear: text("No water.")},
		{Key: "p07", Kind: llm.Thought, Model: gpt, Clear: text("GPT's summary."), Opaque: "c2lnLW8="},
		{Key: "p08", Kind: llm.Message, Model: gpt, Clear: text("There is no water."), Opaque: `{"phase":"final_answer"}`},
		{Key: "p09", Kind: llm.Message, ByPerson: true, Model: brain, Clear: named("water.txt", text("Now there is."))},
		{Key: "p10", Kind: llm.Thought, Model: gemini, Clear: text("Gemini's summary.")},
		{Key: "p11", Kind: llm.ToolCall, Model: gemini, Tool: "boil", Clear: text(`{"litres":2}`), Opaque: "c2lnLWc="},
		{Key: "p12", Kind: llm.ToolCall, Model: gemini, Tool: "whistle", Clear: text(`{}`)},
		{Key: "p13", Kind: llm.ToolResult, Model: gemini, Tool: "boil", Call: "p11", Clear: text("Hot.")},
		{Key: "p14", Kind: llm.ToolResult, Model: gemini, Tool: "whistle", Call: "p12", Clear: text("")},
		{Key: "p15", Kind: llm.Message, Model: gemini, Clear: file("image/jpeg", "cup"), Opaque: "c2lnLWk="},
		{Key: "p16", Kind: llm.Message, ByPerson: true, Model: brain, Clear: text("Nice cup.")},
		{Key: "p17", Kind: llm.Thought, Model: qwen, Clear: text(" Qwen's own words. ")},
		{Key: "p18", Kind: llm.Message, Model: qwen, Clear: text("\n\n")},
		{Key: "p19", Kind: llm.ToolCall, Model: qwen, Tool: "whistle", Clear: text(`whistle!`)},
		{Key: "p20", Kind: llm.ToolResult, Model: qwen, Tool: "whistle", Call: "p19", Clear: text("Fweee.")},
	}
}

// builds checks that the model is sent the history, and the tools, as exactly the lines, with nothing between them.
func builds(t *testing.T, name, whole string, lines ...string) {
	t.Helper()
	w := &wire{responses: []response{ok(whole)}}
	m := open(t, w, name)
	_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), history(), tools))
	is.NotError(t, err)
	got, want := w.bodies[0], strings.Join(lines, "")
	if got == want {
		return
	}
	at := 0
	for at < min(len(got), len(want)) && got[at] == want[at] {
		at++
	}
	t.Fatalf("differs from byte %v on:\nwant %.300q\ngot  %.300q\nall of it:\n%v", at, want[at:], got[at:], got)
}

// answers gives what comes of the response.
func answers(t *testing.T, name, body string) ([]llm.Piece, error) {
	t.Helper()
	m := open(t, &wire{responses: []response{ok(body)}}, name)
	return m.Answer(t.Context(), llm.NewRequest(m.Info(), history(), tools))
}

// is a piece the same as wanted, byte for byte.
func samePieces(t *testing.T, want, got []llm.Piece) {
	t.Helper()
	is.Equal(t, len(want), len(got))
	for i := range want {
		is.Equal(t, want[i].Kind, got[i].Kind)
		is.Equal(t, want[i].Tool, got[i].Tool)
		is.Equal(t, want[i].Opaque, got[i].Opaque)
		is.Equal(t, want[i].Clear == nil, got[i].Clear == nil)
		if want[i].Clear == nil {
			continue
		}
		is.Equal(t, want[i].Clear.Text, got[i].Clear.Text)
		is.Equal(t, want[i].Clear.File == nil, got[i].Clear.File == nil)
		if want[i].Clear.File != nil {
			is.Equal(t, want[i].Clear.File.MIMEType, got[i].Clear.File.MIMEType)
			is.Equal(t, string(want[i].Clear.File.Data), string(got[i].Clear.File.Data))
		}
	}
}

func refusal(t *testing.T, err error) string {
	t.Helper()
	refused, isRefused := err.(*llm.RefusedError)
	is.True(t, isRefused, "it is not a refusal")
	return refused.Reason
}

func TestOpen(t *testing.T) {
	openWith := func(opts provider.Options) error {
		if opts.Transport == nil {
			opts.Transport = &wire{lookUp: lookUps[opts.Provider]}
		}
		_, err := provider.Open(t.Context(), opts)
		return err
	}

	t.Run("takes any name that the provider knows, and its name for display", func(t *testing.T) {
		is.Equal(t, llm.Info{Name: "claude-kettle", DisplayName: "Claude Kettle 9", Provider: "anthropic"}, open(t, &wire{}, "anthropic:claude-kettle").Info())
		is.Equal(t, llm.Info{Name: "gpt-kettle", Provider: "openai"}, open(t, &wire{}, "openai:gpt-kettle").Info())
		is.Equal(t, llm.Info{Name: "gemini-kettle", DisplayName: "Gemini Kettle", Provider: "google"}, open(t, &wire{}, "google:gemini-kettle").Info())
		is.Equal(t, llm.Info{Name: "tea/Kettle-1B", Provider: "hetzner"}, open(t, &wire{}, "hetzner:tea/Kettle-1B").Info())
		is.Equal(t, llm.Info{Name: "google/gemma-4-12B-it", Provider: "modal"}, open(t, &wire{}, "modal:google/gemma-4-12B-it").Info())
	})

	t.Run("fails for a name that the provider does not know", func(t *testing.T) {
		is.True(t, openWith(provider.Options{Provider: "hetzner", Name: "teapot", Environ: environ}) != nil)
		is.True(t, openWith(provider.Options{Provider: "openai", Name: "", Environ: environ}) != nil)
		is.True(t, openWith(provider.Options{Provider: "samovar", Name: "kettle", Environ: environ}) != nil)
	})

	t.Run("says which key is missing", func(t *testing.T) {
		err := openWith(provider.Options{Provider: "google", Name: "gemini-kettle"})
		is.Equal(t, "GOOGLE_API_KEY is not set in the environment", err.Error())
	})

	t.Run("finds the server at Modal whose variable has the most of the model's name", func(t *testing.T) {
		for name, host := range map[string]string{
			"google/gemma-4-12B-it":                "gemma4.example",
			"google/gemma-4-26B-A4B-it":            "gemma4-26b.example",
			"thinkingmachines/Inkling-2-Mini":      "inkling2-mini.example",
			"meta-models/Muse-Glimmer-30B":         "glimmer1.example",
			"meta-models/Muse-Glimmer-1.5-30B":     "glimmer15.example",
			"deepseek-ai/DeepSeek-V4.1-Flash-1214": "deepseek.example",
		} {
			w := &wire{responses: []response{ok(chatHello)}}
			m := open(t, w, "modal:"+name)
			_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), history(), nil))
			is.NotError(t, err)
			is.Equal(t, "https://"+host+"/v1/chat/completions", w.requests[0].URL.String())
		}
		is.True(t, openWith(provider.Options{Provider: "modal", Name: "Qwen/Qwen4", Environ: environ}) != nil)
		is.True(t, openWith(provider.Options{Provider: "modal", Name: "thinkingmachines/Inkling-2-Mini",
			Environ: []string{"MODAL_SAMSIN_TOKEN=x", "MODAL_INKLING21_MINI_URL=https://inkling21-mini.example"}}) != nil, "that is another version")
		is.True(t, openWith(provider.Options{Provider: "modal", Name: "meta-models/Muse-Glimmer-1.5-30B",
			Environ: []string{"MODAL_SAMSIN_TOKEN=x", "MODAL_GLIMMER1_URL=https://glimmer1.example"}}) != nil, "that is version 1.0")
	})

	t.Run("does not repeat an address at Modal that is not one", func(t *testing.T) {
		err := openWith(provider.Options{Provider: "modal", Name: "teapot", Environ: []string{"MODAL_SAMSIN_TOKEN=x", "MODAL_TEAPOT_URL=oops-a-key"}})
		is.True(t, !strings.Contains(err.Error(), "oops"), err.Error())
	})
}

const chatHello = `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Hello."}}],"usage":{"prompt_tokens":36,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":30,"created_cache_tokens":4}}}`

func TestModel_Answer(t *testing.T) {
	ask := func(t *testing.T, m *provider.Model) error {
		t.Helper()
		_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), history(), nil))
		return err
	}

	t.Run("sends the key to the provider in a header", func(t *testing.T) {
		for name, header := range map[string]string{"anthropic:kettle": "X-Api-Key", "openai:kettle": "Authorization", "google:kettle": "X-Goog-Api-Key", "hetzner:kettle": "Authorization"} {
			w := &wire{responses: []response{{status: http.StatusTeapot}}}
			is.True(t, ask(t, open(t, w, name)) != nil)
			providerName, _, _ := strings.Cut(name, ":")
			is.Equal(t, "key-of-"+providerName, strings.TrimPrefix(w.requests[0].Header.Get(header), "Bearer "))
			is.True(t, !strings.Contains(w.requests[0].URL.String()+w.bodies[0], "key-of-"))
		}
	})

	t.Run("reports each body as sent, and logs the tokens without the key or what was said", func(t *testing.T) {
		w := &wire{lookUp: lookUps["hetzner"], responses: []response{ok(chatHello)}}
		var log bytes.Buffer
		var sent string
		m, err := provider.Open(t.Context(), provider.Options{
			Provider: "hetzner", Name: "kettle", Environ: environ, Transport: w,
			Sent: func(body []byte) { sent = string(body) },
			Log:  slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})),
		})
		is.NotError(t, err)
		is.NotError(t, ask(t, m))
		is.Equal(t, w.bodies[0], sent)
		is.True(t, strings.Contains(log.String(), "provider=hetzner model=kettle input=36 cached=30 written=4 output=5"), log.String())
		for _, secret := range []string{"key-of", "Hello", "water"} {
			is.True(t, !strings.Contains(log.String(), secret), log.String())
		}
	})

	t.Run("logs what the provider says it left out", func(t *testing.T) {
		for name, test := range map[string]struct{ body, want string }{
			"anthropic": {`{"stop_reason":"end_turn","content":[],"input_transformations":[{"type":"thinking_dropped","path":"messages.1.content.0","reason":"cold"}]}`, `removed="thinking_dropped messages.1.content.0 cold"`},
			"openai":    {`{"status":"completed","output":[],"input_transformations":[{"type":"reasoning_dropped","id":"rs_0","reason":"cold"}]}`, `removed="reasoning_dropped rs_0 cold"`},
		} {
			var log bytes.Buffer
			m, err := provider.Open(t.Context(), provider.Options{
				Provider: name, Name: "kettle", Environ: environ, Transport: &wire{lookUp: lookUps[name], responses: []response{ok(test.body)}},
				Log: slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})),
			})
			is.NotError(t, err)
			is.NotError(t, ask(t, m))
			is.True(t, strings.Contains(log.String(), test.want), log.String())
		}
	})

	t.Run("never repeats a key that the provider quotes", func(t *testing.T) {
		for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden} {
			err := ask(t, open(t, &wire{responses: []response{{status: status, body: `{"error":{"message":"What is key-of-openai?"}}`}}}, "openai:kettle"))
			is.True(t, err != nil)
			is.True(t, !strings.Contains(err.Error(), "key-of"), err.Error())
		}
	})

	t.Run("does not follow a redirect", func(t *testing.T) {
		w := &wire{responses: []response{{status: http.StatusTemporaryRedirect, location: "https://elsewhere.example/"}}}
		is.True(t, ask(t, open(t, w, "openai:kettle")) != nil)
		is.EqualSlice(t, []string{"api.openai.com", "api.openai.com"}, w.hosts)
	})

	t.Run("never repeats a part of the token for Modal, which has two", func(t *testing.T) {
		w := &wire{responses: []response{{status: http.StatusBadRequest, body: `{"error":{"message":"No wk-kettle12 and no ws-secret34"}}`}}}
		m, err := provider.Open(t.Context(), provider.Options{Provider: "modal", Name: "tea/pot", Transport: w,
			Environ: []string{"MODAL_SAMSIN_TOKEN=wk-kettle12.ws-secret34", "MODAL_TEA_POT_URL=https://pot.example"}})
		is.NotError(t, err)
		is.Equal(t, "the provider answered with status 400: No [key] and no [key]", ask(t, m).Error())
	})

	t.Run("never repeats the address of a server at Modal", func(t *testing.T) {
		const model = "modal:google/gemma-4-12B-it"
		w := &wire{failure: &net.DNSError{Err: "no such host", Name: "gemma4.example"}}
		err := ask(t, open(t, w, model))
		is.Equal(t, `error reaching modal: Post "https://[address]/v1/chat/completions": lookup [address]: no such host`, err.Error())
		is.Error(t, w.failure, err)

		// A port is not in the name that is looked up, and a name can be written with capitals.
		m, err := provider.Open(t.Context(), provider.Options{Provider: "modal", Name: "tea/pot", Transport: w,
			Environ: []string{"MODAL_SAMSIN_TOKEN=key-of-modal", "MODAL_TEA_POT_URL=https://Gemma4.example:443"}})
		is.NotError(t, err)
		err = ask(t, m)
		is.True(t, !strings.Contains(strings.ToLower(err.Error()), "gemma4"), err.Error())

		// The answer can also stop on its way.
		w = &wire{responses: []response{{status: http.StatusOK, broken: errors.New("gemma4.example hung up on key-of-modal")}}}
		is.Equal(t, "error reading the answer of modal: [address] hung up on [key]", ask(t, open(t, w, model)).Error())

		err = ask(t, open(t, &wire{responses: []response{{status: http.StatusNotFound, body: "nothing at Gemma4.example"}}}, model))
		is.Equal(t, "the provider answered with status 404: nothing at [address]", err.Error())
	})

	t.Run("keeps nothing of an answer that has the key in it", func(t *testing.T) {
		err := ask(t, open(t, &wire{responses: []response{ok(strings.ReplaceAll(chatHello, "Hello.", "key-of-hetzner"))}}, "hetzner:kettle"))
		is.Equal(t, "the answer has the key in it, so nothing of it is kept", err.Error())
	})

	t.Run("keeps nothing of an answer whose text would change on its way to the records", func(t *testing.T) {
		for _, text := range []string{`a\ud800b`, "a\xffb"} {
			err := ask(t, open(t, &wire{responses: []response{ok(strings.ReplaceAll(chatHello, "Hello.", text))}}, "hetzner:kettle"))
			is.True(t, err != nil, text)
		}
	})

	t.Run("sends nothing that is not UTF-8, since it would have to be changed", func(t *testing.T) {
		w := &wire{}
		m := open(t, w, "openai:kettle")
		for _, p := range []llm.Part{{Kind: llm.ToolCall, Clear: text("a\xffb")}, {Kind: llm.Thought, Model: m.Info(), Opaque: "a\xffb"}} {
			_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{p}, nil))
			is.True(t, err != nil)
		}
		m = open(t, w, "google:kettle")
		_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{{Kind: llm.Message, ByPerson: true, Clear: named("a\xffb.png", file("image/png", "pot"))}}, nil))
		is.True(t, err != nil)
		is.Equal(t, 0, len(w.bodies))
	})

	t.Run("asks again without a setting that the model does not take, and remembers that", func(t *testing.T) {
		w := &wire{responses: []response{
			{status: http.StatusBadRequest, body: `{"error":{"message":"Unsupported parameter: 'reasoning.effort' is not supported with this model."}}`},
			{status: http.StatusBadRequest, body: `{"error":{"message":"max_output_tokens is not supported for this model."}}`},
			ok(openAIHello), ok(openAIHello),
		}}
		m := open(t, w, "openai:kettle")
		is.NotError(t, ask(t, m))
		is.NotError(t, ask(t, m))
		is.Equal(t, 4, len(w.bodies))
		is.True(t, strings.Contains(w.bodies[0], `"reasoning":{`))
		is.True(t, !strings.Contains(w.bodies[1], `"reasoning":{`) && strings.Contains(w.bodies[1], "max_output_tokens"))
		is.True(t, !strings.Contains(w.bodies[2], "max_output_tokens"))
		is.Equal(t, w.bodies[2], w.bodies[3])
	})

	t.Run("keeps its settings when an error only mentions one", func(t *testing.T) {
		w := &wire{responses: []response{{status: http.StatusBadRequest, body: `{"error":{"message":"This model's maximum context length is 10 tokens, and max_tokens is 16000."}}`}}}
		is.True(t, ask(t, open(t, w, "hetzner:kettle")) != nil)
		is.Equal(t, 1, len(w.bodies))
	})

	t.Run("does not ask again when the request is wrong", func(t *testing.T) {
		w := &wire{responses: []response{{status: http.StatusBadRequest, body: `{"error":{"message":"Invalid signature in thinking block."}}`}}}
		err := ask(t, open(t, w, "anthropic:kettle"))
		is.Equal(t, "the provider answered with status 400: Invalid signature in thinking block.", err.Error())
		is.Equal(t, 1, len(w.bodies))
	})

	t.Run("asks a provider that is busy again, but not forever", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			busy := response{status: http.StatusTooManyRequests}
			is.NotError(t, ask(t, open(t, &wire{responses: []response{busy, {status: 529}, ok(anthropicHello)}}, "anthropic:kettle")))
			is.True(t, ask(t, open(t, &wire{responses: []response{busy, busy, busy, busy}}, "anthropic:kettle")) != nil)
		})
	})

	t.Run("waits for a server at Modal that has to start, for ten minutes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			starting := make([]response, 300)
			for i := range starting {
				starting[i].status = http.StatusServiceUnavailable
			}
			is.NotError(t, ask(t, open(t, &wire{responses: append(starting[:100:100], response{status: http.StatusBadGateway}, ok(chatHello))}, "modal:google/gemma-4-12B-it")))

			start := time.Now()
			is.True(t, ask(t, open(t, &wire{responses: starting}, "modal:google/gemma-4-12B-it")) != nil)
			is.True(t, time.Since(start) >= 10*time.Minute)

			// What Modal hosts has no server to start.
			start = time.Now()
			is.True(t, ask(t, open(t, &wire{responses: starting}, "modal:deepseek-ai/DeepSeek-V4.1-Flash-1214")) != nil)
			is.True(t, time.Since(start) < 10*time.Minute)
		})
	})
}

func TestModel_Takes(t *testing.T) {
	takes := func(t *testing.T, m *provider.Model, mimeType string) bool {
		t.Helper()
		takes, err := m.Takes(t.Context(), mimeType)
		is.NotError(t, err)
		return takes
	}

	t.Run("goes by what the API takes", func(t *testing.T) {
		is.True(t, takes(t, open(t, &wire{}, "anthropic:kettle"), "image/gif"))
		is.True(t, !takes(t, open(t, &wire{}, "anthropic:kettle"), "image/heic"))
		is.True(t, takes(t, open(t, &wire{}, "google:kettle"), "image/heic"))
		is.True(t, !takes(t, open(t, &wire{}, "google:kettle"), "image/gif"))
		is.True(t, takes(t, open(t, &wire{}, "openai:kettle"), "image/webp"))
		is.True(t, !takes(t, open(t, &wire{}, "openai:kettle"), "audio/wav"))
	})

	t.Run("goes by what Anthropic says about the model", func(t *testing.T) {
		is.True(t, !takes(t, open(t, &wire{lookUp: `{"capabilities":{}}`}, "anthropic:kettle"), "image/png"))
	})

	t.Run("asks once where the provider does not say", func(t *testing.T) {
		w := &wire{responses: []response{ok(chatHello)}}
		m := open(t, w, "hetzner:kettle")
		is.True(t, !takes(t, m, "audio/wav"))
		is.Equal(t, 0, len(w.bodies))
		is.True(t, takes(t, m, "image/png"))
		is.True(t, takes(t, m, "image/jpeg"))
		is.Equal(t, 1, len(w.bodies))

		m = open(t, &wire{responses: []response{{status: http.StatusBadRequest, body: `{"error":{"message":"kettle is not a multimodal model"}}`}}}, "hetzner:kettle")
		is.True(t, !takes(t, m, "image/png"))
		is.True(t, !takes(t, m, "image/png"))
	})

	t.Run("fails when asking does not settle it", func(t *testing.T) {
		m := open(t, &wire{responses: []response{{status: http.StatusBadRequest, body: `{"error":{"message":"You are out of money"}}`}}}, "hetzner:kettle")
		_, err := m.Takes(t.Context(), "image/png")
		is.True(t, err != nil)
	})
}
