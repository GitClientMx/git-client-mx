// Package osv houdt een lokale kopie van de openbare OSV-export per ecosysteem bij en zoekt daarin
// naar bekende kwetsbaarheden (104). Er gaat nooit een pakketnaam of versie naar buiten: alleen de
// hele export van een ecosysteem wordt opgehaald, en vergelijken gebeurt hier. De export is een platte
// zip met per melding een <ID>.json (https://google.github.io/osv.dev/data/#data-dumps).
//
// De download is niet te vertrouwen: groottes zijn begrensd, namen uit de zip worden nergens als pad
// gebruikt en van de teksten blijft alleen een begrensd stuk over. Om weinig geheugen te gebruiken gaat
// de zip eerst naar schijf en wordt hij per melding omgezet naar een index met een regel per pakket.
package osv

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"git-client-mx/internal/registry"
)

// PublicBase is waar de openbare exports staan.
const PublicBase = "https://osv-vulnerabilities.storage.googleapis.com"

// Page is waar de melding id te lezen is. Links komen alleen hier vandaan, nooit uit de data.
func Page(id string) string {
	return "https://osv.dev/vulnerability/" + url.PathEscape(id)
}

const (
	userAgent       = "package-lookup/1"
	downloadTimeout = 15 * time.Minute
	maxSummary      = 200
	maxName         = 300
	maxVersion      = 100
)

// limits begrenzen wat een export mag zijn; tests zetten ze lager. De npm-export was in december 2026
// 223 MB groot, 397 MB uitgepakt en had 234.000 meldingen.
type limits struct {
	zip, entry, unpacked, index int64
	entries                     int
}

var defaultLimits = limits{zip: 1 << 30, entry: 8 << 20, unpacked: 4 << 30, index: 1 << 30, entries: 1_000_000}

// ecosystems zijn de ecosystemen die de parsers van de wachtrij kennen: de map in de export, en
// ongeveer hoe groot de download in december 2026 was.
var ecosystems = []struct {
	id        registry.Ecosystem
	directory string
	megabytes int
}{
	{registry.NPM, "npm", 223},
	{registry.PyPI, "PyPI", 39},
	{registry.Crates, "crates.io", 4},
	{registry.Go, "Go", 13},
	{registry.Packagist, "Packagist", 12},
	{registry.NuGet, "NuGet", 3},
}

func directory(eco registry.Ecosystem) string {
	for _, known := range ecosystems {
		if known.id == eco {
			return known.directory
		}
	}

	return ""
}

// Database zegt hoe het met de kopie van één ecosysteem staat.
type Database struct {
	Ecosystem registry.Ecosystem `json:"ecosystem"`
	// ApproxMegabytes is ongeveer hoe groot de download is.
	ApproxMegabytes int `json:"approxMegabytes"`
	// Downloaded is wanneer de app de kopie ophaalde, nil zonder kopie. Published is de datum die de
	// server bij de export gaf.
	Downloaded *time.Time `json:"downloaded"`
	Published  *time.Time `json:"published"`
	// Records is hoeveel meldingen erin staan, Skipped hoeveel er niet te lezen waren.
	Records int `json:"records"`
	Skipped int `json:"skipped"`
}

// Store is de map met de kopieën.
type Store struct {
	dir    string
	base   string
	http   *http.Client
	limits limits
	// mu laat lezen naast elkaar en niet tijdens het vervangen of wissen; updating is er voor één
	// download tegelijk.
	mu       sync.RWMutex
	updating sync.Mutex
}

// New maakt een Store in dir die van base downloadt. Er gebeurt niets tot Update. Een redirect gaat
// nooit naar een andere host.
func New(dir, base string) *Store {
	return &Store{
		dir:    dir,
		base:   base,
		limits: defaultLimits,
		http: &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
			first := via[0].URL
			if len(via) > 3 || req.URL.Scheme != first.Scheme || !strings.EqualFold(req.URL.Host, first.Host) {
				return errors.New("the download redirected elsewhere")
			}
			req.Header.Del("Referer")

			return nil
		}},
	}
}

// Host is waar de downloads vandaan komen.
func (s *Store) Host() string {
	parsed, err := url.Parse(s.base)
	if err != nil {
		return ""
	}

	return parsed.Host
}

func (s *Store) indexPath(eco registry.Ecosystem) string {
	return filepath.Join(s.dir, string(eco)+".index")
}

func (s *Store) metaPath(eco registry.Ecosystem) string {
	return filepath.Join(s.dir, string(eco)+".json")
}

// Databases geeft voor elk ecosysteem hoe het ervoor staat.
func (s *Store) Databases() []Database {
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := []Database{}
	for _, known := range ecosystems {
		list = append(list, s.database(known.id, known.megabytes))
	}

	return list
}

