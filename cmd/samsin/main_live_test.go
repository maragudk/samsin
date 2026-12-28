//go:build testnet && live

package main_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"maragu.dev/is"

	"maragu.dev/samsin/chat"
	"maragu.dev/samsin/lexicons"
	"maragu.dev/samsin/llm"
	"maragu.dev/samsin/pdstest"
	"maragu.dev/samsin/provider"
	"maragu.dev/samsin/space"
	"maragu.dev/samsin/standin"
	"maragu.dev/samsin/tool"
)

// Each test here asks real models, and costs money.

const (
	haiku     = "anthropic:claude-haiku-5-5"
	luna      = "openai:gpt-6-luna"
	helium    = "google:gemini-helium"
	qwen      = "hetzner:Qwen/Qwen4-35B-A3B"
	inkling   = "modal:thinkingmachines/Inkling-2-Mini"
	glimmer   = "modal:meta-models/Muse-Glimmer-30B" // This is 1.0.
	glimmer15 = "modal:meta-models/Muse-Glimmer-1.5-30B"
	deepseek  = "modal:deepseek-ai/DeepSeek-V4.1-Flash-1214" // Hosted by Modal, not on a server of ours.
	gemma12   = "modal:google/gemma-4-12B-it"
	gemma26   = "modal:google/gemma-4-26B-A4B-it"

	// These two check whether the earlier part of a conversation is as they left it, and haiku and luna do not.
	sonnet = "anthropic:claude-sonnet-5-6"
	sol    = "openai:gpt-6.2-sol"
)

// liveEnviron has only what is needed to reach the model, and fails if that is missing.
func liveEnviron(t *testing.T, model string) []string {
	t.Helper()
	providerName, _, _ := strings.Cut(model, ":")
	var environ []string
	for _, line := range os.Environ() {
		if strings.HasPrefix(line, strings.ToUpper(providerName)+"_") {
			environ = append(environ, line)
		}
	}
	if len(environ) == 0 {
		t.Fatalf("the environment has no %v_ variable. Run this with: make test-live", strings.ToUpper(providerName))
	}
	return environ
}

// startServer at Modal for the model, if it is one of ours, and only once. It keeps the caches of other providers from
// expiring while a server starts in the middle of a test.
func startServer(t *testing.T, model string) {
	t.Helper()
	if start, ok := servers[model]; ok {
		is.NotError(t, start())
	}
}

// servers of ours, by model. They are kept from test to test, so that each is asked to start only once.
var servers = map[string]func() error{
	inkling:   sync.OnceValue(func() error { return sayOK(inkling) }),
	glimmer:   sync.OnceValue(func() error { return sayOK(glimmer) }),
	glimmer15: sync.OnceValue(func() error { return sayOK(glimmer15) }),
	gemma12:   sync.OnceValue(func() error { return sayOK(gemma12) }),
	gemma26:   sync.OnceValue(func() error { return sayOK(gemma26) }),
}

func sayOK(model string) error {
	providerName, name, _ := strings.Cut(model, ":")
	m, err := provider.Open(context.Background(), provider.Options{Provider: providerName, Name: name, Environ: os.Environ()})
	if err != nil {
		return err
	}
	_, err = m.Answer(context.Background(), llm.Request{Messages: []llm.ConversationMessage{
		{Role: llm.RolePerson, Parts: []llm.Part{{Kind: llm.Message, ByPerson: true, Clear: &llm.Content{Text: "Say ok."}}}},
	}})
	return err
}

// try the check until the models do their part in it, at most three times, each from the start. The check returns what a
// model did not do, or nothing. A model can miss what is in front of it, or not think, which is no fault of the program. If
// it was not sent what it needs, no attempt may help. What the program can get wrong fails the test in any attempt.
func try(t *testing.T, check func() string) {
	t.Helper()
	const attempts = 3
	for attempt := 1; ; attempt++ {
		missed := check()
		if missed == "" {
			return
		}
		missed = fmt.Sprintf("attempt %v: %v", attempt, missed)
		is.True(t, attempt < attempts, missed)
		t.Log(missed)
	}
}

// sitting is what came of one run of the program with a real model.
type sitting struct {
	output   string
	requests []string // The bodies, exactly as sent.
	usages   []usage
}

type usage struct {
	input, cached, written, output int
}

// sit down with the model, type the lines, and quit. No line may lead to an error.
func sit(t *testing.T, a pdstest.Account, model string, lines ...string) sitting {
	t.Helper()
	s := tryToSit(t, a, model, lines...)
	is.True(t, !showsError(s.output), s.output)
	return s
}

// showsError reports whether the program says that something went wrong. It does so at the start of a line, or after its
// prompt. A model can say "error: " too, in a thought.
func showsError(output string) bool {
	return regexp.MustCompile(`(?m)^(> )?error: `).MatchString(output)
}

