package mcp

import (
	"encoding/json"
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