func (s *Store) database(eco registry.Ecosystem, megabytes int) Database {
	var meta Database
	content, err := os.ReadFile(s.metaPath(eco))
	if err != nil || json.Unmarshal(content, &meta) != nil {
		meta = Database{}
	}
	if _, err := os.Stat(s.indexPath(eco)); err != nil {
		meta = Database{}
	}
	meta.Ecosystem, meta.ApproxMegabytes = eco, megabytes

	return meta
}

// Delete wist alle kopieën. Alleen de eigen bestandsnamen, nooit de map met wat er verder in staat.
func (s *Store) Delete() error {
	s.updating.Lock()
	defer s.updating.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()

	var failures []error
	for _, known := range ecosystems {
		for _, file := range []string{s.metaPath(known.id), s.indexPath(known.id)} {
			if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
				failures = append(failures, err)
			}
		}
	}

	return errors.Join(failures...)
}

// Update haalt de export van eco op en vervangt de kopie. Mislukt het, dan blijft de oude staan.
func (s *Store) Update(ctx context.Context, eco registry.Ecosystem) error {
	name := directory(eco)
	if name == "" {
		return fmt.Errorf("unknown ecosystem %q", eco)
	}
	s.updating.Lock()
	defer s.updating.Unlock()

	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}

	archive, published, err := s.download(ctx, s.base+"/"+name+"/all.zip")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(archive) }()

	index, meta, err := s.convert(ctx, archive, name, eco)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(index) }()

	now := time.Now().UTC()
	meta.Ecosystem, meta.Downloaded, meta.Published = eco, &now, published
	content, err := json.Marshal(meta)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Rename(index, s.indexPath(eco)); err != nil {
		return err
	}

	return os.WriteFile(s.metaPath(eco), content, 0o600)
}

// download zet address in een tijdelijk bestand.
func (s *Store) download(ctx context.Context, address string) (file string, published *time.Time, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", nil, err
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := s.http.Do(request)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("the download answered %d", response.StatusCode)
	}
	if modified, err := http.ParseTime(response.Header.Get("Last-Modified")); err == nil {
		published = &modified
	}

	temp, err := os.CreateTemp(s.dir, "download-*.tmp")
	if err != nil {
		return "", nil, err
	}
	written, err := io.Copy(temp, io.LimitReader(response.Body, s.limits.zip+1))
	err = errors.Join(err, temp.Close())
	if err == nil && written > s.limits.zip {
		err = errors.New("the download is too large")
	}
	if err != nil {
		_ = os.Remove(temp.Name())

		return "", nil, err
	}

	return temp.Name(), published, nil
}

// entry is een regel van de index: wat één melding over één pakket zegt.
type entry struct {
	ID       string   `json:"i"`
	Summary  string   `json:"s,omitempty"`
	Severity string   `json:"l,omitempty"`
	Versions []string `json:"v,omitempty"`
	Ranges   []span   `json:"r,omitempty"`
}

// span is een bereik van OSV, met de gebeurtenissen als paren van soort en versie.
type span struct {
	Type   string      `json:"t"`
	Events [][2]string `json:"e"`
}

// record is wat de app van een melding leest.
type record struct {
	ID        string `json:"id"`
	Summary   string `json:"summary"`
	Withdrawn string `json:"withdrawn"`
	Database  struct {
		Severity any `json:"severity"`
	} `json:"database_specific"`
	Affected []affectedPackage `json:"affected"`
}

