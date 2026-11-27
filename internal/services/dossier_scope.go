package services

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// Intentie tegenover diff (ROADMAP 67, scope drift): het dossier zet naast wat de agent gevraagd
// werd welke bestanden daar niet bij lijken te horen. De eerste stap is zonder Claude, met vaste
// patronen: een bestand dat in de diffstat staat, niet in de opdracht genoemd wordt en in een
// andere map ligt dan wat de opdracht noemt; een lockfile; en een bestand dat alleen herformatteerd
// is. Het is een waarschuwing, geen poort: "buiten de genoemde bestanden", niet "fout". Een
// breed geformuleerde opdracht ("ruim de module op") noemt weinig, en dan blijft het label achterwege
// waar niets te vergelijken valt.
//
// De tweede stap (CheckScope) laat Claude de opdracht en de diff naast elkaar leggen, op verzoek.

// ScopeReason is waarom een bestand buiten de genoemde bestanden valt.
type ScopeReason string

const (
	// ScopeOtherDir is: het bestand ligt in een andere map dan wat de opdracht noemt.
	ScopeOtherDir ScopeReason = "other-dir"
	// ScopeLockfile is: een lockfile van een pakketbeheerder; dat is een dependency die veranderde.
	ScopeLockfile ScopeReason = "lockfile"
	// ScopeReformat is: alleen witruimte veranderde (inspringing, regeleinden), geen inhoud.
	ScopeReformat ScopeReason = "reformat"
)

// ScopeFile is een bestand uit de diff dat buiten de genoemde bestanden valt.
type ScopeFile struct {
	Path   string      `json:"path"`
	Reason ScopeReason `json:"reason"`
}

// DossierScope zegt welke bestanden van de branch buiten de opdracht lijken te vallen.
type DossierScope struct {
	// Named zijn de bestanden en mappen die de opdrachten noemen, zoals ze er staan.
	Named []string `json:"named"`
	// Outside zijn de bestanden uit de diff die buiten de genoemde bestanden vallen, in de volgorde
	// van de diff.
	Outside []ScopeFile `json:"outside"`
}

// lockfiles zijn de bestandsnamen van pakketbeheerders.
var lockfiles = []string{
	"package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb",
	"composer.lock", "Gemfile.lock", "Cargo.lock", "poetry.lock", "Pipfile.lock", "uv.lock", "go.sum",
	"mix.lock", "pubspec.lock", "packages.lock.json", "gradle.lockfile", "flake.lock",
}

// fileToken is een woord dat een bestandsnaam kan zijn: een stam en een extensie met een letter.
var fileToken = regexp.MustCompile(`^[\w-]+(?:\.[\w-]+)*\.[A-Za-z][A-Za-z0-9]{0,7}$`)

// lineSuffix is het regelnummer achter een bestandsnaam: "lex.go:42" en "lex.go:42:7".
var lineSuffix = regexp.MustCompile(`:\d+(?::\d+)?$`)

// tokenSeparators scheiden de woorden van een opdracht; punten, slashes en streepjes blijven erin.
const tokenSeparators = " \t\r\n\"'`()[]{}<>,;!?*|"

