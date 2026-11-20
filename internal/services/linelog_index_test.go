package services

import (
	"context"
	"testing"
)

func TestIndexLinesAtHeadService(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	history := NewHistoryService(e.repos.workspace)

	e.commit("a.txt", "een\ntwee\ndrie\nvier\n")
	first := blameTestHead(t, e)

	// Gestaged: een regel erbij bovenaan; in de werkmap is "drie" weg.
	e.write("a.txt", "nul\neen\ntwee\ndrie\nvier\n")
	e.git("add", "a.txt")
	e.write("a.txt", "nul\neen\ntwee\nvier\n")

	// De verwijderde regel was regel 4 in de index en is regel 3 in HEAD: daar begint haar geschiedenis.
	span, err := history.IndexLinesAtHead(ctx, e.root, "a.txt", 4, 4)
	if err != nil || span != (LineSpan{Start: 3, End: 3}) {
		t.Fatalf("index 4 = %+v, %v; want 3-3", span, err)
	}

	result, err := history.LineHistory(ctx, e.root, LineHistoryQuery{Path: "a.txt", Rev: "HEAD", Start: span.Start, End: span.End})
	if err != nil || len(result.Commits) != 1 || result.Commits[0].Hash != first {
		t.Errorf("history of the mapped line: %v, %+v", err, result)
	}

	// Een regel die zelf gestaged is, heeft nog geen geschiedenis: not_found met uitleg.
	if _, err := history.IndexLinesAtHead(ctx, e.root, "a.txt", 1, 1); errorCode(err) != CodeNotFound {
		t.Errorf("staged line = %v, want %s", err, CodeNotFound)
	}

	for name, lines := range map[string][2]int{"nul": {0, 1}, "omgekeerd": {3, 2}} {
		if _, err := history.IndexLinesAtHead(ctx, e.root, "a.txt", lines[0], lines[1]); errorCode(err) != CodeInvalidArgument {
			t.Errorf("%s: %v, want %s", name, err, CodeInvalidArgument)
		}
	}

	if _, err := history.IndexLinesAtHead(ctx, e.root, "../x", 1, 1); errorCode(err) != CodeInvalidArgument {
		t.Errorf("a path outside the repository: %v", err)
	}
}
