//go:build testnet

package main_test

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"maragu.dev/is"

	"maragu.dev/samsin/lexicons"
	"maragu.dev/samsin/llm"
	"maragu.dev/samsin/pdstest"
	"maragu.dev/samsin/space"
	"maragu.dev/samsin/standin"
)

const (
	assistantNSID    = "org.samsin.alpha.assistant"
	personaNSID      = "org.samsin.alpha.persona"
	modelNSID        = "org.samsin.alpha.model"
	toolsNSID        = "org.samsin.alpha.tools"
	conversationNSID = "org.samsin.alpha.conversation.meta"
	partNSID         = "org.samsin.alpha.conversation.part"

	harbourPath = "../../testdata/media/harbour.png"
	clockPath   = "../../standin/demo/clock.png"
)

// program is the path of the built program.
var program string

func TestMain(m *testing.M) {
	os.Exit(func() int {
		dir, err := os.MkdirTemp("", "samsin")
		if err != nil {
			panic(err)
		}
		defer func() { _ = os.RemoveAll(dir) }()
		program = filepath.Join(dir, "samsin")
		if out, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
			panic(fmt.Sprintf("error building: %v: %s", err, out))
		}
		return m.Run()
	}())
}

// The texts are made so that a change to them shows. longText is too long for a record.
var (
	longText   = "The car, a poem. " + strings.Repeat("Vroom, said the car. ", 2000)
	longOpaque = strings.Repeat("c2VhbGVk", 4000) + "=="
	longArgs   = `{"expression":  "1` + strings.Repeat(" + 0", 200) + strings.Repeat(" ", 25_000) + `"}`
)

func text(s string) *string { return &s }

// script of one conversation with everything in it that a conversation can hold.
func script() standin.Script {
	said := func(s string) standin.Piece { return standin.Piece{Kind: llm.Message, Text: text(s)} }
	return standin.Script{Turns: []standin.Turn{
		{Person: "  Hello, <b>Pip</b> & co. \u00e6\u00f8\u00e5 \U0001F9ED ", Answers: []standin.Answer{{Pieces: []standin.Piece{
			{Kind: llm.Thought, Text: text("\n A greeting. "), Opaque: "b3BhcXVlLTE="},
			{Kind: llm.Message, Text: text("Hello, Robin. \n"), Opaque: "b3BhcXVlLTI="},
		}}}},
		{Person: "How many boats?", Answers: []standin.Answer{{Pieces: []standin.Piece{
			{Kind: llm.Thought, Opaque: "b3BhcXVlLTM="},
			said("Three."),
		}}}},
		{Person: "Do two sums.", Answers: []standin.Answer{
			{Pieces: []standin.Piece{
				{Kind: llm.Thought, Text: text("Both at once."), Opaque: longOpaque},
				said("One moment."),
				{Kind: llm.ToolCall, Tool: "calculate", Text: text(`{ "expression":"6 * 7" }`), Opaque: "b3BhcXVlLTQ="},
				{Kind: llm.ToolCall, Tool: "calculate", Text: text(`{"expression"  : "3\u002f4"}`)},
			}},
			{Pieces: []standin.Piece{said("42 and 0.75.")}},
		}},
		{Person: "Divide by nothing.", Answers: []standin.Answer{
			{Pieces: []standin.Piece{{Kind: llm.ToolCall, Tool: "calculate", Text: text(`{"expression":"1/0"}`)}}},
			{Pieces: []standin.Piece{{Kind: llm.ToolCall, Tool: "calculate", Text: text(longArgs)}}},
			{CutOff: true},
			{Pieces: []standin.Piece{said("No.")}},
		}},
		{Person: "List the primes.", Answers: []standin.Answer{
			{Pieces: []standin.Piece{{Kind: llm.ToolCall, Tool: "list_primes", Text: text(`{"up_to":50000}`)}}},
			{Pieces: []standin.Piece{said("There they are.")}},
		}},
		{Person: "Draw a clock.", Answers: []standin.Answer{
			{CutOff: true, Pieces: []standin.Piece{said("Here is half a cl")}},
			{CutOff: true},
			{Pieces: []standin.Piece{said("Here:"), {Kind: llm.Message, File: "clock.png", MIMEType: "image/png"}}},
		}},
		{Person: longText, Answers: []standin.Answer{{Pieces: []standin.Piece{said("Lovely.")}}}},
		{Person: "And who are you?", Answers: []standin.Answer{{Pieces: []standin.Piece{
			{Kind: llm.Thought, Text: text("Not Clockwork.")},
			said("Pendulum."),
		}}}},
		{Person: "Clockwork, are you back?", Answers: []standin.Answer{{Pieces: []standin.Piece{said("I never left.")}}}},
	}}
}