// tryToSit is as [sit], but for errors that the program shows. It starts from an empty home directory.
func tryToSit(t *testing.T, a pdstest.Account, model string, lines ...string) sitting {
	t.Helper()
	startServer(t, model)
	home := t.TempDir()
	modelLog := filepath.Join(t.TempDir(), "model.log")
	cmd := exec.CommandContext(t.Context(), program, "-debug", "-model-log", modelLog, "-assistant", "Pip", "-person", "Robin", "-model", model)
	cmd.Dir = home
	cmd.Env = append(liveEnviron(t, model), "HOME="+home, "TMPDIR="+home,
		"SAMSIN_PDS="+a.Host, "SAMSIN_HANDLE="+a.Handle, "SAMSIN_PASSWORD="+a.Password)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	out, err := cmd.CombinedOutput()
	log := readFile(t, modelLog)
	// This comes first, since the checks after it show the output when they fail.
	for _, line := range cmd.Env {
		name, value, _ := strings.Cut(line, "=")
		if !strings.HasSuffix(name, "_KEY") && !strings.HasSuffix(name, "_TOKEN") {
			continue
		}
		for _, secret := range append(strings.Split(value, "."), value) {
			if len(secret) >= 8 && (bytes.Contains(out, []byte(secret)) || bytes.Contains(log, []byte(secret))) {
				t.Fatalf("%v is in what the program wrote", name)
			}
		}
	}
	is.NotError(t, err, string(out))
	s := sitting{output: string(out)}
	// A request can hold line breaks, between the members of arguments that Google sent so.
	for d := json.NewDecoder(bytes.NewReader(log)); d.More(); {
		var request json.RawMessage
		is.NotError(t, d.Decode(&request))
		s.requests = append(s.requests, string(request))
	}
	s.usages = readUsages(t, model, s.output)
	is.True(t, len(s.requests) == 0 || len(s.usages) > 0, "the log does not say how many tokens were used")
	return s
}

// readUsages from the log, and check that the provider used all that it was sent.
func readUsages(t *testing.T, model, log string) []usage {
	t.Helper()
	usageLine := regexp.MustCompile(`msg="Answer from the model" provider=\S+ model=\S+ input=(\d+) cached=(\d+) written=(\d+) output=(\d+) removed=("[^\n]*"|\S*) duration`)
	var usages []usage
	for _, m := range usageLine.FindAllStringSubmatch(log, -1) {
		var u usage
		_, err := fmt.Sscan(strings.Join(m[1:5], " "), &u.input, &u.cached, &u.written, &u.output)
		is.NotError(t, err)
		usages = append(usages, u)
		t.Logf("usage %v input=%v cached=%v written=%v output=%v", model, u.input, u.cached, u.written, u.output)
		is.Equal(t, "", strings.Trim(m[5], `"`), "the provider left something out")
	}
	return usages
}

// lastWords of the assistant, from the records, without the separators that a model may put in a number. If the
// assistant did not end with an answer, it says so.
func lastWords(t *testing.T, chain []record) string {
	t.Helper()
	last := chain[len(chain)-1]
	is.True(t, last.Tools != nil, "the last part is by the person, or names no tool set: "+string(last.Value))
	if last.Kind.Type != partNSID+"#message" || last.ClearContent == nil {
		return "(the last part is not an answer)"
	}
	return strings.NewReplacer(",", "", " ", "", "\u202f", "", "\u00a0", "", "_", "", "*", "").Replace(last.ClearContent.Text)
}

// stored content as the program should read it back.
func stored(t *testing.T, a pdstest.Account, space string, c *content) string {
	t.Helper()
	switch {
	case c == nil:
		return ""
	case c.Type == "org.samsin.alpha.defs#text":
		return c.Text
	default:
		return string(a.Blob(t, space, c.Blob.Ref.Link))
	}
}

func jsonString(t *testing.T, s string) string {
	t.Helper()
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	is.NotError(t, e.Encode(s))
	return strings.TrimSuffix(b.String(), "\n")
}

// checkRequest that was sent to the model when the chain was as given: the IDs in it are the record keys of the calls, on
// each call and each result, in the order of the chain. Each result has its text beside the ID, and each text by the
// person is there. It has all the opaque data of the model's own provider, and none of another's.
func checkRequest(t *testing.T, a pdstest.Account, space string, records map[string]record, chain []record, model, request string) {
	t.Helper()
	providerName, _, _ := strings.Cut(model, ":")
	var keys []string
	for _, r := range chain {
		if r.Kind.Type == partNSID+"#toolCall" {
			keys = append(keys, r.RKey)
		}
		if r.Kind.Call != nil {
			key := r.Kind.Call.URI[strings.LastIndex(r.Kind.Call.URI, "/")+1:]
			keys = append(keys, key)
			// The call comes first, so the last place with the ID is the result. Google has the tool's name in between.
			result := request[strings.LastIndex(request, `"`+key+`"`)+1:]
			beforeText := regexp.MustCompile(`^\w+",(?:"name":"[^"]*","response":\{)?"\w+":`).FindString(result)
			is.True(t, beforeText != "" && strings.HasPrefix(result[len(beforeText):], jsonString(t, stored(t, a, space, r.ClearContent))), "the result of a call was not sent as it is")
		}
		if records[r.Model.URI].Provider == "human" && r.ClearContent != nil && r.ClearContent.Text != "" {
			is.True(t, strings.Contains(request, jsonString(t, r.ClearContent.Text)), "a text by the person was not sent as it is")
		}
		opaque := stored(t, a, space, r.OpaqueContent)
		if opaque == "" {
			continue
		}
		if strings.HasPrefix(opaque, "{") {
			// Its members go in an object that has others too.
			opaque = strings.Trim(opaque, "{}")
		}
		if records[r.Model.URI].Provider == providerName {
			is.True(t, strings.Contains(request, opaque), "opaque data did not go back to its provider")
		} else {
			is.True(t, !strings.Contains(request, opaque), "opaque data went to another provider")
		}
	}
	var sent []string
	for _, m := range regexp.MustCompile(`[{,]"(?:id|call_id|tool_use_id|tool_call_id)":"([^"]*)"`).FindAllStringSubmatch(request, -1) {
		sent = append(sent, m[1])
	}
	is.EqualSlice(t, keys, sent, "the IDs of the calls are not the keys of their records")
}

// puzzle that takes some thought. The answer is 80: 66 are divisible by 6, 40 by 10, and 13 by both, and those 13 are out.
const puzzle = "Now a puzzle. How many whole numbers from 1 to 400 are divisible by 6 or by 10, but not by 15? Work it out without a tool, and answer with the number only."

