package services

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// Het aandeel van agents per map (ROADMAP 71): hoeveel regels er nu staan die een agent schreef, en hoeveel
// regels agents ooit toevoegden. Het eerste komt uit blame op de werkmap, het tweede uit de toegevoegde
// regels van de commits met een herkomst. Het verschil is wat een mens of een latere commit herschreef.

const (
	// maxShareFiles is hoeveel bestanden het overzicht telt.
	maxShareFiles = 3000
	// maxShareBlames is voor hoeveel bestanden het blame draait: alleen waar een agent ooit regels toevoegde,
	// de meeste eerst.
	maxShareBlames = 200
	// maxShareCommits is hoeveel commits met een herkomst het overzicht meeneemt.
	maxShareCommits = 3000
	// maxShareFileBytes is het grootste bestand waarvan het overzicht de regels telt.
	maxShareFileBytes = 2 << 20
	// shareTimeout is hoe lang het overzicht mag duren.
	shareTimeout = time.Minute
)

// ShareRow is een bestand of map direct onder de bekeken map.
type ShareRow struct {
	// Path is het pad vanaf de root van de repository.
	Path   string `json:"path"`
	Folder bool   `json:"folder"`
	// Lines zijn alle regels die er nu staan (tekstbestanden).
	Lines int `json:"lines"`
	// AgentLines zijn de regels die er nu staan en die een agent schreef (blame).
	AgentLines int `json:"agentLines"`
	// Written zijn de regels die agents ooit toevoegden, ook als ze er niet meer staan.
	Written int `json:"written"`
}

// AgentShare is het aandeel van agents in een map.
type AgentShare struct {
	// Dir is de bekeken map, leeg voor de hele repository.
	Dir  string     `json:"dir"`
	Rows []ShareRow `json:"rows"`
	// Lines, AgentLines en Written zijn de sommen van de rijen.
	Lines      int `json:"lines"`
	AgentLines int `json:"agentLines"`
	Written    int `json:"written"`
	// Commits is het aantal commits met een herkomst; bij nul is er niets te tonen.
	Commits int `json:"commits"`
	// Truncated zegt dat het overzicht een grens raakte (bestanden, commits of blame) en dus onvolledig is.
	Truncated bool `json:"truncated"`
}

// ProvenanceService geeft de frontend de keuzes en het overzicht van de herkomst van commits.
type ProvenanceService struct {
	workspace *Workspace
	settings  OriginSettings
}

// NewProvenanceService maakt een ProvenanceService.
func NewProvenanceService(workspace *Workspace, settings OriginSettings) *ProvenanceService {
	return &ProvenanceService{workspace: workspace, settings: settings}
}

// mainRoot is de hoofdwerkmap bij root: de keuzes horen bij de repository en niet bij een worktree.
func (s *ProvenanceService) mainRoot(ctx context.Context, root string) string {
	if worktrees, err := s.workspace.git.Worktrees(ctx, root); err == nil && len(worktrees) > 0 {
		return worktrees[0].Path
	}

	return root
}

// RequestIncluded zegt of de herkomst van een commit ook de opdracht aan de agent bewaart. Standaard niet.
func (s *ProvenanceService) RequestIncluded(ctx context.Context, root string) (bool, error) {
	if err := s.workspace.require(root); err != nil {
		return false, err
	}
	include, err := s.settings.IncludeAgentRequest(s.mainRoot(ctx, root))
	if err != nil {
		return false, toError(err)
	}

	return include, nil
}

// SetRequestIncluded bewaart de keuze. Aan: nieuwe herkomsten bevatten de laatste opdracht aan de agent,
// zonder geheimen (internal/redact). Wat al bewaard is, verandert niet.
func (s *ProvenanceService) SetRequestIncluded(ctx context.Context, root string, include bool) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	return toError(s.settings.SetIncludeAgentRequest(s.mainRoot(ctx, root), include))
}

