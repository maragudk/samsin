package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"
)

// usage is what a request used, in the same terms for all providers.
type usage struct {
	// Input is the whole prompt: read from the cache, written to it, and neither.
	Input int `json:"input"`
	Read  int `json:"read"`
	Write int `json:"write"`
	// Output includes Reasoning, where the provider says how much that was.
	Output    int `json:"output"`
	Reasoning int `json:"reasoning"`
}

// answer is what is taken from a response.
type answer struct {
	ID   string
	Stop string
	// StopDetails is what the provider said about why it stopped, if anything.
	StopDetails     string
	Pieces          []piece
	Usage           usage
	Transformations []string
}

// The parse functions take the pieces out of a response with status 200. They fail on content they do not know, so that
// nothing a provider sends goes missing unseen.

func parseAnthropic(body []byte) (answer, error) {
	var res struct {
		ID              string
		Content         []json.RawMessage
		StopReason      string                                 `json:"stop_reason"`
		StopDetails     struct{ Category, Explanation string } `json:"stop_details"`
		Transformations []struct {
			Type, Path, Reason string
		} `json:"input_transformations"`
		Usage struct {
			Input  int `json:"input_tokens"`
			Read   int `json:"cache_read_input_tokens"`
			Write  int `json:"cache_creation_input_tokens"`
			Output int `json:"output_tokens"`
			Detail struct {
				Thinking int `json:"thinking_tokens"`
			} `json:"output_tokens_details"`
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return answer{}, err
	}
	a := answer{ID: res.ID, Stop: res.StopReason, Usage: usage{
		Input: res.Usage.Input + res.Usage.Read + res.Usage.Write, Read: res.Usage.Read, Write: res.Usage.Write,
		Output: res.Usage.Output, Reasoning: res.Usage.Detail.Thinking,
	}}
	a.StopDetails = strings.TrimSpace(res.StopDetails.Category + " " + res.StopDetails.Explanation)
	for _, t := range res.Transformations {
		a.Transformations = append(a.Transformations, strings.Join([]string{t.Type, t.Path, t.Reason}, " "))
	}
	for _, original := range res.Content {
		var block struct {
			Type, Text, Thinking, Signature, ID, Name string
			Input                                     json.RawMessage
		}
		if err := json.Unmarshal(original, &block); err != nil {
			return answer{}, err
		}
		p := piece{By: byAssistant, Provider: anthropic, Original: original}
		switch block.Type {
		case "text":
			p.Kind, p.Clear = kindMessage, block.Text
		case "thinking":
			p.Kind, p.Clear, p.Opaque = kindThought, block.Thinking, block.Signature
		case "tool_use":
			p.Kind, p.Name, p.Clear, p.ProviderID = kindToolCall, block.Name, string(block.Input), block.ID
		default:
			return answer{}, fmt.Errorf("unknown content: %s", original)
		}
		a.Pieces = append(a.Pieces, p)
	}
	return a, nil
}

func parseOpenAI(body []byte) (answer, error) {
	var res struct {
		ID              string
		Status          string
		Incomplete      struct{ Reason string } `json:"incomplete_details"`
		Output          []json.RawMessage
		Transformations []map[string]any `json:"input_transformations"`
		Usage           struct {
			Input       int `json:"input_tokens"`
			InputDetail struct {
				Read  int `json:"cached_tokens"`
				Write int `json:"cache_write_tokens"`
			} `json:"input_tokens_details"`
			Output       int `json:"output_tokens"`
			OutputDetail struct {
				Reasoning int `json:"reasoning_tokens"`
			} `json:"output_tokens_details"`
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return answer{}, err
	}
	a := answer{ID: res.ID, Stop: cmp.Or(res.Incomplete.Reason, res.Status), Usage: usage{
		Input: res.Usage.Input, Read: res.Usage.InputDetail.Read, Write: res.Usage.InputDetail.Write,
		Output: res.Usage.Output, Reasoning: res.Usage.OutputDetail.Reasoning,
	}}
	for _, t := range res.Transformations {
		a.Transformations = append(a.Transformations, fmt.Sprint(t["type"], " ", t["id"], " ", t["reason"]))
	}
	for _, original := range res.Output {
		var item struct {
			Type, ID, Name, Arguments, Phase string
			CallID                           string `json:"call_id"`
			Encrypted                        string `json:"encrypted_content"`
			Summary                          []struct{ Text string }
			Content                          []struct{ Type, Text string }
		}
		if err := json.Unmarshal(original, &item); err != nil {
			return answer{}, err
		}
		p := piece{By: byAssistant, Provider: openai, ItemID: item.ID, Original: original}
		switch item.Type {
		case "message":
			p.Kind, p.Phase = kindMessage, item.Phase
			for _, content := range item.Content {
				if content.Type != "output_text" {
					return answer{}, fmt.Errorf("unknown content: %s", original)
				}
				p.Clear += content.Text
			}
		case "reasoning":
			p.Kind, p.Opaque = kindThought, item.Encrypted
			var summaries []string
			for _, summary := range item.Summary {
				summaries = append(summaries, summary.Text)
			}
			p.Clear = strings.Join(summaries, "\n\n")
		case "function_call":
			p.Kind, p.Name, p.Clear, p.ProviderID = kindToolCall, item.Name, item.Arguments, item.CallID
		default:
			return answer{}, fmt.Errorf("unknown content: %s", original)
		}
		a.Pieces = append(a.Pieces, p)
	}
	return a, nil
}

func parseGoogle(body []byte) (answer, error) {
	var res struct {
		ResponseID string
		Candidates []struct {
			FinishReason string
			Content      struct{ Parts []json.RawMessage }
		}
		UsageMetadata struct {
			PromptTokenCount, CachedContentTokenCount, CandidatesTokenCount, ThoughtsTokenCount int
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return answer{}, err
	}
	u := res.UsageMetadata
	a := answer{ID: res.ResponseID, Usage: usage{
		Input: u.PromptTokenCount, Read: u.CachedContentTokenCount,
		Output: u.CandidatesTokenCount + u.ThoughtsTokenCount, Reasoning: u.ThoughtsTokenCount,
	}}
	if len(res.Candidates) == 0 {
		return a, nil
	}
	a.Stop = res.Candidates[0].FinishReason
	for _, original := range res.Candidates[0].Content.Parts {
		var part struct {
			Text             *string
			Thought          bool
			ThoughtSignature string
			FunctionCall     *struct {
				ID, Name string
				Args     json.RawMessage
			}
		}
		if err := json.Unmarshal(original, &part); err != nil {
			return answer{}, err
		}
		p := piece{By: byAssistant, Provider: google, Opaque: part.ThoughtSignature, Original: original}
		switch {
		case part.FunctionCall != nil:
			p.Kind, p.Name, p.Clear, p.ProviderID = kindToolCall, part.FunctionCall.Name, string(part.FunctionCall.Args), part.FunctionCall.ID
		case part.Text != nil && part.Thought:
			p.Kind, p.Clear = kindThought, *part.Text
		case part.Text != nil:
			p.Kind, p.Clear = kindMessage, *part.Text
		default:
			return answer{}, fmt.Errorf("unknown content: %s", original)
		}
		a.Pieces = append(a.Pieces, p)
	}
	return a, nil
}

// parseGoogleStream takes the pieces out of server-sent events, one for each part of each chunk. The usage
// grows from chunk to chunk, so the last one counts.
func parseGoogleStream(body []byte) (answer, error) {
	var whole answer
	for line := range strings.Lines(string(body)) {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		chunk, err := parseGoogle([]byte(data))
		if err != nil {
			return answer{}, err
		}
		whole.ID = chunk.ID
		whole.Pieces = append(whole.Pieces, chunk.Pieces...)
		whole.Stop = cmp.Or(chunk.Stop, whole.Stop)
		if chunk.Usage != (usage{}) {
			whole.Usage = chunk.Usage
		}
	}
	return whole, nil
}
