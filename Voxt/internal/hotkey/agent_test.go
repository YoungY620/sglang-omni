package hotkey

import (
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/helper/proto"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
)

func TestAgentFinishOnlyWhileRecording(t *testing.T) {
	e := proto.HotkeyEventParams{Binding: AgentFinishID, Phase: proto.PhaseTrigger}
	for _, phase := range []Phase{Idle, Recording, Busy, Composing} {
		got := Route(e, phase, "", Translate, false)
		if (got.Action == StopAgent) != (phase == Recording) {
			t.Fatalf("phase %v: %+v", phase, got)
		}
	}
	for _, phase := range []string{proto.PhaseDown, proto.PhaseUp} {
		e.Phase = phase
		if Route(e, Recording, "", "", false).Action != None {
			t.Fatal("not a standalone tap")
		}
	}
	f := settings.Defaults().Features
	p := Build(f, append(append([]string{}, Features...), AgentFinishID))
	n := 0
	for _, b := range p.Bindings {
		if b.Key == nil && len(b.Modifiers) == 1 && b.Modifiers[proto.ModCommand] == proto.SideRight {
			n++
			if b.ID != AgentFinishID {
				t.Fatal("note binding won during recording")
			}
		}
	}
	if n != 1 {
		t.Fatalf("right Command bound %d times", n)
	}
	for _, b := range Build(f, Features).Bindings {
		if b.ID == AgentFinishID {
			t.Fatal("agent finish bound while idle")
		}
	}
}
