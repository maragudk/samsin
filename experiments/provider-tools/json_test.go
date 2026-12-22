package main

import (
	"testing"

	"maragu.dev/is"
)

func TestObj(t *testing.T) {
	t.Run("keeps the order of its members and leaves out the empty ones", func(t *testing.T) {
		is.Equal(t, `{"b":1,"a":"x"}`, string(obj("b", num(1), "skipped", raw(""), "a", str("x"))))
	})
}

func TestWith(t *testing.T) {
	t.Run("sets a member in its place, adds a new one at the end, and takes one out", func(t *testing.T) {
		text := `{"a": 1, "b": {"c": [1, 2]}, "d": "x"}`
		is.Equal(t, `{"a":1,"b":7,"d":"x"}`, string(with(text, "b", "7")))
		is.Equal(t, `{"a":1,"b":{"c": [1, 2]},"d":"x","e":true}`, string(with(text, "e", "true")))
		is.Equal(t, `{"a":1,"d":"x"}`, string(with(text, "b", "")))
	})
}

func TestValueOf(t *testing.T) {
	t.Run("is the text of a member's value, or nothing", func(t *testing.T) {
		text := `{"a": "x", "b": {"c": 1}}`
		is.Equal(t, `"x"`, string(valueOf(text, "a")))
		is.Equal(t, "x", stringOf(text, "a"))
		is.Equal(t, `{"c": 1}`, string(valueOf(text, "b")))
		is.Equal(t, "", string(valueOf(text, "c")))
		is.Equal(t, "", string(valueOf("not JSON", "a")))
		is.Equal(t, "", string(valueOf(`["a"]`, "a")))
	})
}

func TestWithoutSecrets(t *testing.T) {
	t.Run("takes out the members that hold a secret, at any depth, and says so", func(t *testing.T) {
		clean, removed := withoutSecrets(`{"type":"mcp","authorization":"x","server":{"url":"https://example.com","headers":{"Authorization":"y"}}}`)
		is.True(t, removed)
		is.Equal(t, `{"type":"mcp","server":{"url":"https://example.com"}}`, string(clean))
	})

	t.Run("leaves a declaration without a secret as it is", func(t *testing.T) {
		clean, removed := withoutSecrets(`{"type":"web_search"}`)
		is.True(t, !removed)
		is.Equal(t, `{"type":"web_search"}`, string(clean))
	})
}
