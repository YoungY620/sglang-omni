package main

import (
	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
	"github.com/sgl-project/sglang-omni/Voxt/internal/piagent"
)

// agentOutputViewState contains only display data. Pi owns the task state.
type agentOutputViewState struct {
	Title, Status, Text, Empty, CopyLabel, CloseLabel string
	Busy                                              bool
}

func buildAgentOutputViewState(translator *i18n.Translator, output piagent.Update) agentOutputViewState {
	s := agentOutputViewState{Title: translator.T("Pi output"), Text: output.Text, CopyLabel: translator.T("Copy"), CloseLabel: translator.T("Close")}
	s.Empty = translator.T("No text output yet.")
	switch output.Phase {
	case "":
		s.Status = translator.T("No Pi task yet")
		s.Empty = translator.T("During recording, press Right Command to send the result to Pi.")
	case "finished":
		s.Status = translator.T("Run ended")
	case "failed":
		s.Status = translator.T("Pi failed. See Logs for task details.")
	case "cancelled":
		s.Status = translator.T("Pi was cancelled")
	case "truncated":
		s.Status = translator.T("Pi output was cut short")
	case "unknown":
		s.Status = translator.T("Result not confirmed. See Logs for task details.")
	default:
		s.Busy = true
		switch output.Phase {
		case "tool_execution_start":
			s.Status = translator.T("Running tool: %s", output.Tool)
		case "tool_execution_end":
			s.Status = translator.T("Tool ended: %s", output.Tool)
			if output.ToolFailed {
				s.Status = translator.T("Tool failed: %s", output.Tool)
			}
		case "auto_retry_start":
			s.Status = translator.T("Pi is retrying")
		default:
			s.Status = translator.T("Pi is working")
		}
	}
	return s
}