// namedPaths zijn de bestanden en mappen die de opdrachten noemen: een woord met een slash, of dat
// op een bestandsnaam lijkt. Geen webadressen, en geen "e.g.".
func namedPaths(requests []DossierRequest) []string {
	var named []string
	for _, request := range requests {
		for _, word := range strings.FieldsFunc(request.Request, func(r rune) bool { return strings.ContainsRune(tokenSeparators, r) }) {
			if strings.Contains(word, "://") {
				continue
			}
			word = strings.TrimRight(strings.ReplaceAll(word, `\`, "/"), ".:")
			word = lineSuffix.ReplaceAllString(word, "")
			word = strings.TrimPrefix(strings.TrimPrefix(word, "./"), "/")
			word = strings.TrimSuffix(word, "/")
			switch {
			case word == "", word == "e.g", word == "i.e":
				continue
			case strings.Contains(word, "/"), fileToken.MatchString(word):
				if !slices.Contains(named, word) {
					named = append(named, word)
				}
			}
		}
	}

	return named
}

// underDir zegt of dir in de map anchor ligt, of die zelf is; anchor mag een deel van een pad zijn
// ("parser" voor "src/parser/lex").
func underDir(dir, anchor string) bool {
	if anchor == "." {
		return dir == "."
	}

	return dir == anchor || strings.HasPrefix(dir, anchor+"/") || strings.HasSuffix(dir, "/"+anchor) || strings.Contains(dir, "/"+anchor+"/")
}

// isNamed zegt of de opdracht dit bestand noemt: met zijn pad (ook een deel ervan), met zijn naam,
// of met een map waar het in ligt.
func isNamed(file string, named []string) bool {
	for _, word := range named {
		switch {
		case file == word, strings.HasSuffix(file, "/"+word), strings.HasPrefix(file, word+"/"), strings.Contains(file, "/"+word+"/"):
			return true
		case !strings.Contains(word, "/") && path.Base(file) == word:
			return true
		}
	}

	return false
}

// anchorDirs zijn de mappen waar de opdracht naar wijst: de map van elk genoemd bestand uit de
// diff, en de map van elk genoemd pad met een slash, ook als de agent dat bestand niet aanraakte.
func anchorDirs(files []git.CommitFile, named []string) []string {
	var dirs []string
	add := func(dir string) {
		if !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}

	for _, file := range files {
		if isNamed(file.Path, named) {
			add(path.Dir(file.Path))
		}
	}
	for _, word := range named {
		if !strings.Contains(word, "/") {
			continue
		}
		if fileToken.MatchString(path.Base(word)) {
			add(path.Dir(word))
		} else {
			add(word)
		}
	}

	return dirs
}

// scopeOf bepaalt welke bestanden uit files buiten de opdracht vallen. content zijn de bestanden
// met meer dan witruimte als verschil; nil als dat niet te bepalen was, dan is er geen herformattering.
func scopeOf(requests []DossierRequest, files []git.CommitFile, content map[string]bool) DossierScope {
	scope := DossierScope{Named: namedPaths(requests), Outside: []ScopeFile{}}
	anchors := anchorDirs(files, scope.Named)

	for _, file := range files {
		if isNamed(file.Path, scope.Named) {
			continue
		}

		switch {
		case slices.Contains(lockfiles, path.Base(file.Path)):
			scope.Outside = append(scope.Outside, ScopeFile{Path: file.Path, Reason: ScopeLockfile})
		case content != nil && !content[file.Path] && (file.Change == git.ChangeModified || file.Change == git.ChangeRenamed):
			scope.Outside = append(scope.Outside, ScopeFile{Path: file.Path, Reason: ScopeReformat})
		case len(anchors) > 0 && !slices.ContainsFunc(anchors, func(anchor string) bool { return underDir(path.Dir(file.Path), anchor) }):
			scope.Outside = append(scope.Outside, ScopeFile{Path: file.Path, Reason: ScopeOtherDir})
		}
	}

	return scope
}

// collectScope vult dossier.Scope. Wat niet te lezen is, laat het leeg: de rest van het dossier
// hoort er niet door stuk te gaan.
func (s *DossierService) collectScope(ctx context.Context, root string, dossier *MergeDossier) {
	dossier.Scope = DossierScope{Named: []string{}, Outside: []ScopeFile{}}

	runner := s.workspace.git
	files, err := runner.RangeFiles(ctx, root, dossier.BaseCommit, dossier.Head)
	if err != nil {
		return
	}
	content, err := runner.RangeContentFiles(ctx, root, dossier.BaseCommit, dossier.Head)
	if err != nil {
		content = nil
	}

	dossier.Scope = scopeOf(dossier.Requests, files, content)
}

// ScopeItem is een bestand in het oordeel van Claude, met een zin waarom.
type ScopeItem struct {
	File string `json:"file"`
	Why  string `json:"why"`
}

// ScopeCheck is het oordeel van Claude over de diff tegenover de opdracht: een zin, en twee
// lijsten.
type ScopeCheck struct {
	Summary string `json:"summary"`
	// Belongs is wat bij de opdracht hoorde, Outside wat niet.
	Belongs []ScopeItem `json:"belongs"`
	Outside []ScopeItem `json:"outside"`
}

// ScopeChecker laat Claude de opdracht en de diff van een dossier naast elkaar leggen; in de
// desktop-app het assistant-pakket. Een fout, zoals geen API-sleutel, komt bij de gebruiker.
type ScopeChecker interface {
	CheckScope(ctx context.Context, root string, dossier MergeDossier) (ScopeCheck, error)
}

// SetScopeChecker zet de Claude-kant van CheckScope. Zonder is er geen knop in het paneel.
//
//wails:ignore
func (s *DossierService) SetScopeChecker(checker ScopeChecker) {
	s.scopes = checker
}

// CheckScope laat Claude de opdracht van de worktree op worktree naast zijn diff leggen: wat hoorde
// erbij en wat niet. De opdracht en de diff gaan daarvoor naar Anthropic. Zonder opdracht in het
// dossier gebeurt er niets: dan valt er niets te vergelijken, en verzint de app er geen.
func (s *DossierService) CheckScope(ctx context.Context, root, worktree string) (ScopeCheck, error) {
	dossier, err := s.Dossier(ctx, root, worktree)
	if err != nil {
		return ScopeCheck{}, err
	}
	if len(dossier.Requests) == 0 {
		return ScopeCheck{}, invalidArgument("the agent recorded no request for these commits: there is nothing to compare the diff with")
	}
	if s.scopes == nil {
		return ScopeCheck{}, &Error{Code: CodeUnsupported, Detail: "Claude is not available here"}
	}

	check, err := s.scopes.CheckScope(ctx, root, dossier)
	if err != nil {
		return ScopeCheck{}, toError(err)
	}
	// Het oordeel blijft bewaard, ook na een herstart: opnieuw vragen kost een aanroep naar Anthropic. Dat het bewaren niet lukt,
	// hoort het oordeel zelf niet te verliezen.
	s.saveScopeCheck(ctx, root, dossier, check)

	return check, nil
}

// SavedScopeCheck is een oordeel van Claude dat de app bewaarde, met de commit waarvoor het gold.
type SavedScopeCheck struct {
	Check ScopeCheck `json:"check"`
	// Head is de tip van de branch toen Claude oordeelde.
	Head string    `json:"head"`
	At   time.Time `json:"at"`
	// Current zegt dat Head nog de tip van het dossier is: de diff is sindsdien niet veranderd. Anders is het oordeel over
	// een eerdere stand, en dat zegt het paneel erbij.
	Current bool `json:"current"`
}

// scopeValue is wat er bewaard wordt: het oordeel en de commit waarvoor het gold.
type scopeValue struct {
	Check ScopeCheck `json:"check"`
	Head  string     `json:"head"`
}

func scopeKey(branch string) string { return "scope:" + branch }

func (s *DossierService) saveScopeCheck(ctx context.Context, root string, dossier MergeDossier, check ScopeCheck) {
	path, err := resultsPath(ctx, s.workspace, root, "scope")
	if err != nil {
		return
	}
	_ = saveResult(path, scopeKey(dossier.Branch), scopeValue{Check: check, Head: dossier.Head})
}

// SavedScopeCheck geeft het laatste oordeel van Claude over de worktree op worktree dat de app bewaarde, of nil als er geen is.
// Het zegt of het oordeel nog bij de huidige stand van de branch hoort. Het vraagt Claude niets.
func (s *DossierService) SavedScopeCheck(ctx context.Context, root, worktree string) (*SavedScopeCheck, error) {
	dossier, err := s.Dossier(ctx, root, worktree)
	if err != nil {
		return nil, err
	}
	path, err := resultsPath(ctx, s.workspace, root, "scope")
	if err != nil {
		return nil, err
	}

	var value scopeValue
	at, found := loadResult(path, scopeKey(dossier.Branch), &value)
	if !found {
		return nil, nil //nolint:nilnil // Geen oordeel bewaard is geen fout.
	}

	return &SavedScopeCheck{Check: value.Check, Head: value.Head, At: at, Current: value.Head == dossier.Head}, nil
}
