package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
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

	var many strings.Builder
	for range 20 {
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
