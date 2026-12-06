package piagent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run manually with VOXTNEW_PI_LIVE=1. This uses the user's configured Pi
// model and proves a real tool wrote the requested file in a scratch folder.
func TestLivePiTask(t *testing.T) {
	if os.Getenv("VOXTNEW_PI_LIVE") != "1" {
		t.Skip("set VOXTNEW_PI_LIVE=1 to run a real Pi task")
	}
	dir := t.TempDir()
	c := New(Config{Model: os.Getenv("VOXTNEW_PI_MODEL"), WorkDir: dir, LogDir: filepath.Join(dir, "logs"), Log: func(level, message string) { t.Log(level, message) }})
	t.Cleanup(c.Close)
	if err := c.Submit("voice-smoke", "Use your write tool to create a file named voice-handoff.txt in the current working directory. Its entire content must be VOXT_PI_OK followed by a newline. Do not modify any other file. Then stop."); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	done := c.done
	c.mu.Unlock()
	select {
	case <-done:
	case <-time.After(2 * time.Minute):
		t.Fatal("real Pi task timed out")
	}
	data, err := os.ReadFile(filepath.Join(dir, "voice-handoff.txt"))
	if err != nil || string(data) != "VOXT_PI_OK\n" {
		t.Fatalf("actual task artifact missing or incorrect: %v", err)
	}
	log, err := os.ReadFile(filepath.Join(dir, "logs", "voice-smoke.jsonl"))
	if err != nil || !strings.Contains(string(log), `"event":"received"`) || !strings.Contains(string(log), `"event":"finished"`) {
		t.Fatalf("actual task lifecycle was not confirmed: %v", err)
	}
	t.Log("Verified actual file content VOXT_PI_OK and received/finished JSON events")
}
