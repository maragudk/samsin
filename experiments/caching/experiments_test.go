package main

import (
	"testing"

	"maragu.dev/is"
)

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
	c := &conversation{}
	c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Make up five names. Answer with the best."})
	const thought = "Gull, Kettle, Barrel, Wharfling, and Tar. Kettle is best."

	t.Run("should know the person's words from a list with only them, whatever the case and the spacing", func(t *testing.T) {
		words, names := quotes("> make up five names.\n> Answer with the best.", c, thought, "Kettle")
		is.True(t, words)
		is.Equal(t, 0, names)
	})

	t.Run("should count the names from the thought that are taken for the person's words, without the one that was chosen", func(t *testing.T) {
		words, names := quotes("Make up names. Gull, Barrel. Kettle.", c, thought, "Kettle")
		is.True(t, !words)
		is.Equal(t, 2, names)
	})
}

func TestMostFiller(t *testing.T) {
	t.Run("should take the provider with the longest prompts, and at least Google's", func(t *testing.T) {
		is.Equal(t, hetzner, mostFiller([]string{"gpt-6-luna", "Qwen/Qwen4-35B-A3B", "gemini-4-neon"}))
		is.Equal(t, google, mostFiller([]string{"gpt-6-luna"}))
	})
}
