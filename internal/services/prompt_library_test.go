package services

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

func withPrompts(q *queueEnv) (*PromptService, *settings.Store) {
	q.t.Helper()

	store := settings.NewStore(filepath.Join(q.t.TempDir(), "settings.json"))

	return NewPromptService(q.workspace, store, q.service, q.queue), store
}

func promptOf(t *testing.T, library PromptLibrary, branch string) settings.PromptRecord {
	t.Helper()

	for _, r := range library.Records {
		if r.Branch == branch {
			return r
		}
	}
	t.Fatalf("geen opdracht voor %s in %+v", branch, library.Records)

	return settings.PromptRecord{}
}

func TestPromptLibraryFollowsTheOutcomeOfEachBranch(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	prompts, _ := withPrompts(q)
	ctx := context.Background()

	// Drie branches via New agent, elk met een opdracht; één met een geheim erin.
	secret := "Add a test, see https://user:hunter2secret@example.com/spec first"
	var paths []string
	for name, task := range map[string]string{"clean": secret, "repaired": "Fix the parser", "rejected": "Rewrite the lot"} {
		got, err := q.service.CreateAgents(ctx, q.root, NewAgents{Name: name, Attempts: 1, Task: task})
		if err != nil {
			t.Fatal(err)
		}
		q.commitIn(got[0], name+".txt", name+"\n")
		paths = append(paths, got[0])
	}
	if library, err := prompts.List(ctx, q.root); err != nil || library.Counts.Open != 3 || library.Finished != 0 || library.Enough {
		t.Fatalf("bibliotheek na het maken = %+v, %v", library, err)
	}

	pathOf := func(name string) string {
		for _, p := range paths {
			if filepath.Base(p) == name {
				return p
			}
		}
		t.Fatalf("geen pad voor %s", name)

		return ""
	}

	// Gemerged zonder herstelronde.
	if err := q.queue.Enqueue(ctx, q.root, pathOf("clean")); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("clean", QueueReady))
	if err := q.queue.Land(ctx, q.root, pathOf("clean")); err != nil {
		t.Fatal(err)
	}

	// Gemerged na een tweede ronde: de basis verschuift.
	if err := q.queue.Enqueue(ctx, q.root, pathOf("repaired")); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("repaired", QueueReady))
	q.commit("d.txt", "d\n")
	q.waitFor("opnieuw klaar", func(list MergeQueueList) bool {
		item := itemOf(t, list, "repaired")

		return item.State == QueueReady && item.Rounds == 2
	})
	if err := q.queue.Land(ctx, q.root, pathOf("repaired")); err != nil {
		t.Fatal(err)
	}

	// Afgewezen.
	if err := q.queue.Enqueue(ctx, q.root, pathOf("rejected")); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("rejected", QueueReady))
	if err := q.queue.Reject(ctx, q.root, pathOf("rejected"), "no"); err != nil {
		t.Fatal(err)
	}

	library, err := prompts.List(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	if library.Counts != (PromptCounts{Clean: 1, Repaired: 1, Rejected: 1}) || library.Finished != 3 || library.Enough {
		t.Errorf("aantallen = %+v (finished %d, enough %v)", library.Counts, library.Finished, library.Enough)
	}
	if r := promptOf(t, library, "agent/clean"); r.Outcome != PromptMerged || r.Rounds != 0 || r.Finished.IsZero() {
		t.Errorf("clean = %+v", r)
	} else if strings.Contains(r.Task, "hunter2secret") || !strings.Contains(r.Task, "Add a test") {
		t.Errorf("het geheim stond in de bewaarde opdracht, of de opdracht ging verloren: %q", r.Task)
	}
	if r := promptOf(t, library, "agent/repaired"); r.Outcome != PromptMerged || r.Rounds != 1 {
		t.Errorf("repaired = %+v", r)
	}
	if r := promptOf(t, library, "agent/rejected"); r.Outcome != PromptRejected {
		t.Errorf("rejected = %+v", r)
	}
}

