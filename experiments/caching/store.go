package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The kinds of piece, as in org.samsin.alpha.conversation.part.
const (
	kindMessage    = "message"
	kindThought    = "thought"
	kindToolCall   = "toolCall"
	kindToolResult = "toolResult"
)

const (
	byPerson    = "person"
	byAssistant = "assistant"
)

// piece is what the experiments store for one part of a conversation. It has the content of an
// org.samsin.alpha.conversation.part record, without the addresses.
type piece struct {
	Key      string `json:"key"`
	By       string `json:"by"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	Kind     string `json:"kind"`
	Name     string `json:"name,omitempty"`
	Call     string `json:"call,omitempty"`
	Clear    string `json:"clear,omitempty"`
	Opaque   string `json:"opaque,omitempty"`
	// Blob is the content of a message that is an image or a sound instead of text, and MIME its type.
	Blob []byte `json:"blob,omitempty"`
	MIME string `json:"mime,omitempty"`

	// The fields below have no place in a part today. They are kept so that a replay can be compared
	// with one that has them.

	// Phase is OpenAI's marker on a message: "commentary" or "final_answer".
	Phase string `json:"phase,omitempty"`
	// ProviderID is the provider's own ID for a tool call, which its result names.
	ProviderID string `json:"providerID,omitempty"`
	// ItemID is OpenAI's ID for the item itself, next to the call ID.
	ItemID string `json:"itemID,omitempty"`
	// Original is the piece exactly as the provider sent it. Hetzner and Modal send all pieces of an answer in one message,
	// which is on the first of them.
	Original json.RawMessage `json:"original,omitempty"`
}

// conversation is everything a request is rebuilt from.
type conversation struct {
	System          string  `json:"system"`
	ToolDescription string  `json:"toolDescription"`
	Pieces          []piece `json:"pieces"`
	keys            int
}

func (c *conversation) add(p piece) piece {
	c.keys++
	p.Key = tid(c.keys)
	c.Pieces = append(c.Pieces, p)
	return p
}

// clone is a copy that can be changed without changing c.
func (c *conversation) clone() *conversation {
	copied := *c
	copied.Pieces = append([]piece(nil), c.Pieces...)
	return &copied
}

// tid is the n-th record key of a conversation, in the form of an atproto TID. It is the same in every run.
func tid(n int) string {
	const alphabet = "234567abcdefghijklmnopqrstuvwxyz"
	var tail strings.Builder
	for i := 3; i >= 0; i-- {
		tail.WriteByte(alphabet[n>>(5*i)&31])
	}
	return "3n56a6b" + tail.String() + "2b"
}

func (c *conversation) byKey(key string) piece {
	for _, p := range c.Pieces {
		if p.Key == key {
			return p
		}
	}
	panic(fmt.Sprintf("no piece with key %q", key))
}

// groups splits the pieces into the messages a provider wants: a run of pieces by the assistant that are not
// results, a run of results, or a run of messages by the person.
func (c *conversation) groups() [][]piece {
	side := func(p piece) string {
		if p.Kind == kindToolResult {
			return kindToolResult
		}
		return p.By
	}
	var groups [][]piece
	for i, p := range c.Pieces {
		if i == 0 || side(p) != side(c.Pieces[i-1]) {
			groups = append(groups, nil)
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], p)
	}
	return groups
}
