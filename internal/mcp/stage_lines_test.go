package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// twentyLines is een bestand van twintig regels; de wijzigingen van de tests liggen ver genoeg uit elkaar om twee hunks te geven.
func twentyLines(changed map[int]string) string {
	var b strings.Builder
	for i := 1; i <= 20; i++ {
		if text, ok := changed[i]; ok {
			b.WriteString(text + "\n")

			continue
		}
		fmt.Fprintf(&b, "regel %d\n", i)
	}

	return b.String()
}

// lineRepo is newRepo met m.txt erbij: twintig regels, gecommit, waarvan regel 2 en regel 15 in de werkmap veranderd zijn (twee hunks). De groep
// is aan en de vraag wordt goedgekeurd.
func lineRepo(t *testing.T) *repo {
	t.Helper()

	r := newRepo(t)
	r.write("m.txt", twentyLines(nil))
	r.git("add", "m.txt")
	r.git("commit", "--quiet", "-m", "m")
	r.write("m.txt", twentyLines(map[int]string{2: "TWEE", 15: "VIJFTIEN"}))
	r.app.actions = settings.MCPActions{Stage: true}
	r.app.approve = true

	return r
}

func TestStageLinesStagesOnlyTheChosenLines(t *testing.T) {
	t.Parallel()

	r := lineRepo(t)

	hunks := readHunks(t, r, `{"path":"m.txt"}`)
	if len(hunks.Hunks) != 2 {
		t.Fatalf("hunks = %+v", hunks)
	}

	// De tweede hunk, helemaal.
	args := fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":1,"header":%q,"all":true}]}`, hunks.Hunks[1].Header)
	text := r.ok("stage_lines", args)
	if want := "Staged 2 changed lines of m.txt. 2 other changed lines in 1 hunk stay unstaged."; text != want {
		t.Errorf("antwoord = %q, want %q", text, want)
	}

	staged := r.git("show", ":m.txt")
	if !strings.Contains(staged, "VIJFTIEN") || strings.Contains(staged, "TWEE") {
		t.Errorf("de index heeft regel 15 maar niet regel 2 hoort te hebben:\n%s", staged)
	}
	if work := r.git("diff", "--stat"); !strings.Contains(work, "m.txt") {
		t.Errorf("regel 2 hoort ongestaged te blijven: %q", work)
	}

	// De gebruiker kreeg de regels te zien, niet alleen het pad.
	if len(r.app.asked) != 1 {
		t.Fatalf("%d vragen, want 1", len(r.app.asked))
	}
	asked := r.app.asked[0]
	details := strings.Join(asked.Details, "\n")
	if asked.Tool != "stage_lines" || asked.Title != "Stage 2 changed lines in m.txt" || !strings.Contains(details, "+ 15  VIJFTIEN") || !strings.Contains(details, "- 15  regel 15") ||
		!strings.Contains(details, "Not staged: 2 other changed lines in 1 hunk of this file stay unstaged.") || strings.Contains(details, "TWEE") {
		t.Errorf("de bevestiging = %+v\n%s", asked, details)
	}
}

func TestStageLinesAcceptsLinesChosenWithTheNumbersOfGetHunks(t *testing.T) {
	t.Parallel()

	r := lineRepo(t)

	// Alleen de toegevoegde regel van een vervanging: de index krijgt de nieuwe regel erbij, de oude blijft staan.
	hunks := readHunks(t, r, `{"path":"m.txt"}`)
	var added int
	for _, line := range hunks.Hunks[0].Lines {
		if line.Kind == "added" {
			added = line.I
		}
	}

	args := fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":0,"header":%q,"lines":[%d]}]}`, hunks.Hunks[0].Header, added)
	if text := r.ok("stage_lines", args); !strings.HasPrefix(text, "Staged 1 changed line of m.txt.") {
		t.Errorf("antwoord = %q", text)
	}

	staged := r.git("show", ":m.txt")
	if !strings.Contains(staged, "TWEE") || !strings.Contains(staged, "regel 2") {
		t.Errorf("de index hoort de oude én de nieuwe regel te hebben:\n%s", staged)
	}
}

