package mcp

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git-client-mx/internal/services"
)

func TestWindow(t *testing.T) {
	t.Parallel()

	items := []int{0, 1, 2, 3, 4}

	for name, test := range map[string]struct {
		offset, limit int
		want          []int
		next          int
	}{
		"eerste pagina":            {0, 2, []int{0, 1}, 2},
		"middelste pagina":         {2, 2, []int{2, 3}, 4},
		"laatste, korter":          {4, 2, []int{4}, 0},
		"precies het einde":        {3, 2, []int{3, 4}, 0},
		"alles in één":             {0, 10, []int{0, 1, 2, 3, 4}, 0},
		"offset op het eind":       {5, 2, []int{}, 0},
		"offset ver voorbij":       {99, 2, []int{}, 0},
		"één item per pagina":      {1, 1, []int{1}, 2},
		"laatste van één per keer": {4, 1, []int{4}, 0},
	} {
		page, next := window(items, test.offset, test.limit)
		if !slices.Equal(page, test.want) || next != test.next || page == nil {
			t.Errorf("%s: window(%d, %d) = %v, %d; verwacht %v, %d", name, test.offset, test.limit, page, next, test.want, test.next)
		}
	}

	if page, next := window([]int(nil), 0, 5); page == nil || len(page) != 0 || next != 0 {
		t.Errorf("window van niets = %v, %d: hoort een lege lijst te zijn, geen nil", page, next)
	}
}

func TestCheckOffset(t *testing.T) {
	t.Parallel()

	for _, ok := range []int{0, 1, maxOffset} {
		if err := checkOffset(ok); err != nil {
			t.Errorf("checkOffset(%d) = %v", ok, err)
		}
	}
	for _, bad := range []int{-1, maxOffset + 1} {
		if err := checkOffset(bad); err == nil {
			t.Errorf("checkOffset(%d) lukte", bad)
		}
	}
}

// pagedRepo is een repository met van elke lijst genoeg om over twee pagina's te vallen: vijf commits, vier tags, drie snapshots en vier
// bestanden in de hotspots.
func pagedRepo(t *testing.T) *repo {
	t.Helper()

	r := newRepo(t)
	svc := r.tools.services
	svc.Hotspots = services.NewHotspotService(r.workspace)
	snapshots := services.NewSnapshotService(r.workspace, nil)
	svc.Snapshots = snapshots
	r.tools = NewTools(r.app, svc)

	for _, name := range []string{"b.txt", "c.txt", "d.txt"} {
		r.write(name, name+"\n")
		r.git("add", name)
		r.git("commit", "--quiet", "-m", "Add "+name)
		r.git("tag", "v"+strconv.Itoa(len(name)+int(name[0]-'a')))
	}
	r.git("tag", "v0.1")

	for i := range 3 {
		r.write("a.txt", fmt.Sprintf("snapshot %d\n", i))
		if made, err := snapshots.Take(t.Context(), r.dir); err != nil || !made {
			t.Fatalf("Take %d = %v, %v", i, made, err)
		}
	}

	return r
}

