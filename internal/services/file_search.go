package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// Zoeken in bestanden (roadmap 52): "in welk van mijn projecten stond die functie ook al weer?" git grep in de
// werkmap van één repository, of van alle repositories die open of recent zijn. Alleen lezen, afbreekbaar, met een
// grens per repository en in totaal.

const (
	// maxSearchQuery is hoe lang wat je zoekt mag zijn, in tekens.
	maxSearchQuery = 500
	// maxMatchesPerRepository en maxMatchesPerFile begrenzen wat één repository en één bestand opleveren.
	maxMatchesPerRepository = 50
	maxMatchesPerFile       = 5
	// maxMatchesTotal is het totaal over alle repositories; daarna houdt de zoekopdracht op.
	maxMatchesTotal = 500
	// repositorySearchTimeout is hoe lang de zoekopdracht in één repository mag duren.
	repositorySearchTimeout = 30 * time.Second
	// maxMatchText kapt een regel af die langer is (een gebundeld bestand): meer is in een lijst niet te lezen.
	maxMatchText = 300
)

// RecentRepositories geeft de repositories die eerder geopend zijn: de instellingen van de app.
type RecentRepositories interface {
	Recent() ([]settings.Recent, error)
}

// FileSearchOptions zijn de keuzes bij het zoeken.
type FileSearchOptions struct {
	// Query is wat er gezocht wordt: gewone tekst, of met Regex een uitgebreide reguliere expressie.
	Query string `json:"query"`
	Regex bool   `json:"regex"`
	// CaseSensitive onderscheidt hoofd- en kleine letters.
	CaseSensitive bool `json:"caseSensitive"`
	// All zoekt in alle repositories die open of recent zijn, niet alleen in die van de tab.
	All bool `json:"all"`
}

// FileMatch is een regel die past, met waar hij staat.
type FileMatch struct {
	// Repository is de map van de repository; Name zijn naam.
	Repository string `json:"repository"`
	Name       string `json:"name"`
	// Path is het bestand vanaf de root van de repository, met "/"; Line de regel (vanaf 1).
	Path string `json:"path"`
	Line int    `json:"line"`
	// Text is de regel, ingekort als hij erg lang is.
	Text string `json:"text"`
}

// FileSearch is wat een zoekopdracht opleverde.
type FileSearch struct {
	Matches []FileMatch `json:"matches"`
	// Searched is in hoeveel repositories gezocht is.
	Searched int `json:"searched"`
	// Skipped zijn de repositories waarin niet te zoeken was: de map is weg, het is geen repository meer, of het
	// duurde te lang. Het zijn namen, om te laten zien.
	Skipped []string `json:"skipped"`
	// Truncated betekent dat er meer treffers waren dan de grenzen toelaten: een repository gaf er maxMatchesPerRepository,
	// of het totaal bereikte maxMatchesTotal.
	Truncated bool `json:"truncated"`
}

// SearchService zoekt in de bestanden van repositories.
type SearchService struct {
	workspace *Workspace
	recent    RecentRepositories
}

// NewSearchService maakt een SearchService. recent mag nil zijn: dan zoekt "alle repositories" alleen in de open.
func NewSearchService(workspace *Workspace, recent RecentRepositories) *SearchService {
	return &SearchService{workspace: workspace, recent: recent}
}

// Files zoekt options.Query in de gevolgde tekstbestanden van de werkmap van root, of met options.All ook in elke
// andere open en recente repository (de open eerst). Per bestand telt de zoekopdracht hoogstens maxMatchesPerFile
// treffers, per repository maxMatchesPerRepository en in totaal maxMatchesTotal. Annuleren via ctx stopt git. Een
// repository die niet te doorzoeken is, staat in Skipped en breekt de rest niet af; een reguliere expressie die
// niet klopt, is wel een fout (invalid_regex).
func (s *SearchService) Files(ctx context.Context, root string, options FileSearchOptions) (FileSearch, error) {
	if err := s.workspace.require(root); err != nil {
		return FileSearch{}, err
	}

	query := options.Query
	switch {
	case strings.TrimSpace(query) == "":
		return FileSearch{}, invalidArgument("type what to search for")
	case utf8.RuneCountInString(query) > maxSearchQuery:
		return FileSearch{}, invalidArgument("the search text is too long")
	case strings.ContainsAny(query, "\x00\r\n"):
		return FileSearch{}, invalidArgument("the search text is one line")
	}

	repositories := []searchTarget{{path: root, name: filepath.Base(root)}}
	if options.All {
		repositories = s.targets(root)
	}

	result := FileSearch{Matches: []FileMatch{}, Skipped: []string{}}
	for _, repository := range repositories {
		if len(result.Matches) >= maxMatchesTotal {
			result.Truncated = true

			break
		}
		if err := ctx.Err(); err != nil {
			return FileSearch{}, toError(err)
		}

		matches, truncated, err := s.searchOne(ctx, repository.path, options)
		var regexErr *git.RegexError
		switch {
		case err == nil:
		case errors.As(err, &regexErr):
			return FileSearch{}, &Error{Code: CodeInvalidRegex, Detail: regexErr.Reason}
		case ctx.Err() != nil:
			return FileSearch{}, toError(ctx.Err())
		default:
			result.Skipped = append(result.Skipped, repository.name)

			continue
		}

		result.Searched++
		result.Truncated = result.Truncated || truncated
		for _, match := range matches {
			result.Matches = append(result.Matches, FileMatch{
				Repository: repository.path,
				Name:       repository.name,
				Path:       match.Path,
				Line:       match.Line,
				Text:       cutText(match.Text, maxMatchText),
			})
		}
	}

	if len(result.Matches) > maxMatchesTotal {
		result.Matches, result.Truncated = result.Matches[:maxMatchesTotal], true
	}

	return result, nil
}

// searchTarget is een repository om in te zoeken.
type searchTarget struct {
	path string
	name string
}

// targets geeft de repositories om in te zoeken: eerst die van de tab, dan de andere open, dan de recente, elk
// één keer. Een recente map die er niet meer is, blijft erin: searchOne meldt hem als overgeslagen.
func (s *SearchService) targets(root string) []searchTarget {
	seen := map[string]bool{pathKey(root): true}
	targets := []searchTarget{{path: root, name: filepath.Base(root)}}

	add := func(path, name string) {
		if key := pathKey(path); !seen[key] {
			seen[key] = true
			if name == "" {
				name = filepath.Base(path)
			}
			targets = append(targets, searchTarget{path: path, name: name})
		}
	}

	for _, open := range s.workspace.roots() {
		add(open, "")
	}
	if s.recent != nil {
		if recent, err := s.recent.Recent(); err == nil {
			for _, item := range recent {
				add(item.Path, item.Name)
			}
		}
	}

	return targets
}

// searchOne zoekt in één repository, met een tijdgrens. Het controleert eerst dat de map er is en een repository is,
// zodat een fout van git daarna echt over de zoekopdracht gaat.
func (s *SearchService) searchOne(ctx context.Context, dir string, options FileSearchOptions) ([]git.GrepMatch, bool, error) {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, false, os.ErrNotExist
	}

	ctx, cancel := context.WithTimeout(ctx, repositorySearchTimeout)
	defer cancel()

	runner := s.workspace.git
	if _, _, err := runner.GitDirs(ctx, dir); err != nil {
		return nil, false, err
	}

	return runner.Grep(ctx, dir, git.GrepOptions{
		Pattern:       options.Query,
		Regex:         options.Regex,
		CaseSensitive: options.CaseSensitive,
		PerFile:       maxMatchesPerFile,
		Limit:         maxMatchesPerRepository,
	})
}
