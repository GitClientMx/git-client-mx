package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestUncommittedFilesSeesStagedUnstagedAndUntracked(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "staged.txt", "een\n")
	commit(t, dir, "open.txt", "een\n")
	commit(t, dir, "weg.txt", "een\n")
	commit(t, dir, "oud.txt", lines("zes"))
	commit(t, dir, ".gitignore", "*.log\n")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("staged.txt", "twee\n")
	git(t, dir, "add", "staged.txt")
	write("open.txt", "een\ntwee\n")
	git(t, dir, "rm", "--quiet", "weg.txt")
	git(t, dir, "mv", "oud.txt", "nieuwe naam.txt")
	write("nieuw.txt", "een\ntwee")
	write("beeld.bin", "a\x00b")
	write("negeer.log", "x\n")

	files, stats, err := NewRunner().UncommittedFiles(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []CommitFile{
		{Path: "beeld.bin", Change: ChangeAdded},
		{Path: "nieuw.txt", Change: ChangeAdded},
		{Path: "nieuwe naam.txt", OrigPath: "oud.txt", Change: ChangeRenamed},
		{Path: "open.txt", Change: ChangeModified},
		{Path: "staged.txt", Change: ChangeModified},
		{Path: "weg.txt", Change: ChangeDeleted},
	}
	if len(files) != len(want) {
		t.Fatalf("files = %+v", files)
	}
	for i := range want {
		if files[i] != want[i] {
			t.Errorf("files[%d] = %+v, want %+v", i, files[i], want[i])
		}
	}
	if stats["nieuw.txt"] != (LineStat{Added: 2}) || !stats["beeld.bin"].Binary || stats["staged.txt"] != (LineStat{Added: 1, Deleted: 1}) {
		t.Errorf("stats = %+v", stats)
	}

	for _, f := range files {
		diff, err := NewRunner().UncommittedDiff(context.Background(), dir, f.Path, f.OrigPath, DiffOptions{})
		if err != nil {
			t.Errorf("%s: %v", f.Path, err)
		}
		if f.Path == "nieuw.txt" && (len(diff.Hunks) != 1 || len(diff.Hunks[0].Lines) != 2) {
			t.Errorf("nieuw.txt = %+v", diff)
		}
		if f.Path == "nieuwe naam.txt" && diff.OldPath != "oud.txt" {
			t.Errorf("hernoemd = %+v", diff)
		}
	}
}
