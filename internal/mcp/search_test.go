package mcp

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"git-client-mx/internal/services"
)

func TestSearchFiles(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	if r.tools.Has("search_files") {
		t.Fatal("search_files hoort er zonder service niet te zijn")
	}

	svc := r.tools.services
	svc.Search = services.NewSearchService(r.workspace, nil)
	r.tools = NewTools(r.app, svc)

	r.write("src.ts", "const needle = 1\nconst other = 2\nneedle()\n")
	r.write("src.spec.ts", "needle in a test\n")
	r.git("add", "src.ts", "src.spec.ts")
	r.git("commit", "--quiet", "-m", "Bronnen")

	search := func(args string) searchResult {
		t.Helper()

		var result searchResult
		if err := json.Unmarshal([]byte(r.ok("search_files", args)), &result); err != nil {
			t.Fatal(err)
		}

		return result
	}

	found := search(`{"query":"needle"}`)
	if len(found.Matches) != 3 || found.Truncated {
		t.Fatalf("needle = %+v", found)
	}
	counts := map[string]int{}
	for _, file := range found.Files {
		counts[file.Path] = file.Count
	}
	if counts["src.ts"] != 2 || counts["src.spec.ts"] != 1 {
		t.Errorf("files = %+v", found.Files)
	}

	// Zonder hoofdletterverschil, tot caseSensitive het onderscheidt (a.txt heeft "TWEE").
	if got := search(`{"query":"twee"}`); len(got.Matches) != 1 || got.Matches[0].Path != "a.txt" || got.Matches[0].Line != 2 {
		t.Errorf("twee = %+v", got)
	}
	if got := search(`{"query":"twee","caseSensitive":true}`); len(got.Matches) != 0 {
		t.Errorf("twee caseSensitive = %+v", got)
	}

	if got := search(`{"query":"needle","paths":["!*.spec.ts"]}`); len(got.Matches) != 2 {
		t.Errorf("zonder spec = %+v", got)
	}
	if got := search(`{"query":"^const (needle|other)","regex":true}`); len(got.Matches) != 2 {
		t.Errorf("regex = %+v", got)
	}
	if got := search(`{"query":"needle","limit":1}`); len(got.Matches) != 1 || !got.Truncated {
		t.Errorf("limit 1 = %+v", got)
	}

	// Wat nog niet gevolgd wordt (nieuw.txt), vindt git grep niet; en het antwoord noemt de map op de schijf van de gebruiker niet.
	text := r.ok("search_files", `{"query":"nieuw"}`)
	if strings.Contains(text, "nieuw.txt") || strings.Contains(text, r.app.state.Root) {
		t.Errorf("untracked of pad in het antwoord: %s", text)
	}
}

func TestSearchFilesRejectsBadArguments(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	svc := r.tools.services
	svc.Search = services.NewSearchService(r.workspace, nil)
	r.tools = NewTools(r.app, svc)

	cases := []struct{ args, want string }{
		{`{}`, "query must not be empty"},
		{`{"query":"  "}`, "query must not be empty"},
		{`{"query":"x","limit":501}`, "limit must be between"},
		{`{"query":"x","limit":-1}`, "limit must be between"},
		// All bestaat bewust niet: de tool zoekt alleen in de open repository.
		{`{"query":"x","all":true}`, "Invalid arguments"},
		{`{"query":"a\nb"}`, "one line"},
		{`{"query":"(","regex":true}`, "invalid_regex"},
		{`{"query":"x","paths":["../buiten"]}`, "invalid path"},
	}

	for _, item := range cases {
		if text, failed := r.call("search_files", item.args); !failed || !strings.Contains(text, item.want) {
			t.Errorf("search_files(%s) = %q, failed=%v, want an error with %q", item.args, text, failed, item.want)
		}
	}
}

// Bladeren door de treffers: elke pagina is een stuk van dezelfde lijst, zonder dubbele of ontbrekende regels, tot nextOffset ontbreekt.
func TestSearchFilesPagesThroughTheMatches(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	svc := r.tools.services
	svc.Search = services.NewSearchService(r.workspace, nil)
	r.tools = NewTools(r.app, svc)

	var lines strings.Builder
	for i := range 7 {
		fmt.Fprintf(&lines, "needle %d\n", i)
	}
	r.write("many.txt", lines.String())
	r.git("add", "many.txt")
	r.git("commit", "--quiet", "-m", "Veel treffers")

	search := func(args string) searchResult {
		t.Helper()

		var result searchResult
		if err := json.Unmarshal([]byte(r.ok("search_files", args)), &result); err != nil {
			t.Fatal(err)
		}

		return result
	}

	all := search(`{"query":"needle"}`)
	if len(all.Matches) != 7 || all.NextOffset != 0 || all.Truncated {
		t.Fatalf("alles in één keer = %d treffers, nextOffset %d, truncated %v", len(all.Matches), all.NextOffset, all.Truncated)
	}

	// Pagina voor pagina, zoals een client doet: nextOffset van het ene antwoord is de offset van de volgende.
	var paged []searchMatch
	offset, pages := 0, 0
	for {
		page := search(fmt.Sprintf(`{"query":"needle","limit":3,"offset":%d}`, offset))
		pages++
		paged = append(paged, page.Matches...)

		if page.NextOffset == 0 {
			if page.Truncated {
				t.Error("de laatste pagina hoort niet truncated te zijn")
			}

			break
		}
		if !page.Truncated || len(page.Matches) != 3 || page.NextOffset != offset+3 {
			t.Fatalf("pagina %d: %d treffers, nextOffset %d, truncated %v", pages, len(page.Matches), page.NextOffset, page.Truncated)
		}
		if pages > 10 {
			t.Fatal("de pagina's houden niet op")
		}
		offset = page.NextOffset
	}
	if pages != 3 || !reflect.DeepEqual(paged, all.Matches) {
		t.Errorf("%d pagina's; de samengevoegde pagina's zijn niet gelijk aan alles in één keer:\n%v\n%v", pages, paged, all.Matches)
	}

	// Precies op het einde, voorbij het einde, en de lijst met bestanden die op elke pagina hetzelfde is.
	if end := search(`{"query":"needle","limit":4,"offset":3}`); len(end.Matches) != 4 || end.NextOffset != 0 {
		t.Errorf("de laatste 4 = %d treffers, nextOffset %d", len(end.Matches), end.NextOffset)
	}
	beyond := search(`{"query":"needle","offset":50}`)
	if beyond.Matches == nil || len(beyond.Matches) != 0 || beyond.NextOffset != 0 {
		t.Errorf("voorbij het einde = %+v (hoort een lege lijst te zijn, geen fout)", beyond)
	}
	if first, second := search(`{"query":"needle","limit":2}`), search(`{"query":"needle","limit":2,"offset":2}`); !reflect.DeepEqual(first.Files, second.Files) {
		t.Errorf("de lijst met bestanden verschilt per pagina: %v en %v", first.Files, second.Files)
	}

	for _, args := range []string{`{"query":"x","offset":-1}`, `{"query":"x","offset":100001}`} {
		if text, failed := r.call("search_files", args); !failed || !strings.Contains(text, "offset must be") {
			t.Errorf("search_files(%s) = %q, failed=%v", args, text, failed)
		}
	}
}
