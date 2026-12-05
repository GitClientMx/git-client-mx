package services

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeepenAShallowClone(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	ctx := context.Background()
	origin := filepath.Join(t.TempDir(), "origin")
	runIn(t, filepath.Dir(origin), "init", "--quiet", "--initial-branch=main", origin)
	for _, name := range []string{"a", "b", "c", "d"} {
		commitIn(t, origin, name+".txt", name+"\n")
	}
	// file://, want git negeert --depth bij een gewoon pad.
	runIn(t, filepath.Dir(origin), "clone", "--quiet", "--depth", "1", "--", "file://"+filepath.ToSlash(origin), e.dir)
	repo, err := e.repos.Open(ctx, e.dir)
	if err != nil {
		t.Fatal(err)
	}
	e.root = repo.Root
	sync := NewSyncService(e.workspace, nil)

	assertShallow := func(want bool, commits string) {
		t.Helper()

		shallow, err := sync.Shallow(ctx, e.root)
		if err != nil {
			t.Fatal(err)
		}
		out, err := e.workspace.git.Read(ctx, e.root, "rev-list", "--count", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(out)); shallow != want || got != commits {
			t.Errorf("shallow = %v met %s commits, want %v met %s", shallow, got, want, commits)
		}
	}

	assertShallow(true, "1")
	assertCode(t, sync.Deepen(ctx, e.root, -1), CodeInvalidArgument)
	if err := sync.Deepen(ctx, e.root, 2); err != nil {
		t.Fatal(err)
	}
	assertShallow(true, "3")
	if err := sync.Deepen(ctx, e.root, 0); err != nil {
		t.Fatal(err)
	}
	assertShallow(false, "4")
	// Al compleet: niets te doen, ook al zou git --unshallow weigeren.
	if err := sync.Deepen(ctx, e.root, 0); err != nil {
		t.Errorf("Deepen op een complete clone: %v", err)
	}
}