// turns of the same conversation, as the lines the person types.
func turns(t *testing.T) [][]string {
	t.Helper()
	harbour, err := filepath.Abs(harbourPath)
	is.NotError(t, err)
	s := script()
	return [][]string{
		{s.Turns[0].Person},
		{fmt.Sprintf("/file %q %v", harbour, s.Turns[1].Person)},
		{s.Turns[2].Person},
		{s.Turns[3].Person},
		{s.Turns[4].Person},
		{s.Turns[5].Person},
		{s.Turns[6].Person},
		{"/model pendulum-2b", s.Turns[7].Person},
		{"/model clockwork-7b", s.Turns[8].Person},
	}
}

// expectedParts of the same conversation, as [describe] shows them.
func expectedParts(t *testing.T) []string {
	t.Helper()
	const (
		person   = "persona brain/human no-tools "
		clock    = "assistant clockwork-7b/local tools "
		pendulum = "assistant pendulum-2b/standin tools "
	)
	primes := primesUpTo(50_000)
	return []string{
		person + "message " + quote("  Hello, <b>Pip</b> & co. \u00e6\u00f8\u00e5 \U0001F9ED "),
		clock + "thought " + quote("\n A greeting. ") + " opaque " + quote("b3BhcXVlLTE="),
		clock + "message " + quote("Hello, Robin. \n") + " opaque " + quote("b3BhcXVlLTI="),
		person + "message " + blob("image/png", readFile(t, harbourPath)) + ` named "harbour.png"`,
		person + "message " + quote("How many boats?"),
		clock + "thought none opaque " + quote("b3BhcXVlLTM="),
		clock + "message " + quote("Three."),
		person + "message " + quote("Do two sums."),
		clock + "thought " + quote("Both at once.") + " opaque " + blob("application/octet-stream", []byte(longOpaque)),
		clock + "message " + quote("One moment."),
		clock + "toolCall calculate " + quote(`{ "expression":"6 * 7" }`) + " opaque " + quote("b3BhcXVlLTQ="),
		clock + "toolCall calculate " + quote(`{"expression"  : "3\u002f4"}`),
		clock + "toolResult of 10 " + quote("42"),
		clock + "toolResult of 11 " + quote("0.75"),
		clock + "message " + quote("42 and 0.75."),
		person + "message " + quote("Divide by nothing."),
		clock + "toolCall calculate " + quote(`{"expression":"1/0"}`),
		clock + "toolResult of 16 failed " + quote("cannot divide by zero"),
		clock + "toolCall calculate " + blob("application/json", []byte(longArgs)),
		clock + "toolResult of 18 failed " + quote("the expression is over 1000 characters"),
		clock + "message " + quote("No."),
		person + "message " + quote("List the primes."),
		clock + "toolCall list_primes " + quote(`{"up_to":50000}`),
		clock + "toolResult of 22 " + blob("text/plain", []byte(primes)),
		clock + "message " + quote("There they are."),
		person + "message " + quote("Draw a clock."),
		clock + "message " + quote("Here:"),
		clock + "message " + blob("image/png", readFile(t, clockPath)),
		person + "message " + blob("text/plain", []byte(longText)),
		clock + "message " + quote("Lovely."),
		person + "message " + quote("And who are you?"),
		pendulum + "thought " + quote("Not Clockwork."),
		pendulum + "message " + quote("Pendulum."),
		person + "message " + quote("Clockwork, are you back?"),
		clock + "message " + quote("I never left."),
	}
}

// primesUpTo n by trial division.
func primesUpTo(n int) string {
	var b strings.Builder
next:
	for i := 2; i <= n; i++ {
		for d := 2; d*d <= i; d++ {
			if i%d == 0 {
				continue next
			}
		}
		fmt.Fprintln(&b, i)
	}
	return b.String()
}

func quote(s string) string { return fmt.Sprintf("%q", s) }

func blob(mimeType string, data []byte) string {
	return fmt.Sprintf("blob(%v, %v bytes, %x)", mimeType, len(data), sha256.Sum256(data))
}

// session of the program at the terminal, from a home directory of its own that is empty at the start.
type session struct {
	account pdstest.Account
	script  string // Path of the script.
	// modelLog is the path of the log of what the models were sent, in all the runs. No run gets to see it.
	modelLog string
}

func newSession(t *testing.T) session {
	t.Helper()
	return newScriptedSession(t, script())
}

func newScriptedSession(t *testing.T, script standin.Script) session {
	t.Helper()
	dir := t.TempDir()
	b, err := json.Marshal(script)
	is.NotError(t, err)
	s := session{account: pdstest.NewAccount(t), script: filepath.Join(dir, "script.json"), modelLog: filepath.Join(dir, "model.log")}
	is.NotError(t, os.WriteFile(s.script, b, 0o600))
	is.NotError(t, os.WriteFile(filepath.Join(dir, "clock.png"), readFile(t, clockPath), 0o600))
	t.Logf("account %v, password %v", s.account.Handle, s.account.Password)
	return s
}

