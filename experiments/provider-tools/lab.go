package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// lab sends requests, and writes down what was sent, what came back, and what it cost.
type lab struct {
	out string
	// keys are the API keys by name.
	keys   map[string]string
	client *http.Client
	// budget is the most to spend in US dollars, across all runs that share the directory out.
	budget float64
	count  int
	// group names the experiment and run that requests are written down under.
	group string
}

func newLab(env, out string, budget float64) (*lab, error) {
	l := &lab{out: out, budget: budget, keys: map[string]string{}, client: &http.Client{
		Timeout: 10 * time.Minute,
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
		// Every value in the file is kept from being written, whether these experiments use it or not.
		if value != "" {
			l.keys[name] = value
			if id, secret, ok := strings.Cut(value, "."); ok && strings.HasSuffix(name, "_TOKEN") {
				l.keys["the first half of "+name], l.keys["the second half of "+name] = id, secret
			}
		}
	}

	if err := os.MkdirAll(out, 0o700); err != nil {
		return nil, err
	}
	return l, nil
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
	Refused         bool     `json:"refused,omitempty"`
	Shape           string   `json:"shape,omitempty"`
	Transformations []string `json:"transformations,omitempty"`
	Error           string   `json:"error,omitempty"`
	File            string   `json:"file"`
	// Note is what an experiment adds about the request: what it shows, or what was checked in the answer.
	Note string `json:"note,omitempty"`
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

// stopped is the path of the file that says a provider's answer cited its terms. While it is there, nothing more is sent
// to that provider.
func (l *lab) stopped(provider string) string {
	return filepath.Join(l.out, "stopped-"+provider+".txt")
}

// send one request, and write it down. A request the provider finds invalid is a result, not an error, and so is a
// refusal. An answer that cites the provider's terms stops everything that would go to that provider.
// mayStill is an error if an earlier answer of the provider ended everything for it, or if that cannot be told.
func (l *lab) mayStill(provider string) error {
	why, err := os.ReadFile(l.stopped(provider))
	switch {
	case err == nil:
		return fmt.Errorf("nothing is sent to %s: %s", provider, why)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("nothing is sent to %s: %w", provider, err)
	}
	return nil
}

func (l *lab) send(ctx context.Context, model, label string, body raw) (reply, entry, error) {
	name := providerOf(model)
	p, ok := providers[name]
	if !ok {
		return reply{}, entry{}, fmt.Errorf("no model %q", model)
	}
	if l.keys[p.keyName] == "" {
		return reply{}, entry{}, fmt.Errorf("no %s among the API keys", p.keyName)
	}
	if err := l.mayStill(name); err != nil {
		return reply{}, entry{}, err
	}
	spent, err := l.spent()
	if err != nil {
		return reply{}, entry{}, err
	}
	if spent >= l.budget {
		return reply{}, entry{}, fmt.Errorf("stopped: %.2f US dollars spent of a budget of %.2f", spent, l.budget)
	}

	l.count++
	file := filepath.Join(l.out, strings.ReplaceAll(l.group, "/", "_"), strings.ReplaceAll(fmt.Sprintf("%03d-%s-%s", l.count, model, label), "/", "_"))
	if err := l.write(file+".req.json", []byte(body)); err != nil {
		return reply{}, entry{}, err
	}

	var status int
	var resBody []byte
	for attempt := 0; ; attempt++ {
		status, resBody, err = l.post(ctx, p, model, body)
		if err != nil {
			return reply{}, entry{}, err
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			// The response is left out, since it can quote a part of the key.
			if citesTermsInError.Match(resBody) {
				why := fmt.Sprintf("%s answered %s with status %d and named its terms. The answer was not kept.", name, file, status)
				if err := l.write(l.stopped(name), []byte(why)); err != nil {
					return reply{}, entry{}, err
				}
				return reply{}, entry{}, errors.New("stopped: " + why)
			}
			return reply{}, entry{}, fmt.Errorf("status %d: the provider does not accept %s", status, p.keyName)
		}
		if status != http.StatusTooManyRequests && status < 500 || attempt == 4 {
			break
		}
		fmt.Printf("  (status %d, trying again)\n", status)
		select {
		case <-ctx.Done():
			return reply{}, entry{}, ctx.Err()
		case <-time.After(time.Duration(10*(attempt+1)) * time.Second):
		}
	}
	if err := l.write(file+".res.json", resBody); err != nil {
		return reply{}, entry{}, err
	}

	e := entry{Time: time.Now().UTC().Format(time.RFC3339), Group: l.group, Provider: name, Model: model, Label: label, Status: status, File: file}
	var r reply
	var parseErr error
	if status == http.StatusOK {
		r, parseErr = p.parse(resBody)
		e.Usage, e.Stop, e.Refused, e.Transformations, e.Shape = r.Usage, r.Stop, r.Refused, r.Transformations, shape(r.Items)
		e.Cost = cost(model, r.Usage, r.Items)
		if r.Usage.Input == 0 {
			// The figures are missing. Counting a token for each byte sent makes it more than it was.
			e.Error = "no usage in the response"
			e.Cost = cost(model, usage{Input: len(body), Output: 8000}, r.Items)
		}
	} else {
		var failure struct{ Error struct{ Message string } }
		_ = json.Unmarshal(resBody, &failure)
		e.Error = failure.Error.Message
		if e.Error == "" {
			e.Error = string(resBody)
		}
		r.Error = e.Error
	}
	r.Status, r.Body = status, resBody

	line, err := json.Marshal(e)
	if err != nil {
		return reply{}, entry{}, err
	}
	if err := l.append("results.jsonl", line); err != nil {
		return reply{}, entry{}, err
	}
	l.print(e)

	// A refusal is a result. An answer that says the request is not allowed, or names the terms, ends everything for
	// that provider, until a person has read it and removed the file.
	said := r.StopDetails
	if r.Refused {
		// What a refusal says can also be in the reason it stopped for, or in its text.
		said += " " + r.Stop
		for _, it := range r.Items {
			if it.Kind == kindMessage {
				said += " " + it.Clear
			}
		}
	}
	if status != http.StatusOK {
		said = e.Error
	}
	if r.Refused && citesTerms.MatchString(said) || status != http.StatusOK && citesTermsInError.MatchString(said) {
		why := fmt.Sprintf("%s said in %s: %s", name, file, said)
		if err := l.write(l.stopped(name), []byte(why)); err != nil {
			return reply{}, entry{}, err
		}
		return reply{}, entry{}, errors.New("stopped: " + why)
	}
	if parseErr != nil {
		return reply{}, entry{}, fmt.Errorf("%s: %w", file, parseErr)
	}
	return r, e, nil
}

func (l *lab) post(ctx context.Context, p provider, model string, body raw) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url(model), strings.NewReader(string(body)))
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

// note adds a line to the ledger that belongs to no request: something an experiment found by comparing or checking.
func (l *lab) note(label, text string) error {
	fmt.Printf("%-46s %s\n", label, text)
	line, err := json.Marshal(entry{Time: time.Now().UTC().Format(time.RFC3339), Group: l.group, Label: label, Note: text})
	if err != nil {
		return err
	}
	return l.append("results.jsonl", line)
}

func (l *lab) print(e entry) {
	fmt.Printf("%-46s %3d  in %6d  read %6d  write %6d  out %5d  thought %5d  %-12s %s",
		e.Label, e.Status, e.Usage.Input, e.Usage.Read, e.Usage.Write, e.Usage.Output, e.Usage.Reasoning, e.Shape, strings.Join(e.Transformations, "; "))
	if e.Refused {
		fmt.Print(" REFUSED")
	}
	if e.Error != "" {
		fmt.Printf(" %.400s", strings.ReplaceAll(e.Error, "\n", " "))
	}
	fmt.Println()
}

// list prints the names of the models that the provider of the given model lists.
func (l *lab) list(ctx context.Context, model string) error {
	p := providers[providerOf(model)]
	address := map[string]string{
		anthropic: "https://api.anthropic.com/v1/models?limit=100",
		openai:    "https://api.openai.com/v1/models",
		google:    "https://generativelanguage.googleapis.com/v1beta/models?pageSize=200",
		hetzner:   "https://inference.hetzner.com/v1/models",
	}[providerOf(model)]
	if err := l.mayStill(providerOf(model)); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	p.authorize(req.Header, l.keys[p.keyName])
	res, err := l.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	var listed struct {
		Data   []struct{ ID string }
		Models []struct{ Name string }
	}
	if err := json.NewDecoder(res.Body).Decode(&listed); err != nil {
		return err
	}
	for _, m := range listed.Data {
		fmt.Println(m.ID)
	}
	for _, m := range listed.Models {
		fmt.Println(m.Name)
	}
	return nil
}
