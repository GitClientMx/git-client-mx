package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 120: de ongedekte regels en de overlevende mutaties terug naar de agent.

func TestCoveragePromptOfASafetyNetIsAboutAllAppCode(t *testing.T) {
	t.Parallel()

	coverage := QueueCoverage{Whole: true, Measured: 40, Uncovered: 2, Files: []CoverageFile{{Path: "src/cart.ts", Lines: []int{7, 8}}}}
	prompt := coveragePrompt("agent/net", "main", "", coverage)
	for _, want := range []string{"2 of the 40 app code lines", "src/cart.ts: 7-8", "Do not change app code", "report_status"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("%q ontbreekt in %q", want, prompt)
		}
	}
	if strings.Contains(prompt, "adds or changes") {
		t.Errorf("een testvangnet veranderde geen app-code: %q", prompt)
	}
}

func TestAutoFeedbackSendsUncoveredLinesOnlyAfterPassingTests(t *testing.T) {
	t.Parallel()

	ready := QueueItem{
		Branch: "agent/one", State: QueueReady, Merge: "m1",
		Test:     &QueueTest{Command: "go test ./...", Passed: true},
		Coverage: &QueueCoverage{Commit: "m1", Measured: 4, Uncovered: 2, Files: []CoverageFile{{Path: "pkg/a.go", Lines: []int{8, 9}}}},
	}
	if prompt := autoFeedbackPrompt(ready, "main", ""); !strings.Contains(prompt, "pkg/a.go: 8-9") {
		t.Errorf("de ongedekte regels horen erin: %q", prompt)
	}

	old := ready
	old.Coverage = &QueueCoverage{Commit: "m0", Uncovered: 2, Files: ready.Coverage.Files}
	failed := ready
	failed.Test = &QueueTest{Command: "go test ./...", ExitCode: 1}
	covered := ready
	covered.Coverage = &QueueCoverage{Commit: "m1", Measured: 4}
	for name, item := range map[string]QueueItem{"een oud rapport": old, "een falende test": failed, "alles gedekt": covered} {
		if prompt := autoFeedbackPrompt(item, "main", ""); prompt != "" {
			t.Errorf("%s: geen ronde, kreeg %q", name, prompt)
		}
	}
}

func TestWaitingAgentGetsARoundForUncoveredLines(t *testing.T) {
	t.Parallel()

	env, one := newCoverageEnv(t, []string{"coverage.out"}, func(dir string) {
		profile := "mode: set\nx/pkg/a.go:3.14,6.2 1 1\nx/pkg/a.go:8.14,10.2 1 0\n"
		if err := os.WriteFile(filepath.Join(dir, "coverage.out"), []byte(profile), 0o600); err != nil {
			t.Error(err)
		}
	})
	ctx := context.Background()
	agents := NewAgentQueue(env.queue)
	readyCoverage(t, env)

	// Uit: de dekking is een hint; de agent wacht gewoon tot de gebruiker merget, maar leest haar wel met get_queue_feedback.
	if event, err := agents.Wait(ctx, one, 300*time.Millisecond); err != nil || event.Kind != EventKindTimeout {
		t.Fatalf("zonder automatische rondes: %+v, %v", event, err)
	}
	if feedback, err := agents.Feedback(ctx, one); err != nil || !strings.Contains(feedback.Coverage, "pkg/a.go: 8-9") || feedback.Feedback != "" {
		t.Errorf("Feedback = %+v, %v", feedback, err)
	}

	// Aan: één ronde per done, met de regels.
	if err := env.queue.SetAutoFeedback(ctx, env.root, 1); err != nil {
		t.Fatal(err)
	}
	event, err := agents.Wait(ctx, one, 30*time.Second)
	if err != nil || event.Kind != EventKindNeedsWork || event.Attempt != 1 || !strings.Contains(event.Feedback, "pkg/a.go: 8-9") {
		t.Fatalf("met automatische rondes: %+v, %v", event, err)
	}
	if again, err := agents.Wait(ctx, one, 300*time.Millisecond); err != nil || again.Kind != EventKindTimeout {
		t.Errorf("dezelfde ronde komt niet nog eens: %+v, %v", again, err)
	}
}

func TestMutationPromptNamesTheSurvivors(t *testing.T) {
	t.Parallel()

	run := MutationRun{
		Branch: "agent/one", Killed: 1, Survived: 1, SafetyNet: true,
		Results: []MutationResult{
			{File: "src/cart.ts", Line: 3, Original: "<", Replacement: ">=", Snippet: "  return n < 3;", Outcome: MutationSurvived},
			{File: "src/cart.ts", Line: 5, Original: "===", Replacement: "!==", Outcome: MutationKilled},
		},
	}
	prompt := mutationPrompt(run, "ab12")
	for _, want := range []string{"(request ab12)", "1 of 2 times", "src/cart.ts:3: < became >= in `return n < 3;`", "change only tests", "report_status"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("%q ontbreekt in %q", want, prompt)
		}
	}
	if strings.Contains(prompt, ":5:") {
		t.Errorf("een gedode mutatie hoort er niet in: %q", prompt)
	}
}

func TestSendMutationsNeedsSurvivorsOfThatWorktree(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, (&fakeSuite{t: t}).run, nil)
	one := q.create("one")
	q.commitPathIn(one, "src/cart.js", cartJS)
	ctx := context.Background()
	if err := q.queue.SetTestCommand(ctx, q.root, "npm test"); err != nil {
		t.Fatal(err)
	}
	s := NewMutationService(q.workspace, dossiers, q.queue, q.notifier)

	if _, err := s.SendMutations(ctx, q.root, one); err == nil {
		t.Error("zonder run is er niets te sturen")
	}
	if err := s.Start(ctx, q.root, one, 0); err != nil {
		t.Fatal(err)
	}
	waitForMutations(t, s, q.root)

	delivery, err := s.SendMutations(ctx, q.root, one)
	if err != nil || delivery.Sent || !strings.Contains(delivery.Prompt, "src/cart.js:5: === became !==") {
		t.Errorf("SendMutations = %+v, %v", delivery, err)
	}
	if _, err := s.SendMutations(ctx, q.root, q.create("two")); err == nil {
		t.Error("de run was voor een andere worktree")
	}
}
