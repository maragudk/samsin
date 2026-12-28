// Package provider has the models of Anthropic, OpenAI, Google, Hetzner, and at Modal, on servers of our own or hosted by Modal, over plain HTTP.
//
// Each provider's API has a function that builds a request and one that takes the pieces out of a response. What a
// request holds follows from the rules in the documentation of [llm], so that the same records give the same bytes.
//
// # What is kept as opaque data
//
// It is what the provider sent, as text, without a wrapping of our own where the provider sent a single string:
//
//   - Anthropic: the signature of a thought. A redacted thought has no readable text, and its opaque data is the whole
//     block as received, a JSON object.
//   - OpenAI: the encrypted_content of a reasoning item, on the last of its summaries, each of which is a thought. For a message, a JSON object with its phase, such as
//     {"phase":"final_answer"}, and with "refusal":true if the text came as a refusal.
//   - Google: the thoughtSignature, on the part it came with: a thought, a text, an image, or a tool call.
//   - Hetzner and Modal: nothing, since their models think in plain text.
//
// # Who is sent the name of a file
//
// Google, with an image, as its displayName. The others have no field for the name of an image, and images are the only
// files that are sent.
package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"maragu.dev/samsin/llm"
)

// Names of the providers, as a model record holds them.
func Names() []string {
	return []string{"anthropic", "openai", "google", "hetzner", "modal"}
}

type Options struct {
	// Provider is one of [Names].
	Provider string
	// Name is how the provider knows the model.
	Name string
	// Environ is the environment, as from [os.Environ]. It has the keys, named ANTHROPIC_API_KEY, OPENAI_API_KEY,
	// GOOGLE_API_KEY, HETZNER_API_KEY, and MODAL_SAMSIN_TOKEN. It also has the address of each model at Modal, named
	// MODAL_<MODEL>_URL, with words of the model's name.
	Environ []string
	// Sent is optional. It is called with the body of each request for an answer, exactly as sent, and once if the request
	// has to be sent again because the provider is busy.
	Sent func(body []byte)
	// Log is optional. It gets the tokens that each request took, and never a credential or what was said.
	Log *slog.Logger
	// Transport is optional. If nil, it is [http.DefaultTransport].
	Transport http.RoundTripper
}

