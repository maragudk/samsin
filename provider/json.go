package provider

import (
	"encoding/json/jsontext"
	"fmt"
	"strings"
	"unicode/utf8"
)

// raw is a piece of JSON text that goes into a request byte for byte.
type raw string

// str is s as a JSON string. Only what JSON requires is escaped, so that a program in another language can match it.
func str(s string) raw {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, string(utf8.RuneError))
	}
	quoted, err := jsontext.AppendQuote(nil, s)
	if err != nil {
		panic(fmt.Sprintf("error quoting valid UTF-8: %v", err))
	}
	return raw(quoted)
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
	if strings.TrimSpace(args) == "" {
		return "{}"
	}
	v := jsontext.Value(args)
	if v.IsValid(jsontext.AllowDuplicateNames(true)) && v.Kind() == '{' {
		return raw(args)
	}
	return obj(member{"invalid", str(args)})
}
