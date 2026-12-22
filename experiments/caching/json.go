package main

import (
	"encoding/json/jsontext"
	"fmt"
	"strings"
)

// raw is a piece of JSON text that goes into a request byte for byte.
type raw string

// str is s as a JSON string. Only what JSON requires is escaped, so that a builder in another language can match it.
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
