package git

import (
	"context"
	"strconv"
	"strings"
	"testing"
)

const (
	oidA = "4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393"
	oidB = "8a0f3b2d6c1e5f4a9b7d3c2e1f0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a"
)

func pointer(oid string, size int) string {
	return "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize " + strconv.Itoa(size) + "\n"
}

func TestParseLFSPointer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		ok   bool
		size int64
	}{
		{"gewoon", pointer(oidA, 12345), true, 12345},
		{"met extensie", "version https://git-lfs.github.com/spec/v1\next-0-foo sha256:" + oidB + "\noid sha256:" + oidA + "\nsize 7\n", true, 7},
		{"oude versie", "version https://hawser.github.com/spec/v1\noid sha256:" + oidA + "\nsize 1\n", true, 1},
		{"CRLF en geen laatste regeleinde", "version https://git-lfs.github.com/spec/v1\r\noid sha256:" + oidA + "\r\nsize 3", true, 3},
		{"leeg bestand", "version https://git-lfs.github.com/spec/v1\noid sha256:" + oidA + "\nsize 0\n", true, 0},
		{"zonder size", "version https://git-lfs.github.com/spec/v1\noid sha256:" + oidA + "\n", false, 0},
		{"zonder oid", "version https://git-lfs.github.com/spec/v1\nsize 3\n", false, 0},
		{"version niet vooraan", "oid sha256:" + oidA + "\nversion https://git-lfs.github.com/spec/v1\nsize 3\n", false, 0},
		{"onbekende versie", "version https://example.com/spec/v9\noid sha256:" + oidA + "\nsize 3\n", false, 0},
		{"niet op alfabet", "version https://git-lfs.github.com/spec/v1\nsize 3\noid sha256:" + oidA + "\n", false, 0},
		{"oid te kort", "version https://git-lfs.github.com/spec/v1\noid sha256:abc\nsize 3\n", false, 0},
		{"oid met hoofdletters", "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.ToUpper(oidA) + "\nsize 3\n", false, 0},
		{"negatieve size", "version https://git-lfs.github.com/spec/v1\noid sha256:" + oidA + "\nsize -3\n", false, 0},
		{"gewone tekst", "hallo\nwereld\n", false, 0},
		{"leeg", "", false, 0},
		{"te groot", pointer(oidA, 1) + strings.Repeat("x", MaxLFSPointerSize), false, 0},
	}

	for _, tt := range tests {
		got, ok := ParseLFSPointer(tt.text)
		if ok != tt.ok {
			t.Errorf("%s: ok = %v, want %v", tt.name, ok, tt.ok)

			continue
		}
		if ok && (got.Oid != oidA || got.Size != tt.size) {
			t.Errorf("%s: %+v, want oid %s en size %d", tt.name, got, oidA, tt.size)
		}
	}
}

// Een diff van een pointer heet een LFS-object, ook zonder git-lfs: de test zet .gitattributes
// zoals `git lfs track` hem schrijft, maar de testconfig kent geen filter lfs.
func TestDiffOfLFSPointer(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()
	ctx := context.Background()
	commit(t, dir, ".gitattributes", "*.psd filter=lfs diff=lfs merge=lfs -text\n")
	commit(t, dir, "plaat.psd", pointer(oidA, 1000))

	write(t, dir, "plaat.psd", pointer(oidB, 2500000))
	diff, err := r.DiffWorktree(ctx, dir, "plaat.psd")
	if err != nil {
		t.Fatal(err)
	}
	if diff.LFS == nil || diff.LFS.Old == nil || diff.LFS.New == nil {
		t.Fatalf("LFS = %+v, want oud en nieuw", diff.LFS)
	}
	if diff.LFS.Old.Size != 1000 || diff.LFS.New.Size != 2500000 || diff.LFS.New.Oid != oidB {
		t.Errorf("LFS = oud %+v, nieuw %+v", *diff.LFS.Old, *diff.LFS.New)
	}

	// Een nieuw bestand: alleen een nieuwe kant.
	write(t, dir, "nieuw.psd", pointer(oidA, 42))
	git(t, dir, "add", "nieuw.psd")
	diff, err = r.DiffIndex(ctx, dir, "nieuw.psd", "")
	if err != nil {
		t.Fatal(err)
	}
	if diff.LFS == nil || diff.LFS.Old != nil || diff.LFS.New == nil || diff.LFS.New.Size != 42 {
		t.Errorf("LFS van een nieuw bestand = %+v", diff.LFS)
	}

	// Een gewoon tekstbestand is geen LFS-object.
	commit(t, dir, "a.txt", "version 1\n")
	write(t, dir, "a.txt", "version 2\n")
	if diff, err := r.DiffWorktree(ctx, dir, "a.txt"); err != nil || diff.LFS != nil || len(diff.Hunks) != 1 {
		t.Errorf("diff van a.txt = %+v, %v", diff, err)
	}
}

func TestUsesLFS(t *testing.T) {
	t.Parallel()

	r := NewRunner()
	ctx := context.Background()

	dir := newRepo(t)
	if used, err := r.UsesLFS(ctx, dir); err != nil || used {
		t.Errorf("zonder .gitattributes: %v, %v", used, err)
	}

	write(t, dir, ".gitattributes", "# *.psd filter=lfs\n*.txt text\n")
	if used, err := r.UsesLFS(ctx, dir); err != nil || used {
		t.Errorf("alleen in commentaar: %v, %v", used, err)
	}

	write(t, dir, ".gitattributes", "*.psd filter=lfs diff=lfs merge=lfs -text\n")
	if used, err := r.UsesLFS(ctx, dir); err != nil || !used {
		t.Errorf("in de werkmap, nog niet gecommit: %v, %v", used, err)
	}

	// In een submap, in de index.
	nested := newRepo(t)
	commit(t, nested, "assets/.gitattributes", "*.png filter=lfs -text\n")
	if used, err := r.UsesLFS(ctx, nested); err != nil || !used {
		t.Errorf("in assets/.gitattributes: %v, %v", used, err)
	}
}

// Of git-lfs er is, hangt van de machine af; het mag alleen geen fout geven.
func TestLFSVersion(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	version, err := NewRunner().LFSVersion(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if version != "" && !strings.HasPrefix(version, "git-lfs/") {
		t.Errorf("LFSVersion = %q", version)
	}
}
