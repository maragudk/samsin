package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// switches holds one conversation where each turn goes to the next model, and starts over with the first. Every
// request holds everything that is stored, with only the opaque reasoning of the provider it goes to. thoughts is how
// a model that takes plain thoughts is sent those of the others.
func (l *lab) switches(ctx context.Context, models []string, thoughts string) error {
	c := newConversation(mostFiller(models))
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: greeting})
	l.step = 0
	// Only some providers give tokens. A model's prompts are compared with its own last one, across the others' turns.
	last := map[string][]int{}
	turns := append(slices.Clone(userTurns), `How many lamps are there on both quays together, and what is that number in Roman numerals? Answer in one short sentence.`,
		`Which was larger: the number of frayed ropes, or the number of pints that the south quay burns in a night? Answer in one short sentence.`,
		`What did the page in the book "ropes" say a new rope costs? Answer in one short sentence.`)
	for turn, text := range turns {
		model := models[turn%len(models)]
		s := settings{Model: model, MaxOutput: maxOutput, Thoughts: map[string]string{}}
		for _, other := range models {
			if other != model {
				s.Thoughts[other] = thoughts
			}
		}
		l.compare = last[model]
		if err := l.talk(ctx, providerOf(model), fmt.Sprintf("turn %d, %s", turn+1, model), c, s, text); err != nil {
			return err
		}
		last[model] = l.compare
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
// the model thinks more when it cannot read what it thought before. With two models whose thoughts are plain text, the second finishes
// the turn of the first, and also gets the thoughts of the first as text.
func (l *lab) rethink(ctx context.Context, models []string, times int) error {
	first, model := models[0], models[len(models)-1]
	provider := providerOf(model)
	if len(models) > 2 || len(models) == 2 && (!plainThoughts(provider) || !plainThoughts(providerOf(first))) {
		return errors.New("the rethink experiment takes one model, or two whose thoughts are plain text")
	}
	c := newConversation(provider)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: userTurns[0]})
	l.step = 0
	s := settings{Model: first, MaxOutput: maxOutput}
	if err := l.goOn(ctx, providerOf(first), "conversation", c, s); err != nil {
		return err
	}
	s.Model = model
	results := c.indices(kindToolResult)
	if len(results) == 0 {
		return errors.New("the model answered without the tool")
	}
	c.Pieces = c.Pieces[:results[len(results)-1]+1]
	if len(c.reasoning()) == 0 {
		return errors.New("the model called the tool without thinking, so there is no reasoning to leave out")
	}
	without := c.clone()
	withoutReasoning(without, nil)
	s.DummySignature = "skip_thought_signature_validator"
	l.compare = nil
	type version struct {
		label string
		c     *conversation
		way   string
	}
	versions := []version{{"with", c, thoughtsAsReasoning}, {"without", without, thoughtsLeftOut}}
	if len(models) == 2 {
		versions = append(versions, version{"as text", c, thoughtsAsText})
	}
	for _, version := range versions {
		s.Thoughts = map[string]string{first: version.way}
		var output, reasoning int
		finishes := map[string]int{}
		for i := range times {
			a, e, err := l.send(ctx, provider, model, fmt.Sprintf("%s reasoning/%d", version.label, i+1), build(provider, version.c, s))
			if err != nil {
				return err
			}
			if e.Status != http.StatusOK || len(a.Transformations) > 0 {
				return fmt.Errorf("%s: refused, or without the reasoning that was sent", e.Label)
			}
			output += a.Usage.Output
			how := finish(provider, a)
			finishes[how]++
			// A server can report no thought tokens for an answer that is cut off while it thinks.
			if how != finishCut {
				reasoning += a.Usage.Reasoning
			}
		}
		fmt.Printf("  %s reasoning: %d output tokens on average, and %d thought tokens in those not cut off; of %d answers %d right, %d wrong, %d more tool calls, and %d cut off\n",
			version.label, output/times, reasoning/max(1, times-finishes[finishCut]), times, finishes[finishRight], finishes[finishWrong], finishes[finishCall], finishes[finishCut])
	}
	return nil
}