// Share geeft per bestand en map direct onder dir hoeveel regels van agents zijn, en hoeveel daarvan er
// nog staan. dir is een pad vanaf de root van de repository, of leeg.
func (s *ProvenanceService) Share(ctx context.Context, root, dir string) (AgentShare, error) {
	if err := s.workspace.require(root); err != nil {
		return AgentShare{}, err
	}
	dir = strings.Trim(filepath.ToSlash(dir), "/")
	if dir != "" {
		if err := validPath(dir); err != nil {
			return AgentShare{}, err
		}
	}

	ctx, cancel := context.WithTimeout(ctx, shareTimeout)
	defer cancel()

	runner := s.workspace.git
	result := AgentShare{Dir: dir, Rows: []ShareRow{}}

	noted, err := runner.NotedCommits(ctx, root, git.ProvenanceNotes)
	if err != nil {
		return AgentShare{}, toError(err)
	}
	result.Commits = len(noted)
	if len(noted) == 0 {
		return result, nil
	}
	if len(noted) > maxShareCommits {
		noted, result.Truncated = noted[:maxShareCommits], true
	}
	agent := make(map[string]bool, len(noted))
	for _, commit := range noted {
		agent[commit] = true
	}

	added, err := runner.AddedLines(ctx, root, noted)
	if err != nil {
		return AgentShare{}, toError(err)
	}
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	written := map[string]int{}
	for _, files := range added {
		for path, n := range files {
			if strings.HasPrefix(path, prefix) {
				written[path] += n
			}
		}
	}

	files, err := runner.FilesUnder(ctx, root, dir)
	if err != nil {
		return AgentShare{}, toError(err)
	}
	if len(files) > maxShareFiles {
		files, result.Truncated = files[:maxShareFiles], true
	}

	rows := map[string]*ShareRow{}
	row := func(path string) *ShareRow {
		name, _, nested := strings.Cut(strings.TrimPrefix(path, prefix), "/")
		key := prefix + name
		if rows[key] == nil {
			rows[key] = &ShareRow{Path: key, Folder: nested}
		}

		return rows[key]
	}

	lines := map[string]int{}
	for _, path := range files {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		lines[path] = countLines(filepath.Join(root, filepath.FromSlash(path)))
		row(path).Lines += lines[path]
	}
	for path, n := range written {
		row(path).Written += n
	}

	// Blame alleen waar een agent ooit iets toevoegde en het bestand er nog is; de meeste regels eerst.
	candidates := make([]string, 0, len(written))
	for path := range written {
		if lines[path] > 0 {
			candidates = append(candidates, path)
		}
	}
	slices.SortFunc(candidates, func(a, b string) int {
		if written[a] != written[b] {
			return written[b] - written[a]
		}

		return strings.Compare(a, b)
	})
	if len(candidates) > maxShareBlames {
		candidates, result.Truncated = candidates[:maxShareBlames], true
	}
	for _, path := range candidates {
		if ctx.Err() != nil {
			result.Truncated = true

			break
		}
		blamed, _, err := runner.Blame(ctx, root, path, "")
		if err != nil {
			// Binair, te groot of verdwenen: dat bestand telt niet mee.
			continue
		}
		for _, line := range blamed {
			if agent[line.Commit] {
				row(path).AgentLines++
			}
		}
	}

	for _, r := range rows {
		result.Rows = append(result.Rows, *r)
		result.Lines += r.Lines
		result.AgentLines += r.AgentLines
		result.Written += r.Written
	}
	slices.SortFunc(result.Rows, func(a, b ShareRow) int {
		switch {
		case a.AgentLines != b.AgentLines:
			return b.AgentLines - a.AgentLines
		case a.Written != b.Written:
			return b.Written - a.Written
		}

		return strings.Compare(a.Path, b.Path)
	})

	return result, nil
}

// countLines telt de regels van een tekstbestand; 0 voor een binair, te groot of onleesbaar bestand.
func countLines(path string) int {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxShareFileBytes {
		return 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close() //nolint:errcheck // Alleen gelezen.

	data, err := io.ReadAll(io.LimitReader(f, maxShareFileBytes))
	if err != nil || len(data) == 0 || bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		n++
	}

	return n
}
