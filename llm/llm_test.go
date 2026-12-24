package llm_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"hegel.dev/go/hegel"
	"maragu.dev/is"

	"maragu.dev/samsin/llm"
)

var (
	anvil  = llm.Info{Name: "anvil-1", Provider: "acme"}
	hammer = llm.Info{Name: "hammer-2", Provider: "acme"}
	teapot = llm.Info{Name: "teapot-418", Provider: "kitchen"}
	brain  = llm.Info{Name: "brain", Provider: "human"}
)

func text(s string) *llm.Content {
	return &llm.Content{Text: s}
}

func TestNewRequest(t *testing.T) {
	parts := []llm.Part{
		{Key: "1", Kind: llm.Message, ByPerson: true, Model: brain, Clear: text("Is it tea time?")},
		{Key: "2", Kind: llm.Message, ByPerson: true, Model: brain, Clear: &llm.Content{File: &llm.File{MIMEType: "image/png", Data: []byte("pot")}}},
		{Key: "3", Kind: llm.Thought, Model: anvil, Clear: text("Anvils do not drink."), Opaque: "sealed"},
		{Key: "4", Kind: llm.Message, Model: anvil, Clear: text("Let me look."), Opaque: "signed"},
		{Key: "5", Kind: llm.ToolCall, Model: anvil, Tool: "clock", Clear: text(`{ "b":1, "a":2 }`)},
		{Key: "6", Kind: llm.ToolResult, Model: anvil, Tool: "clock", Call: "5", Clear: text("No.")},
		{Key: "7", Kind: llm.Thought, Model: teapot, Clear: text("It is always tea time.")},
		{Key: "8", Kind: llm.Message, Model: teapot, Clear: text(" Yes. ")},
	}

	show := func(req llm.Request) string {
		var b strings.Builder
		for _, m := range req.Messages {
			fmt.Fprintf(&b, "%v:", m.Role)
			for _, p := range m.Parts {
				fmt.Fprintf(&b, "%v", p.Key)
				if p.Opaque != "" {
					fmt.Fprintf(&b, "(%v)", p.Opaque)
				}
			}
			b.WriteString(" ")
		}
		return b.String()
	}

	t.Run("groups consecutive parts by role, and sends everything to the provider they came from", func(t *testing.T) {
		is.Equal(t, "person:12 assistant:3(sealed)4(signed)5 tools:6 assistant:78 ", show(llm.NewRequest(anvil, parts, nil)))
	})

	t.Run("sends opaque data to another model from the same provider", func(t *testing.T) {
		is.Equal(t, "person:12 assistant:3(sealed)4(signed)5 tools:6 assistant:78 ", show(llm.NewRequest(hammer, parts, nil)))
	})

	t.Run("leaves out opaque data, and thoughts that had it, for another provider", func(t *testing.T) {
		is.Equal(t, "person:12 assistant:45 tools:6 assistant:78 ", show(llm.NewRequest(teapot, parts, nil)))
	})

	t.Run("does not change the parts it is given", func(t *testing.T) {
		llm.NewRequest(teapot, parts, nil)
		is.Equal(t, "signed", parts[3].Opaque)
	})

	t.Run("keeps text as it is", func(t *testing.T) {
		req := llm.NewRequest(teapot, parts, nil)
		is.Equal(t, `{ "b":1, "a":2 }`, req.Messages[1].Parts[1].Clear.Text)
		is.Equal(t, " Yes. ", req.Messages[3].Parts[1].Clear.Text)
	})

	t.Run("leaves out a part of an unknown kind, and joins the messages around it", func(t *testing.T) {
		req := llm.NewRequest(anvil, []llm.Part{
			{Key: "1", Kind: llm.Message, ByPerson: true},
			{Key: "2", Kind: "interpretiveDance"},
			{Key: "3", Kind: llm.Message, ByPerson: true},
		}, nil)
		is.Equal(t, "person:13 ", show(req))
	})

	t.Run("leaves out a thought of a provider that gives summaries for all others, also when its opaque data is elsewhere", func(t *testing.T) {
		for _, provider := range []string{"anthropic", "openai", "google"} {
			thinker := llm.Info{Name: "thinker", Provider: provider}
			parts := []llm.Part{
				{Key: "1", Kind: llm.Message, ByPerson: true, Model: brain},
				{Key: "2", Kind: llm.Thought, Model: thinker, Clear: text("In short, tea.")},
				{Key: "3", Kind: llm.ToolCall, Model: thinker, Opaque: "sealed"},
			}
			is.Equal(t, "person:1 assistant:3 ", show(llm.NewRequest(teapot, parts, nil)))
			is.Equal(t, "person:1 assistant:23(sealed) ", show(llm.NewRequest(thinker, parts, nil)))
		}
	})

	t.Run("leaves out a message that has only opaque data, for another provider", func(t *testing.T) {
		sealed := []llm.Part{{Key: "1", Kind: llm.Message, ByPerson: true}, {Key: "2", Kind: llm.Message, Model: anvil, Opaque: "sealed"}}
		is.Equal(t, "person:1 assistant:2(sealed) ", show(llm.NewRequest(anvil, sealed, nil)))
		is.Equal(t, "person:1 ", show(llm.NewRequest(teapot, sealed, nil)))
	})

	t.Run("sends a provider none of its opaque data when some of it is in a part of an unknown kind", func(t *testing.T) {
		withDance := append(slices.Clone(parts), llm.Part{Key: "9", Kind: "interpretiveDance", Model: hammer, Opaque: "secret steps"})
		is.Equal(t, "person:12 assistant:45 tools:6 assistant:78 ", show(llm.NewRequest(anvil, withDance, nil)))
		withDance[8].Model = teapot
		is.Equal(t, "person:12 assistant:3(sealed)4(signed)5 tools:6 assistant:78 ", show(llm.NewRequest(anvil, withDance, nil)))
	})

	t.Run("puts the results of an answer's calls in the order of the calls", func(t *testing.T) {
		call := func(key string) llm.Part { return llm.Part{Key: key, Kind: llm.ToolCall, Model: teapot} }
		result := func(key, call string) llm.Part {
			return llm.Part{Key: key, Kind: llm.ToolResult, Model: teapot, Call: call}
		}
		parts := []llm.Part{
			call("1"), call("2"), call("3"), result("c", "3"), result("a", "1"), result("b", "2"),
			call("4"), call("5"), result("e", "5"), result("d", "4"),
		}
		is.Equal(t, "assistant:123 tools:abc assistant:45 tools:de ", show(llm.NewRequest(teapot, parts, nil)))
		is.Equal(t, "c", parts[3].Key, "the parts it was given are not changed")
	})

	t.Run("passes the tools on in their order", func(t *testing.T) {
		req := llm.NewRequest(anvil, parts, []llm.Tool{{Name: "saw"}, {Name: "axe"}})
		is.Equal(t, 2, len(req.Tools))
		is.Equal(t, "saw", req.Tools[0].Name)
	})
}

