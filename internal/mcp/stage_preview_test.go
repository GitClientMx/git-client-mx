package mcp

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/services"
)

func ctxLine(old, new int, text string) services.DiffLine {
	return services.DiffLine{Kind: services.LineContext, OldNumber: old, NewNumber: new, Content: text}
}

func addedLine(new int, text string) services.DiffLine {
	return services.DiffLine{Kind: services.LineAdded, NewNumber: new, Content: text}
}

func deletedLine(old int, text string) services.DiffLine {
	return services.DiffLine{Kind: services.LineDeleted, OldNumber: old, Content: text}
}

// exampleDiff is het voorbeeld uit docs/MCP-STAGE-LINES.md: drie hunks, waarvan de derde niet gekozen wordt.
func exampleDiff() services.FileDiff {
	return services.FileDiff{Hunks: []services.Hunk{
		{Header: "@@ -10,3 +10,4 @@ func Read() {", Lines: []services.DiffLine{
			ctxLine(10, 10, "\tvalue := load()"),
			addedLine(11, "\tlog.Print(value)"),
			deletedLine(11, "\treturn value"),
			ctxLine(12, 12, "}"),
		}},
		{Header: "@@ -80,2 +81,2 @@", Lines: []services.DiffLine{
			deletedLine(80, "old := 1"),
			addedLine(81, "old := 2"),
		}},
		{Header: "@@ -200,3 +201,4 @@", Lines: []services.DiffLine{
			ctxLine(200, 201, "a"),
			addedLine(202, "b"),
			addedLine(203, "c"),
			ctxLine(201, 204, "d"),
		}},
	}}
}

func TestStagePreviewOfTheDesignExample(t *testing.T) {
	t.Parallel()

	choices := []hunkChoice{
		{Hunk: 0, Header: "@@ -10,3 +10,4 @@ func Read() {", Lines: []int{1, 2}},
		{Hunk: 1, Header: "@@ -80,2 +81,2 @@", All: true},
	}

	preview, err := buildStagePreview(false, "internal/a.go", exampleDiff(), choices)
	if err != nil {
		t.Fatal(err)
	}

	want := strings.Join([]string{
		"@@ -10,3 +10,4 @@ func Read() {",
		"  10  \tvalue := load()",
		"+ 11  \tlog.Print(value)",
		"- 11  \treturn value",
		"  12  }",
		"",
		"@@ -80,2 +81,2 @@",
		"- 80  old := 1",
		"+ 81  old := 2",
		"",
		"Not staged: 2 other changed lines in 1 hunk of this file stay unstaged.",
	}, "\n")
	if got := strings.Join(preview.Details, "\n"); got != want {
		t.Errorf("Details =\n%s\nwant\n%s", got, want)
	}
	if preview.Title != "Stage 4 changed lines in internal/a.go" {
		t.Errorf("Title = %q", preview.Title)
	}
	if preview.Selected != 4 || preview.Remaining != 2 || preview.RemainingHunks != 1 {
		t.Errorf("tellingen = %+v", preview)
	}
}