func TestPromptLibraryKeepsAttemptsAndModel(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	prompts, _ := withPrompts(q)
	ctx := context.Background()

	paths, err := q.service.CreateAgents(ctx, q.root, NewAgents{Name: "best", Attempts: 2, Task: "Add a failing test first"})
	if err != nil {
		t.Fatal(err)
	}
	// Zonder opdracht valt er niets te bewaren.
	if _, err := q.service.CreateAgents(ctx, q.root, NewAgents{Name: "silent", Attempts: 1}); err != nil {
		t.Fatal(err)
	}

	prompts.recordModel(paths[1], " claude-opus-4 ")
	prompts.recordModel(filepath.Join(q.root, "elders"), "ignored")

	library, err := prompts.List(ctx, q.root)
	if err != nil || len(library.Records) != 2 {
		t.Fatalf("bibliotheek = %+v, %v", library, err)
	}
	if r := promptOf(t, library, "agent/best-1"); r.Model != "" || r.Outcome != PromptOpen {
		t.Errorf("poging 1 = %+v", r)
	}
	if r := promptOf(t, library, "agent/best-2"); r.Model != "claude-opus-4" {
		t.Errorf("poging 2 = %+v", r)
	}

	// Verwijderen kan, en een onbekende ID geeft een fout.
	id := library.Records[0].ID
	if err := prompts.Remove(ctx, q.root, id); err != nil {
		t.Fatal(err)
	}
	if err := prompts.Remove(ctx, q.root, id); err == nil {
		t.Error("tweede Remove gaf geen fout")
	}
}

func TestPromptLibraryOfCountsAndNeedsASample(t *testing.T) {
	t.Parallel()

	records := []settings.PromptRecord{
		{ID: "1", Outcome: PromptOpen},
		{ID: "2", Outcome: PromptMerged},
		{ID: "3", Outcome: PromptMerged, Rounds: 2},
		{ID: "4", Outcome: PromptRejected},
		{ID: "5", Outcome: PromptMerged},
	}
	library := PromptLibraryOf(records)

	if library.Counts != (PromptCounts{Open: 1, Clean: 2, Repaired: 1, Rejected: 1}) {
		t.Errorf("aantallen = %+v", library.Counts)
	}
	// De nieuwste eerst, de invoer blijft zoals hij was.
	if library.Records[0].ID != "5" || records[0].ID != "1" {
		t.Errorf("volgorde = %v, invoer = %v", library.Records[0].ID, records[0].ID)
	}
	// Vier afgeronde opdrachten zijn te weinig om iets te zeggen; vijf is genoeg.
	if library.Finished != 4 || library.Enough {
		t.Errorf("finished = %d, enough = %v", library.Finished, library.Enough)
	}
	records = append(records, settings.PromptRecord{ID: "6", Outcome: PromptRejected})
	if library := PromptLibraryOf(records); library.Finished != MinPromptSample || !library.Enough {
		t.Errorf("finished = %d, enough = %v", library.Finished, library.Enough)
	}
	if library := PromptLibraryOf(nil); library.Records == nil || library.Enough {
		t.Errorf("PromptLibraryOf(nil) = %#v", library)
	}
}

func TestPromptRecordTaskCapsLengthAndCount(t *testing.T) {
	t.Parallel()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	w := newWorktreeEnv(t)
	s := &PromptService{workspace: w.workspace, store: store}
	ctx := context.Background()
	main, err := s.mainOf(ctx, w.root)
	if err != nil {
		t.Fatal(err)
	}

	for i := range MaxPromptRecords + 5 {
		task := strings.Repeat("é", MaxPromptText+10)
		s.recordTask(ctx, w.root, task, []string{"agent/n" + strconv.Itoa(i)}, []string{filepath.Join(w.root, "n"+strconv.Itoa(i))})
	}

	records, _ := store.PromptRecords(main)
	if len(records) != MaxPromptRecords || records[0].Branch != "agent/n5" {
		t.Fatalf("%d opdrachten, eerste = %q", len(records), records[0].Branch)
	}
	if n := len([]rune(records[0].Task)); n != MaxPromptText {
		t.Errorf("opdracht is %d tekens", n)
	}

	// Dezelfde branch opnieuw vervangt zijn oude regel.
	s.recordTask(ctx, w.root, "Again with a new task", []string{"agent/n7"}, []string{"x"})
	records, _ = store.PromptRecords(main)
	if len(records) != MaxPromptRecords || records[len(records)-1].Task != "Again with a new task" {
		t.Errorf("%d opdrachten, laatste = %+v", len(records), records[len(records)-1])
	}
}
