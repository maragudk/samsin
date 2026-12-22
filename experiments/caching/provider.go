package main

import (
	"fmt"
	"net/http"
	"slices"
	"time"
)

const (
	anthropic = "anthropic"
	openai    = "openai"
	google    = "google"
	hetzner   = "hetzner"
	// modal is where servers of our own run, one for each model.
	modal = "modal"
)

// provider is all that the experiments need to know to use one model provider.
type provider struct {
	// keyName is the name of the API key in the file of keys.
	keyName string
	// url is the address to send a request to. For a server of our own it is only the path, and the rest is in the file
	// of keys, under the model's urlName.
	url func(model string, streaming bool) string
	// authorize adds the key, and other headers the provider wants.
	authorize func(header http.Header, key string)
	build     func(c *conversation, s settings) raw
	parse     func(body []byte) (answer, error)
	// stops are the ordinary reasons for an answer to end. Any other ends the run, so that a refusal is not taken
	// for a short answer.
	stops []string
	// capped is the reason for an answer to end that has reached the cap on its length.
	capped string

	// probeOutput caps the answers to probes.
	probeOutput int
	// systemLines and resultLines are how much filler to add to the system prompt and to each tool result.
	systemLines, resultLines int
	// coldStart is how long to wait for a server that has to start first, and answers 503 until it has.
	coldStart time.Duration
	// minimumLines are the sizes of system prompt to look for the smallest cached prompt with.
	minimumLines []int
}

// providers by name. To add one, add it here, with its models in models, a function each to build a request and to
// parse a response, and a function in rebuild.py.
//
// The filler puts every request above the provider's minimum for caching. Gemini 4 also always charges the last 2,050
// tokens in full, so there each tool result is made longer than that. OpenAI sometimes reports no usage at all for an
// answer that is cut off while the model thinks, so its probes get more room. Hetzner caches in blocks, of 2,176 tokens
// for Qwen4 35B and of 4,352 for GLM 5.3 Flash, which is why it has two sets of sizes to look for the smallest prompt with.
// As seen on 2026-12-22, it seems to have several servers, each with a cache of its own. A request found the server of an earlier
// one every time only if they shared about 36,000 characters at the start, so the system prompt alone is longer than that.
var providers = map[string]provider{
	anthropic: {
		keyName: "ANTHROPIC_API_KEY",
		url:     func(string, bool) string { return "https://api.anthropic.com/v1/messages" },
		authorize: func(header http.Header, key string) {
			header.Set("X-Api-Key", key)
			header.Set("Anthropic-Version", "2026-10-21")
			// This adds input_transformations to the response, and allows prefix_mismatch_behavior. It does not
			// change what the model gets.
			header.Set("Anthropic-Beta", "thinking-binding-controls-2026-08-01")
		},
		build: buildAnthropic, parse: parseAnthropic,
		stops: []string{"end_turn", "tool_use", "max_tokens"}, capped: "max_tokens",
		probeOutput: 1, systemLines: 40, minimumLines: []int{0, 1, 6},
	},
	openai: {
		keyName:   "OPENAI_API_KEY",
		url:       func(string, bool) string { return "https://api.openai.com/v1/responses" },
		authorize: func(header http.Header, key string) { header.Set("Authorization", "Bearer "+key) },
		build:     buildOpenAI, parse: parseOpenAI,
		stops: []string{"completed", "max_output_tokens"}, capped: "max_output_tokens",
		probeOutput: 200, systemLines: 50, minimumLines: []int{20, 27, 33, 40},
	},
	google: {
		keyName: "GOOGLE_API_KEY",
		url: func(model string, streaming bool) string {
			method := ":generateContent"
			if streaming {
				method = ":streamGenerateContent?alt=sse"
			}
			return "https://generativelanguage.googleapis.com/v1beta/models/" + model + method
		},
		authorize: func(header http.Header, key string) { header.Set("X-Goog-Api-Key", key) },
		build:     buildGoogle, parse: parseGoogle,
		stops: []string{"STOP", "MAX_TOKENS"}, capped: "MAX_TOKENS",
		probeOutput: 1, systemLines: 170, resultLines: 85, minimumLines: []int{45, 60, 80, 110, 150},
	},
	hetzner: {
		keyName:   "HETZNER_API_KEY",
		url:       func(string, bool) string { return "https://inference.hetzner.com/v1/chat/completions" },
		authorize: func(header http.Header, key string) { header.Set("Authorization", "Bearer "+key) },
		build:     buildChat(hetzner), parse: parseChat(hetzner),
		stops: []string{"stop", "tool_calls", "length"}, capped: "length",
		probeOutput: 1, systemLines: 320, resultLines: 85, minimumLines: []int{60, 65, 67, 70, 145, 150, 155, 160},
	},
	modal: {
		keyName:   "MODAL_SAMSIN_TOKEN",
		url:       func(string, bool) string { return "/v1/chat/completions" },
		authorize: func(header http.Header, key string) { header.Set("Authorization", "Bearer "+key) },
		build:     buildChat(modal), parse: parseChat(modal),
		stops: []string{"stop", "tool_calls", "length"}, capped: "length",
		probeOutput: 1, systemLines: 80, resultLines: 20, coldStart: 20 * time.Minute, minimumLines: []int{0, 1, 2, 4, 8, 16, 32},
	},
}

