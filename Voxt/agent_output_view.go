package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/sgl-project/sglang-omni/Voxt/internal/overlay/layout"
)

type agentOutputActions interface {
	copyAgentOutput()
	hideAgentOutput()
}
type agentOutputLocalUI struct {
	markdown markdown.Options
	scroll   ui.ScrollState
}

func agentOutputContent(state func() agentOutputViewState, actions agentOutputActions, local *agentOutputLocalUI, style func() meetingOverlayFaceStyle) mygo.Content {
	return hudContent(func(c *ui.Context) {
		face := style()
		agentOutputView(c, state(), actions, local, face.palette, face.dark)
	})
}

func agentOutputView(c *ui.Context, state agentOutputViewState, actions agentOutputActions, local *agentOutputLocalUI, palette string, dark bool) {
	c.SetTheme(overlayTheme(palette, dark))
	defer c.Root().Background(ui.Transparent)
	ui.Box(c.Key("agent-output")).Fill().Padding(layout.Pad).Children(func() {
		faceStyle(c, ui.Column(c.Key("agent-face")), 16, 1).Fill().Padding(18).Gap(12).Children(func() {
			ui.Row(c.Key("agent-title")).FillWidth().AlignItems(ui.Center).DragWindow().Children(func() {
				ui.Text(c, state.Title).Bold().FontSize(18).Grow(1)
				ghostButton(c.Key("agent-close"), state.CloseLabel).OnClick(actions.hideAgentOutput)
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				if state.Busy {
					ui.Spinner(c).Size(14, 14).Shrink(0)
				}
				caption(c, state.Status)
			})
			ui.Scroll(c.Key("agent-body")).FillWidth().Grow(1).MinHeight(0).TrackScroll(&local.scroll).Children(func() {
				if state.Text == "" {
					caption(c, state.Empty)
				} else {
					markdown.View(c, state.Text, &local.markdown)
				}
			})
			ui.Row(c).FillWidth().Children(func() {
				ui.Spacer(c)
				primaryButton(c.Key("agent-copy"), state.CopyLabel).Disabled(state.Text == "").OnClick(actions.copyAgentOutput)
			})
		})
	})
}
