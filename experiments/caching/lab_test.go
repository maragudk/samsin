package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"maragu.dev/is"
)

func TestLab(t *testing.T) {
	newTestLab := func(t *testing.T) *lab {
		t.Helper()
		dir := t.TempDir()
		env := filepath.Join(dir, "env")
		is.NotError(t, os.WriteFile(env, []byte("# Made up.\nANTHROPIC_API_KEY=not-a-real-key\nOTHER=1\n"), 0o600))
		l, err := newLab(env, filepath.Join(dir, "out"), 1)
		is.NotError(t, err)
		return l
	}

	t.Run("should refuse to write a file or a ledger line that holds a key", func(t *testing.T) {
		l := newTestLab(t)
		is.True(t, l.write(filepath.Join(l.out, "a"), []byte("x not-a-real-key x")) != nil)
		is.True(t, l.append("b", []byte("x not-a-real-key x")) != nil)
		is.NotError(t, l.write(filepath.Join(l.out, "a"), []byte("OTHER=1")))
	})

	t.Run("should stop before sending when the provider's key is missing or the budget is spent", func(t *testing.T) {
		l := newTestLab(t)
		_, _, err := l.send(t.Context(), openai, "gpt-6-luna", "x", "{}")
		is.True(t, err != nil && strings.Contains(err.Error(), "OPENAI_API_KEY"))

		is.NotError(t, l.append("results.jsonl", []byte(`{"cost":2}`)))
		_, _, err = l.send(t.Context(), anthropic, "claude-haiku-5-5", "x", "{}")
		is.True(t, err != nil && strings.Contains(err.Error(), "budget"))
	})
}

func TestInsideRepository(t *testing.T) {
	t.Run("should tell a directory in the repository from one outside, through links and before it exists", func(t *testing.T) {
		for _, dir := range []string{"out", "../../out/deeper", "."} {
			inside, err := insideRepository(dir)
			is.NotError(t, err)
			is.True(t, inside, dir)
		}

		outside := t.TempDir()
		inside, err := insideRepository(filepath.Join(outside, "out"))
		is.NotError(t, err)
		is.True(t, !inside)

		here, err := os.Getwd()
		is.NotError(t, err)
		link := filepath.Join(outside, "link")
		is.NotError(t, os.Symlink(here, link))
		inside, err = insideRepository(filepath.Join(link, "out"))
		is.NotError(t, err)
		is.True(t, inside)
	})
}

func TestCommon(t *testing.T) {
	t.Run("should count the tokens at the start that two prompts share", func(t *testing.T) {
		is.Equal(t, 2, common([]int{1, 2, 3}, []int{1, 2, 4}))
		is.Equal(t, 2, common([]int{1, 2}, []int{1, 2, 4}))
		is.Equal(t, 0, common(nil, []int{1}))
	})
}
