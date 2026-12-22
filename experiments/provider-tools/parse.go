package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// The parse functions take the items out of a response with status 200. They fail on content they do not know, so that
// nothing a provider sends goes missing unseen.

func parseOpenAI(body []byte) (reply, error) {
	var res struct {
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
		return reply{}, err
	}
	r := reply{Stop: cmp.Or(res.Incomplete.Reason, res.Status), Usage: usage{
		Input: res.Usage.Input, Read: res.Usage.InputDetail.Read, Write: res.Usage.InputDetail.Write,
		Output: res.Usage.Output, Reasoning: res.Usage.OutputDetail.Reasoning,
	}}
	r.Refused = res.Incomplete.Reason == "content_filter"
	for _, t := range res.Transformations {
		r.Transformations = append(r.Transformations, fmt.Sprint(t["type"], " ", t["id"], " ", t["reason"]))
	}
	for _, whole := range res.Output {
		var it struct {
			Type, ID, Name, Arguments, Phase, Code string
			CallID                                 string `json:"call_id"`
			Encrypted                              string `json:"encrypted_content"`
			Summary                                []struct{ Text string }
			Content                                []struct {
				Type, Text, Refusal string
				Annotations         json.RawMessage
			}
			Container         string `json:"container_id"`
			Action, Operation json.RawMessage
			Outputs           []struct{ Type, Logs string }
		}
		if err := json.Unmarshal(whole, &it); err != nil {
			return reply{}, err
		}
		out := item{Type: it.Type, Whole: whole}
		switch it.Type {
		case "message":
			out.Kind = kindMessage
			var phase, annotations raw
			if it.Phase != "" {
				phase = str(it.Phase)
			}
			for _, content := range it.Content {
				switch content.Type {
				case "output_text":
					out.Clear += content.Text
					if len(content.Annotations) > 2 {
						annotations = raw(content.Annotations)
					}
				case "refusal":
					r.Refused, r.StopDetails = true, content.Refusal
					out.Clear += content.Refusal
				default:
					return r, fmt.Errorf("unknown content: %s", whole)
				}
			}
			if phase != "" || annotations != "" {
				out.Sealed = string(obj("phase", phase, "annotations", annotations))
			}
		case "reasoning":
			out.Kind = kindThought
			var summaries []string
			for _, summary := range it.Summary {
				summaries = append(summaries, summary.Text)
			}
			out.Clear = strings.Join(summaries, "\n\n")
			if it.Encrypted != "" {
				out.Sealed = string(obj("encrypted_content", str(it.Encrypted)))
			}
		case "function_call":
			out.Kind, out.Run, out.Tool, out.Name, out.Clear, out.ID = kindCall, runApp, toolFunction, it.Name, it.Arguments, it.CallID
		case "web_search_call":
			out.Kind, out.Run, out.Tool, out.Name, out.Clear, out.ID = kindCall, runProvider, toolSearch, "web_search", string(it.Action), it.ID
		case "code_interpreter_call":
			out.Kind, out.Run, out.Tool, out.Name, out.Clear, out.ID = kindCall, runProvider, toolCode, "code_interpreter", it.Code, it.ID
			var logs []string
			for _, output := range it.Outputs {
				if output.Type != "logs" {
					return r, fmt.Errorf("unknown output: %s", whole)
				}
				logs = append(logs, output.Logs)
			}
			out.Output = strings.Join(logs, "")
			if it.Container != "" {
				out.Sealed = string(obj("container_id", str(it.Container)))
			}
		case "shell_call":
			out.Kind, out.Run, out.Tool, out.Name, out.Clear, out.ID = kindCall, runBuiltIn, toolShell, "shell", string(it.Action), it.CallID
		case "apply_patch_call":
			out.Kind, out.Run, out.Tool, out.Name, out.Clear, out.ID = kindCall, runBuiltIn, toolShell, "apply_patch", string(it.Operation), it.CallID
		default:
			return r, fmt.Errorf("unknown content: %s", whole)
		}
		r.Items = append(r.Items, out)
	}
	return r, nil
}

