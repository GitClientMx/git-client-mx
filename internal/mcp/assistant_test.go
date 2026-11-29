package mcp

import (
	"context"
	"slices"
	"testing"
)

// De assistent in de app krijgt alleen leestools, en zonder de tools die over de GUI of een agent-worktree gaan. Alles
// wat een actie is, komt er niet door, ook niet als Claude de naam verzint.
func TestForAssistantOffersOnlyReadTools(t *testing.T) {
	tools := NewTools(&fakeApp{}, Services{})
	offered := tools.ForAssistant()

	names := make([]string, 0, len(offered))
	for _, tool := range offered {
		names = append(names, tool.Name)
		if !tool.ReadOnly {
			t.Errorf("%s is offered but not read-only", tool.Name)
		}
	}

	for _, want := range []string{"get_status", "get_log", "predict_merge", "get_reflog"} {
		if !slices.Contains(names, want) {
			t.Errorf("%s is missing from the tools for the assistant", want)
		}
	}
	for name := range notForAssistant {
		if slices.Contains(names, name) {
			t.Errorf("%s must not be offered to the assistant", name)
		}
	}

	for _, name := range []string{"commit", "push", "stage_files", "get_state", "no_such_tool"} {
		text, isError := tools.CallForAssistant(context.Background(), t.TempDir(), name, []byte(`{}`))
		if !isError {
			t.Errorf("%s ran for the assistant: %q", name, text)
		}
	}
}
