package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// probe is one change to how a finished conversation is sent again.
type probe struct {
	name string
	// only limits the probe to one provider.
	only string
	// not leaves a provider out.
	not string
	// needs is how many pieces with opaque data the conversation must have.
	needs  int
	change func(c *conversation, s *settings)
	// rewrite changes the request after it is built.
	rewrite func(body raw) raw
}

// indices of the pieces of a kind.
func (c *conversation) indices(kind string) []int {
	var found []int
	for i, p := range c.Pieces {
		if p.Kind == kind {
			found = append(found, i)
		}
	}
	return found
}

// remove the pieces for which drop says so.
func (c *conversation) remove(drop func(i int, p piece) bool) {
	var kept []piece
	for i, p := range c.Pieces {
		if !drop(i, p) {
			kept = append(kept, p)
		}
	}
	c.Pieces = kept
}

// withoutReasoning leaves out all reasoning. For Google that is the signatures, which sit on calls and messages.
func withoutReasoning(c *conversation, _ *settings) {
	c.remove(func(_ int, p piece) bool { return p.Kind == kindThought })
	for i := range c.Pieces {
		c.Pieces[i].Opaque = ""
	}
}

// opaque is where the provider's opaque data is: the indices of the pieces that carry it.
func (c *conversation) opaque() []int {
	var found []int
	for i, p := range c.Pieces {
		if p.Opaque != "" {
			found = append(found, i)
		}
	}
	return found
}

// withoutOne leaves out the reasoning of one piece.
func withoutOne(c *conversation, i int) {
	if c.Pieces[i].Kind == kindThought {
		c.remove(func(j int, _ piece) bool { return i == j })
		return
	}
	c.Pieces[i].Opaque = ""
}

func changeID(c *conversation, s *settings, n int) {
	calls := c.indices(kindToolCall)
	if n < 0 {
		n += len(calls)
	}
	s.IDs = map[string]string{c.Pieces[calls[n]].Key: "other_" + c.Pieces[calls[n]].Key}
}

func allIDs(c *conversation, s *settings, id func(n int, p piece) string) {
	s.IDs = map[string]string{}
	for n, i := range c.indices(kindToolCall) {
		s.IDs[c.Pieces[i].Key] = id(n, c.Pieces[i])
	}
}

// reorderArguments puts the two arguments of the first call in the other order, and leaves the spaces as they are.
func reorderArguments(c *conversation, _ *settings) {
	call := &c.Pieces[c.indices(kindToolCall)[0]]
	call.Clear = regexp.MustCompile(`^(\{\s*)("book"\s*:\s*"[^"]*"|"page"\s*:\s*\d+)(\s*,\s*)("book"\s*:\s*"[^"]*"|"page"\s*:\s*\d+)(\s*\})$`).
		ReplaceAllString(call.Clear, "$1$4$3$2$5")
}

// respaceArguments keeps the order of the arguments of the first call, and changes only the spaces.
func respaceArguments(c *conversation, _ *settings) {
	call := &c.Pieces[c.indices(kindToolCall)[0]]
	call.Clear = strings.NewReplacer(`{`, `{  `, `":`, `"  :  `, `}`, `  }`).Replace(call.Clear)
}

