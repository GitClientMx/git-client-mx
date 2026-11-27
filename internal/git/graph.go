package git

import "slices"

// EdgeKind zegt welk deel van een rij een lijn in de graph beslaat.
type EdgeKind string

// De soorten lijnen in een rij. Een rij heeft een boven- en een onderhelft, met de commit in
// het midden.
const (
	// EdgeThrough loopt over de hele rij rechtdoor: een branch die hier niets mee te maken heeft.
	EdgeThrough EdgeKind = "through"
	// EdgeTop loopt van de bovenkant van baan From naar de commit in baan To.
	EdgeTop EdgeKind = "top"
	// EdgeBottom loopt van de commit in baan From naar de onderkant van baan To.
	EdgeBottom EdgeKind = "bottom"
)

// GraphEdge is één lijn in een rij van de graph.
type GraphEdge struct {
	From  int
	To    int
	Kind  EdgeKind
	Color int
}

// GraphRow is het deel van de graph dat bij één commit hoort.
type GraphRow struct {
	// Column is de baan van de commit zelf.
	Column int
	Color  int
	// Width is het aantal banen dat in deze rij iets heeft.
	Width int
	Edges []GraphEdge
}

// Graph legt commits in banen, één commit tegelijk, in de volgorde van Log. Een baan houdt de
// hash vast van de commit die er als volgende in verwacht wordt; vrije banen worden hergebruikt,
// zodat de graph niet breder wordt dan het aantal branches dat tegelijk loopt.
//
// De toestand na de laatste commit blijft bewaard, dus de volgende pagina van de log kan gewoon
// verder.
type Graph struct {
	lanes     []string
	colors    []int
	nextColor int
	// pinned is per hash van een vastgepinde tip de baan die voor hem vrijgehouden wordt; reserved
	// is het aantal banen links dat alleen voor die tips is.
	pinned   map[string]int
	reserved int
}

// Pin houdt de meest linkse banen vrij voor de commits in tips, in die volgorde: staat zo'n
// commit als tip (of als tweede ouder van een merge) nog nergens in een baan, dan krijgt hij zijn
// eigen baan links en nemen andere branches een baan rechts daarvan. Roep het aan voor de eerste Next.
func (g *Graph) Pin(tips []string) {
	g.pinned = map[string]int{}
	for _, tip := range tips {
		if _, ok := g.pinned[tip]; !ok && tip != "" {
			g.pinned[tip] = len(g.pinned)
		}
	}
	g.reserved = len(g.pinned)
}

// Next legt commit hash met deze ouders in de graph en geeft de rij die erbij hoort.
func (g *Graph) Next(hash string, parents []string) GraphRow {
	before := slices.Clone(g.lanes)
	beforeColors := slices.Clone(g.colors)

	column := slices.Index(g.lanes, hash)
	if column == -1 {
		// Niemand verwachtte deze commit: het begin (de tip) van een branch.
		column = g.allocate(hash)
	} else {
		// De tip van een vastgepinde branch die een kind in een andere baan al verwachtte (hij is een voorouder van
		// een andere branch): vanaf hier loopt de lijn in zijn eigen baan links.
		column = g.moveToPinned(hash, column)
	}
	color := g.colors[column]

	row := GraphRow{Column: column, Color: color}

	// Bovenhelft: elke baan die deze commit verwachtte, komt hier samen. Een tweede kind van
	// dezelfde ouder had die ouder ook in een baan staan; die baan is nu klaar.
	for i, expected := range before {
		if expected != hash {
			continue
		}
		row.Edges = append(row.Edges, GraphEdge{From: i, To: column, Kind: EdgeTop, Color: beforeColors[i]})
		if i != column {
			g.free(i)
		}
	}

	// Onderhelft: de eerste ouder gaat in dezelfde baan verder, elke volgende ouder (een merge)
	// in de baan waar hij al verwacht wordt, of in een nieuwe.
	if len(parents) == 0 {
		g.free(column)
	} else {
		g.lanes[column] = parents[0]
		row.Edges = append(row.Edges, GraphEdge{From: column, To: column, Kind: EdgeBottom, Color: color})
	}
	for i := 1; i < len(parents); i++ {
		parent := parents[i]
		lane := slices.Index(g.lanes, parent)
		if lane == -1 {
			lane = g.allocate(parent)
		}
		row.Edges = append(row.Edges, GraphEdge{From: column, To: lane, Kind: EdgeBottom, Color: g.colors[lane]})
	}

	// Banen die er voor en na zijn en dezelfde commit verwachten, lopen rechtdoor.
	for i, expected := range before {
		if expected != "" && expected != hash && i < len(g.lanes) && g.lanes[i] == expected {
			row.Edges = append(row.Edges, GraphEdge{From: i, To: i, Kind: EdgeThrough, Color: beforeColors[i]})
		}
	}

	row.Width = max(used(before), used(g.lanes), column+1)
	g.trim()

	return row
}

// moveToPinned verplaatst hash van baan column naar de baan die voor hem is vrijgehouden, als hij vastgepind is en die baan vrij
// is. De commit komt dan in die baan, en de lijn die hem verwachtte buigt er in dezelfde rij naartoe.
func (g *Graph) moveToPinned(hash string, column int) int {
	slot, ok := g.pinned[hash]
	if !ok || slot == column {
		return column
	}

	// De vrijgehouden banen bestaan ook als er nog niets in staat.
	for len(g.lanes) < g.reserved {
		g.lanes = append(g.lanes, "")
		g.colors = append(g.colors, 0)
	}
	if g.lanes[slot] != "" {
		return column
	}

	g.lanes[slot] = hash
	g.colors[slot] = g.colors[column]

	return slot
}

// allocate zet hash in de eerste vrije baan, met een nieuwe kleur. Een vastgepinde tip krijgt de
// baan die voor hem is vrijgehouden; de rest begint rechts van die banen.
func (g *Graph) allocate(hash string) int {
	color := g.nextColor
	g.nextColor++

	// De vrijgehouden banen bestaan ook als er nog niets in staat.
	for len(g.lanes) < g.reserved {
		g.lanes = append(g.lanes, "")
		g.colors = append(g.colors, 0)
	}

	if slot, ok := g.pinned[hash]; ok && g.lanes[slot] == "" {
		g.lanes[slot] = hash
		g.colors[slot] = color

		return slot
	}

	if lane := slices.Index(g.lanes[g.reserved:], ""); lane != -1 {
		lane += g.reserved
		g.lanes[lane] = hash
		g.colors[lane] = color

		return lane
	}

	g.lanes = append(g.lanes, hash)
	g.colors = append(g.colors, color)

	return len(g.lanes) - 1
}

func (g *Graph) free(lane int) {
	g.lanes[lane] = ""
}

// trim haalt vrije banen aan het eind weg.
func (g *Graph) trim() {
	n := used(g.lanes)
	g.lanes = g.lanes[:n]
	g.colors = g.colors[:n]
}

// used is het aantal banen tot en met de laatste bezette.
func used(lanes []string) int {
	for i := len(lanes) - 1; i >= 0; i-- {
		if lanes[i] != "" {
			return i + 1
		}
	}

	return 0
}