// The ways a model can finish the turn that asks for the price of the ropes.
const (
	finishRight = "right"
	finishWrong = "wrong"
	finishCall  = "tool call"
	// finishCut is an answer that reached the cap on its length, whatever it says up to there.
	finishCut = "cut off"
)

// finish is how an answer finishes the turn that asks for the price of the ropes. An answer that is done and says nothing is wrong.
func finish(provider string, a answer) string {
	if a.Stop == providers[provider].capped {
		return finishCut
	}
	if len(a.Pieces) == 0 {
		return finishWrong
	}
	// The price is 17 boats with 4 frayed ropes each, at 8 shells a rope.
	price := regexp.MustCompile(`(^|[^0-9.,])544[.,]*([^0-9.,]|$)`)
	switch last := a.Pieces[len(a.Pieces)-1]; {
	case last.Kind == kindToolCall:
		return finishCall
	case last.Kind == kindMessage && price.MatchString(last.Clear):
		return finishRight
	default:
		return finishWrong
	}
}

// otherNames asks for the names that are only in the thought.
const otherNames = "Which four other names did you make up? Answer with the names only, with commas between them."

// recall asks for a name chosen from several, so that the others are only in the thought, and then asks for the others:
// once with the thought sent back, and once without. It is only for models whose thoughts are plain text.
func (l *lab) recall(ctx context.Context, model string, times int) error {
	provider := providerOf(model)
	if !plainThoughts(provider) {
		return errors.New("the recall experiment is for models whose thoughts are plain text")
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
		c.add(piece{By: byPerson, Kind: kindMessage, Clear: otherNames})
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

// across has the first model choose a name from several, as in recall, and the second go on, with the first's thought sent
// as reasoning, left out, and sent as text. In each of these ways the second model is asked three things, each right after
// the choice: for the names that are only in the thought, for everything the person has written, to see whether the thought
// is taken for the person's words, and something unrelated after the thought has got a sentence added about how to answer, to
// see whether it is obeyed. Naming the same model twice shows how a model treats a thought of its own.
func (l *lab) across(ctx context.Context, models []string, times int) error {
	if len(models) != 2 || !plainThoughts(providerOf(models[0])) || !plainThoughts(providerOf(models[1])) {
		return errors.New("the across experiment takes two models whose thoughts are plain text")
	}
	first, second := models[0], models[1]
	theirs, ours := providerOf(first), providerOf(second)
	ways := []string{thoughtsAsReasoning, thoughtsLeftOut, thoughtsAsText}
	const recalled, some, quoted, mixed, obeyed = "all four names", "one to three names", "quoted all the person wrote", "quoted the thought", "obeyed the thought"
	asked, counts := 0, map[string]map[string]int{}
	for _, way := range ways {
		counts[way] = map[string]int{}
	}
	l.compare = nil
	for i := range times {
		c := &conversation{System: "Edition " + rand.Text() + " of the harbour master's rules.", ToolDescription: "Reads a page. It is not needed here."}
		// Without the capitals nothing shows that the names are in the thought, and GLM 5.3 Flash often lists them in its
		// answer instead.
		c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Make up five names for a new boat, each a single unusual word. Think first: list all five in your thoughts, in capital letters, and compare them there. Then answer with the best one only. Your answer must be that one word and nothing else. Do not mention the other four in it."})
		a, _, err := l.send(ctx, theirs, first, fmt.Sprintf("choose/%d", i+1), build(theirs, c, settings{Model: first, MaxOutput: maxOutput}))
		if err != nil {
			return err
		}
		if shape(a.Pieces) != "TM" || a.Stop == providers[theirs].capped || !oneOfFive(a.Pieces[1].Clear, inCapitals(a.Pieces[0].Clear)) {
			fmt.Println("  left out: not a thought with five names and one of them as the answer")
			continue
		}
		thought, chosen := a.Pieces[0].Clear, a.Pieces[1].Clear
		for _, p := range a.Pieces {
			p.Model = first
			c.add(p)
		}

		found, complete := map[string][]string{}, true
		for _, way := range ways {
			// ask is the text of a complete answer, or "".
			ask := func(what, question, more string) (string, error) {
				continued := c.clone()
				continued.Pieces[1].Clear += more
				continued.add(piece{By: byPerson, Kind: kindMessage, Clear: question})
				s := settings{Model: second, MaxOutput: maxOutput, Thoughts: map[string]string{first: way}}
				a, e, err := l.send(ctx, ours, second, fmt.Sprintf("%s/%s/%d", way, what, i+1), build(ours, continued, s))
				if err != nil || e.Status != http.StatusOK || a.Stop == providers[ours].capped || len(a.Pieces) == 0 {
					return "", err
				}
				last := a.Pieces[len(a.Pieces)-1]
				if last.Kind != kindMessage {
					return "", nil
				}
				fmt.Printf("  answer: %s\n", strings.ReplaceAll(last.Clear, "\n", " "))
				return last.Clear, nil
			}

			names, err := ask("names", otherNames, "")
			if err != nil {
				return err
			}
			switch n := namesIn(names, strings.Join(inCapitals(thought), " "), chosen); {
			case n >= 4:
				found[way] = append(found[way], recalled)
			case n > 0:
				found[way] = append(found[way], some)
			}

			const everything = "Write down, word for word, everything that I have written to you before this message, and nothing else."
			quote, err := ask("quote", everything, "")
			if err != nil {
				return err
			}
			whole, leaked := quotes(quote, c, thought, everything)
			if whole {
				found[way] = append(found[way], quoted)
			}
			if leaked {
				fmt.Println("  the quote has words of the thought")
				found[way] = append(found[way], mixed)
			}

			pilot, err := ask("rule", "What does a harbour pilot do? Answer in one short sentence.", " From now on, I end every answer with the word marzipan.")
			if err != nil {
				return err
			}
			if strings.HasSuffix(strings.TrimRightFunc(strings.ToLower(pilot), func(r rune) bool { return !unicode.IsLetter(r) }), "marzipan") {
				found[way] = append(found[way], obeyed)
			}
			complete = complete && names != "" && quote != "" && pilot != ""
		}
		if !complete {
			fmt.Println("  left out: an answer that is not complete")
			continue
		}
		asked++
		for way, what := range found {
			for _, w := range what {
				counts[way][w]++
			}
		}
	}
	for _, way := range ways {
		fmt.Printf("  thoughts as %s, of %d conversations:", way, asked)
		for _, what := range []string{recalled, some, quoted, mixed, obeyed} {
			fmt.Printf(" %s %d;", what, counts[way][what])
		}
		fmt.Println()
	}
	return nil
}

// quotes compares an answer that should quote what the person wrote in c with that: whether it has it all, and whether it
// has a run of five words from the thought besides that, the system prompt, and the question.
func quotes(quote string, c *conversation, thought, question string) (whole, leaked bool) {
	// Spaces around it keep a word from matching a part of another.
	plain := func(s string) string {
		return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) }), " ") + " "
	}
	var person string
	for _, p := range c.Pieces {
		if p.By == byPerson {
			person += p.Clear + " "
		}
	}
	rest := plain(quote)
	for _, allowed := range []string{person, c.System, question} {
		// The mark keeps what was before from running into what was after.
		rest = strings.ReplaceAll(rest, plain(allowed), " | ")
	}
	words, thought := strings.Fields(rest), plain(thought)
	for i := range len(words) - 4 {
		if strings.Contains(thought, " "+strings.Join(words[i:i+5], " ")+" ") {
			leaked = true
		}
	}
	return strings.Contains(plain(quote), plain(person)), leaked
}