func TestStagePreviewNormalisesTheSelection(t *testing.T) {
	t.Parallel()

	// Hunks in een andere volgorde, een regel dubbel en ongesorteerd: de service krijgt ze in de volgorde van de diff, zonder dubbelen.
	preview, err := buildStagePreview(false, "a.go", exampleDiff(), []hunkChoice{
		{Hunk: 1, Header: "@@ -80,2 +81,2 @@", Lines: []int{1, 0, 1}},
		{Hunk: 0, Header: "@@ -10,3 +10,4 @@ func Read() {", Lines: []int{2, 1, 2}},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []services.LineSelection{
		{Hunk: 0, Header: "@@ -10,3 +10,4 @@ func Read() {", Lines: []int{1, 2}},
		{Hunk: 1, Header: "@@ -80,2 +81,2 @@", Lines: []int{0, 1}},
	}
	if len(preview.Selection) != 2 || !slices.Equal(preview.Selection[0].Lines, want[0].Lines) || !slices.Equal(preview.Selection[1].Lines, want[1].Lines) ||
		preview.Selection[0].Hunk != 0 || preview.Selection[1].Hunk != 1 || preview.Selected != 4 {
		t.Errorf("Selection = %+v, want %+v", preview.Selection, want)
	}
}

func TestStagePreviewWording(t *testing.T) {
	t.Parallel()

	// Eén regel, en één regel die blijft: enkelvoud. Unstagen: andere woorden, andere slotregel.
	one, err := buildStagePreview(false, "a.go", exampleDiff(), []hunkChoice{{Hunk: 2, Header: "@@ -200,3 +201,4 @@", Lines: []int{1}}})
	if err != nil {
		t.Fatal(err)
	}
	if one.Title != "Stage 1 changed line in a.go" || !strings.HasSuffix(strings.Join(one.Details, "\n"), "Not staged: 5 other changed lines in 3 hunks of this file stay unstaged.") {
		t.Errorf("Title = %q, Details =\n%s", one.Title, strings.Join(one.Details, "\n"))
	}

	single := services.FileDiff{Hunks: []services.Hunk{{Header: "@@ -1,2 +1,2 @@", Lines: []services.DiffLine{deletedLine(1, "x"), addedLine(1, "y")}}}}
	last, err := buildStagePreview(false, "a.go", single, []hunkChoice{{Hunk: 0, Header: "@@ -1,2 +1,2 @@", Lines: []int{0}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := last.Details[len(last.Details)-1]; got != "Not staged: 1 other changed line in 1 hunk of this file stay unstaged." {
		t.Errorf("slotregel = %q", got)
	}

	all, err := buildStagePreview(false, "a.go", single, []hunkChoice{{Hunk: 0, Header: "@@ -1,2 +1,2 @@", All: true}})
	if err != nil {
		t.Fatal(err)
	}
	if got := all.Details[len(all.Details)-1]; got != "No other changes are left in this file: this stages all of it." {
		t.Errorf("slotregel bij alles = %q", got)
	}

	unstage, err := buildStagePreview(true, "a.go", exampleDiff(), []hunkChoice{{Hunk: 1, Header: "@@ -80,2 +81,2 @@", All: true}})
	if err != nil {
		t.Fatal(err)
	}
	if unstage.Title != "Unstage 2 changed lines in a.go" || !strings.HasSuffix(strings.Join(unstage.Details, "\n"), "Not unstaged: 4 other staged lines in 2 hunks of this file stay staged.") {
		t.Errorf("Title = %q, Details =\n%s", unstage.Title, strings.Join(unstage.Details, "\n"))
	}

	unstageAll, err := buildStagePreview(true, "a.go", single, []hunkChoice{{Hunk: 0, Header: "@@ -1,2 +1,2 @@", All: true}})
	if err != nil {
		t.Fatal(err)
	}
	if got := unstageAll.Details[len(unstageAll.Details)-1]; got != "No other staged changes are left in this file." {
		t.Errorf("slotregel bij alles unstagen = %q", got)
	}
}

// Wat in een hunk overgeslagen is tussen twee stukken die getoond worden, staat als een regel met puntjes.
func TestStagePreviewMarksWhatWasLeftOut(t *testing.T) {
	t.Parallel()

	diff := services.FileDiff{Hunks: []services.Hunk{{Header: "@@ -1,7 +1,7 @@", Lines: []services.DiffLine{
		ctxLine(1, 1, "c0"), deletedLine(2, "a"), ctxLine(3, 2, "c2"), ctxLine(4, 3, "c3"), ctxLine(5, 4, "c4"), addedLine(5, "b"), ctxLine(6, 6, "c6"),
	}}}}

	preview, err := buildStagePreview(false, "a.go", diff, []hunkChoice{{Hunk: 0, Header: "@@ -1,7 +1,7 @@", Lines: []int{1, 5}}})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"@@ -1,7 +1,7 @@",
		"  1  c0",
		"- 2  a",
		"  2  c2",
		"     ⋯",
		"  4  c4",
		"+ 5  b",
		"  6  c6",
	}
	if got := preview.Details[:len(want)]; !slices.Equal(got, want) {
		t.Errorf("Details =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestStagePreviewMakesHiddenCharactersVisible(t *testing.T) {
	t.Parallel()

	diff := services.FileDiff{Hunks: []services.Hunk{{Header: "@@ -1 +1,3 @@", Lines: []services.DiffLine{
		addedLine(1, "if admin\u202e { return }"),
		addedLine(2, "ok\u200b\u0000\x7f\r"),
		{Kind: services.LineAdded, NewNumber: 3, Content: "no end", NoNewline: true},
	}}}}

	preview, err := buildStagePreview(false, "dir/na\u202eme.go", diff, []hunkChoice{{Hunk: 0, Header: "@@ -1 +1,3 @@", All: true}})
	if err != nil {
		t.Fatal(err)
	}

	text := preview.Title + "\n" + strings.Join(preview.Details, "\n")
	for _, raw := range []string{"\u202e", "\u200b", "\x00", "\x7f", "\r"} {
		if strings.Contains(text, raw) {
			t.Errorf("de tekst bevat %q ongewijzigd:\n%s", raw, text)
		}
	}
	for _, want := range []string{"⟦U+202E⟧", "⟦U+200B⟧", "⟦U+0000⟧", "⟦U+007F⟧", "␍", "⟦no newline at end of file⟧", "dir/na⟦U+202E⟧me.go"} {
		if !strings.Contains(text, want) {
			t.Errorf("de tekst mist %q:\n%s", want, text)
		}
	}
}

func TestSafeText(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"gewoon":           "gewoon",
		"é日本\tok":          "é日本\tok",
		"a\u202eb":         "a⟦U+202E⟧b",
		"a\u2066b\u2069":   "a⟦U+2066⟧b⟦U+2069⟧",
		"a\u200db":         "a⟦U+200D⟧b",
		"a\ufeffb":         "a⟦U+FEFF⟧b",
		"a\u2028b":         "a⟦U+2028⟧b",
		"a\u0085b":         "a⟦U+0085⟧b",
		"a\x1b[31mb":       "a⟦U+001B⟧[31mb",
		"regel\r":          "regel␍",
		"a\xffb":           "a⟦0xFF⟧b",
		"a\xe2\x28\xa1":    "a⟦0xE2⟧(⟦0xA1⟧",
		"":                 "",
		"\ufffd":           "⟦U+FFFD⟧",
		"naïve café – ok.": "naïve café – ok.",
	}
	for input, want := range cases {
		if got := safeText(input); got != want {
			t.Errorf("safeText(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestStagePreviewLimits(t *testing.T) {
	t.Parallel()

	many := func(count int, text string) services.FileDiff {
		hunk := services.Hunk{Header: "@@ -1 +1 @@"}
		for i := range count {
			hunk.Lines = append(hunk.Lines, addedLine(i+1, text))
		}

		return services.FileDiff{Hunks: []services.Hunk{hunk}}
	}
	all := func(diff services.FileDiff) []hunkChoice {
		return []hunkChoice{{Hunk: 0, Header: diff.Hunks[0].Header, All: true}}
	}

	// Precies op de grens kan het, een regel erboven niet.
	atLimit := many(maxStageLines, "x")
	if _, err := buildStagePreview(false, "a.go", atLimit, all(atLimit)); err != nil {
		t.Errorf("%d regels: %v", maxStageLines, err)
	}
	over := many(maxStageLines+1, "x")
	if _, err := buildStagePreview(false, "a.go", over, all(over)); err == nil || !strings.Contains(err.Error(), "Choose fewer lines") {
		t.Errorf("%d regels = %v, want een weigering", maxStageLines+1, err)
	}

	// Te veel tekens in de bevestiging: 150 regels van 190 tekens.
	wide := many(150, strings.Repeat("w", 190))
	if _, err := buildStagePreview(false, "a.go", wide, all(wide)); err == nil || !strings.Contains(err.Error(), "characters") {
		t.Errorf("te brede bevestiging = %v", err)
	}

	// Een gekozen regel van meer dan maxPreviewLine tekens wordt geweigerd, niet ingekort.
	long := many(1, strings.Repeat("l", maxPreviewLine+1))
	if _, err := buildStagePreview(false, "a.go", long, all(long)); err == nil || !strings.Contains(err.Error(), "longer than") {
		t.Errorf("lange regel = %v", err)
	}

	// Een lange contextregel wordt wel ingekort: die wordt niet gestaged.
	context := services.FileDiff{Hunks: []services.Hunk{{Header: "@@ -1,2 +1,2 @@", Lines: []services.DiffLine{
		ctxLine(1, 1, strings.Repeat("c", maxContextText+50)), addedLine(2, "x"),
	}}}}
	preview, err := buildStagePreview(false, "a.go", context, []hunkChoice{{Hunk: 0, Header: "@@ -1,2 +1,2 @@", All: true}})
	if err != nil {
		t.Fatal(err)
	}
	if line := preview.Details[1]; !strings.HasSuffix(line, strings.Repeat("c", maxContextText)+"…") {
		t.Errorf("contextregel = %q", line)
	}

	// Te veel hunks.
	var choices []hunkChoice
	diff := services.FileDiff{}
	for i := range maxStageHunks + 1 {
		header := "@@ -" + string(rune('a'+i%26)) + " @@"
		diff.Hunks = append(diff.Hunks, services.Hunk{Header: header, Lines: []services.DiffLine{addedLine(1, "x")}})
		choices = append(choices, hunkChoice{Hunk: i, Header: header, All: true})
	}
	if _, err := buildStagePreview(false, "a.go", diff, choices); err == nil || !strings.Contains(err.Error(), "hunks in one go") {
		t.Errorf("te veel hunks = %v", err)
	}
}

func TestStagePreviewRefusesAChoiceThatDoesNotFit(t *testing.T) {
	t.Parallel()

	const header0, header1 = "@@ -10,3 +10,4 @@ func Read() {", "@@ -80,2 +81,2 @@"
	onlyContext := services.FileDiff{Hunks: []services.Hunk{{Header: "@@ -1 +1 @@", Lines: []services.DiffLine{ctxLine(1, 1, "x")}}}}

	cases := map[string]struct {
		diff    services.FileDiff
		choices []hunkChoice
		want    string
	}{
		"niets gekozen":        {exampleDiff(), nil, "Choose at least one hunk"},
		"hunk bestaat niet":    {exampleDiff(), []hunkChoice{{Hunk: 9, Header: header0, All: true}}, "not what get_hunks showed"},
		"negatieve hunk":       {exampleDiff(), []hunkChoice{{Hunk: -1, Header: header0, All: true}}, "not what get_hunks showed"},
		"andere kop":           {exampleDiff(), []hunkChoice{{Hunk: 0, Header: "@@ -1 +1 @@", All: true}}, "not what get_hunks showed"},
		"hunk dubbel":          {exampleDiff(), []hunkChoice{{Hunk: 1, Header: header1, All: true}, {Hunk: 1, Header: header1, Lines: []int{0}}}, "given twice"},
		"contextregel":         {exampleDiff(), []hunkChoice{{Hunk: 0, Header: header0, Lines: []int{0}}}, "context line"},
		"regel buiten de hunk": {exampleDiff(), []hunkChoice{{Hunk: 0, Header: header0, Lines: []int{4}}}, "has no line 4"},
		"negatieve regel":      {exampleDiff(), []hunkChoice{{Hunk: 0, Header: header0, Lines: []int{-1}}}, "has no line -1"},
		"regels en all":        {exampleDiff(), []hunkChoice{{Hunk: 1, Header: header1, Lines: []int{0}, All: true}}, "either lines or all"},
		"geen regels":          {exampleDiff(), []hunkChoice{{Hunk: 1, Header: header1}}, "no changed lines chosen"},
		"alleen context":       {onlyContext, []hunkChoice{{Hunk: 0, Header: "@@ -1 +1 @@", All: true}}, "no changed lines chosen"},
	}

	for name, item := range cases {
		_, err := buildStagePreview(false, "a.go", item.diff, item.choices)
		if err == nil || !strings.Contains(err.Error(), item.want) {
			t.Errorf("%s: %v, want an error with %q", name, err, item.want)
		}
		var tool toolError
		if err != nil && !errors.As(err, &tool) {
			t.Errorf("%s: %T, want een toolError (tekst voor het model)", name, err)
		}
	}

	if _, err := buildStagePreview(false, "a.go", exampleDiff(), []hunkChoice{{Hunk: 0, Header: "x", All: true}}); !errors.Is(err, errStaleSelection) {
		t.Errorf("een andere kop geeft %v, want errStaleSelection", err)
	}
}

// De gecontroleerde keuze is wat de service accepteert: bouw hem uit de echte diff van een echte repository, stage hem, en kijk wat er in de index staat.
func TestStagePreviewSelectionIsWhatTheServiceStagesWith(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	root := r.app.state.Root

	diff, err := r.tools.services.Changes.Diff(t.Context(), root, "a.txt", "", services.AreaUnstaged, false)
	if err != nil {
		t.Fatal(err)
	}

	preview, err := buildStagePreview(false, "a.txt", diff, []hunkChoice{{Hunk: 0, Header: diff.Hunks[0].Header, All: true}})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Selected != 1 || preview.Remaining != 0 || !strings.Contains(strings.Join(preview.Details, "\n"), "+ 3  drie") {
		t.Fatalf("preview = %+v\n%s", preview, strings.Join(preview.Details, "\n"))
	}

	if err := r.tools.services.Changes.StageLines(t.Context(), root, "a.txt", preview.Selection); err != nil {
		t.Fatal(err)
	}
	if staged := r.git("show", ":a.txt"); staged != "een\nTWEE\ndrie" {
		t.Errorf("index = %q", staged)
	}
}
