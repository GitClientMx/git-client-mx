package services

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

// lessonEvent is een afwijzing met woorden van de gebruiker, zodat ook de bestanden meetellen.
func lessonEvent(id string, smells []string, files ...string) settings.LessonEvent {
	return settings.LessonEvent{ID: id, Kind: LessonRejected, Note: "Not like this", Smells: smells, Files: files}
}

func TestLessonsOfGroupsOnSmellAndFile(t *testing.T) {
	t.Parallel()

	events := []settings.LessonEvent{
		lessonEvent("1", []string{"skipped-test"}, "a.go", "x.go"),
		lessonEvent("2", []string{"skipped-test", "suppressed"}, "a.go"),
		lessonEvent("3", []string{"skipped-test"}, "b.go"),
		lessonEvent("4", nil, "a.go"),
		lessonEvent("5", []string{"suppressed"}, "c.go"),
	}

	list := LessonsOf(events)

	// De nieuwste eerst, en de invoer is niet omgekeerd.
	if list.Events[0].ID != "5" || events[0].ID != "1" {
		t.Errorf("volgorde = %v, invoer = %v", list.Events[0].ID, events[0].ID)
	}

	var keys []string
	for _, c := range list.Candidates {
		keys = append(keys, c.Key+"="+strconv.Itoa(c.Count))
	}
	// Eén gebeurtenis in een groep is geen kandidaat (x.go, b.go, c.go); gelijke aantallen op sleutel.
	want := []string{"file:a.go=3", "smell:skipped-test=3", "smell:suppressed=2"}
	if !slices.Equal(keys, want) {
		t.Fatalf("kandidaten = %v, wil %v", keys, want)
	}

	for _, c := range list.Candidates {
		if c.Enough != (c.Count >= MinLessonEvents) {
			t.Errorf("%s: Enough = %v bij %d", c.Key, c.Enough, c.Count)
		}
	}
	if got := list.Candidates[0].EventIDs; !slices.Equal(got, []string{"4", "2", "1"}) {
		t.Errorf("EventIDs = %v", got)
	}
}

func TestLessonsOfCountsFilesOnlyWhereTheUserSaidSomething(t *testing.T) {
	t.Parallel()

	events := []settings.LessonEvent{
		// Zonder woorden: de smell telt, de bestanden die de branch veranderde niet.
		{ID: "1", Kind: LessonSmell, Smells: []string{"suppressed"}, Files: []string{"models.ts", "a.go"}},
		{ID: "2", Kind: LessonSmell, Smells: []string{"suppressed"}, Files: []string{"models.ts"}},
		{ID: "3", Kind: LessonRejected, Files: []string{"models.ts", "a.go"}},
		// Met woorden, of buiten de opdracht aangewezen: de bestanden tellen.
		{ID: "4", Kind: LessonRepair, Note: "Use the logger", Files: []string{"a.go"}},
		{ID: "5", Kind: LessonComment, Note: "Not here", Files: []string{"a.go"}},
		{ID: "6", Kind: LessonScope, Files: []string{"a.go"}},
	}

	var keys []string
	for _, c := range LessonsOf(events).Candidates {
		keys = append(keys, c.Key+"="+strconv.Itoa(c.Count))
	}
	// models.ts veranderde in drie gebeurtenissen, maar de gebruiker zei er niets bij: geen patroon.
	want := []string{"file:a.go=3", "smell:suppressed=2"}
	if !slices.Equal(keys, want) {
		t.Fatalf("kandidaten = %v, wil %v", keys, want)
	}
}

func TestLessonsOfCountsAnEventOncePerGroup(t *testing.T) {
	t.Parallel()

	list := LessonsOf([]settings.LessonEvent{lessonEvent("1", []string{"suppressed", "suppressed"}, "a.go", "a.go")})
	if len(list.Candidates) != 0 {
		t.Errorf("één gebeurtenis gaf kandidaten: %+v", list.Candidates)
	}
	if list := LessonsOf(nil); list.Events == nil || list.Candidates == nil || len(list.Events) != 0 {
		t.Errorf("LessonsOf(nil) = %#v", list)
	}
}

func withLessons(q *queueEnv) *LessonService {
	q.t.Helper()

	store := settings.NewStore(filepath.Join(q.t.TempDir(), "settings.json"))

	return NewLessonService(q.workspace, store, q.queue)
}

