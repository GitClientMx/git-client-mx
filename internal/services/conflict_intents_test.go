package services

import (
	"context"
	"fmt"
	"testing"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// conflictingWithMessages is conflicting met eigen commitberichten, en geeft de hash van de tip van feature.
func conflictingWithMessages(t *testing.T) (*env, string) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "een\ntwee\ndrie\n")
	e.git("switch", "--quiet", "-c", "feature")
	e.write("a.txt", "een\nTWEE van feature\ndrie\n")
	e.git("commit", "--quiet", "-am", "Add field x to the answer")
	e.git("switch", "--quiet", "main")
	e.write("a.txt", "een\ntwee van main\ndrie\n")
	e.git("commit", "--quiet", "-am", "Simplify the API")

	return e, e.rev("feature")
}

func TestConflictIntentsFromCommitMessages(t *testing.T) {
	t.Parallel()

	e, _ := conflictingWithMessages(t)
	ctx := context.Background()
	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)

	intents, err := e.conflicts.Intents(ctx, e.root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}

	if len(intents.Ours.Entries) != 1 || intents.Ours.Entries[0].Source != IntentFromMessage || intents.Ours.Entries[0].Text != "Simplify the API" {
		t.Errorf("Ours = %+v", intents.Ours)
	}
	if len(intents.Theirs.Entries) != 1 || intents.Theirs.Entries[0].Source != IntentFromMessage || intents.Theirs.Entries[0].Text != "Add field x to the answer" {
		t.Errorf("Theirs = %+v", intents.Theirs)
	}
	if intents.Theirs.Entries[0].Commit == "" || intents.Theirs.More != 0 {
		t.Errorf("Theirs = %+v", intents.Theirs)
	}
}

func TestConflictIntentsPreferNoteOverTaskOverMessage(t *testing.T) {
	t.Parallel()

	e, tip := conflictingWithMessages(t)
	ctx := context.Background()
	runner := git.NewRunner()

	// De opdracht van de agent-groep waar feature een poging van is.
	groups := &memoryGroups{}
	e.conflicts.groups = groups
	worktrees, err := runner.Worktrees(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if err := groups.SetAgentGroups(worktrees[0].Path, []settings.AgentGroup{{Name: "api", Task: "Make the API leaner", Created: time.Now(), Branches: []string{"feature"}}}); err != nil {
		t.Fatal(err)
	}

	assertCode(t, e.operations.Merge(ctx, e.root, "feature", false), CodeConflict)

	intents, err := e.conflicts.Intents(ctx, e.root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := intents.Theirs.Entries; len(got) != 1 || got[0].Source != IntentFromTask || got[0].Text != "Make the API leaner" || got[0].Commit != "" {
		t.Errorf("Theirs with a task = %+v", intents.Theirs)
	}
	if got := intents.Ours.Entries; len(got) != 1 || got[0].Source != IntentFromMessage {
		t.Errorf("Ours does not belong to the group: %+v", intents.Ours)
	}

	// Een intent-note gaat voor de opdracht.
	if err := runner.AppendNote(ctx, e.root, git.IntentNotes, tip, "Request: Add field x\nApproach: new optional field"); err != nil {
		t.Fatal(err)
	}
	intents, err = e.conflicts.Intents(ctx, e.root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := intents.Theirs.Entries; len(got) != 1 || got[0].Source != IntentFromNote || got[0].Text != "Add field x" || got[0].Approach != "new optional field" {
		t.Errorf("Theirs with a note = %+v", intents.Theirs)
	}
}

func TestConflictIntentsDuringRebase(t *testing.T) {
	t.Parallel()

	e, _ := conflictingWithMessages(t)
	ctx := context.Background()
	e.git("switch", "--quiet", "feature")
	assertCode(t, e.operations.Rebase(ctx, e.root, "main"), CodeConflict)

	// Bij een rebase is "ons" de basis waarop wordt opgebouwd, en "hun" de commit die wordt toegepast.
	intents, err := e.conflicts.Intents(ctx, e.root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := intents.Ours.Entries; len(got) != 1 || got[0].Text != "Simplify the API" {
		t.Errorf("Ours = %+v", intents.Ours)
	}
	if got := intents.Theirs.Entries; len(got) != 1 || got[0].Text != "Add field x to the answer" {
		t.Errorf("Theirs = %+v", intents.Theirs)
	}
}

func TestConflictIntentsErrorsWithoutConflict(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")

	if _, err := e.conflicts.Intents(context.Background(), e.root, "a.txt"); err == nil {
		t.Error("Intents zonder conflict lukte")
	}
}

func TestSideIntentsNeverInventsText(t *testing.T) {
	t.Parallel()

	// Geen note, geen opdracht en een leeg onderwerp: niets.
	got := sideIntents([]git.Commit{{Hash: "abcdef0123456789abcdef0123456789abcdef01", Subject: "  "}}, nil, "")
	if len(got.Entries) != 0 || got.More != 0 || got.Entries == nil {
		t.Errorf("sideIntents = %+v", got)
	}
	if got := sideIntents(nil, nil, ""); len(got.Entries) != 0 {
		t.Errorf("without commits: %+v", got)
	}

	// Meer dan maxSideIntents onderwerpen: de rest telt als More.
	var commits []git.Commit
	for i := range 5 {
		commits = append(commits, git.Commit{Hash: fmt.Sprintf("%040x", i+1), Subject: fmt.Sprint("subject ", i)})
	}
	got = sideIntents(commits, nil, "")
	if len(got.Entries) != maxSideIntents || got.More != 2 {
		t.Errorf("sideIntents = %+v", got)
	}

	// Dezelfde vraag in twee commits staat er één keer.
	notes := map[string]string{commits[0].Hash: "Request: same", commits[1].Hash: "Request: same"}
	if got := sideIntents(commits[:2], notes, "task"); len(got.Entries) != 1 || got.Entries[0].Source != IntentFromNote {
		t.Errorf("sideIntents with notes = %+v", got)
	}
}
