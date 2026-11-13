// Package settings bewaart wat de app tussen sessies onthoudt, zoals de recente repositories,
// als JSON in de configuratiemap van de gebruiker.
package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// MaxRecent is hoeveel recente repositories we onthouden.
const MaxRecent = 12

// Recent is een repository die eerder geopend is.
type Recent struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	OpenedAt time.Time `json:"openedAt"`
}

type data struct {
	Recent []Recent `json:"recent"`
}

// Store leest en schrijft het instellingenbestand. Een Store is veilig voor gelijktijdig gebruik.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore maakt een Store voor het bestand op path. Het bestand hoeft nog niet te bestaan.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// PathEnv overschrijft de plek van het instellingenbestand, zodat tests en E2E-runs een eigen
// recente lijst hebben en die van de gebruiker niet aanraken.
const PathEnv = "GIT_CLIENT_MX_SETTINGS"

// DefaultPath is de plek van het instellingenbestand: PathEnv als die gezet is, en anders in de
// configuratiemap van de gebruiker.
func DefaultPath() (string, error) {
	if path := os.Getenv(PathEnv); path != "" {
		return path, nil
	}

	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "git-client-mx", "settings.json"), nil
}

// Recent geeft de recente repositories, de laatst geopende eerst.
func (s *Store) Recent() ([]Recent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return nil, err
	}

	return d.Recent, nil
}

// AddRecent zet path bovenaan de recente repositories.
func (s *Store) AddRecent(path, name string, openedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return err
	}

	list := []Recent{{Path: path, Name: name, OpenedAt: openedAt.UTC()}}
	for _, r := range d.Recent {
		if !samePath(r.Path, path) {
			list = append(list, r)
		}
	}
	if len(list) > MaxRecent {
		list = list[:MaxRecent]
	}
	d.Recent = list

	return s.save(d)
}

// RemoveRecent haalt path uit de recente repositories.
func (s *Store) RemoveRecent(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return err
	}

	list := d.Recent[:0]
	for _, r := range d.Recent {
		if !samePath(r.Path, path) {
			list = append(list, r)
		}
	}
	d.Recent = list

	return s.save(d)
}

func (s *Store) load() (data, error) {
	content, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return data{}, nil
	}
	if err != nil {
		return data{}, err
	}

	var d data
	if err := json.Unmarshal(content, &d); err != nil {
		// Een kapot bestand mag de app niet blokkeren; de recente lijst is geen kostbaar bezit.
		return data{}, nil
	}

	return d, nil
}

// save schrijft eerst naar een tijdelijk bestand en hernoemt dat daarna, zodat een crash
// halverwege nooit een half bestand achterlaat.
func (s *Store) save(d data) error {
	content, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(s.path), "settings-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // Na een geslaagde rename bestaat hij niet meer.

	if _, err := tmp.Write(content); err != nil {
		tmp.Close() //nolint:errcheck,gosec // De schrijffout is de fout die telt.
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), s.path)
}

// samePath vergelijkt paden zoals het bestandssysteem dat doet: op Windows en macOS zonder
// verschil tussen hoofd- en kleine letters.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "linux" {
		return a == b
	}

	return strings.EqualFold(a, b)
}
