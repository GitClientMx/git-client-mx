package services

import (
	"context"
	"slices"
	"strings"
	"testing"
)

const testSpec = "# Spec: Dark mode\n\nWhat and why.\n\n## Acceptance criteria\n\n- A switch is in Settings\n- [ ] The choice survives a restart\n1. Text stays readable\n\n## Out of scope\n- Themes"

func TestSpecCriteria(t *testing.T) {
	t.Parallel()

	want := []string{"A switch is in Settings", "The choice survives a restart", "Text stays readable"}
	if got := SpecCriteria(testSpec); !slices.Equal(got, want) {
		t.Fatalf("criteria = %q", got)
	}
	if got := SpecCriteria("Fix this.\n\n## Acceptance criteria\n- x"); got != nil {
		t.Fatalf("a task without a spec heading has no criteria, got %q", got)
	}
}

func TestMergeChecksKeepsCriteriaFirst(t *testing.T) {
	t.Parallel()

	got := mergeChecks([]string{"a", "b"}, []string{"b", "c", "d", "e", "f", "g", "h", "i", "j"})
	if want := []string{"a", "b", "c", "d", "e", "f", "g", "h"}; !slices.Equal(got, want) {
		t.Fatalf("checks = %q", got)
	}
}

func TestSpecBecomesChecksAndRequest(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, nil, nil)
	ctx := context.Background()
	paths, err := q.service.CreateAgents(ctx, q.root, NewAgents{Name: "dark", Task: testSpec, Attempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	q.commitIn(paths[0], "b.txt", "b\n")
	reporter := NewAgentReporter(q.workspace, q.statuses)
	path, err := reporter.Report(ctx, paths[0], AgentDone, "Done")
	if err != nil {
		t.Fatal(err)
	}
	// Done zet de worktree op de achtergrond in de merge queue. Wacht op de uitslag: anders schrijft de proef-merge nog
	// in de repository terwijl de test haar opruimt.
	q.waitFor("ready", itemState("dark", QueueReady))

	criteria := SpecCriteria(testSpec)
	if status, _ := q.statuses.get(path); !slices.Equal(status.Checks, criteria) {
		t.Fatalf("checks without the agent's own = %q", status.Checks)
	}
	reporter.SetChecks(path, []string{"Open the app"})
	if status, _ := q.statuses.get(path); !slices.Equal(status.Checks, append(slices.Clone(criteria), "Open the app")) {
		t.Fatalf("checks = %q", status.Checks)
	}

	dossier, err := dossiers.Dossier(ctx, q.root, paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(dossier.Requests) != 1 || !strings.HasPrefix(dossier.Requests[0].Request, "Spec: Dark mode\n") {
		t.Fatalf("requests = %+v", dossier.Requests)
	}
	if !strings.HasPrefix(dossier.Message, "Merge branch 'agent/dark': Spec: Dark mode\n") {
		t.Errorf("message = %q", dossier.Message)
	}
}