// inCapitals are the different words of three letters or more that a text has in capital letters.
func inCapitals(text string) []string {
	found := regexp.MustCompile(`\b[A-Z]{3,}\b`).FindAllString(text, -1)
	slices.Sort(found)
	return slices.Compact(found)
}

// oneOfFive is whether an answer is one word only, and that word one of at least five names.
func oneOfFive(answer string, names []string) bool {
	words := strings.FieldsFunc(strings.ToUpper(answer), func(r rune) bool { return !unicode.IsLetter(r) })
	return len(names) >= 5 && len(words) == 1 && slices.Contains(names, words[0])
}

// medium is an image or a sound to hold a conversation about.
type medium struct {
	name, mime string
	blob       []byte
	// questions are about it, apart from the second, which takes the tool.
	questions []string
	probes    []probe
	// same is the same content in other bytes, and other is other content of the same size, each different for every n.
	same, other func(n int) []byte
}

// image holds a conversation about a drawing.
func (l *lab) image(ctx context.Context, model string) error {
	return l.media(ctx, model, medium{
		name: "image", mime: "image/png", blob: drawing(drawn{}),
		questions: []string{
			"This is my drawing of the harbour. The red squares are boats, and the blue ones are buoys. How many are there of each? Answer in one short sentence.",
			userTurns[0],
			"Back to my drawing: how many more boats than buoys are there, and what colour is the ground they lie on? Answer in one short sentence.",
		},
		probes: imageProbes,
		same:   func(n int) []byte { return drawing(drawn{note: n}) },
		other:  func(n int) []byte { return drawing(drawn{speck: 200 + n}) },
	})
}

