package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// apiError is a provider's answer that a request failed.
type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("the provider answered with status %v: %v", e.status, e.message)
}

// post the body, and return the response if its status is 200. A request that failed for a passing reason is sent again.
func (m *Model) post(ctx context.Context, body []byte) ([]byte, error) {
	start := time.Now()
	isStarting := false
	for attempt := 1; ; attempt++ {
		res, err := m.do(ctx, http.MethodPost, m.url, body)
		if err == nil {
			return res, nil
		}
		failed, ok := err.(*apiError)
		if !ok {
			return nil, err
		}
		wait := time.Duration(attempt*attempt) * 2 * time.Second
		switch {
		case m.starts && failed.status == http.StatusServiceUnavailable:
			if time.Since(start) > 10*time.Minute {
				return nil, err
			}
			if !isStarting {
				m.log.Info("The server is starting, which takes a few minutes")
			}
			// It is no failure, so it is asked until it has started, and does not count as an attempt.
			isStarting = true
			attempt--
			wait = 3 * time.Second
		case failed.status != http.StatusTooManyRequests && failed.status < 500 || attempt >= 4:
			return nil, err
		default:
			m.log.Info("The provider is busy, trying again", "status", failed.status)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// do one request, and return the response if its status is 200. The error is an [apiError] if there was a response.
func (m *Model) do(ctx context.Context, method, url string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("error making the request: %w", err)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	m.authorize(req.Header, m.key)
	res, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error reaching %v: %w", m.info.Provider, m.clean(err))
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading the answer of %v: %w", m.info.Provider, m.clean(err))
	}

	switch res.StatusCode {
	case http.StatusOK:
		if m.redact(string(b)) != string(b) {
			return nil, errors.New("the answer has the key in it, so nothing of it is kept")
		}
		// An unpaired surrogate or a byte that is not UTF-8 would be replaced by another character without a word.
		if !jsontext.Value(b).IsValid(jsontext.AllowDuplicateNames(true)) {
			return nil, errors.New("the answer is not JSON in valid UTF-8, so I cannot store it as it is")
		}
		return b, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		// The response is left out, since it can quote a part of the key.
		return nil, &apiError{status: res.StatusCode, message: "the key is not accepted"}
	}

	var failure struct {
		Error struct{ Message string }
	}
	message := string(b)
	if json.Unmarshal(b, &failure) == nil && failure.Error.Message != "" {
		message = failure.Error.Message
	}
	message = strings.Join(strings.Fields(m.hideHost(m.redact(message))), " ")
	if runes := []rune(message); len(runes) > 500 {
		message = string(runes[:500]) + "…"
	}
	return nil, &apiError{status: res.StatusCode, message: message}
}

// cleanError has the message of another error, without what is not to be shown.
type cleanError struct {
	message string
	err     error
}

func (e *cleanError) Error() string { return e.message }

func (e *cleanError) Unwrap() error { return e.err }

// clean the message of the error of the key, and of the host of a server at Modal.
func (m *Model) clean(err error) error {
	return &cleanError{message: m.hideHost(m.redact(err.Error())), err: err}
}

// hideHost of a server at Modal.
func (m *Model) hideHost(s string) string {
	if m.hiddenHost == "" {
		return s
	}
	return strings.ReplaceAll(s, m.hiddenHost, "[address]")
}

// redact the key, and each of its parts, since a token for Modal is an ID and a secret with a dot between.
func (m *Model) redact(s string) string {
	for _, secret := range append([]string{m.key}, strings.Split(m.key, ".")...) {
		if len(secret) >= 8 {
			s = strings.ReplaceAll(s, secret, "[key]")
		}
	}
	return s
}

// lookUp what the provider says about something, as JSON.
func (m *Model) lookUp(ctx context.Context, url string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	b, err := m.do(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("error looking up %v: %w", m.info.Name, err)
	}
	if err := json.Unmarshal(b, into); err != nil {
		return fmt.Errorf("error looking up %v: %w", m.info.Name, err)
	}
	return nil
}
