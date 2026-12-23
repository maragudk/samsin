package provider

import (
	"encoding/base64"
	"slices"

	"maragu.dev/samsin/llm"
)

// dataURL of a file, with its bytes as they are stored.
func dataURL(f *llm.File) raw {
	return str("data:" + f.MIMEType + ";base64," + base64.StdEncoding.EncodeToString(f.Data))
}

// withFilesByPerson are the messages for an API in which a message by the assistant cannot hold a file. Each file of the
// assistant's goes in a message by the person, in its place, after a text that says whose it is. A provider refuses anything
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
				parts = []llm.Part{{Kind: llm.Message, ByPerson: true, Clear: &llm.Content{Text: "This file is from you, the assistant:"}}, p}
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
