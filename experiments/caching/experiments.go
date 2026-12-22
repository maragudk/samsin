package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// switches holds one conversation where each turn goes to the next model, and starts over with the first. Every
// request holds everything that is stored, with the reasoning of the provider it goes to, and no other's.
func (l *lab) switches(ctx context.Context, models []string) error {
	c := newConversation(google)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: greeting})
	l.step = 0
	turns := append(slices.Clone(userTurns), `How many lamps are there on both quays together, and what is that number in Roman numerals? Answer in one short sentence.`,
		`Which was larger: the number of frayed ropes, or the number of pints that the south quay burns in a night? Answer in one short sentence.`,
		`What did the page in the book "ropes" say a new rope costs? Answer in one short sentence.`)
	for turn, text := range turns {
		model := models[turn%len(models)]
		if err := l.talk(ctx, providerOf(model), fmt.Sprintf("turn %d", turn+1), c, settings{Model: model, MaxOutput: maxOutput}, text); err != nil {
			return err
		}
	}
	return l.save(c, "switches")
}

// handover lets the first model make a tool call, and sends the result to each of the others.
func (l *lab) handover(ctx context.Context, models []string) error {
	first := providerOf(models[0])
	c := newConversation(google)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: userTurns[0]})
	a, _, err := l.send(ctx, first, models[0], "call", build(first, c, settings{Model: models[0], MaxOutput: maxOutput}))
	if err != nil {
		return err
	}
	calls := 0
	for _, p := range a.Pieces {
		if p = c.add(p); p.Kind == kindToolCall {
			calls++
			c.add(piece{By: byAssistant, Kind: kindToolResult, Call: p.Key, Clear: readPage(p.Clear, providers[google].resultLines)})
		}
	}
	if calls != 1 {
		return fmt.Errorf("%d calls, want 1", calls)
	}
	for _, model := range models[1:] {
		provider := providerOf(model)
		s := settings{Model: model, MaxOutput: maxOutput}
		if _, _, err := l.send(ctx, provider, model, "result", build(provider, c, s)); err != nil {
			return err
		}
		if provider != google {
			continue
		}
		for _, dummy := range []string{"skip_thought_signature_validator", "context_engineering_is_the_way_to_go"} {
			s.DummySignature = dummy
			if _, _, err := l.send(ctx, provider, model, "result, "+dummy, build(provider, c, s)); err != nil {
				return err
			}
		}
	}
	return nil
}

// builders has a second builder, in another language, make the next request of a stored conversation from the file it
// is stored in, and compares it with ours byte for byte. Then both are sent, ours first.
func (l *lab) builders(ctx context.Context, model, script string) error {
	provider := providerOf(model)
	s := settings{Model: model, MaxOutput: maxOutput}
	c := newConversation(provider)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: greeting + " It is about ropes & <lamps>, \u2028 \"æøå\", and a\ttab."})
	l.step = 0
	for _, text := range userTurns {
		if err := l.talk(ctx, provider, "first builder", c, s, text); err != nil {
			return err
		}
	}
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: goodbye})
	if err := l.save(c, "builders"); err != nil {
		return err
	}

	ours := build(provider, c, s)
	cmd := exec.CommandContext(ctx, "python3", "-I", script, provider, model, fmt.Sprint(maxOutput), filepath.Join(l.out, l.group, "builders.stored.json"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	theirs, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%w: %s", err, stderr.String())
	}
	fmt.Printf("  bytes: %d and %d, identical: %t\n", len(ours), len(theirs), string(ours) == string(theirs))
	if string(ours) != string(theirs) {
		return errors.New("the builders disagree")
	}
	for _, request := range []struct {
		label string
		body  raw
	}{{"first builder/last", ours}, {"second builder/last", raw(theirs)}} {
		if _, _, err := l.send(ctx, provider, model, request.label, request.body); err != nil {
			return err
		}
	}
	return nil
}

// stream has the last answer of a turn streamed by Google, puts its text back together as one message, and goes on.
func (l *lab) stream(ctx context.Context, model string) error {
	if providerOf(model) != google {
		return errors.New("the stream experiment is for Google's models")
	}
	s := settings{Model: model, MaxOutput: maxOutput}
	c := newConversation(google)
	// The next message is longer than the 2,050 tokens at the end that Gemini 4 always charges in full, so that the
	// answer before it can be read from the cache.
	next := goodbye + lines("Note", 85)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: `Work out the remainder when 7 to the power of 23 is divided by 10, step by step, and then tell me a story of about 200 words about a gull of that age.`})
	l.streaming = true
	a, e, err := l.send(ctx, google, model, "streamed answer", build(google, c, s))
	l.streaming = false
	if err != nil {
		return err
	}
	if e.Status != http.StatusOK || a.Stop == providers[google].capped {
		return errors.New("the streamed answer was refused or cut off")
	}
	for i, p := range a.Pieces {
		fmt.Printf("  part %d: %s, %d bytes, signature: %t\n", i+1, p.Kind, len(p.Clear), p.Opaque != "")
	}

	apart := c.clone()
	whole := piece{By: byAssistant, Provider: google, Kind: kindMessage}
	for _, p := range a.Pieces {
		if p.Kind != kindMessage {
			continue
		}
		apart.add(p)
		whole.Clear += p.Clear
		if whole.Opaque != "" && p.Opaque != "" {
			return errors.New("the streamed answer has more than one signature")
		}
		whole.Opaque += p.Opaque
	}
	c.add(whole)
	for _, version := range []struct {
		label string
		c     *conversation
	}{{"as one message", c}, {"as received, in chunks", apart}, {"as one message, again", c}} {
		continued := version.c.clone()
		continued.add(piece{By: byPerson, Kind: kindMessage, Clear: next})
		if _, _, err := l.send(ctx, google, model, version.label, build(google, continued, s)); err != nil {
			return err
		}
	}
	c.Pieces[len(c.Pieces)-1].Opaque = ""
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: next})
	_, _, err = l.send(ctx, google, model, "as one message, without the signature", build(google, c, s))
	return err
}

