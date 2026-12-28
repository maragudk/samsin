// Package standin has a scripted model that stands in for a real one. It needs no network and no keys, and gives the
// same answer to the same request every time.
//
// A script says what to answer to each thing the person says. The model finds its place in the script from the request
// alone, as a real model would: from the last thing the person said, and from how many times it has been sent the results
// of tools since. Only cut-off answers take more than that, since the request that follows one is the same as before. The
// model counts how often it has been sent the same request in a row without giving a whole answer.
package standin

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"maragu.dev/samsin/llm"
)

// Script of what a model answers.
type Script struct {
	// Turns are looked through in order, and the first that fits is used.
	Turns []Turn `json:"turns"`
}

// Turn of the assistant, in answer to something the person says.
type Turn struct {
	// Person is the last thing the person said, or the MIME type in angle brackets if it was a file. An empty one fits
	// everything.
	Person string `json:"person"`
	// Answers in the order they are given. After one with tool calls, the next is given when their results are in. After
	// one that is cut off, the next is given when the model is asked again.
	Answers []Answer `json:"answers"`
}

type Answer struct {
	CutOff bool    `json:"cutOff"`
	Pieces []Piece `json:"pieces"`
}

type Piece struct {
	Kind   llm.Kind `json:"kind"`
	Text   *string  `json:"text"`
	Opaque string   `json:"opaque"`
	Tool   string   `json:"tool"`
	// File is the name of a file beside the script, and MIMEType is its type.
	File     string `json:"file"`
	MIMEType string `json:"mimeType"`

	data []byte
}

// LoadScript with the name from the files, and the files it names.
func LoadScript(files fs.FS, name string) (Script, error) {
	b, err := fs.ReadFile(files, name)
	if err != nil {
		return Script{}, fmt.Errorf("error loading script: %w", err)
	}
	var s Script
	if err := json.Unmarshal(b, &s, json.RejectUnknownMembers(true)); err != nil {
		return Script{}, fmt.Errorf("error loading script %v: %w", name, err)
	}
	for _, turn := range s.Turns {
		if n := len(turn.Answers); n == 0 || turn.Answers[n-1].CutOff {
			return Script{}, fmt.Errorf("error loading script %v: the turn for %q does not end in a whole answer", name, turn.Person)
		}
		for _, answer := range turn.Answers {
			for i := range answer.Pieces {
				p := &answer.Pieces[i]
				if p.File == "" {
					continue
				}
				if p.data, err = fs.ReadFile(files, path.Join(path.Dir(name), p.File)); err != nil {
					return Script{}, fmt.Errorf("error loading script %v: %w", name, err)
				}
			}
		}
	}
	return s, nil
}

// Model that follows a script.
type Model struct {
	info   llm.Info
	script Script
	sent   func(body []byte)

	mu    sync.Mutex
	last  string // The last request.
	times int    // How many times in a row it was sent, since a whole answer.
}

// NewModel that follows the script. sent is called with each request, exactly as the model gets it.
func NewModel(info llm.Info, script Script, sent func(body []byte)) *Model {
	return &Model{info: info, script: script, sent: sent}
}

func (m *Model) Info() llm.Info {
	return m.info
}

// Takes images of any type.
func (m *Model) Takes(_ context.Context, mimeType string) (bool, error) {
	return strings.HasPrefix(mimeType, "image/"), nil
}

// The request in the model's own format. A call's ID, name, and arguments are in the part that makes the call, and a
// result has the ID and name of its call.
type request struct {
	Model    string    `json:"model"`
	Tools    []tool    `json:"tools,omitempty"`
	Messages []message `json:"messages"`
}

type tool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitzero"`
	Schema      string `json:"schema"`
}

type message struct {
	Role  llm.Role `json:"role"`
	Parts []part   `json:"parts"`
}

