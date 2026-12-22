package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// switches holds one conversation where each turn goes to the next model, and starts over with the first. Every
// request holds everything that is stored, with the reasoning of the provider it goes to, and no other's.
func (l *lab) switches(ctx context.Context, models []string) error {
	c := newConversation(mostFiller(models))
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: greeting})
	// Only Hetzner gives tokens, so its prompts are compared with its own last one, across the others' turns.
	l.step, l.compare = 0, nil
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

// mostFiller is the provider that needs the longest prompts: Google, or one of the models' that needs longer ones.
func mostFiller(models []string) string {
	most := google
	for _, model := range models {
		if p := providerOf(model); providers[p].systemLines > providers[most].systemLines {
			most = p
		}
	}
	return most
}

// handover lets the first model make a tool call, and sends the result to each of the others.
func (l *lab) handover(ctx context.Context, models []string) error {
	first := providerOf(models[0])
	c := newConversation(mostFiller(models))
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
	l.compare = nil
	if string(ours) != string(theirs) {
		return errors.New("the builders disagree")
	}
	for _, request := range []struct {
		label string
		body  raw
	}{{"first builder/last", ours}, {"second builder/last", raw(theirs)}} {
		a, _, err := l.send(ctx, provider, model, request.label, request.body)
		if err != nil {
			return err
		}
		l.compare = a.Prompt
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
	l.compare = nil
	for i, order := range []struct {
		label  string
		pieces []piece
	}{
		{"call 1, call 2, result 1, result 2", []piece{calls[0], calls[1], results[0], results[1]}},
		{"call 1, call 2, result 2, result 1", []piece{calls[0], calls[1], results[1], results[0]}},
		{"call 1, result 1, call 2, result 2", []piece{calls[0], results[0], calls[1], results[1]}},
	} {
		c := before.clone()
		c.Pieces = append(c.Pieces, order.pieces...)
		a, _, err := l.send(ctx, provider, model, order.label, build(provider, c, s))
		if err != nil {
			return err
		}
		if i == 0 {
			l.compare = a.Prompt
		}
	}
	return nil
}

// rethink has a turn finished several times with its reasoning sent back and several times without, to see whether
// the model thinks more when it cannot read what it thought before.
func (l *lab) rethink(ctx context.Context, model string, times int) error {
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
	// 17 boats with 4 frayed ropes each, at 8 shells a rope.
	correct := regexp.MustCompile(`(^|[^0-9.,])544([^0-9]|$)`)
	l.compare = nil
	for _, version := range []struct {
		label string
		c     *conversation
	}{{"with", c}, {"without", without}} {
		var output, reasoning, right, more int
		for i := range times {
			a, e, err := l.send(ctx, provider, model, fmt.Sprintf("%s reasoning/%d", version.label, i+1), build(provider, version.c, s))
			if err != nil {
				return err
			}
			if e.Status != http.StatusOK || a.Stop == providers[provider].capped || len(a.Transformations) > 0 || len(a.Pieces) == 0 {
				return fmt.Errorf("%s: refused, cut off, empty, or without the reasoning that was sent", e.Label)
			}
			output += a.Usage.Output
			reasoning += a.Usage.Reasoning
			last := a.Pieces[len(a.Pieces)-1]
			if last.Kind == kindToolCall {
				more++
			} else if last.Kind == kindMessage && correct.MatchString(last.Clear) {
				right++
			}
		}
		fmt.Printf("  %s reasoning: %d output tokens on average, %d of them thought; of %d answers %d right, and %d more tool calls\n",
			version.label, output/times, reasoning/times, times, right, more)
	}
	return nil
}

// recall asks for a name chosen from several, so that the others are only in the thought, and then asks for the others:
// once with the thought sent back, and once without. It is only for models whose thoughts are plain text.
func (l *lab) recall(ctx context.Context, model string, times int) error {
	provider := providerOf(model)
	if provider != hetzner {
		return errors.New("the recall experiment is for Hetzner's models")
	}
	s := settings{Model: model, MaxOutput: maxOutput}
	asked, all := 0, map[string]int{}
	// ask is a complete answer, or none.
	ask := func(label string, c *conversation) (answer, bool, error) {
		a, e, err := l.send(ctx, provider, model, label, build(provider, c, s))
		complete := err == nil && e.Status == http.StatusOK && a.Stop != providers[provider].capped && len(a.Pieces) > 0 && a.Pieces[len(a.Pieces)-1].Kind == kindMessage
		return a, complete, err
	}
	for i := range times {
		c := &conversation{System: "Edition " + rand.Text() + " of the harbour master's rules.", ToolDescription: "Reads a page. It is not needed here."}
		c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Make up five names for a new boat, each a single unusual word. Write all five down in your thoughts, and compare them there. Then answer with the best one only."})
		l.compare = nil
		a, complete, err := ask(fmt.Sprintf("choose/%d", i+1), c)
		if err != nil {
			return err
		}
		if !complete || shape(a.Pieces) != "TM" || len(strings.Fields(a.Pieces[1].Clear)) != 1 {
			fmt.Println("  left out: not a thought and one name")
			continue
		}
		for _, p := range a.Pieces {
			c.add(p)
		}
		c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Which four other names did you make up? Answer with the names only, with commas between them."})
		without := c.clone()
		withoutReasoning(without, nil)
		with, complete, err := ask(fmt.Sprintf("with the thought/%d", i+1), c)
		if err != nil {
			return err
		}
		// The prompt without the thought must part from the one with it where the thought was.
		l.compare = with.Prompt
		other, otherComplete, err := ask(fmt.Sprintf("without the thought/%d", i+1), without)
		if err != nil {
			return err
		}
		if !complete || !otherComplete {
			fmt.Println("  left out: an answer that is not complete")
			continue
		}
		asked++
		for label, b := range map[string]answer{"with": with, "without": other} {
			n := namesIn(b.Pieces[len(b.Pieces)-1].Clear, a.Pieces[0].Clear, a.Pieces[1].Clear)
			fmt.Printf("  %s the thought: %d other names from it\n", label, n)
			if n >= 4 {
				all[label]++
			}
		}
	}
	for _, label := range []string{"with", "without"} {
		fmt.Printf("  %s the thought: four other names from it in %d of %d conversations\n", label, all[label], asked)
	}
	return nil
}

// namesIn is how many different names in a list with commas are whole words of the text, leaving out the one that was
// chosen.
func namesIn(list, text, chosen string) int {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) })
	}
	inText := map[string]bool{}
	for _, word := range words(text) {
		inText[word] = true
	}
	for _, word := range words(chosen) {
		delete(inText, word)
	}
	n := 0
	for _, name := range strings.Split(list, ",") {
		if w := words(name); len(w) == 1 && inText[w[0]] {
			delete(inText, w[0])
			n++
		}
	}
	return n
}

