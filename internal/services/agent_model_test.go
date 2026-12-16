package services

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestAgentStartsOnTheModelChosenAtCreation(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "quick", Attempts: 2, Task: "Fix the parser", Model: "sonnet"})
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range paths {
		if err := w.service.StartTask(ctx, w.root, path, "Fix the parser"); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(w.launcher.models, []string{"sonnet", "sonnet"}) {
		t.Fatalf("modellen = %q, wil sonnet voor elke poging", w.launcher.models)
	}

	// Anders dan de opdracht blijft het model staan: een tweede start draait op hetzelfde model.
	w.launcher.stop(1001)
	w.waitUnlocked(paths[0])
	if err := w.service.StartAgent(ctx, w.root, paths[0]); err != nil {
		t.Fatal(err)
	}
	if got := w.launcher.models[2]; got != "sonnet" {
		t.Errorf("model bij de tweede start = %q, wil sonnet", got)
	}
}

func TestAgentInAppStartsOnTheModelChosenAtCreation(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "deep", Attempts: 1, Task: "Fix the parser", Model: "opus"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := w.service.StartTaskInApp(ctx, w.root, paths[0], "Fix the parser"); err != nil {
		t.Fatal(err)
	}
	if got := w.consoles.last(t).model; got != "opus" {
		t.Errorf("model = %q, wil opus", got)
	}
}

func TestAgentWithoutModelStartsOnTheDefault(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	paths := w.createAttempts("plain-model", 1, "Fix the parser")

	if err := w.service.StartAgent(ctx, w.root, paths[0]); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.launcher.models, []string{""}) {
		t.Errorf("modellen = %q, wil de standaard (leeg)", w.launcher.models)
	}
}

func TestCreateAgentsRefusesAnUnknownModel(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	for _, model := range []string{"gpt-5", "--dangerously-skip-permissions", "opus --verbose", "Opus"} {
		_, err := w.service.CreateAgents(context.Background(), w.root, NewAgents{Name: "odd", Attempts: 1, Task: "Fix the parser", Model: model})

		var serviceErr *Error
		if !errors.As(err, &serviceErr) || serviceErr.Code != CodeInvalidArgument {
			t.Errorf("model %q: fout = %v, wil invalid argument", model, err)
		}
	}
	if slices.Contains(w.branchNames(), agentBranchPrefix+"odd") {
		t.Error("met een onbekend model hoort er geen branch te komen")
	}
}