func parseAnthropic(body []byte) (reply, error) {
	var res struct {
		Content         []json.RawMessage
		StopReason      string                                 `json:"stop_reason"`
		StopDetails     struct{ Category, Explanation string } `json:"stop_details"`
		Container       json.RawMessage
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
		return reply{}, err
	}
	r := reply{Stop: res.StopReason, Refused: res.StopReason == "refusal", Usage: usage{
		Input: res.Usage.Input + res.Usage.Read + res.Usage.Write, Read: res.Usage.Read, Write: res.Usage.Write,
		Output: res.Usage.Output, Reasoning: res.Usage.Detail.Thinking,
	}}
	r.StopDetails = strings.TrimSpace(res.StopDetails.Category + " " + res.StopDetails.Explanation)
	for _, t := range res.Transformations {
		r.Transformations = append(r.Transformations, strings.Join([]string{t.Type, t.Path, t.Reason}, " "))
	}
	if len(res.Container) > 0 && string(res.Container) != "null" {
		r.Beside = string(obj("container", raw(res.Container)))
	}
	for _, whole := range res.Content {
		var block struct {
			Type, Text, Thinking, Signature, Data, ID, Name string
			ToolUseID                                       string `json:"tool_use_id"`
			Input, Content, Citations                       json.RawMessage
		}
		if err := json.Unmarshal(whole, &block); err != nil {
			return reply{}, err
		}
		out := item{Type: block.Type, Whole: whole}
		switch {
		case block.Type == "text":
			out.Kind, out.Clear = kindMessage, block.Text
			if len(block.Citations) > 0 && string(block.Citations) != "null" {
				out.Sealed = string(obj("citations", raw(block.Citations)))
			}
		case block.Type == "thinking":
			out.Kind, out.Clear, out.Sealed = kindThought, block.Thinking, string(obj("signature", str(block.Signature)))
		case block.Type == "redacted_thinking":
			out.Kind, out.Sealed = kindThought, string(obj("data", str(block.Data)))
		case block.Type == "tool_use":
			out.Kind, out.Run, out.Tool, out.Name, out.Clear, out.ID = kindCall, runApp, toolFunction, block.Name, string(block.Input), block.ID
		case block.Type == "server_tool_use":
			out.Kind, out.Run, out.Name, out.Clear, out.ID = kindCall, runProvider, block.Name, string(block.Input), block.ID
			out.Tool = toolCode
			if block.Name == "web_search" {
				out.Tool = toolSearch
			}
		case block.Type == "web_search_tool_result":
			out.Kind, out.Run, out.Tool, out.ID = kindResult, runProvider, toolSearch, block.ToolUseID
			var results []struct {
				Type, URL, Title string
				PageAge          string `json:"page_age"`
				Encrypted        string `json:"encrypted_content"`
			}
			if err := json.Unmarshal(block.Content, &results); err != nil {
				// An error is one object instead of a list. Anything else is not taken for one, since it may hold
				// what is sealed, which must not end up as clear content.
				if !strings.HasSuffix(stringOf(string(block.Content), "type"), "_error") {
					return r, fmt.Errorf("unknown content: %s", whole)
				}
				out.Failed, out.Clear = true, string(block.Content)
				break
			}
			var readable, sealed []raw
			for _, result := range results {
				var age raw
				if result.PageAge != "" {
					age = str(result.PageAge)
				}
				readable = append(readable, obj("url", str(result.URL), "title", str(result.Title), "page_age", age))
				sealed = append(sealed, str(result.Encrypted))
			}
			out.Clear, out.Sealed = string(arr(readable...)), string(obj("encrypted_content", arr(sealed...)))
		case strings.HasSuffix(block.Type, "code_execution_tool_result"):
			out.Kind, out.Run, out.Tool, out.ID, out.Clear = kindResult, runProvider, toolCode, block.ToolUseID, string(block.Content)
			if sealed := valueOf(out.Clear, "encrypted_stdout"); sealed != "" {
				out.Clear, out.Sealed = string(with(out.Clear, "encrypted_stdout", "")), string(obj("encrypted_stdout", sealed))
			}
			var content struct {
				Type       string
				ReturnCode int `json:"return_code"`
			}
			_ = json.Unmarshal(block.Content, &content)
			out.Failed = strings.HasSuffix(content.Type, "_error") || content.ReturnCode != 0
		default:
			return r, fmt.Errorf("unknown content: %s", whole)
		}
		r.Items = append(r.Items, out)
	}
	return r, nil
}

