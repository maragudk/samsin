package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// finding is what one request of an experiment showed. The findings are written to findings.jsonl, one to a line.
type finding struct {
	Time      string `json:"time"`
	Exp       string `json:"exp"`
	Tool      string `json:"tool"`
	Candidate string `json:"candidate"`
	Model     string `json:"model"`
	// From is the model that started the conversation, where another went on with it.
	From string `json:"from,omitempty"`
	// Think is whether the first turn held a sum to work out without tools.
	Think bool `json:"think,omitempty"`
	Run   int  `json:"run"`
	// Step is the turn of the conversation, or the name of a probe.
	Step string `json:"step"`
	// Request is which of the step's requests this was.
	Request         int      `json:"request"`
	Status          int      `json:"status"`
	Error           string   `json:"error,omitempty"`
	Input           int      `json:"input"`
	Read            int      `json:"read"`
	Shape           string   `json:"shape,omitempty"`
	Stop            string   `json:"stop,omitempty"`
	Refused         bool     `json:"refused,omitempty"`
	Transformations []string `json:"transformations,omitempty"`
	// Check is whether the answer that ended the step held what it should: ok, wrong, or unseen.
	Check string `json:"check,omitempty"`
	File  string `json:"file"`
}

// runner runs the experiments.
type runner struct {
	l *lab
	// sketches is the directory with the candidates' Lexicon sketches.
	sketches string
	runs     int
	probes   bool
	// think is whether the first turn holds a sum to work out without tools.
	think bool
}

// errRejected is the error of a step that the provider did not accept. It is a result, and not a failure of the
// experiment.
var errRejected = errors.New("the provider did not accept the request")

// send a request built from the records of the conversation and nothing else. The finding it returns is to be written
// with [runner.record], once it is known whether the answer held what it should.
func (x *runner) send(ctx context.Context, conv *conversation, s settings, f finding) (reply, finding, error) {
	pieces, err := conv.pieces()
	if err != nil {
		return reply{}, f, err
	}
	o, err := conv.offer(providerOf(s.Model))
	if err != nil {
		return reply{}, f, err
	}
	if s.IDs == "" {
		s.IDs = conv.c.ids
	}
	body, err := build(pieces, o, s)
	if err != nil {
		return reply{}, f, err
	}
	label := fmt.Sprintf("%s/%s/%d/%s/%d", f.Tool, f.Candidate, f.Run, f.Step, f.Request)
	if f.From != "" {
		label = f.From + ">" + label
	}
	r, e, err := x.l.send(ctx, s.Model, label, body)
	if err != nil {
		return reply{}, f, err
	}
	f.Time, f.Model, f.Status, f.Error, f.File = e.Time, s.Model, e.Status, e.Error, e.File
	f.Input, f.Read, f.Shape, f.Stop, f.Refused, f.Transformations = e.Usage.Input, e.Usage.Read, e.Shape, e.Stop, e.Refused, e.Transformations
	return r, f, nil
}

// record writes a finding to findings.jsonl.
func (x *runner) record(f finding) error {
	line, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return x.l.append("findings.jsonl", line)
}

