package services

import (
	"context"
	"testing"
)

func TestStartAgentUsesTheTaskGivenAtCreation(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths := w.createAttempts("later", 1, "Fix the parser\nand its tests")

	// Aangemaakt zonder te starten; nu pas starten, zonder opdracht mee te geven.
	if err := w.service.StartAgent(ctx, w.root, paths[0]); err != nil {
		t.Fatal(err)
	}
	if len(w.launcher.tasks) != 1 || w.launcher.tasks[0] != "Fix the parser\nand its tests" {
		t.Fatalf("opdrachten = %q, wil de opdracht van het aanmaken", w.launcher.tasks)
	}
	w.launcher.stop(1001)
	w.waitUnlocked(paths[0])

	// De opdracht is gebruikt: een tweede start begint zonder prompt.
	if err := w.service.StartAgent(ctx, w.root, paths[0]); err != nil {
		t.Fatal(err)
	}
	if len(w.launcher.tasks) != 2 || w.launcher.tasks[1] != "" {
		t.Errorf("opdrachten = %q, de tweede start hoort geen opdracht te hebben", w.launcher.tasks)
	}
}

func TestStartAgentInAppUsesTheTaskGivenAtCreation(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths := w.createAttempts("later-app", 1, "Fix the parser\nand its tests")

	if _, err := w.service.StartAgentInApp(ctx, w.root, paths[0]); err != nil {
		t.Fatal(err)
	}
	if got := w.service.workspace.pendingTaskOf(ctx, w.root, agentBranchPrefix+"later-app"); got != "" {
		t.Errorf("de bewaarde opdracht hoort weg te zijn na de start, was %q", got)
	}
}

func TestAgentWithoutTaskStartsWithoutPrompt(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	path, err := w.service.Create(ctx, w.root, "plain", "")
	if err != nil {
		t.Fatal(err)
	}

	if err := w.service.StartAgent(ctx, w.root, path); err != nil {
		t.Fatal(err)
	}
	if len(w.launcher.tasks) != 1 || w.launcher.tasks[0] != "" {
		t.Errorf("opdrachten = %q, wil één start zonder opdracht", w.launcher.tasks)
	}
}
