package services

import (
	"context"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

func TestHandBackGeeftHetConflictAlsOpdrachtMee(t *testing.T) {
	t.Parallel()

	e, _ := conflictingWithMessages(t)
	service := NewConflictHandBackService(e.workspace, nil)
	ctx := context.Background()

	if _, err := service.HandBack(ctx, e.root); err == nil {
		t.Fatal("zonder bewerking valt er niets terug te geven")
	}

	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)

	delivery, err := service.HandBack(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if delivery.Sent || delivery.Terminal != "" {
		t.Errorf("zonder terminals wordt er niets verstuurd: %+v", delivery)
	}

	for _, want := range []string{"a merge stopped on conflicts", "- a.txt", "commit the merge", "report_status"} {
		if !strings.Contains(delivery.Prompt, want) {
			t.Errorf("de opdracht mist %q:\n%s", want, delivery.Prompt)
		}
	}
	if strings.Contains(delivery.Prompt, "request ") {
		t.Errorf("het kenmerk voor de terminal hoort niet in de tekst voor het klembord:\n%s", delivery.Prompt)
	}
}

func TestHandBackPromptVoorEenRebase(t *testing.T) {
	t.Parallel()

	prompt := handBackPrompt(opOf("rebase"), "agent/x", []string{"a.go", "b.go"}, "ab12")

	for _, want := range []string{"(request ab12)", "a rebase stopped on conflicts in your branch agent/x", "git rebase --continue"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("de opdracht mist %q:\n%s", want, prompt)
		}
	}
}

// opOf is een bewerking van de soort kind, voor de tekst van de opdracht.
func opOf(kind string) git.Operation {
	return git.Operation{Kind: git.OperationKind(kind)}
}
