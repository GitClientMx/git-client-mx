package services

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"git-client-mx/internal/git"
)

// De gezondheidscontrole van een repository, de "Windows-dokter": wat in de inhoud van een
// repository op Windows (en deels op macOS) misgaat. Op elk platform, want een Linux-gebruiker
// met aux.txt breekt het voor zijn Windows-collega's; alleen de padlengte hangt af van waar de
// werkmap staat. Alles komt uit één `git ls-files` (zie git.TrackedFiles).

// Grenzen van de controle.
const (
	// WindowsPathLimit is het langste volledige pad van een bestand dat Git for Windows zonder
	// core.longpaths aankan: MAX_PATH (260) min de afsluitende NUL.
	WindowsPathLimit = 259
	// WindowsFolderLimit is hetzelfde voor een map: Windows houdt bij het maken van een map
	// ruimte voor een 8.3-naam over (MAX_PATH - 12), dus 247 tekens.
	WindowsFolderLimit = 247
	// LargeFileThreshold is vanaf welke grootte (10 MB) een bestand eigenlijk in Git LFS hoort:
	// elke versie zit voor altijd in de geschiedenis, en elke clone haalt ze allemaal op.
	LargeFileThreshold = 10 << 20
	// MaxHealthPaths is hoeveel paden elke controle hoogstens noemt; Count zegt hoeveel het er
	// waren.
	MaxHealthPaths = 200
	// maxGitattributes is de grootste .gitattributes waarvoor de app een voorstel maakt of die hij
	// schrijft; een echte is een paar kilobyte.
	maxGitattributes = 1 << 20
)

// CodeHealthStale betekent: .gitattributes veranderde sinds de controle; controleer opnieuw.
const CodeHealthStale = "health_stale"

// HealthReport is de uitkomst van de controle.
type HealthReport struct {
	// Files is het aantal paden in de index dat bekeken is.
	Files int `json:"files"`
	// Windows betekent: de app draait op Windows, en de padlengte is gemeten in de echte werkmap.
	Windows        bool               `json:"windows"`
	LongPaths      LongPathCheck      `json:"longPaths"`
	CaseCollisions CaseCollisionCheck `json:"caseCollisions"`
	// Normalization zijn de namen die alleen in Unicode-normalisatie verschillen (NFC en NFD).
	Normalization NormalizationCheck `json:"normalization"`
	ReservedNames ReservedNameCheck  `json:"reservedNames"`
	LineEndings   LineEndingCheck    `json:"lineEndings"`
	LargeFiles    LargeFileCheck     `json:"largeFiles"`
	// LFS zegt of de repository Git LFS gebruikt en of git-lfs er is: voor het advies bij grote
	// bestanden, en de melding als LFS gebruikt wordt zonder git-lfs.
	LFS LFSStatus `json:"lfs"`
}

// LongPathCheck zijn de paden die op Windows te lang zijn zonder core.longpaths.
type LongPathCheck struct {
	// Enabled is core.longpaths, uit welke scope ook.
	Enabled bool `json:"enabled"`
	// Base is de map waarvanaf gemeten is: op Windows de werkmap, elders de kortste plek waar een
	// Windows-collega hem kan klonen (C:\<naam>).
	Base string `json:"base"`
	// FileLimit en FolderLimit zijn WindowsPathLimit en WindowsFolderLimit.
	FileLimit   int        `json:"fileLimit"`
	FolderLimit int        `json:"folderLimit"`
	Paths       []LongPath `json:"paths"`
	Count       int        `json:"count"`
}

// LongPath is een pad dat te lang is: een bestand, of een map (eindigt op "/") waarvan alles
// erin te lang is.
type LongPath struct {
	Path string `json:"path"`
	// Length is de lengte van het volledige pad, met Base ervoor, in tekens zoals Windows ze telt.
	Length int `json:"length"`
}

// CaseCollisionCheck zijn de namen die alleen in hoofdletters verschillen.
type CaseCollisionCheck struct {
	Groups []CaseCollision `json:"groups"`
	Count  int             `json:"count"`
}

// CaseCollision is een groep namen die voor git verschillen en voor Windows en macOS dezelfde
// zijn. Een map eindigt op "/"; de bestanden van twee mappen komen samen in één map.
type CaseCollision struct {
	Paths []string `json:"paths"`
}

// ReservedNameCheck zijn de namen die Windows niet toestaat.
type ReservedNameCheck struct {
	Paths []ReservedName `json:"paths"`
	Count int            `json:"count"`
}

