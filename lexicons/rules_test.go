package lexicons_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"maragu.dev/is"

	"maragu.dev/samsin/lexicons"
)

func TestCheckRules(t *testing.T) {
	v := newValidator(t)

	t.Run("accepts every example record", func(t *testing.T) {
		paths, err := filepath.Glob(filepath.Join(examplesDir, "*", "*.json"))
		is.NotError(t, err)
		is.True(t, len(paths) > 0, "no example records found")
		for _, path := range paths {
			b := readFile(t, path)
			is.NotError(t, lexicons.CheckRules(filepath.Base(filepath.Dir(path)), b), path)
		}
	})

	for _, c := range ruleCases(t) {
		t.Run(c.name, func(t *testing.T) {
			b, err := json.Marshal(c.record)
			is.NotError(t, err)

			nsid := c.record["$type"].(string)

			// The schema accepts every case, so that a rejected one is rejected by the rule alone.
			is.NotError(t, v.Validate(nsid, b), "the schema rejects this case")

			err = lexicons.CheckRules(nsid, b)
			if c.valid {
				is.NotError(t, err)
			} else {
				is.True(t, err != nil, "record was accepted")
			}
		})
	}

	t.Run("checks nothing for a record type without rules", func(t *testing.T) {
		is.NotError(t, lexicons.CheckRules(assistantNSID, []byte(`{"$type": "org.samsin.alpha.assistant"}`)))
	})

	t.Run("errors on a part or a tool set that is not JSON", func(t *testing.T) {
		is.True(t, lexicons.CheckRules(partNSID, []byte(`not json`)) != nil)
		is.True(t, lexicons.CheckRules(toolsNSID, []byte(`not json`)) != nil)
	})

	// The field in another case comes last, so that a decoder that matched names in any case would take it.
	t.Run("reads only the fields as named, not in another case", func(t *testing.T) {
		record := with(readExample(t, partNSID, "01-message.json"), "by", spaceAddress(modelNSID, "3n56a46uu422b"))
		b, err := json.Marshal(record)
		is.NotError(t, err)
		b = append(b[:len(b)-1], fmt.Sprintf(`, "By": %q}`, spaceAddress(personaNSID, "self"))...)
		is.True(t, lexicons.CheckRules(partNSID, b) != nil, "by in another case was read")
	})
}

// ruleCase is a part or a tool set that the schema accepts, and that must be accepted or rejected by samsin's rules. A rejected one
// breaks exactly one rule.
type ruleCase struct {
	name   string
	record map[string]any
	valid  bool
}

