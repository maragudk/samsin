package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Everything in this file is made up.

// The page numbers have to be worked out, so that the models think before they call the tool. They are 3, 7, 11, and 12.
var userTurns = []string{
	`Start in the book "tides", at the page whose number is the remainder when 7 to the power of 23 is divided by 10, and follow where it leads, one page at a time. Work out what it costs to replace every frayed rope in the harbour. Check your working step by step before you answer, and then answer in one short sentence.`,
	`Now read two pages of the book "lamps", both in the same step: those whose numbers are the remainders when 5 to the power of 27, and 5 to the power of 25, are divided by 17. Which quay burns more oil in a week, and by how much? Check your working step by step before you answer, and then answer in one short sentence.`,
	`If the harbour had bought oil for the shells that the ropes cost, at 4 pints of oil for a shell, how many full nights could both quays burn on it? Check your working step by step before you answer, and then answer in one short sentence.`,
}

// greeting is a message of its own before the first question, so that the person has two messages in a row.
const greeting = "Good morning! I have a question about the harbour."

const goodbye = "Thank you. Answer with the single word done."

var pages = map[string]string{
	"tides/3":  `Seventeen boats are moored in the harbour. Each boat carries 23 ropes. Continued in the book "ropes", at the page whose number is the remainder when 2 to the power of 27 is divided by 11.`,
	"ropes/7":  `Of every 5 ropes on a boat, one is frayed. Count each boat by itself, and round down. A new rope costs 8 shells.`,
	"lamps/11": `The north quay has 14 lamps. Each burns 3 pints of oil a night.`,
	"lamps/12": `The south quay has 9 lamps. Each burns 5 pints of oil a night.`,
}

// readPage is the tool. filler is how many made-up lines follow what the page says.
func readPage(arguments string, filler int) string {
	var args struct {
		Book string
		Page int
	}
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return "Error: " + err.Error()
	}
	key := fmt.Sprintf("%s/%d", strings.ToLower(args.Book), args.Page)
	page, ok := pages[key]
	if !ok {
		page = "The page is blank."
	}
	return page + lines("Margin note on "+key, filler)
}

// lines are made-up filler, the same for the same arguments. A line is about 30 tokens.
func lines(title string, n int) string {
	words := strings.Fields("heron barrel tar lantern gull anchor plank kettle mussel sail oar net brass rope tide fog bell crate salt pier")
	var b strings.Builder
	for i := range n {
		word := func(step int) string { return words[(i*step+len(title)+step)%len(words)] }
		fmt.Fprintf(&b, "\n%s, line %d: the %s was put beside the %s, and nobody has moved the %s or the %s since.", title, i+1, word(3), word(7), word(11), word(13))
	}
	return b.String()
}

// newConversation has a system prompt that no other conversation has, so that it starts with nothing in any cache.
func newConversation(provider string) *conversation {
	return &conversation{
		System: "Edition " + rand.Text() + " of the harbour master's rules.\n" +
			"You help the harbour master of a made-up harbour. The library's books can only be read with the tool. Never guess what a page says." +
			lines("House rule", providers[provider].systemLines),
		ToolDescription: "Reads one page of one book in the harbour library, and returns its text.",
	}
}

// talk adds a message by the person, and lets the model work until it has answered. Every request is built from
// what is stored in c, and nothing else.
func (l *lab) talk(ctx context.Context, provider, arm string, c *conversation, s settings, text string) error {
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: text})
	return l.goOn(ctx, provider, arm, c, s)
}

func (l *lab) goOn(ctx context.Context, provider, arm string, c *conversation, s settings) error {
	for range 6 {
		l.step++
		a, e, err := l.send(ctx, provider, s.Model, fmt.Sprintf("%s/%d", arm, l.step), build(provider, c, s))
		if err != nil {
			return err
		}
		// The next prompt should start with this one and its answer.
		if a.Prompt != nil {
			l.compare = slices.Concat(a.Prompt, a.Output)
		}
		if e.Status != 200 {
			return fmt.Errorf("%s: status %d", e.Label, e.Status)
		}
		if a.Stop == providers[provider].capped || len(a.Pieces) == 0 {
			return fmt.Errorf("%s: the answer is empty or cut off", e.Label)
		}
		var calls []piece
		for _, p := range a.Pieces {
			p.Model = s.Model
			if p = c.add(p); p.Kind == kindToolCall {
				calls = append(calls, p)
			}
		}
		if len(calls) == 0 {
			last := a.Pieces[len(a.Pieces)-1]
			if last.Kind != kindMessage {
				return fmt.Errorf("%s: the turn ended without a message", e.Label)
			}
			fmt.Printf("  answer: %s\n", strings.ReplaceAll(last.Clear, "\n", " "))
			return nil
		}
		for _, call := range calls {
			c.add(piece{By: byAssistant, Kind: kindToolResult, Call: call.Key, Clear: readPage(call.Clear, providers[provider].resultLines)})
		}
	}
	return fmt.Errorf("%s: no answer after 6 requests", arm)
}
