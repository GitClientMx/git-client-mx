package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

func TestGrepByWholeWordAndInSomePaths(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	for name, content := range map[string]string{
		"docs/a.md":     "de cockpit\nde cockpits\n",
		"src/b.ts":      "cockpit()\n",
		"src/b.spec.ts": "cockpit()\n",
		"src/deep/c.ts": "cockpit\n",
		"README.md":     "Cockpit\n",
	} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o750); err != nil {
			t.Fatal(err)
		}
		commit(t, dir, name, content)
	}
	runner := NewRunner()
	ctx := context.Background()

	counts := func(opts GrepOptions) []string {
		t.Helper()

		found, err := runner.GrepCounts(ctx, dir, opts)
		if err != nil {
			t.Fatal(err)
		}
		var files []string
		for _, count := range found {
			files = append(files, count.Path+":"+strconv.Itoa(count.Count))
		}
		slices.Sort(files)

		return files
	}

	if got := counts(GrepOptions{Pattern: "cockpit"}); !slices.Equal(got, []string{"README.md:1", "docs/a.md:2", "src/b.spec.ts:1", "src/b.ts:1", "src/deep/c.ts:1"}) {
		t.Errorf("everywhere = %v", got)
	}
	if got := counts(GrepOptions{Pattern: "cockpit", WholeWord: true, Paths: []string{"docs/"}}); !slices.Equal(got, []string{"docs/a.md:1"}) {
		t.Errorf("whole word in docs/ = %v", got)
	}
	// Een patroon geldt in elke map, ook met de GIT_LITERAL_PATHSPECS=1 van de Runner; :(exclude) laat iets weg.
	if got := counts(GrepOptions{Pattern: "cockpit", Paths: []string{"*.ts", ":(exclude)*.spec.ts"}}); !slices.Equal(got, []string{"src/b.ts:1", "src/deep/c.ts:1"}) {
		t.Errorf("*.ts without specs = %v", got)
	}
	if got := counts(GrepOptions{Pattern: "cockpit", CaseSensitive: true, Paths: []string{":(exclude)src/"}}); !slices.Equal(got, []string{"docs/a.md:2"}) {
		t.Errorf("case sensitive, without src/ = %v", got)
	}
	if got := counts(GrepOptions{Pattern: "bestaat-niet"}); len(got) != 0 {
		t.Errorf("nothing = %v", got)
	}

	// Grep met dezelfde keuzes geeft de regels.
	matches, truncated, err := runner.Grep(ctx, dir, GrepOptions{Pattern: "cockpit", WholeWord: true, Paths: []string{"docs/"}})
	if err != nil || truncated || len(matches) != 1 || matches[0] != (GrepMatch{Path: "docs/a.md", Line: 1, Text: "de cockpit"}) {
		t.Errorf("matches = %+v, %v, %v", matches, truncated, err)
	}
}

func TestBlameOfOneLine(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "een\ntwee\n")
	write(t, dir, "a.txt", "nul\neen\ntwee\n")

	lines, commits, err := NewRunner().BlameWith(context.Background(), dir, "a.txt", "", BlameOptions{From: 2, To: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].Line != 2 || lines[0].Commit != first || len(commits) != 1 || commits[0].Hash != first {
		t.Errorf("lines = %+v, commits = %+v", lines, commits)
	}
}
