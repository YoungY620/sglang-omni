package piagent

import (
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The real test executable speaks RPC, so tests exercise process ownership,
// framing, submission, errors and log files without a model or shell script.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "--print" {
		wait := func() { signals := make(chan os.Signal, 1); signal.Notify(signals, os.Interrupt); <-signals }
		if filepath.Base(os.Args[0]) == "unread-pi" {
			wait()
			os.Exit(0)
		}
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			os.Exit(2)
		}
		text := string(data)
		enc := json.NewEncoder(os.Stdout)
		if outputFixture(text, enc) {
			os.Exit(0)
		}
		if text == "crash" {
			os.Exit(1)
		}
		enc.Encode(map[string]any{"type": "session", "id": "fake-session"})
		enc.Encode(map[string]any{"type": "agent_start"})
		enc.Encode(map[string]any{"type": "message_end", "message": map[string]string{"role": "user"}})
		if text == "hold" {
			wait()
			os.Exit(0)
		}
		if text == "reject" {
			enc.Encode(map[string]any{"type": "message_end", "message": map[string]string{"role": "assistant", "stopReason": "error"}})
		} else {
			enc.Encode(map[string]any{"type": "message_update", "secret": strings.Repeat("private\u2028", 20000)})
			enc.Encode(map[string]any{"type": "tool_execution_end", "toolName": "write", "toolCallId": "tool-1", "isError": false, "result": "private tool output"})
			enc.Encode(map[string]any{"type": "message_end", "message": map[string]string{"role": "assistant", "stopReason": "stop"}})
		}
		enc.Encode(map[string]any{"type": "agent_end"})
		enc.Encode(map[string]any{"type": "agent_settled", "aborted": false})
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestJSONSubmission(t *testing.T) {
	for _, tc := range []struct{ message, terminal string }{{"work", "finished"}, {"reject", "failed"}, {"crash", "unknown"}} {
		t.Run(tc.message, func(t *testing.T) {
			dir := t.TempDir()
			c := New(Config{Executable: os.Args[0], WorkDir: dir, LogDir: dir})
			t.Cleanup(c.Close)
			if err := c.Submit("task", tc.message); err != nil {
				t.Fatal(err)
			}
			c.mu.Lock()
			done := c.done
			c.mu.Unlock()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("Pi did not finish")
			}
			data, err := os.ReadFile(filepath.Join(dir, "task.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			var last map[string]any
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				if err := json.Unmarshal([]byte(line), &last); err != nil {
					t.Fatal(err)
				}
				if last["task_id"] != "task" {
					t.Fatalf("unassociated event %s", line)
				}
			}
			if last["event"] != tc.terminal || strings.Contains(string(data), "private") {
				t.Fatalf("unexpected task log: %s", data)
			}
			if info, _ := os.Stat(filepath.Join(dir, "task.jsonl")); info.Mode().Perm() != 0o600 {
				t.Fatal("task log permissions")
			}
		})
	}
}

func TestBusyAndClose(t *testing.T) {
	dir := t.TempDir()
	c := New(Config{Executable: os.Args[0], WorkDir: dir, LogDir: dir})
	t.Cleanup(c.Close)
	if err := c.Submit("one", "hold"); err != nil {
		t.Fatal(err)
	}
	if err := c.Submit("two", "work"); err == nil {
		t.Fatal("two simultaneous tasks")
	}
	c.Close()
	if err := c.Submit("three", "work"); err == nil {
		t.Fatal("submitted after close")
	}
}

func TestEnvironmentDoesNotForwardCredentials(t *testing.T) {
	t.Setenv("GH_TOKEN", "private-token")
	t.Setenv("OPENAI_API_KEY", "private-key")
	for _, v := range environment() {
		if strings.HasPrefix(v, "GH_TOKEN=") || strings.HasPrefix(v, "OPENAI_API_KEY=") {
			t.Fatal("unrelated credentials forwarded")
		}
	}
}

func TestCloseCancelsBlockedInput(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "unread-pi")
	if err := os.Symlink(os.Args[0], bin); err != nil {
		t.Fatal(err)
	}
	c := New(Config{Executable: bin, WorkDir: dir, LogDir: dir})
	t.Cleanup(c.Close)
	submitted := make(chan error, 1)
	go func() { submitted <- c.Submit("blocked", strings.Repeat("x", 2<<20)) }()
	select {
	case err := <-submitted:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("submission blocked on stdin")
	}
	closed := make(chan struct{})
	go func() { c.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("close blocked on stdin")
	}
}
