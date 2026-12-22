package main

import (
	"testing"

	"maragu.dev/is"
)

func TestFinish(t *testing.T) {
	message := func(text string) []piece {
		return []piece{{Kind: kindThought, Clear: "544"}, {Kind: kindMessage, Clear: text}}
	}
	for _, test := range []struct {
		name     string
		a        answer
		expected string
	}{
		{"the right number", answer{Stop: "stop", Pieces: message("It costs 544 shells.")}, finishRight},
		{"the right number, last in the sentence", answer{Stop: "stop", Pieces: message("The price in shells is **544**.")}, finishRight},
		{"a number that ends the same", answer{Stop: "stop", Pieces: message("It costs 1,544 shells.")}, finishWrong},
		{"a number that begins the same", answer{Stop: "stop", Pieces: message("It costs 544,000 shells.")}, finishWrong},
		{"a number with a fraction", answer{Stop: "stop", Pieces: message("It costs 544.50 shells.")}, finishWrong},
		{"another tool call", answer{Stop: "tool_calls", Pieces: []piece{{Kind: kindMessage, Clear: "544"}, {Kind: kindToolCall}}}, finishCall},
		{"the right number, cut off after it", answer{Stop: "length", Pieces: message("It costs 544 shells, but")}, finishCut},
		{"a thought only", answer{Stop: "stop", Pieces: message("")[:1]}, finishWrong},
		{"nothing", answer{Stop: "stop"}, finishWrong},
	} {
		t.Run("should tell how a turn was finished: "+test.name, func(t *testing.T) {
			is.Equal(t, test.expected, finish(modal, test.a))
		})
	}
}

func TestNamesIn(t *testing.T) {
	const thought = "Gull, Kettle, Barrel, Wharfling, and Tar. Kettle is best."

	t.Run("should count the different names from the thought, whatever their case and what is around them", func(t *testing.T) {
		is.Equal(t, 4, namesIn("gull, **Barrel**, Wharfling, tar.", thought, "Kettle"))
	})

	t.Run("should not count a name twice, the chosen one, a part of a word, or a sentence", func(t *testing.T) {
		is.Equal(t, 1, namesIn("Gull, gull, Kettle, Wharf, I had a barrel in mind", thought, "**Kettle**"))
	})
}

func TestQuotes(t *testing.T) {
	c := &conversation{System: "The harbour master's rules say nothing about gulls."}
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Make up five names. Answer with the best."})
	const question = "Write down everything I have written to you."
	const thought = "The person said: Make up five names. The harbour master's rules say nothing. GULL and KETTLE are both a bit noisy."

	for _, test := range []struct {
		name, quote   string
		whole, leaked bool
	}{
		{"the person's words only", "> make up five names.\n> Answer with the best.", true, false},
		{"the system prompt and the question too", "The harbour master's rules say nothing about gulls. Make up five names. Answer with the best. " + question, true, false},
		{"the person's words after a word that is before them in the thought too", "Said: Make up five names. Answer with the best.", true, false},
		{"a sentence of the thought too", "Make up five names. Answer with the best. Gull and Kettle are both a bit noisy.", true, true},
		{"single words of the thought, and half of the person's", "Make up five names. A noisy kettle.", false, false},
	} {
		t.Run("should tell what is quoted: "+test.name, func(t *testing.T) {
			whole, leaked := quotes(test.quote, c, thought, question)
			is.Equal(t, test.whole, whole)
			is.Equal(t, test.leaked, leaked)
		})
	}
}

func TestInCapitals(t *testing.T) {
	t.Run("should count different words in capitals, and not short ones or parts of words", func(t *testing.T) {
		is.EqualSlice(t, []string{"GULL", "KETTLE"}, inCapitals("KETTLE, GULL, or KETTLE again? I say OK, BARREl."))
	})
}

func TestOneOfFive(t *testing.T) {
	names := []string{"BARREL", "GULL", "KETTLE", "TAR", "TIDE"}

	t.Run("should take one of the names, in any case and with marks around it", func(t *testing.T) {
		is.True(t, oneOfFive("**Kettle**.", names))
	})

	t.Run("should not take several names, another name, or a list that is too short", func(t *testing.T) {
		is.True(t, !oneOfFive("GULL,KETTLE", names))
		is.True(t, !oneOfFive("Wharf", names))
		is.True(t, !oneOfFive("Kettle", names[:4]))
	})
}

func TestMostFiller(t *testing.T) {
	t.Run("should take the provider with the longest prompts, and at least Google's", func(t *testing.T) {
		is.Equal(t, hetzner, mostFiller([]string{"gpt-6-luna", "Qwen/Qwen4-35B-A3B", "gemini-4-neon"}))
		is.Equal(t, google, mostFiller([]string{"gpt-6-luna"}))
	})
}