// plainThoughts is whether a provider's models give their thoughts as plain text, and take them back, whichever of them
// thought it.
func plainThoughts(provider string) bool {
	return provider == hetzner || provider == modal
}

// build is the request body for the next turn of c.
func build(provider string, c *conversation, s settings) raw {
	return providers[provider].build(c, s)
}

// checkStop is an error if an answer ended in any other way than by being done, calling a tool, or reaching the cap.
func checkStop(provider string, a answer) error {
	if slices.Contains(providers[provider].stops, a.Stop) {
		return nil
	}
	return fmt.Errorf("the answer ended with %q %s; read the response before sending more", a.Stop, a.StopDetails)
}

// model is a model's provider, and its prices in US dollars per million tokens, as published on 2026-12-22 for short
// prompts at the standard rate.
type model struct {
	provider                   string
	input, read, write, output float64

	// perHour is what a server of our own costs in US dollars while it runs, whatever it is asked, and urlName the name of
	// its address in the file of keys.
	perHour float64
	urlName string
}

// models by the name the provider knows them under. Google charges nothing extra for cache writes until 2027-01-12, and
// Hetzner nothing at all. Hetzner's prices are in euros, without VAT, at the European Central Bank's rate of 2026-12-21,
// 1.0707 US dollars for a euro.
var models = map[string]model{
	"claude-fable-5-2":  {provider: anthropic, input: 8, read: 0.20, write: 10, output: 40},
	"claude-opus-5-6":   {provider: anthropic, input: 4, read: 0.20, write: 5, output: 20},
	"claude-sonnet-5-6": {provider: anthropic, input: 2, read: 0.10, write: 2.50, output: 10},
	"claude-haiku-5-5":  {provider: anthropic, input: 0.10, read: 0.01, write: 0.125, output: 0.50},
	"gpt-6.3-astra":     {provider: openai, input: 8, read: 0.40, write: 10, output: 40},
	"gpt-6.2-sol":       {provider: openai, input: 2, read: 0.10, write: 2.50, output: 10},
	"gpt-6-luna":        {provider: openai, input: 0.10, read: 0.01, write: 0.125, output: 0.50},
	"gemini-4-carbon":   {provider: google, input: 4, read: 0.20, write: 4, output: 20},
	"gemini-4-neon":     {provider: google, input: 3, read: 0.15, write: 3, output: 15},

	"Qwen/Qwen4-35B-A3B":    {provider: hetzner, input: 0.055 * 1.0707, read: 0.01 * 1.0707, write: 0.055 * 1.0707, output: 0.33 * 1.0707},
	"zai-org/GLM-5.3-Flash": {provider: hetzner, input: 0.10 * 1.0707, read: 0.025 * 1.0707, write: 0.10 * 1.0707, output: 0.40 * 1.0707},

	// The GPU is 2.69 an hour for Gemma 4 26B, and 1.99 for the other two. The rest is what Modal billed for the processor
	// and the memory.
	"google/gemma-4-12B-it":           {provider: modal, perHour: 2.10, urlName: "MODAL_GEMMA4_URL"},
	"google/gemma-4-26B-A4B-it":       {provider: modal, perHour: 2.80, urlName: "MODAL_GEMMA4_26B_URL"},
	"thinkingmachines/Inkling-2-Mini": {provider: modal, perHour: 2.10, urlName: "MODAL_INKLING2_MINI_URL"},
}

func providerOf(name string) string {
	return models[name].provider
}

// cost of a request in US dollars.
func cost(name string, u usage) float64 {
	m := models[name]
	plain := u.Input - u.Read - u.Write
	return (float64(plain)*m.input + float64(u.Read)*m.read + float64(u.Write)*m.write + float64(u.Output)*m.output) / 1e6
}