// turn lets the model work until it has answered what the person said last. Every request is built from the records.
// What comes back is written as records in the shapes of the conversation's candidate.
func (x *runner) turn(ctx context.Context, conv *conversation, sc scenario, s settings, f finding, turn int) error {
	provider := providerOf(s.Model)
	sent := declared(provider, offer{Functions: []function{readPage}}, s)
	if err := conv.offered(provider, []function{readPage}, s.BuiltIn, sent); err != nil {
		return err
	}
	for request := 1; request <= 6; request++ {
		f.Request = request
		r, f, err := x.send(ctx, conv, s, f)
		if err != nil {
			return err
		}
		if r.Status != 200 {
			return errors.Join(errRejected, x.record(f))
		}
		calls, err := conv.answer(s.Model, r.Items)
		if err != nil {
			return err
		}
		for _, call := range calls {
			if err := conv.result(s.Model, call.call, sc.run(provider, call.item)); err != nil {
				return err
			}
		}
		if len(calls) > 0 || r.Stop == "pause_turn" {
			if err := x.record(f); err != nil {
				return err
			}
			continue
		}
		var answer string
		for _, it := range r.Items {
			if it.Kind == kindMessage {
				answer += it.Clear
			}
		}
		check := sc.check(turn, answer)
		f.Check = check
		if err := x.record(f); err != nil {
			return err
		}
		fmt.Printf("  %s: %.300s\n", check, strings.ReplaceAll(answer, "\n", " "))
		return x.l.note(fmt.Sprintf("%s/%s/%d/%s", f.Tool, f.Candidate, f.Run, f.Step), "check "+check+" "+s.Model+cmpFrom(f.From))
	}
	return fmt.Errorf("%s: no answer after 6 requests", f.Step)
}

func cmpFrom(from string) string {
	if from == "" {
		return ""
	}
	return " from " + from
}

// probe is a way of building the next request other than the candidate's own, to learn what a provider takes.
type probe struct {
	name string
	// candidate is the candidate whose records the probe needs.
	candidate string
	// ran is whether the probe changes only what a tool run by the provider made. Without such a tool in the
	// conversation it would send the unchanged request again.
	ran    bool
	change func(*settings)
}

