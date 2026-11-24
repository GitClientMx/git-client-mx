package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

type fakeRecents struct{ items []settings.Recent }

func (f fakeRecents) Recent() ([]settings.Recent, error) { return f.items, nil }

// searchRepo maakt een repository op een eigen plek met een paar bestanden.
func searchRepo(t *testing.T, files map[string]string) *env {
	t.Helper()

	e := openRepo(t)
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(e.dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		e.write(name, content)
	}
	e.git("add", ".")
	e.git("commit", "--quiet", "-m", "bestanden")

	return e
}

func TestSearchFilesInTheCurrentRepository(t *testing.T) {
	t.Parallel()

	e := searchRepo(t, map[string]string{
		"main.go":      "package main\n\nfunc Hello() {}\nfunc hello2() {}\n",
		"sub/other.go": "// Hello again\n",
		"notes.txt":    "niets bijzonders\n",
	})
	service := NewSearchService(e.workspace, nil)
	ctx := context.Background()

	// Zonder hoofdletters: alle drie de regels met "hello".
	result, err := service.Files(ctx, e.root, FileSearchOptions{Query: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(result.Matches); got != 3 || result.Searched != 1 || result.Truncated {
		t.Fatalf("matches = %+v", result)
	}
	first := result.Matches[0]
	if first.Repository != e.root || first.Name != filepath.Base(e.root) || first.Path != "main.go" || first.Line != 3 || first.Text != "func Hello() {}" {
		t.Errorf("first = %+v", first)
	}
	// Het pad heeft "/", ook in een map.
	if !slices.ContainsFunc(result.Matches, func(m FileMatch) bool { return m.Path == "sub/other.go" && m.Line == 1 }) {
		t.Errorf("no sub/other.go in %+v", result.Matches)
	}

	// Met hoofdletters: alleen "Hello".
	exact, err := service.Files(ctx, e.root, FileSearchOptions{Query: "Hello", CaseSensitive: true})
	if err != nil || len(exact.Matches) != 2 {
		t.Errorf("case sensitive = %+v, %v", exact.Matches, err)
	}

	// Gewone tekst: een punt of haakje is letterlijk; met Regex niet.
	literal, err := service.Files(ctx, e.root, FileSearchOptions{Query: "Hello()"})
	if err != nil || len(literal.Matches) != 1 || literal.Matches[0].Line != 3 {
		t.Errorf("literal = %+v, %v", literal.Matches, err)
	}
	regex, err := service.Files(ctx, e.root, FileSearchOptions{Query: `func [Hh]ello[0-9]?\(`, Regex: true})
	if err != nil || len(regex.Matches) != 2 {
		t.Errorf("regex = %+v, %v", regex.Matches, err)
	}

	none, err := service.Files(ctx, e.root, FileSearchOptions{Query: "bestaat-niet"})
	if err != nil || len(none.Matches) != 0 || none.Searched != 1 {
		t.Errorf("none = %+v, %v", none, err)
	}
}

func TestSearchFilesSkipsBinaryFilesAndIgnoredOnes(t *testing.T) {
	t.Parallel()

	e := searchRepo(t, map[string]string{"gewoon.txt": "naald\n", ".gitignore": "genegeerd.txt\n"})
	if err := os.WriteFile(filepath.Join(e.dir, "binair.bin"), []byte("naald\x00\x01\x02"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.write("genegeerd.txt", "naald\n")
	e.git("add", "binair.bin")
	e.git("commit", "--quiet", "-m", "binair")

	result, err := NewSearchService(e.workspace, nil).Files(context.Background(), e.root, FileSearchOptions{Query: "naald"})
	if err != nil || len(result.Matches) != 1 || result.Matches[0].Path != "gewoon.txt" {
		t.Errorf("matches = %+v, %v; want only gewoon.txt", result.Matches, err)
	}
}

func TestSearchFilesInAllRepositoriesIncludesRecentOnesAndSkipsMissingOnes(t *testing.T) {
	t.Parallel()

	here := searchRepo(t, map[string]string{"a.txt": "de naald zit hier\n"})
	elsewhere := searchRepo(t, map[string]string{"b.txt": "ook een naald\n"})
	missing := filepath.Join(t.TempDir(), "weg")
	service := NewSearchService(here.workspace, fakeRecents{items: []settings.Recent{
		{Path: elsewhere.root, Name: "elders"},
		{Path: here.root, Name: "dubbel"},
		{Path: missing, Name: "verdwenen"},
		{Path: t.TempDir(), Name: "geen-repository"},
	}})

	result, err := service.Files(context.Background(), here.root, FileSearchOptions{Query: "naald", All: true})
	if err != nil {
		t.Fatal(err)
	}

	names := []string{}
	for _, match := range result.Matches {
		names = append(names, match.Name)
	}
	if want := []string{filepath.Base(here.root), "elders"}; !slices.Equal(names, want) {
		t.Errorf("matches from %v, want %v (the tab first, each repository once)", names, want)
	}
	if result.Searched != 2 || !slices.Equal(result.Skipped, []string{"verdwenen", "geen-repository"}) {
		t.Errorf("searched %d, skipped %v", result.Searched, result.Skipped)
	}

	// Zonder All alleen de repository van de tab.
	single, err := service.Files(context.Background(), here.root, FileSearchOptions{Query: "naald"})
	if err != nil || len(single.Matches) != 1 || single.Searched != 1 {
		t.Errorf("single = %+v, %v", single, err)
	}
}

func TestSearchFilesLimitsWhatOneFileAndOneRepositoryGive(t *testing.T) {
	t.Parallel()

	// 20 bestanden met elk meer regels dan maxMatchesPerFile: samen meer dan maxMatchesPerRepository.
	var many strings.Builder
	for range maxMatchesPerFile + 20 {
		many.WriteString("treffer\n")
	}
	files := map[string]string{}
	for i := range 20 {
		files["map/bestand"+string(rune('a'+i))+".txt"] = many.String()
	}
	e := searchRepo(t, files)

	result, err := NewSearchService(e.workspace, nil).Files(context.Background(), e.root, FileSearchOptions{Query: "treffer"})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Matches) != maxMatchesPerRepository || !result.Truncated {
		t.Errorf("%d matches, truncated %v; want %d and truncated", len(result.Matches), result.Truncated, maxMatchesPerRepository)
	}
	perFile := map[string]int{}
	for _, match := range result.Matches {
		perFile[match.Path]++
	}
	for path, count := range perFile {
		if count > maxMatchesPerFile {
			t.Errorf("%s gave %d matches, at most %d", path, count, maxMatchesPerFile)
		}
	}
	// De aantallen per bestand zijn wel volledig: alle 20 bestanden, elk met al hun regels.
	if len(result.Files) != 20 {
		t.Fatalf("files = %d, want 20", len(result.Files))
	}
	for _, file := range result.Files {
		if file.Count != maxMatchesPerFile+20 || file.Repository != e.root {
			t.Errorf("file = %+v, want %d matches", file, maxMatchesPerFile+20)
		}
	}
}

func TestSearchFilesByWholeWordAndOnlyInSomePaths(t *testing.T) {
	t.Parallel()

	e := searchRepo(t, map[string]string{
		"docs/a.md":        "de cockpit\nde cockpits\n",
		"src/b.ts":         "cockpit()\n",
		"src/b.spec.ts":    "cockpit()\n",
		"README.md":        "cockpit\n",
		"src/deep/c.ts":    "cockpit\n",
		"src/deep/c.ts.md": "cockpit\n",
	})
	service := NewSearchService(e.workspace, nil)
	ctx := context.Background()

	paths := func(result FileSearch) []string {
		var files []string
		for _, file := range result.Files {
			files = append(files, file.Path+":"+strconv.Itoa(file.Count))
		}
		slices.Sort(files)

		return files
	}

	// Hele woorden: "cockpits" past niet.
	word, err := service.Files(ctx, e.root, FileSearchOptions{Query: "cockpit", WholeWord: true, Paths: []string{"docs/"}})
	if err != nil || !slices.Equal(paths(word), []string{"docs/a.md:1"}) {
		t.Errorf("whole word in docs/ = %v, %v", paths(word), err)
	}

	// Een patroon geldt in elke map; met "!" blijft iets erbuiten; "/" voorop is de root.
	ts, err := service.Files(ctx, e.root, FileSearchOptions{Query: "cockpit", Paths: []string{"*.ts", " !*.spec.ts ", ""}})
	if err != nil || !slices.Equal(paths(ts), []string{"src/b.ts:1", "src/deep/c.ts:1"}) {
		t.Errorf("*.ts without specs = %v, %v", paths(ts), err)
	}
	onlyOut, err := service.Files(ctx, e.root, FileSearchOptions{Query: "cockpit", Paths: []string{"!src/", "/README.md"}})
	if err != nil || !slices.Equal(paths(onlyOut), []string{"README.md:1"}) {
		t.Errorf("README.md without src/ = %v, %v", paths(onlyOut), err)
	}

	for _, bad := range [][]string{{"../buiten"}, {":(top)x"}, {"a\x00b"}, slices.Repeat([]string{"a"}, maxSearchPaths+1)} {
		if _, err := service.Files(ctx, e.root, FileSearchOptions{Query: "cockpit", Paths: bad}); !isCode(err, CodeInvalidArgument) {
			t.Errorf("paths %q: err = %v, want invalid_argument", bad, err)
		}
	}
}

func TestSearchContextGivesTheLinesAroundAMatchAndWhoLastChangedIt(t *testing.T) {
	t.Parallel()

	var lines strings.Builder
	for i := 1; i <= 30; i++ {
		lines.WriteString("regel " + strconv.Itoa(i) + "\n")
	}
	e := searchRepo(t, map[string]string{"a.txt": lines.String()})
	service := NewSearchService(e.workspace, nil)
	ctx := context.Background()

	got, err := service.Context(ctx, e.root, e.root, "a.txt", 15)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != 2*searchContextLines+1 || got.Lines[0].Line != 5 || got.Lines[10].Text != "regel 15" || got.Lines[20].Line != 25 {
		t.Errorf("lines = %+v", got.Lines)
	}
	if got.Last == nil || got.Last.Summary != "bestanden" || len(got.Last.Hash) != 40 || got.Uncommitted {
		t.Errorf("last = %+v, uncommitted %v", got.Last, got.Uncommitted)
	}

	// Aan het begin van het bestand minder regels ervoor; een regel die nog niet gecommit is, heeft geen commit.
	e.write("a.txt", "nieuw\n"+lines.String())
	first, err := service.Context(ctx, e.root, e.root, "a.txt", 1)
	if err != nil || len(first.Lines) != searchContextLines+1 || first.Lines[0].Text != "nieuw" || !first.Uncommitted || first.Last != nil {
		t.Errorf("first = %+v, %v", first, err)
	}

	// Alleen in een repository waar Search zoekt, en alleen binnen die repository.
	other := searchRepo(t, map[string]string{"b.txt": "x\n"})
	if _, err := service.Context(ctx, e.root, other.root, "b.txt", 1); !isCode(err, CodeInvalidArgument) {
		t.Errorf("other repository: err = %v, want invalid_argument", err)
	}
	if _, err := service.Context(ctx, e.root, e.root, "../a.txt", 1); !isCode(err, CodeInvalidArgument) {
		t.Errorf("outside: err = %v, want invalid_argument", err)
	}
	if _, err := service.Context(ctx, e.root, e.root, "weg.txt", 1); !isCode(err, CodeNotFound) {
		t.Errorf("missing file: err = %v, want not_found", err)
	}
	withRecent := NewSearchService(e.workspace, fakeRecents{items: []settings.Recent{{Path: other.root}}})
	if got, err := withRecent.Context(ctx, e.root, other.root, "b.txt", 1); err != nil || len(got.Lines) != 1 {
		t.Errorf("recent repository = %+v, %v", got, err)
	}
}

func TestSearchFilesRefusesWhatItCannotSearch(t *testing.T) {
	t.Parallel()

	e := searchRepo(t, map[string]string{"a.txt": "x\n"})
	service := NewSearchService(e.workspace, nil)
	ctx := context.Background()

	for _, query := range []string{"", "   ", "twee\nregels", strings.Repeat("x", maxSearchQuery+1)} {
		_, err := service.Files(ctx, e.root, FileSearchOptions{Query: query})
		assertCode(t, err, CodeInvalidArgument)
	}

	_, err := service.Files(ctx, e.root, FileSearchOptions{Query: "(", Regex: true})
	assertCode(t, err, CodeInvalidRegex)
	// Dezelfde tekens als gewone tekst zijn geen fout.
	if _, err := service.Files(ctx, e.root, FileSearchOptions{Query: "("}); err != nil {
		t.Errorf("a literal ( is fine: %v", err)
	}

	_, err = service.Files(ctx, t.TempDir(), FileSearchOptions{Query: "x"})
	assertCode(t, err, CodeNotOpen)

	// Een zoekopdracht die met - begint, is een zoekopdracht en geen optie.
	if _, err := service.Files(ctx, e.root, FileSearchOptions{Query: "--help"}); err != nil {
		t.Errorf("--help as text: %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = service.Files(cancelled, e.root, FileSearchOptions{Query: "x"})
	assertCode(t, err, CodeCancelled)
}