// Check 6 of the prototype's verification: a different model continues a conversation from its records, and the first one
// goes on after it.
//
// The product of two numbers of nine digits is more than a model can know without the calculator, and the first model is
// asked not to say it. So the second model has it from the tool's result, unless it calculates again, which is checked.
func TestLiveAnotherModelContinues(t *testing.T) {
	// It is the Auk, since the Dunlin can only be at the right end.
	const otherPuzzle = "Then solve this puzzle: four boats, the Auk, the Coot, the Dunlin, and the Eider, are moored in a row. The Auk is next to the Eider. " +
		"The Coot is at the left end, and the Dunlin is not next to the Coot or the Auk. Which boat is second from the left?"
	for _, pair := range [][2]string{
		{haiku, luna}, {haiku, helium}, {haiku, qwen}, {haiku, inkling},
		{luna, haiku}, {luna, helium}, {luna, qwen}, {luna, inkling},
		{helium, haiku}, {helium, luna}, {helium, qwen}, {helium, inkling},
		{qwen, haiku}, {qwen, luna}, {qwen, helium}, {qwen, inkling},
		{inkling, haiku}, {inkling, luna}, {inkling, helium}, {inkling, qwen},
		{glimmer, haiku}, {glimmer, luna}, {glimmer, helium}, {glimmer, qwen}, {glimmer, inkling},
		{haiku, glimmer}, {luna, glimmer}, {helium, glimmer}, {qwen, glimmer}, {inkling, glimmer},
		{glimmer15, haiku}, {glimmer15, luna}, {glimmer15, helium}, {glimmer15, qwen}, {glimmer15, inkling},
		{haiku, glimmer15}, {luna, glimmer15}, {helium, glimmer15}, {qwen, glimmer15}, {inkling, glimmer15},
		// They are sent a text beside a call in opposite ways, from the same records.
		{glimmer, glimmer15}, {glimmer15, glimmer},
		{deepseek, haiku}, {deepseek, luna}, {deepseek, helium}, {deepseek, qwen}, {deepseek, inkling},
		{haiku, deepseek}, {luna, deepseek}, {helium, deepseek}, {qwen, deepseek}, {inkling, deepseek},
		{sonnet, sol}, {sol, sonnet}, {sonnet, inkling}, {sol, inkling}, {sonnet, helium}, {sol, helium},
	} {
		first, second := pair[0], pair[1]
		t.Run(short(first)+" then "+short(second), func(t *testing.T) {
			t.Parallel()
			startServer(t, first)
			startServer(t, second)
			try(t, func() string {
				a := pdstest.NewAccount(t)
				x, y := 100_000_000+rand.Int64N(100_000_000), 10_000_000+rand.Int64N(10_000_000)
				product := fmt.Sprint(x * y)

				before := sit(t, a, first,
					fmt.Sprintf("My boat is called Tern. Use the calculator for %v * %v, and also list the primes up to 9000. Do not tell me the results. When you have both, say only: ready.", x, y),
					puzzle)
				space, records, half := readRecords(t, a)
				checkLexicons(t, records)
				checkRequest(t, a, space, records, half[:len(half)-answerParts(half)], first, before.requests[len(before.requests)-1])
				hasResult := slices.ContainsFunc(half, func(r record) bool {
					return r.Kind.Call != nil && stored(t, a, space, r.ClearContent) == product
				})
				if !hasResult {
					call := regexp.MustCompile(fmt.Sprintf(`"expression":\s*"%v ?\* ?%v"`, x, y))
					hasCall := slices.ContainsFunc(half, func(r record) bool {
						return r.Kind.Type == partNSID+"#toolCall" && call.MatchString(stored(t, a, space, r.ClearContent))
					})
					is.True(t, !hasCall, "the calculator was called right, and did not return the product")
					return "the first model did not calculate the product"
				}
				for _, r := range half {
					if r.Kind.Type == partNSID+"#message" && strings.Contains(stored(t, a, space, r.ClearContent), product) {
						return "the first model told the result"
					}
				}
				thoughts := func(chain []record) (thoughts, opaque int) {
					for _, r := range chain {
						if r.Kind.Type == partNSID+"#thought" {
							thoughts++
						}
						// Google puts its opaque data on what comes after a thought.
						if r.OpaqueContent != nil && (r.Kind.Type == partNSID+"#thought" || records[r.Model.URI].Provider == "google") {
							opaque++
						}
					}
					return thoughts, opaque
				}
				firstThoughts, firstOpaque := thoughts(half)
				if firstThoughts == 0 {
					return "the first model had no thought to be sent again"
				}
				providerName, _, _ := strings.Cut(first, ":")
				is.True(t, firstOpaque > 0 || providerName == "hetzner" || providerName == "modal", "the first model had no opaque data")

				between := sit(t, a, second, "You may tell me the results now. Take what I ask from what is above, and use no tool. "+otherPuzzle+
					" Give me three lines: the name of my boat, exactly what the calculator returned, and the boat that is second from the left.")
				_, records, whole := readRecords(t, a)
				checkLexicons(t, records)
				// This also checks that the second model was sent the product as the result, the name of the boat, and the question.
				// Its answer alone does not show that, since a model can work out the product if it thinks for long.
				checkRequest(t, a, space, records, whole[:len(half)+1], second, between.requests[0])
				usedTool := count(whole[len(half):], "#toolCall") > 0
				secondThoughts, _ := thoughts(whole[len(half):])
				// Where thoughts are plain text, one that was lost shows in the number of tokens. A token is a byte at least.
				if name, _, _ := strings.Cut(second, ":"); (name == "hetzner" || name == "modal") && secondThoughts == 0 && !usedTool {
					text := stored(t, a, space, whole[len(whole)-1].ClearContent)
					is.True(t, between.usages[len(between.usages)-1].output <= len(text)+20, "the second model wrote more than is stored")
				}
				if usedTool {
					return "the second model used a tool"
				}
				said := lastWords(t, whole)
				if !strings.Contains(said, product) || !strings.Contains(said, "Tern") {
					return fmt.Sprintf("want %v and Tern from the second model, in: %v", product, said)
				}
				// The puzzle is there to be thought about, so another answer than the right one does no harm.
				thirdLine := said[strings.LastIndex(strings.TrimSpace(said), "\n")+1:]
				boat := regexp.MustCompile("Auk|Coot|Dunlin|Eider").FindString(thirdLine)
				if boat == "" {
					return "there is no boat in: " + said
				}
				// Muse Glimmer 1.0 often does not think if it is sent no thought, and it is sent none of those with opaque data.
				if secondThoughts == 0 && (second != glimmer || firstOpaque == 0) {
					return "the second model had no thought in between"
				}

				after := sit(t, a, first, "You may tell me the results now. What did the calculator return, and which boat did the last answer say is second from the left? Take both from what is above, and use no tool.")
				_, records, all := readRecords(t, a)
				checkRequest(t, a, space, records, all[:len(whole)+1], first, after.requests[0])
				answer := jsonString(t, stored(t, a, space, whole[len(whole)-1].ClearContent))
				is.True(t, strings.Contains(after.requests[0], answer), "the second model's answer was not sent to the first")

				// All of what the first model was sent before is sent again, byte for byte, with more after it.
				last := strings.TrimSuffix(before.requests[len(before.requests)-1], "]}")
				is.True(t, strings.HasPrefix(after.requests[0], last), "the conversation did not start as before")
				t.Logf("back at %v: read %v of %v tokens from the cache, after a prompt of %v", first, after.usages[0].cached, after.usages[0].input, before.usages[len(before.usages)-1].input)
				read := after.usages[0].cached
				if read == 0 && providerName == "google" {
					// Google promises no more than to do its best.
					again := sit(t, a, first, "Thank you. Say only: bye.")
					read = again.usages[0].cached
					t.Logf("once more at %v: read %v", first, read)
				}
				// Hetzner, and Modal where it hosts the model, often miss their cache, also for a request they have just had.
				if providerName != "hetzner" && first != deepseek {
					is.True(t, read > before.usages[len(before.usages)-1].input/3, "the cache was not read")
				}
				checkLexicons(t, records)

				if count(all[len(whole):], "#toolCall") > 0 {
					return "the first model used a tool"
				}
				if last := lastWords(t, all); !strings.Contains(last, product) || !strings.Contains(last, boat) {
					// It can name the boat that it finds right itself. That both were sent is checked above.
					return fmt.Sprintf("want %v and %v, from %q, in: %v", product, boat, said, last)
				}
				return ""
			})
		})
	}
}

