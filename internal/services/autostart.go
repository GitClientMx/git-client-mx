package services

import (
	"context"
)

// Run is de plek waar Windows opdrachten bewaart die bij het inloggen starten (desktop.RunKey).
type Run interface {
	// Command geeft de opdracht, en of die er is.
	Command() (string, bool, error)
	Set(command string) error
	Remove() error
}

// AutostartStatus is wat de app over starten met Windows laat zien.
type AutostartStatus struct {
	// Supported: deze build kan zich bij het inloggen laten starten (alleen Windows, met venster).
	Supported bool `json:"supported"`
	// Enabled: de app staat in de Run-sleutel. Het register is de bron van de waarheid, zodat een
	// wijziging via Taakbeheer of Instellingen van Windows meteen klopt.
	Enabled bool `json:"enabled"`
}

// AutostartService laat de app starten zodra de gebruiker inlogt, geminimaliseerd. Standaard uit.
type AutostartService struct {
	run Run
	// command is wat er in de Run-sleutel hoort te staan; leeg als dit niet kan.
	command string
	// replaceable zegt of Refresh een andere opdracht in de Run-sleutel mag overschrijven.
	replaceable func(current string) bool
}

// NewAutostartService maakt een AutostartService. Met een lege command, of een nil run, is
// autostart niet beschikbaar.
func NewAutostartService(run Run, command string, replaceable func(current string) bool) *AutostartService {
	if run == nil {
		command = ""
	}

	return &AutostartService{run: run, command: command, replaceable: replaceable}
}

// Status zegt of autostart kan en of het aan staat.
func (s *AutostartService) Status(_ context.Context) (AutostartStatus, error) {
	if s.command == "" {
		return AutostartStatus{}, nil
	}

	_, enabled, err := s.run.Command()
	if err != nil {
		return AutostartStatus{}, toError(err)
	}

	return AutostartStatus{Supported: true, Enabled: enabled}, nil
}

// SetEnabled zet starten met Windows aan of uit.
func (s *AutostartService) SetEnabled(_ context.Context, enabled bool) error {
	if s.command == "" {
		return &Error{Code: CodeUnsupported, Detail: "this build cannot start with Windows"}
	}

	if enabled {
		return toError(s.run.Set(s.command))
	}

	return toError(s.run.Remove())
}

// Refresh herschrijft de opdracht als autostart aan staat maar naar een binary wijst die niet meer
// bruikbaar is, bijvoorbeeld omdat de app verplaatst is. Staat het uit, dan gebeurt er niets. Fouten
// zijn niet erg: de app werkt zonder.
func (s *AutostartService) Refresh() error {
	if s.command == "" {
		return nil
	}

	current, enabled, err := s.run.Command()
	if err != nil || !enabled || current == s.command || !s.replaceable(current) {
		return err
	}

	return s.run.Set(s.command)
}
