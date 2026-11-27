package settings

import "slices"

// GraphView is welke branches de graph van Historie verbergt en welke hij links vastpint, als volledige refnamen
// ("refs/heads/x", "refs/remotes/origin/x").
type GraphView struct {
	Hidden []string `json:"hidden"`
	Pinned []string `json:"pinned"`
	Only   []string `json:"only"`
}

// GraphView geeft de keuze voor de repository met gemeenschappelijke git-map repository; leeg als er geen is.
func (s *Store) GraphView(repository string) (GraphView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return GraphView{}, err
	}
	view := d.GraphViews[repositoryKey(repository)]

	return GraphView{Hidden: slices.Clone(view.Hidden), Pinned: slices.Clone(view.Pinned), Only: slices.Clone(view.Only)}, nil
}

// SetGraphView bewaart de keuze voor de repository; een lege keuze haalt hem weg.
func (s *Store) SetGraphView(repository string, view GraphView) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return err
	}
	key := repositoryKey(repository)
	if len(view.Hidden) == 0 && len(view.Pinned) == 0 && len(view.Only) == 0 {
		delete(d.GraphViews, key)
	} else {
		if d.GraphViews == nil {
			d.GraphViews = map[string]GraphView{}
		}
		d.GraphViews[key] = GraphView{Hidden: slices.Clone(view.Hidden), Pinned: slices.Clone(view.Pinned), Only: slices.Clone(view.Only)}
	}

	return s.save(d)
}