func TestUnstageLinesTakesLinesBackOut(t *testing.T) {
	t.Parallel()

	r := lineRepo(t)
	r.git("add", "m.txt")

	hunks := readHunks(t, r, `{"path":"m.txt","staged":true}`)
	if len(hunks.Hunks) != 2 || hunks.Area != "staged" {
		t.Fatalf("hunks = %+v", hunks)
	}

	args := fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":0,"header":%q,"all":true}]}`, hunks.Hunks[0].Header)
	text := r.ok("unstage_lines", args)
	if want := "Unstaged 2 changed lines of m.txt. 2 other changed lines in 1 hunk stay staged."; text != want {
		t.Errorf("antwoord = %q, want %q", text, want)
	}

	staged := r.git("show", ":m.txt")
	if strings.Contains(staged, "TWEE") || !strings.Contains(staged, "VIJFTIEN") {
		t.Errorf("de index hoort alleen regel 15 nog te hebben:\n%s", staged)
	}
	if got := r.app.asked[0]; got.Tool != "unstage_lines" || got.Title != "Unstage 2 changed lines in m.txt" || !strings.Contains(strings.Join(got.Details, "\n"), "Not unstaged: 2 other staged lines in 1 hunk of this file stay staged.") {
		t.Errorf("de bevestiging = %+v", got)
	}
}

// Het geval waar de hele opzet voor is: het bestand verandert terwijl de gebruiker nog moet antwoorden, met dezelfde kop en hetzelfde aantal
// regels. validate in git ziet dat niet; de vingerafdruk wel. Er wordt niets gestaged.
func TestStageLinesRefusesAFileThatChangedWhileTheUserWasAsked(t *testing.T) {
	t.Parallel()

	r := lineRepo(t)
	hunks := readHunks(t, r, `{"path":"m.txt"}`)
	before := r.git("show", ":m.txt")

	r.app.onConfirm = func() {
		// Zelfde vorm, zelfde kop, andere regel dan de gebruiker zag.
		r.write("m.txt", twentyLines(map[int]string{2: "TWEE", 15: "ANDERS"}))
		if header := readHunks(t, r, `{"path":"m.txt"}`).Hunks[1].Header; header != hunks.Hunks[1].Header {
			t.Errorf("de kop veranderde (%q): het geval klopt niet meer", header)
		}
	}

	args := fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":1,"header":%q,"all":true}]}`, hunks.Hunks[1].Header)
	text, failed := r.call("stage_lines", args)
	if !failed || !strings.Contains(text, "changed while the user was being asked") || !strings.Contains(text, "get_hunks") {
		t.Errorf("stage_lines = %q, failed=%v", text, failed)
	}
	if after := r.git("show", ":m.txt"); after != before {
		t.Errorf("de index veranderde toch:\n%s", after)
	}
	if last := r.app.audited[len(r.app.audited)-1]; last.Outcome != OutcomeFailed {
		t.Errorf("auditlog = %+v", last)
	}
}

// Een regel waar de gebruiker niet naar keek, mag veranderen zonder dat wat er gestaged wordt verandert.
func TestStageLinesIgnoresAChangeToLinesThatWereNotChosen(t *testing.T) {
	t.Parallel()

	r := lineRepo(t)
	hunks := readHunks(t, r, `{"path":"m.txt"}`)

	r.app.onConfirm = func() {
		r.write("m.txt", twentyLines(map[int]string{2: "NOG ANDERS", 15: "VIJFTIEN"}))
	}

	args := fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":1,"header":%q,"all":true}]}`, hunks.Hunks[1].Header)
	if text, failed := r.call("stage_lines", args); failed {
		t.Fatalf("stage_lines = %q", text)
	}
	if staged := r.git("show", ":m.txt"); !strings.Contains(staged, "VIJFTIEN") || strings.Contains(staged, "ANDERS") {
		t.Errorf("index:\n%s", staged)
	}
}

