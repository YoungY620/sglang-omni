package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
)

// Run manually with VOXTNEW_PI_LIVE=1 and an authenticated Pi model.
// Exercise the production client -> post queue -> projection -> view -> copy
// path with a real tool artifact. It never records audio or pastes into an app.
func TestAgentOutputLive(t *testing.T) {
	if os.Getenv("VOXTNEW_PI_LIVE") != "1" {
		t.Skip("set VOXTNEW_PI_LIVE=1 for the real Pi output smoke")
	}
	dir := t.TempDir()
	t.Setenv("VOXTNEW_PI_WORKDIR", dir)
	a, _, _ := newTestApp(t)
	queue := make(chan func(), 4096)
	a.postQueue = func(fn func()) { queue <- fn }
	a.openAgent()
	if err := a.piAgent.Submit("output-smoke", "Use the write tool to create agent-output.txt in the current working directory, with the exact content VOXT_OUTPUT_OK followed by a newline. Do not change any other file. Then reply with exactly VOXT_OUTPUT_OK."); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Minute)
	for a.agentOutput.Phase != "finished" {
		select {
		case fn := <-queue:
			fn()
			switch a.agentOutput.Phase {
			case "failed", "unknown", "cancelled", "truncated":
				t.Fatalf("real Pi result: %+v", a.agentOutput)
			}
		case <-deadline:
			t.Fatal("real Pi output timed out")
		}
	}
	if !a.agentVisible || !strings.Contains(a.agentOutput.Text, "VOXT_OUTPUT_OK") {
		t.Fatal("real reply did not reach visible app projection")
	}
	data, err := os.ReadFile(filepath.Join(dir, "agent-output.txt"))
	if err != nil || string(data) != "VOXT_OUTPUT_OK\n" {
		t.Fatalf("real write artifact: %q, %v", data, err)
	}
	state := buildAgentOutputViewState(i18n.NewTranslator("en"), a.agentOutput)
	local := agentOutputLocalUI{}
	tt := hudTester(func(c *ui.Context) { agentOutputView(c, state, a, &local, "", false) }, 544, 444)
	frames(tt)
	if !has(tt, "VOXT_OUTPUT_OK") {
		t.Fatalf("real reply missing from rendered output: %q", tt.Texts())
	}
	var copied string
	a.copyText = func(text string) error { copied = text; return nil }
	click(t, tt, "Copy")
	if copied != a.agentOutput.Text {
		t.Fatal("copy differs from real assistant text")
	}
	t.Log("Real Pi wrote VOXT_OUTPUT_OK, settled, rendered its reply and copied the complete public output")
}
