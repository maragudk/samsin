package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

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
		is.True(t, l.write(filepath.Join(l.out, "a"), []byte(`{"a":["not-a-re\u0061l-key"]}`)) != nil)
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

	const ours = "google/gemma-4-12B-it"
	newOwnServer := func(t *testing.T, url string, respond func(*http.Request) (int, string)) *lab {
		t.Helper()
		dir := t.TempDir()
		env := filepath.Join(dir, "env")
		is.NotError(t, os.WriteFile(env, []byte("MODAL_SAMSIN_TOKEN=not-a-real-token\nMODAL_GEMMA4_URL="+url+"\n"), 0o600))
		l, err := newLab(env, filepath.Join(dir, "out"), 1)
		is.NotError(t, err)
		l.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			status, body := respond(req)
			return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
		})
		return l
	}
	const good = `{"choices":[{"finish_reason":"stop","message":{"content":"Yes."}}],"usage":{"prompt_tokens":10,"completion_tokens":2}}`

	t.Run("should send to our own server's address with the token, and to no address that is more or less than https and a host", func(t *testing.T) {
		l := newOwnServer(t, "https://example.com/", func(req *http.Request) (int, string) {
			is.Equal(t, "https://example.com/v1/chat/completions", req.URL.String())
			is.Equal(t, "Bearer not-a-real-token", req.Header.Get("Authorization"))
			return http.StatusOK, good
		})
		a, _, err := l.send(t.Context(), modal, ours, "x", "{}")
		is.NotError(t, err)
		is.Equal(t, 10, a.Usage.Input)

		for _, url := range []string{"", "http://example.com", "https://", "https://example.com/path", "https://a:b@example.com", "https://example.com?key=b"} {
			l := newOwnServer(t, url, func(*http.Request) (int, string) {
				t.Error("a request was sent")
				return http.StatusOK, good
			})
			_, _, err := l.send(t.Context(), modal, ours, "x", "{}")
			is.True(t, err != nil && strings.Contains(err.Error(), "MODAL_GEMMA4_URL"), url)
		}
	})

	t.Run("should wait for our own server to start, and count the time it took as cost", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			begun := time.Now()
			l := newOwnServer(t, "https://example.com", func(*http.Request) (int, string) {
				if time.Since(begun) < 3*time.Minute {
					return http.StatusServiceUnavailable, ""
				}
				return http.StatusOK, good
			})
			_, e, err := l.send(t.Context(), modal, ours, "x", "{}")
			is.NotError(t, err)
			is.Equal(t, http.StatusOK, e.Status)
			is.Equal(t, 180.0, e.Waited)
			is.Equal(t, 180.0, e.Seconds)
			is.True(t, e.Cost > 0)
			is.Equal(t, models[ours].perHour*180/3600, e.Cost)
		})
	})

	t.Run("should give up on our own server when it does not start", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			begun := time.Now()
			l := newOwnServer(t, "https://example.com", func(*http.Request) (int, string) { return http.StatusServiceUnavailable, "" })
			_, e, err := l.send(t.Context(), modal, ours, "x", "{}")
			is.NotError(t, err)
			is.Equal(t, http.StatusServiceUnavailable, e.Status)
			is.Equal(t, 20*time.Minute, time.Since(begun))
		})
	})

	t.Run("should refuse to write half of a token", func(t *testing.T) {
		dir := t.TempDir()
		env := filepath.Join(dir, "env")
		is.NotError(t, os.WriteFile(env, []byte("MODAL_SAMSIN_TOKEN=made-up-id.made-up-secret\n"), 0o600))
		l, err := newLab(env, filepath.Join(dir, "out"), 1)
		is.NotError(t, err)
		for _, text := range []string{"x made-up-id x", "x made-up-secret x"} {
			is.True(t, l.write(filepath.Join(l.out, "a"), []byte(text)) != nil, text)
		}
	})

	t.Run("should not write down the response when the token is not accepted", func(t *testing.T) {
		l := newOwnServer(t, "https://example.com", func(*http.Request) (int, string) { return http.StatusUnauthorized, "secret" })
		_, _, err := l.send(t.Context(), modal, ours, "x", "{}")
		is.True(t, err != nil && strings.Contains(err.Error(), "MODAL_SAMSIN_TOKEN") && !strings.Contains(err.Error(), "secret"))
	})
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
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
