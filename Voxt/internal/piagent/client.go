// Package piagent submits voice results to Pi and reads its JSONL event stream.
// Each task owns a process and a fresh session, independent of the recording.
package piagent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Config struct {
	Executable, Model, WorkDir, LogDir string
	// Log receives metadata only; command text and tool output stay in Pi's
	// own session files, not the application's diagnostic log.
	Log func(level, message string)
	// Update runs on the reader goroutine. It must not wait for the UI.
	Update func(Update)
}

type Client struct {
	cfg    Config
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	closed bool
}

func New(cfg Config) *Client { return &Client{cfg: cfg} }

// Submit returns once the child starts. Input is streamed by os/exec without
// blocking the caller; receipt and completion are separate logged events.
func (c *Client) Submit(id, text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("Pi is shutting down")
	}
	if c.cancel != nil {
		return errors.New("Pi is busy; wait for its current task")
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("empty Pi instruction")
	}
	// Session IDs become file names; reject paths supplied by other callers.
	if id == "" || filepath.Base(id) != id || id == "." || id == ".." {
		return errors.New("invalid Pi task ID")
	}
	bin, err := executable(c.cfg.Executable)
	if err != nil {
		return err
	}
	for _, dir := range []string{c.cfg.WorkDir, c.cfg.LogDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(filepath.Join(c.cfg.LogDir, id+".jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	args := []string{"--print", "--mode", "json", "--session-dir", filepath.Join(c.cfg.LogDir, "sessions"), "--no-approve"}
	if c.cfg.Model != "" {
		args = append(args, "--model", c.cfg.Model)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.Env = c.cfg.WorkDir, environment()
	cmd.Stdin = strings.NewReader(text)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// Stop the owned group, including a tool command that inherited pipes.
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	// Pi persists conversation text in its normal session format. Diagnostic
	// stderr is not copied because extensions may print credentials or content.
	cmd.Stderr = io.Discard
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		f.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		cancel()
		out.Close()
		f.Close()
		return err
	}
	c.cancel, c.done = cancel, make(chan struct{})
	go c.consume(id, cmd, out, f, cancel)
	return nil
}

type record struct {
	Type       string `json:"type"`
	ToolName   string `json:"toolName"`
	ToolCallID string `json:"toolCallId"`
	IsError    bool   `json:"isError"`
	Aborted    bool   `json:"aborted"`
	Message    struct {
		Role, StopReason string
		Content          json.RawMessage
	} `json:"message"`
}

func (c *Client) consume(id string, cmd *exec.Cmd, out io.ReadCloser, f *os.File, cancel context.CancelFunc) {
	defer func() {
		cancel()
		out.Close()
		f.Close()
		c.mu.Lock()
		c.cancel = nil
		close(c.done)
		c.mu.Unlock()
	}()
	enc := json.NewEncoder(f)
	write := func(event string, r record) bool {
		line := map[string]any{"time": time.Now().UTC().Format(time.RFC3339Nano), "task_id": id, "event": event}
		if r.ToolName != "" {
			line["tool"], line["tool_call_id"], line["is_error"] = r.ToolName, r.ToolCallID, r.IsError
		}
		if err := enc.Encode(line); err != nil {
			c.log("error", "Pi task %s: log write failed; stopping task", id)
			cancel()
			return false
		}
		c.log("info", "Pi task %s: %s %s", id, event, r.ToolName)
		return true
	}
	state := Update{TaskID: id, Phase: "started"}
	notify := func(phase, tool string) {
		state.Phase, state.Tool = phase, tool
		if c.cfg.Update != nil {
			c.cfg.Update(state)
		}
	}
	write("started", record{})
	notify("started", "")
	reader := bufio.NewReader(out)
	lastStop, settled, aborted, received, broken := "", false, false, false, false
	for {
		// ReadString splits only on LF, as required by Pi's protocol. Events
		// may contain long messages, so bufio.Scanner's default limit is unsuitable.
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			var r record
			if json.Unmarshal([]byte(line), &r) != nil {
				write("protocol_error", record{})
				broken = true
				cancel()
				break
			}
			switch r.Type {
			case "agent_start", "tool_execution_start", "tool_execution_end", "auto_retry_start", "auto_retry_end":
				write(r.Type, r)
				state.ToolFailed = r.Type == "tool_execution_end" && r.IsError
				notify(r.Type, r.ToolName)
			case "message_end":
				if r.Message.Role == "user" && !received {
					received = true
					write("received", r)
				}
				if r.Message.Role == "assistant" {
					lastStop = r.Message.StopReason
					text, decodeErr := assistantText(r.Message.Content)
					if decodeErr != nil {
						broken = true
						cancel()
					} else if text != "" {
						if state.Text != "" {
							state.Text += "\n\n"
						}
						state.Text += text
						notify("responding", "")
					}
				}
			case "agent_settled":
				settled, aborted = true, r.Aborted
			}
		}
		if err != nil {
			if err != io.EOF {
				broken = true
				cancel()
			}
			break
		}
	}
	err := cmd.Wait()
	terminal := "unknown"
	if settled && !broken {
		switch {
		case aborted || lastStop == "aborted":
			terminal = "cancelled"
		case lastStop == "error" || err != nil:
			terminal = "failed"
		case lastStop == "length":
			terminal = "truncated"
		case lastStop == "stop":
			terminal = "finished"
		}
	}
	write(terminal, record{})
	notify(terminal, "")
}

func (c *Client) log(level, format string, args ...any) {
	if c.cfg.Log != nil {
		c.cfg.Log(level, fmt.Sprintf(format, args...))
	}
}

// Close stops the app-owned task and waits until its final log is written.
func (c *Client) Close() {
	c.mu.Lock()
	c.closed = true
	stop, done := c.cancel, c.done
	if stop != nil {
		stop()
	}
	c.mu.Unlock()
	if done != nil {
		<-done
	}
}

func executable(want string) (string, error) {
	if want != "" {
		return exec.LookPath(want)
	}
	if p, err := exec.LookPath("pi"); err == nil {
		return p, nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		if p, err := exec.LookPath(filepath.Join(home, "bin", "pi")); err == nil {
			return p, nil
		}
	}
	return "", errors.New("Pi executable not found; set VOXTNEW_PI_EXECUTABLE")
}

func environment() []string {
	var out []string
	// Only process startup, locale, proxy and Pi configuration reach the agent.
	// Voxt/provider credentials and orchestration variables are not forwarded.
	for _, key := range []string{"HOME", "PATH", "TMPDIR", "LANG", "LC_ALL", "SHELL", "HTTPS_PROXY", "HTTP_PROXY", "ALL_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "all_proxy", "no_proxy", "PI_CODING_AGENT_DIR"} {
		if value, ok := os.LookupEnv(key); ok {
			out = append(out, key+"="+value)
		}
	}
	return out
}
