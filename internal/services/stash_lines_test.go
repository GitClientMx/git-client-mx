package services

import (
	"context"
	"strings"
	"testing"
)

func TestStashLinesTakesOnlyTheChosenHunk(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	lines := func(first, last string) string {
		return first + "\n" + strings.Repeat("x\n", 20) + last + "\n"
	}
	e.commit("a.txt", lines("een", "twee"))
	e.commit("b.txt", "b\n")
	e.write("a.txt", lines("EEN", "TWEE"))
	// Iets anders dat gestaged is, blijft buiten de stash en staat daarna nog gestaged.
	e.write("b.txt", "B\n")
	e.git("add", "b.txt")

	diff, err := e.workspace.git.DiffWorktree(ctx, e.root, "a.txt")
	if err != nil || len(diff.Hunks) != 2 {
		t.Fatalf("diff = %+v, %v", diff, err)
	}
	second := []LineSelection{{Hunk: 1, Header: diff.Hunks[1].Header}}
	for i, line := range diff.Hunks[1].Lines {
		if line.Content != "x" {
			second[0].Lines = append(second[0].Lines, i)
		}
	}

	service := NewStashService(e.workspace)
	stash, err := service.PushLines(ctx, e.root, "alleen onder", "a.txt", second)
	if err != nil {
		t.Fatal(err)
	}
	e.assertContent("a.txt", lines("EEN", "twee"))
	e.assertStatus("/modified a.txt", "modified/ b.txt")
	if got := e.rev(stash.Hash + ":a.txt"); got == e.rev("HEAD:a.txt") {
		t.Error("de stash hoort de gekozen regels te hebben")
	}
	if e.rev(stash.Hash+":b.txt") != e.rev("HEAD:b.txt") {
		t.Error("het gestagede bestand hoort niet in de stash")
	}

	e.git("restore", "a.txt")
	e.git("stash", "apply", "--quiet", stash.Hash)
	e.assertContent("a.txt", lines("een", "TWEE"))
}

func TestStashLinesRefusesWhatBuildsOnStagedChanges(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.write("a.txt", "gestaged\n")
	e.git("add", "a.txt")
	e.write("a.txt", "daarna\n")

	diff, err := e.workspace.git.DiffWorktree(ctx, e.root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	selection := []LineSelection{{Hunk: 0, Header: diff.Hunks[0].Header, Lines: []int{0, 1}}}
	service := NewStashService(e.workspace)
	_, err = service.PushLines(ctx, e.root, "", "a.txt", selection)
	assertCode(t, err, CodeStashNeedsStaged)
	e.assertContent("a.txt", "daarna\n")
	e.write("nieuw.txt", "n\n")
	_, err = service.PushLines(ctx, e.root, "", "nieuw.txt", selection)
	assertCode(t, err, CodePartial)
}
