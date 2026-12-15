package services

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"git-client-mx/internal/settings"
	"git-client-mx/internal/update"
)

// Foutcodes van UpdateService.
const (
	// CodeUpdateFailed: de server was niet te bereiken of gaf iets onverwachts; de detail zegt wat.
	CodeUpdateFailed = "update_failed"
	// CodeUpdateChecksum: de opgehaalde installer heeft niet de hash uit SHA256SUMS; hij is
	// weggegooid.
	CodeUpdateChecksum = "update_checksum"
	// CodeUpdateSignature: SHA256SUMS heeft geen geldige handtekening; er is niets gestart.
	CodeUpdateSignature = "update_signature"
	// CodeUpdateBusy: er loopt al een installatie.
	CodeUpdateBusy = "update_busy"
	// CodeUpdateNoInstaller: de release heeft geen installer voor dit platform.
	CodeUpdateNoInstaller = "update_no_installer"
)

// UpdateStatus is wat de app over updates laat zien.
type UpdateStatus struct {
	// Version is de versie van deze app.
	Version string `json:"version"`
	// Supported zegt of deze build naar updates zoekt: alleen een release-build voor Windows,
	// en niet in de servermodus.
	Supported bool `json:"supported"`
	// Automatic: vanzelf zoeken, bij het starten en daarna elke dag.
	Automatic bool `json:"automatic"`
}

// UpdateOptions zijn de onderdelen van een UpdateService.
type UpdateOptions struct {
	Version  string
	Settings *settings.Store
	// Client is nil als deze build niet naar updates zoekt.
	Client *update.Client
	// Dir is de map waar de installer heen gaat.
	Dir string
	// Launch start de installer; Quit sluit daarna de app, zodat de installer de bestanden kan
	// vervangen.
	Launch func(path string) error
	Quit   func()
}

// UpdateService zoekt naar een nieuwe versie van de app en installeert die: de installer van de
// release ophalen, met SHA256SUMS controleren, starten, en de app sluiten.
type UpdateService struct {
	options UpdateOptions

	mu     sync.Mutex
	latest *update.Release

	// installing serialiseert Install: een dubbele klik start geen tweede download.
	installing sync.Mutex
}

// NewUpdateService maakt een UpdateService.
func NewUpdateService(options UpdateOptions) *UpdateService {
	return &UpdateService{options: options}
}

// Status geeft de versie, en of en hoe de app naar updates zoekt.
func (s *UpdateService) Status(_ context.Context) (UpdateStatus, error) {
	prefs, err := s.options.Settings.Updates()
	if err != nil {
		return UpdateStatus{}, toError(err)
	}

	return UpdateStatus{Version: s.options.Version, Supported: s.options.Client != nil, Automatic: !prefs.Manual}, nil
}

// SetAutomatic zet het vanzelf zoeken naar updates aan of uit.
func (s *UpdateService) SetAutomatic(_ context.Context, automatic bool) error {
	return toError(s.options.Settings.SetUpdatesManual(!automatic))
}

// Check zoekt de nieuwste release. Het geeft nil als er geen nieuwere is dan deze app.
func (s *UpdateService) Check(ctx context.Context) (*update.Release, error) {
	if s.options.Client == nil {
		return nil, &Error{Code: CodeUnsupported, Detail: "this build does not check for updates"}
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	release, err := s.options.Client.Latest(ctx)
	if errors.Is(err, update.ErrNoRelease) {
		return nil, nil
	}
	if err != nil {
		return nil, &Error{Code: CodeUpdateFailed, Detail: err.Error()}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !update.Newer(release.Version, s.options.Version) {
		s.latest = nil

		return nil, nil
	}
	s.latest = &release

	return &release, nil
}

// Install haalt de installer op van de release die Check vond, start hem en sluit de app.
func (s *UpdateService) Install(ctx context.Context) error {
	if !s.installing.TryLock() {
		return &Error{Code: CodeUpdateBusy}
	}
	defer s.installing.Unlock()

	s.mu.Lock()
	latest := s.latest
	s.mu.Unlock()

	if s.options.Client == nil || latest == nil {
		return &Error{Code: CodeUnsupported, Detail: "no newer version found; check first"}
	}

	got, err := s.options.Client.Fetch(ctx, *latest, s.options.Dir)
	switch {
	case errors.Is(err, update.ErrChecksum):
		return &Error{Code: CodeUpdateChecksum}
	case errors.Is(err, update.ErrSignature):
		return &Error{Code: CodeUpdateSignature}
	case errors.Is(err, update.ErrNoInstaller):
		return &Error{Code: CodeUpdateNoInstaller}
	case errors.Is(err, context.Canceled):
		return &Error{Code: CodeCancelled}
	case err != nil:
		return &Error{Code: CodeUpdateFailed, Detail: err.Error()}
	}

	// Vlak voor het starten nog eens: het bestand kan sinds Fetch zijn vervangen.
	if err := update.VerifyFile(got.Path, got.SHA256); err != nil {
		_ = os.Remove(got.Path)

		if errors.Is(err, update.ErrChecksum) {
			return &Error{Code: CodeUpdateChecksum}
		}

		return &Error{Code: CodeUpdateFailed, Detail: err.Error()}
	}

	if err := s.options.Launch(got.Path); err != nil {
		return &Error{Code: CodeUpdateFailed, Detail: err.Error()}
	}
	s.options.Quit()

	return nil
}