// image holds a conversation about a drawing, with tool calls after it, and then sends it again with one change to the
// drawing at a time. The server a request goes to seems to depend on the image too, so a single change that misses does not
// show what the servers compare. Many changes in a row do: if one of them counts as the same image, more and more of the
// requests read the whole cache as the servers fill up.
func (l *lab) image(ctx context.Context, model string) error {
	provider := providerOf(model)
	if provider != hetzner {
		return errors.New("the image experiment is for Hetzner's models")
	}
	s := settings{Model: model, MaxOutput: maxOutput}
	c := newConversation(provider)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: greeting})
	c.add(piece{By: byPerson, Kind: kindMessage, MIME: "image/png", Blob: drawing(drawn{})})
	l.step, l.compare = 0, nil
	for _, text := range []string{
		"This is my drawing of the harbour. The red squares are boats, and the blue ones are buoys. How many are there of each? Answer in one short sentence.",
		userTurns[0],
		"Back to my drawing: how many more boats than buoys are there, and what colour is the ground they lie on? Answer in one short sentence.",
	} {
		if err := l.talk(ctx, provider, "image", c, s, text); err != nil {
			return err
		}
	}
	if err := l.save(c, "image"); err != nil {
		return err
	}
	if len(c.indices(kindToolResult)) == 0 {
		// Without the long results the image can lie after the last whole block, which is never cached.
		return errors.New("the model answered without the tool")
	}
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: goodbye})
	if err := l.probe(ctx, imageProbes, provider, "image", c, s); err != nil {
		return err
	}
	s.MaxOutput = providers[provider].probeOutput
	for _, kind := range []struct {
		label string
		draw  func(n int) []byte
	}{
		{"same pixels, other bytes", func(n int) []byte { return drawing(drawn{note: n}) }},
		{"another pixel each time", func(n int) []byte { return drawing(drawn{speck: 200 + n}) }},
	} {
		for i := range 20 {
			changed := c.clone()
			changed.Pieces[c.image()].Blob = kind.draw(i + 1)
			if _, _, err := l.send(ctx, provider, model, fmt.Sprintf("%s/%d", kind.label, i+1), build(provider, changed, s)); err != nil {
				return err
			}
		}
	}
	return nil
}