// run the program with the lines typed into it, and return what it printed. It must report no error, and leave no file.
func (s session) run(t *testing.T, lines ...string) string {
	t.Helper()
	home := t.TempDir()
	out := s.runIn(t, home, lines...)
	files, err := os.ReadDir(home)
	is.NotError(t, err)
	is.Equal(t, 0, len(files), "the program left files in its home directory")
	return out
}

// runIn is as [session.run], with the directory as the current one and as home, and says nothing of the files in it.
func (s session) runIn(t *testing.T, home string, lines ...string) string {
	t.Helper()
	modelLog := filepath.Join(t.TempDir(), "model.log")
	cmd := exec.CommandContext(t.Context(), program,
		"-script", s.script, "-model-log", modelLog, "-assistant", "Pip", "-person", "Robin")
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "TMPDIR=" + home,
		"SAMSIN_PDS=" + s.account.Host, "SAMSIN_HANDLE=" + s.account.Handle, "SAMSIN_PASSWORD=" + s.account.Password}
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	out, err := cmd.CombinedOutput()
	is.NotError(t, err, string(out))
	is.True(t, !strings.Contains(string(out), "error"), string(out))

	all, err := os.OpenFile(s.modelLog, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	is.NotError(t, err)
	_, err = all.Write(readFile(t, modelLog))
	is.NotError(t, err)
	is.NotError(t, all.Close())
	return string(out)
}

// record in the Space, with what the checks need of any of them.
type record struct {
	pdstest.Record
	uri string

	Conversation string
	Parent       *link
	By           string
	Model        link
	Tools        json.RawMessage
	Kind         struct {
		Type   string `json:"$type"`
		Name   string
		Call   *link
		Failed bool
	}
	ClearContent, OpaqueContent *content
	Name, Provider              string
}

type content struct {
	Type string `json:"$type"`
	Text string
	Blob struct {
		Ref struct {
			Link string `json:"$link"`
		}
		MIMEType string
	}
	// MIMEType of the blob, and Name of its file, as the record gives them.
	MIMEType, Name string
}

type link struct{ URI, CID string }

// records in the account's Space, by address, and the parts in the order of the chain.
func readRecords(t *testing.T, a pdstest.Account) (string, map[string]record, []record) {
	t.Helper()
	space := a.Space(t)
	records := map[string]record{}
	next := map[string]record{} // By the address of the parent, which is empty for the first part.
	parts := 0
	for _, raw := range a.Records(t, space) {
		r := record{Record: raw, uri: space + "/" + a.DID + "/" + raw.Collection + "/" + raw.RKey}
		if raw.Collection == toolsNSID {
			records[r.uri] = r
			continue
		}
		is.NotError(t, json.Unmarshal(raw.Value, &r), string(raw.Value))
		records[r.uri] = r
		if raw.Collection != partNSID {
			continue
		}
		parts++
		parent := ""
		if r.Parent != nil {
			parent = r.Parent.URI
		}
		_, isBranch := next[parent]
		is.True(t, !isBranch, "two parts have the same parent")
		next[parent] = r
	}

	var chain []record
	for r, ok := next[""]; ok; r, ok = next[r.uri] {
		chain = append(chain, r)
	}
	is.Equal(t, parts, len(chain), "not every part is in the chain")
	return space, records, chain
}

// describe a part in a line, without what differs from one run to another. A result names its call by its place.
func describe(t *testing.T, a pdstest.Account, space string, records map[string]record, chain []record, r record) string {
	t.Helper()
	collection := strings.Split(strings.TrimPrefix(r.By, space+"/"+a.DID+"/"), "/")[0]
	model := records[r.Model.URI]
	line := fmt.Sprintf("%v %v/%v ", strings.TrimPrefix(collection, "org.samsin.alpha."), model.Name, model.Provider)
	if r.Tools == nil {
		line += "no-"
	}
	line += "tools " + strings.TrimPrefix(r.Kind.Type, partNSID+"#")
	if r.Kind.Name != "" {
		line += " " + r.Kind.Name
	}
	if r.Kind.Call != nil {
		line += fmt.Sprintf(" of %v", slices.IndexFunc(chain, func(other record) bool { return other.uri == r.Kind.Call.URI }))
	}
	if r.Kind.Failed {
		line += " failed"
	}
	for i, content := range []*content{r.ClearContent, r.OpaqueContent} {
		switch {
		case content == nil && i == 0:
			line += " none"
			continue
		case content == nil:
			continue
		case i == 1:
			line += " opaque"
		}
		if content.Type == "org.samsin.alpha.defs#text" {
			line += " " + quote(content.Text)
			continue
		}
		line += " " + blob(content.MIMEType, a.Blob(t, space, content.Blob.Ref.Link))
		if content.Name != "" {
			line += " named " + quote(content.Name)
		}
	}
	return line
}

