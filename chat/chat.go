// Package chat holds a conversation with an assistant in the terminal. All it keeps is in the assistant's Space.
package chat

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"maragu.dev/samsin/llm"
	"maragu.dev/samsin/space"
	"maragu.dev/samsin/tool"
)

type Options struct {
	Account *space.Account
	// Models to choose from. There is at least one.
	Models []llm.Model
	// FindModel that is not among Models, by its provider and name. It is optional.
	FindModel func(ctx context.Context, provider, name string) (llm.Model, error)
	Tools     []tool.Tool

	// Assistant to talk to, by name. It is made if there is none. If empty, it is the only one there is, or asked for.
	Assistant string
	// Person is the name for a new persona. If empty, it is asked for.
	Person string
	// Model to start with, by name, or as provider:name. If empty, it is the one that gave the last answer in the
	// conversation, or else the first.
	Model string

	In  io.Reader
	Out io.Writer
}

type terminal struct {
	Options
	in *bufio.Reader

	space        *space.Space
	conversation *space.Conversation
	model        llm.Model
	listed       []space.Summary // As last shown to the person.
}

// Run until the person leaves, or In ends.
func Run(ctx context.Context, opts Options) error {
	t := &terminal{Options: opts, in: bufio.NewReader(opts.In), model: opts.Models[0]}

	if err := t.openSpace(ctx); err != nil {
		return err
	}
	if err := t.openLatest(ctx); err != nil {
		return err
	}
	if opts.Model != "" {
		if err := t.switchModel(ctx, opts.Model); err != nil {
			return err
		}
	} else {
		t.resumeModel(ctx)
	}

	t.printf("account       %v, %v\n", t.Account.Handle, t.Account.DID)
	t.printf("Space         %v\n", t.space.Address)
	t.printf("assistant     %v\n", t.space.AssistantName)
	t.printf("you           %v\n", t.space.PersonName)
	t.printConversation()
	t.printModel()
	t.printf("\nType a message, or /help.\n")

	for {
		t.printf("\n> ")
		line, err := t.readLine()
		if errors.Is(err, io.EOF) {
			t.printf("\n")
			return nil
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		quit, err := t.do(ctx, line)
		if err != nil {
			t.printf("error: %v\n", err)
		}
		if quit {
			return nil
		}
	}
}

// do what the line says, and report whether the person wants to leave.
func (t *terminal) do(ctx context.Context, line string) (bool, error) {
	if !strings.HasPrefix(line, "/") {
		return false, t.exchange().say(ctx, llm.Content{Text: line})
	}

	command, args, _ := strings.Cut(line, " ")
	args = strings.TrimSpace(args)
	switch command {
	case "/file":
		path, message := splitPath(args)
		if path == "" {
			return false, errors.New("which file? For example: /file photo.jpg What is this?")
		}
		file, err := readFile(path)
		if err != nil {
			return false, err
		}
		name := bareName(path)
		if name == "" {
			t.printf("(The name of the file is not stored, since a record cannot hold it.)\n")
		}
		contents := []llm.Content{{File: &file, Name: name}}
		if message != "" {
			contents = append(contents, llm.Content{Text: message})
		}
		return false, t.exchange().say(ctx, contents...)

	case "/again":
		parts := t.conversation.Parts()
		if n := len(parts); n == 0 || !parts[n-1].ByPerson && parts[n-1].Kind != llm.ToolResult && len(t.conversation.OpenCalls()) == 0 {
			return false, errors.New("there is nothing to answer")
		}
		return false, t.exchange().answer(ctx)

	case "/save":
		return false, t.save(args)

	case "/model":
		if args == "" {
			for _, m := range t.Models {
				mark := " "
				if m == t.model {
					mark = "*"
				}
				t.printf("%v %v\n", mark, describe(m.Info()))
			}
			if t.FindModel != nil {
				t.printf("Or any other, as provider:name, such as /model anthropic:claude-haiku-5-5\n")
			}
			return false, nil
		}
		if err := t.switchModel(ctx, args); err != nil {
			return false, err
		}
		t.printModel()
		return false, nil

	case "/new":
		c, err := t.space.StartConversation(ctx, args)
		if err != nil {
			return false, err
		}
		t.conversation = c
		t.printConversation()
		return false, nil

	case "/list":
		var err error
		if t.listed, err = t.space.Conversations(ctx); err != nil {
			return false, err
		}
		for i, s := range t.listed {
			mark := " "
			if s.Key == t.conversation.Key {
				mark = "*"
			}
			t.printf("%v %3v  %v  %4v parts  %v\n", mark, i+1, s.Key, s.Parts, shorten(oneLine(titleOf(s)), 60))
		}
		return false, nil

	case "/open":
		key := args
		if i, err := strconv.Atoi(args); err == nil && i >= 1 && i <= len(t.listed) {
			key = t.listed[i-1].Key
		}
		if key == "" {
			return false, errors.New("which conversation? /list shows them")
		}
		if err := t.open(ctx, key); err != nil {
			return false, err
		}
		t.resumeModel(ctx)
		t.printConversation()
		t.printModel()
		return false, nil

	case "/raw":
		records, err := t.conversation.Records(ctx)
		if err != nil {
			return false, err
		}
		b, err := json.Marshal(records, jsontext.WithIndent("  "))
		if err != nil {
			return false, fmt.Errorf("error encoding records: %w", err)
		}
		// JSON has escapes for the control characters that it does not escape by itself.
		var escaped strings.Builder
		for _, r := range string(b) {
			if r != '\n' && unicode.IsControl(r) {
				fmt.Fprintf(&escaped, `\u%04x`, r)
				continue
			}
			escaped.WriteRune(r)
		}
		t.printf("%v\n", escaped.String())
		return false, nil

	case "/help":
		t.printf("%v", `Type a message to send it. A line that starts with / is a command:

/file <path> [message]   send a file, such as an image, and a message with it
/again                   ask for an answer when there is none, for example after an error
/save                    save the last file in the conversation here, under the name it was sent with
/save <path>             save the last file from the assistant
/model [name]            list the models, or go on with another one, by its name or as provider:name
/new [title]             start another conversation
/list                    list the conversations
/open <number or key>    go on with another conversation
/raw                     show the records of this conversation
/quit                    leave
`)
		return false, nil

	case "/quit":
		return true, nil
	}
	return false, fmt.Errorf("there is no command %v. /help lists them", command)
}

func (t *terminal) exchange() *exchange {
	return &exchange{
		conversation: t.conversation,
		model:        t.model,
		tools:        t.Tools,
		show:         t.show,
		note:         func(s string) { t.printf("(%v)\n", s) },
	}
}

// openSpace of the assistant, after making what is missing.
func (t *terminal) openSpace(ctx context.Context) error {
	spaces, err := t.Account.Spaces(ctx)
	if err != nil {
		return err
	}

	// A Space without an assistant was left by a first use that did not get far.
	var unfinished *space.Space
	var assistants []*space.Space
	for _, s := range spaces {
		if s.AssistantName == "" {
			if s.Personal {
				unfinished = s
			}
			continue
		}
		assistants = append(assistants, s)
	}

	name := t.Assistant
	switch {
	case name == "" && len(assistants) == 1:
		t.space = assistants[0]
	case name == "" && len(assistants) == 0:
		if name, err = t.ask("What is your assistant called? "); err != nil {
			return err
		}
	case name == "":
		t.printf("Your assistants:\n")
		for _, s := range assistants {
			t.printf("  %v\n", s.AssistantName)
		}
		if name, err = t.ask("Who do you want to talk to? A new name makes a new assistant. "); err != nil {
			return err
		}
	}

	if t.space == nil {
		var named []*space.Space
		for _, s := range assistants {
			if s.AssistantName == name {
				named = append(named, s)
			}
		}
		switch len(named) {
		case 0:
			if t.space = unfinished; t.space == nil {
				if t.space, err = t.Account.CreateSpace(ctx); err != nil {
					return err
				}
			}
			if err := t.space.CreateAssistant(ctx, name); err != nil {
				return err
			}
		case 1:
			t.space = named[0]
		default:
			return fmt.Errorf("there are %v assistants named %v, and I cannot tell which one you mean", len(named), name)
		}
	}

	if !t.space.Personal {
		return fmt.Errorf("the Space %v is not a personal one, so others may read it. I only write into a private Space", t.space.Address)
	}

	if t.space.PersonName == "" {
		name := t.Person
		if name == "" {
			if name, err = t.ask(fmt.Sprintf("What should %v call you? ", t.space.AssistantName)); err != nil {
				return err
			}
		}
		if err := t.space.CreatePersona(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

// openLatest conversation, or start the first. If something in the latest cannot be read, the person is told what, and a
// new one is started, since from there they can reach the others.
func (t *terminal) openLatest(ctx context.Context) error {
	conversations, err := t.space.Conversations(ctx)
	if err != nil {
		return err
	}
	if len(conversations) > 0 {
		err := t.open(ctx, conversations[0].Key)
		// Another time it can be read, and would then no longer be the latest.
		if err == nil || errors.Is(err, space.ErrUnavailable) {
			return err
		}
		t.printf("error: %v\n", err)
		t.printf("(The latest conversation cannot be read, so this is a new one. /list shows the others, and /open goes on with one of them.)\n")
	}
	t.conversation, err = t.space.StartConversation(ctx, "")
	return err
}

// open a conversation.
func (t *terminal) open(ctx context.Context, key string) error {
	c, err := t.space.OpenConversation(ctx, key)
	if err != nil {
		return err
	}
	t.conversation = c

	parts := c.Parts()
	const shown = 10
	if len(parts) > shown {
		t.printf("(%v earlier parts)\n", len(parts)-shown)
	}
	for _, p := range parts[max(0, len(parts)-shown):] {
		t.show(p)
	}
	if len(parts) > 0 {
		t.printf("\n")
	}
	if c.Ends > 1 {
		t.printf("(This conversation has %v branches. Going on from the end of the one written to last.)\n", c.Ends)
	}
	for _, p := range parts {
		if !p.Kind.Known() {
			t.printf("(The part %v is of a kind I do not know, %v. No model is sent it.)\n", p.Key, string(p.Kind))
		}
	}
	return nil
}

// resumeModel that gave the last answer in the conversation, if there is one and it can be reached.
func (t *terminal) resumeModel(ctx context.Context) {
	for _, p := range slices.Backward(t.conversation.Parts()) {
		if p.ByPerson {
			continue
		}
		m, err := t.findModel(ctx, p.Model.Provider, p.Model.Name)
		if err != nil {
			t.printf("(The last answer was by %v, which I cannot reach.)\n(%v)\n", describe(p.Model), err)
			return
		}
		t.model = m
		return
	}
}

// switchModel to the one with the name, or with the provider and name.
func (t *terminal) switchModel(ctx context.Context, name string) error {
	m, err := t.lookUpModel(ctx, name)
	if err != nil {
		return err
	}
	mimeType, err := llm.Untakable(ctx, m, t.conversation.Parts())
	if err != nil {
		return err
	}
	if mimeType != "" {
		return fmt.Errorf("%v cannot go on with this conversation, since it cannot take a file of type %v", name, mimeType)
	}
	t.model = m
	return nil
}

func (t *terminal) lookUpModel(ctx context.Context, name string) (llm.Model, error) {
	for _, m := range t.Models {
		if m.Info().Name == name {
			return m, nil
		}
	}
	provider, rest, ok := strings.Cut(name, ":")
	if !ok {
		return nil, fmt.Errorf("there is no model %v. /model lists them", name)
	}
	return t.findModel(ctx, provider, rest)
}

// findModel by its provider and name, and keep it for the next time.
func (t *terminal) findModel(ctx context.Context, provider, name string) (llm.Model, error) {
	for _, m := range t.Models {
		if m.Info().Name == name && m.Info().Provider == provider {
			return m, nil
		}
	}
	if t.FindModel == nil {
		return nil, fmt.Errorf("there is no model %v from %v", name, provider)
	}
	m, err := t.FindModel(ctx, provider, name)
	if err != nil {
		return nil, err
	}
	t.Models = append(t.Models, m)
	return m, nil
}

// save the last file from the assistant at the path in args. If args has no path, save the last file in the conversation,
// whoever it is from, in the current folder and under the name that its record gives it.
func (t *terminal) save(args string) error {
	path, rest := splitPath(args)
	if rest != "" {
		return errors.New("a path with spaces goes in quotes")
	}
	path, err := expandHome(path)
	if err != nil {
		return err
	}
	for _, p := range slices.Backward(t.conversation.Parts()) {
		// A text with a name was a file too, but none that a path is meant for.
		isFile := p.Clear != nil && (p.Clear.File != nil || p.Clear.Name != "" && args == "")
		if !isFile || args != "" && p.ByPerson {
			continue
		}
		if args == "" {
			hint := ""
			if !p.ByPerson {
				hint = ". Give it one, for example: /save drawing.png"
			}
			switch path = p.Clear.Name; {
			case path == "":
				return errors.New("the last file has no name" + hint)
			case !isSafeName(path):
				return fmt.Errorf("the last file is named %q, which is not safe as the name of a file here%v", path, hint)
			}
		}
		file := p.Clear.File
		if file == nil {
			file = &llm.File{MIMEType: "text/plain", Data: []byte(p.Clear.Text)}
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("error saving: %w", err)
		}
		_, err = f.Write(file.Data)
		if err := errors.Join(err, f.Close()); err != nil {
			return fmt.Errorf("error saving: %w", err)
		}
		t.printf("Saved %v bytes of %v to %v\n", len(file.Data), file.MIMEType, path)
		return nil
	}
	if args == "" {
		return errors.New("there is no file in this conversation")
	}
	return errors.New("the assistant has not sent a file")
}

func (t *terminal) ask(question string) (string, error) {
	for {
		t.printf("%v", question)
		line, err := t.readLine()
		if err != nil {
			return "", fmt.Errorf("error reading an answer: %w", err)
		}
		if name := strings.TrimSpace(line); name != "" {
			return name, nil
		}
	}
}

// readLine without the line break. The last line need not have one.
func (t *terminal) readLine() (string, error) {
	line, err := t.in.ReadString('\n')
	if errors.Is(err, io.EOF) && line != "" {
		err = nil
	}
	return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), err
}

// bareName of the file at the path, without the folders before it, by the separators of any platform. It is empty if what
// is left is not a name that a record can hold. It is not made shorter, since that would be the name of another file.
func bareName(path string) string {
	path = path[len(filepath.VolumeName(path)):] // On Windows, "C:harbour.png" is a path too.
	name := path[strings.LastIndexAny(path, `/\`)+1:]
	const maxNameBytes = 255 // By the Lexicon.
	if name == "." || name == ".." || len(name) > maxNameBytes || !utf8.ValidString(name) {
		return ""
	}
	return name
}

// isSafeName reports whether a name from a record can be that of a new file in the current folder. Any app may have
// written it, so it can hold a path, hide the file, which a shell may then run at its start, or have characters that
// cannot be seen.
func isSafeName(name string) bool {
	isHarmful := func(r rune) bool {
		// Some scripts and emojis cannot be written without the two that join characters or keep them apart.
		isJoiner := r == '\u200c' || r == '\u200d'
		return r == '/' || r == '\\' || !unicode.IsGraphic(r) && !isJoiner
	}
	return filepath.IsLocal(name) && !strings.HasPrefix(name, ".") && !strings.ContainsFunc(name, isHarmful)
}

// readFile at the path, with its MIME type by its name, or else by its first bytes. An image often has the name of another
// format, which a provider refuses, so there the bytes count, unless they are not recognized or can be a drawing in text.
func readFile(path string) (llm.File, error) {
	path, err := expandHome(path)
	if err != nil {
		return llm.File{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return llm.File{}, fmt.Errorf("error reading the file: %w", err)
	}
	mimeType, byBytes := mime.TypeByExtension(filepath.Ext(path)), http.DetectContentType(data)
	isRecognized := byBytes != "application/octet-stream" && !strings.HasPrefix(byBytes, "text/")
	if mimeType == "" || strings.HasPrefix(mimeType, "image/") && isRecognized {
		mimeType = byBytes
	}
	mimeType, _, err = mime.ParseMediaType(mimeType)
	if err != nil {
		return llm.File{}, fmt.Errorf("error reading the type of the file: %w", err)
	}
	return llm.File{MIMEType: mimeType, Data: data}, nil
}

// expandHome directory at the start of the path.
func expandHome(path string) (string, error) {
	rest, ok := strings.CutPrefix(path, "~/")
	if !ok {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("error finding the home directory: %w", err)
	}
	return filepath.Join(home, rest), nil
}

// splitPath from what follows it. A path with spaces is in quotes, or has a backslash before each space.
func splitPath(s string) (string, string) {
	if s != "" && (s[0] == '"' || s[0] == '\'') {
		if path, rest, ok := strings.Cut(s[1:], s[:1]); ok {
			return path, strings.TrimSpace(rest)
		}
	}
	var path strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s):
			i++
			path.WriteByte(s[i])
		case s[i] == ' ':
			return path.String(), strings.TrimSpace(s[i:])
		default:
			path.WriteByte(s[i])
		}
	}
	return path.String(), ""
}

// show a part of the conversation, if it is of a known kind.
func (t *terminal) show(p llm.Part) {
	if !p.Kind.Known() {
		return
	}
	var text string
	switch {
	case p.Clear == nil:
		text = fmt.Sprintf("[%v bytes meant only for %v]", len(p.Opaque), p.Model.Provider)
	case p.Clear.File != nil:
		text = fmt.Sprintf("a file of type %v, %v bytes]", p.Clear.File.MIMEType, len(p.Clear.File.Data))
		if p.Clear.Name != "" {
			// In quotes, so that no name passes for something else that is printed.
			text = fmt.Sprintf("%q, %v", p.Clear.Name, text)
		}
		text = "[" + text
	case p.Clear.Name != "":
		text = fmt.Sprintf("[%q] %v", p.Clear.Name, p.Clear.Text)
	default:
		text = p.Clear.Text
	}

	switch {
	case p.ByPerson:
		t.printf("%v: %v\n", t.space.PersonName, text)
	case p.Kind == llm.Message:
		t.printf("%v: %v\n", t.space.AssistantName, text)
	case p.Kind == llm.Thought:
		t.printf("  thought: %v\n", text)
	case p.Kind == llm.ToolCall:
		t.printf("  tool call: %v %v\n", p.Tool, shorten(oneLine(text), 300))
	case p.Kind == llm.ToolResult && p.Failed:
		t.printf("  tool failed: %v: %v\n", p.Tool, shorten(oneLine(text), 300))
	case p.Kind == llm.ToolResult:
		t.printf("  tool result: %v: %v\n", p.Tool, shorten(oneLine(text), 300))
	}
}

func (t *terminal) printConversation() {
	t.printf("conversation  %v, %v parts", t.conversation.Key, len(t.conversation.Parts()))
	if t.conversation.Title != "" {
		t.printf(", %v", t.conversation.Title)
	}
	t.printf("\n")
}

func (t *terminal) printModel() {
	t.printf("model         %v\n", describe(t.model.Info()))
}

// printf to the terminal, without anything that could control it.
func (t *terminal) printf(format string, args ...any) {
	// There is nowhere to report that the terminal cannot be written to.
	_, _ = io.WriteString(t.Out, clean(fmt.Sprintf(format, args...)))
}

func describe(info llm.Info) string {
	return fmt.Sprintf("%v, from %v", info.Name, info.Provider)
}

func titleOf(s space.Summary) string {
	if s.Title != "" {
		return s.Title
	}
	return s.Start
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func shorten(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return fmt.Sprintf("%v… (%v bytes in all)", string(runes[:maxRunes]), len(s))
}

// clean text of what could control the terminal, such as escape sequences.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return unicode.ReplacementChar
		}
		return r
	}, s)
}