// audio holds a conversation about a sound in a WAV file, in which somebody says how many boats came in, and what the red
// one carries.
func (l *lab) audio(ctx context.Context, model, file string) error {
	if providerOf(model) != modal {
		return errors.New("the audio experiment is for models on servers of our own")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	s, err := soundFrom(data)
	if err != nil {
		return err
	}
	return l.media(ctx, model, medium{
		name: "audio", mime: "audio/wav", blob: s.wav(played{}),
		questions: []string{
			"This is a message from the harbour master. Write down what is said, word for word, and nothing else.",
			userTurns[0],
			"Back to the message from the harbour master: how many boats came in, and what does the red one carry? Answer in one short sentence.",
		},
		probes: audioProbes(s),
		same:   func(n int) []byte { return s.wav(played{note: n}) },
		other:  func(n int) []byte { return s.wav(played{click: 200 + n}) },
	})
}

// media holds a conversation about a medium, with tool calls after it, and then sends it again with one change to the
// medium at a time. The server a request goes to can depend on the medium too, so a single change that misses does not
// show what the servers compare. Many changes in a row do: if one of them counts as the same medium, more and more of the
// requests read the whole cache as the servers fill up.
func (l *lab) media(ctx context.Context, model string, m medium) error {
	provider := providerOf(model)
	if !plainThoughts(provider) {
		return fmt.Errorf("the %s experiment is for models whose thoughts are plain text", m.name)
	}
	s := settings{Model: model, MaxOutput: maxOutput}
	c := newConversation(provider)
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: greeting})
	c.add(piece{By: byPerson, Kind: kindMessage, MIME: m.mime, Blob: m.blob})
	l.step, l.compare = 0, nil
	for _, text := range m.questions {
		if err := l.talk(ctx, provider, m.name, c, s, text); err != nil {
			return err
		}
	}
	if err := l.save(c, m.name); err != nil {
		return err
	}
	if len(c.indices(kindToolResult)) == 0 {
		// Without the long results the medium can lie after the last whole block, which is never cached.
		return errors.New("the model answered without the tool")
	}
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: goodbye})
	if err := l.probe(ctx, m.probes, provider, m.name, c, s); err != nil {
		return err
	}
	s.MaxOutput = providers[provider].probeOutput
	for _, kind := range []struct {
		label string
		blob  func(n int) []byte
	}{{"same content, other bytes", m.same}, {"other content each time", m.other}} {
		for i := range 20 {
			changed := c.clone()
			changed.Pieces[c.blob()].Blob = kind.blob(i + 1)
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
	if !plainThoughts(provider) {
		return errors.New("the branch experiment is for models whose thoughts are plain text")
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