// ReservedProblem is waarom Windows een naam niet toestaat.
type ReservedProblem string

// De redenen.
const (
	// ReservedDevice: een apparaatnaam zoals con, aux of com1, ook met een extensie (aux.txt).
	ReservedDevice ReservedProblem = "device"
	// ReservedEnding: de naam eindigt op een punt of een spatie; Windows laat die weg.
	ReservedEnding ReservedProblem = "ending"
	// ReservedCharacter: de naam heeft een teken dat Windows niet toestaat: <>:"\|?* of een
	// stuurteken.
	ReservedCharacter ReservedProblem = "character"
)

// ReservedName is een pad met een naam die Windows niet toestaat.
type ReservedName struct {
	// Path loopt tot en met die naam; een map eindigt op "/" en geldt voor alles erin.
	Path string `json:"path"`
	// Name is het deel van het pad dat Windows weigert.
	Name    string          `json:"name"`
	Problem ReservedProblem `json:"problem"`
}

// LineEndingCheck gaat over regeleinden: of .gitattributes ze vastlegt, en welke bestanden met
// CRLF in de repository staan.
type LineEndingCheck struct {
	// AutoCRLF is core.autocrlf ("true", "false", "input", of leeg als hij nergens staat), en
	// AutoCRLFScope waar hij staat.
	AutoCRLF      string `json:"autoCrlf"`
	AutoCRLFScope string `json:"autoCrlfScope"`
	// TextFiles zijn de tekstbestanden in de index; Unruled zijn er daarvan waarvoor geen regel
	// over regeleinden in .gitattributes staat. Die hangen af van core.autocrlf van wie ze commit.
	TextFiles int `json:"textFiles"`
	Unruled   int `json:"unruled"`
	// CRLF zijn de tekstbestanden die met CRLF of gemengde regeleinden in de index staan.
	CRLF      []LineEndingFile `json:"crlf"`
	CRLFCount int              `json:"crlfCount"`
	// Gitattributes is .gitattributes in de werkmap zoals hij nu is; leeg als hij er niet is.
	// WriteGitattributes krijgt hem terug, om te zien of hij intussen veranderde.
	Gitattributes string `json:"gitattributes"`
	// Proposal is een voorstel voor de nieuwe .gitattributes; leeg als het niet nodig is (elk
	// tekstbestand heeft een regel) of niet kan (.gitattributes is geen gewoon bestand).
	Proposal string `json:"proposal"`
}

// LineEndingFile is een tekstbestand met CRLF in de index; Mixed als er ook LF in staat.
type LineEndingFile struct {
	Path  string `json:"path"`
	Mixed bool   `json:"mixed"`
}

// LargeFileCheck zijn de grote bestanden in de index.
type LargeFileCheck struct {
	// Threshold is LargeFileThreshold.
	Threshold int64       `json:"threshold"`
	Files     []LargeFile `json:"files"`
	Count     int         `json:"count"`
}

// LargeFile is een bestand boven de drempel; Binary als git het als binair herkent.
type LargeFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Binary bool   `json:"binary"`
}

// HealthService controleert of een repository overal goed uitcheckt, en lost op wat de app kan
// oplossen: core.longpaths aanzetten, en een .gitattributes voor de regeleinden schrijven.
type HealthService struct {
	workspace *Workspace
}

// NewHealthService maakt een HealthService.
func NewHealthService(workspace *Workspace) *HealthService {
	return &HealthService{workspace: workspace}
}

// Check controleert de paden in de index van root: te lange paden, namen die alleen in
// hoofdletters verschillen, namen die Windows niet toestaat, regeleinden en grote bestanden. Hij
// verandert niets.
func (s *HealthService) Check(ctx context.Context, root string) (HealthReport, error) {
	if err := s.workspace.require(root); err != nil {
		return HealthReport{}, err
	}

	return s.check(ctx, root)
}

