package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

func TestHandoverNoteHasWhatTheAppKnowsAndRedactsSecrets(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, countingRunner(new(atomic.Int32)), nil)
	ctx := context.Background()
	one := q.create("one")
	reporter := NewAgentReporter(q.workspace, q.statuses)

	q.commitIn(one, "b.txt", "b\n")
	if _, err := reporter.RecordIntent(ctx, one, "", "Add rate limiting to the login", "A token bucket per IP"); err != nil {
		t.Fatal(err)
	}
	q.commitIn(one, "c.txt", "c\n")
	if _, err := reporter.Report(ctx, one, AgentBlocked, "Cannot reach the redis server"); err != nil {
		t.Fatal(err)
	}

	// Werk dat nog niet gecommit is, en twee opdrachten uit de tijdlijn; één met een geheim.
	if err := os.WriteFile(filepath.Join(one, "b.txt"), []byte("b veranderd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(one, "nieuw.txt"), []byte("nieuw\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, prompt := range []string{"Voeg een limiet toe", "Probeer het met token ghp_abcdefghijklmnopqrstuvwxyz0123456789"} {
		if _, err := q.workspace.takePromptSnapshot(ctx, one, prompt); err != nil {
			t.Fatal(err)
		}
	}

	handovers := NewHandoverService(q.workspace, q.service, dossiers, NewSnapshotService(q.workspace, nil))
	got, err := handovers.Note(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}

	if got.Branch != "agent/one" || got.Name != "one" || got.Truncated {
		t.Errorf("handover = %+v", got)
	}
	for _, want := range []string{
		"# Handover from a previous agent",
		"Branch: agent/one (base main)",
		"## The task\n- Add rate limiting to the login\n  Approach: A token bucket per IP",
		"## Commits so far\nOn agent/one since main (",
		"commit b.txt\n- ",
		"commit c.txt",
		"## Uncommitted changes\n- modified b.txt\n- untracked nieuw.txt",
		"## Last report of the agent\nblocked: Cannot reach the redis server",
		"## Recent prompts to the agent, oldest first\n- ",
		"Voeg een limiet toe",
	} {
		if !strings.Contains(got.Note, want) {
			t.Errorf("de notitie mist %q:\n%s", want, got.Note)
		}
	}
	if strings.Contains(got.Note, "ghp_abcdefghijklmnopqrstuvwxyz0123456789") {
		t.Errorf("de notitie bevat een geheim:\n%s", got.Note)
	}
	// Niet in de wachtrij: dus geen fout om over te dragen, en niets verzonnen.
	if strings.Contains(got.Note, "What failed") {
		t.Errorf("de notitie noemt een fout die er niet is:\n%s", got.Note)
	}
	if _, err := validTask(got.Note); err != nil {
		t.Errorf("de notitie kan niet als opdracht: %v", err)
	}
}

func TestHandoverNoteLeavesOutWhatIsMissing(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, countingRunner(new(atomic.Int32)), nil)
	ctx := context.Background()
	handovers := NewHandoverService(q.workspace, q.service, dossiers, NewSnapshotService(q.workspace, nil))

	// Een verse worktree zonder commits, wijzigingen of opdrachten: er is niets om over te dragen.
	got, err := handovers.Note(ctx, q.root, q.create("empty"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Note != "" || len(got.Sections) != 0 {
		t.Errorf("handover = %+v, want an empty note", got)
	}

	// Alleen wijzigingen: dan alleen dat deel.
	two := q.create("two")
	if err := os.WriteFile(filepath.Join(two, "x.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = handovers.Note(ctx, q.root, two)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sections) != 1 || got.Sections[0] != "Uncommitted changes" || strings.Contains(got.Note, "## The task") {
		t.Errorf("sections = %v:\n%s", got.Sections, got.Note)
	}

	if _, err := handovers.Note(ctx, q.root, filepath.Join(q.root, "nergens")); err == nil {
		t.Error("een onbekende worktree moet een fout zijn")
	}
}

func TestHandoverFailureNamesTheLastQueueError(t *testing.T) {
	t.Parallel()

	var output strings.Builder
	for i := 1; i <= 60; i++ {
		output.WriteString("regel " + strings.Repeat("x", 3) + "\n")
	}
	output.WriteString("FAIL TestIets\n")

	dossier := MergeDossier{
		Base: "main",
		Queue: &QueueItem{
			Branch: "agent/one",
			State:  QueueFailed,
			Test:   &QueueTest{Command: "go test ./...", ExitCode: 1, Output: output.String()},
			Error:  "",
		},
	}
	got := failurePart(dossier)

	for _, want := range []string{
		"The tests failed on the trial merge into main (exit code 1).",
		"The test command: go test ./...",
		"The end of its output:",
		"FAIL TestIets\n```",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("de fout mist %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "regel") > maxHandoverOutputLines {
		t.Errorf("te veel uitvoer:\n%s", got)
	}

	// Een branch die wacht of test heeft nog niets om te herstellen.
	dossier.Queue.State = QueueTesting
	if got := failurePart(dossier); got != "" {
		t.Errorf("failurePart = %q, want empty while testing", got)
	}
}

func TestAssembleHandoverStaysWithinTheTaskLimit(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("een heel lange regel zonder einde ", 400)
	sections := []handoverSection{
		{title: "The task", body: "- doe iets", priority: 1},
		{title: "Commits so far", body: long, priority: 3},
		{title: "What failed", body: "de tests faalden", priority: 2},
		{title: "Recent prompts", body: long, priority: 6},
	}

	note, parts, truncated := assembleHandover("agent/one", nil, sections)

	titles := make([]string, 0, len(parts))
	for _, part := range parts {
		titles = append(titles, part.Title)
		if strings.HasPrefix(part.Text, "## ") {
			t.Errorf("het deel %q begint met zijn kop: %q", part.Title, part.Text[:20])
		}
	}

	if !truncated || utf8.RuneCountInString(note) > MaxAgentTask {
		t.Fatalf("truncated = %v, %d tekens", truncated, utf8.RuneCountInString(note))
	}
	// Het belangrijkste blijft, in de oorspronkelijke volgorde; het minst belangrijke valt weg.
	if got := strings.Join(titles, ","); !strings.HasPrefix(got, "The task,Commits so far,What failed") || strings.Contains(got, "Recent prompts") {
		t.Errorf("titles = %v", titles)
	}
	if !strings.Contains(note, "de tests faalden") || !strings.Contains(note, "- doe iets") {
		t.Errorf("de notitie mist een belangrijk deel:\n%s", note[:300])
	}
}

func TestHandoverSnapshotSavesUncommittedWork(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, countingRunner(new(atomic.Int32)), nil)
	ctx := context.Background()
	handovers := NewHandoverService(q.workspace, q.service, dossiers, NewSnapshotService(q.workspace, nil))
	one := q.create("one")

	// Zonder ongecommit werk is er niets te bewaren.
	if saved, err := handovers.Snapshot(ctx, q.root, one); err != nil || saved {
		t.Fatalf("Snapshot() = %v, %v, want false, nil", saved, err)
	}

	if err := os.WriteFile(filepath.Join(one, "wip.txt"), []byte("wip\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	saved, err := handovers.Snapshot(ctx, q.root, one)
	if err != nil || !saved {
		t.Fatalf("Snapshot() = %v, %v, want true, nil", saved, err)
	}

	var found bool
	for _, snapshot := range q.snapshots() {
		if snapshot.Reason == SnapshotHandover && samePath(snapshot.Worktree, one) {
			found = true
		}
	}
	if !found {
		t.Errorf("geen snapshot met reden %q in %v", SnapshotHandover, q.snapshots())
	}

	// Dezelfde stand nog eens geeft geen tweede snapshot.
	if saved, err := handovers.Snapshot(ctx, q.root, one); err != nil || saved {
		t.Errorf("tweede Snapshot() = %v, %v, want false, nil", saved, err)
	}

	if _, err := handovers.Snapshot(ctx, q.root, filepath.Join(q.root, "nergens")); err == nil {
		t.Error("een onbekende worktree moet een fout zijn")
	}
}
