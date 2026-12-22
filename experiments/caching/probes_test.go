package main

import (
	"encoding/json"
	"strings"
	"testing"

	"maragu.dev/is"
)

func TestReorderArguments(t *testing.T) {
	for _, test := range []struct{ name, before, after string }{
		{"book first, with spaces", `{"book": "tides", "page": 3}`, `{"page": 3, "book": "tides"}`},
		{"page first, without", `{"page":3,"book":"tides"}`, `{"book":"tides","page":3}`},
	} {
		t.Run("should change only the order: "+test.name, func(t *testing.T) {
			c := &conversation{}
			c.add(piece{By: byAssistant, Kind: kindToolCall, Clear: test.before})
			reorderArguments(c, nil)
			is.Equal(t, test.after, c.Pieces[0].Clear)
		})
	}
}

func TestImageProbes(t *testing.T) {
	for _, p := range imageProbes {
		t.Run("should change the request, and leave the conversation alone: "+p.name, func(t *testing.T) {
			c := &conversation{}
			c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Good morning!"})
			c.add(piece{By: byPerson, Kind: kindMessage, MIME: "image/png", Blob: drawing(drawn{})})
			c.add(piece{By: byPerson, Kind: kindMessage, Clear: "What is it?"})
			s := settings{Model: "m", MaxOutput: 9}
			before := build(hetzner, c, s)

			changed, changedSettings := c.clone(), s
			p.change(changed, &changedSettings)

			is.Equal(t, before, build(hetzner, c, s))
			is.Equal(t, strings.HasPrefix(p.name, "same again"), before == build(hetzner, changed, changedSettings))
		})
	}
}

func TestAudioProbes(t *testing.T) {
	s := sound{rate: 16000, samples: []int16{1, 2, 3, 4, 5, 6, 7, 8}}
	for _, p := range audioProbes(s) {
		t.Run("should change the request, and leave the conversation alone: "+p.name, func(t *testing.T) {
			c := &conversation{}
			c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Good morning!"})
			c.add(piece{By: byPerson, Kind: kindMessage, MIME: "audio/wav", Blob: s.wav(played{})})
			c.add(piece{By: byPerson, Kind: kindMessage, Clear: "What is it?"})
			settled := settings{Model: "m", MaxOutput: 9}
			before := build(modal, c, settled)

			changed, changedSettings := c.clone(), settled
			p.change(changed, &changedSettings)

			is.Equal(t, before, build(modal, c, settled))
			is.Equal(t, strings.HasPrefix(p.name, "same again"), before == build(modal, changed, changedSettings))
		})
	}
}

func TestProbes(t *testing.T) {
	// Google has only one way to write a message.
	unchanged := map[string]string{google: "messages as plain strings"}

	for provider := range providers {
		for _, p := range probes {
			c := stored(provider)
			c.add(piece{By: byPerson, Kind: kindMessage, Clear: "Goodbye."})
			c.Pieces[2].ItemID = "fc_theirs"
			if provider == google {
				// Google's opaque data never comes on a thought.
				c.Pieces[1].Opaque = ""
			}
			if plainThoughts(provider) {
				c.Pieces[1].Opaque = ""
			}
			if !p.applies(provider) || len(c.reasoning()) < p.needs {
				continue
			}
			t.Run("should change the request, and leave the conversation alone: "+provider+", "+p.name, func(t *testing.T) {
				s := settings{Model: "m", MaxOutput: 9}
				before := build(provider, c, s)

				changed, changedSettings := c.clone(), s
				p.change(changed, &changedSettings)
				after := build(provider, changed, changedSettings)
				if p.rewrite != nil {
					after = p.rewrite(after)
				}

				is.True(t, json.Valid([]byte(after)))
				is.Equal(t, before, build(provider, c, s))
				control := p.name == "same again" || p.name == "same again, at the end"
				is.Equal(t, control || unchanged[provider] == p.name, before == after)
			})
		}
	}
}
