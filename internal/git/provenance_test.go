package git

import (
	"context"
	"testing"
)

// Een note blijft staan als zijn commit verdwijnt (een herschreven geschiedenis, een opgeruimde
// agent-branch). AddedLines hoort die commit dan over te slaan, niet op te geven.
func TestAddedLinesSkipsCommitsThatNoLongerExist(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()
	ctx := context.Background()
	kept := commit(t, dir, "a.txt", "een\ntwee\n")

	git(t, dir, "switch", "-c", "weg")
	gone := commit(t, dir, "b.txt", "drie\n")
	for _, hash := range []string{kept, gone} {
		if err := r.AppendNote(ctx, dir, ProvenanceNotes, hash, "Origin: test"); err != nil {
			t.Fatal(err)
		}
	}

	// De branch weg en de commit echt opgeruimd; de note blijft in refs/notes.
	git(t, dir, "switch", "-")
	git(t, dir, "branch", "-D", "weg")
	git(t, dir, "reflog", "expire", "--expire=now", "--all")
	git(t, dir, "gc", "--prune=now", "-q")

	noted, err := r.NotedCommits(ctx, dir, ProvenanceNotes)
	if err != nil || len(noted) != 2 {
		t.Fatalf("NotedCommits = %v, %v; de note van de verdwenen commit hoort er nog te zijn", noted, err)
	}

	added, err := r.AddedLines(ctx, dir, noted)
	if err != nil {
		t.Fatalf("AddedLines met een verdwenen commit = %v", err)
	}
	if added[kept]["a.txt"] != 2 {
		t.Errorf("added[kept] = %v, hoort a.txt met 2 regels te hebben", added[kept])
	}
	if _, ok := added[gone]; ok {
		t.Errorf("de verdwenen commit staat toch in de uitkomst: %v", added[gone])
	}
}