// check is Check zonder de controle dat root open is.
func (s *HealthService) check(ctx context.Context, root string) (HealthReport, error) {
	runner := s.workspace.git
	entries, err := runner.TrackedFiles(ctx, root)
	if err != nil {
		return HealthReport{}, toError(err)
	}
	config, err := runner.HealthConfig(ctx, root)
	if err != nil {
		return HealthReport{}, toError(err)
	}
	current, err := readGitattributes(root)
	if err != nil && !errors.Is(err, errNotRegular) {
		return HealthReport{}, toError(err)
	}
	// Alleen voor een gewone .gitattributes (of geen) doet de app een voorstel.
	usable := err == nil
	lfs, err := lfsStatus(ctx, runner, root)
	if err != nil {
		return HealthReport{}, err
	}

	paths := make([]string, len(entries))
	for i, entry := range entries {
		paths[i] = entry.Path
	}

	windows := runtime.GOOS == "windows"
	base := root
	if !windows {
		base = `C:\` + filepath.Base(root)
	}

	report := HealthReport{
		Files:          len(entries),
		Windows:        windows,
		LongPaths:      longPaths(paths, base),
		CaseCollisions: caseCollisions(paths),
		Normalization:  normalizationCollisions(paths),
		ReservedNames:  reservedNames(paths),
		LineEndings:    lineEndings(entries, current, usable),
		LargeFiles:     largeFiles(entries),
		LFS:            lfs,
	}
	report.LongPaths.Enabled = config.LongPaths
	report.LineEndings.AutoCRLF = config.AutoCRLF
	report.LineEndings.AutoCRLFScope = config.AutoCRLFScope

	return report, nil
}

// EnableLongPaths zet core.longpaths aan in de config van de repository (niet globaal): Git for
// Windows kan daarna paden boven 260 tekens aan. Verkenner en andere programma's soms nog niet.
func (s *HealthService) EnableLongPaths(ctx context.Context, root string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	previous, err := s.workspace.git.ScopedConfig(ctx, root, "local", "core.longpaths")
	if err != nil {
		return toError(err)
	}
	if err := s.workspace.git.SetScopedConfig(ctx, root, "local", "core.longpaths", "true"); err != nil {
		return toError(err)
	}
	if previous != "true" {
		s.workspace.record(ctx, root, undoRecord{
			Kind: UndoLongPaths, Title: "Turn on long paths", Name: "core.longpaths", Before: previous, After: "true",
		})
	}

	return nil
}

// WriteGitattributes schrijft content als .gitattributes in de werkmap van root; committen doet
// de gebruiker zelf. previous is .gitattributes zoals de controle hem zag (Gitattributes in het
// rapport): veranderde hij intussen, dan is de fout health_stale en blijft hij zoals hij is.
func (s *HealthService) WriteGitattributes(ctx context.Context, root, content, previous string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(content) == "":
		return invalidArgument("the new .gitattributes is empty")
	case len(content) > maxGitattributes:
		return invalidArgument("the new .gitattributes is too large")
	case !utf8.ValidString(content) || strings.ContainsRune(content, 0):
		return invalidArgument("the new .gitattributes is not text")
	}

	current, err := readGitattributes(root)
	switch {
	case errors.Is(err, errNotRegular):
		return invalidArgument(".gitattributes is not a regular file")
	case err != nil:
		return toError(err)
	case current != previous:
		return &Error{Code: CodeHealthStale, Detail: ".gitattributes"}
	}

	if err := ctx.Err(); err != nil {
		return toError(err)
	}

	_, statErr := os.Lstat(filepath.Join(root, ".gitattributes"))
	if err := os.WriteFile(filepath.Join(root, ".gitattributes"), []byte(content), 0o644); err != nil {
		return toError(err)
	}
	s.workspace.record(ctx, root, undoRecord{
		Kind: UndoGitattributes, Title: "Write .gitattributes", Text: previous, Existed: statErr == nil, After: gitattributesHash(content),
	})

	return nil
}

// gitattributesHash is de vingerafdruk van de inhoud van .gitattributes, om te zien of hij sinds de
// app hem schreef veranderde.
func gitattributesHash(content string) string {
	sum := sha256.Sum256([]byte(content))

	return hex.EncodeToString(sum[:])
}

// restoreGitattributes zet .gitattributes terug zoals rec hem bewaarde: de oude inhoud, of weg als
// hij er niet was. Is hij sinds de app hem schreef veranderd, dan blijft hij staan (health_stale):
// UndoService.blocked ziet dat al, maar er kan tijd tussen de controle en het schrijven zitten.
func restoreGitattributes(root string, rec undoRecord) error {
	current, err := readGitattributes(root)
	if err != nil {
		return err
	}
	if gitattributesHash(current) != rec.After {
		return &Error{Code: CodeHealthStale, Detail: ".gitattributes"}
	}

	file := filepath.Join(root, ".gitattributes")
	if !rec.Existed {
		return os.Remove(file)
	}

	return os.WriteFile(file, []byte(rec.Text), 0o644)
}

// errNotRegular: .gitattributes is een map, een link of iets anders dan een gewoon bestand.
var errNotRegular = errors.New(".gitattributes is not a regular file")

// readGitattributes leest .gitattributes in de werkmap van root; leeg als hij er niet is. Een
// link volgt de app niet: schrijven zou dan buiten de repository kunnen komen.
func readGitattributes(root string) (string, error) {
	file := filepath.Join(root, ".gitattributes")

	info, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxGitattributes {
		return "", errNotRegular
	}

	content, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}

	return string(content), nil
}

// longPaths zoekt de paden die met base ervoor te lang zijn voor Windows: een bestand boven
// WindowsPathLimit, of een map boven WindowsFolderLimit. Van een te lange map noemt hij alleen de
// map zelf (de bovenste), niet alles erin.
func longPaths(paths []string, base string) LongPathCheck {
	check := LongPathCheck{Base: base, FileLimit: WindowsPathLimit, FolderLimit: WindowsFolderLimit, Paths: []LongPath{}}
	// Het scheidingsteken tussen base en het pad telt mee.
	baseLength := windowsLength(base) + 1
	seen := map[string]bool{}

	for _, p := range paths {
		found := LongPath{}
		for i := range len(p) {
			if p[i] != '/' {
				continue
			}
			if length := baseLength + windowsLength(p[:i]); length > WindowsFolderLimit {
				found = LongPath{Path: p[:i+1], Length: length}

				break
			}
		}
		if found.Path == "" {
			if length := baseLength + windowsLength(p); length > WindowsPathLimit {
				found = LongPath{Path: p, Length: length}
			}
		}
		if found.Path == "" || seen[found.Path] {
			continue
		}

		seen[found.Path] = true
		check.Count++
		if len(check.Paths) < MaxHealthPaths {
			check.Paths = append(check.Paths, found)
		}
	}

	return check
}

// windowsLength is de lengte van s zoals Windows hem telt: in UTF-16-eenheden.
func windowsLength(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}

	return n
}

// caseCollisions zoekt namen (van bestanden en mappen) die alleen in hoofdletters verschillen. Een
// groep mappen binnen een map die zelf al botst, laat hij weg: die volgt uit de bovenste. Een
// groep met een bestand noemt hij altijd, want daar overschrijft het ene bestand het andere.
func caseCollisions(paths []string) CaseCollisionCheck {
	// Per naam in hoofdletters de schrijfwijzen, in de volgorde waarin ze voorkomen.
	names := map[string][]string{}
	seenFolders := map[string]bool{}
	add := func(name string) {
		key := foldCase(strings.TrimSuffix(name, "/"))
		names[key] = append(names[key], name)
	}

	for _, p := range paths {
		for i := range len(p) {
			if p[i] == '/' && !seenFolders[p[:i]] {
				seenFolders[p[:i]] = true
				add(p[:i+1])
			}
		}
		add(p)
	}

	check := CaseCollisionCheck{Groups: []CaseCollision{}}
	groups := collidingGroups(names)

	check.Count = len(groups)
	for _, group := range groups[:min(len(groups), MaxHealthPaths)] {
		check.Groups = append(check.Groups, CaseCollision{Paths: group})
	}

	return check
}

// foldCase maakt van twee namen die Windows (NTFS) als dezelfde ziet dezelfde sleutel: NTFS
// vergelijkt namen in hoofdletters.
func foldCase(name string) string {
	return strings.ToUpper(name)
}

// reservedNames zoekt namen die Windows niet toestaat; Git for Windows weigert zo'n pad uit te
// checken ("invalid path"). Per pad de eerste foute naam; een foute map noemt hij één keer.
func reservedNames(paths []string) ReservedNameCheck {
	check := ReservedNameCheck{Paths: []ReservedName{}}
	seen := map[string]bool{}

	for _, p := range paths {
		start := 0
		for start <= len(p) {
			end := strings.IndexByte(p[start:], '/')
			folder := end >= 0
			if !folder {
				end = len(p) - start
			}
			name := p[start : start+end]

			if problem, bad := windowsNameProblem(name); bad {
				found := ReservedName{Path: p[:start+end], Name: name, Problem: problem}
				if folder {
					found.Path += "/"
				}
				if !seen[found.Path] {
					seen[found.Path] = true
					check.Count++
					if len(check.Paths) < MaxHealthPaths {
						check.Paths = append(check.Paths, found)
					}
				}

				break
			}
			start += end + 1
		}
	}

	return check
}

// windowsNameProblem zegt waarom Windows de naam (één deel van een pad) niet toestaat, zoals Git
// for Windows dat controleert (is_valid_win32_path) en wat Windows als apparaat opent.
func windowsNameProblem(name string) (ReservedProblem, bool) {
	if strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || strings.ContainsRune(`<>:"\|?*`, r) }) {
		return ReservedCharacter, true
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return ReservedEnding, true
	}
	if isDeviceName(name) {
		return ReservedDevice, true
	}

	return "", false
}

