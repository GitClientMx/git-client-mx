package services

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"testing"

	"git-client-mx/internal/agentcli"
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
	if !slices.Equal(w.launcher.clis, []string{agentcli.Claude, agentcli.Claude}) {
		t.Errorf("agents = %q, wil Claude Code", w.launcher.clis)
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
	if got := w.consoles.last(t); got.model != "opus" || got.cli != agentcli.Claude {
		t.Errorf("model = %q, agent %q, wil opus in Claude Code", got.model, got.cli)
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

func TestAgentStartsAsMistralVibeWithoutHooks(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()

	// Een model dat Vibe als optie zou lezen, of een onbekende agent: niets aangemaakt.
	if _, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "bad", Attempts: 1, CLI: agentcli.Vibe, Model: "--yolo"}); err == nil {
		t.Fatal("a model that looks like an option was accepted")
	}
	if _, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "bad", Attempts: 1, CLI: "nope"}); err == nil {
		t.Fatal("an unknown agent was accepted")
	}

	paths, err := w.service.CreateAgents(ctx, w.root, NewAgents{Name: "vibe", Attempts: 2, Task: "Fix the parser", CLI: agentcli.Vibe, Model: "mistral-medium"})
	if err != nil {
		t.Fatal(err)
	}

	list, err := w.service.List(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.Worktrees {
		if info.Agent && (info.CLI != agentcli.Vibe || info.AgentModel != "mistral-medium") {
			t.Errorf("%s: agent %q, model %q", info.Name, info.CLI, info.AgentModel)
		}
		if info.Main && info.CLI != "" {
			t.Errorf("main worktree has agent %q", info.CLI)
		}
	}

	if err := w.service.StartTask(ctx, w.root, paths[0], "Fix the parser"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.launcher.clis, []string{agentcli.Vibe}) || !slices.Equal(w.launcher.models, []string{"mistral-medium"}) {
		t.Errorf("agents %q, models %q", w.launcher.clis, w.launcher.models)
	}

	// In de app: Vibe heeft geen hooks, dus geen instellingenbestand; de echo blijft het vangnet.
	if _, err := w.service.StartTaskInApp(ctx, w.root, paths[1], "Fix the parser"); err != nil {
		t.Fatal(err)
	}
	if got := w.consoles.last(t); got.cli != agentcli.Vibe || got.model != "mistral-medium" || got.settings != "" {
		t.Errorf("console = agent %q, model %q, settings %q", got.cli, got.model, got.settings)
	}
}

func TestAMissingAgentProgramNamesTheAgent(t *testing.T) {
	t.Parallel()

	missing := fmt.Errorf("vibe: %w", exec.ErrNotFound)
	if err := agentLaunchError(missing, agentcli.Vibe); err.Code != CodeAgentNotFound || err.Detail != "Mistral Vibe (vibe)" {
		t.Errorf("Vibe = %+v", err)
	}
	if err := agentLaunchError(missing, agentcli.Claude); err.Code != CodeClaudeNotFound {
		t.Errorf("Claude Code = %+v", err)
	}
}

func TestAgentCLIsSaysWhichAreInstalled(t *testing.T) {
	t.Parallel()

	service := &WorktreeService{lookPath: func(file string) (string, error) {
		if file == "vibe" {
			return `C:\bin\vibe.exe`, nil
		}

		return "", exec.ErrNotFound
	}}

	list := service.AgentCLIs()
	if len(list) != 4 || list[0].ID != agentcli.Claude || list[0].Installed || list[0].Models[0] != "fable" {
		t.Fatalf("AgentCLIs = %+v", list)
	}
	if list[1].ID != agentcli.Vibe || list[1].Name != "Mistral Vibe" || !list[1].Installed {
		t.Errorf("Vibe = %+v", list[1])
	}
}
