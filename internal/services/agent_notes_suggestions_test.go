package services

import (
	"fmt"
	"strings"
	"testing"
)

func TestNoteSuggestionsWaitForTheUser(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	notes := NewNotesService(e.workspace)
	notifier := &fakeNotifier{}
	AnnounceNoteSuggestions(notes, notifier)
	agent := NewAgentNotes(notes)
	ctx := t.Context()

	if _, _, err := agent.Remember(ctx, e.root, "A", "Lint", "old advice"); err != nil {
		t.Fatal(err)
	}

	first, replaced, err := agent.Suggest(ctx, e.root, "B", "Build", "Run with https://jan:geheim@example.com/x.git")
	if err != nil || replaced || strings.Contains(first.Text, "geheim") {
		t.Fatalf("Suggest = %+v, %v, %v", first, replaced, err)
	}
	if _, _, err := agent.Suggest(ctx, e.root, "B", "lint", "new advice"); err != nil {
		t.Fatal(err)
	}
	if notifier.count() != 2 {
		t.Errorf("events = %d", notifier.count())
	}

	// Tot de gebruiker iets doet, zien agents alleen wat er al was.
	if list, _ := agent.List(ctx, e.root); len(list) != 1 || list[0].Text != "old advice" {
		t.Fatalf("notes before approval = %+v", list)
	}

	waiting, err := notes.Suggestions(ctx, e.root)
	if err != nil || len(waiting) != 2 || waiting[0].Replaces != "" || waiting[1].Replaces != "old advice" {
		t.Fatalf("Suggestions = %+v, %v", waiting, err)
	}

	// Een vervangen voorstel krijgt een nieuw id: goedkeuren van wat de gebruiker zag, neemt de nieuwe tekst niet mee.
	second, replaced, err := agent.Suggest(ctx, e.root, "C", "build", "changed after the user read it")
	if err != nil || !replaced || second.ID == first.ID {
		t.Fatalf("same topic = %+v, %v, %v", second, replaced, err)
	}
	if err := notes.Approve(ctx, e.root, []string{first.ID, waiting[1].ID}); err != nil {
		t.Fatal(err)
	}

	list, _ := notes.List(ctx, e.root)
	if len(list) != 1 || list[0].Text != "new advice" || list[0].Agent != "B" {
		t.Errorf("notes = %+v", list)
	}
	if left, _ := notes.Suggestions(ctx, e.root); len(left) != 1 || left[0].ID != second.ID {
		t.Errorf("left = %+v", left)
	}

	if err := notes.Dismiss(ctx, e.root, []string{second.ID}); err != nil {
		t.Fatal(err)
	}
	if left, _ := notes.Suggestions(ctx, e.root); len(left) != 0 {
		t.Errorf("after Dismiss = %+v", left)
	}
}

func TestNoteSuggestionLimits(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	notes := NewNotesService(e.workspace)
	agent := NewAgentNotes(notes)
	ctx := t.Context()

	var ids []string
	for i := range MaxNoteSuggestions {
		suggestion, _, err := agent.Suggest(ctx, e.root, "A", fmt.Sprintf("topic %d", i), "x")
		if err != nil {
			t.Fatalf("suggestion %d: %v", i, err)
		}
		ids = append(ids, suggestion.ID)
	}
	if _, _, err := agent.Suggest(ctx, e.root, "A", "one too many", "x"); err == nil {
		t.Error("het maximum aantal voorstellen hoort te gelden")
	}

	// Passen ze niet allemaal in het blok, dan verandert er niets.
	for i := range MaxNotes - 1 {
		if _, _, err := agent.Remember(ctx, e.root, "A", fmt.Sprintf("note %d", i), "x"); err != nil {
			t.Fatal(err)
		}
	}
	if err := notes.Approve(ctx, e.root, ids[:2]); err == nil {
		t.Error("een vol blok hoort goedkeuren te weigeren")
	}
	list, _ := notes.List(ctx, e.root)
	left, _ := notes.Suggestions(ctx, e.root)
	if len(list) != MaxNotes-1 || len(left) != MaxNoteSuggestions {
		t.Errorf("na een weigering: %d notes, %d suggestions", len(list), len(left))
	}
}