// conversation has the scenario's conversation with a model, once for each candidate and run, and tries the probes
// before the second turn.
func (x *runner) conversation(ctx context.Context, model, tool string, names []string) error {
	for run := 1; run <= x.runs; run++ {
		for _, name := range names {
			c, ok := candidates[name]
			if !ok {
				return fmt.Errorf("no candidate %q", name)
			}
			sc := newScenario(tool, rand.Text()[:12], providers[providerOf(model)].systemLines, x.think)
			s, err := app(model, tool, sc)
			if err != nil {
				return err
			}
			x.l.group = fmt.Sprintf("conversation-%s-%s-%s-%d-%s", model, tool, name, run, time.Now().UTC().Format("20060102-150405"))
			conv, err := newConversation(filepath.Join(x.l.out, x.l.group, "records"), c, x.sketches)
			if err != nil {
				return err
			}
			f := finding{Exp: "conversation", Tool: tool, Candidate: name, Run: run, Think: x.think}
			for turn, text := range sc.turns {
				if err := conv.say(text); err != nil {
					return err
				}
				if turn == 1 && x.probes {
					for _, p := range []probe{
						// The first is the request as the candidate builds it, to compare the others with.
						{name: "unchanged", candidate: "plain", change: func(*settings) {}},
						{name: "left-out", candidate: "plain", ran: true, change: func(s *settings) { s.LeaveOut = true }},
						{name: "undeclared", candidate: "plain", change: func(s *settings) { s.Undeclared = true }},
						{name: "left-out-undeclared", candidate: "plain", ran: true, change: func(s *settings) { s.LeaveOut, s.Undeclared = true, true }},
						{name: "as-function", candidate: "plain", ran: true, change: func(s *settings) { s.Own, s.Foreign = true, foreignFunction }},
						{name: "as-text", candidate: "plain", ran: true, change: func(s *settings) { s.Own, s.Foreign = true, foreignText }},
						{name: "ids-bare", candidate: "kinds", ran: true, change: func(s *settings) { s.IDs = "bare" }},
						{name: "ids-none", candidate: "kinds", ran: true, change: func(s *settings) { s.IDs = "none" }},
					} {
						if p.candidate != strings.TrimSuffix(name, "-id") || p.ran && !has(conv, providerOf(model)) {
							continue
						}
						changed := s
						p.change(&changed)
						f.Step, f.Request = p.name, 1
						_, sent, err := x.send(ctx, conv, changed, f)
						if err != nil {
							return err
						}
						if err := x.record(sent); err != nil {
							return err
						}
					}
				}
				f.Step = fmt.Sprintf("turn-%d", turn+1)
				err := x.turn(ctx, conv, sc, s, f, turn)
				if errors.Is(err, errRejected) {
					break
				}
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// has is whether the conversation holds anything that a tool run by the provider made.
func has(conv *conversation, provider string) bool {
	pieces, err := conv.pieces()
	return err == nil && slices.ContainsFunc(pieces, func(p piece) bool {
		return p.Provider == provider && (p.Run == runProvider || p.What == pieceItem)
	})
}

// cross starts the scenario's conversation at the first model, and goes on with it at each of the others, from the
// records, with each way of sending what the first provider's tool did.
func (x *runner) cross(ctx context.Context, names []string, tool string, candidateNames []string) error {
	if len(names) < 2 {
		return errors.New("cross needs the model that starts and at least one that goes on")
	}
	if tool == toolShell {
		// The app runs a shell, so its calls are function calls to every provider already.
		return errors.New("cross is for the tools that a provider runs: search or code")
	}
	first := names[0]
	for run := 1; run <= x.runs; run++ {
		for _, name := range candidateNames {
			c, ok := candidates[name]
			if !ok {
				return fmt.Errorf("no candidate %q", name)
			}
			sc := newScenario(tool, rand.Text()[:12], providers[providerOf(first)].systemLines, x.think)
			s, err := app(first, tool, sc)
			if err != nil {
				return err
			}
			x.l.group = fmt.Sprintf("cross-%s-%s-%s-%d-%s", first, tool, name, run, time.Now().UTC().Format("20060102-150405"))
			dir := filepath.Join(x.l.out, x.l.group)
			conv, err := newConversation(filepath.Join(dir, "records"), c, x.sketches)
			if err != nil {
				return err
			}
			f := finding{Exp: "cross", Tool: tool, Candidate: name, Run: run, Step: "turn-1", Think: x.think}
			if err := conv.say(sc.turns[0]); err != nil {
				return err
			}
			err = x.turn(ctx, conv, sc, s, f, 0)
			if errors.Is(err, errRejected) {
				continue
			}
			if err != nil {
				return err
			}
			if !has(conv, providerOf(first)) {
				// The model answered without its tool, so the forms below would be one and the same request.
				fmt.Printf("  %s did not use its tool\n", first)
				continue
			}
			if err := conv.say(sc.turns[1]); err != nil {
				return err
			}
			for _, second := range names[1:] {
				for _, foreign := range []string{foreignFunction, foreignText, foreignLeftOut} {
					if name == "item" && foreign != foreignText {
						// Its parts do not tell a call from a result, so there is nothing to make a function call of. And
						// leaving them out is the same request as with any other candidate.
						continue
					}
					fork, err := conv.fork(filepath.Join(dir, "records-"+second+"-"+foreign))
					if err != nil {
						return err
					}
					// The second model gets a system prompt of its own length, and its provider's tool of the same kind.
					there := newScenario(tool, sc.nonce, providers[providerOf(second)].systemLines, x.think)
					s, err := app(second, tool, there)
					if err != nil {
						return err
					}
					s.Foreign = foreign
					f := finding{Exp: "cross", Tool: tool, Candidate: name, Run: run, From: first, Step: foreign, Think: x.think}
					if err := x.turn(ctx, fork, sc, s, f, 1); err != nil && !errors.Is(err, errRejected) {
						return err
					}
				}
			}
		}
	}
	return nil
}

// fork is a copy of the conversation in a directory of its own, to go on from the same records in another way.
func (c *conversation) fork(dir string) (*conversation, error) {
	if err := os.CopyFS(dir, os.DirFS(c.s.dir)); err != nil {
		return nil, err
	}
	s := *c.s
	s.dir = dir
	if c.s.head != nil {
		head := *c.s.head
		s.head = &head
	}
	copied := *c
	copied.s = &s
	copied.models, copied.sets, copied.calls = maps.Clone(c.models), maps.Clone(c.sets), maps.Clone(c.calls)
	return &copied, nil
}