// routing shows how often a request finds what another one cached, at a provider with many servers that each have a cache
// of their own: first for requests that share a system prompt and end differently, by the size of what they share, then
// for a conversation that grows, and last for requests that differ in their text and yet give the model the same prompt.
func (l *lab) routing(ctx context.Context, model string) error {
	provider := providerOf(model)
	if provider != hetzner {
		return errors.New("the routing experiment is for Hetzner's models")
	}
	s := settings{Model: model, MaxOutput: providers[provider].probeOutput}
	for _, size := range []int{80, 150, 220, 260, 300, 340} {
		c := newConversation(provider)
		c.System = c.System[:strings.Index(c.System, "\nHouse rule")] + lines("House rule", size)
		for i := range 8 {
			ended := c.clone()
			ended.add(piece{By: byPerson, Kind: kindMessage, Clear: fmt.Sprintf("Question %d: is the harbour open?", i+1)})
			if _, _, err := l.send(ctx, provider, model, fmt.Sprintf("%d lines/%d", size, i+1), build(provider, ended, s)); err != nil {
				return err
			}
		}
	}

	c := newConversation(provider)
	for i := range 40 {
		c.add(piece{By: byPerson, Kind: kindMessage, Clear: fmt.Sprintf("Note %d.", i+1) + lines("Note", 15)})
		if _, _, err := l.send(ctx, provider, model, fmt.Sprintf("growing/%d", i+1), build(provider, c, s)); err != nil {
			return err
		}
		c.add(piece{By: byAssistant, Provider: provider, Kind: kindMessage, Clear: fmt.Sprintf("Noted, %d.", i+1)})
	}

	c = newConversation(provider)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: "What is on page 3 of the book tides?"})
	thought := c.add(piece{By: byAssistant, Provider: provider, Kind: kindThought, Clear: "I need the page."})
	call := c.add(piece{By: byAssistant, Provider: provider, Kind: kindToolCall, Name: toolName, Clear: `{"book": "tides", "page": 3}`})
	c.add(piece{By: byAssistant, Kind: kindToolResult, Call: call.Key, Clear: readPage(call.Clear, 300)})
	answered := c.add(piece{By: byAssistant, Provider: provider, Kind: kindMessage, Clear: "Seventeen boats."})
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: goodbye})
	a, _, err := l.send(ctx, provider, model, "same prompt/unchanged", build(provider, c, s))
	if err != nil {
		return err
	}
	l.compare = a.Prompt
	for _, where := range []struct {
		label, key string
		change     func(text, spaces string) string
	}{
		{"spaces before the thought", thought.Key, func(text, spaces string) string { return spaces + text }},
		{"spaces in the arguments", call.Key, func(text, spaces string) string { return "{" + spaces + text[1:] }},
		{"spaces after the answer", answered.Key, func(text, spaces string) string { return text + spaces }},
	} {
		for i := range 6 {
			changed := c.clone()
			for j := range changed.Pieces {
				if p := &changed.Pieces[j]; p.Key == where.key {
					p.Clear = where.change(p.Clear, strings.Repeat(" ", i+1))
				}
			}
			if _, _, err := l.send(ctx, provider, model, fmt.Sprintf("same prompt/%s/%d", where.label, i+1), build(provider, changed, s)); err != nil {
				return err
			}
		}
	}
	return nil
}

// branch goes back to an earlier point of a conversation and goes on from there in another way, to see whether the cache is
// read up to that point: first when the conversation was sent only as a whole, and then when it was also sent as it was at
// that point, as an app does. The two histories are of the same size, so that if requests changed servers because of it,
// they would do so in both.
func (l *lab) branch(ctx context.Context, model string) error {
	const steps, back = 10, 2
	provider := providerOf(model)
	if provider != hetzner {
		return errors.New("the branch experiment is for Hetzner's models")
	}
	s := settings{Model: model, MaxOutput: providers[provider].probeOutput}
	for _, history := range []string{"sent whole", "sent at the point too"} {
		whole := newConversation(provider)
		var point *conversation
		for i := range steps {
			whole.add(piece{By: byPerson, Kind: kindMessage, Clear: fmt.Sprintf("Note %d.", i+1) + lines("Note", 22)})
			if i == steps-1-back {
				point = whole.clone()
			}
			whole.add(piece{By: byAssistant, Provider: provider, Kind: kindMessage, Clear: fmt.Sprintf("Noted, %d.", i+1)})
		}
		whole.add(piece{By: byPerson, Kind: kindMessage, Clear: goodbye})
		branch := func(way string) *conversation {
			c := point.clone()
			c.add(piece{By: byAssistant, Provider: provider, Kind: kindMessage, Clear: "Noted."})
			c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Let us go on in " + way + " from here."})
			return c
		}
		type request struct {
			label string
			c     *conversation
		}
		var requests []request
		if history == "sent at the point too" {
			requests = append(requests, request{"the point", point})
		}
		requests = append(requests, request{"whole", whole}, request{"whole, again", whole}, request{"branch", branch("another way")}, request{"second branch", branch("a third way")})
		// The branches are compared with the whole conversation, to show how much they share.
		l.compare = nil
		for _, r := range requests {
			a, _, err := l.send(ctx, provider, model, history+"/"+r.label, build(provider, r.c, s))
			if err != nil {
				return err
			}
			if r.label == "whole" {
				l.compare = a.Prompt
			}
		}
	}
	return nil
}