// short name of a model, for the name of a test.
func short(model string) string {
	return model[strings.LastIndexAny(model, ":/")+1:]
}

func count(chain []record, kind string) int {
	n := 0
	for _, r := range chain {
		if r.Kind.Type == partNSID+kind {
			n++
		}
	}
	return n
}

// answerParts is how many parts the last answer has.
func answerParts(chain []record) int {
	n := 0
	for _, r := range slices.Backward(chain) {
		if r.Tools == nil || r.Kind.Type == partNSID+"#toolResult" {
			break
		}
		n++
	}
	return n
}

func checkLexicons(t *testing.T, records map[string]record) {
	t.Helper()
	v, err := lexicons.NewValidator()
	is.NotError(t, err)
	for uri, r := range records {
		is.NotError(t, v.Validate(r.Collection, r.Value), uri)
		is.NotError(t, lexicons.CheckRules(r.Collection, r.Value), uri)
	}
}

// Check 6 with an image from the person in the first half. What the second model is asked about, the first one is not.
func TestLiveAnotherModelSeesTheImage(t *testing.T) {
	harbour, err := filepath.Abs(harbourPath)
	is.NotError(t, err)
	sent := base64.StdEncoding.EncodeToString(readFile(t, harbourPath))
	const lighthouse = "In the picture that I sent, what colour is the lighthouse? Answer with one word."

	for _, pair := range [][2]string{
		{haiku, luna}, {luna, helium}, {helium, qwen}, {qwen, haiku}, {sonnet, sol}, {sol, sonnet},
		{haiku, inkling}, {luna, inkling}, {helium, inkling}, {qwen, inkling},
		{inkling, haiku}, {inkling, luna}, {inkling, helium}, {inkling, qwen},
		{glimmer, haiku}, {glimmer, qwen}, {luna, glimmer}, {helium, glimmer}, {inkling, glimmer}, {glimmer, inkling},
		{glimmer15, haiku}, {glimmer15, qwen}, {luna, glimmer15}, {helium, glimmer15}, {inkling, glimmer15}, {glimmer15, inkling},
		{deepseek, haiku}, {deepseek, qwen}, {luna, deepseek}, {helium, deepseek}, {inkling, deepseek}, {deepseek, inkling},
	} {
		t.Run(short(pair[0])+" then "+short(pair[1]), func(t *testing.T) {
			t.Parallel()
			// Each attempt is a new conversation, so that no wrong answer leads to the next one.
			try(t, func() string {
				a := pdstest.NewAccount(t)
				before := sit(t, a, pair[0], fmt.Sprintf("/file %q How many boats are there? Answer with a number only.", harbour))
				_, _, half := readRecords(t, a)
				boats := strings.ToLower(lastWords(t, half))
				after := sit(t, a, pair[1], lighthouse)
				_, records, whole := readRecords(t, a)
				colour := strings.ToLower(lastWords(t, whole))
				for i, request := range []string{before.requests[0], after.requests[0]} {
					is.True(t, strings.Contains(request, sent), "the image was not sent as it is")
					// Google is the only one with a place for the name.
					is.Equal(t, strings.HasPrefix(pair[i], "google:"), strings.Contains(request, `"displayName":"harbour.png"`))
					is.Equal(t, strings.HasPrefix(pair[i], "google:"), strings.Contains(request, "harbour.png"))
				}
				checkLexicons(t, records)

				if (strings.Contains(boats, "3") || strings.Contains(boats, "three")) && strings.Contains(colour, "yellow") {
					return ""
				}
				return fmt.Sprintf("%q boats, and %q", boats, colour)
			})
		})
	}

	t.Run("and a model that takes no images does not go on", func(t *testing.T) {
		t.Parallel()
		a := pdstest.NewAccount(t)
		sit(t, a, qwen, fmt.Sprintf("/file %q How many boats are there? Answer with a number only.", harbour))
		_, _, half := readRecords(t, a)
		const textOnly = "hetzner:zai-org/GLM-5.3"
		refused := tryToSit(t, a, qwen, "/model "+textOnly)
		is.True(t, showsError(refused.output) && strings.Contains(refused.output, "image/png"), refused.output)
		is.Equal(t, 0, len(refused.requests))
		_, _, whole := readRecords(t, a)
		is.Equal(t, len(half), len(whole))
	})
}

