package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// withoutSecrets is a declaration without the members that hold a secret, at any depth, and whether it held any. The
// names are what the providers' documentation gives for their MCP tools. They are the weak point of any rule that says
// "leave the secret out": the app has to know every such member of every provider.
func withoutSecrets(declaration raw) (raw, bool) {
	removed := false
	if strings.HasPrefix(strings.TrimSpace(string(declaration)), "[") {
		var elements []json.RawMessage
		if err := json.Unmarshal([]byte(declaration), &elements); err != nil {
			return declaration, false
		}
		clean := make([]raw, len(elements))
		for i, element := range elements {
			var inside bool
			clean[i], inside = withoutSecrets(raw(element))
			removed = removed || inside
		}
		if len(clean) == 0 {
			return declaration, false
		}
		return arr(clean...), removed
	}
	fields := members(string(declaration))
	if fields == nil {
		return declaration, false
	}
	var pairs []any
	for _, m := range fields {
		if slices.Contains([]string{"authorization", "authorization_token", "headers", "api_key"}, strings.ToLower(m.name)) {
			removed = true
			continue
		}
		value, inside := withoutSecrets(m.value)
		removed = removed || inside
		pairs = append(pairs, m.name, value)
	}
	return obj(pairs...), removed
}

// secrets writes the tool set that each candidate would hold for a tool whose declaration carries a secret, with the
// secret left out, and prints the records. Nothing is sent anywhere.
func secrets(dir, sketches string) error {
	declaration := raw(`{"type":"mcp","server_label":"harbour","server_url":"https://mcp.example.com/harbour","authorization":"STAND-IN-NOT-A-SECRET","require_approval":"never"}`)
	clean, removed := withoutSecrets(declaration)
	fmt.Printf("as sent:   %s\nas stored: %s\nremoved a secret: %v\n\n", declaration, clean, removed)
	for _, name := range []string{"plain", "kinds", "item"} {
		c := candidates[name]
		conv, err := newConversation(filepath.Join(dir, name), c, sketches)
		if err != nil {
			return err
		}
		sent := declared(openai, offer{Functions: []function{readPage}}, settings{BuiltIn: []raw{clean}})
		if err := conv.offered(openai, []function{readPage}, []raw{clean}, sent); err != nil {
			return err
		}
		set, ok := conv.sets[openai]
		if !ok {
			fmt.Printf("%s: no tool set\n\n", name)
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name, "tools", keyOf(set.URI)+".json"))
		if err != nil {
			return err
		}
		fmt.Printf("%s:\n%s\n\n", name, data)
	}
	return nil
}

// examples writes the records that each candidate makes of the made-up answers in testdata, one directory for each
// candidate and answer, and prints where they are. Nothing is sent anywhere.
func examples(dir, sketches, testdata string) error {
	answers := []struct{ model, tool, file string }{
		{"gpt-6-luna", toolSearch, "openai-search"},
		{"gpt-6-luna", toolCode, "openai-code"},
		{"gpt-6-luna", toolShell, "openai-shell"},
		{"claude-haiku-5-5", toolSearch, "anthropic-search"},
		{"claude-haiku-5-5", toolCode, "anthropic-code"},
		{"claude-haiku-5-5", toolShell, "anthropic-shell"},
		{"gemini-helium", toolSearch, "google-search"},
		{"gemini-helium", toolCode, "google-code"},
	}
	for _, name := range []string{"plain", "kinds", "kinds-id", "item"} {
		for _, a := range answers {
			body, err := os.ReadFile(filepath.Join(testdata, a.file+".json"))
			if err != nil {
				return err
			}
			provider := providerOf(a.model)
			r, err := providers[provider].parse(body)
			if err != nil {
				return err
			}
			sc := newScenario(a.tool, "MADEUPNONCE1", 1, false)
			s, err := app(a.model, a.tool, sc)
			if err != nil {
				return err
			}
			to := filepath.Join(dir, name, a.file)
			if err := os.RemoveAll(to); err != nil {
				return err
			}
			conv, err := newConversation(to, candidates[name], sketches)
			if err != nil {
				return err
			}
			if err := conv.say(sc.turns[0]); err != nil {
				return err
			}
			if err := conv.offered(provider, []function{readPage}, s.BuiltIn, declared(provider, offer{Functions: []function{readPage}}, s)); err != nil {
				return err
			}
			calls, err := conv.answer(a.model, r.Items)
			if err != nil {
				return err
			}
			for _, call := range calls {
				if err := conv.result(a.model, call.call, sc.run(provider, call.item)); err != nil {
					return err
				}
			}
			fmt.Println(to)
		}
	}
	return nil
}
