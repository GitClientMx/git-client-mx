package mcp

import (
	"strings"

	"context"
	"git-client-mx/internal/settings"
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

// De proefaanroep voor een plan geeft wat de tool zou vragen zonder iets te doen; een stap die van een eerdere afhangt is "zacht", een
// groep die uit staat weigert, en de uitvoering vraagt het plan in plaats van het venster van het endpoint.
func TestPreviewAndPerformForAssistant(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	ctx := context.Background()
	actions := settings.MCPActions{Stage: true, Commit: true}

	if _, problem := r.tools.PreviewForAssistant(ctx, r.dir, "commit", []byte(`{"message":"x"}`), actions); problem == nil || !problem.Soft {
		t.Fatalf("commit without staged files: %+v, want a soft problem", problem)
	}
	if _, problem := r.tools.PreviewForAssistant(ctx, r.dir, "commit", []byte(`{"message":"x"}`), settings.MCPActions{}); problem == nil || problem.Soft {
		t.Fatalf("commit with its group off: %+v, want a hard problem", problem)
	}

	r.git("add", "a.txt")
	headBefore := r.git("rev-parse", "HEAD")
	request, problem := r.tools.PreviewForAssistant(ctx, r.dir, "commit", []byte(`{"message":"Voorbeeld"}`), actions)
	if problem != nil || !strings.Contains(request.Title, "Commit") || len(r.app.asked) != 0 || r.git("rev-parse", "HEAD") != headBefore {
		t.Fatalf("preview: %+v, problem %+v, asked %d", request, problem, len(r.app.asked))
	}

	var asked ConfirmRequest
	text, failed := r.tools.PerformForAssistant(ctx, r.dir, "commit", []byte(`{"message":"Voorbeeld"}`), actions, func(_ context.Context, q ConfirmRequest) (bool, error) {
		asked = q
		return true, nil
	})
	if failed || asked.Title != request.Title || len(r.app.asked) != 0 || r.git("log", "-1", "--format=%s") != "Voorbeeld" {
		t.Errorf("perform: failed %v, %q, asked %+v, endpoint asked %d", failed, text, asked, len(r.app.asked))
	}
}
