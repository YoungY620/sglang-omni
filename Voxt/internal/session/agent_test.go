package session

import (
	"errors"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

func TestAgentReceivesFinalResult(t *testing.T) {
	for _, kind := range []Kind{store.KindTranscribe, store.KindTranslate} {
		t.Run(string(kind), func(t *testing.T) {
			var gotID, gotText string
			calls := 0
			answer := "Final result."
			if kind == store.KindTranslate {
				answer = "最终结果。"
			}
			h := newHarness(t, &fakeFile{text: "as recognised"}, &fakeLLM{text: answer}, func(c *Config, s *settings.Settings) {
				s.Features.Transcribe.ShowCard, s.Features.Translate.ShowCard = true, true
				c.Agent = func(id, text string) error { calls++; gotID, gotText = id, text; return nil }
			})
			id, err := h.m.Start(StartRequest{Kind: kind, Target: slack})
			if err != nil {
				t.Fatal(err)
			}
			waitInitializationSignal(t, h.audio.firstPCM, "microphone")
			h.rec.waitFor(t, "recording audio", func(s Snapshot) bool { return len(s.Levels) >= 3 })
			if !h.m.StopToAgent(id) {
				t.Fatal("destination not selected")
			}
			h.m.StopToAgent(id)
			h.m.Stop(id)
			end := h.rec.wait(t)
			if end.State != Done || !end.Agent || end.Inserted || end.Card || len(h.text.pastes()) != 0 || calls != 1 || gotID != id || gotText != end.Result || gotText != answer {
				t.Fatalf("end=%+v calls=%d result=%q", end, calls, gotText)
			}
			if entries := h.hist.all(); len(entries) != 1 || entries[0].Delivery != "agent" {
				t.Fatalf("history %+v", entries)
			}
		})
	}
}

func TestAgentFailureDoesNotPaste(t *testing.T) {
	h := newHarness(t, &fakeFile{text: "instruction"}, nil, func(c *Config, s *settings.Settings) {
		s.Features.Transcribe.Enhance = false
		c.Agent = func(string, string) error { return errors.New("Pi unavailable") }
	})
	id := h.start()
	h.rec.waitFor(t, "audio", func(s Snapshot) bool { return len(s.Levels) >= 3 })
	h.m.StopToAgent(id)
	end := h.rec.wait(t)
	if end.State != Failed || end.Agent || !end.Card || len(h.text.pastes()) != 0 {
		t.Fatalf("end %+v", end)
	}
	if entries := h.hist.all(); len(entries) != 1 || entries[0].Status != store.StatusFailed {
		t.Fatalf("failed submission history %+v", entries)
	}
}

func TestAgentCannotSubmitIncompleteText(t *testing.T) {
	for _, kind := range []Kind{store.KindTranscribe, store.KindTranslate} {
		for _, card := range []bool{false, true} {
			for _, stop := range []bool{false, true} {
				t.Run(string(kind)+map[bool]string{false: " no card", true: " card"}[card]+map[bool]string{false: " skip", true: " stop"}[stop], func(t *testing.T) {
					calls := 0
					h := newHarness(t, &fakeFile{text: "unfinished instruction"}, &fakeLLM{hang: true}, func(c *Config, s *settings.Settings) {
						s.Features.Transcribe.ShowCard, s.Features.Translate.ShowCard = card, card
						c.Agent = func(string, string) error { calls++; return nil }
					})
					id, _ := h.m.Start(StartRequest{Kind: kind, Target: slack})
					h.rec.waitFor(t, "audio", func(s Snapshot) bool { return len(s.Levels) >= 3 })
					h.m.StopToAgent(id)
					h.rec.waitFor(t, "slow language model", func(s Snapshot) bool { return s.State == Composing })
					if stop {
						h.m.StopLLM(id)
					} else {
						h.m.SkipLLM(id)
					}
					end := h.rec.wait(t)
					if end.State != Cancelled || end.Agent || calls != 0 || len(h.text.pastes()) != 0 {
						t.Fatalf("incomplete text escaped: %+v calls=%d", end, calls)
					}
					if entries := h.hist.all(); len(entries) != 1 || entries[0].Status != store.StatusCancelled {
						t.Fatalf("cancelled history %+v", entries)
					}
				})
			}
		}
	}
}

func TestOrdinaryStopCannotBeRedirected(t *testing.T) {
	h := newHarness(t, &fakeFile{text: "plain text"}, nil, func(c *Config, s *settings.Settings) {
		s.Features.Transcribe.Enhance = false
		c.Agent = func(string, string) error { t.Error("ordinary dictation dispatched"); return nil }
	})
	id := h.start()
	h.speak(id, 3)
	if h.m.StopToAgent(id) {
		t.Fatal("a stopped recording changed its destination")
	}
	end := h.rec.wait(t)
	if end.Agent || !end.Inserted {
		t.Fatalf("end %+v", end)
	}
}
