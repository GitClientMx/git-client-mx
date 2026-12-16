package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

func TestRulesAreReadFromTheSectionInClaudeMD(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	ctx := context.Background()

	list, err := lessons.List(ctx, q.root)
	if err != nil || list.Rules == nil || len(list.Rules) != 0 {
		t.Fatalf("zonder CLAUDE.md = %+v, %v", list.Rules, err)
	}

	content := "# Project\r\n\r\n- Not a rule.\r\n\r\n## Rules from rejected agent work\r\n\r\n- Use tabs.\r\n- Run the tests.\r\n\r\n## Other\r\n\r\n- Nor this.\r\n"
	if err := os.WriteFile(filepath.Join(q.root, RulesFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := lessons.Adopt(ctx, q.root, "- Run   the tests.", "You did not run them", ""); err != nil {
		t.Fatal(err)
	}

	list, err = lessons.List(ctx, q.root)
	if err != nil || len(list.Rules) != 2 {
		t.Fatalf("regels = %+v, %v", list.Rules, err)
	}
	if list.Rules[0].Text != "Use tabs." || !list.Rules[0].Added.IsZero() {
		t.Errorf("met de hand = %+v", list.Rules[0])
	}
	if list.Rules[1].Text != "Run the tests." || list.Rules[1].Added.IsZero() {
		t.Errorf("via de app = %+v", list.Rules[1])
	}
}

func TestANoteThatBecameARuleLeavesTheBoard(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	ctx := context.Background()

	for _, note := range []string{"Not this file", "Keep the lockfile"} {
		if err := lessons.NoteScopeRejection(ctx, q.root, "agent/one", []string{"go.sum"}, note); err != nil {
			t.Fatal(err)
		}
	}
	if err := lessons.Adopt(ctx, q.root, "Leave go.sum alone.", "  Not this file  ", ""); err != nil {
		t.Fatal(err)
	}

	list, err := lessons.List(ctx, q.root)
	if err != nil || len(list.Notes) != 1 || list.Notes[0].Note != "Keep the lockfile" {
		t.Fatalf("notities = %+v, %v", list.Notes, err)
	}
	// Voor get_lessons en de routines blijft de gebeurtenis bestaan.
	if len(list.Events) != 2 {
		t.Errorf("events = %+v", list.Events)
	}
}

func TestOpenNotesLeavesOutEventsWithNothingToLearnFrom(t *testing.T) {
	t.Parallel()

	events := []settings.LessonEvent{
		{ID: "smell", Kind: LessonSmell}, {ID: "silent", Kind: LessonRejected}, {ID: "scope", Kind: LessonScope},
		{ID: "words", Kind: LessonRejected, Note: "no"}, {ID: "failed", Kind: LessonFailed, Note: "boom"},
	}

	var got []string
	for _, e := range openNotes(events, nil) {
		got = append(got, e.ID)
	}
	if !slices.Equal(got, []string{"scope", "words", "failed"}) {
		t.Errorf("open notities = %v", got)
	}
	// Een testuitslag is niet wat de gebruiker zei: zijn bestanden tellen niet.
	if LessonSpoke(events[4]) {
		t.Error("een falende testronde telt als woorden van de gebruiker")
	}
}

func TestOpenNotesLeavesOutTheEventARuleCameFrom(t *testing.T) {
	t.Parallel()

	// Een bestand buiten de opdracht heeft geen eigen woorden: alleen het ID wijst het aan.
	events := []settings.LessonEvent{
		{ID: "scope", Kind: LessonScope, Files: []string{"go.sum"}}, {ID: "other", Kind: LessonScope, Files: []string{"go.mod"}},
		{ID: "words", Kind: LessonRejected, Note: "no"},
	}
	adopted := []settings.AdoptedRule{
		{Rule: "Leave go.sum alone.", Note: "Changed files outside the request: go.sum", Event: "scope"},
		// Een regel zonder notitie haalt niets weg, ook geen notitie zonder woorden.
		{Rule: "Write the test first."},
	}

	var got []string
	for _, e := range openNotes(events, adopted) {
		got = append(got, e.ID)
	}
	if !slices.Equal(got, []string{"other", "words"}) {
		t.Errorf("open notities = %v", got)
	}
}

func TestAdoptCapsTheStoreAndTheText(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	ctx := context.Background()

	for i := range MaxAdoptedRules + 3 {
		if err := lessons.Adopt(ctx, q.root, strconv.Itoa(i)+strings.Repeat("é", MaxAdoptedRule+10), "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := lessons.Adopt(ctx, q.root, "   ", "", ""); err == nil {
		t.Error("een lege regel werd aangenomen")
	}

	adopted, err := lessons.store.AdoptedRules(q.root)
	if err != nil || len(adopted) != MaxAdoptedRules {
		t.Fatalf("%d regels, %v", len(adopted), err)
	}
	if !strings.HasPrefix(adopted[0].Rule, "3é") || len([]rune(adopted[0].Rule)) > MaxAdoptedRule+1 {
		t.Errorf("oudste = %.8q met %d tekens", adopted[0].Rule, len([]rune(adopted[0].Rule)))
	}
}

func TestTheSecondFailingTestRunBecomesANote(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	ctx := context.Background()
	path := q.create("one")
	q.commitIn(path, "one.txt", "one\n")
	if err := q.queue.SetTestCommand(ctx, q.root, "exit 3"); err != nil {
		t.Fatal(err)
	}

	if err := q.queue.Enqueue(ctx, q.root, path); err != nil {
		t.Fatal(err)
	}
	q.waitFor("eerste keer rood", itemState("one", QueueFailed))
	if events, _ := lessons.Events(ctx, q.root); len(events) != 0 {
		t.Fatalf("na één keer al een notitie: %+v", events)
	}

	if err := q.queue.Retry(ctx, q.root, path); err != nil {
		t.Fatal(err)
	}
	q.waitFor("tweede keer rood", func(l MergeQueueList) bool { return len(l.Items) == 1 && l.Items[0].Failures == 2 })

	q.waitFor("de notitie", func(MergeQueueList) bool {
		events, _ := lessons.Events(ctx, q.root)

		return len(events) == 1 && events[0].Kind == LessonFailed && strings.Contains(events[0].Note, "exit 3")
	})
}

func TestATestRunThatDidNotRunIsNoFailure(t *testing.T) {
	t.Parallel()

	failed := QueueItem{State: QueueFailed, Test: &QueueTest{ExitCode: 3}}
	if !testsFailed(failed) {
		t.Error("een falende test telt niet")
	}
	failed.Test = &QueueTest{ExitCode: exitNotRun}
	if testsFailed(failed) || testsFailed(QueueItem{State: QueueFailed, Error: "no WSL"}) {
		t.Error("een ronde zonder tests telt als mislukking")
	}
}
