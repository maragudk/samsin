// Command caching measures what the model providers need to accept a conversation that is rebuilt from stored pieces,
// and to reuse their prompt caches for it. See README.md.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func start(ctx context.Context) error {
	experiment := flag.String("exp", "", "the experiment to run")
	model := flag.String("model", "", "the model to run it with, or several with commas between for switch, handover, rethink, and across")
	rebuild := flag.String("rebuild", "experiments/caching/rebuild.py", "the second builder, for the builders experiment")
	wait := flag.Duration("wait", 6*time.Minute, "how long the lifetime experiment waits")
	arms := flag.String("arms", "verbatim,own,made-up", "the ways of building a request that the conversation experiment compares; there is also keep-thoughts, for models on servers of our own")
	probe := flag.Bool("probe", true, "send the finished conversation again with one change at a time, in the conversation experiment")
	times := flag.Int("times", 6, "how many times the rethink, recall, and across experiments ask")
	thoughts := flag.String("thoughts", thoughtsAsReasoning, "how the switch experiment sends a model the plain thoughts of another one: reasoning, left-out, or text")
	audio := flag.String("audio", "testdata/media/boats.wav", "the WAV file for the audio experiment")
	env := flag.String("env", ".env", "the file with the API keys")
	out := flag.String("out", "", "the directory to write requests, responses, and results to; keep it outside the repository")
	budget := flag.Float64("budget", 20, "stop when this many US dollars are spent, counting earlier runs with the same -out")
	flag.Parse()

	if *times < 1 || *times > 100 {
		return errors.New("-times must be from 1 to 100")
	}
	// Written so that NaN is refused too.
	if !(*budget > 0 && *budget <= 1000) {
		return errors.New("-budget must be more than 0 and at most 1000")
	}

	names := strings.Split(*model, ",")
	for _, name := range names {
		if _, ok := models[name]; !ok {
			return fmt.Errorf("unknown model %q", name)
		}
	}
	if len(names) > 1 && !slices.Contains([]string{"switch", "handover", "rethink", "across"}, *experiment) {
		return fmt.Errorf("the %s experiment takes one model", *experiment)
	}
	if !slices.Contains([]string{thoughtsAsReasoning, thoughtsLeftOut, thoughtsAsText}, *thoughts) {
		return fmt.Errorf("unknown way to send thoughts %q", *thoughts)
	}
	if *out == "" {
		return fmt.Errorf("-out is required")
	}
	if inside, err := insideRepository(*out); err != nil {
		return err
	} else if inside {
		return fmt.Errorf("-out must be outside the repository, so that nothing from it gets committed")
	}
	l, err := newLab(*env, *out, *budget)
	if err != nil {
		return err
	}
	// The random end keeps apart runs that start in the same second.
	l.group = fmt.Sprintf("%s-%s-%s-%s", *experiment, *model, time.Now().UTC().Format("20060102T150405"), rand.Text()[:4])
	if *experiment == "switch" {
		l.group += "-thoughts-" + *thoughts
	}
	// A model's name can hold a slash.
	l.group = strings.ReplaceAll(l.group, "/", "_")
	fmt.Println("##", l.group)

	switch *experiment {
	case "conversation":
		err = l.conversation(ctx, *model, strings.Split(*arms, ","), *probe)
	case "switch":
		err = l.switches(ctx, names, *thoughts)
	case "handover":
		err = l.handover(ctx, names)
	case "builders":
		err = l.builders(ctx, *model, *rebuild)
	case "stream":
		err = l.stream(ctx, *model)
	case "minimum":
		err = l.minimum(ctx, *model)
	case "lifetime":
		err = l.lifetime(ctx, *model, *wait)
	case "order":
		err = l.order(ctx, *model)
	case "rethink":
		err = l.rethink(ctx, names, *times)
	case "recall":
		err = l.recall(ctx, *model, *times)
	case "across":
		err = l.across(ctx, names, *times)
	case "image":
		err = l.image(ctx, *model)
	case "audio":
		err = l.audio(ctx, *model, *audio)
	case "branch":
		err = l.branch(ctx, *model)
	case "routing":
		err = l.routing(ctx, *model)
	default:
		return fmt.Errorf("unknown experiment %q", *experiment)
	}
	spent, ledgerErr := l.spent()
	fmt.Printf("## spent so far, all runs: %.4f US dollars\n", spent)
	return errors.Join(err, ledgerErr)
}

