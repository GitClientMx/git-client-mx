package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubtreeAddPullAndPush(t *testing.T) {
	t.Parallel()

	library := openRepo(t)
	library.commit("lib.txt", "een\n")
	library.git("branch", "-M", "main")

	e := openRepo(t)
	e.commit("a.txt", "app\n")
	ctx := context.Background()
	service := NewSyncService(e.workspace, nil)
	request := SubtreeRequest{Action: SubtreeAdd, Prefix: "vendor/lib/", Repository: library.root, Ref: "main", Squash: true}

	read := func(path string) string {
		t.Helper()

		content, err := os.ReadFile(filepath.Join(e.root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}

		return strings.ReplaceAll(string(content), "\r\n", "\n")
	}

	if err := service.Subtree(ctx, e.root, request); err != nil {
		t.Fatal(err)
	}
	if got := read("vendor/lib/lib.txt"); got != "een\n" {
		t.Errorf("na add: %q", got)
	}

	library.commit("lib.txt", "twee\n")
	request.Action = SubtreePull
	if err := service.Subtree(ctx, e.root, request); err != nil {
		t.Fatal(err)
	}
	if got := read("vendor/lib/lib.txt"); got != "twee\n" {
		t.Errorf("na pull: %q", got)
	}

	e.commit("vendor/lib/lib.txt", "drie\n")
	request.Action, request.Ref = SubtreePush, "terug"
	if err := service.Subtree(ctx, e.root, request); err != nil {
		t.Fatal(err)
	}
	library.git("cat-file", "-e", "terug:lib.txt")

	library.commit("lib.txt", "van daar\n")
	request.Action, request.Ref = SubtreePull, "main"
	assertCode(t, service.Subtree(ctx, e.root, request), CodeConflict)
}

func TestSubtreeRefusesUnsafeInput(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "app\n")
	ctx := context.Background()
	service := NewSyncService(e.workspace, nil)
	valid := SubtreeRequest{Action: SubtreePush, Prefix: "lib", Repository: "origin", Ref: "main"}

	for name, change := range map[string]func(*SubtreeRequest){
		"actie":      func(r *SubtreeRequest) { r.Action = "split" },
		"map buiten": func(r *SubtreeRequest) { r.Prefix = "../lib" },
		"forceren":   func(r *SubtreeRequest) { r.Ref = "+main" },
		"refspec":    func(r *SubtreeRequest) { r.Ref = "main:iets" },
		"optie":      func(r *SubtreeRequest) { r.Ref = "--force" },
	} {
		request := valid
		change(&request)
		if err := service.Subtree(ctx, e.root, request); errorCode(err) != CodeInvalidArgument && errorCode(err) != CodeInvalidBranch {
			t.Errorf("%s: %v", name, err)
		}
	}

	request := valid
	request.Repository = "ext::sh -c id"
	assertCode(t, service.Subtree(ctx, e.root, request), CodeUnsafeURL)
}
