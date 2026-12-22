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

func TestMostFiller(t *testing.T) {
	t.Run("should take the provider with the longest prompts, and at least Google's", func(t *testing.T) {
		is.Equal(t, hetzner, mostFiller([]string{"gpt-6-luna", "Qwen/Qwen4-35B-A3B", "gemini-4-neon"}))
		is.Equal(t, google, mostFiller([]string{"gpt-6-luna"}))
	})
}
