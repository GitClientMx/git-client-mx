package services

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"git-client-mx/internal/pathglob"
	"git-client-mx/internal/settings"
)

// Grenzen voor agents (roadmap 25): per repository paden waar een agent niet zonder akkoord van de
// gebruiker aan komt, met de reden, zoals database/migrations/** of composer.lock. Een soort
// CODEOWNERS voor agents.
//
// De app kan een agent niet tegenhouden als hij schrijft; hij meldt en bewaakt:
//   - who_edits (MCP) noemt de grens voordat een agent een bestand aanpast, en de instructies van
//     het endpoint vragen hem dan eerst met de gebruiker te overleggen;
//   - de cockpit markeert een worktree die er toch aan zit (WorktreeInfo.Boundaries);
//   - mergen, ook vanuit de wachtrij, vraagt in de frontend een extra bevestiging met de bestanden.
//
// De grenzen staan in de instellingen van de app, niet in de repository: zie
// settings.Store.AgentBoundaries.

const (
	// MaxBoundaries is hoeveel grenzen een repository hoogstens heeft.
	MaxBoundaries = 100
	// MaxBoundaryReason is hoe lang de reden van een grens mag zijn.
	MaxBoundaryReason = 300
)

// BoundaryStore bewaart per repository de grenzen voor agents; in de desktop-app de instellingen.
type BoundaryStore interface {
	AgentBoundaries(repository string) ([]settings.AgentBoundary, error)
	SetAgentBoundaries(repository string, boundaries []settings.AgentBoundary) error
}

// BoundaryFile is een bestand dat een worktree raakt binnen een grens voor agents.
type BoundaryFile struct {
	// File is het pad vanaf de root, met "/".
	File string `json:"file"`
	// Pattern en Reason zijn die van de eerste grens waarin het bestand valt.
	Pattern string `json:"pattern"`
	Reason  string `json:"reason"`
	// Uncommitted: veranderd in de werkmap, nog niet gecommit.
	Uncommitted bool `json:"uncommitted"`
	// Committed: veranderd in eigen commits sinds de basis; dat brengt een merge binnen.
	Committed bool `json:"committed"`
}

// BoundaryService bewaart de grenzen voor agents per repository, en past ze toe voor de cockpit
// (WorktreeService.List) en who_edits (WorktreeService.WhoEdits).
type BoundaryService struct {
	workspace *Workspace
	store     BoundaryStore
}

// NewBoundaryService maakt een BoundaryService met de grenzen uit store, en geeft hem aan
// worktrees, zodat List en WhoEdits ze meenemen. Zonder BoundaryService heeft een WorktreeService
// geen grenzen.
func NewBoundaryService(workspace *Workspace, store BoundaryStore, worktrees *WorktreeService) *BoundaryService {
	s := &BoundaryService{workspace: workspace, store: store}
	if worktrees != nil {
		worktrees.boundaries = s
	}

	return s
}

