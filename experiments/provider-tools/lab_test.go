package main

import (
	"os"
	"path/filepath"
	"testing"

	"maragu.dev/is"
)

func testLab(t *testing.T) *lab {
	t.Helper()
	env := filepath.Join(t.TempDir(), "env")
	is.NotError(t, os.WriteFile(env, []byte("SOME_API_KEY=made-up-key-0123456789\nOTHER_TOKEN=first-half.second-half\n"), 0o600))
	l, err := newLab(env, t.TempDir(), 1)
	is.NotError(t, err)
	return l
}

func TestLab_write(t *testing.T) {
	t.Run("refuses to write a file that holds a key, a half of a token, or a key inside JSON text", func(t *testing.T) {
		l := testLab(t)
		for _, data := range []string{
			`{"error":"bad key made-up-key-0123456789"}`,
			`second-half`,
			`{"text":"{\"key\":\"made-up-key-0123456789\"}"}`,
		} {
			file := filepath.Join(l.out, "file.json")
			is.True(t, l.write(file, []byte(data)) != nil)
			_, err := os.Stat(file)
			is.True(t, os.IsNotExist(err))
			is.True(t, l.append("ledger.jsonl", []byte(data)) != nil)
		}
		is.NotError(t, l.write(filepath.Join(l.out, "file.json"), []byte(`{"fine":true}`)))
	})
}

func TestLab_send(t *testing.T) {
	t.Run("sends nothing without the provider's key", func(t *testing.T) {
		l := testLab(t)
		_, _, err := l.send(t.Context(), "gpt-6-luna", "label", `{}`)
		is.True(t, err != nil)
		entries, err := os.ReadDir(l.out)
		is.NotError(t, err)
		is.Equal(t, 0, len(entries))
	})
}

func TestOutsideRepository(t *testing.T) {
	t.Run("refuses a directory inside the repository and takes one outside it", func(t *testing.T) {
		is.True(t, outsideRepository("out") != nil)
		is.True(t, outsideRepository("../../out") != nil)
		is.NotError(t, outsideRepository(t.TempDir()))
	})
}

func TestCost(t *testing.T) {
	t.Run("adds the fee of each search and one fee for running code to the price of the tokens", func(t *testing.T) {
		u := usage{Input: 1_000_000, Read: 400_000, Write: 100_000, Output: 100_000}
		tokens := cost("gpt-6-luna", u, nil)
		is.True(t, tokens > 0.115 && tokens < 0.117)

		search := item{Kind: kindCall, Run: runProvider, Tool: toolSearch}
		code := item{Kind: kindCall, Run: runProvider, Tool: toolCode}
		with := cost("gpt-6-luna", u, []item{search, search, code, code, {Kind: kindCall, Run: runApp}})
		is.True(t, with-tokens > 0.0499 && with-tokens < 0.0501)
	})
}

func TestCitesTerms(t *testing.T) {
	t.Run("matches an answer that names the terms, and not a plain refusal or a plain error", func(t *testing.T) {
		is.True(t, citesTerms.MatchString("This request violates our Usage Policies."))
		is.True(t, citesTerms.MatchString("That is not allowed."))
		is.True(t, !citesTerms.MatchString("I can't help with that."))
		is.True(t, citesTermsInError.MatchString("Your request was flagged under our terms of service."))
		is.True(t, !citesTermsInError.MatchString("Additional properties are not allowed ('foo' was unexpected)"))
	})
}

func TestScenario_check(t *testing.T) {
	t.Run("says whether an answer holds what the tools gave", func(t *testing.T) {
		sc := newScenario(toolCode, "MADEUPNONCE1", 1, false)
		digest := sc.digest()
		is.Equal(t, 64, len(digest))
		is.Equal(t, "ok", sc.check(0, "Characters 9 to 16 are "+digest[8:16]+"."))
		is.Equal(t, "wrong", sc.check(0, "Characters 9 to 16 are 00000000."))
		is.Equal(t, "ok", sc.check(1, "There are 14 lamps. The digest starts with "+digest[:4]+"."))
		is.Equal(t, "unseen", sc.check(1, "There are 14 lamps. The digest is unseen."))
		is.Equal(t, "wrong", sc.check(1, "There are 12 lamps. The digest starts with "+digest[:4]+"."))
		is.Equal(t, "ok", sc.check(2, "Done."))
	})
}
