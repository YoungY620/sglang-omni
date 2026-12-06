package piagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// outputFixture runs inside TestMain's child process, using the actual JSON
// framing and process-exit path. An agent_end is deliberately not settlement.
func outputFixture(text string, enc *json.Encoder) bool {
	if !strings.HasPrefix(text, "output:") {
		return false
	}
	scenario := strings.TrimPrefix(text, "output:")
	emit := func(v any) {
		if err := enc.Encode(v); err != nil {
			os.Exit(2)
		}
	}
	assistant := func(body, reason string) {
		emit(map[string]any{"type": "message_end", "message": map[string]any{"role": "assistant", "stopReason": reason, "content": []map[string]string{
			{"type": "thinking", "thinking": "private reasoning"}, {"type": "text", "text": body}, {"type": "toolCall", "name": "bash", "arguments": "private args"},
		}}})
	}
	emit(map[string]any{"type": "message_end", "message": map[string]any{"role": "user", "content": "private user text"}})
	if scenario == "empty" {
		assistant("", "toolUse")
	} else {
		assistant("准备检查。", "toolUse")
	}
	emit(map[string]any{"type": "tool_execution_start", "toolName": "read"})
	emit(map[string]any{"type": "tool_execution_end", "toolName": "read", "isError": true, "result": "private result"})
	if scenario == "retry" {
		assistant("", "error")
		emit(map[string]any{"type": "agent_end"})
		emit(map[string]any{"type": "auto_retry_start"})
		emit(map[string]any{"type": "auto_retry_end", "success": true})
	}
	body, reason := "检查完成。\u2028第二行", "stop"
	switch scenario {
	case "length", "error", "aborted", "deferred":
		reason = scenario
	case "long":
		body = strings.Repeat("完整输出\u2028", 20000)
	case "empty":
		body = ""
	}
	assistant(body, reason)
	// Duplicate snapshots and preview deltas must never be appended to output.
	emit(map[string]any{"type": "message_update", "assistantMessageEvent": map[string]string{"type": "text_delta", "delta": "private preview"}})
	emit(map[string]any{"type": "agent_end", "messages": []map[string]string{{"role": "assistant", "text": body}}})
	if scenario == "protocol" {
		os.Stdout.WriteString("invalid JSON\n")
	}
	if scenario != "missing" {
		emit(map[string]any{"type": "agent_settled", "aborted": scenario == "aborted"})
	}
	if scenario == "exit" {
		os.Exit(1)
	}
	return true
}

func TestOutputEvents(t *testing.T) {
	for _, tc := range []struct{ scenario, phase string }{
		{"normal", "finished"}, {"retry", "finished"}, {"length", "truncated"}, {"error", "failed"}, {"aborted", "cancelled"},
		{"deferred", "unknown"}, {"missing", "unknown"}, {"protocol", "unknown"}, {"exit", "failed"}, {"long", "finished"}, {"empty", "finished"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			dir := t.TempDir()
			var updates []Update // read only after the child's done channel closes
			c := New(Config{Executable: os.Args[0], WorkDir: dir, LogDir: dir, Update: func(u Update) { updates = append(updates, u) }})
			t.Cleanup(c.Close)
			if err := c.Submit("output-task", "output:"+tc.scenario); err != nil {
				t.Fatal(err)
			}
			c.mu.Lock()
			done := c.done
			c.mu.Unlock()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("child did not exit")
			}
			last := updates[len(updates)-1]
			want := "准备检查。\n\n检查完成。\u2028第二行"
			if tc.scenario == "long" {
				want = "准备检查。\n\n" + strings.Repeat("完整输出\u2028", 20000)
			}
			if tc.scenario == "empty" {
				want = ""
			}
			if last.Phase != tc.phase || last.Text != want {
				t.Fatalf("phase=%s text bytes=%d, want phase=%s bytes=%d", last.Phase, len(last.Text), tc.phase, len(want))
			}
			if updates[0].Phase != "started" {
				t.Fatal("missing start")
			}
			tool := false
			for _, u := range updates {
				if u.TaskID != "output-task" || strings.Contains(u.Text, "private") {
					t.Fatalf("wrong public update: %+v", u)
				}
				if u.Phase == "tool_execution_start" && u.Tool == "read" {
					tool = true
				}
			}
			if !tool {
				t.Fatal("missing tool progress")
			}
			data, err := os.ReadFile(filepath.Join(dir, "output-task.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), `"event":"received"`) || strings.Contains(string(data), "准备") || strings.Contains(string(data), "private") {
				t.Fatal("receipt or metadata privacy broken")
			}
		})
	}
}