func parseGoogle(body []byte) (reply, error) {
	var res struct {
		Candidates []struct {
			FinishReason, FinishMessage string
			Content                     struct{ Parts []json.RawMessage }
			GroundingMetadata           json.RawMessage
		}
		PromptFeedback struct{ BlockReason, BlockReasonMessage string }
		UsageMetadata  struct {
			PromptTokenCount, CachedContentTokenCount, CandidatesTokenCount, ThoughtsTokenCount, ToolUsePromptTokenCount int
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return reply{}, err
	}
	u := res.UsageMetadata
	r := reply{Usage: usage{
		Input: u.PromptTokenCount + u.ToolUsePromptTokenCount, Read: u.CachedContentTokenCount,
		Output: u.CandidatesTokenCount + u.ThoughtsTokenCount, Reasoning: u.ThoughtsTokenCount,
	}}
	if res.PromptFeedback.BlockReason != "" {
		r.Refused, r.Stop = true, res.PromptFeedback.BlockReason
		r.StopDetails = res.PromptFeedback.BlockReasonMessage
	}
	if len(res.Candidates) == 0 {
		return r, nil
	}
	candidate := res.Candidates[0]
	r.Stop, r.StopDetails = candidate.FinishReason, candidate.FinishMessage
	r.Refused = !slices.Contains([]string{"STOP", "MAX_TOKENS", ""}, candidate.FinishReason)
	if len(candidate.GroundingMetadata) > 0 {
		r.Beside = string(obj("groundingMetadata", raw(candidate.GroundingMetadata)))
	}
	for _, whole := range candidate.Content.Parts {
		var part struct {
			Text             *string
			Thought          bool
			ThoughtSignature string
			FunctionCall     *struct {
				ID, Name string
				Args     json.RawMessage
			}
			ToolCall *struct {
				ID, ToolType string
				Args         json.RawMessage
			}
			ToolResponse *struct {
				ID, ToolType string
				Response     json.RawMessage
			}
			ExecutableCode      *struct{ ID, Language, Code string }
			CodeExecutionResult *struct{ ID, Outcome, Output string }
		}
		if err := json.Unmarshal(whole, &part); err != nil {
			return reply{}, err
		}
		out := item{Whole: whole}
		if part.ThoughtSignature != "" {
			out.Sealed = string(obj("thoughtSignature", str(part.ThoughtSignature)))
		}
		switch {
		case part.FunctionCall != nil:
			out.Kind, out.Run, out.Tool, out.Type = kindCall, runApp, toolFunction, "functionCall"
			out.Name, out.Clear, out.ID = part.FunctionCall.Name, string(part.FunctionCall.Args), part.FunctionCall.ID
		case part.ToolCall != nil:
			out.Kind, out.Run, out.Tool, out.Type = kindCall, runProvider, toolSearch, "toolCall"
			out.Name, out.Clear, out.ID = part.ToolCall.ToolType, string(part.ToolCall.Args), part.ToolCall.ID
		case part.ToolResponse != nil:
			out.Kind, out.Run, out.Tool, out.Type = kindResult, runProvider, toolSearch, "toolResponse"
			out.Name, out.Clear, out.ID = part.ToolResponse.ToolType, string(part.ToolResponse.Response), part.ToolResponse.ID
		case part.ExecutableCode != nil:
			out.Kind, out.Run, out.Tool, out.Type = kindCall, runProvider, toolCode, "executableCode"
			out.Name, out.Clear, out.ID = "code_execution", part.ExecutableCode.Code, part.ExecutableCode.ID
		case part.CodeExecutionResult != nil:
			out.Kind, out.Run, out.Tool, out.Type = kindResult, runProvider, toolCode, "codeExecutionResult"
			out.Name, out.Clear, out.ID = "code_execution", part.CodeExecutionResult.Output, part.CodeExecutionResult.ID
			out.Failed = part.CodeExecutionResult.Outcome != "OUTCOME_OK"
		case part.Text != nil && part.Thought:
			out.Kind, out.Type, out.Clear = kindThought, "text", *part.Text
		case part.Text != nil:
			out.Kind, out.Type, out.Clear = kindMessage, "text", *part.Text
		default:
			return r, fmt.Errorf("unknown content: %s", whole)
		}
		r.Items = append(r.Items, out)
	}
	return r, nil
}

// parseChat takes the items out of a response of the Chat Completions API of a server whose models think in plain text
// and know only function tools.
func parseChat(body []byte) (reply, error) {
	var res struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content, Reasoning string
				Calls              []struct {
					ID       string
					Function struct{ Name, Arguments string }
				} `json:"tool_calls"`
			}
		}
		Usage struct {
			Input       int `json:"prompt_tokens"`
			InputDetail struct {
				Read  int `json:"cached_tokens"`
				Write int `json:"created_cache_tokens"`
			} `json:"prompt_tokens_details"`
			Output       int `json:"completion_tokens"`
			OutputDetail struct {
				Reasoning int `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return reply{}, err
	}
	if len(res.Choices) != 1 {
		return reply{}, fmt.Errorf("%d answers, want 1", len(res.Choices))
	}
	choice := res.Choices[0]
	r := reply{Stop: choice.FinishReason, Refused: choice.FinishReason == "content_filter", Usage: usage{
		Input: res.Usage.Input, Read: res.Usage.InputDetail.Read, Write: res.Usage.InputDetail.Write,
		Output: res.Usage.Output, Reasoning: res.Usage.OutputDetail.Reasoning,
	}}
	if choice.Message.Reasoning != "" {
		r.Items = append(r.Items, item{Kind: kindThought, Clear: choice.Message.Reasoning})
	}
	if choice.Message.Content != "" {
		r.Items = append(r.Items, item{Kind: kindMessage, Clear: choice.Message.Content})
	}
	for _, call := range choice.Message.Calls {
		r.Items = append(r.Items, item{Kind: kindCall, Run: runApp, Tool: toolFunction, Name: call.Function.Name, Clear: call.Function.Arguments, ID: call.ID})
	}
	return r, nil
}