// A text that the assistant said beside a tool call is seen again by the model, though some servers leave it out of the
// prompt. The history is made up, since a model does not always say something before it calls a tool.
func TestLiveATextBesideACallIsSeen(t *testing.T) {
	for _, model := range []string{haiku, luna, helium, qwen, inkling, glimmer, glimmer15, deepseek} {
		ask := func(t *testing.T, isAfter bool) {
			t.Parallel()
			startServer(t, model)
			providerName, name, _ := strings.Cut(model, ":")
			var sent string
			m, err := provider.Open(t.Context(), provider.Options{Provider: providerName, Name: name, Environ: liveEnviron(t, model),
				Sent: func(body []byte) { sent = string(body) }})
			is.NotError(t, err)

			tools := allTools()
			text := func(s string) *llm.Content { return &llm.Content{Text: s} }
			brain := llm.Info{Name: "brain", Provider: "human"}
			// A made-up thought can come from any model whose thoughts are plain text. Only models that take those are sent it.
			// Without one, Muse Glimmer 1.0 often does not think, and then does not look back.
			thinker := llm.Info{Name: "Qwen/Qwen4-35B-A3B", Provider: "hetzner"}
			parts := []llm.Part{
				{Key: "3n56a6b22252b", Kind: llm.Message, ByPerson: true, Model: brain, Clear: text("What is 12 * 12? Say first what you do.")},
				{Key: "3n56a6b22254b", Kind: llm.Thought, Model: thinker, Clear: text("I say what I do, and call the calculator.")},
				{Key: "3n56a6b22262b", Kind: llm.Message, Model: m.Info(), Clear: text("I will use the calculator. By the way, the lamp on the pier is purple.")},
				{Key: "3n56a6b22272b", Kind: llm.ToolCall, Model: m.Info(), Tool: "calculate", Clear: text(`{"expression":"12 * 12"}`)},
				{Key: "3n56a6b22322b", Kind: llm.ToolResult, Model: m.Info(), Tool: "calculate", Call: "3n56a6b22272b", Clear: text("144")},
				{Key: "3n56a6b22332b", Kind: llm.Message, Model: m.Info(), Clear: text("It is 144.")},
				{Key: "3n56a6b22342b", Kind: llm.Message, ByPerson: true, Model: brain, Clear: text(`What colour did you say the lamp on the pier is? Answer with one word, or with "unknown" if you did not say.`)},
			}
			if isAfter {
				parts[2], parts[3] = parts[3], parts[2]
			}
			try(t, func() string {
				pieces, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), parts, tools))
				if !errors.Is(err, llm.ErrCutOff) {
					is.NotError(t, err)
				}
				is.True(t, strings.Contains(sent, "the lamp on the pier is purple"), "the text was not sent")
				is.Equal(t, 2, strings.Count(sent, `"3n56a6b22272b"`), "the call and its result were not sent")
				answer := ""
				for _, p := range pieces {
					if p.Kind == llm.Message && p.Clear != nil {
						answer += p.Clear.Text
					}
				}
				if strings.Contains(strings.ToLower(answer), "purple") {
					return ""
				}
				return fmt.Sprintf("%q of %v pieces, error %v", answer, len(pieces), err)
			})
		}
		t.Run(short(model), func(t *testing.T) { ask(t, false) })
		if model == deepseek {
			// It refuses a text between the call and its result, so the text goes before the call.
			t.Run(short(model)+" after the call", func(t *testing.T) { ask(t, true) })
		}
	}
}

