package services

import (
	"path/filepath"
	"sync"
	"testing"
)

func TestSessionStartGivesTheModelWithoutChangingTheState(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var models []string
	hooks := NewAgentHooks(filepath.Join(t.TempDir(), "hooks"), func(string, PromptState) { t.Error("SessionStart zet geen stand") })
	hooks.onSession = func(terminal, model string) {
		mu.Lock()
		defer mu.Unlock()

		models = append(models, terminal+"="+model)
	}
	t.Cleanup(hooks.Close)

	file, err := hooks.Prepare("terminal-1")
	if err != nil {
		t.Fatal(err)
	}
	if code := postHook(t, hookFile(t, file)["SessionStart"], `{"hook_event_name":"SessionStart","source":"startup","model":"claude-opus-4"}`); code != 200 {
		t.Fatalf("HTTP %d", code)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(models) != 1 || models[0] != "terminal-1=claude-opus-4" {
		t.Errorf("modellen = %v", models)
	}
}
