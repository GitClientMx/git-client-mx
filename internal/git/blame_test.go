package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBlame(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "een\ntwee\n")
	second := commit(t, dir, "a.txt", "een\nTWEE\ndrie\n")
	runner := NewRunner()
	ctx := context.Background()

	lines, commits, err := runner.Blame(ctx, dir, "a.txt", second)
	if err != nil {
		t.Fatal(err)
	}
	want := []BlameLine{
		{Commit: first, Line: 1, Text: "een", OrigLine: 1, OrigPath: "a.txt", PreviousPath: "a.txt"},
		{Commit: second, Line: 2, Text: "TWEE", OrigLine: 2, OrigPath: "a.txt", PreviousPath: "a.txt"},
		{Commit: second, Line: 3, Text: "drie", OrigLine: 3, OrigPath: "a.txt", PreviousPath: "a.txt"},
	}
	if len(lines) != 3 || lines[0] != want[0] || lines[1] != want[1] || lines[2] != want[2] {
		t.Fatalf("lines = %+v", lines)
	}
	if len(commits) != 2 || commits[0].AuthorName != "Test" || commits[0].Summary != "commit a.txt" || commits[0].AuthorTime.IsZero() {
		t.Errorf("commits = %+v", commits)
	}

	// In de werkmap: een regel die nog niet gecommit is.
	write(t, dir, "a.txt", "een\nTWEE\ndrie\nvier\n")
	lines, _, err = runner.Blame(ctx, dir, "a.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if lines[3].Commit != UncommittedHash || lines[3].Text != "vier" {
		t.Errorf("uncommitted line = %+v", lines[3])
	}
}

// TestBlameGivesTheVersionBeforeAChange: bij elke regel staan het regelnummer en pad in zijn
// commit, en bij de commit de ouder met het pad daar, ook over een hernoeming heen. Daarmee is de
// blame van vóór die wijziging op te vragen.
func TestBlameGivesTheVersionBeforeAChange(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "een\ntwee\ndrie\nvier\nvijf\nzes\n")
	git(t, dir, "mv", "a.txt", "b.txt")
	write(t, dir, "b.txt", "een\nTWEE\ndrie\nvier\nvijf\nzes\n")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-am", "hernoemd en veranderd")
	renamed := trim(git(t, dir, "rev-parse", "HEAD"))
	last := commit(t, dir, "b.txt", "nul\neen\nTWEE\ndrie\nvier\nvijf\nZES\n")
	runner := NewRunner()
	ctx := context.Background()

	lines, commits, err := runner.Blame(ctx, dir, "b.txt", last)
	if err != nil {
		t.Fatal(err)
	}
	byHash := map[string]BlameCommit{}
	for _, c := range commits {
		byHash[c.Hash] = c
	}

	// "een" staat nog zoals in de eerste commit, toen het bestand a.txt heette.
	if l := lines[1]; l.Commit != first || l.OrigLine != 1 || l.OrigPath != "a.txt" {
		t.Errorf("een = %+v", l)
	}
	if byHash[first].Previous != "" {
		t.Errorf("the first commit has a previous version: %+v", byHash[first])
	}
	// "TWEE" kwam in de commit die hernoemde: ervoor heette het bestand a.txt, regel 2.
	if l := lines[2]; l.Commit != renamed || l.OrigLine != 2 || l.OrigPath != "b.txt" || l.PreviousPath != "a.txt" {
		t.Errorf("TWEE = %+v", l)
	}
	if byHash[renamed].Previous != first {
		t.Errorf("previous of the rename = %q, want %s", byHash[renamed].Previous, first)
	}
	// "ZES" kwam in de laatste commit, op regel 7; ervoor heette het bestand al b.txt.
	if l := lines[6]; l.Commit != last || l.OrigLine != 7 || l.PreviousPath != "b.txt" || byHash[last].Previous != renamed {
		t.Errorf("ZES = %+v, previous %q", l, byHash[last].Previous)
	}

	// De blame van vóór die wijziging: de ouder, op het pad daar.
	before, _, err := runner.Blame(ctx, dir, lines[2].PreviousPath, byHash[renamed].Previous)
	if err != nil || before[1].Text != "twee" || before[1].Commit != first {
		t.Errorf("blame before the change: %v, %+v", err, before)
	}
}

// TestBlameIgnoresRevisions: met een bestand van over te slaan commits gaan de regels van zo'n
// commit naar de commit ervoor. Een lege naam zet ook blame.ignoreRevsFile uit de config uit.
func TestBlameIgnoresRevisions(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.go", "func a() {\n\treturn 1\n}\n")
	format := commit(t, dir, "a.go", "func a() {\n    return 1\n}\n")
	write(t, dir, "ignore-revs", "# opmaak\n"+format+"\n")
	runner := NewRunner()
	ctx := context.Background()

	lines, _, err := runner.BlameWith(ctx, dir, "a.go", "", BlameOptions{})
	if err != nil || lines[1].Commit != format {
		t.Fatalf("without ignoring: %v, %+v", err, lines)
	}
	lines, _, err = runner.BlameWith(ctx, dir, "a.go", "", BlameOptions{IgnoreRevsFile: "ignore-revs"})
	if err != nil || lines[1].Commit != first {
		t.Errorf("ignoring the format commit: %v, %+v", err, lines)
	}

	git(t, dir, "config", "blame.ignoreRevsFile", "ignore-revs")
	lines, _, err = runner.BlameWith(ctx, dir, "a.go", "", BlameOptions{})
	if err != nil || lines[1].Commit != first {
		t.Errorf("with blame.ignoreRevsFile: %v, %+v", err, lines)
	}
	lines, _, err = runner.BlameWith(ctx, dir, "a.go", "", BlameOptions{ClearIgnoreRevs: true})
	if err != nil || lines[1].Commit != format {
		t.Errorf("cleared: %v, %+v", err, lines)
	}
	git(t, dir, "config", "--unset", "blame.ignoreRevsFile")

	// Een volledige hash die de repository niet kent, slaat git over; een verkorte weigert het.
	write(t, dir, "ignore-revs", strings.Repeat("0123456789", 4)+"\n"+format+"\n")
	if lines, _, err = runner.BlameWith(ctx, dir, "a.go", "", BlameOptions{IgnoreRevsFile: "ignore-revs"}); err != nil || lines[1].Commit != first {
		t.Errorf("unknown full hash: %v, %+v", err, lines)
	}
	write(t, dir, "ignore-revs", format[:7]+"\n")
	_, _, err = runner.BlameWith(ctx, dir, "a.go", "", BlameOptions{IgnoreRevsFile: "ignore-revs"})
	var gitErr *Error
	if !errors.As(err, &gitErr) || !strings.Contains(gitErr.Stderr, format[:7]) {
		t.Errorf("abbreviated hash: %v", err)
	}
}