// isDeviceName zegt of Windows de naam als apparaat leest: con, prn, aux, nul, com1–com9,
// lpt1–lpt9 (ook met ¹, ² of ³), conin$ en conout$, in elke combinatie van hoofdletters, en ook
// met een extensie (aux.txt) of spaties ervoor (zoals in "aux .txt").
func isDeviceName(name string) bool {
	base, _, _ := strings.Cut(name, ".")
	base = strings.ToUpper(strings.TrimRight(base, " "))

	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}

	for _, prefix := range []string{"COM", "LPT"} {
		if number, ok := strings.CutPrefix(base, prefix); ok {
			return slices.Contains(deviceNumbers, number)
		}
	}

	return false
}

// deviceNumbers zijn de nummers van com en lpt die apparaten zijn; Windows leest ¹, ² en ³ ook
// als cijfer.
var deviceNumbers = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"}

// Wat git (ls-files --eol) over de inhoud van een blob zegt.
const (
	eolCRLF   = "crlf"
	eolMixed  = "mixed"
	eolBinary = "-text"
)

// lineEndings telt de tekstbestanden zonder regel in .gitattributes en zoekt die met CRLF in de
// index. current is .gitattributes zoals hij nu is; usable zegt of het een gewoon bestand is (of
// er niet is), waar de app een voorstel voor kan doen.
func lineEndings(entries []git.TrackedFile, current string, usable bool) LineEndingCheck {
	check := LineEndingCheck{CRLF: []LineEndingFile{}, Gitattributes: current}
	extensions := map[string]bool{}

	for _, entry := range entries {
		if !entry.IsFile() || entry.EOL == "" || entry.EOL == eolBinary {
			continue
		}

		check.TextFiles++
		if entry.Attr == "" {
			check.Unruled++
		}
		extensions[strings.ToLower(path.Ext(entry.Path))] = true

		// Een bestand met -text geeft git ongemoeid; CRLF is daar geen fout.
		if (entry.EOL == eolCRLF || entry.EOL == eolMixed) && entry.Attr != eolBinary {
			check.CRLFCount++
			if len(check.CRLF) < MaxHealthPaths {
				check.CRLF = append(check.CRLF, LineEndingFile{Path: entry.Path, Mixed: entry.EOL == eolMixed})
			}
		}
	}

	if check.Unruled > 0 && usable {
		check.Proposal = gitattributesProposal(current, extensions)
	}

	return check
}

