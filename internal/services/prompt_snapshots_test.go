package services

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func promptSnapshots(e *env) []Snapshot {
	e.t.Helper()

	var prompts []Snapshot
	for _, snapshot := range e.snapshots() {
		if snapshot.Reason == SnapshotPrompt {
			prompts = append(prompts, snapshot)
		}
	}

	return prompts
}

func TestPromptSnapshotIsMadeEvenWithNothingToSave(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	ctx := context.Background()

	for _, prompt := range []string{"Voeg een test toe\nmet een tweede regel", "Ruim het op, token ghp_abcdefghijklmnopqrstuvwxyz0123456789"} {
		if hash, err := e.workspace.takePromptSnapshot(ctx, e.root, prompt); err != nil || hash == "" {
			t.Fatalf("snapshot = %q, %v, want one even for a clean worktree", hash, err)
		}
	}

	got := promptSnapshots(e)
	if len(got) != 2 {
		t.Fatalf("%d prompt snapshots, want 2: %+v", len(got), got)
	}
	// De nieuwste eerst, op één regel, zonder geheimen.
	if got[1].Prompt != "Voeg een test toe met een tweede regel" || strings.Contains(got[0].Prompt, "ghp_abcdefghijklmnopqrstuvwxyz0123456789") {
		t.Errorf("prompts = %q and %q", got[0].Prompt, got[1].Prompt)
	}
}

func TestRewindPutsTheFilesBackAndCanBeUndone(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.commit("b.txt", "bee\n")
	ctx := context.Background()
	snapshots := NewSnapshotService(e.workspace, nil)

	// Werk in uitvoering vóór de opdracht.
	e.write("a.txt", "een, half af\n")
	if _, err := e.workspace.takePromptSnapshot(ctx, e.root, "maak het af"); err != nil {
		t.Fatal(err)
	}
	point := promptSnapshots(e)[0]

	// De agent gaat de fout in: past a.txt en b.txt aan, voegt een bestand toe.
	e.write("a.txt", "een, helemaal fout\n")
	e.write("b.txt", "bee, ook fout\n")
	e.write("nieuw.txt", "door de agent\n")

	paths, err := snapshots.Rewind(ctx, e.root, e.root, point.Hash)
	if err != nil {
		t.Fatal(err)
	}

	if len(paths) != 3 {
		t.Errorf("rewound %v, want a.txt, b.txt and nieuw.txt", paths)
	}
	e.assertContent("a.txt", "een, half af\n")
	e.assertContent("b.txt", "bee\n")
	e.assertMissing("nieuw.txt")

	// De stand van vlak ervoor is bewaard, en het terugspoelen staat in Ongedaan maken.
	var saved bool
	for _, snapshot := range e.snapshots() {
		saved = saved || snapshot.Reason == SnapshotRestore
	}
	if !saved {
		t.Error("the state before the rewind must be saved as a snapshot")
	}
	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) == 0 || items[0].Kind != UndoRestoreSnapshot {
		t.Fatalf("undo list = %+v, %v", items, err)
	}
	if err := e.undo.Undo(ctx, e.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", "een, helemaal fout\n")
	e.assertContent("nieuw.txt", "door de agent\n")
}

func TestRewindToACleanPointRemovesAllUncommittedWork(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	ctx := context.Background()

	if _, err := e.workspace.takePromptSnapshot(ctx, e.root, "begin"); err != nil {
		t.Fatal(err)
	}
	point := promptSnapshots(e)[0]
	e.write("a.txt", "veranderd\n")
	e.write("nieuw.txt", "nieuw\n")

	if _, err := NewSnapshotService(e.workspace, nil).Rewind(ctx, e.root, e.root, point.Hash); err != nil {
		t.Fatal(err)
	}

	e.assertContent("a.txt", "een\n")
	e.assertMissing("nieuw.txt")
}

func TestRewindRefusesWhenHeadMovedOrTheSnapshotIsNotTheWorktrees(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	ctx := context.Background()
	snapshots := NewSnapshotService(e.workspace, nil)

	if _, err := e.workspace.takePromptSnapshot(ctx, e.root, "begin"); err != nil {
		t.Fatal(err)
	}
	point := promptSnapshots(e)[0]

	// Een commit sinds het punt: de bestanden van twee stappen zouden door elkaar komen.
	e.commit("b.txt", "bee\n")
	_, err := snapshots.Rewind(ctx, e.root, e.root, point.Hash)
	assertCode(t, err, CodeRewindHeadMoved)

	_, err = snapshots.Rewind(ctx, e.root, e.root, strings.Repeat("a", 40))
	assertCode(t, err, CodeNotFound)

	_, err = snapshots.Rewind(ctx, e.root, t.TempDir(), point.Hash)
	assertCode(t, err, CodeInvalidArgument)
}

func TestTheHookTellsWhoWatchesAboutAPrompt(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var got []string
	hooks := NewAgentHooks(filepath.Join(t.TempDir(), "hooks"), func(string, PromptState) {})
	hooks.onSubmit = func(terminal, prompt string) {
		mu.Lock()
		defer mu.Unlock()

		got = append(got, terminal+": "+prompt)
	}
	t.Cleanup(hooks.Close)

	file, err := hooks.Prepare("terminal-1")
	if err != nil {
		t.Fatal(err)
	}
	urls := hookFile(t, file)

	postHook(t, urls["UserPromptSubmit"], `{"prompt":"Schrijf een test","cwd":"/x"}`)
	postHook(t, urls["Stop"], `{"prompt":"hoort er niet bij"}`)

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0] != "terminal-1: Schrijf een test" {
		t.Errorf("onSubmit calls = %v", got)
	}
}
