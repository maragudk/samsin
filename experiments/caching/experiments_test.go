package main

import (
	"testing"

	"maragu.dev/is"
)

func TestNamesIn(t *testing.T) {
	t.Run("should count the names in a text, whatever their case and what is around them", func(t *testing.T) {
		is.Equal(t, 2, namesIn([]string{"gull", " **Kettle**.", "Whale", " "}, "Gull, kettle, or Barrel?"))
	})
}

func TestMostFiller(t *testing.T) {
	t.Run("should take the provider with the longest prompts, and at least Google's", func(t *testing.T) {
		is.Equal(t, hetzner, mostFiller([]string{"gpt-6-luna", "Qwen/Qwen4-35B-A3B", "gemini-4-neon"}))
		is.Equal(t, google, mostFiller([]string{"gpt-6-luna"}))
	})
}
