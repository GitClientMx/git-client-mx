package services

import (
	"context"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

func TestBranchListCountsAgainstHeadAndDeleteRemoteAndPushToWork(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	origin, second := t.TempDir(), t.TempDir()
	for _, dir := range []string{origin, second} {
		if _, err := git.NewRunner().Run(ctx, dir, "init", "--quiet", "--bare", "--initial-branch=main"); err != nil {
			t.Fatal(err)
		}
	}

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("remote", "add", "origin", origin)
	e.git("remote", "add", "tweede", second)
	e.git("push", "--quiet", "--set-upstream", "origin", "main")
	e.git("branch", "klaar")
	e.git("push", "--quiet", "origin", "klaar")
	e.commit("b.txt", "bee\n")

	branches := NewBranchService(e.workspace)
	list, err := branches.List(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]BranchInfo{}
	for _, b := range list.Branches {
		byName[b.Name] = b
	}
	if b := byName["klaar"]; b.BaseAhead != 0 || b.BaseBehind != 1 {
		t.Errorf("klaar = %+v, want merged and 1 behind", b)
	}
	if b := byName["origin/main"]; b.BaseBehind != 1 {
		t.Errorf("origin/main = %+v, want 1 behind", b)
	}
	for name := range byName {
		if strings.HasSuffix(name, "/HEAD") {
			t.Errorf("%s is no branch", name)
		}
	}

	if err := branches.DeleteRemote(ctx, e.root, "origin", "klaar"); err != nil {
		t.Fatal(err)
	}
	assertCode(t, branches.DeleteRemote(ctx, e.root, "origin", "klaar"), CodeInvalidArgument)
	assertCode(t, branches.DeleteRemote(ctx, e.root, "nergens", "main"), CodeInvalidArgument)

	sync := NewSyncService(e.workspace, nil)
	if err := sync.PushTo(ctx, e.root, "tweede"); err != nil {
		t.Fatal(err)
	}
	if out, err := git.NewRunner().Read(ctx, second, "rev-parse", "main"); err != nil || strings.TrimSpace(string(out)) != headHash(t, e) {
		t.Errorf("tweede/main = %q, %v; want HEAD", out, err)
	}
	if out, _ := git.NewRunner().Read(ctx, e.dir, "rev-parse", "--abbrev-ref", "main@{upstream}"); strings.TrimSpace(string(out)) != "origin/main" {
		t.Errorf("upstream = %q, want origin/main unchanged", out)
	}
	assertCode(t, sync.PushTo(ctx, e.root, "nergens"), CodeInvalidArgument)
}
