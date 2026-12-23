package chat

import (
	"context"
	"errors"
	"fmt"

	"maragu.dev/samsin/llm"
	"maragu.dev/samsin/space"
	"maragu.dev/samsin/tool"
)

// exchange is one conversation going on with one model.
type exchange struct {
	conversation *space.Conversation
	model        llm.Model
	tools        []tool.Tool
	// show is called with each part once it is stored.
	show func(llm.Part)
	// note is called with what the person should know but is not stored.
	note func(string)
}

// say something as the person, and get an answer.
func (e *exchange) say(ctx context.Context, contents ...llm.Content) error {
	if err := e.checkFiles(ctx, e.conversation.Parts()); err != nil {
		return err
	}
	// The program may have been stopped after a tool call was stored and before its result was.
	if err := e.runOpenCalls(ctx); err != nil {
		return err
	}
	accept := func(parts []llm.Part) error { return e.checkFiles(ctx, parts) }
	if _, err := e.conversation.AppendByPerson(ctx, accept, contents...); err != nil {
		return err
	}
	return e.answer(ctx)
}

// answer what is at the end of the conversation: ask the model, run the tools it calls, and ask again until its answer
// calls none.
func (e *exchange) answer(ctx context.Context) error {
	for range 25 {
		if err := e.runOpenCalls(ctx); err != nil {
			return err
		}
		pieces, err := e.ask(ctx)
		if refused, ok := errors.AsType[*llm.RefusedError](err); ok {
			e.note(fmt.Sprintf("%v gave no answer, since %v. Nothing of it is stored. Say something else, or go on with another model: /model, and then /again.", e.model.Info().Name, refused))
			return nil
		}
		if err != nil {
			return err
		}
		parts, err := e.conversation.AppendAnswer(ctx, e.model.Info(), e.offered(), pieces)
		if err != nil {
			return fmt.Errorf("the answer is not stored: %w", err)
		}
		for _, p := range parts {
			e.show(p)
		}
		if len(e.conversation.OpenCalls()) == 0 {
			return nil
		}
	}
	if err := e.runOpenCalls(ctx); err != nil {
		return err
	}
	return errors.New("the model called tools 25 times in a row, so I stopped asking it. /again goes on")
}

// ask the model for its next answer, and again if that is cut off.
func (e *exchange) ask(ctx context.Context) ([]llm.Piece, error) {
	parts := e.conversation.Parts()
	if err := e.checkFiles(ctx, parts); err != nil {
		return nil, err
	}
	req := llm.NewRequest(e.model.Info(), parts, e.offered())
	const attempts = 3
	for attempt := range attempts {
		pieces, err := e.model.Answer(ctx, req)
		switch {
		case errors.Is(err, llm.ErrCutOff):
			if attempt < attempts-1 {
				e.note("The answer was cut off, so it is not stored. Asking again.")
			}
		case err != nil:
			return nil, fmt.Errorf("error asking %v: %w", e.model.Info().Name, err)
		case len(pieces) == 0:
			return nil, fmt.Errorf("%v gave an empty answer, so there is nothing to store", e.model.Info().Name)
		default:
			return pieces, nil
		}
	}
	return nil, fmt.Errorf("the answer was cut off %v times, and nothing of it is stored. /again asks again", attempts)
}

func (e *exchange) runOpenCalls(ctx context.Context) error {
	for _, call := range e.conversation.OpenCalls() {
		output, failed := e.run(call)
		result, err := e.conversation.AppendResult(ctx, call.Key, output, failed)
		if errors.Is(err, space.ErrUnstorable) {
			// The call needs a result, or the conversation cannot go on.
			result, err = e.conversation.AppendResult(ctx, call.Key, "the output is lost: "+err.Error(), true)
		}
		if err != nil {
			return fmt.Errorf("the result of %v is not stored: %w", call.Tool, err)
		}
		e.show(result)
	}
	return nil
}

// run a tool, and return its output, or what went wrong and true.
func (e *exchange) run(call llm.Part) (string, bool) {
	for _, t := range e.tools {
		if t.Name != call.Tool {
			continue
		}
		var args string
		if call.Clear != nil {
			args = call.Clear.Text
		}
		output, err := t.Run(args)
		if err != nil {
			return err.Error(), true
		}
		return output, false
	}
	return fmt.Sprintf("there is no tool named %q", call.Tool), true
}

func (e *exchange) offered() []llm.Tool {
	var tools []llm.Tool
	for _, t := range e.tools {
		tools = append(tools, t.Tool)
	}
	return tools
}

func (e *exchange) checkFiles(ctx context.Context, parts []llm.Part) error {
	mimeType, err := llm.Untakable(ctx, e.model, parts)
	if err != nil {
		return err
	}
	if mimeType != "" {
		return fmt.Errorf("%v cannot take a file of type %v", e.model.Info().Name, mimeType)
	}
	return nil
}
