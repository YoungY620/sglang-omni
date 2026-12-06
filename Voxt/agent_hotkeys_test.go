package main

import (
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/helper/proto"
	"github.com/sgl-project/sglang-omni/Voxt/internal/hotkey"
	"github.com/sgl-project/sglang-omni/Voxt/internal/session"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
)

func TestAgentFinishShortcut(t *testing.T) {
	for _, kind := range []string{hotkey.Transcribe, hotkey.Translate} {
		for _, agent := range []bool{false, true} {
			t.Run(kind+map[bool]string{false: " normal", true: " agent"}[agent], func(t *testing.T) {
				t.Setenv("VOXTNEW_PI_EXECUTABLE", "/missing-voxt-test-pi")
				set, models, _ := fileSetup(t, "instruction", &fakeChat{text: "最终结果。"})
				a := newSessionApp(t, "", func(s *settings.Settings) { set(s); s.Features.StrictShortcuts = true }, models)
				a.hotkeyFired(proto.HotkeyEventParams{Binding: kind + "/0", Phase: proto.PhaseTrigger})
				a.pump("recording", func() bool { return a.sess.State == session.Recording && a.sess.LevelCount >= 3 })
				a.hotkeyFired(proto.HotkeyEventParams{Binding: "rewrite/0", Phase: proto.PhaseTrigger})
				if a.sess.State != session.Recording {
					t.Fatal("unrelated strict shortcut stopped recording")
				}
				binding := "transcribe/0"
				if agent {
					binding = hotkey.AgentFinishID
				}
				a.hotkeyFired(proto.HotkeyEventParams{Binding: binding, Phase: proto.PhaseTrigger})
				a.pump("finished", func() bool { return a.sess.State.Ended() })
				if agent {
					if a.sess.State != session.Failed || a.sess.Result == "" || len(a.pasted()) != 0 {
						t.Fatalf("missing Pi must fail without pasting: %+v", a.sess)
					}
				} else if a.sess.State != session.Done || len(a.pasted()) != 1 {
					t.Fatalf("ordinary finish failed: %+v", a.sess)
				}
			})
		}
	}
}