func ruleCases(t *testing.T) []ruleCase {
	t.Helper()

	message := readExample(t, partNSID, "01-message.json")
	thought := readExample(t, partNSID, "03-thought.json")
	answer := readExample(t, partNSID, "08-message.json")
	call := readExample(t, partNSID, "04-tool-call.json")
	result := readExample(t, partNSID, "07-tool-result.json")

	var cases []ruleCase
	accept := func(name string, record map[string]any) {
		cases = append(cases, ruleCase{name: "accepts " + name, record: record, valid: true})
	}
	reject := func(name string, record map[string]any) {
		cases = append(cases, ruleCase{name: "rejects " + name, record: record, valid: false})
	}

	// A part has clear content, opaque content, or both.
	accept("a part with clear content only", message)
	accept("a part with opaque content only", thought)
	accept("a part with clear and opaque content", answer)
	reject("a part with neither clear nor opaque content", without(answer, "clearContent", "opaqueContent"))
	accept("a part with content of a form the schema does not know", with(message, "clearContent", map[string]any{"$type": defsNSID + "#video"}))

	// The schema sees to it that there is a type beside a blob, and no rule says which.
	accept("a blob with another MIME type beside it", with(message, "clearContent", with(blobForm("image/bmp"), "mimeType", "text/plain")))

	// The name beside a blob is the bare name of a file, without a path, by the separators of any platform. "." and ".."
	// name folders.
	toolSet := readExample(t, toolsNSID, "allotment.json")
	tool := toolSet["tools"].([]any)[0].(map[string]any)
	for _, place := range []struct {
		name string
		in   func(form map[string]any) map[string]any
	}{
		{"the clear content", func(form map[string]any) map[string]any { return with(answer, "clearContent", form) }},
		{"the opaque content", func(form map[string]any) map[string]any { return with(answer, "opaqueContent", form) }},
		{"the schema of the last tool", func(form map[string]any) map[string]any {
			return with(toolSet, "tools", []any{tool, with(tool, "schema", form)})
		}},
	} {
		for _, name := range []string{"harbour.png", "My harbour (2).png", "harbour", ".harbour", "a:b", "~", "...", "..harbour", "harbour..", "\u2215"} {
			accept(fmt.Sprintf("a blob named %q in %v", name, place.name), place.in(with(blobForm("image/png"), "name", name)))
		}
		for _, name := range []string{"photos/harbour.png", "/harbour.png", "harbour.png/", "../harbour.png", "/", `photos\harbour.png`, `C:\harbour.png`, `\`, ".", ".."} {
			reject(fmt.Sprintf("a blob named %q in %v", name, place.name), place.in(with(blobForm("image/png"), "name", name)))
		}
		for _, name := range []any{"photos/harbour.png", 42} {
			accept(fmt.Sprintf("a name of %#v in a form the schema does not know in %v", name, place.name), place.in(map[string]any{"$type": defsNSID + "#video", "name": name}))
		}
	}
	accept("a tool named with a slash, since that is no file", with(toolSet, "tools", []any{with(tool, "name", "shed/lamp")}))
	accept("a tool set without tools in it", with(toolSet, "tools", []any{}))

	// by is the address of an assistant or a persona.
	for _, a := range []struct{ kind, address string }{
		{"Space", spaceAddress(assistantNSID, "self")},
		{"repository", repoAddress(assistantNSID, "self")},
	} {
		accept("by as the "+a.kind+" address of an assistant", with(message, "by", a.address))
	}
	for _, a := range []struct{ kind, address string }{
		{"Space", spaceAddress(personaNSID, "self")},
		{"repository", repoAddress(personaNSID, "self")},
	} {
		accept("by as the "+a.kind+" address of a persona", with(message, "by", a.address))
	}
	for _, a := range []struct{ name, address string }{
		{"a model", spaceAddress(modelNSID, "3n56a46uu422b")},
		{"a tool set", spaceAddress(toolsNSID, "3n56a4dngw22b")},
		{"a conversation", repoAddress(conversationMetaNSID, "3n56a5tdd222b")},
		{"a part", spaceAddress(partNSID, "3n56a64uio22b")},
		{"a record of another app", repoAddress("app.bsky.actor.profile", "self")},
		{"the collection of assistants, not a record in it", strings.TrimSuffix(spaceAddress(assistantNSID, "self"), "/self")},
		{"the collection of personas, not a record in it", strings.TrimSuffix(repoAddress(personaNSID, "self"), "/self")},
		{"an account", "at://did:plc:k3m7q2xw5vjd4nrf6tyhb2lc"},
		{"a Space", "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b"},
	} {
		reject("by as the address of "+a.name, with(message, "by", a.address))
	}

	// The links name records of the right type.
	for _, l := range []struct {
		field, nsid string
		strong      bool
	}{
		{"conversation", conversationMetaNSID, false},
		{"model", modelNSID, true},
		{"tools", toolsNSID, true},
		{"parent", partNSID, true},
	} {
		link := func(address string) any {
			if l.strong {
				return strongRef(address)
			}
			return address
		}
		accept(l.field+" as the Space address of "+l.nsid, with(answer, l.field, link(spaceAddress(l.nsid, "3n56a6fh5q22b"))))
		accept(l.field+" as the repository address of "+l.nsid, with(answer, l.field, link(repoAddress(l.nsid, "3n56a6fh5q22b"))))
		for _, other := range []string{conversationMetaNSID, modelNSID, toolsNSID, partNSID, assistantNSID, personaNSID} {
			if other == l.nsid {
				continue
			}
			reject(l.field+" as the address of "+other, with(answer, l.field, link(spaceAddress(other, "3n56a6fh5q22b"))))
		}
		reject(l.field+" as the address of the collection, not a record in it", with(answer, l.field, link(strings.TrimSuffix(spaceAddress(l.nsid, "x"), "/x"))))
		reject(l.field+" as the address of an account", with(answer, l.field, link("at://did:plc:k3m7q2xw5vjd4nrf6tyhb2lc")))
	}

	// A part by a person names no tool set.
	for _, a := range []struct{ kind, address string }{
		{"Space", spaceAddress(personaNSID, "self")},
		{"repository", repoAddress(personaNSID, "self")},
	} {
		reject("a part by the "+a.kind+" address of a persona with tools", with(with(message, "by", a.address), "tools", answer["tools"]))
	}

	// A tool call and a tool result name a tool set. Any other part by an assistant without one was produced with no tools
	// on offer.
	accept("a tool call with tools", call)
	accept("a tool result with tools", result)
	reject("a tool call without tools", without(call, "tools"))
	reject("a tool result without tools", without(result, "tools"))
	accept("a message by an assistant without tools", without(answer, "tools"))
	accept("a thought without tools", without(thought, "tools"))
	accept("a part of a kind the schema does not know without tools", with(without(answer, "tools"), "kind", map[string]any{"$type": partNSID + "#summary"}))

	kind := result["kind"].(map[string]any)
	withCall := func(address string) map[string]any {
		k := with(kind, "call", strongRef(address))
		return with(result, "kind", k)
	}
	accept("a tool result's call as the Space address of a part", withCall(spaceAddress(partNSID, "3n56a6dk4m22b")))
	accept("a tool result's call as the repository address of a part", withCall(repoAddress(partNSID, "3n56a6dk4m22b")))
	for _, other := range []string{conversationMetaNSID, modelNSID, toolsNSID, assistantNSID, personaNSID} {
		reject("a tool result's call as the address of "+other, withCall(spaceAddress(other, "3n56a6dk4m22b")))
	}
	reject("a tool result's call as the address of an account", withCall("at://did:plc:k3m7q2xw5vjd4nrf6tyhb2lc"))
	reject("a tool result's call as the address of the collection, not a record in it", withCall(strings.TrimSuffix(spaceAddress(partNSID, "x"), "/x")))

	// Only a tool result has a call to check. A kind the schema does not know is not checked, whatever it holds.
	accept("a call in a kind the schema does not know, whatever it names", with(result, "kind", map[string]any{
		"$type": partNSID + "#summary",
		"call":  strongRef(spaceAddress(modelNSID, "3n56a46uu422b")),
	}))
	for _, call := range []any{"local-id", 42, map[string]any{"uri": 42}, []any{"a", "b"}} {
		accept(fmt.Sprintf("a call of %#v in a kind the schema does not know", call), with(result, "kind", map[string]any{"$type": "com.example.kind", "call": call}))
		accept(fmt.Sprintf("a call of %#v in a message, which has no such field", call), with(message, "kind", map[string]any{"$type": partNSID + "#message", "call": call}))
	}

	return cases
}

// spaceAddress of a record in the example assistant Space, in the example person's repository.
func spaceAddress(nsid, rkey string) string {
	return "at:space/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/org.samsin.alpha.space.assistant/3n56a2av7k22b/did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/" + nsid + "/" + rkey
}

// repoAddress of a record in the example person's public repository.
func repoAddress(nsid, rkey string) string {
	return "at://did:plc:k3m7q2xw5vjd4nrf6tyhb2lc/" + nsid + "/" + rkey
}

// strongRef to the address, with a made-up content hash.
func strongRef(address string) map[string]any {
	return map[string]any{"uri": address, "cid": "bafyreie6ki3jj7kljuemt3weq367dhwdkcoiu3jmgplnvsiqamgeagiymq"}
}