// Check 1 of the prototype's verification, together with make lint-lexicons.
func TestRecordsObeyTheLexicons(t *testing.T) {
	s := newSession(t)
	s.run(t, slices.Concat(turns(t)...)...)
	_, records, chain := readRecords(t, s.account)

	t.Run("every record validates, and so does its key", func(t *testing.T) {
		v, err := lexicons.NewValidator()
		is.NotError(t, err)
		counts := map[string]int{}
		for uri, r := range records {
			counts[r.Collection]++
			is.NotError(t, v.Validate(r.Collection, r.Value), uri)
			is.NotError(t, v.ValidateKey(r.Collection, r.RKey), uri)
			is.NotError(t, lexicons.CheckRules(r.Collection, r.Value), uri)
		}
		// One of each model and tool set, however many parts name it.
		is.Equal(t, fmt.Sprint(map[string]int{
			assistantNSID: 1, personaNSID: 1, modelNSID: 3, toolsNSID: 1, conversationNSID: 1, partNSID: len(expectedParts(t)),
		}), fmt.Sprint(counts))
	})

	t.Run("every link leads to a record in the Space, with the content it had", func(t *testing.T) {
		check := func(r record, l link) {
			target, ok := records[l.URI]
			is.True(t, ok, r.uri+" links to nothing: "+l.URI)
			is.Equal(t, target.CID, l.CID, r.uri)
		}
		for _, r := range chain {
			check(r, r.Model)
			if r.Parent != nil {
				check(r, *r.Parent)
			}
			if r.Kind.Call != nil {
				check(r, *r.Kind.Call)
			}
			if r.Tools != nil {
				var tools link
				is.NotError(t, json.Unmarshal(r.Tools, &tools))
				check(r, tools)
			}
			for _, uri := range []string{r.By, r.Conversation} {
				_, ok := records[uri]
				is.True(t, ok, r.uri+" names nothing: "+uri)
			}
		}
	})

	t.Run("a tool result is by the participant that made the call, and names the same model and tool set", func(t *testing.T) {
		results := 0
		for _, r := range chain {
			if r.Kind.Call == nil {
				continue
			}
			results++
			call := records[r.Kind.Call.URI]
			is.Equal(t, call.By, r.By)
			is.Equal(t, call.Model, r.Model)
			is.Equal(t, string(call.Tools), string(r.Tools))
		}
		is.Equal(t, 5, results)
	})
}

// Check 2 of the prototype's verification.
//
// The program chooses one thing that goes to the model and cannot be the same in two runs: the IDs of tool calls, which
// are the record keys of their parts. So before the two runs are compared, the key of each tool call part, as read from
// the PDS, is replaced by the call's place in the conversation, where it is the value of a member named id. Nothing else
// is replaced. Of the tools, the one that tells the time is not called.
func TestRecordsAreTheOnlyState(t *testing.T) {
	sent := func(t *testing.T, s session) []string {
		t.Helper()
		log := string(readFile(t, s.modelLog))
		_, _, chain := readRecords(t, s.account)
		calls := 0
		var ids []string // Of the calls and results, in the order of the chain.
		for _, r := range chain {
			if r.Kind.Call != nil {
				ids = append(ids, r.Kind.Call.URI[strings.LastIndex(r.Kind.Call.URI, "/")+1:])
			}
			if r.Kind.Type == partNSID+"#toolCall" {
				ids = append(ids, r.RKey)
			}
		}
		for line := range strings.Lines(log) {
			var request struct {
				Messages []struct{ Parts []struct{ ID string } }
			}
			is.NotError(t, json.Unmarshal([]byte(line), &request))
			var sent []string
			for _, m := range request.Messages {
				for _, p := range m.Parts {
					if p.ID != "" {
						sent = append(sent, p.ID)
					}
				}
			}
			is.True(t, len(sent) <= len(ids))
			is.EqualSlice(t, ids[:len(sent)], sent, "the ID of a call is not the record key of its part")
		}
		for _, r := range chain {
			if r.Kind.Type != partNSID+"#toolCall" {
				continue
			}
			calls++
			id := fmt.Sprintf(`"id":%q`, r.RKey)
			is.True(t, strings.Contains(log, id), "the model was not sent a call")
			log = strings.ReplaceAll(log, id, fmt.Sprintf(`"id":"call %v"`, calls))
		}
		is.Equal(t, 5, calls)
		is.True(t, !strings.Contains(log, s.account.DID), "the model was sent the account's DID")
		return slices.Collect(strings.Lines(log))
	}

	oneSitting := newSession(t)
	oneSitting.run(t, slices.Concat(turns(t)...)...)

	restarted := newSession(t)
	for _, turn := range turns(t) {
		restarted.run(t, turn...)
	}

	want, got := sent(t, oneSitting), sent(t, restarted)
	// Nine turns, four more requests with the results of tools, and three more after an answer that was cut off.
	is.Equal(t, 16, len(want))
	is.Equal(t, len(want), len(got))
	for i := range want {
		if want[i] != got[i] {
			at := 0
			for at < min(len(want[i]), len(got[i])) && want[i][at] == got[i][at] {
				at++
			}
			from := max(0, at-80)
			t.Errorf("request %v differs from byte %v on:\nin one sitting: %.200q\nrestarted:      %.200q", i, at, want[i][from:], got[i][from:])
		}
	}

	t.Run("and the requests hold the whole conversation", func(t *testing.T) {
		last := want[len(want)-1]
		for _, s := range []string{longText, longOpaque, "b3BhcXVlLTM=", "Not Clockwork.", `{ \"expression\":\"6 * 7\" }`, `"name":"harbour.png"`} {
			is.True(t, strings.Contains(last, s), s[:min(len(s), 40)])
		}
	})
}