// insideRepository is whether dir, which need not exist yet, is in the repository that holds the working directory.
func insideRepository(dir string) (bool, error) {
	root, err := os.Getwd()
	if err != nil {
		return false, err
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		if root == filepath.Dir(root) {
			return false, errors.New("the working directory is not in the repository")
		}
		root = filepath.Dir(root)
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return false, err
	}

	path, err := filepath.Abs(dir)
	if err != nil {
		return false, err
	}
	// Follow links in the part of the path that exists.
	missing := ""
	for {
		real, err := filepath.EvalSymlinks(path)
		if err == nil {
			path = filepath.Join(real, missing)
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		missing = filepath.Join(filepath.Base(path), missing)
		path = filepath.Dir(path)
	}
	relative, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(relative), err
}

// maxOutput leaves room for thinking.
const maxOutput = 6000

// conversation holds the same conversation once for each arm, each with a cache of its own, and then probes the last if probe is set.
func (l *lab) conversation(ctx context.Context, model string, arms []string, probe bool) error {
	provider := providerOf(model)
	known := map[string]settings{
		// verbatim sends back everything a provider sent, byte for byte.
		"verbatim": {Verbatim: true},
		// own sends the least, with the provider's own tool call IDs.
		"own": {OwnIDs: true},
		// made-up sends the least, with made-up tool call IDs from the first replay on.
		"made-up": {},
		// keep-thoughts is made-up, and asks for the thoughts of finished turns to be kept.
		"keep-thoughts": {KeepThoughts: true},
	}
	for _, arm := range arms {
		if _, ok := known[arm]; !ok {
			return fmt.Errorf("unknown arm %q", arm)
		}
		if arm == "keep-thoughts" && provider != modal {
			return errors.New("the keep-thoughts arm is for models on servers of our own")
		}
	}
	if probe && arms[len(arms)-1] == "verbatim" {
		return errors.New("the last arm is the one that is probed, and that cannot be verbatim")
	}
	for i, arm := range arms {
		s := known[arm]
		s.Model, s.MaxOutput = model, maxOutput
		c := newConversation(provider)
		c.add(piece{By: byPerson, Kind: kindMessage, Clear: greeting})
		l.step, l.compare = 0, nil
		var loop *conversation
		for turn, text := range userTurns {
			if err := l.talk(ctx, provider, arm, c, s, text); err != nil {
				return err
			}
			if turn == 0 {
				// The conversation as it was just before the answer: the turn is open, and ends in a tool result.
				loop = c.clone()
				last := loop.indices(kindToolResult)
				if len(last) == 0 {
					return fmt.Errorf("%s: the model answered without the tool", arm)
				}
				loop.Pieces = loop.Pieces[:last[len(last)-1]+1]
			}
		}
		if err := l.save(c, arm); err != nil {
			return err
		}
		if i < len(arms)-1 || !probe {
			continue
		}

		c.add(piece{By: byPerson, Kind: kindMessage, Clear: goodbye})
		if err := l.probe(ctx, probes, provider, "end", c, s); err != nil {
			return err
		}
		names := []string{"same again", "first ID changed", "last ID changed", "all IDs changed", "no IDs", "no reasoning",
			"oldest reasoning left out", "newest reasoning left out", "arguments in another order", "own item IDs", "made-up item IDs"}
		if plainThoughts(provider) {
			// Where a provider has several servers, requests can change between them, so a second look at the unchanged
			// conversation is needed.
			names = append(names, "same again, at the end")
		}
		if err := l.probe(ctx, probes, provider, "open turn", loop, s, names...); err != nil {
			return err
		}
	}
	return nil
}

func (l *lab) save(c *conversation, name string) error {
	data, err := json.MarshalIndent(c, "", "\t")
	if err != nil {
		return err
	}
	return l.write(filepath.Join(l.out, l.group, name+".stored.json"), data)
}
