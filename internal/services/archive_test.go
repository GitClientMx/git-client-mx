package services

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSaveArchiveHoldsTheFilesOfThatCommit(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	first := headHash(t, e)
	e.commit("b.txt", "twee\n")
	service := NewPatchService(e.workspace)
	dir := t.TempDir()
	file := filepath.Join(dir, "werk.zip")

	if err := service.SaveArchive(ctx, e.root, first, file); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range archive.File {
		names = append(names, f.Name)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names, []string{"a.txt"}) {
		t.Errorf("names = %v", names)
	}

	assertCode(t, service.SaveArchive(ctx, e.root, "main", filepath.Join(dir, "x.rar")), CodeInvalidArgument)
	assertCode(t, service.SaveArchive(ctx, e.root, "main", "x.zip"), CodeInvalidArgument)
	assertCode(t, service.SaveArchive(ctx, e.root, "main", filepath.Join(e.root, ".git", "x.zip")), CodeInvalidArgument)
	if err := service.SaveArchive(ctx, e.root, "main", filepath.Join(dir, "alles.tar.gz")); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Errorf("er hoort niets tijdelijks achter te blijven: %v, %v", entries, err)
	}
}

func TestSaveBundleCanBeCloned(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\n")
	e.git("branch", "ander")
	e.git("tag", "v1")
	service := NewPatchService(e.workspace)
	dir := t.TempDir()
	all := filepath.Join(dir, "alles.bundle")
	one := filepath.Join(dir, "een.bundle")

	if err := service.SaveBundle(ctx, e.root, "", all); err != nil {
		t.Fatal(err)
	}
	if err := service.SaveBundle(ctx, e.root, "refs/heads/ander", one); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string][]string{all: {"refs/heads/ander", "refs/heads/main", "refs/tags/v1"}, one: {"refs/heads/ander"}} {
		out, err := e.workspace.git.Read(ctx, e.root, "bundle", "list-heads", file)
		if err != nil {
			t.Fatal(err)
		}
		for _, ref := range want {
			if !strings.Contains(string(out), ref) {
				t.Errorf("%s mist %s: %s", file, ref, out)
			}
		}
		if file == one && strings.Contains(string(out), "refs/heads/main") {
			t.Errorf("een.bundle hoort alleen ander te hebben: %s", out)
		}
	}
	e.git("clone", "--quiet", all, filepath.Join(dir, "kloon"))

	assertCode(t, service.SaveBundle(ctx, e.root, "--all", all), CodeInvalidArgument)
	assertCode(t, service.SaveBundle(ctx, e.root, "", filepath.Join(dir, "x.zip")), CodeInvalidArgument)
}
