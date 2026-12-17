package services

// Een kapot instellingenbestand zet de Store opzij (settings.Store.OnQuarantine); de gebruiker hoort het via een toast. De
// waarschuwing kan ontstaan voordat de weergave luistert, bij de eerste lezing tijdens het opstarten. Daarom gaat de tekst
// niet door het event: de weergave haalt hem bij het starten en na elk event op met Take, net als LaunchService.

// WarningSource geeft één keer de waarschuwing over het instellingenbestand, of "" als er niets is; settings.Store doet dat.
type WarningSource interface {
	Warning() string
}

// SettingsWarningService geeft de weergave de waarschuwing over een kapot instellingenbestand.
type SettingsWarningService struct {
	source WarningSource
}

// NewSettingsWarningService maakt een SettingsWarningService voor source.
func NewSettingsWarningService(source WarningSource) *SettingsWarningService {
	return &SettingsWarningService{source: source}
}

// Take geeft de waarschuwing, of "" als er geen is, en haalt hem weg: elke waarschuwing komt één keer in beeld.
func (s *SettingsWarningService) Take() string {
	return s.source.Warning()
}
