package provider

import (
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"maragu.dev/samsin/llm"
)

// raw is a piece of JSON text that goes into a request byte for byte.
type raw string

// str is s as a JSON string. Only what JSON requires is escaped, so that a program in another language can match it.
// It panics if s is not UTF-8, which [checkText] finds first.
func str(s string) raw {
	quoted, err := jsontext.AppendQuote(nil, s)
	if err != nil {
		panic(fmt.Sprintf("error quoting a string: %v", err))
	}
	return raw(quoted)
}

// checkText of the request. JSON can hold only UTF-8, and anything else would have to be changed to be sent.
func checkText(req llm.Request) error {
	for _, m := range req.Messages {
		for _, p := range m.Parts {
			if p.Clear != nil && (!utf8.ValidString(p.Clear.Text) || !utf8.ValidString(p.Clear.Name)) || !utf8.ValidString(p.Opaque) {
				return fmt.Errorf("the part %v holds text that is not UTF-8, which I cannot send as it is", p.Key)
			}
		}
	}
	return nil
}

// isObject reports whether the text is one JSON object, and nothing else.
func isObject(s string) bool {
	v := jsontext.Value(s)
	return v.IsValid(jsontext.AllowDuplicateNames(true)) && v.Kind() == '{'
}

// checkMembers of an object in an answer. It fails if one that is not known has something in it, since that would be lost.
func checkMembers(object json.RawMessage, known ...string) error {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(object, &members); err != nil {
		return fmt.Errorf("error reading the answer: %w", err)
	}
	for _, name := range slices.Sorted(maps.Keys(members)) {
		isEmpty := slices.Contains([]string{"null", "[]", `""`, "false"}, string(members[name]))
		if !isEmpty && !slices.Contains(known, name) {
			return errUnknownContent(name)
		}
	}
	return nil
}

func errUnknownContent(kind string) error {
	return fmt.Errorf("the answer has content of a kind I do not know, %q, so I cannot store it", kind)
}

// num is n as a JSON number.
func num(n int) raw {
	return raw(fmt.Sprint(n))
}

// member of a JSON object.
type member struct {
	name  string
	value raw
}

// obj is a JSON object with its members in the order given. A member with an empty value is left out.
func obj(members ...member) raw {
	var b strings.Builder
	b.WriteByte('{')
	for _, m := range members {
		if m.value == "" {
			continue
		}
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		b.WriteString(string(str(m.name)))
		b.WriteByte(':')
		b.WriteString(string(m.value))
	}
	b.WriteByte('}')
	return raw(b.String())
}

// arr is a JSON array.
func arr(items ...raw) raw {
	var b strings.Builder
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(string(item))
	}
	b.WriteByte(']')
	return raw(b.String())
}

// argsObject is the arguments of a tool call as a JSON object, byte for byte as they are stored. Models sometimes write
// arguments that are no JSON object. Those go as the text of the member "invalid" in one, and empty ones as an empty one.
func argsObject(args string) raw {
	if args == "" {
		return "{}"
	}
	if isObject(args) {
		return raw(args)
	}
	return obj(member{"invalid", str(args)})
}