type part struct {
	Kind     llm.Kind `json:"kind"`
	ID       string   `json:"id,omitzero"`
	Tool     string   `json:"tool,omitzero"`
	Failed   bool     `json:"failed,omitzero"`
	Text     *string  `json:"text,omitzero"`
	Name     string   `json:"name,omitzero"` // Of the file.
	MIMEType string   `json:"mimeType,omitzero"`
	Data     []byte   `json:"data,omitzero"`
	Opaque   string   `json:"opaque,omitzero"`
}

func encode(info llm.Info, req llm.Request) ([]byte, error) {
	r := request{Model: info.Name}
	for _, t := range req.Tools {
		r.Tools = append(r.Tools, tool(t))
	}
	for _, m := range req.Messages {
		encoded := message{Role: m.Role}
		for _, p := range m.Parts {
			e := part{Kind: p.Kind, Tool: p.Tool, Failed: p.Failed, Opaque: p.Opaque}
			switch p.Kind {
			case llm.ToolCall:
				e.ID = p.Key
			case llm.ToolResult:
				e.ID = p.Call
			}
			switch {
			case p.Clear == nil:
			case p.Clear.File != nil:
				e.Name = p.Clear.Name
				e.MIMEType, e.Data = p.Clear.File.MIMEType, p.Clear.File.Data
			default:
				e.Text = &p.Clear.Text
			}
			encoded.Parts = append(encoded.Parts, e)
		}
		r.Messages = append(r.Messages, encoded)
	}
	return json.Marshal(r)
}

// Answer with what the script says.
func (m *Model) Answer(ctx context.Context, req llm.Request) ([]llm.Piece, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	body, err := encode(m.info, req)
	if err != nil {
		return nil, fmt.Errorf("error encoding request: %w", err)
	}
	m.sent(body)

	m.mu.Lock()
	defer m.mu.Unlock()
	if string(body) != m.last {
		m.last, m.times = string(body), 0
	}
	m.times++

	said, rounds, err := place(req)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(m.script.Turns, func(t Turn) bool { return t.Person == "" || t.Person == said })
	if i < 0 {
		return nil, fmt.Errorf("the script has no answer to %q", said)
	}
	answer, ok := m.script.Turns[i].answer(rounds, m.times)
	if !ok {
		return nil, fmt.Errorf("the script has no more answers to %q", said)
	}
	if answer.CutOff {
		return nil, llm.ErrCutOff
	}
	m.last, m.times = "", 0

	var pieces []llm.Piece
	for _, p := range answer.Pieces {
		piece := llm.Piece{Kind: p.Kind, Tool: p.Tool, Opaque: p.Opaque}
		switch {
		case p.File != "":
			piece.Clear = &llm.Content{File: &llm.File{MIMEType: p.MIMEType, Data: p.data}}
		case p.Text != nil:
			piece.Clear = &llm.Content{Text: *p.Text}
		}
		pieces = append(pieces, piece)
	}
	return pieces, nil
}

// place in the conversation: the last thing the person said, and how many times results have come back since.
func place(req llm.Request) (string, int, error) {
	rounds := 0
	for _, m := range slices.Backward(req.Messages) {
		switch m.Role {
		case llm.RoleTools:
			rounds++
		case llm.RolePerson:
			last := m.Parts[len(m.Parts)-1]
			switch {
			case last.Clear == nil:
				return "", rounds, nil
			case last.Clear.File != nil:
				return "<" + last.Clear.File.MIMEType + ">", rounds, nil
			}
			return last.Clear.Text, rounds, nil
		}
	}
	return "", 0, errors.New("the person has not said anything")
}

// answer for a request sent the given number of times in a row, after a number of rounds of tool calls.
func (t Turn) answer(rounds, times int) (Answer, bool) {
	start := 0
	for range rounds {
		next := slices.IndexFunc(t.Answers[start:], func(a Answer) bool { return !a.CutOff })
		if next < 0 {
			return Answer{}, false
		}
		start += next + 1
	}
	for _, a := range t.Answers[start:] {
		times--
		if times == 0 || !a.CutOff {
			return a, true
		}
	}
	return Answer{}, false
}
