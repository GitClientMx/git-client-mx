package settings

// WindowState is hoe het hoofdvenster er de vorige keer bij stond. Width en Height zijn de maat van
// het niet-gemaximaliseerde venster, in schaalonafhankelijke pixels; 0 is nog nooit zelf gekozen.
type WindowState struct {
	Width     int  `json:"width,omitempty"`
	Height    int  `json:"height,omitempty"`
	Maximised bool `json:"maximised,omitempty"`
}

// Window geeft de bewaarde stand van het hoofdvenster.
func (s *Store) Window() (WindowState, error) {
	return read(s, func(d data) WindowState { return d.Window })
}

// SetWindow bewaart de stand van het hoofdvenster.
func (s *Store) SetWindow(window WindowState) error {
	return s.update(func(d *data) { d.Window = window })
}
