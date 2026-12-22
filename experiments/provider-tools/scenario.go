package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

// Everything in this file is made up, apart from the lighthouse.

// scenario is a short conversation that uses one of a provider's own tools, and then a function tool.
type scenario struct {
	tool string
	// nonce is in the system prompt, so that the conversation shares no cache with any other, and in what the tool is
	// asked for, so that no model can know the answer without the tool.
	nonce  string
	think  bool
	system string
	// turns are what the person says. The first needs the provider's tool. The second needs the function tool, and
	// something from the first turn. For code that is something only the first tool's output holds. For search and for
	// the shell it is something the model's first answer holds too, so a right answer there does not show that the
	// model was given the output. The third needs nothing.
	turns []string
}

var readPage = function{
	Name:        "read_page",
	Description: "Reads one page of one book in the harbour library, and returns its text.",
	Schema:      `{"type":"object","properties":{"book":{"type":"string"},"page":{"type":"integer"}},"required":["book","page"],"additionalProperties":false}`,
}

// newScenario for one of the tools. With think, the first turn also holds a sum to work out without tools, before or
// after the tool is used, so that models that think only when they have to leave a thought beside the tool's call.
func newScenario(tool, nonce string, systemLines int, think bool) scenario {
	s := scenario{tool: tool, nonce: nonce, think: think, system: "Edition " + nonce + " of the harbour master's rules.\n" +
		"You help the harbour master of a made-up harbour. The library's books can only be read with the read_page tool. Never guess what a page says." +
		lines("House rule", systemLines)}
	second := `Now read page 11 of the book "lamps" with the read_page tool, and tell me how many lamps the north quay has. `
	// 7 to the power of 23 ends in 3.
	sum := `First work out, without any tool and checking step by step, the remainder when 7 to the power of 23 is divided by 10. `
	switch tool {
	case toolSearch:
		first := `Search the web once for the year in which Smeaton's lighthouse on the Eddystone rocks was first lit. Answer in one short sentence, and name one web address where you found it.`
		if think {
			first = `Search the web once for the year in which Smeaton's lighthouse on the Eddystone rocks was first lit. Then work out, without any tool and checking step by step, the remainder when that year is divided by 7. Answer in one short sentence with the year and the remainder, and name one web address where you found the year.`
		}
		s.turns = []string{first, second + `Then repeat the year and the web address from before, without searching again. Answer in two short sentences.`}
	case toolCode:
		first := fmt.Sprintf(`Run code once that prints the whole SHA-256 digest, in hexadecimal, of the text "%s". Then tell me only characters 9 to 16 of the digest, in one short sentence.`, s.digested())
		if think {
			first = sum + fmt.Sprintf(`Then run code once that prints the whole SHA-256 digest, in hexadecimal, of the text "samsin harbour %s" followed by a space and that remainder. Then tell me only characters 9 to 16 of the digest, in one short sentence.`, nonce)
		}
		s.turns = []string{first, second + `Then tell me the first four characters of the digest that the code printed, without running code again. If you can no longer see what the code printed, say the word "unseen" instead. Answer in two short sentences.`}
	case toolShell:
		first := `Run the command pwd once in the shell, and tell me the directory in one short sentence.`
		if think {
			first = sum + `Then run the command pwd once in the shell, and tell me the directory and the remainder in one short sentence.`
		}
		s.turns = []string{first, second + `Then repeat the directory from before, without running a command again. Answer in two short sentences.`}
	}
	s.turns = append(s.turns, "Thank you. Answer with the single word done.")
	return s
}

// digested is the text whose digest the code scenario asks for.
func (s scenario) digested() string {
	if s.think {
		return "samsin harbour " + s.nonce + " 3"
	}
	return "samsin harbour " + s.nonce
}

// digest is what the code of the code scenario prints.
func (s scenario) digest() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s.digested())))
}

// directory is what the shell of the shell scenario says. No command of a model is ever run.
func (s scenario) directory() string {
	return "/srv/harbour/quay-" + strings.ToLower(s.nonce[:6])
}

