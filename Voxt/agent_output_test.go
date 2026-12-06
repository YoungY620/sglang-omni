package main

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
	"github.com/sgl-project/sglang-omni/Voxt/internal/piagent"
)

func TestAgentOutput(t *testing.T) {
	a, _, _ := newTestApp(t)
	a.receiveAgentOutput(piagent.Update{TaskID: "one", Phase: "started"})
	if !a.agentVisible {
		t.Fatal("new task did not open output")
	}
	a.hideAgentOutput()
	a.receiveAgentOutput(piagent.Update{TaskID: "one", Phase: "responding", Text: "保留正文"})
	if a.agentVisible || a.agentOutput.Text != "保留正文" {
		t.Fatal("hidden output lost or reopened")
	}
	var copied string
	a.copyText = func(text string) error { copied = text; return nil }
	a.runCommandID("pi-output")
	if !a.agentVisible {
		t.Fatal("palette did not reopen output")
	}
	local := agentOutputLocalUI{}
	state := buildAgentOutputViewState(i18n.NewTranslator("en"), a.agentOutput)
	tt := hudTester(func(c *ui.Context) { agentOutputView(c, state, a, &local, "", false) }, 544, 444)
	frames(tt)
	click(t, tt, "Copy")
	if copied != "保留正文" {
		t.Fatalf("copy=%q", copied)
	}
	click(t, tt, "Close")
	if a.agentVisible {
		t.Fatal("close action did not hide")
	}
	// A new task opens once; late output from the old task is ignored.
	a.receiveAgentOutput(piagent.Update{TaskID: "two", Phase: "started"})
	a.receiveAgentOutput(piagent.Update{TaskID: "one", Phase: "finished", Text: "stale"})
	if !a.agentVisible || a.agentOutput.TaskID != "two" {
		t.Fatal("stale result replaced new task")
	}
	a.closeAgentOutput()
	a.receiveAgentOutput(piagent.Update{TaskID: "three", Phase: "started"})
	a.showAgentOutput()
	if a.agentVisible || a.agentOutput.TaskID != "two" {
		t.Fatal("quit allowed queued output to reopen")
	}
}

func agentOutputFixtures() map[string]piagent.Update {
	out := map[string]piagent.Update{"empty": {}}
	for _, phase := range []string{"started", "tool_execution_start", "tool_execution_end", "auto_retry_start", "finished", "failed", "cancelled", "truncated", "unknown"} {
		out[phase] = piagent.Update{TaskID: "fixture", Phase: phase, Tool: "read"}
	}
	out["tool-failed"] = piagent.Update{TaskID: "fixture", Phase: "tool_execution_end", Tool: "read", ToolFailed: true}
	out["finished"] = piagent.Update{TaskID: "fixture", Phase: "finished", Text: "## 检查完成 / Check complete\n\n已保存结果。The result is ready.\n\n- 第一项 / First item\n- 第二项 / Second item"}
	out["long"] = piagent.Update{TaskID: "fixture", Phase: "finished", Text: strings.Repeat("A complete paragraph. 完整段落。\n\n", 80) + "END OF OUTPUT"}
	return out
}

// Fixtures contain pure display data in both languages, independent of Pi,
// the helper and app storage. The same view renders fixtures and production.
func TestAgentOutputFixtures(t *testing.T) {
	for _, locale := range []string{"en", "zh-Hans"} {
		for name, output := range agentOutputFixtures() {
			t.Run(locale+"/"+name, func(t *testing.T) {
				state := buildAgentOutputViewState(i18n.NewTranslator(locale), output)
				raw, err := json.MarshalIndent(state, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				raw = append(raw, '\n')
				file := filepath.Join("testdata", "agent", locale, name+".json")
				if os.Getenv("VOXTNEW_UPDATE_GOLDEN") == "1" {
					if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(file, raw, 0644); err != nil {
						t.Fatal(err)
					}
				}
				expected, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if string(expected) != string(raw) {
					t.Fatalf("fixture changed: %s", file)
				}
				var fixture agentOutputViewState
				if err := json.Unmarshal(expected, &fixture); err != nil {
					t.Fatal(err)
				}
				for _, size := range []struct {
					width int
					dark  bool
				}{{544, false}, {360, false}, {544, true}} {
					width := size.width
					a, _, _ := newTestApp(t)
					local := agentOutputLocalUI{}
					tt := hudTester(func(c *ui.Context) { agentOutputView(c, fixture, a, &local, "", size.dark) }, width, 444)
					frames(tt)
					if !has(tt, state.Title) || !has(tt, state.Status) {
						t.Fatalf("missing title/status: %q", firstTexts(tt))
					}

					if name == "long" {
						if local.scroll.MaxY <= 0 {
							t.Fatal("long output is not scrollable")
						}
						tt.Scroll(float32(width/2), 220, 0, 300)
						frames(tt)
						if local.scroll.Y <= 0 {
							t.Fatal("scroll input did not move text")
						}
						y := local.scroll.Y
						fixture.Text += "\n\nLater answer"
						frames(tt)
						if local.scroll.Y != y {
							t.Fatal("new output moved the reading position")
						}
					}
					if dir := os.Getenv("VOXTNEW_DEMO_SHOTS"); dir != "" {
						shot := filepath.Join(dir, "agent", locale, name+"-"+fmt.Sprint(width)+"-dark-"+fmt.Sprint(size.dark)+".png")
						if err := os.MkdirAll(filepath.Dir(shot), 0755); err != nil {
							t.Fatal(err)
						}
						f, err := os.Create(shot)
						if err != nil {
							t.Fatal(err)
						}
						err = png.Encode(f, tt.Image())
						closeErr := f.Close()
						if err != nil {
							t.Fatal(err)
						}
						if closeErr != nil {
							t.Fatal(closeErr)
						}
					}
				}
			})
		}
	}
}

func TestAgentOutputWindowClose(t *testing.T) {
	a, _, _ := newTestApp(t)
	a.showAgentOutput()
	e := &mygo.CloseEvent{}
	a.agentOutputClosing(e)
	if !e.DefaultPrevented() || a.agentVisible {
		t.Fatal("ordinary close must hide without destroying the panel")
	}
	a.showAgentOutput()
	a.quitting = true // connectWindowLife's OnBeforeQuit sets this before windows close
	e = &mygo.CloseEvent{}
	a.agentOutputClosing(e)
	if e.DefaultPrevented() {
		t.Fatal("Pi output vetoed application quit")
	}
}