// Opaque data goes back only to the provider it came from. A thought that has some goes nowhere else at all, and everything
// else in the conversation does.
func TestOpaqueDataStaysWithItsProvider(t *testing.T) {
	s := newSession(t)
	s.run(t, slices.Concat(turns(t)...)...)
	requests := slices.Collect(strings.Lines(string(readFile(t, s.modelLog))))
	n := len(requests)
	toPendulum, backToClockwork := requests[n-2], requests[n-1]
	is.True(t, strings.HasPrefix(toPendulum, `{"model":"pendulum-2b"`), toPendulum[:40])
	is.True(t, strings.HasPrefix(backToClockwork, `{"model":"clockwork-7b"`), backToClockwork[:40])

	for _, opaque := range []string{"b3BhcXVlLTE=", "b3BhcXVlLTI=", "b3BhcXVlLTM=", "b3BhcXVlLTQ=", longOpaque} {
		is.True(t, !strings.Contains(toPendulum, opaque), "sent to the other provider: "+opaque[:12])
		is.True(t, strings.Contains(backToClockwork, opaque), "not sent back to its provider: "+opaque[:12])
	}
	is.True(t, !strings.Contains(toPendulum, `"opaque"`))
	is.True(t, !strings.Contains(toPendulum, "A greeting."), "a thought with opaque data was sent to the other provider")
	for _, clear := range []string{"Hello, Robin.", "One moment.", "42 and 0.75.", "There they are.", "Lovely."} {
		is.True(t, strings.Contains(toPendulum, clear), clear)
	}
	is.True(t, strings.Contains(backToClockwork, "Not Clockwork."), "a thought in plain text was not sent on")
}

// Check 3 of the prototype's verification.
func TestTheWholeSessionIsInTheRecords(t *testing.T) {
	s := newSession(t)
	s.run(t, slices.Concat(turns(t)...)...)
	space, records, chain := readRecords(t, s.account)

	t.Run("every part is there, in order, with its text and blobs byte for byte", func(t *testing.T) {
		var got []string
		for _, r := range chain {
			got = append(got, describe(t, s.account, space, records, chain, r))
		}
		want := expectedParts(t)
		for i := range max(len(want), len(got)) {
			var w, g string
			if i < len(want) {
				w = want[i]
			}
			if i < len(got) {
				g = got[i]
			}
			if w != g {
				t.Errorf("part %v:\nwant %.300v\ngot  %.300v", i, w, g)
			}
		}
	})

	t.Run("the tool set is there, exactly as it was sent", func(t *testing.T) {
		var request struct {
			Tools []struct{ Name, Description, Schema string }
		}
		first, _, _ := bytes.Cut(readFile(t, s.modelLog), []byte("\n"))
		is.NotError(t, json.Unmarshal(first, &request))
		is.Equal(t, 3, len(request.Tools))

		i := slices.IndexFunc(chain, func(r record) bool { return r.Tools != nil })
		var tools link
		is.NotError(t, json.Unmarshal(chain[i].Tools, &tools))
		var stored struct {
			Tools []struct {
				Name, Description string
				Schema            struct{ Text string }
			}
		}
		is.NotError(t, json.Unmarshal(records[tools.URI].Value, &stored))
		is.Equal(t, len(request.Tools), len(stored.Tools))
		for i, sent := range request.Tools {
			is.Equal(t, sent.Name, stored.Tools[i].Name)
			is.Equal(t, sent.Description, stored.Tools[i].Description)
			is.Equal(t, sent.Schema, stored.Tools[i].Schema.Text)
		}
	})

	t.Run("nothing of an answer that was cut off is there", func(t *testing.T) {
		for uri, r := range records {
			is.True(t, !bytes.Contains(r.Value, []byte("half a cl")), uri)
		}
	})

	t.Run("the names are there", func(t *testing.T) {
		is.Equal(t, "Pip", records[space+"/"+s.account.DID+"/"+assistantNSID+"/self"].Name)
		is.Equal(t, "Robin", records[space+"/"+s.account.DID+"/"+personaNSID+"/self"].Name)
	})
}

