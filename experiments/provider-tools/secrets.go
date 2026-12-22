package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// secretMembers are the members of a tool's declaration that hold a secret, at any depth. The list is what the
// providers' documentation names for their MCP tools. It is the weak point of any rule that says "leave the secret
// out": the app has to know every such member of every provider.
var secretMembers = []string{"authorization", "authorization_token", "headers", "api_key"}

// withoutSecrets is a declaration without the members that hold a secret, and whether it held any.
func withoutSecrets(declaration raw) (raw, bool) {
	fields := members(string(declaration))
	if fields == nil {
		return declaration, false
	}
	var pairs []any
	removed := false
	for _, m := range fields {
		if slices.Contains(secretMembers, m.name) {
			removed = true
			continue
		}
		value, inside := withoutSecrets(m.value)
		removed = removed || inside
		pairs = append(pairs, m.name, value)
	}
	return obj(pairs...), removed
}

// standIn is in the place of a secret. It is not one.
const standIn = "STAND-IN-NOT-A-SECRET"

// secrets writes the tool set that each candidate would hold for a tool whose declaration carries a secret, with the
// secret left out, and prints the records. Nothing is sent anywhere.
func secrets(dir, sketches string) error {
	declaration := raw(`{"type":"mcp","server_label":"harbour","server_url":"https://mcp.example.com/harbour","authorization":"` + standIn + `","require_approval":"never"}`)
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
