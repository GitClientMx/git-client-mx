package services

import (
	"context"
	"reflect"
	"strconv"
	"testing"
)

// scanEnv maakt een repository met veertig commits; elke derde bevat "needle".
func scanEnv(t *testing.T) (*env, *HistoryService) {
	t.Helper()

	e := openRepo(t)
	for i := 1; i <= 40; i++ {
		content := "regel " + strconv.Itoa(i) + "\n"
		if i%3 == 0 {
			content = "needle " + strconv.Itoa(i) + "\n"
		}
		e.commit("f.txt", content)
	}

	history := NewHistoryService(e.repos.workspace)
	history.scanChunk = 4

	return e, history
}

// Pagina's in stappen geven precies wat één grote pagina geeft, en een volgende pagina gaat verder
// waar de vorige ophield: de lijst van commits wordt één keer opgehaald en elk stuk één keer doorzocht.
func TestScanPagesContinue(t *testing.T) {
	t.Parallel()

	e, history := scanEnv(t)
	ctx := context.Background()
	query := HistoryQuery{Content: "needle"}

	all, err := history.Commits(ctx, e.root, query, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Entries) == 0 {
		t.Fatal("geen treffers")
	}

	var got []string
	offset := 0
	for {
		page, err := history.Log(ctx, e.root, query, offset, 5)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range page.Entries {
			got = append(got, entry.Hash)
		}
		offset += len(page.Entries)

		if !page.HasMore {
			break
		}

		// Midden in de zoektocht: de totaalstand is bekend en er is al iets doorzocht.
		if progress := history.SearchProgress(e.root); progress.Total != 40 || progress.Checked == 0 {
			t.Fatalf("voortgang tijdens het zoeken = %+v na offset %d", progress, offset)
		}
	}

	var want []string
	for _, entry := range all.Entries {
		want = append(want, entry.Hash)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("pagina's = %v, wil %v", got, want)
	}

	// De laatste pagina zocht het einde van de geschiedenis.
	if progress := history.SearchProgress(e.root); progress.Checked != progress.Total {
		t.Errorf("voortgang aan het einde = %+v", progress)
	}
}

// Een offset die niet aansluit (een andere zoekopdracht, of na een herstart) begint opnieuw en
// slaat de eerste treffers over, met hetzelfde resultaat als --skip.
func TestScanPageFromOffsetWithoutSession(t *testing.T) {
	t.Parallel()

	e, history := scanEnv(t)
	ctx := context.Background()
	query := HistoryQuery{Content: "needle"}

	want, err := history.Commits(ctx, e.root, query, 6, 4)
	if err != nil {
		t.Fatal(err)
	}
	got, err := history.Log(ctx, e.root, query, 6, 4)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(subjects(got), subjects(want)) || got.HasMore != want.HasMore || len(got.Entries) != 4 {
		t.Errorf("vanaf offset 6 = %v (%v), wil %v (%v)", subjects(got), got.HasMore, subjects(want), want.HasMore)
	}

	// En de pagina erna sluit weer aan op deze sessie.
	next, err := history.Log(ctx, e.root, query, 10, 4)
	if err != nil {
		t.Fatal(err)
	}
	wantNext, _ := history.Commits(ctx, e.root, query, 10, 4)
	if !reflect.DeepEqual(subjects(next), subjects(wantNext)) {
		t.Errorf("volgende pagina = %v, wil %v", subjects(next), subjects(wantNext))
	}
}

// Afbreken laat de sessie heel: de volgende aanroep met dezelfde offset gaat gewoon verder.
func TestScanCancelKeepsSession(t *testing.T) {
	t.Parallel()

	e, history := scanEnv(t)
	query := HistoryQuery{Content: "needle"}

	first, err := history.Log(context.Background(), e.root, query, 0, 3)
	if err != nil || len(first.Entries) != 3 {
		t.Fatalf("eerste pagina = %v, %v", subjects(first), err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = history.Log(ctx, e.root, query, 3, 3)
	assertCode(t, err, CodeCancelled)

	next, err := history.Log(context.Background(), e.root, query, 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := history.Commits(context.Background(), e.root, query, 3, 3)
	if !reflect.DeepEqual(subjects(next), subjects(want)) || len(next.Entries) != 3 {
		t.Errorf("na afbreken = %v, wil %v", subjects(next), subjects(want))
	}
}

// Met een pad (zonder --follow, dus een map) en een bericht blijven de filters werken.
func TestScanWithFilters(t *testing.T) {
	t.Parallel()

	e, history := scanEnv(t)
	ctx := context.Background()

	for _, query := range []HistoryQuery{
		{Content: "needle", Path: "."},
		{Content: "needle", Text: "f.txt"},
		{Content: "needle", All: true},
		{Content: "needle [0-9]+", ContentRegex: true},
	} {
		want, err := history.Commits(ctx, e.root, query, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		got, err := history.Log(ctx, e.root, query, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(subjects(got), subjects(want)) {
			t.Errorf("%+v: %v, wil %v", query, subjects(got), subjects(want))
		}
	}

	_, err := history.Log(ctx, e.root, HistoryQuery{Content: "(", ContentRegex: true}, 0, 10)
	assertCode(t, err, CodeInvalidRegex)
}