// pages haalt een lijst op in stukken van limit en geeft de elementen, en hoeveel aanroepen dat kostte. Onderweg controleert het wat elke
// pagina belooft: nextOffset staat er precies als er meer is, en wijst naar het eerste element dat nog niet getoond is.
func (r *repo) pages(tool, key, extra string, limit int) (elements []json.RawMessage, calls int) {
	r.t.Helper()

	offset := 0
	for {
		if calls++; calls > 50 {
			r.t.Fatalf("%s: na %d pagina's nog steeds een nextOffset", tool, calls)
		}

		var page map[string]json.RawMessage
		if err := json.Unmarshal([]byte(r.ok(tool, fmt.Sprintf(`{%s"limit":%d,"offset":%d}`, extra, limit, offset))), &page); err != nil {
			r.t.Fatal(err)
		}
		var items []json.RawMessage
		if err := json.Unmarshal(page[key], &items); err != nil {
			r.t.Fatalf("%s: %q is geen lijst: %v (%s)", tool, key, err, page[key])
		}
		if len(items) > limit {
			r.t.Fatalf("%s: %d elementen op een pagina van %d", tool, len(items), limit)
		}
		elements = append(elements, items...)

		var next int
		if raw, ok := page["nextOffset"]; ok {
			if err := json.Unmarshal(raw, &next); err != nil || next == 0 {
				r.t.Fatalf("%s: nextOffset = %s, hoort bij een volgende pagina een positief getal te zijn", tool, raw)
			}
		}
		if hasMore, ok := page["hasMore"]; ok && (string(hasMore) == "true") != (next != 0) {
			r.t.Fatalf("%s: hasMore = %s maar nextOffset = %d", tool, hasMore, next)
		}
		if next == 0 {
			return elements, calls
		}
		if next != offset+len(items) {
			r.t.Fatalf("%s: nextOffset = %d na offset %d met %d elementen: er valt iets tussenuit", tool, next, offset, len(items))
		}
		offset = next
	}
}

func TestPagesAddUpToTheWholeList(t *testing.T) {
	t.Parallel()

	r := pagedRepo(t)

	for _, test := range []struct{ tool, key, extra string }{
		{"get_log", "commits", ""},
		{"list_tags", "tags", ""},
		{"list_tags", "tags", `"prefix":"v",`},
		{"get_reflog", "entries", ""},
		{"list_snapshots", "snapshots", ""},
		{"get_hotspots", "files", ""},
	} {
		whole, calls := r.pages(test.tool, test.key, test.extra, 20)
		if calls != 1 || len(whole) < 3 {
			t.Fatalf("%s: de hele lijst in één aanroep gaf %d aanroepen en %d elementen", test.tool, calls, len(whole))
		}

		parts, calls := r.pages(test.tool, test.key, test.extra, 2)
		if calls < 2 {
			t.Errorf("%s: pagina's van 2 gaven maar %d aanroep", test.tool, calls)
		}
		if len(parts) != len(whole) {
			t.Errorf("%s: %d elementen in pagina's, %d in één keer", test.tool, len(parts), len(whole))

			continue
		}
		for i := range whole {
			if string(parts[i]) != string(whole[i]) {
				t.Errorf("%s: element %d verschilt tussen pagina's en één keer:\n%s\n%s", test.tool, i, parts[i], whole[i])

				break
			}
		}
	}
}

func TestPastTheEndIsAnEmptyPage(t *testing.T) {
	t.Parallel()

	r := pagedRepo(t)

	for tool, key := range map[string]string{
		"get_log": "commits", "list_tags": "tags", "get_reflog": "entries", "list_snapshots": "snapshots", "get_hotspots": "files",
	} {
		text := r.ok(tool, `{"offset":9000}`)
		if !strings.Contains(text, `"`+key+`":[]`) || strings.Contains(text, "nextOffset") {
			t.Errorf("%s voorbij het einde = %s", tool, text)
		}
	}
}

func TestBadOffsetsAreRefused(t *testing.T) {
	t.Parallel()

	r := pagedRepo(t)

	for _, tool := range []string{"list_tags", "get_reflog", "list_snapshots", "get_hotspots"} {
		for _, bad := range []string{`{"offset":-1}`, fmt.Sprintf(`{"offset":%d}`, maxOffset+1), `{"offset":"2"}`, `{"offset":1.5}`} {
			if text, failed := r.call(tool, bad); !failed {
				t.Errorf("%s(%s) lukte: %s", tool, bad, text)
			}
		}
	}

	// De paden van get_hotspots zijn een andere vraag dan het rapport: er valt niets over te bladeren.
	if text, failed := r.call("get_hotspots", `{"paths":["a.txt"],"offset":1}`); !failed || !strings.Contains(text, "cannot be combined") {
		t.Errorf("get_hotspots met paths en offset: %v, %q", failed, text)
	}
}
