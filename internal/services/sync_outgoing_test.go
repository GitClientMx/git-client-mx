package services

import (
	"context"
	"testing"

	"git-client-mx/internal/git"
)

func TestOutgoingSaysWhatGoesOutAndPushUpToPushesPartOfIt(t *testing.T) {
	t.Parallel()

	remote := t.TempDir()
	if _, err := git.NewRunner().Run(context.Background(), remote, "init", "--quiet", "--bare", "--initial-branch=main"); err != nil {
		t.Fatal(err)
	}
	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("remote", "add", "origin", remote)
	e.git("push", "--quiet", "--set-upstream", "origin", "main")
	e.commit("a.txt", "een\ntwee\n")
	middle := headHash(t, e)
	e.commit("token.txt", "token = ghp_Q8vL2mXz7RtK4nBw9YcD3hFa6JsE1uPo5GxT\n")

	service := NewSyncService(e.workspace, nil)
	ctx := context.Background()

	out, err := service.Outgoing(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if out.Branch != "main" || out.Upstream != "origin/main" || out.Remote != "origin" || out.Behind != 0 || len(out.Base) != 40 {
		t.Errorf("outgoing = %+v", out)
	}
	if len(out.Commits) != 2 || out.Commits[1].Hash != middle || out.Commits[1].Added != 1 || out.Commits[0].Agent {
		t.Errorf("commits = %+v, want the two new ones, the newest first", out.Commits)
	}
	if len(out.Files) != 2 || out.Files[0].Path != "a.txt" || out.Added != 2 {
		t.Errorf("files = %+v (+%d), want a.txt and token.txt", out.Files, out.Added)
	}
	if len(out.Secrets) == 0 || out.Secrets[0].Path != "token.txt" {
		t.Errorf("secrets = %+v, want the token in token.txt", out.Secrets)
	}

	if err := service.PushUpTo(ctx, e.root, middle); err != nil {
		t.Fatal(err)
	}
	after, err := service.Outgoing(ctx, e.root)
	if err != nil || len(after.Commits) != 1 {
		t.Errorf("after pushing up to the middle commit: %+v, %v; want 1 commit left", after.Commits, err)
	}

	assertCode(t, service.PushUpTo(ctx, e.root, middle), CodeInvalidArgument)
	assertCode(t, service.PushUpTo(ctx, e.root, "HEAD"), CodeInvalidArgument)
}
