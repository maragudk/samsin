// Command provider-tools tries out ways of storing providers' built-in tools in samsin's records, against the real APIs.
// See the README beside it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	exp := flag.String("exp", "", "the experiment: conversation, cross, secrets, examples, raw, or models")
	names := flag.String("model", "", "the model, or for cross the model that starts and those that go on, with commas between")
	tool := flag.String("tool", toolSearch, "the kind of tool: search, code, or shell")
	candidateNames := flag.String("candidate", "plain,kinds,item", "the candidates to try, with commas between")
	env := flag.String("env", ".env", "the file with the API keys")
	out := flag.String("out", "", "the directory for requests, responses, records, and the ledger; it must be outside the repository")
	budget := flag.Float64("budget", 12, "the most to spend in US dollars, across all runs with the same -out")
	body := flag.String("body", "", "for raw: the file with the request body")
	runs := flag.Int("runs", 3, "how many times each conversation is had")
	probes := flag.Bool("probes", true, "for conversation: whether the other ways of building a request are tried before the second turn")
	think := flag.Bool("think", false, "whether the first turn also holds a sum to work out without tools, so that the model thinks beside the tool's call")
	lexicons := flag.String("lexicons", "experiments/provider-tools/candidates", "the directory with the candidates' Lexicon sketches")
	flag.Parse()

	if *out == "" {
		return errors.New("-out is required")
	}
	if err := outsideRepository(*out); err != nil {
		return err
	}
	// These two send nothing, so they need no keys.
	switch *exp {
	case "secrets":
		return secrets(filepath.Join(*out, "secrets"), *lexicons)
	case "examples":
		return examples(filepath.Join(*out, "examples"), *lexicons, filepath.Join(filepath.Dir(*lexicons), "testdata"))
	}

	l, err := newLab(*env, *out, *budget)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	modelNames := strings.Split(*names, ",")
	for _, name := range modelNames {
		if _, ok := models[name]; !ok {
			return fmt.Errorf("no model %q", name)
		}
	}

	switch *exp {
	case "models":
		// The names of the models a provider lists, to check that the ones used here are current.
		return l.list(ctx, modelNames[0])
	case "raw":
		data, err := os.ReadFile(*body)
		if err != nil {
			return err
		}
		if named := stringOf(string(data), "model"); named != "" && named != modelNames[0] {
			// The price is that of the model named here.
			return fmt.Errorf("the body names the model %s, and -model %s", named, modelNames[0])
		}
		// A group of its own for each run, so that one run's files do not replace another's.
		l.group = "raw-" + time.Now().UTC().Format("20060102-150405")
		_, e, err := l.send(ctx, modelNames[0], filepath.Base(*body), raw(data))
		if err != nil {
			return err
		}
		fmt.Println(e.File + ".res.json")
	case "conversation":
		x := runner{l: l, sketches: *lexicons, runs: *runs, probes: *probes, think: *think}
		for _, name := range modelNames {
			if err := x.conversation(ctx, name, *tool, strings.Split(*candidateNames, ",")); err != nil {
				return err
			}
		}
	case "cross":
		x := runner{l: l, sketches: *lexicons, runs: *runs, think: *think}
		if err := x.cross(ctx, modelNames, *tool, strings.Split(*candidateNames, ",")); err != nil {
			return err
		}
	default:
		return fmt.Errorf("no experiment %q", *exp)
	}

	spent, err := l.spent()
	if err != nil {
		return err
	}
	fmt.Printf("spent so far, all runs: %.2f US dollars\n", spent)
	return nil
}

// outsideRepository is an error if the path is in a repository: this one, or one that this one's worktree lies in.
// What is written there holds whole conversations and providers' opaque data, which do not belong in a public
// repository.
func outsideRepository(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	// The directory may not be there yet, so the links are followed for the part of the path that is.
	rest := ""
	for {
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			abs = filepath.Join(real, rest)
			break
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			break
		}
		abs, rest = parent, filepath.Join(filepath.Base(abs), rest)
	}
	for dir := abs; ; dir = filepath.Dir(dir) {
		for _, mark := range []string{".git", "go.mod"} {
			if _, err := os.Stat(filepath.Join(dir, mark)); err == nil {
				return fmt.Errorf("-out %s is inside the repository at %s", path, dir)
			}
		}
		if dir == filepath.Dir(dir) {
			return nil
		}
	}
}
