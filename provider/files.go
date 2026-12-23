package provider

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"slices"

	"maragu.dev/samsin/llm"
)

// tinyPNG is a grey square, to ask with whether a model takes images.
var tinyPNG = func() []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 64, 64))); err != nil {
		panic(err)
	}
	return b.Bytes()
}()

// dataURL of a file, with its bytes as they are stored.
func dataURL(f *llm.File) raw {
	return str("data:" + f.MIMEType + ";base64," + base64.StdEncoding.EncodeToString(f.Data))
}

// assistantFileNote goes before a file of the assistant's in a message by the person.
const assistantFileNote = "This file is from you, the assistant:"

// withFilesByPerson are the messages for an API in which a message by the assistant cannot hold a file. Each file of the
// assistant's goes in a message by the person, in its place, after [assistantFileNote]. A provider refuses anything
// between a tool call and its result, so a file that comes after a call goes before the first call of its message.
func withFilesByPerson(messages []llm.ConversationMessage) []llm.ConversationMessage {
	isFile := func(p llm.Part) bool { return p.Clear != nil && p.Clear.File != nil }
	isCall := func(p llm.Part) bool { return p.Kind == llm.ToolCall }

	var result []llm.ConversationMessage
	for _, m := range messages {
		if m.Role != llm.RoleAssistant || !slices.ContainsFunc(m.Parts, isFile) {
			result = append(result, m)
			continue
		}
		firstCall := slices.IndexFunc(m.Parts, isCall)
		if firstCall < 0 {
			firstCall = len(m.Parts)
		}
		var before, after, rest []llm.Part
		before = m.Parts[:firstCall]
		for _, p := range m.Parts[firstCall:] {
			if isFile(p) {
				after = append(after, p)
				continue
			}
			rest = append(rest, p)
		}
		for _, p := range slices.Concat(before, after, rest) {
			if p.Kind == llm.Thought && isFile(p) {
				continue
			}
			role, parts := llm.RoleAssistant, []llm.Part{p}
			if isFile(p) {
				role = llm.RolePerson
				parts = []llm.Part{{Kind: llm.Message, ByPerson: true, Clear: &llm.Content{Text: assistantFileNote}}, p}
			}
			if n := len(result); n > 0 && role == llm.RoleAssistant && result[n-1].Role == role {
				result[n-1].Parts = append(result[n-1].Parts[:len(result[n-1].Parts):len(result[n-1].Parts)], parts...)
				continue
			}
			result = append(result, llm.ConversationMessage{Role: role, Parts: parts})
		}
	}
	return result
}
