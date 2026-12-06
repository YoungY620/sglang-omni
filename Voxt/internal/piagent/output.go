package piagent

import (
	"encoding/json"
	"strings"
)

// Update is the task's public output snapshot. Text contains completed
// assistant text blocks only, never reasoning, tool arguments or tool results.
// Terminal phases are published only after the Pi process exits.
type Update struct {
	TaskID, Phase, Tool, Text string
	ToolFailed                bool
}

func assistantText(content json.RawMessage) (string, error) {
	if len(content) == 0 {
		return "", nil
	}
	var blocks []struct{ Type, Text string }
	if err := json.Unmarshal(content, &blocks); err != nil {
		return "", err
	}
	var text strings.Builder
	for _, block := range blocks {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	if strings.TrimSpace(text.String()) == "" {
		return "", nil
	}
	return text.String(), nil
}
