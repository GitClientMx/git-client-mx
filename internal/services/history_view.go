package services

import (
	"context"
	"slices"
	"sync"

	"git-client-mx/internal/settings"
)

// GraphView is welke branches de graph van Historie verbergt en welke hij links vastpint, als volledige refnamen
// ("refs/heads/x", "refs/remotes/origin/x"). De frontend zet ze in HistoryQuery.
type GraphView struct {
	Hidden []string `json:"hidden"`
	Pinned []string `json:"pinned"`
	// Only zijn de branches die als enige getoond worden ("Show only this"); leeg: alle branches min Hidden.
	Only []string `json:"only"`
}

// GraphViews bewaart per repository de keuze voor de graph; in de desktop-app de instellingen. repository is de
// gemeenschappelijke git-map, dezelfde voor alle worktrees.
type GraphViews interface {
	GraphView(repository string) (settings.GraphView, error)
	SetGraphView(repository string, view settings.GraphView) error
}

// memoryGraphViews bewaart de keuze alleen in het geheugen: zonder instellingen, zoals in tests.
type memoryGraphViews struct {
	mu    sync.Mutex
	views map[string]settings.GraphView
}

func (m *memoryGraphViews) GraphView(repository string) (settings.GraphView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.views[repository], nil
}

func (m *memoryGraphViews) SetGraphView(repository string, view settings.GraphView) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.views == nil {
		m.views = map[string]settings.GraphView{}
	}
	m.views[repository] = view

	return nil
}

// KeepGraphViewIn laat history de verborgen en vastgepinde branches in views bewaren, zoals de instellingen van de
// app; zonder blijven ze in het geheugen. Een functie en geen methode: Wails maakt van elke methode een binding.
func KeepGraphViewIn(history *HistoryService, views GraphViews) {
	history.viewMu.Lock()
	defer history.viewMu.Unlock()

	history.views = views
}

// GraphView geeft de branches die Historie in deze repository verbergt en vastpint.
func (s *HistoryService) GraphView(ctx context.Context, root string) (GraphView, error) {
	repository, views, err := s.viewStore(ctx, root)
	if err != nil {
		return GraphView{}, err
	}

	view, err := views.GraphView(repository)
	if err != nil {
		return GraphView{}, toError(err)
	}

	return GraphView{Hidden: nonNil(view.Hidden), Pinned: nonNil(view.Pinned), Only: nonNil(view.Only)}, nil
}

// SetGraphView bewaart de branches die Historie verbergt en vastpint. Namen die geen volledige branch-ref zijn,
// weigert hij; dubbele namen laat hij weg.
func (s *HistoryService) SetGraphView(ctx context.Context, root string, view GraphView) error {
	if err := validViewRefs(view.Hidden, view.Pinned, view.Only); err != nil {
		return err
	}

	repository, views, err := s.viewStore(ctx, root)
	if err != nil {
		return err
	}

	return toError(views.SetGraphView(repository, settings.GraphView{Hidden: unique(view.Hidden), Pinned: unique(view.Pinned), Only: unique(view.Only)}))
}

// viewStore is de sleutel van de repository in de instellingen, met de plek waar de keuze staat.
func (s *HistoryService) viewStore(ctx context.Context, root string) (string, GraphViews, error) {
	if err := s.workspace.require(root); err != nil {
		return "", nil, err
	}

	_, common, err := s.workspace.git.GitDirs(ctx, root)
	if err != nil {
		return "", nil, toError(err)
	}

	s.viewMu.Lock()
	defer s.viewMu.Unlock()

	return common, s.views, nil
}

// unique is refs zonder dubbelen, in dezelfde volgorde.
func unique(refs []string) []string {
	result := make([]string, 0, len(refs))
	for _, ref := range refs {
		if !slices.Contains(result, ref) {
			result = append(result, ref)
		}
	}

	return result
}
