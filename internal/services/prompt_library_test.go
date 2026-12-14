package services

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

func withPrompts(q *queueEnv) (*PromptService, *settings.Store) {
	q.t.Helper()

	store := settings.NewStore(filepath.Join(q.t.TempDir(), "settings.json"))

	return NewPromptService(q.workspace, store, q.service), store
}

func TestPromptTaskIsKeptPerAttemptWithoutSecrets(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	_, store := withPrompts(q)
	task := "Add a test, see https://user:hunter2secret@example.com/spec first"
	if _, err := q.service.CreateAgents(context.Background(), q.root, NewAgents{Name: "fix", Attempts: 2, Task: task}); err != nil {
		t.Fatal(err)
	}

	records, err := store.PromptRecords(q.root)
	if err != nil || len(records) != 2 {
		t.Fatalf("opdrachten = %+v, %v", records, err)
	}
	for i, r := range records {
		if r.Branch != agentBranchPrefix+"fix-"+strconv.Itoa(i+1) || strings.Contains(r.Task, "hunter2secret") || r.Task == "" {
			t.Errorf("opdracht %d = %+v", i, r)
		}
	}
}

func TestPromptRecordTaskCapsLengthAndCount(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	prompts, store := withPrompts(q)
	branches := make([]string, MaxPromptRecords+1)
	for i := range branches {
		branches[i] = "agent/b" + strconv.Itoa(i)
	}
	prompts.recordTask(context.Background(), q.root, strings.Repeat("a", MaxPromptText+50), branches)
	// Een branch die terugkomt, vervangt zijn oude regel.
	prompts.recordTask(context.Background(), q.root, "Again", branches[len(branches)-1:])

	records, err := store.PromptRecords(q.root)
	if err != nil || len(records) != MaxPromptRecords {
		t.Fatalf("aantal = %d, %v", len(records), err)
	}
	if first := records[0]; first.Branch != "agent/b1" || len([]rune(first.Task)) > MaxPromptText+1 {
		t.Errorf("oudste = %s met %d tekens", first.Branch, len([]rune(first.Task)))
	}
	if last := records[len(records)-1]; last.Task != "Again" {
		t.Errorf("nieuwste = %+v", last)
	}
}
