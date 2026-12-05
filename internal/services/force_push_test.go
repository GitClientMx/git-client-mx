package services

import (
	"context"
	"testing"
)

// divergedAfterAmend geeft een repository met een gepushte commit die daarna geamend is, en de andere werkmap die naar
// dezelfde remote pusht.
func divergedAfterAmend(t *testing.T) (e, other *env) {
	t.Helper()

	bare, other := remoteWithACommit(t)
	e = openRepo(t)
	e.git("remote", "add", "origin", bare)
	e.git("fetch", "--quiet", "origin")
	e.git("reset", "--quiet", "--hard", "origin/main")
	e.git("branch", "--set-upstream-to=origin/main")
	e.commit("b.txt", "een\n")
	e.git("push", "--quiet")
	e.git("commit", "--quiet", "--amend", "-m", "beter bericht")

	return e, other
}

func TestForcePushNeedsTheRemoteTheUserSaw(t *testing.T) {
	t.Parallel()

	e, other := divergedAfterAmend(t)
	service := NewSyncService(e.workspace, nil)
	ctx := context.Background()

	plan, err := service.ForcePushPlan(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Upstream != "origin/main" || plan.Ahead != 1 || !plan.DefaultBranch || plan.Head != headHash(t, e) {
		t.Errorf("plan = %+v", plan)
	}
	if len(plan.Dropped) != 1 || !plan.Dropped[0].Rewritten {
		t.Fatalf("dropped = %+v, want the amended commit, marked as rewritten", plan.Dropped)
	}

	// Iemand anders pusht na het voorbeeld; ook een fetch daarna (zoals vanzelf ophalen) verandert niets aan de lease.
	other.git("pull", "--quiet", "origin", "main")
	other.commit("c.txt", "van een ander\n")
	other.git("push", "--quiet", "origin", "main")
	theirs := headHash(t, other)
	e.git("fetch", "--quiet", "origin")

	assertCode(t, service.ForcePush(ctx, e.root, plan.Head, plan.Expect), CodeStalePush)

	again, err := service.ForcePushPlan(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if again.Expect != theirs || len(again.Dropped) != 2 || again.Dropped[0].Hash != theirs || again.Dropped[0].Rewritten {
		t.Fatalf("plan after their push = %+v, want their commit as lost", again)
	}
	if err := service.ForcePush(ctx, e.root, again.Head, again.Expect); err != nil {
		t.Fatal(err)
	}

	after, err := service.ForcePushPlan(ctx, e.root)
	if err != nil || after.Expect != headHash(t, e) || len(after.Dropped) != 0 {
		t.Errorf("after the force push = %+v, %v", after, err)
	}
}

func TestForcePushRefusesAMovedHeadAndAnotherPushTarget(t *testing.T) {
	t.Parallel()

	e, _ := divergedAfterAmend(t)
	service := NewSyncService(e.workspace, nil)
	ctx := context.Background()

	plan, err := service.ForcePushPlan(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	e.commit("d.txt", "na het voorbeeld\n")
	assertCode(t, service.ForcePush(ctx, e.root, plan.Head, plan.Expect), CodeStalePush)

	// Een eigen branch die origin/main volgt: forceren daarheen zou main overschrijven.
	e.git("switch", "--quiet", "--create", "eigen", "--track", "origin/main")
	_, err = service.ForcePushPlan(ctx, e.root)
	assertCode(t, err, CodePushElsewhere)
}
