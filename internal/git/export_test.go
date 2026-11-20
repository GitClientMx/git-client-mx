package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestExportCommitLeavesTheRepositoryAlone(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()
	ctx := context.Background()

	first := commit(t, dir, "a.txt", "een\n")
	write(t, dir, filepath.Join("sub", "b.txt"), "bee\n")
	git(t, dir, "add", "--", "sub/b.txt")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "sub")
	second := commit(t, dir, "a.txt", "twee\n")

	headBefore := trim(git(t, dir, "rev-parse", "HEAD"))
	statusBefore := string(git(t, dir, "status", "--porcelain"))

	// De eerste commit komt in een andere map, terwijl de werkmap op de tweede staat.
	out := filepath.Join(t.TempDir(), "export")
	if err := r.ExportCommit(ctx, dir, first, out); err != nil {
		t.Fatal(err)
	}

	if data, err := os.ReadFile(filepath.Join(out, "a.txt")); err != nil || string(data) != "een\n" {
		t.Errorf("a.txt in de export = %q, %v; het hoort de eerste commit te zijn", data, err)
	}
	if _, err := os.Stat(filepath.Join(out, "sub", "b.txt")); err == nil {
		t.Error("een bestand dat in de eerste commit nog niet bestond, staat in de export")
	}
	if _, err := os.Stat(filepath.Join(out, ".git")); err == nil {
		t.Error("de export heeft een .git")
	}

	// Niets in de repository veranderde: HEAD, werkmap, index en bestanden zijn zoals ze waren.
	if head := trim(git(t, dir, "rev-parse", "HEAD")); head != headBefore || head != second {
		t.Errorf("HEAD = %s, was %s", head, headBefore)
	}
	if status := string(git(t, dir, "status", "--porcelain")); status != statusBefore {
		t.Errorf("status veranderde: %q", status)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(data) != "twee\n" { //nolint:errcheck // Een test.
		t.Errorf("a.txt in de werkmap = %q", data)
	}

	// Een tweede export (een volgende stap van de bisect) naar een andere map werkt ook.
	next := filepath.Join(t.TempDir(), "export")
	if err := r.ExportCommit(ctx, dir, second, next); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(next, "sub", "b.txt")); err != nil || string(data) != "bee\n" {
		t.Errorf("sub/b.txt in de tweede export = %q, %v", data, err)
	}
}

func TestExportCommitRefusals(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()
	ctx := context.Background()
	head := commit(t, dir, "a.txt", "een\n")

	for _, bad := range []string{"", "HEAD", "--all", "main"} {
		if err := r.ExportCommit(ctx, dir, bad, filepath.Join(t.TempDir(), "x")); !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("commit %q = %v; want ErrInvalidRevision", bad, err)
		}
	}
	if err := r.ExportCommit(ctx, dir, head, "relatief"); err == nil {
		t.Error("een relatief pad is goed gekeurd")
	}

	// Een map met bestanden: de app overschrijft niets.
	full := t.TempDir()
	write(t, full, "bestaand.txt", "x")
	if err := r.ExportCommit(ctx, dir, head, full); err == nil {
		t.Error("een volle map is goed gekeurd")
	}
	if _, err := os.Stat(filepath.Join(full, "bestaand.txt")); err != nil {
		t.Errorf("het bestaande bestand is weg: %v", err)
	}
}