// check says whether the answer to a turn holds what it should. It is "" where nothing can be checked.
func (s scenario) check(turn int, answer string) string {
	has := func(want string) string {
		if strings.Contains(strings.ToLower(answer), strings.ToLower(want)) {
			return "ok"
		}
		return "wrong"
	}
	switch {
	case turn == 2:
		return has("done")
	case turn == 1 && !strings.Contains(answer, "14"):
		return "wrong"
	case s.tool == toolSearch:
		// Smeaton's tower was first lit in 1759.
		return has("1759")
	case s.tool == toolCode && turn == 0:
		return has(s.digest()[8:16])
	case s.tool == toolCode && strings.Contains(strings.ToLower(answer), "unseen"):
		return "unseen"
	case s.tool == toolCode:
		return has(s.digest()[:4])
	case s.tool == toolShell:
		return has(s.directory())
	}
	return ""
}

// run is the app's side of a call: the page for the function tool, and a canned output for a provider's tool that the
// app runs. The form of the output is the one the provider's tool wants.
func (s scenario) run(provider string, it item) string {
	switch {
	case it.Name == readPage.Name:
		var args struct {
			Book string
			Page int
		}
		if err := json.Unmarshal([]byte(it.Clear), &args); err != nil {
			return "Error: " + err.Error()
		}
		if strings.ToLower(args.Book) == "lamps" && args.Page == 11 {
			return "The north quay has 14 lamps. Each burns 3 pints of oil a night."
		}
		return "The page is blank."
	case provider == openai:
		return string(arr(obj("stdout", str(s.directory()+"\n"), "stderr", str(""), "outcome", obj("type", str("exit"), "exit_code", num(0)))))
	default:
		return s.directory() + "\n"
	}
}

// lines are made-up filler, the same for the same arguments. A line is about 30 tokens.
func lines(title string, n int) string {
	words := strings.Fields("heron barrel tar lantern gull anchor plank kettle mussel sail oar net brass rope tide fog bell crate salt pier")
	var b strings.Builder
	for i := range n {
		word := func(step int) string { return words[(i*step+len(title)+step)%len(words)] }
		fmt.Fprintf(&b, "\n%s, line %d: the %s was put beside the %s, and nobody has moved the %s or the %s since.", title, i+1, word(3), word(7), word(11), word(13))
	}
	return b.String()
}

// app is the settings of the app for a model and one of its provider's own tools: how the tool is declared, and what
// else a request needs for it.
func app(model, tool string, sc scenario) (settings, error) {
	s := settings{Model: model, MaxOutput: 4000, System: sc.system}
	switch providerOf(model) + "/" + tool {
	case openai + "/" + toolSearch:
		s.BuiltIn = []raw{`{"type":"web_search","search_context_size":"low"}`}
		s.Include = []string{"web_search_call.action.sources"}
	case openai + "/" + toolCode:
		s.BuiltIn = []raw{`{"type":"code_interpreter","container":{"type":"auto"}}`}
		s.Include = []string{"code_interpreter_call.outputs"}
	case openai + "/" + toolShell:
		s.BuiltIn = []raw{`{"type":"shell","environment":{"type":"local"}}`}
	case anthropic + "/" + toolSearch:
		s.BuiltIn = []raw{`{"type":"web_search_20260318","name":"web_search","max_uses":2}`}
		s.MaxOutput = 6000
	case anthropic + "/" + toolCode:
		s.BuiltIn = []raw{`{"type":"code_execution_20260521","name":"code_execution"}`}
	case anthropic + "/" + toolShell:
		s.BuiltIn = []raw{`{"type":"bash_20250124","name":"bash"}`}
	case google + "/" + toolSearch:
		s.BuiltIn = []raw{`{"googleSearch":{}}`}
		s.ToolConfig = `{"includeServerSideToolInvocations":true}`
	case google + "/" + toolCode:
		s.BuiltIn = []raw{`{"codeExecution":{}}`}
		s.ToolConfig = `{"includeServerSideToolInvocations":true}`
	case hetzner + "/" + toolSearch, hetzner + "/" + toolCode:
		// It has no tools of its own.
	default:
		return s, fmt.Errorf("%s has no %s tool to try", providerOf(model), tool)
	}
	return s, nil
}