// gitattributesProposal is een .gitattributes met `* text=auto` vooraan, en de bestaande regels
// erna: in .gitattributes geldt bij twee regels voor hetzelfde attribuut de laatste, dus wat er
// al stond, blijft gelden. Scripts die maar één soort regeleinde verdragen, krijgen er een vaste;
// alleen voor de extensies die in de repository voorkomen.
func gitattributesProposal(current string, extensions map[string]bool) string {
	lines := []string{
		"# Line endings: git stores text files with LF and converts them on checkout to what",
		"# the platform expects. Binary files are detected and left alone.",
		"* text=auto",
	}

	var fixed []string
	for _, rule := range []struct{ ext, line string }{
		{".sh", "*.sh text eol=lf"},
		{".bat", "*.bat text eol=crlf"},
		{".cmd", "*.cmd text eol=crlf"},
	} {
		if extensions[rule.ext] {
			fixed = append(fixed, rule.line)
		}
	}
	if len(fixed) > 0 {
		lines = append(lines, "", "# Scripts that need one kind of line ending on every platform.")
		lines = append(lines, fixed...)
	}

	// Het regeleinde dat het bestand al heeft.
	newline := "\n"
	if strings.Contains(current, "\r\n") {
		newline = "\r\n"
	}
	proposal := strings.Join(lines, newline) + newline
	if strings.TrimSpace(current) != "" {
		proposal += newline + current
	}

	return proposal
}

