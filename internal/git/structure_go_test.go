package git

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// goBody is een functie die lang genoeg is om als dezelfde functie herkend te worden.
func goBody(name string) string {
	return "func " + name + "(values []int) int {\n\ttotal := 0\n\tfor _, v := range values {\n\t\ttotal += v * 2\n\t}\n\n\treturn total\n}\n"
}

func TestStructureFunctions(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "a.go", "package x\n\n"+goBody("Sum")+"\n"+goBody("Keep")+"\n"+strings.ReplaceAll(goBody("Move"), "* 2", "* 3"))
	write(t, dir, "b.go", "package x\n")
	commit(t, dir, "base.txt", "base\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "setup")

	// Sum wordt Total, Move gaat naar b.go (met nieuw commentaar), Keep blijft.
	write(t, dir, "a.go", "package x\n\n"+goBody("Total")+"\n"+goBody("Keep"))
	write(t, dir, "b.go", "package x\n\n// Move is verplaatst.\n"+strings.ReplaceAll(goBody("Move"), "* 2", "* 3"))

	got, err := NewRunner().StructureWorktree(context.Background(), dir, false)
	if err != nil {
		t.Fatal(err)
	}

	want := []FunctionChange{
		{Kind: "renamed", Name: "Total", OldName: "Sum", OldPath: "a.go", NewPath: "a.go"},
		{Kind: "moved", Name: "Move", OldName: "Move", OldPath: "a.go", NewPath: "b.go"},
	}
	if !reflect.DeepEqual(got.Functions, want) {
		t.Errorf("Functions = %+v, want %+v", got.Functions, want)
	}

	// Dezelfde wijziging als commit.
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "refactor")
	head := strings.TrimSpace(string(git(t, dir, "rev-parse", "HEAD")))
	parents := []string{strings.TrimSpace(string(git(t, dir, "rev-parse", "HEAD~1")))}

	got, err = NewRunner().StructureCommit(context.Background(), dir, head, parents)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Functions, want) {
		t.Errorf("commit Functions = %+v, want %+v", got.Functions, want)
	}
}

func TestStructureFunctionsAmbiguous(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "a.go", "package x\n\n"+goBody("One"))
	commit(t, dir, "base.txt", "base\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "setup")

	// Twee nieuwe functies met dezelfde tekst: niet zeker welke de hernoeming is.
	write(t, dir, "a.go", "package x\n\n"+goBody("Two")+"\n"+goBody("Three"))

	got, err := NewRunner().StructureWorktree(context.Background(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Functions) != 0 {
		t.Errorf("Functions = %+v, want none", got.Functions)
	}
}
