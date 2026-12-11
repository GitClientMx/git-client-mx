package services

import "context"

// QuitService sluit de app echt af. Nodig waar het kruisje het venster alleen in de tray verbergt.
type QuitService struct {
	// quit sluit de app; nil als het kruisje dat zelf al doet.
	quit func()
}

// NewQuitService maakt een QuitService. Met een nil quit is er geen aparte knop nodig.
func NewQuitService(quit func()) *QuitService {
	return &QuitService{quit: quit}
}

// Available zegt of de app een knop om af te sluiten hoort te tonen.
func (s *QuitService) Available(_ context.Context) bool {
	return s.quit != nil
}

// Quit sluit de app, met alles wat erin draait. De vraag om bevestiging stelt de frontend.
func (s *QuitService) Quit(_ context.Context) error {
	if s.quit == nil {
		return &Error{Code: CodeUnsupported, Detail: "closing the window already quits the app"}
	}
	s.quit()

	return nil
}
