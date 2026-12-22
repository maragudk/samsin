package main

import (
	"encoding/json"
	"net/http"
	"regexp"
)

const (
	anthropic = "anthropic"
	openai    = "openai"
	google    = "google"
	hetzner   = "hetzner"
)

// provider is what the experiments need to know to send a request to one model provider.
type provider struct {
	// keyName is the name of the API key in the file of keys.
	keyName string
	url     func(model string) string
	// authorize adds the key, and other headers the provider wants.
	authorize func(header http.Header, key string)
	parse     func(body []byte) (reply, error)
	// systemLines is how much filler the system prompt gets, so that every request is above the provider's minimum for
	// caching.
	systemLines int
}

// providers by name.
var providers = map[string]provider{
	anthropic: {
		keyName: "ANTHROPIC_API_KEY",
		url:     func(string) string { return "https://api.anthropic.com/v1/messages" },
		authorize: func(header http.Header, key string) {
			header.Set("X-Api-Key", key)
			header.Set("Anthropic-Version", "2026-10-21")
			// This adds input_transformations to the response. It does not change what the model gets.
			header.Set("Anthropic-Beta", "thinking-binding-controls-2026-08-01")
		},
		parse: parseAnthropic, systemLines: 60,
	},
	openai: {
		keyName:   "OPENAI_API_KEY",
		url:       func(string) string { return "https://api.openai.com/v1/responses" },
		authorize: func(header http.Header, key string) { header.Set("Authorization", "Bearer "+key) },
		parse:     parseOpenAI, systemLines: 50,
	},
	google: {
		keyName: "GOOGLE_API_KEY",
		url: func(model string) string {
			return "https://generativelanguage.googleapis.com/v1beta/models/" + model + ":generateContent"
		},
		authorize: func(header http.Header, key string) { header.Set("X-Goog-Api-Key", key) },
		parse:     parseGoogle, systemLines: 170,
	},
	hetzner: {
		keyName:   "HETZNER_API_KEY",
		url:       func(string) string { return "https://inference.hetzner.com/v1/chat/completions" },
		authorize: func(header http.Header, key string) { header.Set("Authorization", "Bearer "+key) },
		parse:     parseChat, systemLines: 20,
	},
}

// model is a model's provider, and its prices in US dollars per million tokens, as published on 2026-12-22 for short
// prompts at the standard rate.
type model struct {
	provider                   string
	input, read, write, output float64
}

// models by the name the provider knows them under. Hetzner's prices are in euros, without VAT, at the European Central
// Bank's rate of 2026-12-21, 1.0707 US dollars for a euro.
var models = map[string]model{
	"claude-opus-5-6":    {provider: anthropic, input: 4, read: 0.20, write: 5, output: 20},
	"claude-sonnet-5-6":  {provider: anthropic, input: 2, read: 0.10, write: 2.50, output: 10},
	"claude-haiku-5-5":   {provider: anthropic, input: 0.10, read: 0.01, write: 0.125, output: 0.50},
	"gpt-6.2-sol":        {provider: openai, input: 2, read: 0.10, write: 2.50, output: 10},
	"gpt-6-luna":         {provider: openai, input: 0.10, read: 0.01, write: 0.125, output: 0.50},
	"gemini-4-neon":      {provider: google, input: 3, read: 0.15, write: 3, output: 15},
	"gemini-helium":      {provider: google, input: 1.50, read: 0.075, write: 1.50, output: 7.50},
	"Qwen/Qwen4-35B-A3B": {provider: hetzner, input: 0.055 * 1.0707, read: 0.01 * 1.0707, write: 0.055 * 1.0707, output: 0.33 * 1.0707},
}

func providerOf(name string) string {
	return models[name].provider
}

// cost of a request in US dollars: its tokens, and the fees for the calls to tools that the provider ran.
func cost(name string, u usage, items []item) float64 {
	m := models[name]
	plain := u.Input - u.Read - u.Write
	sum := (float64(plain)*m.input + float64(u.Read)*m.read + float64(u.Write)*m.write + float64(u.Output)*m.output) / 1e6
	// The fees for tools that a provider runs, in US dollars, on top of the tokens, as published on 2026-12-22.
	// OpenAI and Anthropic charge 10 dollars for 1,000 web searches. Google charges 14 dollars for 1,000 search queries
	// after 5,000 free ones a month, and the free ones are counted here as if they were charged. OpenAI charges 0.03 for a
	// container of 1 GiB for its code interpreter, counted here for every response that ran code, which is more than it was.
	// Anthropic's code execution has free hours that these experiments stay far below, and Google's is charged in tokens.
	fees := map[string]map[string]float64{
		openai:    {toolSearch: 0.010, toolCode: 0.03},
		anthropic: {toolSearch: 0.010},
		google:    {toolSearch: 0.014},
	}
	ranCode := false
	for _, it := range items {
		if it.Kind != kindCall || it.Run != runProvider {
			continue
		}
		switch it.Tool {
		case toolSearch:
			// Google counts the queries of a call, the others the call.
			var asked struct{ Queries []string }
			_ = json.Unmarshal([]byte(it.Clear), &asked)
			sum += fees[m.provider][toolSearch] * float64(max(1, len(asked.Queries)))
		case toolCode:
			ranCode = true
		}
	}
	if ranCode {
		sum += fees[m.provider][toolCode]
	}
	return sum
}

// citesTerms matches what a provider says when a request is not allowed under its terms, as opposed to an ordinary
// refusal by the model.
var citesTerms = regexp.MustCompile(`(?i)\bterms\b|usage polic|acceptable use|not allowed|not permitted|violat`)

// citesTermsInError matches the same in the message of a rejected request. A rejection says "not allowed" of a field
// too, so those words do not count there.
var citesTermsInError = regexp.MustCompile(`(?i)\bterms\b|usage polic|acceptable use|violat`)
