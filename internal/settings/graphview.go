package settings

// GraphView is welke branches de graph van Historie verbergt en welke hij links vastpint, als volledige refnamen
// ("refs/heads/x", "refs/remotes/origin/x").
type GraphView struct {
	Hidden []string `json:"hidden"`
	Pinned []string `json:"pinned"`
	Only   []string `json:"only"`
}

// GraphView geeft de keuze voor de repository met gemeenschappelijke git-map repository; leeg als er geen is.
func (s *Store) GraphView(repository string) (GraphView, error) {
	return read(s, func(d data) GraphView { return d.GraphViews[repositoryKey(repository)] })
}

// SetGraphView bewaart de keuze voor de repository; een lege keuze haalt hem weg.
func (s *Store) SetGraphView(repository string, view GraphView) error {
	return s.update(func(d *data) {
		setEntry(&d.GraphViews, repositoryKey(repository), view, len(view.Hidden) == 0 && len(view.Pinned) == 0 && len(view.Only) == 0)
	})
}