// minimum sends prompts of growing size twice each, to find where caching starts.
func (l *lab) minimum(ctx context.Context, model string) error {
	provider := providerOf(model)
	for _, size := range providers[provider].minimumLines {
		c := newConversation(provider)
		c.System = c.System[:strings.Index(c.System, "\nHouse rule")] + lines("House rule", size)
		c.add(piece{By: byPerson, Kind: kindMessage, Clear: goodbye})
		for i := range 2 {
			if _, _, err := l.send(ctx, provider, model, fmt.Sprintf("%d lines/%d", size, i+1), build(provider, c, settings{Model: model, MaxOutput: maxOutput})); err != nil {
				return err
			}
			time.Sleep(2 * time.Second)
		}
	}
	return nil
}

// lifetime sends the same request three times: again after a moment, and again after a wait.
func (l *lab) lifetime(ctx context.Context, model string, wait time.Duration) error {
	provider := providerOf(model)
	c := newConversation(provider)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: goodbye})
	body := build(provider, c, settings{Model: model, MaxOutput: maxOutput})
	for i, pause := range []time.Duration{0, 5 * time.Second, wait} {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
		label := fmt.Sprintf("request %d, after %s", i+1, pause)
		if _, _, err := l.send(ctx, provider, model, label, body); err != nil {
			return err
		}
	}
	return nil
}

// order gets two calls in one answer, and sends them back with their results in other orders than calls first and
// results after, in the order of the calls.
func (l *lab) order(ctx context.Context, model string) error {
	provider := providerOf(model)
	c := newConversation(provider)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: userTurns[1]})
	s := settings{Model: model, MaxOutput: maxOutput}
	a, _, err := l.send(ctx, provider, model, "calls", build(provider, c, s))
	if err != nil {
		return err
	}
	var calls, results []piece
	for _, p := range a.Pieces {
		if p = c.add(p); p.Kind == kindToolCall {
			calls = append(calls, p)
		}
	}
	if len(calls) != 2 {
		return fmt.Errorf("%d calls, want 2", len(calls))
	}
	if last := c.Pieces[len(c.Pieces)-2:]; last[0].Kind != kindToolCall || last[1].Kind != kindToolCall {
		return errors.New("the answer does not end in its two calls")
	}
	before := c.clone()
	before.Pieces = before.Pieces[:len(before.Pieces)-2]
	for _, call := range calls {
		results = append(results, c.add(piece{By: byAssistant, Kind: kindToolResult, Call: call.Key, Clear: readPage(call.Clear, providers[provider].resultLines)}))
	}
	s.MaxOutput = providers[provider].probeOutput
	for _, order := range []struct {
		label  string
		pieces []piece
	}{
		{"call 1, call 2, result 1, result 2", []piece{calls[0], calls[1], results[0], results[1]}},
		{"call 1, call 2, result 2, result 1", []piece{calls[0], calls[1], results[1], results[0]}},
		{"call 1, result 1, call 2, result 2", []piece{calls[0], results[0], calls[1], results[1]}},
	} {
		c := before.clone()
		c.Pieces = append(c.Pieces, order.pieces...)
		if _, _, err := l.send(ctx, provider, model, order.label, build(provider, c, s)); err != nil {
			return err
		}
	}
	return nil
}

// rethink has a turn finished several times with its reasoning sent back and several times without, to see whether
// the model thinks more when it cannot read what it thought before.
func (l *lab) rethink(ctx context.Context, model string) error {
	const times = 6
	provider := providerOf(model)
	c := newConversation(provider)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: userTurns[0]})
	l.step = 0
	s := settings{Model: model, MaxOutput: maxOutput}
	if err := l.goOn(ctx, provider, "conversation", c, s); err != nil {
		return err
	}
	results := c.indices(kindToolResult)
	c.Pieces = c.Pieces[:results[len(results)-1]+1]
	without := c.clone()
	withoutReasoning(without, nil)
	s.DummySignature = "skip_thought_signature_validator"
	for _, version := range []struct {
		label string
		c     *conversation
	}{{"with", c}, {"without", without}} {
		var output, reasoning int
		for i := range times {
			a, e, err := l.send(ctx, provider, model, fmt.Sprintf("%s reasoning/%d", version.label, i+1), build(provider, version.c, s))
			if err != nil {
				return err
			}
			if e.Status != http.StatusOK || a.Stop == providers[provider].capped || len(a.Transformations) > 0 {
				return fmt.Errorf("%s: refused, cut off, or without the reasoning that was sent", e.Label)
			}
			output += a.Usage.Output
			reasoning += a.Usage.Reasoning
		}
		fmt.Printf("  %s reasoning: %d output tokens on average, %d of them thought\n", version.label, output/times, reasoning/times)
	}
	return nil
}