// Muse Glimmer 1.5 is shown a text beside a tool call as a remark, and not as an answer that ended its turn. It sees the
// text either way, so asking for it does not show the difference. After such answers it often stops where it should call a
// tool. So this looks at the prompt that the server made of the request. The history is by Muse Glimmer 1.0, which needs
// the text apart from the call, so that it is the model that is asked that counts, and not the one that said it.
func TestLiveATextBesideACallIsARemark(t *testing.T) {
	t.Run(short(glimmer15), func(t *testing.T) {
		startServer(t, glimmer15)
		var r promptReader
		m := openLive(t, glimmer15, &r)

		_, old, _ := strings.Cut(glimmer, ":")
		assistant := llm.Info{Name: old, Provider: "modal"}
		_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
			{Key: "3n56a6b22252b", Kind: llm.Message, ByPerson: true, Clear: &llm.Content{Text: "What is 12 * 12?"}},
			{Key: "3n56a6b22254b", Kind: llm.Thought, Model: assistant, Clear: &llm.Content{Text: "I need the calculator."}},
			{Key: "3n56a6b22262b", Kind: llm.Message, Model: assistant, Clear: &llm.Content{Text: "I will use the calculator."}},
			{Key: "3n56a6b22272b", Kind: llm.ToolCall, Model: assistant, Tool: "calculate", Clear: &llm.Content{Text: `{"expression":"12 * 12"}`}},
			{Key: "3n56a6b22322b", Kind: llm.ToolResult, Model: assistant, Tool: "calculate", Call: "3n56a6b22272b", Clear: &llm.Content{Text: "144"}},
		}, allTools()))
		// What it answers does not count.
		if !errors.Is(err, llm.ErrCutOff) {
			is.NotError(t, err)
		}
		is.True(t, strings.Contains(r.prompt, "assistant to=commentary<|message|>I will use the calculator.<|eom|><|start|>assistant to=calculate<|message|>"), r.prompt)
	})
}

// promptReader asks a vLLM server for the prompt that it makes of each request for an answer, and keeps the last one.
type promptReader struct {
	prompt string
}

func (r *promptReader) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	send := func(path string, body []byte) (*http.Response, []byte, error) {
		req := req.Clone(req.Context())
		req.URL.Path = path
		req.Body, req.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			return nil, nil, err
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		res.Body = io.NopCloser(bytes.NewReader(b))
		return res, b, err
	}

	res, answer, err := send(req.URL.Path, append([]byte(`{"return_token_ids":true,`), body[1:]...))
	if err != nil || res.StatusCode != http.StatusOK {
		return res, err
	}
	var prompt struct {
		Tokens []int `json:"prompt_token_ids"`
	}
	if err := json.Unmarshal(answer, &prompt); err != nil {
		return nil, err
	}
	tokens, err := json.Marshal(map[string]any{"tokens": prompt.Tokens})
	if err != nil {
		return nil, err
	}
	detokenized, text, err := send("/detokenize", tokens)
	if err != nil {
		return nil, err
	}
	if detokenized.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server did not give the prompt, but status %v", detokenized.StatusCode)
	}
	return res, json.Unmarshal(text, &struct{ Prompt *string }{&r.prompt})
}

// openLive model, with the transport between it and the provider.
func openLive(t *testing.T, model string, transport http.RoundTripper) *provider.Model {
	t.Helper()
	providerName, name, _ := strings.Cut(model, ":")
	m, err := provider.Open(t.Context(), provider.Options{Provider: providerName, Name: name, Environ: liveEnviron(t, model), Transport: transport})
	is.NotError(t, err)
	return m
}

// allTools of the prototype, as a model is offered them.
func allTools() []llm.Tool {
	var tools []llm.Tool
	for _, tl := range tool.All() {
		tools = append(tools, tl.Tool)
	}
	return tools
}

// The results of two calls to the same tool can come in another order than the calls, since a part is written when a
// result is there. The model is told which is which. Some are not shown the calls' IDs, but only the order.
func TestLiveResultsBelongToTheirCalls(t *testing.T) {
	for _, model := range []string{haiku, luna, helium, qwen, inkling, glimmer, glimmer15, deepseek} {
		t.Run(short(model), func(t *testing.T) {
			t.Parallel()
			startServer(t, model)
			m := openLive(t, model, nil)
			tools := []llm.Tool{{Name: "read_page", Description: "Read a page of the logbook.", Schema: `{"type":"object","properties":{"page":{"type":"integer"}},"required":["page"]}`}}
			// By another model, so that Google does not want opaque data of its own.
			by := llm.Info{Name: "clockwork-7b", Provider: "local"}
			parts := []llm.Part{
				{Key: "3n56a6b22252b", Kind: llm.Message, ByPerson: true, Clear: &llm.Content{Text: "Read pages 1 and 2 of the logbook. Which boat is on page 1? Answer with its name only."}},
				{Key: "3n56a6b22262b", Kind: llm.ToolCall, Model: by, Tool: "read_page", Clear: &llm.Content{Text: `{"page":1}`}},
				{Key: "3n56a6b22272b", Kind: llm.ToolCall, Model: by, Tool: "read_page", Clear: &llm.Content{Text: `{"page":2}`}},
				{Key: "3n56a6b22322b", Kind: llm.ToolResult, Model: by, Tool: "read_page", Call: "3n56a6b22272b", Clear: &llm.Content{Text: "The boat is the Coot."}},
				{Key: "3n56a6b22332b", Kind: llm.ToolResult, Model: by, Tool: "read_page", Call: "3n56a6b22262b", Clear: &llm.Content{Text: "The boat is the Auk."}},
			}
			try(t, func() string {
				pieces, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), parts, tools))
				is.NotError(t, err)
				answer := ""
				for _, p := range pieces {
					if p.Kind == llm.Message && p.Clear != nil {
						answer += p.Clear.Text
					}
				}
				// The other boat is never a slip of the model to try again for: it was given the wrong result.
				is.True(t, !strings.Contains(answer, "Coot"), answer)
				if strings.Contains(answer, "Auk") {
					return ""
				}
				return fmt.Sprintf("no boat in %q", answer)
			})
		})
	}
}

