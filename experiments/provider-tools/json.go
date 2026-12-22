package main

import (
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"strings"
)

// raw is a piece of JSON text that goes into a request byte for byte.
type raw string

// str is s as a JSON string. Only what JSON requires is escaped.
func str(s string) raw {
	quoted, err := jsontext.AppendQuote(nil, s)
	if err != nil {
		panic(err)
	}
	return raw(quoted)
}

// num is n as a JSON number.
func num(n int) raw {
	return raw(fmt.Sprint(n))
}

// obj is a JSON object with its members in the order given, as alternating names (string) and values (raw).
// A member with an empty value is left out.
func obj(members ...any) raw {
	var b strings.Builder
	b.WriteByte('{')
	for i := 0; i < len(members); i += 2 {
		value := members[i+1].(raw)
		if value == "" {
			continue
		}
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		b.WriteString(string(str(members[i].(string))))
		b.WriteByte(':')
		b.WriteString(string(value))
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

// member is one member of a JSON object, with its value as the text it was written in.
type member struct {
	name  string
	value raw
}

// members are the members of the JSON object in text, in their order. Text that is no object has none.
func members(text string) []member {
	dec := jsontext.NewDecoder(strings.NewReader(text))
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != '{' {
		return nil
	}
	var out []member
	for dec.PeekKind() == '"' {
		token, err := dec.ReadToken()
		if err != nil {
			return nil
		}
		// The name is taken before the next read, which makes the token unusable.
		name := token.String()
		value, err := dec.ReadValue()
		if err != nil {
			return nil
		}
		out = append(out, member{name: name, value: raw(value.Clone())})
	}
	return out
}

// valueOf is the value of a member of the JSON object in text, or "" if it has none of that name.
func valueOf(text, name string) raw {
	for _, m := range members(text) {
		if m.name == name {
			return m.value
		}
	}
	return ""
}

// stringOf is the string that a member of the JSON object in text holds, or "".
func stringOf(text, name string) string {
	var s string
	_ = json.Unmarshal([]byte(valueOf(text, name)), &s)
	return s
}

// with is the JSON object in text with one member set to a value, in its old place, or at the end if it is new. An
// empty value takes the member out. The other members keep their text.
func with(text, name string, value raw) raw {
	var pairs []any
	found := false
	for _, m := range members(text) {
		if m.name == name {
			found = true
			pairs = append(pairs, name, value)
			continue
		}
		pairs = append(pairs, m.name, m.value)
	}
	if !found {
		pairs = append(pairs, name, value)
	}
	return obj(pairs...)
}

// isObject is whether text is a JSON object.
func isObject(text string) bool {
	return jsontext.Value(text).IsValid() && strings.HasPrefix(strings.TrimSpace(text), "{")
}

func unmarshal(text string, v any) error {
	return json.Unmarshal([]byte(text), v)
}
