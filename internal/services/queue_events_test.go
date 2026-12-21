package services

import (
	"context"
	"strings"
	"testing"
	"time"
)

// waitResult is de uitslag van een Wait die in een eigen goroutine loopt.
type waitResult struct {
	event QueueEvent
	err   error
}

// startWaiting laat de agent in de worktree path wachten, en geeft pas terug als hij echt luistert, zoals in de app: hij meldde
// done en wacht al voor de gebruiker klikt.
func (q *queueEnv) startWaiting(agents *AgentQueue, path string) <-chan waitResult {
	q.t.Helper()

	result := make(chan waitResult, 1)
	go func() {
		event, err := agents.Wait(context.Background(), path, 30*time.Second)
		result <- waitResult{event: event, err: err}
	}()

	deadline := time.Now().Add(10 * time.Second)
	for !q.queue.waiting(path) {
		if time.Now().After(deadline) {
			q.t.Fatal("de agent wacht niet")
		}
		time.Sleep(10 * time.Millisecond)
	}

	return result
}

// TestAgentWaitsForTheQueueAndActsOnIt volgt een agent die na done blijft luisteren: hij hoort de falende proef (elke uitslag één
// keer, en hoogstens zo vaak als de gebruiker toestaat), en daarna dat de gebruiker de branch mergede.
func TestAgentWaitsForTheQueueAndActsOnIt(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	agents := NewAgentQueue(q.queue)
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")

	// Voor done: niet in de rij, na een korte gewenningstijd (zie notQueuedGrace).
	grace := time.Duration(0)
	q.queue.graceNotQueued = &grace
	if event, err := agents.Wait(ctx, one, time.Second); err != nil || event.Kind != EventKindNotQueued {
		t.Fatalf("voor done: %+v, %v", event, err)
	}

	if err := q.queue.SetTestCommand(ctx, q.root, "echo broken-test && exit 3"); err != nil {
		t.Fatal(err)
	}

	// De agent meldt done en wacht: de proef faalt, en hij hoort wat er faalde, zonder dat iemand iets plakt.
	for round := 1; round <= DefaultAutoFeedback; round++ {
		if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
			t.Fatal(err)
		}
		event, err := agents.Wait(ctx, one, 30*time.Second)
		if err != nil || event.Kind != EventKindNeedsWork || event.Attempt != round || event.Attempts != DefaultAutoFeedback {
			t.Fatalf("ronde %d: %+v, %v", round, event, err)
		}
		if !strings.Contains(event.Feedback, "broken-test") || !strings.Contains(event.Feedback, "report_status with state done") {
			t.Errorf("ronde %d: feedback %q", round, event.Feedback)
		}

		// Dezelfde uitslag hoort hij niet nog eens: eerst herstellen en done melden.
		// De tekst gaat wel mee: kwam ze eerder alleen in zijn terminal, dan las hij haar midden in een beurt nog niet.
		if again, err := agents.Wait(ctx, one, time.Second); err != nil || again.Kind != EventKindSeen || !strings.Contains(again.Feedback, "broken-test") {
			t.Errorf("ronde %d, opnieuw wachten: %+v, %v", round, again, err)
		}
	}

	// De derde keer mag hij niet meer vanzelf aan de slag: de gebruiker zet de grens.
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	if event, err := agents.Wait(ctx, one, 30*time.Second); err != nil || event.Kind != EventKindExhausted || event.Feedback == "" {
		t.Fatalf("na de laatste ronde: %+v, %v", event, err)
	}

	// Gerepareerd: de proef slaagt. Staat de branch klaar, dan wacht Wait op de gebruiker.
	if err := q.queue.SetTestCommand(ctx, q.root, "exit 0"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("one", QueueReady))
	if event, err := agents.Wait(ctx, one, 200*time.Millisecond); err != nil || event.Kind != EventKindTimeout || event.State != QueueReady || event.Position != 1 {
		t.Fatalf("klaar, nog niet gemerged: %+v, %v", event, err)
	}

	// De gebruiker klikt op merge: de wachtende agent hoort het.
	merged := q.startWaiting(agents, one)
	if err := q.queue.Land(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-merged:
		if got.err != nil || got.event.Kind != EventKindMerged || got.event.Branch != "agent/one" || got.event.Base == "" {
			t.Errorf("na de merge: %+v, %v", got.event, got.err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("de agent hoorde de merge niet")
	}

	// Hij hoort het één keer: daarna staat de branch niet meer in de rij.
	if event, err := agents.Wait(ctx, one, time.Second); err != nil || event.Kind != EventKindNotQueued {
		t.Errorf("na het horen: %+v, %v", event, err)
	}
}

// TestAgentHearsAMergeThatHappenedWhileItWasBusy: de gebruiker klikt voor de agent weer wacht; de uitslag blijft staan, tot een
// nieuwe ronde begint.
func TestAgentHearsAMergeThatHappenedWhileItWasBusy(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	agents := NewAgentQueue(q.queue)
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")
	if err := q.queue.SetTestCommand(ctx, q.root, "exit 0"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("one", QueueReady))
	if err := q.queue.Land(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	event, err := agents.Wait(ctx, one, time.Second)
	if err != nil || event.Kind != EventKindMerged {
		t.Fatalf("na de merge: %+v, %v", event, err)
	}

	// Een nieuwe ronde in dezelfde worktree begint zonder de oude uitslag, ook als niemand hem ophaalde.
	q.commitIn(one, "d.txt", "d\n")
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("one", QueueReady))
	if err := q.queue.Land(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.commitIn(one, "e.txt", "e\n")
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	if event, err := agents.Wait(ctx, one, 200*time.Millisecond); err != nil || event.Kind == EventKindMerged {
		t.Errorf("nieuwe ronde: %+v, %v", event, err)
	}

	// De ronde test nog op de achtergrond, in de mappen van de test: eerst afwachten, anders ruimt de test ze op terwijl
	// de queue erin schrijft.
	q.waitFor("klaar", itemState("one", QueueReady))
}

// TestAgentDoesNotHearTheMergeOfAnEarlierRound: niemand haalde de merge op, de agent werkte verder en wacht direct na done, voor
// de nieuwe ronde in de rij staat. Hij hoort dan niet de oude "merged".
func TestAgentDoesNotHearTheMergeOfAnEarlierRound(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	agents := NewAgentQueue(q.queue)
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")
	if err := q.queue.SetTestCommand(ctx, q.root, "exit 0"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("one", QueueReady))
	if err := q.queue.Land(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	q.commitIn(one, "d.txt", "d\n")
	grace := time.Duration(0)
	q.queue.graceNotQueued = &grace
	if event, err := agents.Wait(ctx, one, time.Second); err != nil || event.Kind != EventKindNotQueued {
		t.Fatalf("na verder werken: %+v, %v", event, err)
	}
}

// TestAutomaticFeedbackGoesToTheWaitingAgent: wacht de agent, dan gaat de opdracht niet óók naar zijn terminal, en telt de ronde
// één keer.
func TestAutomaticFeedbackGoesToTheWaitingAgent(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	agents := NewAgentQueue(q.queue)
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")
	if err := q.queue.SetTestCommand(ctx, q.root, "exit 3"); err != nil {
		t.Fatal(err)
	}
	if err := q.tests.SetAutoFeedbackAttempts(q.root, 2); err != nil {
		t.Fatal(err)
	}

	if _, err := q.service.StartAgentInApp(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	console := q.consoles.last(t)
	t.Cleanup(func() { console.stop(0) })
	console.output <- []byte("\x1b[?2004h welcome")
	console.answer(claudeAtItsPrompt)

	got := q.startWaiting(agents, one)
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	select {
	case result := <-got:
		if result.err != nil || result.event.Kind != EventKindNeedsWork || result.event.Attempt != 1 || !strings.Contains(result.event.Feedback, "exit code 3") {
			t.Fatalf("uitslag: %+v, %v", result.event, result.err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("de agent hoorde de uitslag niet")
	}

	// Geef de app tijd om iets naar de terminal te sturen, mocht ze het toch doen.
	time.Sleep(300 * time.Millisecond)
	if input, _ := console.state(); input != "" {
		t.Errorf("de wachtende agent hoeft niets in zijn terminal te krijgen: %q", input)
	}
}

func TestOnlyFailuresOfTheAgentAreLandFailures(t *testing.T) {
	t.Parallel()

	for code, want := range map[string]bool{
		CodeQueueNotReady:       false,
		CodeQueueStale:          false,
		CodeNotFound:            false,
		CodeQueueAdversary:      true,
		CodeOperationInProgress: true,
	} {
		if got := landFailureConcernsAgent(&Error{Code: code}); got != want {
			t.Errorf("%s: %v, wil %v", code, got, want)
		}
	}
}

// TestLongPasteCountsAsEcho: Claude Code toont een lange plak als "[Pasted text #1 +40 lines]"; de eerste regel staat dan niet in
// de uitvoer, maar de plak is er wel, dus gaat de Enter erachteraan.
func TestLongPasteCountsAsEcho(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.terminals.echoTimeout = 300 * time.Millisecond
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")

	terminal, err := q.service.StartAgentInApp(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	console := q.consoles.last(t)
	t.Cleanup(func() { console.stop(0) })
	console.output <- []byte("\x1b[?2004h welcome")
	waitForEvent(t, q.notifier, "met de welkomsttekst", func(event any) bool {
		output, ok := event.(TerminalOutput)

		return ok && strings.Contains(string(output.Data), "welcome")
	})
	console.answer(func(input []byte) []byte {
		if !strings.HasPrefix(string(input), pasteStart) {
			return nil
		}

		return []byte("\x1b[24;94H❯ [Pasted text #1 +40 lines]")
	})

	got, sent := q.terminals.submit(one, "Git Client MX merge queue (request abc)\rdetails", "request abc")
	if !sent || got.ID != terminal.ID {
		t.Errorf("submit met een plaatsvervanger voor de plak: sent %v, terminal %q", sent, got.ID)
	}
	if input, _ := console.state(); !strings.HasSuffix(input, pasteEnd+"\r") {
		t.Errorf("na de plak hoort de Enter te komen: %q", input)
	}
}
