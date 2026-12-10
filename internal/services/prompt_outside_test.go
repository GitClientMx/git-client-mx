package services

import (
	"context"
	"slices"
	"testing"

	"git-client-mx/internal/settings"
)

func TestBranchMergedOutsideTheQueueBecomesMerged(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	prompts := withPrompts(q)
	ctx := context.Background()

	landed, err := q.service.CreateAgents(ctx, q.root, NewAgents{Name: "landed", Attempts: 1, Task: "Add the landed file"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.service.CreateAgents(ctx, q.root, NewAgents{Name: "fresh", Attempts: 1, Task: "Nothing done yet"}); err != nil {
		t.Fatal(err)
	}
	q.commitIn(landed[0], "landed.txt", "landed\n")

	// Een verse branch zonder eigen commit staat ook "in main", maar is niet gemerged.
	library, err := prompts.List(ctx, q.root)
	if err != nil || library.Counts.Open != 2 || library.Counts.Outside != 0 {
		t.Fatalf("bibliotheek vóór de merge = %+v, %v", library.Counts, err)
	}

	q.out("merge", "--ff-only", "agent/landed")

	library, err = prompts.List(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	record := promptOf(t, library, "agent/landed")
	if record.Outcome != PromptMerged || !record.Outside || record.Rounds != 0 || record.Finished.IsZero() {
		t.Errorf("gemergede branch = %+v", record)
	}
	if got := promptOf(t, library, "agent/fresh"); got.Outcome != PromptOpen {
		t.Errorf("verse branch = %+v", got)
	}
	// Telt als afgerond, maar niet als "zonder herstelronde".
	if c := library.Counts; c.Outside != 1 || c.Clean != 0 || c.Open != 1 || library.Finished != 1 {
		t.Errorf("tellingen = %+v, afgerond %d", c, library.Finished)
	}
}

func TestMinSampleIsSetPerRepository(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	prompts := withPrompts(q)
	ctx := context.Background()

	if n, err := prompts.MinSample(ctx, q.root); err != nil || n != MinPromptSample {
		t.Fatalf("standaard drempel = %d, %v", n, err)
	}
	for _, bad := range []int{-1, MaxPromptMinSample + 1} {
		if err := prompts.SetMinSample(ctx, q.root, bad); err == nil {
			t.Errorf("drempel %d gaf geen fout", bad)
		}
	}
	if err := prompts.SetMinSample(ctx, q.root, 2); err != nil {
		t.Fatal(err)
	}

	library, err := prompts.List(ctx, q.root)
	if err != nil || library.MinSample != 2 {
		t.Fatalf("bibliotheek = %+v, %v", library, err)
	}

	if err := prompts.SetMinSample(ctx, q.root, 0); err != nil {
		t.Fatal(err)
	}
	if n, _ := prompts.MinSample(ctx, q.root); n != MinPromptSample {
		t.Errorf("drempel na terugzetten = %d", n)
	}
}

func TestPromptLibraryWithUsesTheThreshold(t *testing.T) {
	t.Parallel()

	var records []settings.PromptRecord
	for range 3 {
		records = append(records, settings.PromptRecord{Label: "test", Model: "opus", Outcome: PromptMerged})
	}

	if got := PromptLibraryWith(records, 3); !got.Enough || !got.Labels[0].Enough || len(got.Suggestions) != 1 {
		t.Errorf("drempel 3 = %+v", got)
	}
	if got := PromptLibraryWith(records, 4); got.Enough || got.Labels[0].Enough || len(got.Suggestions) != 0 {
		t.Errorf("drempel 4 = %+v", got)
	}
	if got := PromptLibraryWith(records, 0); got.MinSample != 1 {
		t.Errorf("drempel 0 werd %d, verwacht 1", got.MinSample)
	}

	// Buiten de wachtrij gemerged: afgerond, maar niet "zonder herstelronde", dus geen suggestie.
	outside := []settings.PromptRecord{{Label: "test", Model: "opus", Outcome: PromptMerged, Outside: true}}
	got := PromptLibraryWith(outside, 1)
	if got.Counts.Outside != 1 || got.Counts.Clean != 0 || got.Labels[0].Outside != 1 || len(got.Suggestions) != 0 {
		t.Errorf("buiten de wachtrij = %+v", got)
	}
}

func TestAddBranchLabelsABranchMadeOutsideTheApp(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	prompts := withPrompts(q)
	ctx := context.Background()

	q.out("switch", "-c", "by-hand")
	q.commit("hand.txt", "hand\n")
	q.out("switch", "-")

	if err := prompts.AddBranch(ctx, q.root, "nope", "test"); err == nil {
		t.Error("een onbekende branch gaf geen fout")
	}
	if err := prompts.AddBranch(ctx, q.root, " ", "test"); err == nil {
		t.Error("een lege branch gaf geen fout")
	}
	if err := prompts.AddBranch(ctx, q.root, "by-hand", "  Refactor "); err != nil {
		t.Fatal(err)
	}

	library, err := prompts.List(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	record := promptOf(t, library, "by-hand")
	if record.Label != "refactor" || record.Outcome != PromptOpen || record.Task == "" {
		t.Errorf("regel = %+v", record)
	}

	// Nog eens toevoegen vervangt het label en maakt geen tweede regel.
	if err := prompts.AddBranch(ctx, q.root, "by-hand", "docs"); err != nil {
		t.Fatal(err)
	}
	library, _ = prompts.List(ctx, q.root)
	if n := len(library.Records); n != 1 || library.Records[0].Label != "docs" {
		t.Errorf("na tweede AddBranch = %+v", library.Records)
	}

	// Mergt hij daarna buiten de wachtrij, dan wordt de uitkomst "merged".
	q.out("merge", "--ff-only", "by-hand")
	library, _ = prompts.List(ctx, q.root)
	if r := promptOf(t, library, "by-hand"); r.Outcome != PromptMerged || !r.Outside {
		t.Errorf("na de merge = %+v", r)
	}
}

func TestLandingWithSmellsIsALesson(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "sync_test.go", "package x\n\nfunc TestSync(t *testing.T) {\n\tt.Skip(\"later\")\n}\n")

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("one", QueueReady))
	if err := q.queue.Land(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	got, err := lessons.List(ctx, q.root)
	if err != nil || len(got.Events) != 1 {
		t.Fatalf("List = %+v, %v", got, err)
	}
	event := got.Events[0]
	if event.Kind != LessonSmell || event.Branch != "agent/one" || len(event.Smells) == 0 || !slices.Contains(event.Files, "sync_test.go") {
		t.Errorf("gebeurtenis = %+v", event)
	}
	want := settings.LessonFinding{Kind: string(SmellSkippedTest), File: "sync_test.go", Line: 4, Text: `t.Skip("later")`}
	if len(event.Found) != 1 || event.Found[0] != want {
		t.Errorf("de regel hoort erbij: %+v", event.Found)
	}
}

func TestSendingCommentsIsALesson(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	reviews := NewLocalReviewService(q.workspace, q.service)
	RecordReviewLessons(reviews, lessons)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	thread, err := reviews.Add(ctx, q.root, "agent/one", "b.txt", 1, 0, "new", "b", "Use the logger, not fmt.Println")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reviews.Send(ctx, q.root, one, []string{thread.ID}); err != nil {
		t.Fatal(err)
	}

	got, err := lessons.List(ctx, q.root)
	if err != nil || len(got.Events) != 1 {
		t.Fatalf("List = %+v, %v", got, err)
	}
	if e := got.Events[0]; e.Kind != LessonComment || e.Note != "Use the logger, not fmt.Println" || !slices.Equal(e.Files, []string{"b.txt"}) || e.Branch != "agent/one" {
		t.Errorf("gebeurtenis = %+v", e)
	}
}

func TestReconcileLeavesBranchesWithoutAKnownStartOpen(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	prompts := withPrompts(q)
	ctx := context.Background()

	// Een opdracht van de app zonder Base (van voor dat veld): een verse branch staat ook "in main".
	if _, err := q.service.CreateAgents(ctx, q.root, NewAgents{Name: "legacy", Attempts: 1, Task: "Old record"}); err != nil {
		t.Fatal(err)
	}
	main, err := prompts.workspace.mainWorktree(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	if err := prompts.update(main, func(records []settings.PromptRecord) ([]settings.PromptRecord, error) {
		for i := range records {
			records[i].Base = ""
		}

		return records, nil
	}); err != nil {
		t.Fatal(err)
	}

	// Een branch zonder eigen werk die al in main zit, voegt de gebruiker toe: ook die blijft open.
	q.out("branch", "already-in-main")
	if err := prompts.AddBranch(ctx, q.root, "already-in-main", "docs"); err != nil {
		t.Fatal(err)
	}

	library, err := prompts.List(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	if got := promptOf(t, library, "agent/legacy"); got.Outcome != PromptOpen {
		t.Errorf("opdracht zonder Base = %+v", got)
	}
	if got := promptOf(t, library, "already-in-main"); got.Outcome != PromptOpen || got.Base == "" {
		t.Errorf("branch zonder eigen werk = %+v", got)
	}
}
