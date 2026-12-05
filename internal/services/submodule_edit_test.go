package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (s *submoduleEnv) assertGone(path string) {
	s.t.Helper()

	if _, err := os.Stat(filepath.Join(s.root, filepath.FromSlash(path))); !os.IsNotExist(err) {
		s.t.Errorf("%s bestaat nog: %v", path, err)
	}
}

func TestSubmoduleServiceAddAndRemove(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	ctx := context.Background()
	url := "file://" + filepath.ToSlash(s.lib)

	if err := s.submodules.Add(ctx, s.root, SubmoduleRequest{URL: url, Path: `extra\lib`, Branch: "main"}); err != nil {
		t.Fatal(err)
	}
	out, err := s.workspace.git.Read(ctx, s.root, "diff", "--cached", "--name-only")
	if err != nil {
		t.Fatal(err)
	}
	if staged := string(out); !strings.Contains(staged, "extra/lib") || !strings.Contains(staged, ".gitmodules") {
		t.Errorf("gestaged = %q", staged)
	}

	// Nog niet gecommit verwijderen kan ook.
	if err := s.submodules.Remove(ctx, s.root, "extra/lib"); err != nil {
		t.Fatal(err)
	}
	s.assertGone("extra/lib")
	s.assertStatus()

	// De repository bleef in .git/modules: hetzelfde adres hergebruikt hem, een ander niet.
	err = s.submodules.Add(ctx, s.root, SubmoduleRequest{URL: url + "/", Path: "extra/lib"})
	assertCode(t, err, CodeSubmoduleRefused)
	s.assertGone("extra/lib")
	if err := s.submodules.Add(ctx, s.root, SubmoduleRequest{URL: url, Path: "extra/lib"}); err != nil {
		t.Fatal(err)
	}
}

func TestSubmoduleServiceAddLeavesNothingWhenItFails(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	ctx := context.Background()
	url := "file://" + filepath.ToSlash(s.lib)

	err := s.submodules.Add(ctx, s.root, SubmoduleRequest{URL: url, Path: "nieuw", Branch: "bestaat-niet"})
	if err == nil {
		t.Fatal("een branch die niet bestaat hoort te mislukken")
	}
	s.assertGone("nieuw")
	s.assertGone(".git/modules/nieuw")
	s.assertStatus()

	assertCode(t, s.submodules.Add(ctx, s.root, SubmoduleRequest{URL: "ext::sh -c id", Path: "x"}), CodeUnsafeURL)
	assertCode(t, s.submodules.Add(ctx, s.root, SubmoduleRequest{URL: url, Path: "../buiten"}), CodeInvalidArgument)
	assertCode(t, s.submodules.Add(ctx, s.root, SubmoduleRequest{URL: url, Path: "readme.txt"}), CodeSubmoduleRefused)
}

func TestSubmoduleServiceRemoveKeepsUncommittedWork(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	ctx := context.Background()
	if err := s.submodules.Update(ctx, s.root, nil); err != nil {
		t.Fatal(err)
	}

	s.write("sub/lib/a.txt", "bezig\n")
	assertCode(t, s.submodules.Remove(ctx, s.root, "sub/lib"), CodeSubmoduleRefused)
	s.assertContent("sub/lib/a.txt", "bezig\n")
	assertCode(t, s.submodules.Remove(ctx, s.root, "readme.txt"), CodeNotFound)

	s.write("sub/lib/a.txt", "a\n")
	if err := s.submodules.Remove(ctx, s.root, "sub/lib"); err != nil {
		t.Fatal(err)
	}
	s.assertGone("sub/lib")
	if list := s.list(); len(list) != 0 {
		t.Errorf("List = %+v", list)
	}
	if _, err := os.Stat(filepath.Join(s.root, ".git", "modules", "sub", "lib")); err != nil {
		t.Errorf("de repository van de submodule hoort te blijven: %v", err)
	}
}
