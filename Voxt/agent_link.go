package main

import (
	"os"
	"path/filepath"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/core"
	"github.com/sgl-project/sglang-omni/Voxt/internal/piagent"
)

type agentState struct {
	piAgent                   *piagent.Client
	agentOutput               piagent.Update
	agentWindow               agentOutputWindow
	agentVisible, agentClosed bool
}

func (a *app) openAgent() {
	if a.piAgent != nil {
		return
	}
	dir := a.lib.store.Dir()
	work := os.Getenv("VOXTNEW_PI_WORKDIR")
	if work == "" {
		work = filepath.Join(dir, "pi-workspace")
	}
	a.piAgent = piagent.New(piagent.Config{
		Executable: os.Getenv("VOXTNEW_PI_EXECUTABLE"), Model: os.Getenv("VOXTNEW_PI_MODEL"), WorkDir: work, LogDir: filepath.Join(dir, "pi-tasks"),
		Update: func(update piagent.Update) { a.post(func() { a.receiveAgentOutput(update) }) },
		Log: func(level, message string) {
			a.logs.Append(core.LogEntry{Time: time.Now(), Level: core.Severity(level), Source: "pi", Message: message})
		},
	})
}
