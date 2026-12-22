package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"maragu.dev/is"
)

func TestTID(t *testing.T) {
	t.Run("is in the form of a record key, and differs from one record to the next", func(t *testing.T) {
		form := regexp.MustCompile(`^[234567abcdefghij][234567abcdefghijklmnopqrstuvwxyz]{12}$`)
		seen := map[string]bool{}
		for n := range 2000 {
			key := tid(n)
			is.True(t, form.MatchString(key), key)
			is.True(t, !seen[key], key)
			seen[key] = true
		}
	})
}

func TestStore(t *testing.T) {
	for _, name := range []string{"plain", "kinds", "kinds-id", "item"} {
		t.Run("writes the parts of "+name+" as valid records and reads them back in order", func(t *testing.T) {
			conv, err := newConversation(t.TempDir(), candidates[name], "candidates")
			is.NotError(t, err)
			is.NotError(t, conv.say("One."))
			_, err = conv.answer("gpt-6-luna", []item{{Kind: kindMessage, Clear: "Two.", Sealed: `{"phase":"final_answer"}`}})
			is.NotError(t, err)
			is.NotError(t, conv.say("Three."))

			parts, err := conv.s.parts()
			is.NotError(t, err)
			is.Equal(t, 3, len(parts))
			is.Equal(t, "One.", parts[0].Clear)
			is.True(t, parts[0].ByPerson)
			is.Equal(t, "Two.", parts[1].Clear)
			is.Equal(t, `{"phase":"final_answer"}`, parts[1].Opaque)
			is.Equal(t, openai, parts[1].Provider)
			is.Equal(t, "Three.", parts[2].Clear)
		})
	}

	t.Run("refuses a record that its Lexicon does not allow", func(t *testing.T) {
		conv, err := newConversation(t.TempDir(), candidates["plain"], "candidates")
		is.NotError(t, err)
		_, err = conv.add("", draft{kind: "toolCall", members: map[string]any{}, clear: "{}"})
		is.True(t, err != nil)

		// A result needs its call, and an item its type.
		conv, err = newConversation(t.TempDir(), candidates["kinds"], "candidates")
		is.NotError(t, err)
		_, err = conv.add("", draft{kind: "providerResult", members: map[string]any{}, clear: "{}"})
		is.True(t, err != nil)
		conv, err = newConversation(t.TempDir(), candidates["item"], "candidates")
		is.NotError(t, err)
		_, err = conv.add("", draft{kind: "providerItem", members: map[string]any{}, clear: "{}"})
		is.True(t, err != nil)
	})

	t.Run("puts text that is longer than a record holds into a blob", func(t *testing.T) {
		s, err := newStore(t.TempDir(), "org.samsin.alpha", "")
		is.NotError(t, err)

		short, err := s.content("short", "text/plain")
		is.NotError(t, err)
		is.Equal(t, "org.samsin.alpha.defs#text", short["$type"].(string))

		text := strings.Repeat("a", maxText+1)
		long, err := s.content(text, "text/plain")
		is.NotError(t, err)
		is.Equal(t, "org.samsin.alpha.defs#blob", long["$type"].(string))

		data, err := json.Marshal(long)
		is.NotError(t, err)
		back, err := s.read(data)
		is.NotError(t, err)
		is.Equal(t, text, back)

		blobs, err := os.ReadDir(filepath.Join(s.dir, "blobs"))
		is.NotError(t, err)
		is.Equal(t, 1, len(blobs))
	})
}

func TestConversation_fork(t *testing.T) {
	t.Run("goes on from the same records without changing the first conversation", func(t *testing.T) {
		conv, err := newConversation(filepath.Join(t.TempDir(), "first"), candidates["kinds"], "candidates")
		is.NotError(t, err)
		is.NotError(t, conv.say("One."))

		fork, err := conv.fork(filepath.Join(t.TempDir(), "second"))
		is.NotError(t, err)
		is.NotError(t, fork.say("Two."))

		first, err := conv.s.parts()
		is.NotError(t, err)
		second, err := fork.s.parts()
		is.NotError(t, err)
		is.Equal(t, 1, len(first))
		is.Equal(t, 2, len(second))
		is.Equal(t, first[0].Key, second[0].Key)
	})
}