// Open a model. The provider is asked whether it has the model, except at Modal, where asking could start a server.
func Open(ctx context.Context, opts Options) (*Model, error) {
	if opts.Name == "" || strings.ContainsFunc(opts.Name, unicode.IsSpace) {
		return nil, fmt.Errorf("%q is not the name of a model", opts.Name)
	}
	if opts.Sent == nil {
		opts.Sent = func([]byte) {}
	}
	if opts.Log == nil {
		opts.Log = slog.New(slog.DiscardHandler)
	}
	m := &Model{
		info: llm.Info{Name: opts.Name, Provider: opts.Provider},
		sent: opts.Sent,
		log:  opts.Log.With("provider", opts.Provider, "model", opts.Name),
		client: &http.Client{
			Timeout:   10 * time.Minute,
			Transport: opts.Transport,
			// A redirect would take the key along to another address.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		settings: settings{effort: true, limit: true},
	}

	var open func(ctx context.Context, m *Model) error
	keyName := strings.ToUpper(opts.Provider) + "_API_KEY"
	switch opts.Provider {
	case "anthropic":
		open = openAnthropic
	case "openai":
		open = openOpenAI
	case "google":
		open = openGoogle
	case "hetzner":
		open = openHetzner
	case "modal":
		keyName = "MODAL_SAMSIN_TOKEN"
		address, err := modalAddress(opts.Environ, opts.Name)
		if err != nil {
			return nil, err
		}
		open = func(_ context.Context, m *Model) error {
			u, err := url.Parse(address)
			if err != nil {
				return err
			}
			// The name can come back in another case.
			m.hiddenHost = regexp.MustCompile("(?i)" + regexp.QuoteMeta(u.Hostname()))
			return openModal(m, address)
		}
	default:
		return nil, fmt.Errorf("there is no provider %q. There are %v", opts.Provider, strings.Join(Names(), ", "))
	}
	if m.key = getenv(opts.Environ, keyName); m.key == "" {
		return nil, fmt.Errorf("%v is not set in the environment", keyName)
	}
	if err := open(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func getenv(environ []string, name string) string {
	for _, line := range slices.Backward(environ) {
		if value, ok := strings.CutPrefix(line, name+"="); ok {
			return value
		}
	}
	return ""
}

// modalAddress of the server for the model. Each address at Modal has one model, and a variable named
// MODAL_<MODEL>_URL. The variable is the model's if each word of <MODEL> is in the model's name, whatever punctuation the
// name has in between. A word that ends in a number has to have all of it, so GLIMMER1 is not in Muse-Glimmer-1.5. The
// variable with the most letters is taken, so MODAL_GEMMA4_26B_URL goes before MODAL_GEMMA4_URL.
func modalAddress(environ []string, model string) (string, error) {
	letters := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}

	fullName := model
	if model == "meta-models/Muse-Glimmer-30B" {
		// This is Muse Glimmer 1.0, whose name leaves out the version. The variable has it: MODAL_GLIMMER1_URL.
		fullName = "meta-models/Muse-Glimmer-1-30B"
	}
	has := func(word string) bool {
		word = letters(word)
		pattern := `(?i)` + strings.Join(strings.Split(word, ""), `[^\pL\pN]*`)
		if strings.TrimRight(word, "0123456789") != word {
			pattern += `([^\pN.]|$)`
		}
		return regexp.MustCompile(pattern).MatchString(fullName)
	}

	var names []string
	var best, address string
	for _, line := range environ {
		name, value, _ := strings.Cut(line, "=")
		words, ok := strings.CutPrefix(name, "MODAL_")
		if !ok {
			continue
		}
		if words, ok = strings.CutSuffix(words, "_URL"); !ok {
			continue
		}
		names = append(names, name)
		fits := !slices.ContainsFunc(strings.Split(words, "_"), func(word string) bool {
			return !has(word)
		})
		if fits && len(letters(words)) > len(letters(best)) {
			best, address = words, value
		}
	}
	if best == "" {
		return "", fmt.Errorf("no server at Modal has the model %v. The environment has %v", model, strings.Join(names, ", "))
	}
	// The address is left out of the error, in case a key was put there by mistake.
	address = strings.TrimRight(address, "/")
	if u, err := url.Parse(address); err != nil || u.Host == "" || address != "https://"+u.Host {
		return "", fmt.Errorf("MODAL_%v_URL is not just https:// and a host", best)
	}
	return address, nil
}

// settings that not every model takes.
type settings struct {
	// thinking is how to ask for thoughts, in the provider's own word, where it has several.
	thinking string
	// effort is whether to say how much to think.
	effort bool
	// limit is whether to limit the length of the answer.
	limit bool
}

// maxOutput is the most tokens in an answer, thoughts included, where a limit can be set.
const maxOutput = 16_000

// Model at a provider.
type Model struct {
	info   llm.Info
	key    string
	sent   func(body []byte)
	log    *slog.Logger
	client *http.Client

	// url for an answer, and authorize adds the key to a request, with the other headers that the provider wants.
	url       string
	authorize func(header http.Header, key string)
	build     func(name string, req llm.Request, s settings) (raw, error)
	parse     func(body []byte) (answer, error)
	// images are the MIME types of images that the API takes.
	images []string
	// askImages is set if only a request shows whether the model takes images.
	askImages bool
	// starts is set if the server may have to start first, and answers 503 until it has.
	starts bool
	// hiddenHost is the name of the host of a server at Modal, without its port. It is left out of errors.
	hiddenHost *regexp.Regexp

	mu       sync.Mutex
	settings settings
	// takesImages is nil until it is known.
	takesImages *bool
}

func (m *Model) Info() llm.Info {
	return m.info
}

// answer is what is taken from a response.
type answer struct {
	pieces []llm.Piece
	usage  usage
	// removed is what the provider says it left out of the request, or let through though it did not fit.
	removed []string
}

// usage in tokens, in the same terms for all providers.
type usage struct {
	// input is the whole prompt: read from the cache, written to it, and neither.
	input, cached, written int
	// output includes thoughts.
	output int
}

// Answer the request.
func (m *Model) Answer(ctx context.Context, req llm.Request) ([]llm.Piece, error) {
	if err := checkText(req); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for {
		body, err := m.build(m.info.Name, req, m.settings)
		if err != nil {
			return nil, fmt.Errorf("error building the request: %w", err)
		}
		m.sent([]byte(body))
		start := time.Now()
		res, err := m.post(ctx, []byte(body))
		if err != nil {
			if refused, ok := errors.AsType[*apiError](err); ok {
				if setting := m.settings.dropUnsupported(refused); setting != "" {
					m.log.Debug("The model does not take a setting, asking without it", "setting", setting)
					continue
				}
			}
			return nil, err
		}
		a, err := m.parse(res)
		m.log.Debug("Answer from the model", "input", a.usage.input, "cached", a.usage.cached, "written", a.usage.written,
			"output", a.usage.output, "removed", strings.Join(a.removed, "; "), "duration", time.Since(start).Round(time.Millisecond))
		if err != nil {
			return nil, err
		}
		return a.pieces, nil
	}
}

// dropUnsupported setting that the error says is not supported, and return its name, or nothing if there is none.
func (s *settings) dropUnsupported(err *apiError) string {
	message := strings.ToLower(err.message)
	if err.status != http.StatusBadRequest || !strings.Contains(message, "not supported") && !strings.Contains(message, "unsupported") {
		return ""
	}
	names := func(settings ...string) bool {
		return slices.ContainsFunc(settings, func(setting string) bool { return strings.Contains(message, setting) })
	}
	switch {
	case s.effort && names("reasoning.effort", "reasoning_effort", "reasoning.summary", "thinking level", "thinking_level"):
		s.effort = false
		return "effort"
	case s.limit && names("max_output_tokens", "maxoutputtokens", "max_tokens", "max_completion_tokens"):
		s.limit = false
		return "limit"
	}
	return ""
}

// Takes images in the common formats, if the model takes images at all. Where the provider does not say, it is asked once,
// with a tiny one.
func (m *Model) Takes(ctx context.Context, mimeType string) (bool, error) {
	if !slices.Contains(m.images, mimeType) {
		return false, nil
	}
	if !m.askImages {
		return true, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.takesImages == nil {
		var tiny bytes.Buffer
		if err := png.Encode(&tiny, image.NewGray(image.Rect(0, 0, 64, 64))); err != nil {
			return false, fmt.Errorf("error making an image: %w", err)
		}
		body, err := m.build(m.info.Name, llm.Request{Messages: []llm.ConversationMessage{{Role: llm.RolePerson, Parts: []llm.Part{
			{Kind: llm.Message, ByPerson: true, Clear: &llm.Content{File: &llm.File{MIMEType: "image/png", Data: tiny.Bytes()}}},
			{Kind: llm.Message, ByPerson: true, Clear: &llm.Content{Text: "Say ok."}},
		}}}}, settings{limit: true})
		if err != nil {
			return false, err
		}
		_, err = m.post(ctx, []byte(body))
		refused, isRefused := errors.AsType[*apiError](err)
		switch {
		case err == nil:
			m.takesImages = new(true)
		case isRefused && refused.status == http.StatusBadRequest && strings.Contains(strings.ToLower(refused.message), "multimodal"):
			m.takesImages = new(false)
		default:
			return false, fmt.Errorf("error asking whether %v takes images: %w", m.info.Name, err)
		}
		m.log.Debug("Asked whether the model takes images", "takes", *m.takesImages)
	}
	return *m.takesImages, nil
}