// TestBlameFollowsMovedAndCopiedLines: met -M blijft een blok dat binnen het bestand verhuisde
// bij zijn eerste commit, met -C ook een blok dat uit een ander bestand kwam.
func TestBlameFollowsMovedAndCopiedLines(t *testing.T) {
	t.Parallel()

	blockA := "alpha: de eerste regel van blok A is lang genoeg\nalpha: de tweede regel van blok A ook\n"
	blockB := "beta: de eerste regel van blok B is lang genoeg\nbeta: de tweede regel van blok B ook\n"
	blockC := "gamma: dit blok verhuist naar een ander bestand\ngamma: en neemt deze regel mee\n"

	dir := newRepo(t)
	write(t, dir, "x.txt", blockA+blockB+blockC)
	write(t, dir, "y.txt", "y begint hier\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "eerste")
	first := trim(git(t, dir, "rev-parse", "HEAD"))

	// Blok A en B ruilen van plaats, en blok C gaat van x.txt naar y.txt: in één commit.
	write(t, dir, "x.txt", blockB+blockA)
	write(t, dir, "y.txt", "y begint hier\n"+blockC)
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-am", "verplaatst")
	moved := trim(git(t, dir, "rev-parse", "HEAD"))
	runner := NewRunner()
	ctx := context.Background()

	commitsOf := func(path string, moves BlameMoves) []string {
		t.Helper()

		lines, _, err := runner.BlameWith(ctx, dir, path, "", BlameOptions{Moves: moves})
		if err != nil {
			t.Fatal(err)
		}
		hashes := make([]string, 0, len(lines))
		for _, l := range lines {
			hashes = append(hashes, l.Commit)
		}

		return hashes
	}

	// Zonder -M hoort een van de geruilde blokken bij de commit die verplaatste; met -M niet.
	if got := commitsOf("x.txt", BlameMovesOff); !slices.Contains(got, moved) {
		t.Errorf("x.txt without -M = %v, want a line of %s", got, moved)
	}
	if got := commitsOf("x.txt", BlameMovesFile); slices.Contains(got, moved) {
		t.Errorf("x.txt with -M = %v, want only %s", got, first)
	}

	// Blok C in y.txt: zonder -C nieuw in de tweede commit, met -C uit x.txt van de eerste.
	if got := commitsOf("y.txt", BlameMovesFile); got[1] != moved || got[2] != moved {
		t.Errorf("y.txt with -M = %v", got)
	}
	lines, _, err := runner.BlameWith(ctx, dir, "y.txt", "", BlameOptions{Moves: BlameMovesFiles})
	if err != nil {
		t.Fatal(err)
	}
	if l := lines[1]; l.Commit != first || l.OrigPath != "x.txt" || l.OrigLine != 5 {
		t.Errorf("y.txt line 2 with -C = %+v, want x.txt:5 of %s", l, first)
	}
	if l := lines[0]; l.OrigPath != "y.txt" {
		t.Errorf("y.txt line 1 with -C = %+v", l)
	}

	if _, _, err := runner.BlameWith(ctx, dir, "y.txt", "", BlameOptions{Moves: "elders"}); err == nil {
		t.Error("an unknown moves option was accepted")
	}
}

func TestLogFollowsARenamedFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commit(t, dir, "oud.txt", "inhoud die blijft\nnog een regel\nen nog een\n")
	git(t, dir, "mv", "oud.txt", "nieuw.txt")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "hernoemd")

	commits, err := NewRunner().Log(context.Background(), dir, LogOptions{Path: "nieuw.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 {
		t.Errorf("log of nieuw.txt = %d commits, want 2 (with the commit before the rename)", len(commits))
	}
}

// Een diff.<driver>.textconv in de config van de repository is een commando; blame en zoeken in de geschiedenis (-S, -G) mogen het
// niet starten. Het commando maakt een bestand: staat dat er na afloop, dan is het gestart.
func TestBlameAndPickaxeDoNotRunTextconv(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, ".gitattributes", "*.txt diff=x\n")
	commit(t, dir, "a.txt", "een\ntwee\n")

	marker := filepath.Join(t.TempDir(), "gestart")
	git(t, dir, "config", "diff.x.textconv", "sh -c 'touch "+filepath.ToSlash(marker)+"; cat \"$1\"' --")

	runner := NewRunner()
	ctx := context.Background()
	if _, _, err := runner.Blame(ctx, dir, "a.txt", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Log(ctx, dir, LogOptions{Content: "twee", Limit: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("textconv is gestart (%v)", err)
	}
}
