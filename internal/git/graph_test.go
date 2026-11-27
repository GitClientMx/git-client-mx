package git

import (
	"reflect"
	"slices"
	"testing"
)

func TestGraphPinKeepsLaneLeft(t *testing.T) {
	t.Parallel()

	// Twee branches uit a: x (begint eerst) en p (vastgepind). Zonder pin kreeg x baan 0.
	var g Graph
	g.Pin([]string{"p"})

	x := g.Next("x", []string{"a"})
	p := g.Next("p", []string{"a"})
	a := g.Next("a", nil)

	if x.Column != 1 || p.Column != 0 || a.Column != 0 {
		t.Errorf("banen x=%d p=%d a=%d, wil 1, 0, 0", x.Column, p.Column, a.Column)
	}
	if x.Width != 2 {
		t.Errorf("breedte van x = %d, wil 2", x.Width)
	}
}

func TestGraphPinReservesLaneEvenWhenUnused(t *testing.T) {
	t.Parallel()

	// De baan van een vastgepinde tip blijft vrij, ook als die tip nog niet in beeld is.
	var g Graph
	g.Pin([]string{"zz"})

	if row := g.Next("c", []string{"b"}); row.Column != 1 {
		t.Errorf("c op baan %d, wil 1: baan 0 is gereserveerd", row.Column)
	}
}

func TestGraphPinNeverPutsOthersInReservedLanes(t *testing.T) {
	t.Parallel()

	// Drie gereserveerde banen, maar er komen vijf gewone tips tegelijk: geen enkele hoort in baan 0 tot en met 2,
	// ook niet als de lijst met banen korter is dan het aantal gereserveerde (reserved > aantal banen).
	var g Graph
	g.Pin([]string{"p1", "p2", "p3"})

	for i, hash := range []string{"a", "b", "c", "d", "e"} {
		if row := g.Next(hash, []string{"root" + hash}); row.Column != 3+i {
			t.Errorf("tip %s op baan %d, wil %d", hash, row.Column, 3+i)
		}
	}

	// Een vrijgekomen gewone baan wordt hergebruikt, maar nooit een gereserveerde.
	g.Next("roota", nil)
	if row := g.Next("f", []string{"rootf"}); row.Column != 3 {
		t.Errorf("tip f op baan %d, wil de vrijgekomen baan 3", row.Column)
	}

	// De gepinde tips zelf krijgen hun eigen plek links.
	for i, hash := range []string{"p1", "p2", "p3"} {
		if row := g.Next(hash, nil); row.Column != i {
			t.Errorf("gepinde tip %s op baan %d, wil %d", hash, row.Column, i)
		}
	}
}

func TestGraphPinTakenSlotFallsBackToOrdinaryLane(t *testing.T) {
	t.Parallel()

	// p1 en p2 wijzen naar dezelfde ouderketen: q (de tweede tip, ook gepind) is al verwacht door een kind in een
	// gewone baan, dus staat hij niet op zijn vrijgehouden plek; en een tweede tip met een bezette plek gaat naar een gewone baan.
	var g Graph
	g.Pin([]string{"p", "q"})

	first := g.Next("p", []string{"x"})
	if first.Column != 0 {
		t.Fatalf("p op baan %d, wil 0", first.Column)
	}

	// De plek van p is bezet door x; nog een tip die op die plek zou moeten, gaat naar een gewone baan.
	g2 := Graph{}
	g2.Pin([]string{"p"})
	g2.Next("p", []string{"x"})
	g2.pinned["y"] = 0

	if row := g2.Next("y", nil); row.Column < g2.reserved {
		t.Errorf("y op gereserveerde baan %d terwijl die bezet is", row.Column)
	}

}

func TestGraphPinMovesAncestorTipToItsOwnLane(t *testing.T) {
	t.Parallel()

	// m (main) heeft q, de tip van de vastgepinde branch, als eerste ouder: q is een voorouder van main en wordt dus
	// verwacht in de baan van main, die door de pin rechts van baan 0 begint. Op q buigt die lijn naar baan 0.
	var g Graph
	g.Pin([]string{"q"})

	m := g.Next("m", []string{"q"})
	q := g.Next("q", []string{"a"})
	a := g.Next("a", nil)

	if m.Column != 1 || q.Column != 0 || a.Column != 0 {
		t.Fatalf("banen m=%d q=%d a=%d, wil 1, 0, 0", m.Column, q.Column, a.Column)
	}
	if !slices.Contains(q.Edges, GraphEdge{From: 1, To: 0, Kind: EdgeTop, Color: m.Color}) {
		t.Errorf("q mist de lijn van baan 1 naar baan 0: %+v", q.Edges)
	}
	if a.Width != 1 {
		t.Errorf("a heeft breedte %d, wil 1: de oude baan is vrij", a.Width)
	}
}

