package hotkey

import (
	"github.com/sgl-project/sglang-omni/Voxt/internal/helper/proto"
	"slices"
)

const AgentFinishID = "agent-finish"

func agentFinishPlan(p Plan) Plan {
	chord, _ := Parse("RightCommand")
	p.Bindings = slices.DeleteFunc(p.Bindings, func(b proto.HotkeyBinding) bool {
		return b.Key == nil && len(b.Modifiers) == 1 && b.Modifiers[proto.ModCommand] == proto.SideRight
	})
	p.Bindings = append(p.Bindings, binding(AgentFinishID, chord, proto.BehaviorTap))
	return p
}
