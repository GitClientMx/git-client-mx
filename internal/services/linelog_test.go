package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// blameTestHead geeft de hash van HEAD in de repository van e.
func blameTestHead(t *testing.T, e *env) string {
	t.Helper()

	out, err := git.NewRunner().Read(context.Background(), e.root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestBlameWithIgnoreRevsFile(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	history := NewHistoryService(e.repos.workspace)
	e.commit("a.go", "func a() {\n\treturn 1\n}\n")
	first := blameTestHead(t, e)
	e.commit("a.go", "func a() {\n    return 1\n}\n")
	format := blameTestHead(t, e)
	on := BlameOptions{IgnoreRevs: true, Moves: BlameMovesOff}

	// Zonder het bestand is er niets te kiezen.
	blame, err := history.BlameWith(ctx, e.root, "a.go", "", on)
	if err != nil || blame.IgnoreRevsFile || blame.IgnoredRevs || blame.Lines[1].Commit != format {
		t.Fatalf("without the file: %v, %+v", err, blame)
	}

	e.write(IgnoreRevsFile, "# Alleen opmaak\n"+format+" # gofmt\n")
	blame, err = history.BlameWith(ctx, e.root, "a.go", "", on)
	if err != nil || !blame.IgnoreRevsFile || !blame.IgnoredRevs || blame.IgnoreRevsProblem != "" || blame.Lines[1].Commit != first {
		t.Errorf("ignoring: %v, %+v", err, blame)
	}
	// Uit in de toolbar: ook niet via blame.ignoreRevsFile in de config.
	e.git("config", "blame.ignoreRevsFile", IgnoreRevsFile)
	blame, err = history.BlameWith(ctx, e.root, "a.go", "", BlameOptions{Moves: BlameMovesOff})
	if err != nil || !blame.IgnoreRevsFile || blame.IgnoredRevs || blame.Lines[1].Commit != format {
		t.Errorf("turned off: %v, %+v", err, blame)
	}
	e.git("config", "--unset", "blame.ignoreRevsFile")

	// Een verkorte hash weigert git: dan Blame zonder, met de regel die niet klopt.
	e.write(IgnoreRevsFile, format+"\n\n"+format[:7]+"\n")
	blame, err = history.BlameWith(ctx, e.root, "a.go", "", on)
	if err != nil || blame.IgnoredRevs || !strings.Contains(blame.IgnoreRevsProblem, "line 3") || blame.Lines[1].Commit != format {
		t.Errorf("abbreviated hash: %v, %+v", err, blame)
	}
	// Een hash van 64 tekens in een SHA-1-repository: git weigert hem pas zelf.
	e.write(IgnoreRevsFile, strings.Repeat("ab", 32)+"\n")
	blame, err = history.BlameWith(ctx, e.root, "a.go", "", on)
	if err != nil || blame.IgnoredRevs || !strings.Contains(blame.IgnoreRevsProblem, "git could not use it") {
		t.Errorf("hash git refuses: %v, %+v", err, blame)
	}

	// Gewoon Blame (voor MCP) blijft zoals git standaard doet.
	e.write(IgnoreRevsFile, format+"\n")
	plain, err := history.Blame(ctx, e.root, "a.go", "")
	if err != nil || plain.IgnoreRevsFile || plain.Lines[1].Commit != format {
		t.Errorf("plain blame: %v, %+v", err, plain)
	}

	if _, err := history.BlameWith(ctx, e.root, "a.go", "", BlameOptions{Moves: "elders"}); err == nil {
		t.Error("an unknown moves option was accepted")
	}
}

// TestBlameIgnoreRevsOnlyReadsARegularFile: een link kan naar een bestand buiten de repository
// wijzen; die leest Blame niet.
func TestBlameIgnoreRevsOnlyReadsARegularFile(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	outside := filepath.Join(t.TempDir(), "elders")
	if err := os.WriteFile(outside, []byte(blameTestHead(t, e)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(e.root, IgnoreRevsFile)); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}

	blame, err := NewHistoryService(e.repos.workspace).BlameWith(context.Background(), e.root, "a.txt", "", BlameOptions{IgnoreRevs: true})
	if err != nil || !blame.IgnoreRevsFile || blame.IgnoredRevs || !strings.Contains(blame.IgnoreRevsProblem, "not a regular file") {
		t.Errorf("symlink: %v, %+v", err, blame)
	}
}

func TestBlameWithMovesAndTheVersionBefore(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	history := NewHistoryService(e.repos.workspace)
	block := "dit blok verhuist straks naar een ander bestand\nen deze tweede regel gaat met het blok mee\n"
	e.write("x.txt", "x begint hier\n"+block)
	e.commit("y.txt", "y begint hier\n")
	e.git("add", "x.txt")
	e.git("commit", "--quiet", "-m", "x erbij")
	first := blameTestHead(t, e)
	e.write("x.txt", "x begint hier\n")
	e.write("y.txt", "y begint hier\n"+block)
	e.git("commit", "--quiet", "-am", "blok naar y")
	moved := blameTestHead(t, e)

	blame, err := history.BlameWith(ctx, e.root, "y.txt", "", BlameOptions{Moves: BlameMovesFiles})
	if err != nil {
		t.Fatal(err)
	}
	if l := blame.Lines[1]; l.Commit != first || l.OrigPath != "x.txt" || l.OrigLine != 2 || l.PreviousPath != "x.txt" {
		t.Errorf("with -C: %+v", l)
	}

	blame, err = history.BlameWith(ctx, e.root, "y.txt", "", BlameOptions{Moves: BlameMovesFile})
	if err != nil {
		t.Fatal(err)
	}
	// Zonder -C nieuw in de laatste commit; het pad is dat van de blame, dus leeg.
	l := blame.Lines[1]
	if l.Commit != moved || l.OrigPath != "" || l.PreviousPath != "" || l.OrigLine != 2 {
		t.Errorf("with -M: %+v", l)
	}
	var previous string
	for _, c := range blame.Commits {
		if c.Hash == moved {
			previous = c.Previous
		}
	}
	if previous != first {
		t.Fatalf("previous of %s = %q, want %s", moved, previous, first)
	}

	// Blame before this change: de ouder, op het pad daar; de regel was er toen nog niet.
	before, err := history.BlameWith(ctx, e.root, "y.txt", previous, BlameOptions{Moves: BlameMovesFile})
	if err != nil || len(before.Lines) != 1 || before.Rev != first {
		t.Errorf("before: %v, %+v", err, before)
	}
}

func TestLineHistoryService(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	history := NewHistoryService(e.repos.workspace)

	// Nog geen commit: geen geschiedenis.
	e.write("a.txt", "een\n")
	result, err := history.LineHistory(ctx, e.root, LineHistoryQuery{Path: "a.txt", Start: 1, End: 1})
	if err != nil || !result.Uncommitted {
		t.Fatalf("unborn: %v, %+v", err, result)
	}

	e.commit("a.txt", "een\ntwee\ndrie\n")
	first := blameTestHead(t, e)
	e.commit("a.txt", "een\nTWEE\ndrie\n")
	second := blameTestHead(t, e)
	e.git("notes", "--ref=agents", "add", "-m", "Request: Hoofdletters", second)

	result, err = history.LineHistory(ctx, e.root, LineHistoryQuery{Path: "a.txt", Rev: second, Start: 2, End: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Commits) != 2 || result.More || result.Start != 2 || result.End != 2 {
		t.Fatalf("line 2: %+v", result)
	}
	c := result.Commits[0]
	if c.Hash != second || c.Subject != "commit a.txt" || c.Intent != "Request: Hoofdletters" || len(c.Diff.Hunks) != 1 || c.Diff.NewPath != "a.txt" {
		t.Errorf("newest = %+v", c)
	}
	if result.Commits[1].Hash != first {
		t.Errorf("oldest = %+v", result.Commits[1])
	}

	// In de werkmap kwam er een regel boven: regel 3 daar is regel 2 in HEAD.
	e.write("a.txt", "nul\neen\nTWEE\ndrie\n")
	result, err = history.LineHistory(ctx, e.root, LineHistoryQuery{Path: "a.txt", Start: 3, End: 3})
	if err != nil || result.Start != 2 || result.End != 2 || len(result.Commits) != 2 || result.Uncommitted {
		t.Errorf("worktree line 3: %v, %+v", err, result)
	}
	result, err = history.LineHistory(ctx, e.root, LineHistoryQuery{Path: "a.txt", Start: 1, End: 1})
	if err != nil || !result.Uncommitted || len(result.Commits) != 0 {
		t.Errorf("new line: %v, %+v", err, result)
	}

	// Een functie, vanaf HEAD; een die er niet is, meldt git.
	e.commit("f.go", "package f\n\nfunc Een() {\n}\n")
	result, err = history.LineHistory(ctx, e.root, LineHistoryQuery{Path: "f.go", Function: "Een", Start: 99, End: 1})
	if err != nil || len(result.Commits) != 1 || result.Start != 0 {
		t.Errorf("function: %v, %+v", err, result)
	}
	_, err = history.LineHistory(ctx, e.root, LineHistoryQuery{Path: "f.go", Rev: "HEAD", Function: "Twee"})
	assertCode(t, err, CodeGitFailed)

	for _, query := range []LineHistoryQuery{
		{Path: "../buiten.txt", Start: 1, End: 1},
		{Path: "a.txt", Rev: "--output=x", Start: 1, End: 1},
		{Path: "a.txt", Rev: "HEAD~1", Start: 1, End: 1},
		{Path: "a.txt", Rev: "HEAD", Start: 0, End: 1},
		{Path: "a.txt", Rev: "HEAD", Start: 3, End: 2},
		{Path: "f.go", Rev: "HEAD", Function: "a\nb"},
	} {
		_, err = history.LineHistory(ctx, e.root, query)
		assertCode(t, err, CodeInvalidArgument)
	}
}

func TestLineHistoryProgressCountsTheFoundCommits(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	history := NewHistoryService(e.repos.workspace)

	if progress := history.LineHistoryProgress(e.root); progress.Found != 0 {
		t.Fatalf("before any search: %+v", progress)
	}

	for i := 1; i <= 7; i++ {
		e.commit("a.txt", strings.Repeat("x", i)+"\n")
	}
	result, err := history.LineHistory(context.Background(), e.root, LineHistoryQuery{Path: "a.txt", Rev: "HEAD", Start: 1, End: 1})
	if err != nil || len(result.Commits) != 7 {
		t.Fatalf("history: %v, %d commits", err, len(result.Commits))
	}
	if progress := history.LineHistoryProgress(e.root); progress.Found != 7 {
		t.Errorf("after the search: %+v, want 7 found", progress)
	}

	// Een nieuwe vraag begint opnieuw te tellen.
	if _, err := history.LineHistory(context.Background(), e.root, LineHistoryQuery{Path: "a.txt", Rev: "HEAD", Start: 9, End: 9}); err == nil {
		t.Fatal("a line outside the file should fail")
	}
	if progress := history.LineHistoryProgress(e.root); progress.Found != 0 {
		t.Errorf("after a failed search: %+v, want 0", progress)
	}
}
