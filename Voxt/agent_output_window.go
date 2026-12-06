package main

import (
	"github.com/egoist/mygo"
	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
	"github.com/sgl-project/sglang-omni/Voxt/internal/piagent"
)

type agentOutputWindow struct {
	win   *mygo.Window
	shown bool
	local agentOutputLocalUI
}

func (a *app) receiveAgentOutput(update piagent.Update) {
	if a.agentClosed || a.quitting {
		return
	}
	if update.Phase == "started" {
		a.agentVisible = true
		a.agentWindow.local = agentOutputLocalUI{}
	} else if update.TaskID != a.agentOutput.TaskID {
		return
	}
	a.agentOutput = update
	a.syncAgentOutput()
}

func (a *app) showAgentOutput() {
	if a.agentClosed || a.quitting {
		return
	}
	a.agentVisible = true
	a.syncAgentOutput()
}

func (a *app) hideAgentOutput() {
	a.agentVisible = false
	a.syncAgentOutput()
}

func (a *app) copyAgentOutput() { a.copyRecent(a.agentOutput.Text, false) }

func (a *app) syncAgentOutput() {
	w := &a.agentWindow
	if !a.overlayNative() {
		return
	}
	if !a.agentVisible {
		if w.win != nil && w.shown {
			w.win.Hide()
			w.shown = false
		}
		return
	}
	if w.win == nil {
		content := agentOutputContent(func() agentOutputViewState {
			return buildAgentOutputViewState(i18n.CurrentTranslator(), a.agentOutput)
		}, a, &w.local, func() meetingOverlayFaceStyle {
			return meetingOverlayFaceStyle{palette: a.prefs.Appearance.Palette, dark: a.prefs.Overlay.Dark}
		})
		opts := floatingWindowOptions(i18n.T("Pi output"), 544, 444, content)
		opts.HoverWhileInactive = true
		w.win = mygo.NewWindow(opts)
		w.win.SetMovable(true)
		w.win.OnClose(a.agentOutputClosing)
	}
	w.win.Invalidate()
	if !w.shown {
		area := a.overlayArea()
		width, height := min(544, area.Width), min(444, area.Height)
		frame := mygo.Rectangle{X: area.X + area.Width - width, Y: area.Y + area.Height - height, Width: width, Height: height}
		w.win.SetContentBounds(frame)
		showFloating(w.win, frame.X, frame.Y)
		w.shown = true
	}
}

func (a *app) closeAgentOutput() {
	a.agentClosed = true // queued worker notifications cannot recreate the window
	if a.agentWindow.win != nil {
		a.agentWindow.win.Destroy()
		a.agentWindow.win = nil
	}
	a.agentWindow.shown, a.agentVisible = false, false
}

// App.Quit closes every window after OnBeforeQuit sets quitting. Only an
// ordinary window close hides this panel; it must not veto application quit.
func (a *app) agentOutputClosing(e *mygo.CloseEvent) {
	if !a.quitting {
		e.PreventDefault()
		a.hideAgentOutput()
	}
}
