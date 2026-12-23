package tool_test

import (
	"encoding/json/jsontext"
	"strings"
	"testing"
	"time"

	"maragu.dev/is"

	"maragu.dev/samsin/tool"
)

func run(t *testing.T, name, args string) (string, error) {
	t.Helper()
	for _, tl := range tool.All() {
		if tl.Name == name {
			return tl.Run(args)
		}
	}
	t.Fatalf("there is no tool %v", name)
	return "", nil
}

func TestAll(t *testing.T) {
	t.Run("gives each tool a name of its own, a description, and a schema in JSON", func(t *testing.T) {
		names := map[string]bool{}
		for _, tl := range tool.All() {
			is.True(t, !names[tl.Name], tl.Name)
			names[tl.Name] = true
			is.True(t, tl.Description != "", tl.Name)
			is.True(t, jsontext.Value(tl.Schema).IsValid(), tl.Name)
		}
	})
}

func TestTool_Run(t *testing.T) {
	t.Run("current_time gives a time", func(t *testing.T) {
		out, err := run(t, "current_time", `{}`)
		is.NotError(t, err)
		_, err = time.Parse("Monday 2006-01-02 15:04:05 -07:00", out)
		is.NotError(t, err)
	})

	calculations := []struct{ expression, expected string }{
		{"6 * 7", "42"},
		{"(2 + 3) * 4.5", "22.5"},
		{"-1 - -3", "2"},
		{"0.1 + 0.2", "0.3"},
		{"1/3*3", "1"},
		{"010 + 0", "10"},
		{"99999999999999999999 + 1", "100000000000000000000"},
	}
	for _, c := range calculations {
		t.Run("calculate gives the result of "+c.expression, func(t *testing.T) {
			out, err := run(t, "calculate", `{"expression":"`+c.expression+`"}`)
			is.NotError(t, err)
			is.Equal(t, c.expected, out)
		})
	}

	for _, args := range []string{
		`{"expression":"1 / 0"}`, `{"expression":"1 / (2 - 2)"}`, `{"expression":"1e999999999"}`, `{"expression":"0x10"}`,
		`{"expression":"2 % 2"}`, `{"expression":"os.Exit(1)"}`, `{"expression":"\"a\" + \"b\""}`, `{"expression":""}`,
		`{"expression":"8//2"}`, `{"expression":"8 /* half */"}`, `{"expression":"!1"}`, `{"expression":"` + strings.Repeat("9", 1001) + `"}`, `{}`, `{"sum":"1"}`, `not json`,
	} {
		t.Run("calculate fails with "+args[:min(len(args), 40)], func(t *testing.T) {
			_, err := run(t, "calculate", args)
			is.True(t, err != nil)
		})
	}

	t.Run("list_primes lists the primes, the limit included", func(t *testing.T) {
		out, err := run(t, "list_primes", `{"up_to":13}`)
		is.NotError(t, err)
		is.Equal(t, "2\n3\n5\n7\n11\n13\n", out)
	})

	t.Run("list_primes gives nothing for a limit under two", func(t *testing.T) {
		out, err := run(t, "list_primes", `{"up_to":-5}`)
		is.NotError(t, err)
		is.Equal(t, "", out)
	})

	t.Run("list_primes can give more text than a record holds", func(t *testing.T) {
		out, err := run(t, "list_primes", `{"up_to":100000}`)
		is.NotError(t, err)
		is.True(t, len(out) > 20480)
	})

	for _, args := range []string{`{"up_to":100001}`, `{}`, `{"up_to":"ten"}`} {
		t.Run("list_primes fails with "+args, func(t *testing.T) {
			_, err := run(t, "list_primes", args)
			is.True(t, err != nil)
		})
	}
}