func TestStageLinesAsksNothingWhenTheChoiceDoesNotFit(t *testing.T) {
	t.Parallel()

	r := lineRepo(t)
	hunks := readHunks(t, r, `{"path":"m.txt"}`)
	header := hunks.Hunks[1].Header

	r.write("nieuw-bestand.txt", "x\n")
	r.write("data.bin", "ab\x00cd\x00")
	r.git("add", "data.bin")
	r.git("commit", "--quiet", "-m", "bin")
	r.write("data.bin", "ab\x00cd\x00ef\x00")
	r.git("mv", "a.txt", "b.txt")

	cases := map[string]struct{ args, want string }{
		"niet-gevolgd bestand": {`{"path":"nieuw.txt","hunks":[{"hunk":0,"header":"x","all":true}]}`, "does not track yet"},
		"binair bestand":       {`{"path":"data.bin","hunks":[{"hunk":0,"header":"x","all":true}]}`, "binary file"},
		"geen wijzigingen":     {`{"path":"bestaat-niet.txt","hunks":[{"hunk":0,"header":"x","all":true}]}`, "has no changes"},
		"andere kop":           {`{"path":"m.txt","hunks":[{"hunk":1,"header":"@@ -1 +1 @@","all":true}]}`, "get_hunks showed"},
		"hunk bestaat niet":    {fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":7,"header":%q,"all":true}]}`, header), "get_hunks showed"},
		"contextregel":         {fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":1,"header":%q,"lines":[0]}]}`, header), "context line"},
		"lege lijst":           {`{"path":"m.txt","hunks":[]}`, "Choose at least one hunk"},
		"geen pad":             {`{"hunks":[{"hunk":0,"header":"x","all":true}]}`, "path must not be empty"},
		"onbekend veld":        {fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":1,"header":%q,"all":true,"extra":1}]}`, header), "Invalid arguments"},
		"alles ongestaged":     {fmt.Sprintf(`{"path":"m.txt","staged":true,"hunks":[{"hunk":1,"header":%q,"all":true}]}`, header), "Invalid arguments"},
	}

	for name, item := range cases {
		if text, failed := r.call("stage_lines", item.args); !failed || !strings.Contains(text, item.want) {
			t.Errorf("%s: %q, failed=%v, want an error with %q", name, text, failed, item.want)
		}
	}

	// Een hernoemd bestand kan als geheel terug, niet in regels.
	if text, failed := r.call("unstage_lines", `{"path":"b.txt","hunks":[{"hunk":0,"header":"x","all":true}]}`); !failed || !strings.Contains(text, "no content") && !strings.Contains(text, "renamed or copied") && !strings.Contains(text, "only its mode or name") {
		t.Errorf("unstage_lines van een hernoemd bestand: %q, failed=%v", text, failed)
	}

	if len(r.app.asked) != 0 {
		t.Errorf("de gebruiker kreeg %d vragen voor keuzes die niet passen", len(r.app.asked))
	}
	if staged := r.git("show", ":m.txt"); strings.Contains(staged, "VIJFTIEN") {
		t.Errorf("er is iets gestaged:\n%s", staged)
	}
}

func TestStageLinesNeedsTheGroupAndTheAnswerOfTheUser(t *testing.T) {
	t.Parallel()

	r := lineRepo(t)
	hunks := readHunks(t, r, `{"path":"m.txt"}`)
	args := fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":1,"header":%q,"all":true}]}`, hunks.Hunks[1].Header)

	// De groep staat uit: er wordt niets gevraagd en niets gedaan.
	r.app.actions = settings.MCPActions{}
	if text, failed := r.call("stage_lines", args); !failed || !strings.Contains(text, "turned off") || !strings.Contains(text, "Stage and unstage") {
		t.Errorf("groep uit: %q, failed=%v", text, failed)
	}
	if len(r.app.asked) != 0 {
		t.Errorf("de gebruiker kreeg een vraag terwijl de groep uit staat")
	}

	// De gebruiker weigert.
	r.app.actions = settings.MCPActions{Stage: true}
	r.app.approve = false
	if text, failed := r.call("stage_lines", args); !failed || !strings.Contains(text, "refused") {
		t.Errorf("geweigerd: %q, failed=%v", text, failed)
	}
	if staged := r.git("show", ":m.txt"); strings.Contains(staged, "VIJFTIEN") {
		t.Errorf("er is iets gestaged na een weigering:\n%s", staged)
	}

	// Het auditlog noemt de actie en het aantal, maar nooit de inhoud van de regels.
	for _, entry := range r.app.audited {
		raw, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "VIJFTIEN") || strings.Contains(string(raw), "regel 15") {
			t.Errorf("het auditlog bevat regelinhoud: %s", raw)
		}
	}
	if len(r.app.audited) != 2 || r.app.audited[0].Outcome != OutcomeDisabled || r.app.audited[1].Outcome != OutcomeRefused || r.app.audited[1].Title != "Stage 2 changed lines in m.txt" {
		t.Errorf("auditlog = %+v", r.app.audited)
	}
}

func TestStageLinesRefusesMoreThanTheUserCanRead(t *testing.T) {
	t.Parallel()

	r := lineRepo(t)

	changed := map[int]string{}
	for i := 1; i <= 20; i++ {
		changed[i] = fmt.Sprintf("andere regel %d", i)
	}
	r.write("m.txt", twentyLines(changed))

	var bulk strings.Builder
	for i := range maxStageLines {
		fmt.Fprintf(&bulk, "extra %d\n", i)
	}
	r.write("m.txt", twentyLines(changed)+bulk.String())

	hunks := readHunks(t, r, `{"path":"m.txt"}`)
	args := fmt.Sprintf(`{"path":"m.txt","hunks":[{"hunk":0,"header":%q,"all":true}]}`, hunks.Hunks[0].Header)
	if text, failed := r.call("stage_lines", args); !failed || !strings.Contains(text, "Choose fewer lines") {
		t.Errorf("te veel regels: %q, failed=%v", text, failed)
	}
	if len(r.app.asked) != 0 {
		t.Errorf("de gebruiker kreeg een vraag over meer regels dan hij kan lezen")
	}
}

func TestSelectionFingerprint(t *testing.T) {
	t.Parallel()

	diff := exampleDiff()
	selection := []services.LineSelection{{Hunk: 0, Header: diff.Hunks[0].Header, Lines: []int{1, 2}}}
	base := selectionFingerprint("a.go", services.AreaUnstaged, diff, selection)
	if len(base) != 64 {
		t.Fatalf("vingerafdruk = %q", base)
	}
	if again := selectionFingerprint("a.go", services.AreaUnstaged, exampleDiff(), selection); again != base {
		t.Error("dezelfde diff geeft een andere vingerafdruk")
	}

	// Alles wat de gebruiker zag of wat de patch bepaalt, verandert hem.
	changeLine := func(edit func(*services.DiffLine)) string {
		other := exampleDiff()
		edit(&other.Hunks[0].Lines[1])

		return selectionFingerprint("a.go", services.AreaUnstaged, other, selection)
	}
	for name, got := range map[string]string{
		"inhoud":       changeLine(func(l *services.DiffLine) { l.Content += "x" }),
		"CR erbij":     changeLine(func(l *services.DiffLine) { l.Content += "\r" }),
		"regelnummer":  changeLine(func(l *services.DiffLine) { l.NewNumber++ }),
		"soort":        changeLine(func(l *services.DiffLine) { l.Kind = services.LineDeleted }),
		"geen newline": changeLine(func(l *services.DiffLine) { l.NoNewline = true }),
		"pad":          selectionFingerprint("b.go", services.AreaUnstaged, diff, selection),
		"gebied":       selectionFingerprint("a.go", services.AreaStaged, diff, selection),
		"andere regel": selectionFingerprint("a.go", services.AreaUnstaged, diff, []services.LineSelection{{Hunk: 0, Header: diff.Hunks[0].Header, Lines: []int{1}}}),
	} {
		if got == base || got == "" {
			t.Errorf("%s: vingerafdruk %q, hoort anders te zijn dan %q", name, got, base)
		}
	}

	// Niet gekozen regels tellen niet mee.
	other := exampleDiff()
	other.Hunks[0].Lines[0].Content = "iets anders"
	other.Hunks[1].Lines[0].Content = "ook"
	if got := selectionFingerprint("a.go", services.AreaUnstaged, other, selection); got != base {
		t.Error("een niet gekozen regel veranderde de vingerafdruk")
	}

	// Een hunk of regel die er niet meer is, of een andere kop, geeft een lege vingerafdruk.
	for name, bad := range map[string][]services.LineSelection{
		"andere kop":     {{Hunk: 0, Header: "@@ -1 +1 @@", Lines: []int{1}}},
		"hunk weg":       {{Hunk: 9, Header: diff.Hunks[0].Header, Lines: []int{1}}},
		"regel weg":      {{Hunk: 0, Header: diff.Hunks[0].Header, Lines: []int{99}}},
		"negatieve hunk": {{Hunk: -1, Header: diff.Hunks[0].Header, Lines: []int{1}}},
	} {
		if got := selectionFingerprint("a.go", services.AreaUnstaged, diff, bad); got != "" {
			t.Errorf("%s: vingerafdruk %q, hoort leeg te zijn", name, got)
		}
	}
}
