package services

import (
	"context"
	"reflect"
	"testing"
)

// historyEnv maakt een repository met een branch en een merge en opent die.
//
//	a - b - c - m   (main)
//	     \     /
//	      f ---     (feature)
func historyEnv(t *testing.T) (*env, *HistoryService) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "a\n")
	e.commit("b.txt", "b\n")
	e.git("switch", "--quiet", "--create", "feature")
	e.commit("f.txt", "f\n")
	e.git("switch", "--quiet", "main")
	e.commit("c.txt", "c\n")
	e.git("merge", "--quiet", "--no-ff", "-m", "Merge feature", "feature")

	return e, NewHistoryService(e.repos.workspace)
}

func TestLogPagesContinueTheGraph(t *testing.T) {
	t.Parallel()

	e, history := historyEnv(t)
	ctx := context.Background()

	whole, err := history.Log(ctx, e.root, HistoryQuery{All: true}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(whole.Entries) != 5 || whole.HasMore || !whole.Graph {
		t.Fatalf("hele log = %d entries, hasMore %v, graph %v", len(whole.Entries), whole.HasMore, whole.Graph)
	}

	// Dezelfde log in pagina's van twee hoort precies dezelfde graph te geven.
	var paged []LogEntry
	for offset := 0; ; offset += 2 {
		page, err := history.Log(ctx, e.root, HistoryQuery{All: true}, offset, 2)
		if err != nil {
			t.Fatal(err)
		}
		paged = append(paged, page.Entries...)
		if !page.HasMore {
			break
		}
	}
	if !reflect.DeepEqual(paged, whole.Entries) {
		t.Errorf("gepagineerd verschilt van in één keer:\n%+v\n%+v", paged, whole.Entries)
	}

	// Midden in beginnen rekent de graph opnieuw uit, met hetzelfde resultaat.
	middle, err := history.Log(ctx, e.root, HistoryQuery{All: true}, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(middle.Entries, whole.Entries[3:]) {
		t.Errorf("vanaf 3:\n%+v\nwant\n%+v", middle.Entries, whole.Entries[3:])
	}
}

func TestLogMergeHasTwoLanes(t *testing.T) {
	t.Parallel()

	e, history := historyEnv(t)

	page, err := history.Log(context.Background(), e.root, HistoryQuery{All: true}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}

	merge := page.Entries[0]
	if len(merge.Parents) != 2 || merge.Graph.Width != 2 || len(merge.Graph.Edges) != 2 {
		t.Errorf("merge = %+v", merge)
	}
	if !reflect.DeepEqual(merge.Refs, []Ref{{Name: "main", Kind: RefBranch, Current: true}}) {
		t.Errorf("refs = %+v", merge.Refs)
	}
}

func TestLogWithFilterHasNoGraph(t *testing.T) {
	t.Parallel()

	e, history := historyEnv(t)

	page, err := history.Log(context.Background(), e.root, HistoryQuery{All: true, Path: "f.txt"}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if page.Graph || len(page.Entries) != 1 || page.Entries[0].Subject != "commit f.txt" || page.Entries[0].Graph.Edges == nil {
		t.Errorf("pagina = %+v", page)
	}
}

func TestLogValidation(t *testing.T) {
	t.Parallel()

	e, history := historyEnv(t)
	ctx := context.Background()

	for _, tt := range []struct {
		query         HistoryQuery
		offset, limit int
	}{
		{HistoryQuery{}, -1, 10},
		{HistoryQuery{}, 0, 0},
		{HistoryQuery{}, 0, MaxLogLimit + 1},
		{HistoryQuery{Path: "../buiten"}, 0, 10},
		{HistoryQuery{Text: "a\x00b"}, 0, 10},
	} {
		_, err := history.Log(ctx, e.root, tt.query, tt.offset, tt.limit)
		assertCode(t, err, CodeInvalidArgument)
	}

	_, err := history.Log(ctx, e.dir+"x", HistoryQuery{}, 0, 10)
	assertCode(t, err, CodeNotOpen)
}

func TestCommitDetailsAndDiff(t *testing.T) {
	t.Parallel()

	e, history := historyEnv(t)
	ctx := context.Background()
	page, err := history.Log(ctx, e.root, HistoryQuery{}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	merge := page.Entries[0]

	details, err := history.Commit(ctx, e.root, merge.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if details.Subject != "Merge feature" || len(details.Parents) != 2 || len(details.Files) != 1 {
		t.Fatalf("details = %+v", details)
	}
	// De merge ten opzichte van de eerste ouder, met de regels van f.txt.
	if f := details.Files[0]; f.Path != "f.txt" || f.Change != ChangeAdded || f.Lines == nil || f.Lines.Added == 0 || f.Lines.Deleted != 0 {
		t.Errorf("bestand van de merge = %+v, regels %+v", f, f.Lines)
	}

	diff, err := history.CommitDiff(ctx, e.root, merge.Hash, "f.txt", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Hunks) != 1 || diff.Hunks[0].Lines[0].Content != "f" {
		t.Errorf("diff = %+v", diff)
	}

	_, err = history.Commit(ctx, e.root, "--output=x")
	assertCode(t, err, CodeInvalidArgument)
	_, err = history.CommitDiff(ctx, e.root, merge.Hash, "../buiten", "", false)
	assertCode(t, err, CodeInvalidArgument)
}

func TestBlameService(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("a.txt", "een\ntwee\n")

	blame, err := NewHistoryService(e.repos.workspace).Blame(ctx, e.root, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(blame.Lines) != 2 || len(blame.Commits) != 1 || blame.Lines[1].Text != "twee" {
		t.Errorf("blame = %+v", blame)
	}

	e.write("bin.dat", "a\x00b\n")
	e.git("add", "bin.dat")
	e.git("commit", "--quiet", "-m", "binair")
	_, err = NewHistoryService(e.repos.workspace).Blame(ctx, e.root, "bin.dat", "")
	assertCode(t, err, CodeUnsupported)

	_, err = NewHistoryService(e.repos.workspace).Blame(ctx, e.root, "../buiten.txt", "")
	assertCode(t, err, CodeInvalidArgument)
}
