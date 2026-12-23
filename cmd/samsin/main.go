// Command samsin holds a conversation with an AI assistant in the terminal, and writes each part of it into the private
// Space of that assistant in the person's own atproto account.
//
// The records are the only state. The only files written are those that the person asks for, with /save or -model-log, and
// the only ones read are those that the person names. The account is given in the environment, or with flags:
//
//	SAMSIN_PDS       the URL of the account's PDS
//	SAMSIN_HANDLE    the account's handle
//	SAMSIN_PASSWORD  the account's password, not an app password, since those cannot reach a Space
//
// The models are scripted stand-ins.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"maragu.dev/samsin/chat"
	"maragu.dev/samsin/llm"
	"maragu.dev/samsin/space"
	"maragu.dev/samsin/standin"
	"maragu.dev/samsin/tool"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	host := flag.String("pds", "", "URL of the PDS. Default: $SAMSIN_PDS")
	handle := flag.String("handle", "", "handle of the account. Default: $SAMSIN_HANDLE")
	password := flag.String("password", "", "password of the account. Default: $SAMSIN_PASSWORD, which other users of the machine cannot see")
	assistant := flag.String("assistant", "", "name of the assistant to talk to, which is made if there is none. Default: the only one, or asked for")
	person := flag.String("person", "", "what a new assistant calls you. Default: asked for")
	model := flag.String("model", "", "name of the model to start with. Default: the one that answered last, or the first")
	script := flag.String("script", "", "file with a script for the stand-in models. Default: one for trying things out")
	modelLog := flag.String("model-log", "", "file to add each request to a model to, exactly as sent, one on each line. It is never read")
	debug := flag.Bool("debug", false, "log each request to the PDS and to the model, without credentials")
	flag.Parse()
	if flag.NArg() > 0 {
		return fmt.Errorf("unknown argument %q", flag.Arg(0))
	}

	*host = cmp.Or(*host, os.Getenv("SAMSIN_PDS"))
	*handle = cmp.Or(*handle, os.Getenv("SAMSIN_HANDLE"))
	*password = cmp.Or(*password, os.Getenv("SAMSIN_PASSWORD"))
	if *host == "" || *handle == "" || *password == "" {
		return fmt.Errorf("the account is missing. Set SAMSIN_PDS, SAMSIN_HANDLE, and SAMSIN_PASSWORD, or use the flags -pds, -handle, and -password")
	}

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	sent := func(body []byte) {
		log.Debug("Request to the model", "body", string(body))
	}
	if *modelLog != "" {
		f, err := os.OpenFile(*modelLog, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return fmt.Errorf("error opening the model log: %w", err)
		}
		defer func() { _ = f.Close() }()
		logOnly := sent
		sent = func(body []byte) {
			logOnly(body)
			if _, err := f.Write(append(body[:len(body):len(body)], '\n')); err != nil {
				log.Error("Error writing to the model log", "error", err)
			}
		}
	}

	models, err := standIns(*script, sent)
	if err != nil {
		return err
	}

	account, err := space.LogIn(ctx, space.LogInOptions{Host: *host, Handle: *handle, Password: *password, Log: log})
	if err != nil {
		return err
	}

	return chat.Run(ctx, chat.Options{
		Account:   account,
		Models:    models,
		Tools:     tool.All(),
		Assistant: *assistant,
		Person:    *person,
		Model:     *model,
		In:        os.Stdin,
		Out:       os.Stdout,
	})
}

// standIns that follow the script at the path, or the demo script if the path is empty. They have different providers, so
// that neither is sent the other's opaque data.
func standIns(path string, sent func(body []byte)) ([]llm.Model, error) {
	var script standin.Script
	var err error
	if path == "" {
		script, err = standin.Demo()
	} else {
		script, err = standin.LoadScript(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	}
	if err != nil {
		return nil, err
	}
	return []llm.Model{
		standin.NewModel(llm.Info{Name: "clockwork-7b", DisplayName: "Clockwork 7B", Provider: "local"}, script, sent),
		standin.NewModel(llm.Info{Name: "pendulum-2b", DisplayName: "Pendulum 2B", Provider: "standin"}, script, sent),
	}, nil
}
