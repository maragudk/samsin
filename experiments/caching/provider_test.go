package main

import (
	"strings"
	"testing"

	"maragu.dev/is"
)

func TestCheckStop(t *testing.T) {
	t.Run("should accept an answer that ended in an ordinary way", func(t *testing.T) {
		is.NotError(t, checkStop(anthropic, answer{Stop: "tool_use"}))
	})

	t.Run("should not take a refusal for an answer, and say why it was refused", func(t *testing.T) {
		a, err := parseAnthropic([]byte(`{"stop_reason":"refusal","stop_details":{"type":"refusal","category":"some_category","explanation":"Not allowed."},
			"content":[{"type":"thinking","thinking":"","signature":"c2ln"}],"usage":{}}`))
		is.NotError(t, err)
		err = checkStop(anthropic, a)
		is.True(t, err != nil)
		is.True(t, strings.Contains(err.Error(), "some_category Not allowed."))
	})
}

func TestModels(t *testing.T) {
	for name, m := range models {
		t.Run("should have a provider, and prices or a price for the hour and an address, for "+name, func(t *testing.T) {
			_, ok := providers[m.provider]
			is.True(t, ok)
			is.True(t, m.input > 0 && m.read > 0 && m.write > 0 && m.output > 0 || m.perHour > 0 && m.urlName != "")
		})
	}
}

func TestModels_ownServers(t *testing.T) {
	t.Run("should give each model on a server of our own an address of its own", func(t *testing.T) {
		urls := map[string]string{}
		for name, m := range models {
			if m.provider != modal {
				continue
			}
			is.Equal(t, "", urls[m.urlName], name)
			urls[m.urlName] = name
		}
		is.Equal(t, "google/gemma-4-12B-it", urls["MODAL_GEMMA4_URL"])
		is.Equal(t, "google/gemma-4-26B-A4B-it", urls["MODAL_GEMMA4_26B_URL"])
		is.Equal(t, "thinkingmachines/Inkling-2-Mini", urls["MODAL_INKLING2_MINI_URL"])
	})
}

func TestCost(t *testing.T) {
	t.Run("should price uncached input, reads, writes, and output each at their own rate", func(t *testing.T) {
		// 1M of each on Claude Sonnet 5.6: 2 + 0.10 + 2.50 + 10.
		got := cost("claude-sonnet-5-6", usage{Input: 3_000_000, Read: 1_000_000, Write: 1_000_000, Output: 1_000_000})
		is.True(t, got > 14.599 && got < 14.601)
	})
}
