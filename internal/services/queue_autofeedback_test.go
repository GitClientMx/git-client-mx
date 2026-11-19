package services

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestSetAutoFeedbackChecksTheLimit(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()

	for _, attempts := range []int{-1, MaxAutoFeedback + 1} {
		if err := q.queue.SetAutoFeedback(ctx, q.root, attempts); err == nil {
			t.Errorf("SetAutoFeedback(%d) lukte", attempts)
		}
	}
	if err := q.queue.SetAutoFeedback(ctx, q.root, 3); err != nil {
		t.Fatal(err)
	}
	if got, err := q.queue.AutoFeedback(ctx, q.root); err != nil || got != 3 {
		t.Errorf("AutoFeedback = %d, %v", got, err)
	}
	if list, err := q.queue.List(ctx, q.root); err != nil || list.AutoFeedback != 3 {
		t.Errorf("List.AutoFeedback = %d, %v", list.AutoFeedback, err)
	}
}

func TestAutoFeedbackPromptIsOnlyForTestsAndConflicts(t *testing.T) {
	t.Parallel()

	failed := QueueItem{
		Branch: "agent/one",
		State:  QueueFailed,
		Test:   &QueueTest{Command: "exit 3", ExitCode: 3},
		Smells: []QueueSmell{{Kind: SmellSkippedTest, File: "a_test.go", Line: 3}},
		Review: &QueueReview{Findings: []QueueFinding{{Severity: "error", File: "a.go", Line: 1, Message: "broken"}}},
	}
	prompt := autoFeedbackPrompt(failed, "main", "")
	if !strings.Contains(prompt, "The tests failed") || strings.Contains(prompt, "lower the bar") || strings.Contains(prompt, "broken") {
		t.Errorf("de opdracht hoort alleen de test te noemen: %q", prompt)
	}

	// Een klaar item met een smell of een review: de gebruiker beslist, niet de wachtrij.
	ready := failed
	ready.State, ready.Test = QueueReady, nil
	if prompt := autoFeedbackPrompt(ready, "main", ""); prompt != "" {
		t.Errorf("een klaar item krijgt geen vanzelfopdracht: %q", prompt)
	}
	// Een git-fout ligt niet aan de branch.
	broken := QueueItem{Branch: "agent/one", State: QueueFailed, Error: "git failed"}
	if prompt := autoFeedbackPrompt(broken, "main", ""); prompt != "" {
		t.Errorf("een git-fout krijgt geen vanzelfopdracht: %q", prompt)
	}
	conflict := QueueItem{Branch: "agent/one", State: QueueConflict, Conflicts: []string{"a.txt"}}
	if prompt := autoFeedbackPrompt(conflict, "main", ""); !strings.Contains(prompt, "a.txt") {
		t.Errorf("een conflict hoort erin te staan: %q", prompt)
	}
}

func TestQueueSendsTheErrorToTheAgentByItself(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.terminals.echoTimeout = 2 * time.Second
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")

	if err := q.queue.SetTestCommand(ctx, q.root, "exit 3"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.SetAutoFeedback(ctx, q.root, 2); err != nil {
		t.Fatal(err)
	}

	if _, err := q.service.StartAgentInApp(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	console := q.consoles.last(t)
	t.Cleanup(func() { console.stop(0) })
	console.output <- []byte("\x1b[?2004h welcome")
	waitForEvent(t, q.notifier, "met de welkomsttekst", func(event any) bool {
		output, ok := event.(TerminalOutput)

		return ok && bytes.Contains(output.Data, []byte("welcome"))
	})
	console.answer(claudeAtItsPrompt)

	sent := func(n int) func(MergeQueueList) bool {
		return func(list MergeQueueList) bool {
			return itemState("one", QueueFailed)(list) && list.Items[0].AutoSent == n
		}
	}

	// delivered wacht tot de opdracht in de invoer van Claude Code staat, met de Enter erachter. De
	// teller loopt voor het versturen uit: de opdracht komt pas als de echo er is.
	delivered := func() string {
		t.Helper()

		var input string

		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if input, _ = console.state(); strings.HasSuffix(input, pasteEnd+"") {
				return input
			}
		}
		t.Fatalf("de opdracht kwam niet aan: %q", input)

		return input
	}

	// De agent meldt done: de test faalt en de opdracht gaat vanzelf naar Claude Code.
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("de eerste opdracht gegeven", sent(1))
	if input := delivered(); !strings.HasPrefix(input, pasteStart+"Git Client MX merge queue (request ") {
		t.Errorf("invoer %q", input)
	}

	// Zonder nieuwe done opnieuw testen (Retry) geeft geen tweede opdracht, en nulstelt de teller.
	if err := q.queue.Retry(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("opnieuw gefaald", sent(0))

	// Elke keer done is één poging, tot het maximum.
	for n := 1; n <= 3; n++ {
		console.mu.Lock()
		console.input = nil
		console.mu.Unlock()
		if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
			t.Fatal(err)
		}
		q.waitFor("gefaald na done", sent(min(n, 2)))

		if n <= 2 {
			delivered()

			continue
		}

		// Het maximum is bereikt: er is niets beslist om te sturen, dus komt er ook niets.
		if input, _ := console.state(); input != "" {
			t.Errorf("na het maximum hoort er niets meer naar Claude Code te gaan: %q", input)
		}
	}
}

func TestQueueDoesNotSendWhenItIsOff(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")

	if err := q.queue.SetTestCommand(ctx, q.root, "exit 3"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	list := q.waitFor("gefaald", itemState("one", QueueFailed))
	if list.Items[0].AutoSent != 0 || list.AutoFeedback != 0 {
		t.Errorf("uit hoort niets te sturen: %+v", list)
	}
}