type affectedPackage struct {
	Package struct {
		Ecosystem string `json:"ecosystem"`
		Name      string `json:"name"`
	} `json:"package"`
	Ranges []struct {
		Type   string              `json:"type"`
		Events []map[string]string `json:"events"`
	} `json:"ranges"`
	Versions []string `json:"versions"`
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,100}$`)

// convert maakt van de zip de index.
func (s *Store) convert(ctx context.Context, archive, name string, eco registry.Ecosystem) (file string, meta Database, err error) {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return "", meta, errors.New("the download is not a zip file")
	}
	defer func() { _ = reader.Close() }()
	if len(reader.File) > s.limits.entries {
		return "", meta, errors.New("the download has too many files")
	}

	temp, err := os.CreateTemp(s.dir, "index-*.tmp")
	if err != nil {
		return "", meta, err
	}
	out := bufio.NewWriter(temp)
	meta, err = s.writeIndex(ctx, out, reader.File, name, eco)
	if err == nil {
		err = out.Flush()
	}
	if err = errors.Join(err, temp.Close()); err != nil {
		_ = os.Remove(temp.Name())

		return "", meta, err
	}

	return temp.Name(), meta, nil
}

// writeIndex schrijft de regels van alle meldingen. Wat niet te lezen is, wordt geteld en overgeslagen.
func (s *Store) writeIndex(ctx context.Context, out io.Writer, files []*zip.File, name string, eco registry.Ecosystem) (Database, error) {
	var meta Database
	var unpacked, written int64
	for _, item := range files {
		if err := ctx.Err(); err != nil {
			return meta, err
		}
		// De naam uit de zip zegt alleen of het een melding is; er wordt niets onder weggeschreven.
		if !strings.HasSuffix(item.Name, ".json") {
			continue
		}
		content, ok := readEntry(item, s.limits.entry)
		unpacked += int64(len(content))
		if unpacked > s.limits.unpacked {
			return meta, errors.New("the download unpacks to too much data")
		}
		var found record
		if !ok || json.Unmarshal(content, &found) != nil || !idPattern.MatchString(found.ID) {
			meta.Skipped++

			continue
		}
		if found.Withdrawn != "" {
			continue
		}
		meta.Records++
		n, err := writeRecord(out, found, name, eco)
		if err != nil {
			return meta, err
		}
		if written += n; written > s.limits.index {
			return meta, errors.New("the download holds too much data")
		}
	}
	if meta.Records == 0 {
		return meta, errors.New("the download holds no advisories")
	}

	return meta, nil
}

// readEntry pakt één bestand uit de zip uit; false als het niet lukt of groter is dan limit.
func readEntry(item *zip.File, limit int64) ([]byte, bool) {
	handle, err := item.Open()
	if err != nil {
		return nil, false
	}
	defer func() { _ = handle.Close() }()
	content, err := io.ReadAll(io.LimitReader(handle, limit+1))

	return content, err == nil && int64(len(content)) <= limit
}

// writeRecord schrijft per geraakt pakket van het ecosysteem name een regel: de naam, een tab en JSON.
func writeRecord(out io.Writer, found record, name string, eco registry.Ecosystem) (int64, error) {
	severity, _ := found.Database.Severity.(string)
	severity = strings.ToLower(severity)
	if !slices.Contains([]string{"low", "moderate", "medium", "high", "critical"}, severity) {
		severity = ""
	}
	summary := clean(found.Summary)

	var written int64
	for _, affected := range found.Affected {
		base, _, _ := strings.Cut(affected.Package.Ecosystem, ":")
		pkg := affected.Package.Name
		if base != name || pkg == "" || len(pkg) > maxName || strings.ContainsFunc(pkg, unicode.IsControl) {
			continue
		}
		line, err := json.Marshal(entryOf(found.ID, summary, severity, affected))
		if err != nil {
			return written, err
		}
		n, err := fmt.Fprintf(out, "%s\t%s\n", Canonical(eco, pkg), line)
		written += int64(n)
		if err != nil {
			return written, err
		}
	}

	return written, nil
}

func entryOf(id, summary, severity string, affected affectedPackage) entry {
	one := entry{ID: id, Summary: summary, Severity: severity}
	for _, version := range affected.Versions {
		if len(version) <= maxVersion {
			one.Versions = append(one.Versions, version)
		}
	}
	for _, ranged := range affected.Ranges {
		// GIT-bereiken gaan over commits; daar is zonder repository niets mee te vergelijken.
		if ranged.Type != "SEMVER" && ranged.Type != "ECOSYSTEM" {
			continue
		}
		kept := span{Type: ranged.Type}
		for _, event := range ranged.Events {
			for kind, version := range event {
				if len(version) <= maxVersion {
					kept.Events = append(kept.Events, [2]string{kind, version})
				}
			}
		}
		one.Ranges = append(one.Ranges, kept)
	}

	return one
}

// clean maakt van een tekst uit de export één korte regel zonder stuur- of richtingstekens.
func clean(text string) string {
	text = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if !unicode.IsSpace(r) && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return -1
		}

		return r
	}, text)), " ")
	if runes := []rune(text); len(runes) > maxSummary {
		return string(runes[:maxSummary]) + "…"
	}

	return text
}

// Canonical maakt van een naam de vorm waarop het ecosysteem hem vergelijkt.
func Canonical(eco registry.Ecosystem, name string) string {
	switch eco {
	case registry.PyPI:
		return strings.NewReplacer("_", "-", ".", "-").Replace(strings.ToLower(name))
	case registry.Crates:
		return strings.ReplaceAll(strings.ToLower(name), "_", "-")
	case registry.Packagist, registry.NuGet:
		return strings.ToLower(name)
	case registry.NPM, registry.Go:
	}

	return name
}