var probes = []probe{
	{name: "same again", change: func(*conversation, *settings) {}},

	// Tool call IDs.
	{name: "first ID changed", change: func(c *conversation, s *settings) { changeID(c, s, 0) }},
	{name: "last ID changed", change: func(c *conversation, s *settings) { changeID(c, s, -1) }},
	{name: "first ID changed, drop_block", only: anthropic, change: func(c *conversation, s *settings) { changeID(c, s, 0); s.OnMismatch = "drop_block" }},
	{name: "all IDs changed", change: func(c *conversation, s *settings) {
		allIDs(c, s, func(_ int, p piece) string { return "other_" + p.Key })
	}},
	{name: "no IDs", only: google, change: func(_ *conversation, s *settings) { s.NoCallIDs = true }},

	// Leaving out reasoning.
	{name: "no reasoning", change: withoutReasoning},
	{name: "no reasoning, first ID changed", change: func(c *conversation, s *settings) { withoutReasoning(c, s); changeID(c, s, 0) }},
	{name: "no reasoning, IDs of 1 character", change: func(c *conversation, s *settings) {
		withoutReasoning(c, s)
		allIDs(c, s, func(n int, _ piece) string { return string(rune('a' + n)) })
	}},
	{name: "no reasoning, IDs of 64 characters", change: func(c *conversation, s *settings) {
		withoutReasoning(c, s)
		allIDs(c, s, func(n int, p piece) string { return strings.Repeat(fmt.Sprintf("%s_q%02d", p.Key[7:11], n), 8) })
	}},
	{name: "oldest reasoning left out", needs: 1, change: func(c *conversation, _ *settings) { withoutOne(c, c.opaque()[0]) }},
	{name: "a middle reasoning left out", needs: 3, change: func(c *conversation, _ *settings) { withoutOne(c, c.opaque()[1]) }},
	{name: "newest reasoning left out", needs: 1, change: func(c *conversation, _ *settings) { o := c.opaque(); withoutOne(c, o[len(o)-1]) }},

	// What must be identical.
	{name: "arguments in another order", change: reorderArguments},
	{name: "arguments spaced differently", change: respaceArguments},
	{name: "whole request spaced differently", change: func(*conversation, *settings) {}, rewrite: func(body raw) raw {
		var indented bytes.Buffer
		if err := json.Indent(&indented, []byte(body), "", "    "); err != nil {
			panic(err)
		}
		return raw(indented.String())
	}},
	{name: "system prompt changed", change: func(c *conversation, _ *settings) { c.System += "\nBe kind." }},
	{name: "tool description changed", change: func(c *conversation, _ *settings) { c.ToolDescription += " Quickly." }},
	{name: "first message changed", change: func(c *conversation, _ *settings) { c.Pieces[0].Clear += " Please." }},
	{name: "first result changed", change: func(c *conversation, _ *settings) { c.Pieces[c.indices(kindToolResult)[0]].Clear += " Perhaps." }},
	{name: "space added after first result", change: func(c *conversation, _ *settings) { c.Pieces[c.indices(kindToolResult)[0]].Clear += " " }},
	{name: "first answer changed", change: func(c *conversation, _ *settings) {
		for i := range c.Pieces {
			if p := &c.Pieces[i]; p.Kind == kindMessage && p.By == byAssistant {
				p.Clear += " Perhaps."
				return
			}
		}
	}},
	{name: "own IDs from now on", change: func(_ *conversation, s *settings) { s.OwnIDs = true }},
	// Two ways to say the same.
	{name: "messages as plain strings", change: func(_ *conversation, s *settings) { s.ContentAsString = true }},
	{name: "the person's two messages grouped the other way", change: func(_ *conversation, s *settings) { s.OtherGrouping = true }},
	{name: "each result in its own message", not: openai, change: func(_ *conversation, s *settings) { s.SplitResults = true }},
	{name: "result under another name", only: google, change: func(_ *conversation, s *settings) { s.ResultName = "result" }},
	{name: "results as a list of texts", only: anthropic, change: func(_ *conversation, s *settings) { s.ResultAsBlocks = true }},
	{name: "is_error: false given", only: anthropic, change: func(_ *conversation, s *settings) { s.ExplicitNotError = true }},
	{name: "thought text emptied", only: anthropic, change: func(_ *conversation, s *settings) { s.NoThoughtText = true }},
	{name: "own item IDs", only: openai, change: func(_ *conversation, s *settings) { s.ItemIDs = "own" }},
	{name: "made-up item IDs", only: openai, change: func(_ *conversation, s *settings) { s.ItemIDs = "made-up" }},
	{name: "phase left out", only: openai, change: func(_ *conversation, s *settings) { s.NoPhase = true }},
	{name: "summary left out", only: openai, change: func(_ *conversation, s *settings) { s.NoSummary = true }},
	{name: "readable thoughts sent too", only: google, change: func(_ *conversation, s *settings) { s.ThoughtSummaries = true }},

	{name: "same again, at the end", change: func(*conversation, *settings) {}},
}

// probe sends c again and again, each time with one change. All share one cache, so a probe can read what an earlier one
// wrote: compare it with the probes before it that start the same way, and not only with "same again".
func (l *lab) probe(ctx context.Context, provider, where string, c *conversation, s settings, names ...string) error {
	if s.Verbatim {
		return errors.New("a conversation that is sent back verbatim cannot be probed: the changes would not reach the pieces")
	}
	s.MaxOutput = providers[provider].probeOutput
	unchanged := build(provider, c, s)
	for _, p := range probes {
		if p.only != "" && p.only != provider || p.not == provider || len(names) > 0 && !slices.Contains(names, p.name) {
			continue
		}
		if len(c.opaque()) < p.needs {
			fmt.Printf("%s/%s: skipped, too little reasoning in the conversation\n", where, p.name)
			continue
		}
		changed, changedSettings := c.clone(), s
		p.change(changed, &changedSettings)
		body := build(provider, changed, changedSettings)
		if p.rewrite != nil {
			body = p.rewrite(body)
		}
		control := strings.HasPrefix(p.name, "same again")
		if body == unchanged && !control {
			fmt.Printf("%s/%s: skipped, it changes nothing here\n", where, p.name)
			continue
		}
		_, e, err := l.send(ctx, provider, s.Model, where+"/"+p.name, body)
		if err != nil {
			return err
		}
		if control && e.Status != http.StatusOK {
			return fmt.Errorf("%s/%s: status %d without any change", where, p.name, e.Status)
		}
	}
	return nil
}
