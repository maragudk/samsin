package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// lab sends requests, and writes down what was sent, what came back, and what it cost.
type lab struct {
	out string
	// keys are the API keys by name.
	keys map[string]string
	// urls are the addresses of servers of our own, by name.
	urls   map[string]string
	client *http.Client
	// budget is the most to spend in US dollars, across all runs that share the directory out.
	budget float64
	count  int
	// group names the experiment and run that requests are written down under.
	group string
	// step counts the requests of a conversation.
	step int
	// streaming asks Google for the answer in chunks.
	streaming bool
	// compare are the tokens to compare the next prompt with, where the provider gives its tokens.
	compare []int
}

func newLab(env, out string, budget float64) (*lab, error) {
	l := &lab{out: out, budget: budget, keys: map[string]string{}, urls: map[string]string{}, client: &http.Client{
		Timeout: 5 * time.Minute,
		// A redirect would take the key along to another address.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}

	data, err := os.ReadFile(env)
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(data)) {
		name, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(name, "#") {
			continue
		}
		value, _, _ = strings.Cut(value, " #")
		name, value = strings.TrimSpace(name), strings.Trim(strings.TrimSpace(value), `"'`)
		switch {
		case strings.HasSuffix(name, "_API_KEY"), strings.HasSuffix(name, "_TOKEN"):
			l.keys[name] = value
			// A token can be an ID and a secret with a dot between, and neither may be written down on its own.
			if id, secret, ok := strings.Cut(value, "."); ok && strings.HasSuffix(name, "_TOKEN") {
				l.keys["the first half of "+name], l.keys["the second half of "+name] = id, secret
			}
		case strings.HasSuffix(name, "_URL"):
			l.urls[name] = strings.TrimRight(value, "/")
		}
	}

	if err := os.MkdirAll(out, 0o700); err != nil {
		return nil, err
	}
	return l, nil
}

// spent is what all requests in the ledger cost, those of other processes that run at the same time included.
func (l *lab) spent() (float64, error) {
	entries, err := readLedger(l.out)
	if err != nil {
		return 0, err
	}
	var sum float64
	for _, e := range entries {
		sum += e.Cost
	}
	return sum, nil
}

// entry is one line of the ledger, results.jsonl.
type entry struct {
	Time            string   `json:"time"`
	Group           string   `json:"group"`
	Provider        string   `json:"provider"`
	Model           string   `json:"model"`
	Label           string   `json:"label"`
	Status          int      `json:"status"`
	Usage           usage    `json:"usage"`
	Cost            float64  `json:"cost"`
	Stop            string   `json:"stop,omitempty"`
	Shape           string   `json:"shape,omitempty"`
	Transformations []string `json:"transformations,omitempty"`
	// Same is how many tokens at the start the prompt shares with the one it is compared with, and Compared how many
	// that one has.
	Same     int    `json:"same,omitempty"`
	Compared int    `json:"compared,omitempty"`
	Error    string `json:"error,omitempty"`
	File     string `json:"file"`
	// Seconds is how long the request took, with retries, and Waited how much of it was for the server to start.
	Seconds float64 `json:"seconds,omitempty"`
	Waited  float64 `json:"waited,omitempty"`
}

func readLedger(out string) ([]entry, error) {
	f, err := os.Open(filepath.Join(out, "results.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var entries []entry
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var e entry
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, lines.Err()
}

// send one request, and write it down. A request the provider finds invalid is a result, not an error. An answer that
// ends in an unusual way, such as a refusal, is an error, after it is written down.
func (l *lab) send(ctx context.Context, provider, model, label string, body raw) (answer, entry, error) {
	if l.keys[providers[provider].keyName] == "" {
		return answer{}, entry{}, fmt.Errorf("no %s among the API keys", providers[provider].keyName)
	}
	if name := models[model].urlName; name != "" {
		// The address is left out of the error, in case a key was put there by mistake.
		if u, err := url.Parse(l.urls[name]); err != nil || u.Host == "" || l.urls[name] != "https://"+u.Host {
			return answer{}, entry{}, fmt.Errorf("no %s, or it is not just https:// and a host", name)
		}
	}
	spent, err := l.spent()
	if err != nil {
		return answer{}, entry{}, err
	}
	if spent >= l.budget {
		return answer{}, entry{}, fmt.Errorf("stopped: %.2f US dollars spent of a budget of %.2f", spent, l.budget)
	}

	l.count++
	file := filepath.Join(l.out, strings.ReplaceAll(l.group, "/", "_"), strings.ReplaceAll(fmt.Sprintf("%03d-%s-%s", l.count, model, label), "/", "_"))
	if err := l.write(file+".req.json", []byte(body)); err != nil {
		return answer{}, entry{}, err
	}

	var status int
	var resBody []byte
	begun, waited := time.Now(), time.Duration(0)
	for attempt := 0; ; attempt++ {
		var err error
		sent := time.Now()
		status, resBody, err = l.post(ctx, provider, model, body)
		if err != nil {
			return answer{}, entry{}, err
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			// The response is left out, since it can quote a part of the key.
			return answer{}, entry{}, fmt.Errorf("status %d: the provider does not accept %s", status, providers[provider].keyName)
		}
		if limit := providers[provider].coldStart; status == http.StatusServiceUnavailable && limit > 0 {
			// The server is starting. That is no failure, so it does not count as an attempt.
			if sent.Sub(begun) >= limit {
				break
			}
			if waited == 0 {
				fmt.Println("  (status 503, waiting for the server to start)")
			}
			attempt--
			select {
			case <-ctx.Done():
				return answer{}, entry{}, ctx.Err()
			case <-time.After(2 * time.Second):
			}
			waited = time.Since(begun)
			continue
		}
		if status != http.StatusTooManyRequests && status < 500 || attempt == 4 {
			break
		}
		fmt.Printf("  (status %d, trying again)\n", status)
		select {
		case <-ctx.Done():
			return answer{}, entry{}, ctx.Err()
		case <-time.After(time.Duration(10*(attempt+1)) * time.Second):
		}
	}
	if err := l.write(file+".res.json", resBody); err != nil {
		return answer{}, entry{}, err
	}

	e := entry{Time: time.Now().UTC().Format(time.RFC3339), Group: l.group, Provider: provider, Model: model, Label: label, Status: status, File: file,
		Seconds: time.Since(begun).Seconds(), Waited: waited.Seconds()}
	var a answer
	var parseErr error
	if status == http.StatusOK {
		if l.streaming {
			a, parseErr = parseGoogleStream(resBody)
		} else {
			a, parseErr = providers[provider].parse(resBody)
		}
		e.Usage, e.Stop, e.Transformations, e.Shape = a.Usage, a.Stop, a.Transformations, shape(a.Pieces)
		e.Cost = cost(model, a.Usage)
		if a.Prompt != nil && l.compare != nil {
			e.Same, e.Compared = common(a.Prompt, l.compare), len(l.compare)
		}
		if a.Usage.Input == 0 {
			// The figures are missing. Counting a token for each byte sent makes it more than it was.
			e.Error = "no usage in the response"
			e.Cost = cost(model, usage{Input: len(body), Output: maxOutput})
		}
	} else {
		var failure struct{ Error struct{ Message string } }
		_ = json.Unmarshal(resBody, &failure)
		e.Error = failure.Error.Message
		if e.Error == "" {
			e.Error = string(resBody)
		}
	}

	e.Cost += models[model].perHour * e.Seconds / 3600

	line, err := json.Marshal(e)
	if err != nil {
		return answer{}, entry{}, err
	}
	if err := l.append("results.jsonl", line); err != nil {
		return answer{}, entry{}, err
	}
	l.print(e)
	// A key in the response is caught when the response is written, but not if it is spelled with escapes in a stream.
	for _, p := range a.Pieces {
		for name, key := range l.keys {
			if key != "" && strings.Contains(p.Clear, key) {
				return answer{}, entry{}, fmt.Errorf("%s: the answer holds %s", file, name)
			}
		}
	}
	if parseErr != nil {
		return answer{}, entry{}, fmt.Errorf("%s: %w", file, parseErr)
	}
	if status == http.StatusOK {
		if err := checkStop(provider, a); err != nil {
			return answer{}, entry{}, fmt.Errorf("%s: %w", file, err)
		}
	}
	return a, e, nil
}

func (l *lab) post(ctx context.Context, provider, model string, body raw) (int, []byte, error) {
	p := providers[provider]
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.urls[models[model].urlName]+p.url(model, l.streaming), strings.NewReader(string(body)))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	p.authorize(req.Header, l.keys[p.keyName])
	res, err := l.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = res.Body.Close() }()
	resBody, err := io.ReadAll(res.Body)
	return res.StatusCode, resBody, err
}

// keyIn is the name of a key that data holds, or "". A key that JSON data spells with escapes counts.
func (l *lab) keyIn(data []byte) string {
	var value any
	unescaped := ""
	if json.Unmarshal(data, &value) == nil {
		unescaped = fmt.Sprint(value)
	}
	for name, key := range l.keys {
		if key != "" && (bytes.Contains(data, []byte(key)) || strings.Contains(unescaped, key)) {
			return name
		}
	}
	return ""
}

// write a file that must not hold a key.
func (l *lab) write(file string, data []byte) error {
	if name := l.keyIn(data); name != "" {
		return fmt.Errorf("refusing to write %s: it holds %s", file, name)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

func (l *lab) append(name string, line []byte) error {
	if key := l.keyIn(line); key != "" {
		return fmt.Errorf("refusing to write %s: it holds %s", name, key)
	}
	f, err := os.OpenFile(filepath.Join(l.out, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

func (l *lab) print(e entry) {
	fmt.Printf("%-44s %3d  in %6d  read %6d  write %6d  out %5d  thought %5d  %-10s %s",
		e.Label, e.Status, e.Usage.Input, e.Usage.Read, e.Usage.Write, e.Usage.Output, e.Usage.Reasoning, e.Shape, strings.Join(e.Transformations, "; "))
	if e.Compared > 0 {
		fmt.Printf(" same %d of %d", e.Same, e.Compared)
	}
	if e.Waited > 0 {
		fmt.Printf(" waited %.0f s", e.Waited)
	}
	if e.Error != "" {
		fmt.Printf(" %.420s", strings.ReplaceAll(e.Error, "\n", " "))
	}
	fmt.Println()
}

// common is how many tokens at the start a and b share.
func common(a, b []int) int {
	n := 0
	for n < min(len(a), len(b)) && a[n] == b[n] {
		n++
	}
	return n
}

// shape is the kinds of the pieces of an answer in order: T for a thought, C for a tool call, M for a message.
func shape(pieces []piece) string {
	var b strings.Builder
	for _, p := range pieces {
		b.WriteString(map[string]string{kindThought: "T", kindToolCall: "C", kindMessage: "M"}[p.Kind])
	}
	return b.String()
}