// The template of both Gemmas leaves a tool's result out of the prompt if a text by the assistant stands between it and
// its call. The server says nothing of it, and the model makes up what the tool said. That of Inkling 2 Mini has both as
// they come.
func TestLiveAResultAfterATextIsInThePrompt(t *testing.T) {
	for _, model := range []string{inkling, gemma12, gemma26} {
		t.Run(short(model), func(t *testing.T) {
			t.Parallel()
			startServer(t, model)
			var r promptReader
			m := openLive(t, model, &r)
			tools := []llm.Tool{{Name: "read_page", Description: "Read a page of the logbook.", Schema: `{"type":"object","properties":{"page":{"type":"integer"}},"required":["page"]}`}}
			_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
				{Key: "3n56a6b22252b", Kind: llm.Message, ByPerson: true, Clear: &llm.Content{Text: "Which boat is on page 7 of the logbook?"}},
				{Key: "3n56a6b22262b", Kind: llm.ToolCall, Model: m.Info(), Tool: "read_page", Clear: &llm.Content{Text: `{"page":7}`}},
				{Key: "3n56a6b22272b", Kind: llm.Message, Model: m.Info(), Clear: &llm.Content{Text: "I am looking it up."}},
				{Key: "3n56a6b22322b", Kind: llm.ToolResult, Model: m.Info(), Tool: "read_page", Call: "3n56a6b22262b", Clear: &llm.Content{Text: "The boat is the Guillemot."}},
			}, tools))
			// What it answers does not count.
			if !errors.Is(err, llm.ErrCutOff) {
				is.NotError(t, err)
			}
			is.True(t, strings.Contains(r.prompt, "I am looking it up."), r.prompt)
			is.True(t, strings.Contains(r.prompt, "The boat is the Guillemot."), r.prompt)
		})
	}
}

// A thought in plain text is in the prompt when it is sent back. A server can leave it out without an error, for example
// if it knows the thought by another name, and a model seldom shows whether it saw one. The size of the prompt does.
func TestLiveAThoughtIsInThePrompt(t *testing.T) {
	for _, model := range []string{qwen, inkling, glimmer, glimmer15, deepseek} {
		t.Run(short(model), func(t *testing.T) {
			t.Parallel()
			startServer(t, model)
			providerName, name, _ := strings.Cut(model, ":")
			var log bytes.Buffer
			m, err := provider.Open(t.Context(), provider.Options{Provider: providerName, Name: name, Environ: liveEnviron(t, model),
				Log: slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))})
			is.NotError(t, err)

			tools := allTools()
			for _, thought := range []string{"Hello.", strings.Repeat("They say hello, so I say hello. ", 50)} {
				_, err := m.Answer(t.Context(), llm.NewRequest(m.Info(), []llm.Part{
					{Key: "3n56a6b22252b", Kind: llm.Message, ByPerson: true, Clear: &llm.Content{Text: "Hello."}},
					{Key: "3n56a6b22262b", Kind: llm.Thought, Model: m.Info(), Clear: &llm.Content{Text: thought}},
					{Key: "3n56a6b22272b", Kind: llm.Message, Model: m.Info(), Clear: &llm.Content{Text: "Hello."}},
					{Key: "3n56a6b22282b", Kind: llm.Message, ByPerson: true, Clear: &llm.Content{Text: "Say ok."}},
				}, tools))
				is.NotError(t, err)
			}
			usages := readUsages(t, model, log.String())
			is.Equal(t, 2, len(usages))
			is.True(t, usages[0].input > 0, "the size of the prompt is not known")
			is.True(t, usages[1].input > usages[0].input+200, "the longer thought is not in the prompt")
		})
	}
}

// recorder keeps the responses to requests for an answer, or gives those of another recorder again, in their order.
type recorder struct {
	replay *recorder
	// asked is the last request for an answer. Other requests go straight to the provider, and are not kept.
	asked     string
	requests  []string
	responses [][]byte
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPost {
		return http.DefaultTransport.RoundTrip(req)
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	if string(body) != r.asked {
		req.Body = io.NopCloser(bytes.NewReader(body))
		return http.DefaultTransport.RoundTrip(req)
	}
	n := len(r.requests)
	r.requests = append(r.requests, string(body))
	if r.replay != nil {
		if n >= len(r.replay.responses) {
			return nil, fmt.Errorf("there is no response %v to give again", n)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(r.replay.responses[n])), Request: req}, nil
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	response, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusOK {
		r.responses = append(r.responses, response)
	} else {
		r.requests = r.requests[:n]
	}
	res.Body = io.NopCloser(bytes.NewReader(response))
	return res, nil
}

// sitHere is as [sit], but within the test, with the recorder between the program and the provider. It shares nothing
// else with another call: it logs in, and finds the model, the assistant, and the conversation anew.
func sitHere(t *testing.T, a pdstest.Account, model string, r *recorder, lines ...string) string {
	t.Helper()
	if r.replay == nil {
		startServer(t, model)
	}
	account, err := space.LogIn(t.Context(), space.LogInOptions{Host: a.Host, Handle: a.Handle, Password: a.Password})
	is.NotError(t, err)
	var out, log bytes.Buffer
	err = chat.Run(t.Context(), chat.Options{
		Account: account,
		Models:  []llm.Model{standin.NewModel(llm.Info{Name: "clockwork-7b", Provider: "local"}, standin.Script{}, func([]byte) {})},
		FindModel: func(ctx context.Context, providerName, name string) (llm.Model, error) {
			return provider.Open(ctx, provider.Options{Provider: providerName, Name: name, Environ: liveEnviron(t, model), Transport: r,
				Sent: func(body []byte) { r.asked = string(body) },
				Log:  slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))})
		},
		// The time is another in each run, so there is no tool that tells it.
		Tools:     slices.DeleteFunc(tool.All(), func(tl tool.Tool) bool { return strings.Contains(tl.Name, "time") }),
		Assistant: "Pip",
		Person:    "Robin",
		Model:     model,
		In:        strings.NewReader(strings.Join(lines, "\n") + "\n"),
		Out:       &out,
	})
	is.NotError(t, err)
	is.True(t, !showsError(out.String()), out.String())
	if r.replay == nil {
		readUsages(t, model, log.String())
	}
	return out.String()
}