// A text that is too long for a record is read back as it was in another process, whatever the PDS takes its first bytes
// for, wherever it is in the conversation. The program writes the parts of the first turn, the test those that the
// program's own tools do not give, and then the program is started again, and the model is sent all of it.
func TestLongTextIsReadBackInAnotherProcess(t *testing.T) {
	for _, test := range []struct{ start, atPDS string }{
		{"BM", "image/bmp"},
		{"GIF89a", "image/gif"},
		{"%PDF-1.4", "application/pdf"},
		{`<?xml version="1.0"?>`, "application/xml"},
		{"BMW makes cars", "image/bmp"},
		{"MAC addresses", "audio/ape"},
		{"SQLite is", "application/x-sqlite3"},
		{"The free tier", "video/quicktime"},
		{"Hello", ""}, // The PDS keeps the type that it was sent as.
	} {
		t.Run(test.start, func(t *testing.T) {
			t.Parallel()
			long := func(place string) string {
				return test.start + ", " + place + strings.Repeat(" \u00e6\"\\", 6000) + " \n"
			}
			typed := strings.TrimSuffix(long("typed"), "\n")
			s := newScriptedSession(t, standin.Script{Turns: []standin.Turn{
				{Person: typed, Answers: []standin.Answer{
					{Pieces: []standin.Piece{
						{Kind: llm.Thought, Text: text(long("thought")), Opaque: long("opaque thought")},
						{Kind: llm.Message, Text: text(long("said")), Opaque: long("opaque message")},
						{Kind: llm.ToolCall, Tool: "calculate", Text: text(long("arguments")), Opaque: long("opaque call")},
					}},
					{Pieces: []standin.Piece{{Kind: llm.Message, Text: text("So much.")}}},
				}},
				{Person: "Go on.", Answers: []standin.Answer{{Pieces: []standin.Piece{{Kind: llm.Message, Text: text("No.")}}}}},
			}})
			s.run(t, typed)

			account, err := space.LogIn(t.Context(), space.LogInOptions{Host: s.account.Host, Handle: s.account.Handle, Password: s.account.Password})
			is.NotError(t, err)
			spaces, err := account.Spaces(t.Context())
			is.NotError(t, err)
			conversations, err := spaces[0].Conversations(t.Context())
			is.NotError(t, err)
			c, err := spaces[0].OpenConversation(t.Context(), conversations[0].Key)
			is.NotError(t, err)
			calls, err := c.AppendAnswer(t.Context(), llm.Info{Name: "clockwork-7b", DisplayName: "Clockwork 7B", Provider: "local"},
				[]llm.Tool{{Name: "read", Schema: long("schema")}}, []llm.Piece{{Kind: llm.ToolCall, Tool: "read", Clear: &llm.Content{Text: "{}"}}})
			is.NotError(t, err)
			_, err = c.AppendResult(t.Context(), calls[0].Key, long("result"), false)
			is.NotError(t, err)

			s.run(t, "Go on.")
			requests := slices.Collect(strings.Lines(string(readFile(t, s.modelLog))))
			var request struct {
				Messages []struct {
					Parts []struct{ Kind, Text, MIMEType, Opaque string }
				}
			}
			is.NotError(t, json.Unmarshal([]byte(requests[len(requests)-1]), &request))
			var got [][3]string
			for _, m := range request.Messages {
				for _, p := range m.Parts {
					is.Equal(t, "", p.MIMEType, "a text was sent as a file")
					got = append(got, [3]string{p.Kind, p.Text, p.Opaque})
				}
			}
			is.Equal(t, 9, len(got))
			want := [][3]string{
				{"message", typed, ""},
				{"thought", long("thought"), long("opaque thought")},
				{"message", long("said"), long("opaque message")},
				{"toolCall", long("arguments"), long("opaque call")},
				{"toolResult", got[4][1], ""}, // The program's calculator says what is wrong with the arguments.
				{"message", "So much.", ""},
				{"toolCall", "{}", ""},
				{"toolResult", long("result"), ""},
				{"message", "Go on.", ""},
			}
			for i := range want {
				is.True(t, want[i] == got[i], fmt.Sprintf("part %v: want %.60q, got %.60q", i, want[i], got[i]))
			}

			// As someone sees it who has only the records: the type in the record, and the bytes in the blob.
			spaceAddress, records, chain := readRecords(t, s.account)
			is.Equal(t, 10, len(chain))
			stored := map[string]int{}
			check := func(c content, data string) {
				is.Equal(t, cmp.Or(test.atPDS, c.MIMEType), c.Blob.MIMEType)
				is.True(t, string(s.account.Blob(t, spaceAddress, c.Blob.Ref.Link)) == data, "the blob does not have the text")
				stored[c.MIMEType]++
			}
			for i, part := range want {
				if len(part[1]) > 20480 {
					check(*chain[i].ClearContent, part[1])
				}
				if part[2] != "" {
					check(*chain[i].OpaqueContent, part[2])
				}
			}
			for _, r := range records {
				if r.Collection != toolsNSID || !strings.Contains(string(r.Value), `"read"`) {
					continue
				}
				var set struct{ Tools []struct{ Schema content } }
				is.NotError(t, json.Unmarshal(r.Value, &set))
				check(set.Tools[0].Schema, long("schema"))
			}
			// The message typed, the thought, the message said, and the result. Then the arguments and the schema.
			is.Equal(t, fmt.Sprint(map[string]int{"text/plain": 4, "application/json": 2, "application/octet-stream": 3}), fmt.Sprint(stored))
		})
	}
}

