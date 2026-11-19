package services

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// addToIndex zet paden met hun inhoud direct in de index, zonder ze op schijf te maken: zo kan
// de test ook namen gebruiken die Windows niet toestaat (aux.txt, "a?b") of die te lang zijn. Alle
// paden gaan in één update-index; core.protectNTFS=false laat Git for Windows ze toe.
func (e *env) addToIndex(files map[string]string) {
	e.t.Helper()

	args := []string{"-c", "core.protectNTFS=false", "update-index", "--add"}
	for path, content := range files {
		out, err := git.NewRunner().RunInput(context.Background(), e.dir, []byte(content), "hash-object", "-w", "--stdin")
		if err != nil {
			e.t.Fatal(err)
		}
		args = append(args, "--cacheinfo", "100644,"+strings.TrimSpace(string(out))+","+path)
	}
	e.git(args...)
}

func (e *env) health() HealthReport {
	e.t.Helper()

	report, err := NewHealthService(e.workspace).Check(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}

	return report
}

func TestHealthAllFine(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.addToIndex(map[string]string{".gitattributes": "* text=auto\n", "README.md": "# Hoi\n", "src/main.go": "package main\n"})

	report := env.health()

	if report.Files != 3 {
		t.Errorf("Files = %d, want 3", report.Files)
	}
	if report.Windows != (runtime.GOOS == "windows") {
		t.Errorf("Windows = %v", report.Windows)
	}
	if report.LongPaths.Count+report.CaseCollisions.Count+report.ReservedNames.Count+report.LineEndings.CRLFCount+report.LargeFiles.Count != 0 {
		t.Errorf("een gezonde repository hoort niets te melden: %+v", report)
	}
	if report.LineEndings.TextFiles != 3 || report.LineEndings.Unruled != 0 || report.LineEndings.Proposal != "" {
		t.Errorf("LineEndings = %+v", report.LineEndings)
	}
	// Lege lijsten, geen nil: de frontend krijgt [] in plaats van null.
	if report.LongPaths.Paths == nil || report.CaseCollisions.Groups == nil || report.ReservedNames.Paths == nil ||
		report.LineEndings.CRLF == nil || report.LargeFiles.Files == nil {
		t.Errorf("een lijst is nil: %+v", report)
	}
}

func TestHealthRequiresOpenRepository(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	service := NewHealthService(env.workspace)
	ctx := context.Background()

	_, err := service.Check(ctx, env.dir)
	assertCode(t, err, CodeNotOpen)
	assertCode(t, service.EnableLongPaths(ctx, env.dir), CodeNotOpen)
	assertCode(t, service.WriteGitattributes(ctx, env.dir, "* text=auto\n", ""), CodeNotOpen)
}

