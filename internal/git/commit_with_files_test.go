package git

import (
	"context"
	"strings"
	"testing"
)

func TestCommitWithFilesAddsFilesWithoutTouchingTheWorktreeOrTheIndex(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	parent := commit(t, dir, "a.txt", "a\n")
	write(t, dir, "untracked.txt", "mine\n")
	runner := NewRunner()
	ctx := context.Background()

	got, err := runner.CommitWithFiles(ctx, dir, parent, map[string][]byte{
		"pkg/a_test.go": []byte("package pkg\n"),
		"a.txt":         []byte("replaced\n"),
	}, "test: found by the adversary\n\nbody")
	if err != nil {
		t.Fatal(err)
	}

	if out := string(git(t, dir, "show", got+":pkg/a_test.go")); out != "package pkg\n" {
		t.Errorf("nieuw bestand = %q", out)
	}
	if out := string(git(t, dir, "show", got+":a.txt")); out != "replaced\n" {
		t.Errorf("bestaand pad hoort vervangen te worden: %q", out)
	}
	if out := trim(git(t, dir, "rev-parse", got+"^")); out != parent {
		t.Errorf("ouder = %s, verwacht %s", out, parent)
	}
	if out := trim(git(t, dir, "log", "-1", "--format=%an|%s", got)); out != "Git Client MX|test: found by the adversary" {
		t.Errorf("commit = %q", out)
	}

	// De gebruiker merkt niets: HEAD, de branches, de index en de werkmap zijn hetzelfde.
	if out := trim(git(t, dir, "rev-parse", "HEAD")); out != parent {
		t.Errorf("HEAD verschoof naar %s", out)
	}
	if out := trim(git(t, dir, "branch", "--format=%(refname:short)")); out != "main" {
		t.Errorf("branches = %q", out)
	}
	if out := trim(git(t, dir, "status", "--porcelain")); out != "?? untracked.txt" {
		t.Errorf("status = %q", out)
	}
	if out := string(git(t, dir, "show", parent+":a.txt")); out != "a\n" {
		t.Errorf("de ouder is veranderd: %q", out)
	}
}

func TestCommitWithFilesRejectsBadInput(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	parent := commit(t, dir, "a.txt", "a\n")
	runner := NewRunner()
	ctx := context.Background()

	for _, name := range []string{"", "/abs", "../x", "a/../../x", ".git/config", ".GIT/config", "a//b", `a\b`, ".", "a/", "x\x00y"} {
		if _, err := runner.CommitWithFiles(ctx, dir, parent, map[string][]byte{name: []byte("x")}, "m"); err == nil {
			t.Errorf("pad %q hoort afgewezen te worden", name)
		}
	}
	if _, err := runner.CommitWithFiles(ctx, dir, parent, nil, "m"); err == nil {
		t.Error("zonder bestanden hoort een fout te geven")
	}
	if _, err := runner.CommitWithFiles(ctx, dir, "--output=x", map[string][]byte{"a": []byte("x")}, "m"); err == nil {
		t.Error("een ouder die geen hash is, hoort afgewezen te worden")
	}
	if out := trim(git(t, dir, "status", "--porcelain")); strings.TrimSpace(out) != "" {
		t.Errorf("een afgewezen aanroep liet sporen na: %q", out)
	}
}