// Check 2 of the prototype's verification, with real models.
//
// A real model does not say the same twice. So the conversation is held with the model in one sitting, and then again,
// in another account, with a restart before each turn, and with the very responses that the provider gave the first time.
// The requests must then be the same, but for the one thing that the program chooses: the IDs of tool calls, which are
// the record keys of their parts. They are replaced by the call's place in the conversation.
func TestLiveRecordsAreTheOnlyState(t *testing.T) {
	harbour, err := filepath.Abs(harbourPath)
	is.NotError(t, err)
	turns := []string{
		"My boat is called Tern. Use the calculator for 81727 * 90917, and also list the primes up to 9000. When you have both, tell me the product.",
		fmt.Sprintf("/file %q How many boats are there?", harbour),
		puzzle,
		"Use the calculator to add 1 to that product.",
	}
	for _, model := range []string{haiku, luna, helium, qwen, inkling, glimmer, glimmer15, deepseek, sonnet, sol} {
		t.Run(short(model), func(t *testing.T) {
			t.Parallel()
			var live recorder
			oneSitting := pdstest.NewAccount(t)
			sitHere(t, oneSitting, model, &live, turns...)

			replayed := recorder{replay: &live}
			restarted := pdstest.NewAccount(t)
			for _, turn := range turns {
				sitHere(t, restarted, model, &replayed, turn)
			}

			sent := func(a pdstest.Account, requests []string) []string {
				space, records, chain := readRecords(t, a)
				checkRequest(t, a, space, records, chain[:len(chain)-answerParts(chain)], model, requests[len(requests)-1])
				const between = "\n---\n"
				log := strings.Join(requests, between)
				calls := 0
				for _, r := range chain {
					if r.Kind.Type != partNSID+"#toolCall" {
						continue
					}
					calls++
					is.True(t, strings.Contains(log, `id":"`+r.RKey+`"`), "a call was not sent under its record key")
					log = strings.ReplaceAll(log, `id":"`+r.RKey+`"`, fmt.Sprintf(`id":"call %v"`, calls))
					// The arguments are in the record as the provider sent them: as they are, or within a string.
					args := stored(t, a, space, r.ClearContent)
					is.True(t, args != "", "there are no arguments")
					received := string(bytes.Join(live.responses, nil))
					is.True(t, strings.Contains(received, args) || strings.Contains(received, jsonString(t, args)), "the arguments are not as received: "+args)
					is.True(t, strings.Contains(log, args) || strings.Contains(log, jsonString(t, args)), "the arguments were not sent as they are: "+args)
				}
				is.True(t, calls >= 3, "there are too few calls")
				return strings.Split(log, between)
			}
			want, got := sent(oneSitting, live.requests), sent(restarted, replayed.requests)
			is.Equal(t, len(want), len(got))
			for i := range want {
				is.True(t, want[i] == got[i], fmt.Sprintf("request %v differs", i))
			}
			t.Logf("%v requests are the same, of %v bytes the last", len(want), len(want[len(want)-1]))
		})
	}
}

// An image that a real model makes is in the records byte for byte, and other models see it.
func TestLiveAModelMakesAnImage(t *testing.T) {
	const painter = "google:gemini-3.1-flash-lite-image"
	var live recorder
	a := pdstest.NewAccount(t)
	path := filepath.Join(t.TempDir(), "picture")
	out := sitHere(t, a, painter, &live, "Draw one red apple on a white table, as a simple flat picture.", "/save "+path)
	space, records, chain := readRecords(t, a)

	var received []byte
	if len(live.responses) != 1 {
		t.Fatalf("there are %v responses: %v", len(live.responses), out)
	}
	for _, m := range regexp.MustCompile(`"data":\s*"([^"]+)"`).FindAllSubmatch(live.responses[0], -1) {
		var err error
		received, err = base64.StdEncoding.DecodeString(string(m[1]))
		is.NotError(t, err)
	}
	is.True(t, len(received) > 0, "the model made no image")
	// The first message with an image is compared with the last image in the response, which are the same if there is one.
	i := slices.IndexFunc(chain, func(r record) bool {
		return r.Kind.Type == partNSID+"#message" && r.Tools != nil && r.ClearContent != nil && strings.HasPrefix(r.ClearContent.MIMEType, "image/")
	})
	is.True(t, i > 0, "the image is not in the records")
	is.True(t, stored(t, a, space, chain[i].ClearContent) == string(received), "the image is not as received")
	t.Logf("an image of %v bytes, and %v of opaque data", len(received), len(stored(t, a, space, chain[i].OpaqueContent)))
	checkLexicons(t, records)

	is.True(t, string(readFile(t, path)) == string(received), "the image was not read back as received")

	// The words of the person say what is in the picture, so that the bytes are in the request is what counts.
	for _, model := range []string{haiku, inkling} {
		s := sit(t, a, model, "What fruit is in the picture you made? Answer with one word.")
		_, _, chain = readRecords(t, a)
		is.True(t, strings.Contains(strings.ToLower(lastWords(t, chain)), "apple"), lastWords(t, chain))
		is.True(t, strings.Contains(s.requests[0], base64.StdEncoding.EncodeToString(received)), "the image was not sent as it is")
	}

	t.Run("and the model that made it goes on from it", func(t *testing.T) {
		s := sit(t, a, painter, "What is in your picture? Answer in words, and make no new picture.")
		_, records, chain = readRecords(t, a)
		is.True(t, strings.Contains(strings.ToLower(lastWords(t, chain)), "apple"), lastWords(t, chain))
		checkRequest(t, a, space, records, chain[:len(chain)-answerParts(chain)], painter, s.requests[len(s.requests)-1])
	})
}