func TestNewRequest_properties(t *testing.T) {
	infos := []llm.Info{anvil, hammer, teapot}
	drawParts := hegel.Lists(hegel.Composite(func(tc hegel.TestCase) llm.Part {
		p := llm.Part{
			Key:      fmt.Sprint(hegel.Draw(tc, hegel.Integers(0, 1<<40))),
			ByPerson: hegel.Draw(tc, hegel.Booleans()),
			Clear:    text(hegel.Draw(tc, hegel.Text().MaxSize(5))),
		}
		if p.ByPerson {
			p.Kind, p.Model = llm.Message, brain
			return p
		}
		p.Kind = hegel.Draw(tc, hegel.SampledFrom([]llm.Kind{llm.Message, llm.Thought, llm.ToolCall, llm.ToolResult}))
		p.Model = hegel.Draw(tc, hegel.SampledFrom(infos))
		if hegel.Draw(tc, hegel.Booleans()) {
			p.Opaque = "sealed by " + p.Model.Provider
		}
		return p
	})).MaxSize(30)

	t.Run("never sends a provider the opaque data of another, and leaves out only thoughts that had it", func(t *testing.T) {
		hegel.Test(t, func(ht *hegel.T) {
			parts := hegel.Draw(ht, drawParts)
			model := hegel.Draw(ht, hegel.SampledFrom(infos))

			var want []string
			for _, p := range parts {
				if p.Kind != llm.Thought || p.Opaque == "" || p.Model.Provider == model.Provider {
					want = append(want, p.Key)
				}
			}
			var got []string
			for i, m := range llm.NewRequest(model, parts, nil).Messages {
				if len(m.Parts) == 0 {
					ht.Fatalf("message %v is empty", i)
				}
				for _, p := range m.Parts {
					got = append(got, p.Key)
					if p.Opaque != "" && p.Opaque != "sealed by "+model.Provider {
						ht.Fatalf("%v was sent %q", model.Provider, p.Opaque)
					}
				}
			}
			if fmt.Sprint(want) != fmt.Sprint(got) {
				ht.Fatalf("want parts %v, got %v", want, got)
			}
		})
	})
}

type pickyModel struct{ llm.Model }

func (pickyModel) Takes(_ context.Context, mimeType string) (bool, error) {
	if mimeType == "image/broken" {
		return false, errors.New("nobody home")
	}
	return mimeType == "image/png", nil
}

func TestUntakable(t *testing.T) {
	file := func(mimeType string) llm.Part {
		return llm.Part{Kind: llm.Message, Clear: &llm.Content{File: &llm.File{MIMEType: mimeType}}}
	}

	t.Run("is empty when the model can take every file", func(t *testing.T) {
		got, err := llm.Untakable(t.Context(), pickyModel{}, []llm.Part{{Kind: llm.Thought}, {Clear: text("tea")}, file("image/png")})
		is.NotError(t, err)
		is.Equal(t, "", got)
	})

	t.Run("is the type of the file that the model cannot take", func(t *testing.T) {
		got, err := llm.Untakable(t.Context(), pickyModel{}, []llm.Part{file("image/png"), file("audio/wav")})
		is.NotError(t, err)
		is.Equal(t, "audio/wav", got)
	})

	t.Run("does not take a file as the result of a tool", func(t *testing.T) {
		chart := file("image/png")
		chart.Kind = llm.ToolResult
		got, err := llm.Untakable(t.Context(), pickyModel{}, []llm.Part{chart})
		is.NotError(t, err)
		is.Equal(t, "image/png", got)
	})

	t.Run("does not count a file within a thought", func(t *testing.T) {
		sketch := file("audio/wav")
		sketch.Kind = llm.Thought
		got, err := llm.Untakable(t.Context(), pickyModel{}, []llm.Part{sketch})
		is.NotError(t, err)
		is.Equal(t, "", got)
	})

	t.Run("fails when it cannot be found out", func(t *testing.T) {
		_, err := llm.Untakable(t.Context(), pickyModel{}, []llm.Part{file("image/broken")})
		is.True(t, err != nil)
	})
}

func TestRefusedError_Error(t *testing.T) {
	t.Run("says why, if the provider does", func(t *testing.T) {
		is.Equal(t, "the provider refused to answer: no poems about cars", (&llm.RefusedError{Reason: "no poems about cars"}).Error())
		is.Equal(t, "the provider refused to answer, and does not say why", (&llm.RefusedError{}).Error())
	})
}