func TestRejectNotesTheReasonAndTakesTheBranchOutOfTheQueue(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("one", QueueReady))

	if err := q.queue.NoteRound(ctx, q.root, one, "  "); err == nil {
		t.Error("NoteRound zonder tekst gaf geen fout")
	}
	if err := q.queue.NoteRound(ctx, q.root, one, "Used fmt.Println, not the logger"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Reject(ctx, q.root, one, "Still prints to stdout"); err != nil {
		t.Fatal(err)
	}

	list, err := q.queue.List(ctx, q.root)
	if err != nil || len(list.Items) != 0 {
		t.Fatalf("wachtrij na Reject = %+v, %v", list.Items, err)
	}

	got, err := lessons.List(ctx, q.root)
	if err != nil || len(got.Events) != 2 {
		t.Fatalf("List = %+v, %v", got, err)
	}
	rejected, repair := got.Events[0], got.Events[1]
	if rejected.Kind != LessonRejected || rejected.Note != "Still prints to stdout" || rejected.Branch != "agent/one" {
		t.Errorf("afwijzing = %+v", rejected)
	}
	if repair.Kind != LessonRepair || !slices.Equal(repair.Files, []string{"b.txt"}) || !slices.Equal(rejected.Files, []string{"b.txt"}) {
		t.Errorf("herstelronde = %+v", repair)
	}
	if rejected.ID == "" || rejected.ID == repair.ID || rejected.At.IsZero() {
		t.Errorf("ID of tijd ontbreekt: %+v %+v", rejected, repair)
	}

	// Verwijderen kan, en een onbekende ID geeft een fout.
	if err := lessons.Remove(ctx, q.root, repair.ID); err != nil {
		t.Fatal(err)
	}
	if err := lessons.Remove(ctx, q.root, repair.ID); err == nil {
		t.Error("tweede Remove gaf geen fout")
	}
	if got, _ := lessons.List(ctx, q.root); len(got.Events) != 1 {
		t.Errorf("events na Remove = %+v", got.Events)
	}
}

func TestRejectWithoutLessonServiceStillRemoves(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar", itemState("one", QueueReady))

	if err := q.queue.NoteRound(ctx, q.root, one, "x"); err == nil {
		t.Error("NoteRound zonder store gaf geen fout")
	}
	var rejected []string
	q.queue.rejected.add(func(path string) { rejected = append(rejected, path) })
	if err := q.queue.Reject(ctx, q.root, one, "x"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Reject(ctx, q.root, one, "x"); err == nil {
		t.Error("Reject van een branch die er niet staat gaf geen fout")
	}
	if !slices.Equal(rejected, []string{one}) {
		t.Errorf("wie meeluistert hoort de afgewezen worktree één keer: %v", rejected)
	}
}

func TestLessonRecordCapsTheStore(t *testing.T) {
	t.Parallel()

	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	s := &LessonService{store: store}

	for i := range MaxLessonEvents + 5 {
		note := strings.Repeat("é", MaxLessonNote+10)
		if err := s.record("/repo", settings.LessonEvent{Kind: LessonRejected, Branch: strconv.Itoa(i), Note: note}); err != nil {
			t.Fatal(err)
		}
	}

	events, _ := store.LessonEvents("/repo")
	if len(events) != MaxLessonEvents || events[0].Branch != "5" {
		t.Errorf("%d events, eerste = %q", len(events), events[0].Branch)
	}
	if n := len([]rune(events[0].Note)); n != MaxLessonNote {
		t.Errorf("tekst is %d tekens", n)
	}
}

func TestNoteScopeRejectionRecordsAnEventAndChecksTheInput(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	ctx := context.Background()

	if err := lessons.NoteScopeRejection(ctx, q.root, "agent/one", []string{"go.sum", "docs/a.md", "go.sum"}, "  I did not ask for this  "); err != nil {
		t.Fatal(err)
	}
	events, err := lessons.Events(ctx, q.root)
	if err != nil || len(events) != 1 {
		t.Fatalf("events = %+v, %v", events, err)
	}
	got := events[0]
	if got.Kind != LessonScope || got.Branch != "agent/one" || got.Note != "I did not ask for this" || len(got.Files) != 2 || got.ID == "" || got.At.IsZero() {
		t.Errorf("gebeurtenis = %+v", got)
	}

	// Hetzelfde bestand een tweede keer buiten de opdracht wordt een kandidaat-regel.
	if err := lessons.NoteScopeRejection(ctx, q.root, "agent/two", []string{"go.sum"}, ""); err != nil {
		t.Fatal(err)
	}
	list, _ := lessons.List(ctx, q.root)
	if len(list.Candidates) != 1 || list.Candidates[0].Key != "file:go.sum" || list.Candidates[0].Count != 2 {
		t.Errorf("kandidaten = %+v", list.Candidates)
	}

	for name, call := range map[string]func() error{
		"geen branch":  func() error { return lessons.NoteScopeRejection(ctx, q.root, "  ", []string{"a"}, "") },
		"geen bestand": func() error { return lessons.NoteScopeRejection(ctx, q.root, "b", nil, "") },
		"pad omhoog":   func() error { return lessons.NoteScopeRejection(ctx, q.root, "b", []string{"../x"}, "") },
		"te veel": func() error {
			files := make([]string, MaxScopeRejectionFiles+1)
			for i := range files {
				files[i] = "f" + strconv.Itoa(i)
			}

			return lessons.NoteScopeRejection(ctx, q.root, "b", files, "")
		},
	} {
		if err := call(); err == nil {
			t.Errorf("%s: hoort een fout te geven", name)
		}
	}
	if events, _ := lessons.Events(ctx, q.root); len(events) != 2 {
		t.Errorf("een afgewezen aanroep noteerde toch iets: %d gebeurtenissen", len(events))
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

	// Zonder woorden staat de merge niet op het bord, maar hij blijft bewaard voor get_lessons.
	got, err := lessons.List(ctx, q.root)
	if err != nil || len(got.Events) != 1 || len(got.Notes) != 0 {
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