// List geeft de grenzen voor agents van de repository in root, in de volgorde van de gebruiker.
func (s *BoundaryService) List(ctx context.Context, root string) ([]settings.AgentBoundary, error) {
	main, err := s.mainOf(ctx, root)
	if err != nil {
		return nil, err
	}

	boundaries, err := s.store.AgentBoundaries(main)
	if err != nil {
		return nil, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if boundaries == nil {
		boundaries = []settings.AgentBoundary{}
	}

	return boundaries, nil
}

// Save bewaart de grenzen voor agents van de repository in root, in deze volgorde, en geeft ze
// terug zoals ze bewaard zijn: zonder spaties aan begin en eind, en zonder lege regels. Een lege
// lijst haalt ze weg. Ze gelden voor de hoofdwerkmap en al zijn worktrees.
func (s *BoundaryService) Save(ctx context.Context, root string, boundaries []settings.AgentBoundary) ([]settings.AgentBoundary, error) {
	main, err := s.mainOf(ctx, root)
	if err != nil {
		return nil, err
	}

	clean, err := cleanBoundaries(boundaries)
	if err != nil {
		return nil, err
	}
	if err := s.store.SetAgentBoundaries(main, clean); err != nil {
		return nil, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return clean, nil
}

// cleanBoundaries haalt spaties en lege regels weg, en controleert de rest.
func cleanBoundaries(boundaries []settings.AgentBoundary) ([]settings.AgentBoundary, error) {
	clean := []settings.AgentBoundary{}
	for _, boundary := range boundaries {
		boundary.Pattern = strings.TrimSpace(boundary.Pattern)
		boundary.Reason = strings.TrimSpace(boundary.Reason)
		if boundary.Pattern == "" && boundary.Reason == "" {
			continue
		}

		if _, err := pathglob.Compile(boundary.Pattern); err != nil {
			return nil, invalidArgument(fmt.Sprintf("boundary %q: %v", cutText(boundary.Pattern, 100), err))
		}
		if len(boundary.Reason) > MaxBoundaryReason {
			return nil, invalidArgument(fmt.Sprintf("the reason for %q is longer than %d characters", cutText(boundary.Pattern, 100), MaxBoundaryReason))
		}
		if strings.ContainsFunc(boundary.Reason, unicode.IsControl) {
			return nil, invalidArgument(fmt.Sprintf("the reason for %q must be one line", cutText(boundary.Pattern, 100)))
		}
		clean = append(clean, boundary)
	}
	if len(clean) > MaxBoundaries {
		return nil, invalidArgument(fmt.Sprintf("give at most %d boundaries", MaxBoundaries))
	}

	return clean, nil
}

// mainOf is de hoofdwerkmap van de repository in root: daar horen de grenzen bij, zoals het
// testcommando van de merge-wachtrij.
func (s *BoundaryService) mainOf(ctx context.Context, root string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	if len(worktrees) == 0 {
		return "", &Error{Code: CodeNotFound, Detail: root}
	}

	return worktrees[0].Path, nil
}

// boundaryRule is een grens met zijn gecompileerde patroon.
type boundaryRule struct {
	settings.AgentBoundary
	pattern pathglob.Pattern
}

// boundaryRules zijn de grenzen van een repository, in de volgorde van de gebruiker.
type boundaryRules []boundaryRule

// rules zijn de grenzen van de repository met hoofdwerkmap main. Zonder BoundaryService, of als de
// instellingen niet te lezen zijn, zijn er geen: de cockpit en who_edits werken dan zoals zonder
// grenzen. Een patroon dat niet (meer) te compileren is, slaat het over.
func (s *BoundaryService) rules(main string) boundaryRules {
	if s == nil || s.store == nil || main == "" {
		return nil
	}
	boundaries, err := s.store.AgentBoundaries(main)
	if err != nil {
		return nil
	}

	var rules boundaryRules
	for _, boundary := range boundaries {
		if pattern, err := pathglob.Compile(boundary.Pattern); err == nil {
			rules = append(rules, boundaryRule{AgentBoundary: boundary, pattern: pattern})
		}
	}

	return rules
}

// rulesFor zijn de grenzen van de repository waar root een werkmap van is.
func (s *BoundaryService) rulesFor(ctx context.Context, root string) boundaryRules {
	if s == nil {
		return nil
	}
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil || len(worktrees) == 0 {
		return nil
	}

	return s.rules(worktrees[0].Path)
}

// match is de eerste grens waar file in valt.
func (rules boundaryRules) match(file string) (settings.AgentBoundary, bool) {
	for _, rule := range rules {
		if rule.pattern.Match(file) {
			return rule.AgentBoundary, true
		}
	}

	return settings.AgentBoundary{}, false
}

// mark zet bij elke worktree behalve de hoofdwerkmap de bestanden die hij raakt binnen een grens
// (Boundaries). De hoofdwerkmap is van de gebruiker zelf; de grenzen gelden voor agents.
func (rules boundaryRules) mark(list []WorktreeInfo) {
	if len(rules) == 0 {
		return
	}
	for i := range list {
		if !list[i].Main {
			list[i].Boundaries = rules.files(&list[i])
		}
	}
}

// files zijn de bestanden die info raakt binnen een grens, gesorteerd op pad.
func (rules boundaryRules) files(info *WorktreeInfo) []BoundaryFile {
	byFile := map[string]*BoundaryFile{}
	add := func(file string, uncommitted bool) {
		hit, ok := byFile[file]
		if !ok {
			boundary, inside := rules.match(file)
			if !inside {
				return
			}
			hit = &BoundaryFile{File: file, Pattern: boundary.Pattern, Reason: boundary.Reason}
			byFile[file] = hit
		}
		if uncommitted {
			hit.Uncommitted = true
		} else {
			hit.Committed = true
		}
	}
	for _, file := range info.uncommitted {
		add(file, true)
	}
	for _, file := range info.committed {
		add(file, false)
	}

	files := make([]BoundaryFile, 0, len(byFile))
	for _, hit := range byFile {
		files = append(files, *hit)
	}
	slices.SortFunc(files, func(a, b BoundaryFile) int { return strings.Compare(a.File, b.File) })

	return files
}