func TestGraphLinear(t *testing.T) {
	t.Parallel()

	var g Graph

	rows := []GraphRow{g.Next("c", []string{"b"}), g.Next("b", []string{"a"}), g.Next("a", nil)}

	want := []GraphRow{
		{Column: 0, Width: 1, Edges: []GraphEdge{{From: 0, To: 0, Kind: EdgeBottom}}},
		{Column: 0, Width: 1, Edges: []GraphEdge{{From: 0, To: 0, Kind: EdgeTop}, {From: 0, To: 0, Kind: EdgeBottom}}},
		{Column: 0, Width: 1, Edges: []GraphEdge{{From: 0, To: 0, Kind: EdgeTop}}},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows =\n%+v\nwant\n%+v", rows, want)
	}
}

func TestGraphBranchAndMerge(t *testing.T) {
	t.Parallel()

	// m is een merge van b (main) en f (feature); beide komen uit a.
	var g Graph

	m := g.Next("m", []string{"b", "f"})
	f := g.Next("f", []string{"a"})
	b := g.Next("b", []string{"a"})
	a := g.Next("a", nil)

	assertRow(t, "m", m, GraphRow{Column: 0, Color: 0, Width: 2, Edges: []GraphEdge{
		{From: 0, To: 0, Kind: EdgeBottom, Color: 0},
		{From: 0, To: 1, Kind: EdgeBottom, Color: 1},
	}})
	assertRow(t, "f", f, GraphRow{Column: 1, Color: 1, Width: 2, Edges: []GraphEdge{
		{From: 1, To: 1, Kind: EdgeTop, Color: 1},
		{From: 1, To: 1, Kind: EdgeBottom, Color: 1},
		{From: 0, To: 0, Kind: EdgeThrough, Color: 0},
	}})
	assertRow(t, "b", b, GraphRow{Column: 0, Color: 0, Width: 2, Edges: []GraphEdge{
		{From: 0, To: 0, Kind: EdgeTop, Color: 0},
		{From: 0, To: 0, Kind: EdgeBottom, Color: 0},
		{From: 1, To: 1, Kind: EdgeThrough, Color: 1},
	}})
	// Beide banen verwachtten a: ze komen samen, en daarna is de graph leeg.
	assertRow(t, "a", a, GraphRow{Column: 0, Color: 0, Width: 2, Edges: []GraphEdge{
		{From: 0, To: 0, Kind: EdgeTop, Color: 0},
		{From: 1, To: 0, Kind: EdgeTop, Color: 1},
	}})
	if len(g.lanes) != 0 {
		t.Errorf("lanes na de root = %v, want leeg", g.lanes)
	}
}

func TestGraphReusesFreeLanes(t *testing.T) {
	t.Parallel()

	// Twee losse tips na elkaar: de tweede krijgt de vrijgekomen baan 0, met een eigen kleur.
	var g Graph

	g.Next("x", nil)
	y := g.Next("y", nil)

	if y.Column != 0 || y.Color != 1 || y.Width != 1 {
		t.Errorf("y = %+v", y)
	}
}

func TestGraphMergeIntoExistingLane(t *testing.T) {
	t.Parallel()

	// t1 en t2 zijn tips van twee branches; t2 is een merge met als tweede ouder p, die al in
	// de baan van t1 verwacht wordt.
	var g Graph

	g.Next("t1", []string{"p"})
	row := g.Next("t2", []string{"q", "p"})

	assertRow(t, "t2", row, GraphRow{Column: 1, Color: 1, Width: 2, Edges: []GraphEdge{
		{From: 1, To: 1, Kind: EdgeBottom, Color: 1},
		{From: 1, To: 0, Kind: EdgeBottom, Color: 0},
		{From: 0, To: 0, Kind: EdgeThrough, Color: 0},
	}})
}

func assertRow(t *testing.T, name string, got, want GraphRow) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s =\n%+v\nwant\n%+v", name, got, want)
	}
}