// A file is stored under its bare name, wherever it was, and another process shows that name and saves the file under it.
func TestAFileKeepsItsName(t *testing.T) {
	const secret = "a folder that says too much"
	for _, test := range []struct {
		name, path string
		data       []byte
		shown      string
	}{
		{"an image", "Harbour at 3.15\u202fPM.png", readFile(t, harbourPath), `Robin: ["Harbour at 3.15\u202fPM.png", a file of type image/png, 65966 bytes]`},
		{"a text", "notes.txt", []byte("BMW makes cars.\r\n"), `Robin: ["notes.txt"] BMW makes cars.`},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := newScriptedSession(t, standin.Script{Turns: []standin.Turn{{Answers: []standin.Answer{{Pieces: []standin.Piece{{Kind: llm.Message, Text: text("Nice.")}}}}}}})
			folder := filepath.Join(t.TempDir(), secret, "photos")
			is.NotError(t, os.MkdirAll(folder, 0o700))
			is.NotError(t, os.WriteFile(filepath.Join(folder, test.path), test.data, 0o600))
			s.run(t, `/file "`+filepath.Join(folder, test.path)+`" What is this?`)

			_, records, chain := readRecords(t, s.account)
			is.Equal(t, test.path, chain[0].ClearContent.Name)
			for uri, r := range records {
				is.True(t, !strings.Contains(string(r.Value), secret), uri+" has the path")
			}
			is.True(t, !strings.Contains(string(readFile(t, s.modelLog)), secret), "the model was sent the path")

			home := t.TempDir()
			out := s.runIn(t, home, "/raw", "/save")
			is.True(t, strings.Contains(out, test.shown), out)
			is.True(t, strings.Contains(out, `"name": "`+test.path+`"`), out)
			files, err := os.ReadDir(home)
			is.NotError(t, err)
			is.Equal(t, 1, len(files), out)
			is.Equal(t, test.path, files[0].Name())
			is.True(t, bytes.Equal(test.data, readFile(t, filepath.Join(home, test.path))), "the file is not as it was")
		})
	}
}