// largeFiles zoekt de bestanden boven LargeFileThreshold, de grootste eerst. Een bestand in Git
// LFS staat als klein pointer-bestand in de index en valt er dus buiten.
func largeFiles(entries []git.TrackedFile) LargeFileCheck {
	check := LargeFileCheck{Threshold: LargeFileThreshold, Files: []LargeFile{}}

	var found []LargeFile
	for _, entry := range entries {
		if entry.IsFile() && entry.Size > LargeFileThreshold {
			found = append(found, LargeFile{Path: entry.Path, Size: entry.Size, Binary: entry.EOL == eolBinary})
		}
	}
	slices.SortStableFunc(found, func(a, b LargeFile) int { return cmp.Compare(b.Size, a.Size) })

	check.Count = len(found)
	check.Files = append(check.Files, found[:min(len(found), MaxHealthPaths)]...)

	return check
}

// Grenzen van de automatische controle.
const (
	// AutoCheckMaxFiles is het grootste aantal paden in de index waarvoor de controle vanzelf bij het
	// openen loopt: daarboven kost hij te veel (een git-proces over de hele index en een over alle
	// blobs) om het ongevraagd te doen. Wie wil, start hem zelf in Repository health.
	AutoCheckMaxFiles = 50_000
	// autoCheckTimeout is hoe lang de automatische controle hoogstens duurt.
	autoCheckTimeout = 60 * time.Second
	// renormalizeTimeout is hoe lang `git add --renormalize .` hoogstens duurt.
	renormalizeTimeout = 5 * time.Minute
)

// AutoHealth is de uitkomst van de controle die vanzelf bij het openen van een repository loopt.
type AutoHealth struct {
	// Skipped betekent: de repository heeft meer dan AutoCheckMaxFiles paden; er is niets gecontroleerd.
	Skipped bool `json:"skipped"`
	// Report is de controle, zoals Check hem geeft; leeg als Skipped.
	Report HealthReport `json:"report"`
}

// AutoCheck is Check voor het openen van een repository, op de achtergrond: een grote repository
// (meer dan AutoCheckMaxFiles paden in de index) slaat hij over, hij duurt hoogstens een minuut, en
// hij stopt zodra ctx stopt. Hij neemt de repository niet in beslag.
func (s *HealthService) AutoCheck(ctx context.Context, root string) (AutoHealth, error) {
	if err := s.workspace.require(root); err != nil {
		return AutoHealth{}, err
	}

	if gitDir, err := s.workspace.gitDir(ctx, root); err == nil {
		if count, ok := indexEntryCount(filepath.Join(gitDir, "index")); ok && count > AutoCheckMaxFiles {
			return AutoHealth{Skipped: true}, nil
		}
	}

	ctx, cancel := context.WithTimeout(ctx, autoCheckTimeout)
	defer cancel()

	report, err := s.check(ctx, root)
	if err != nil {
		return AutoHealth{}, err
	}

	return AutoHealth{Report: report}, nil
}

// indexEntryCount leest het aantal paden uit de kop van de index ("DIRC", versie, aantal), zonder
// git te starten. ok is onwaar als het bestand er niet is of niet te lezen is.
func indexEntryCount(file string) (int, bool) {
	f, err := os.Open(file)
	if err != nil {
		return 0, false
	}
	defer f.Close()

	var header [12]byte
	if _, err := io.ReadFull(f, header[:]); err != nil || string(header[:4]) != "DIRC" {
		return 0, false
	}

	return int(binary.BigEndian.Uint32(header[8:])), true
}

// Renormalize voert `git add --renormalize .` uit: elk gevolgd bestand gaat opnieuw door de regels
// van .gitattributes (regeleinden), en de index krijgt de uitkomst. Er wordt niets gecommit en
// niet-gevolgde bestanden blijven buiten. Het geeft het aantal bestanden dat in de index veranderde.
// Wijzigingen in de werkmap van gevolgde bestanden gaan mee naar de index. Met een conflict is de
// fout conflict en blijft alles zoals het was.
func (s *HealthService) Renormalize(ctx context.Context, root string) (int, error) {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return 0, err
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, renormalizeTimeout)
	defer cancel()

	changed, err := s.workspace.git.Renormalize(ctx, root)
	if errors.Is(err, git.ErrUnmergedIndex) {
		return 0, &Error{Code: CodeConflict}
	}

	return changed, toError(err)
}
