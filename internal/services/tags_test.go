package services

import (
	"context"
	"testing"
)

// taggedWithRemote geeft een repository met een geannoteerde tag v1 en een kale remote "origin" met main.
func taggedWithRemote(t *testing.T) (e *env, service *BranchService) {
	t.Helper()

	bare, _ := remoteWithACommit(t)
	e = openRepo(t)
	e.git("remote", "add", "origin", bare)
	e.git("fetch", "--quiet", "origin")
	e.git("reset", "--quiet", "--hard", "origin/main")
	e.git("tag", "-a", "-m", "versie 1", "v1")

	return e, NewBranchService(e.workspace)
}

func TestPushAndDeleteATagOnTheRemote(t *testing.T) {
	t.Parallel()

	e, service := taggedWithRemote(t)
	ctx := context.Background()

	there, err := service.RemoteTag(ctx, e.root, "origin", "v1")
	if err != nil || there.Object != "" {
		t.Fatalf("before the push = %+v, %v", there, err)
	}
	// Twee keer: de tweede keer staat dezelfde tag er al.
	for range 2 {
		if err := service.PushTag(ctx, e.root, "origin", "v1"); err != nil {
			t.Fatal(err)
		}
	}
	there, err = service.RemoteTag(ctx, e.root, "origin", "v1")
	if err != nil || !there.Same || there.Commit != headHash(t, e) || there.Object == there.Commit {
		t.Fatalf("after the push = %+v, %v", there, err)
	}

	// Een andere tag onder dezelfde naam wordt niet overschreven.
	e.git("tag", "-f", "-a", "-m", "opnieuw", "v1")
	assertCode(t, service.PushTag(ctx, e.root, "origin", "v1"), CodeTagOnRemote)

	// Met een verouderde verwachting gaat er niets weg.
	assertCode(t, service.DeleteRemoteTag(ctx, e.root, "origin", "v1", headHash(t, e)), CodeStalePush)
	if err := service.DeleteRemoteTag(ctx, e.root, "origin", "v1", there.Object); err != nil {
		t.Fatal(err)
	}
	if after, err := service.RemoteTag(ctx, e.root, "origin", "v1"); err != nil || after.Object != "" {
		t.Errorf("after deleting = %+v, %v", after, err)
	}

	assertCode(t, service.PushTag(ctx, e.root, "origin", "bestaat-niet"), CodeNotFound)
	assertCode(t, service.PushTag(ctx, e.root, "elders", "v1"), CodeInvalidArgument)
}

func TestDeleteTagCanBeUndone(t *testing.T) {
	t.Parallel()

	e, service := taggedWithRemote(t)
	ctx := context.Background()
	undo := NewUndoService(e.workspace)

	before, err := e.workspace.git.TagObject(ctx, e.root, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteTag(ctx, e.root, "v1"); err != nil {
		t.Fatal(err)
	}
	assertCode(t, service.DeleteTag(ctx, e.root, "v1"), CodeNotFound)

	actions, err := undo.List(ctx, e.root)
	if err != nil || len(actions) == 0 || actions[0].Kind != UndoDeleteTag || actions[0].Blocked != "" {
		t.Fatalf("undo list = %+v, %v", actions, err)
	}
	if err := undo.Undo(ctx, e.root, actions[0].ID); err != nil {
		t.Fatal(err)
	}
	if after, err := e.workspace.git.TagObject(ctx, e.root, "v1"); err != nil || after != before {
		t.Errorf("after undo = %q, %v, want the same tag object %q", after, err, before)
	}
}