// Check 4 of the prototype's verification.
//
// A public record is written before the program runs, and another after. When both show up in public data, everything
// that was written between them would have shown up too.
func TestTheConversationIsPrivate(t *testing.T) {
	s := newSession(t)
	other := pdstest.NewAccount(t)
	owner := s.account
	before, after := "before-"+owner.Handle, "after-"+owner.Handle
	const publicNSID = "org.example.checks"
	writePublic := func(text string) {
		status, body := pdstest.Post(t, owner.Token, "com.atproto.repo.createRecord", map[string]any{
			"repo": owner.DID, "collection": publicNSID, "record": map[string]any{"$type": publicNSID, "text": text},
		})
		is.Equal(t, http.StatusOK, status, string(body))
	}

	writePublic(before)
	s.run(t, slices.Concat(turns(t)...)...)
	writePublic(after)

	space, records, chain := readRecords(t, owner)
	var blobs []string
	for _, r := range chain {
		if r.ClearContent != nil && r.ClearContent.Type == "org.samsin.alpha.defs#blob" {
			blobs = append(blobs, r.ClearContent.Blob.Ref.Link)
		}
		if r.OpaqueContent != nil && r.OpaqueContent.Type == "org.samsin.alpha.defs#blob" {
			blobs = append(blobs, r.OpaqueContent.Blob.Ref.Link)
		}
	}
	is.Equal(t, 6, len(blobs))

	// Each way to read something in the Space.
	type read struct {
		nsid   string
		params map[string]string
	}
	var reads []read
	for _, nsid := range []string{"listRecords", "listBlobs", "listRepoOps", "getLatestCommit", "getRepo"} {
		reads = append(reads, read{"com.atproto.space." + nsid, map[string]string{"space": space, "repo": owner.DID}})
	}
	for _, r := range records {
		reads = append(reads, read{"com.atproto.space.getRecord", map[string]string{"space": space, "repo": owner.DID, "collection": r.Collection, "rkey": r.RKey}})
	}
	for _, cid := range blobs {
		reads = append(reads, read{"com.atproto.space.getBlob", map[string]string{"space": space, "repo": owner.DID, "cid": cid}})
	}

	for _, who := range []struct {
		name, token string
		status      int
		error       string
	}{
		{"the owner can read all of it", owner.Token, http.StatusOK, ""},
		{"without a session none of it can be read", "", http.StatusUnauthorized, "AuthMissing"},
		{"another account can read none of it", other.Token, http.StatusBadRequest, "RepoNotFound"},
	} {
		t.Run(who.name, func(t *testing.T) {
			for _, r := range reads {
				status, body := pdstest.Get(t, who.token, r.nsid, r.params)
				is.Equal(t, who.status, status, r.nsid)
				is.True(t, who.error == "" || strings.Contains(string(body), `"error":"`+who.error+`"`), r.nsid+": "+string(body[:min(len(body), 200)]))
			}
		})
	}

	t.Run("another account is refused a credential for the Space, which the owner is given", func(t *testing.T) {
		ask := func(token string) (int, []byte) {
			_, body := pdstest.Get(t, token, "com.atproto.space.getDelegationToken", map[string]string{"space": space})
			var delegation struct{ Token string }
			is.NotError(t, json.Unmarshal(body, &delegation))
			is.True(t, delegation.Token != "", string(body))
			return pdstest.Post(t, "", "com.atproto.space.authorizeSpaceSync", map[string]any{
				"space": space, "delegationToken": delegation.Token,
				// The public half of some P-256 key. Using the credential would take the other half.
				"credentialKey": "did:key:zDnaeTiq1PdzvZXUaMdezchcMJQpBdH2VN4pgrrEhMCCmwSbb",
			})
		}
		status, body := ask(owner.Token)
		is.Equal(t, http.StatusOK, status, string(body))
		status, body = ask(other.Token)
		is.Equal(t, http.StatusBadRequest, status, string(body))
		is.True(t, strings.Contains(string(body), "SpaceNotFound"), string(body))
	})

	t.Run("no blob is public", func(t *testing.T) {
		for _, cid := range blobs {
			status, body := pdstest.Get(t, "", "com.atproto.sync.getBlob", map[string]string{"did": owner.DID, "cid": cid})
			is.Equal(t, http.StatusBadRequest, status)
			is.True(t, strings.Contains(string(body), "BlobNotFound"), string(body))
		}
		_, body := pdstest.Get(t, "", "com.atproto.sync.listBlobs", map[string]string{"did": owner.DID})
		is.Equal(t, `{"cids":[]}`, string(body))
	})

	t.Run("the public repository holds only the two public records", func(t *testing.T) {
		_, body := pdstest.Get(t, "", "com.atproto.repo.describeRepo", map[string]string{"repo": owner.DID})
		var repo struct{ Collections []string }
		is.NotError(t, json.Unmarshal(body, &repo))
		is.EqualSlice(t, []string{publicNSID}, repo.Collections)
		for _, nsid := range []string{assistantNSID, personaNSID, modelNSID, toolsNSID, conversationNSID, partNSID} {
			_, body := pdstest.Get(t, "", "com.atproto.repo.listRecords", map[string]string{"repo": owner.DID, "collection": nsid})
			is.Equal(t, `{"records":[]}`, string(body), nsid)
		}
	})

	// expectNoTrace of the Space in public data that has both public records.
	expectNoTrace := func(t *testing.T, public []byte) {
		t.Helper()
		is.True(t, bytes.Contains(public, []byte(before)), "the record from before is missing")
		is.True(t, bytes.Contains(public, []byte(after)), "the record from after is missing")
		traces := []string{"org.samsin", space[strings.LastIndex(space, "/")+1:], "Robin", "Hello, <b>Pip", "calculate", "clockwork", "b3BhcXVl", "Vroom"}
		for _, r := range records {
			if r.RKey != "self" {
				traces = append(traces, r.RKey)
			}
		}
		for _, data := range [][]byte{readFile(t, harbourPath), readFile(t, clockPath), []byte(longText), []byte(longOpaque)} {
			hash := sha256.Sum256(data)
			traces = append(traces, string(hash[:]))
		}
		for _, trace := range traces {
			is.True(t, !bytes.Contains(public, []byte(trace)), fmt.Sprintf("there is a trace of the Space: %q", trace))
		}
	}

	t.Run("nothing of it is in the public repository's export", func(t *testing.T) {
		status, body := pdstest.Get(t, "", "com.atproto.sync.getRepo", map[string]string{"did": owner.DID})
		is.Equal(t, http.StatusOK, status)
		expectNoTrace(t, body)
	})

	t.Run("nothing of it is on the public event stream", func(t *testing.T) {
		events := pdstest.EventsUntil(t, after)
		// The stream has everything since the network started, so only what came after the first public record counts.
		start := bytes.Index(events, []byte(before))
		is.True(t, start >= 0, "the record from before is missing")
		expectNoTrace(t, events[max(start, 0):])
	})
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	is.NotError(t, err)
	return b
}