func TestHealthLongPaths(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	// Ruim boven de grens, waar de werkmap ook staat: een map van 300 tekens, en een bestand van
	// 300 tekens in een korte map.
	longFolder := strings.Repeat("m", 300)
	longFile := "kort/" + strings.Repeat("b", 300) + ".txt"
	env.addToIndex(map[string]string{
		longFolder + "/a.txt": "a\n",
		longFolder + "/b.txt": "b\n",
		longFile:              "c\n",
		"gewoon.txt":          "d\n",
	})

	report := env.health()
	check := report.LongPaths

	base := env.root
	if runtime.GOOS != "windows" {
		base = `C:\` + filepath.Base(env.root)
	}
	if check.Base != base || check.FileLimit != WindowsPathLimit || check.FolderLimit != WindowsFolderLimit {
		t.Errorf("LongPaths = %+v", check)
	}
	baseLength := windowsLength(base) + 1
	want := []LongPath{
		{Path: "kort/" + strings.Repeat("b", 300) + ".txt", Length: baseLength + len(longFile)},
		// Van een te lange map alleen de map zelf, niet elk bestand erin.
		{Path: longFolder + "/", Length: baseLength + len(longFolder)},
	}
	if check.Count != 2 || !slices.Equal(check.Paths, want) {
		t.Errorf("Paths = %+v (count %d), want %+v", check.Paths, check.Count, want)
	}
	if check.Enabled {
		t.Error("core.longpaths hoort nog uit te staan")
	}

	if err := NewHealthService(env.workspace).EnableLongPaths(ctx, env.root); err != nil {
		t.Fatal(err)
	}

	if !env.health().LongPaths.Enabled {
		t.Error("na EnableLongPaths hoort core.longpaths aan te staan")
	}
	// In de config van de repository, niet in de globale.
	value, err := env.workspace.git.ScopedConfig(ctx, env.root, "local", "core.longpaths")
	if err != nil || value != "true" {
		t.Errorf("lokale core.longpaths = %q, %v", value, err)
	}
}

func TestLongPathLimits(t *testing.T) {
	t.Parallel()

	base := `C:\repo` // 7 tekens, plus het scheidingsteken: 8.
	fits := strings.Repeat("a", WindowsPathLimit-8)
	folderFits := strings.Repeat("m", WindowsFolderLimit-8)
	// Een emoji telt voor Windows als twee tekens (UTF-16), niet als de vier bytes van UTF-8.
	emojiFits := strings.Repeat("😀", (WindowsPathLimit-8)/2) + "x"
	emojiTooLong := strings.Repeat("😀", (WindowsPathLimit-8)/2+1)

	check := longPaths([]string{
		fits,
		fits + "b",
		folderFits + "/f",
		folderFits + "m/f",
		emojiFits,
		emojiTooLong,
	}, base)

	want := []LongPath{
		{Path: fits + "b", Length: WindowsPathLimit + 1},
		{Path: folderFits + "m/", Length: WindowsFolderLimit + 1},
		{Path: emojiTooLong, Length: WindowsPathLimit + 1},
	}
	if !slices.Equal(check.Paths, want) {
		t.Errorf("longPaths = %+v, want %+v", check.Paths, want)
	}
}

func TestHealthCaseCollisions(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.addToIndex(map[string]string{
		"Docs/a":        "1\n",
		"docs/a":        "2\n",
		"docs/b":        "3\n",
		"README":        "4\n",
		"readme":        "5\n",
		"src/Util/x.go": "6\n",
		"src/util/y.go": "7\n",
		// Botsende mappen binnen een botsende map: alleen de bovenste telt.
		"A/b/c/1": "8\n",
		"a/B/C/2": "9\n",
		// Een bestand en een map met dezelfde naam.
		"notes":   "10\n",
		"NOTES/x": "11\n",
		"anders":  "12\n",
	})

	check := env.health().CaseCollisions

	want := [][]string{
		{"A/", "a/"},
		{"Docs/", "docs/"},
		{"Docs/a", "docs/a"},
		{"NOTES/", "notes"},
		{"README", "readme"},
		{"src/Util/", "src/util/"},
	}
	var got [][]string
	for _, group := range check.Groups {
		got = append(got, group.Paths)
	}
	if check.Count != len(want) || !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("CaseCollisions = %v (count %d), want %v", got, check.Count, want)
	}
}

func TestHealthReservedNames(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.addToIndex(map[string]string{
		"aux.txt":        "1\n",
		"src/AUX":        "2\n",
		"nul/y":          "3\n",
		"nul/z":          "4\n",
		"COM1.log":       "5\n",
		"lpt9":           "6\n",
		"con.d/x":        "7\n",
		"trail.":         "8\n",
		"sp ace /x":      "9\n",
		"q?.txt":         "10\n",
		"x/a:b":          "11\n",
		`back\slash`:     "12\n",
		"auxiliary.txt":  "13\n",
		"com0.txt":       "14\n",
		"lpt10":          "15\n",
		"console.log":    "16\n",
		"gewoon/bestand": "17\n",
	})

	check := env.health().ReservedNames

	want := []ReservedName{
		{Path: "COM1.log", Name: "COM1.log", Problem: ReservedDevice},
		{Path: "aux.txt", Name: "aux.txt", Problem: ReservedDevice},
		{Path: `back\slash`, Name: `back\slash`, Problem: ReservedCharacter},
		{Path: "con.d/", Name: "con.d", Problem: ReservedDevice},
		{Path: "lpt9", Name: "lpt9", Problem: ReservedDevice},
		// Een foute map één keer, niet per bestand erin.
		{Path: "nul/", Name: "nul", Problem: ReservedDevice},
		{Path: "q?.txt", Name: "q?.txt", Problem: ReservedCharacter},
		{Path: "sp ace /", Name: "sp ace ", Problem: ReservedEnding},
		{Path: "src/AUX", Name: "AUX", Problem: ReservedDevice},
		{Path: "trail.", Name: "trail.", Problem: ReservedEnding},
		{Path: "x/a:b", Name: "a:b", Problem: ReservedCharacter},
	}
	if check.Count != len(want) || !slices.Equal(check.Paths, want) {
		t.Errorf("ReservedNames =\n%+v (count %d)\nwant\n%+v", check.Paths, check.Count, want)
	}
}

func TestWindowsNameProblem(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]ReservedProblem{
		"CON":         ReservedDevice,
		"Nul.tar.gz":  ReservedDevice,
		"aux .txt":    ReservedDevice,
		"COM¹":        ReservedDevice,
		"conout$":     ReservedDevice,
		"ctl\x01":     ReservedCharacter,
		"pi|pe":       ReservedCharacter,
		`"quote"`:     ReservedCharacter,
		"<tag>":       ReservedCharacter,
		"ster*":       ReservedCharacter,
		"eind ":       ReservedEnding,
		"connect.txt": "",
		"com10":       "",
		"lpt":         "",
		".gitignore":  "",
		"één.txt":     "",
	} {
		problem, bad := windowsNameProblem(name)
		if problem != want || bad != (want != "") {
			t.Errorf("windowsNameProblem(%q) = %q, %v; want %q", name, problem, bad, want)
		}
	}
}

func TestHealthLineEndings(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	env.git("config", "core.autocrlf", "input")
	env.addToIndex(map[string]string{
		"crlf.txt":  "a\r\nb\r\n",
		"mixed.txt": "a\r\nb\n",
		"lf.txt":    "a\nb\n",
		"bin.dat":   "\x00\x01\r\n",
		"run.sh":    "echo hoi\n",
		"make.BAT":  "@echo off\r\n",
	})

	check := env.health().LineEndings

	if check.AutoCRLF != "input" || check.AutoCRLFScope != "local" {
		t.Errorf("AutoCRLF = %q uit %q", check.AutoCRLF, check.AutoCRLFScope)
	}
	// bin.dat is binair: geen tekstbestand, en CRLF daarin is geen fout.
	if check.TextFiles != 5 || check.Unruled != 5 {
		t.Errorf("TextFiles = %d, Unruled = %d; want 5 en 5", check.TextFiles, check.Unruled)
	}
	wantCRLF := []LineEndingFile{{Path: "crlf.txt"}, {Path: "make.BAT"}, {Path: "mixed.txt", Mixed: true}}
	if check.CRLFCount != 3 || !slices.Equal(check.CRLF, wantCRLF) {
		t.Errorf("CRLF = %+v (count %d), want %+v", check.CRLF, check.CRLFCount, wantCRLF)
	}
	if check.Gitattributes != "" {
		t.Errorf("Gitattributes = %q, want leeg", check.Gitattributes)
	}
	for _, line := range []string{"* text=auto\n", "*.sh text eol=lf\n", "*.bat text eol=crlf\n"} {
		if !strings.Contains(check.Proposal, line) {
			t.Errorf("het voorstel mist %q:\n%s", line, check.Proposal)
		}
	}
	if strings.Contains(check.Proposal, "*.cmd") {
		t.Errorf("een regel voor .cmd zonder .cmd-bestanden:\n%s", check.Proposal)
	}

	service := NewHealthService(env.workspace)
	if err := service.WriteGitattributes(ctx, env.root, check.Proposal, check.Gitattributes); err != nil {
		t.Fatal(err)
	}
	env.assertContent(".gitattributes", check.Proposal)

	// De app schrijft het bestand, maar commit het niet. Met de regels erbij geldt voor elk
	// tekstbestand een regel; de bestanden met CRLF staan er nog zo in, tot ze opnieuw
	// genormaliseerd zijn.
	after := env.health().LineEndings
	if after.Unruled != 0 || after.Proposal != "" || after.CRLFCount != 3 || after.Gitattributes != check.Proposal {
		t.Errorf("LineEndings na schrijven = %+v", after)
	}
	status, err := env.changes.Status(ctx, env.root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(status.Files, func(f FileStatus) bool { return f.Path == ".gitattributes" }) {
		t.Errorf(".gitattributes hoort als nieuw bestand in de status te staan: %+v", status.Files)
	}
}

func TestHealthProposalKeepsExistingRules(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	existing := "*.png binary\r\n"
	env.write(".gitattributes", existing)
	env.addToIndex(map[string]string{"a.txt": "a\n"})

	proposal := env.health().LineEndings.Proposal

	// Eerst text=auto, daarna wat er stond: bij twee regels geldt de laatste. Met het regeleinde
	// dat het bestand al had.
	if !strings.HasPrefix(proposal, "# Line endings") || !strings.HasSuffix(proposal, "\r\n\r\n"+existing) ||
		!strings.Contains(proposal, "* text=auto\r\n") {
		t.Errorf("voorstel =\n%q", proposal)
	}
}

func TestWriteGitattributesRefusesChangedFile(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	service := NewHealthService(env.workspace)
	env.write(".gitattributes", "*.png binary\n")

	// De controle zag nog geen .gitattributes; intussen schreef iemand er een.
	assertCode(t, service.WriteGitattributes(ctx, env.root, "* text=auto\n", ""), CodeHealthStale)
	env.assertContent(".gitattributes", "*.png binary\n")

	for _, content := range []string{"", "  \n", "a\x00b", strings.Repeat("a", maxGitattributes+1)} {
		assertCode(t, service.WriteGitattributes(ctx, env.root, content, "*.png binary\n"), CodeInvalidArgument)
	}

	if err := service.WriteGitattributes(ctx, env.root, "* text=auto\n*.png binary\n", "*.png binary\n"); err != nil {
		t.Fatal(err)
	}
	env.assertContent(".gitattributes", "* text=auto\n*.png binary\n")
}

func TestWriteGitattributesRefusesFolder(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	if err := os.Mkdir(filepath.Join(env.dir, ".gitattributes"), 0o700); err != nil {
		t.Fatal(err)
	}
	env.addToIndex(map[string]string{"a.txt": "a\n"})

	// Geen voorstel voor iets dat geen gewoon bestand is, en ook niet schrijven.
	if proposal := env.health().LineEndings.Proposal; proposal != "" {
		t.Errorf("Proposal = %q, want leeg", proposal)
	}
	assertCode(t, NewHealthService(env.workspace).WriteGitattributes(context.Background(), env.root, "* text=auto\n", ""), CodeInvalidArgument)
}

func TestHealthLargeFiles(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	// Nullen comprimeren goed: de blobs nemen weinig ruimte, maar zijn groter dan de drempel.
	env.addToIndex(map[string]string{
		"assets/video.bin": strings.Repeat("\x00", LargeFileThreshold+2),
		"data/dump.sql":    strings.Repeat("a\n", LargeFileThreshold/2+1),
		"precies.bin":      strings.Repeat("\x00", LargeFileThreshold),
		"klein.txt":        "a\n",
	})

	check := env.health().LargeFiles

	want := []LargeFile{
		{Path: "assets/video.bin", Size: LargeFileThreshold + 2, Binary: true},
		{Path: "data/dump.sql", Size: LargeFileThreshold + 2, Binary: false},
	}
	if check.Threshold != LargeFileThreshold || check.Count != 2 || !slices.Equal(check.Files, want) {
		t.Errorf("LargeFiles = %+v, want %+v", check, want)
	}
}

func TestCaseCollisionsLimit(t *testing.T) {
	t.Parallel()

	var paths []string
	for i := range MaxHealthPaths + 5 {
		name := "f" + strings.Repeat("x", i)
		paths = append(paths, name, strings.ToUpper(name))
	}

	check := caseCollisions(paths)

	if check.Count != MaxHealthPaths+5 || len(check.Groups) != MaxHealthPaths {
		t.Errorf("Count = %d, groepen = %d", check.Count, len(check.Groups))
	}
}

func TestUndoEnableLongPaths(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	service := NewHealthService(env.workspace)
	undo := NewUndoService(env.workspace)

	if err := service.EnableLongPaths(ctx, env.root); err != nil {
		t.Fatal(err)
	}
	items, err := undo.List(ctx, env.root)
	if err != nil || len(items) != 1 || items[0].Kind != UndoLongPaths || items[0].Blocked != "" {
		t.Fatalf("Undo-lijst = %+v, %v; wil één core.longpaths-actie die kan", items, err)
	}

	if err := undo.Undo(ctx, env.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if value, err := env.workspace.git.ScopedConfig(ctx, env.root, "local", "core.longpaths"); err != nil || value != "" {
		t.Errorf("core.longpaths na Ongedaan maken = %q, %v; wil de sleutel weg", value, err)
	}

	// Stond hij al aan, dan valt er niets terug te draaien: geen record.
	if err := service.EnableLongPaths(ctx, env.root); err != nil {
		t.Fatal(err)
	}
	if err := service.EnableLongPaths(ctx, env.root); err != nil {
		t.Fatal(err)
	}
	items, _ = undo.List(ctx, env.root)
	if len(items) != 1 {
		t.Fatalf("na twee keer aanzetten staan er %d acties in de lijst, wil 1", len(items))
	}

	// Heeft iemand hem intussen anders gezet, dan blijft die keuze staan.
	if err := env.workspace.git.SetScopedConfig(ctx, env.root, "local", "core.longpaths", "false"); err != nil {
		t.Fatal(err)
	}
	assertCode(t, undo.Undo(ctx, env.root, items[0].ID), CodeUndoBlocked)
	if value, _ := env.workspace.git.ScopedConfig(ctx, env.root, "local", "core.longpaths"); value != "false" {
		t.Errorf("core.longpaths = %q, wil false (de keuze van de gebruiker)", value)
	}
}

func TestUndoWriteGitattributes(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	service := NewHealthService(env.workspace)
	undo := NewUndoService(env.workspace)

	// Er was geen bestand: Ongedaan maken haalt het weg.
	if err := service.WriteGitattributes(ctx, env.root, "* text=auto\n", ""); err != nil {
		t.Fatal(err)
	}
	items, err := undo.List(ctx, env.root)
	if err != nil || len(items) != 1 || items[0].Kind != UndoGitattributes || items[0].Blocked != "" {
		t.Fatalf("Undo-lijst = %+v, %v", items, err)
	}
	if err := undo.Undo(ctx, env.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(env.root, ".gitattributes")); !os.IsNotExist(err) {
		t.Errorf(".gitattributes hoort weg te zijn, Lstat gaf %v", err)
	}

	// Er was een bestand: Ongedaan maken zet de oude inhoud terug.
	env.write(".gitattributes", "*.png binary\n")
	if err := service.WriteGitattributes(ctx, env.root, "* text=auto\n*.png binary\n", "*.png binary\n"); err != nil {
		t.Fatal(err)
	}
	items, _ = undo.List(ctx, env.root)
	if err := undo.Undo(ctx, env.root, items[0].ID); err != nil {
		t.Fatal(err)
	}
	env.assertContent(".gitattributes", "*.png binary\n")

	// Is hij intussen veranderd, dan weigert Ongedaan maken en blijft het bestand zoals het is.
	if err := service.WriteGitattributes(ctx, env.root, "* text=auto\n", "*.png binary\n"); err != nil {
		t.Fatal(err)
	}
	items, _ = undo.List(ctx, env.root)
	env.write(".gitattributes", "* text=auto\n# van mij\n")
	assertCode(t, undo.Undo(ctx, env.root, items[0].ID), CodeUndoBlocked)
	env.assertContent(".gitattributes", "* text=auto\n# van mij\n")
}
