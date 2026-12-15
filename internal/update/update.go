// Package update zoekt de nieuwste release van de app in een Forgejo-repository (Codeberg) en
// haalt de installer op, gecontroleerd met de SHA-256 uit SHA256SUMS van dezelfde release. Die
// SHA256SUMS is zelf ondertekend (ed25519, SHA256SUMS.sig): de publieke sleutel zit in de build,
// zodat wie alleen de release-bestanden overneemt geen eigen installer kan laten installeren.
//
// De release-workflow (.forgejo/workflows/release.yml) maakt die release: de installer,
// SHA256SUMS met de hash ervan, en de handtekening daarover.
package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ChecksumsName is de naam van het bestand met de hashes in een release.
const ChecksumsName = "SHA256SUMS"

// SignatureName is de naam van de handtekening over SHA256SUMS: een ed25519-handtekening, in base64.
const SignatureName = "SHA256SUMS.sig"

// maxInstaller is de grootste installer die we ophalen; de echte is een paar tientallen MB.
const maxInstaller = 300 << 20

var (
	// ErrNoRelease betekent: de repository heeft (nog) geen release.
	ErrNoRelease = errors.New("update: no release")
	// ErrNoInstaller betekent: de release heeft geen installer voor dit platform, of geen
	// SHA256SUMS om hem mee te controleren.
	ErrNoInstaller = errors.New("update: release has no installer with checksum")
	// ErrSignature betekent: SHA256SUMS heeft geen geldige handtekening van de sleutel in de build.
	ErrSignature = errors.New("update: invalid signature on checksums")
	// ErrChecksum betekent: de opgehaalde installer heeft niet de hash uit SHA256SUMS.
	ErrChecksum = errors.New("update: checksum mismatch")
	// ErrVersion betekent: de ondertekende versie in SHA256SUMS ontbreekt, wijkt af van de versie van
	// de release, of is niet nieuwer dan de lopende versie (een downgrade met een oude handtekening).
	ErrVersion = errors.New("update: signed version does not match release or is not newer")
)

// Source is waar de releases staan: een repository op een Forgejo-server.
type Source struct {
	// Host is de server, bijvoorbeeld codeberg.org.
	Host string
	// Owner en Repo zijn de eigenaar en de naam van de repository.
	Owner string
	Repo  string
}

// ParseSource leest "host/eigenaar/naam", zoals de release-build het meegeeft. Leeg of anders
// gevormd geeft ok false: die build zoekt niet naar updates.
func ParseSource(s string) (Source, bool) {
	parts := strings.Split(strings.Trim(s, "/"), "/")
	if len(parts) != 3 {
		return Source{}, false
	}
	for _, part := range parts {
		if part == "" || strings.ContainsAny(part, " ?#\\") {
			return Source{}, false
		}
	}

	return Source{Host: parts[0], Owner: parts[1], Repo: parts[2]}, true
}

// Asset is een bestand van een release.
type Asset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

// Release is een gepubliceerde versie.
type Release struct {
	// Version is de tag zonder v, bijvoorbeeld 0.2.0.
	Version string `json:"version"`
	Name    string `json:"name"`
	// Notes is de beschrijving van de release, in Markdown.
	Notes string `json:"notes"`
	// URL is de releasepagina in de browser.
	URL       string    `json:"url"`
	Published time.Time `json:"published"`
	// Installer en Checksums zijn leeg als de release ze niet heeft.
	Installer Asset `json:"installer"`
	Checksums Asset `json:"checksums"`
	// Signature is de handtekening over Checksums.
	Signature Asset `json:"signature"`
}

// Client praat met de API van de Forgejo-server.
type Client struct {
	HTTP   *http.Client
	Source Source
	// API is de basis van de API; leeg betekent https://<host>/api/v1. Tests zetten hier een
	// httptest-server.
	API string
	// Arch is de architectuur van de installer, zoals in de bestandsnaam (amd64, arm64).
	Arch string
	// UserAgent gaat mee met elk verzoek, als hij er is.
	UserAgent string
	// PublicKey is de ed25519-sleutel waarmee SHA256SUMS ondertekend moet zijn. Zonder geldige
	// sleutel haalt Download niets op.
	PublicKey ed25519.PublicKey
	// Current is de lopende versie: Download weigert een release waarvan de ondertekende versie
	// daar niet nieuwer dan is.
	Current string
}

// http geeft de HTTP-client, met redirects beperkt tot dezelfde server (zelfde schema en host)
// als de API: een redirect naar een andere host of naar http:// is een fout.
func (c *Client) http() (*http.Client, error) {
	base, err := url.Parse(c.api())
	if err != nil {
		return nil, err
	}

	hc := *c.HTTP
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("update: too many redirects")
		}
		if req.URL.Scheme != base.Scheme || req.URL.Host != base.Host {
			return fmt.Errorf("update: redirect to %s is not on %s", req.URL.Redacted(), base.Host)
		}

		return nil
	}

	return &hc, nil
}

func (c *Client) newRequest(ctx context.Context, target string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, err
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}

	return req, nil
}

func (c *Client) api() string {
	if c.API != "" {
		return strings.TrimRight(c.API, "/")
	}

	return "https://" + c.Source.Host + "/api/v1"
}

// apiRelease is wat de Forgejo-API teruggeeft; alleen wat we gebruiken.
type apiRelease struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// Latest geeft de nieuwste release die geen concept of pre-release is.
func (c *Client) Latest(ctx context.Context) (Release, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", c.api(), url.PathEscape(c.Source.Owner), url.PathEscape(c.Source.Repo))

	req, err := c.newRequest(ctx, endpoint)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/json")

	hc, err := c.http()
	if err != nil {
		return Release{}, err
	}

	resp, err := hc.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return Release{}, ErrNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("update: %s: %s", endpoint, resp.Status)
	}

	var raw apiRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&raw); err != nil {
		return Release{}, fmt.Errorf("update: read release: %w", err)
	}

	return c.release(raw), nil
}

func (c *Client) release(raw apiRelease) Release {
	r := Release{
		Version:   strings.TrimPrefix(raw.TagName, "v"),
		Name:      raw.Name,
		Notes:     raw.Body,
		URL:       raw.HTMLURL,
		Published: raw.PublishedAt,
	}

	for _, asset := range raw.Assets {
		a := Asset{Name: asset.Name, Size: asset.Size, URL: asset.BrowserDownloadURL}

		switch {
		case asset.Name == ChecksumsName:
			r.Checksums = a
		case asset.Name == SignatureName:
			r.Signature = a
		case strings.HasSuffix(asset.Name, "-"+c.Arch+"-installer.exe"):
			r.Installer = a
		}
	}

	return r
}

// Newer zegt of versie latest nieuwer is dan current. Beide zijn major.minor.patch, eventueel met
// een achtervoegsel (-rc1) dat ouder is dan dezelfde versie zonder. Een versie die zo niet te
// lezen is (een ontwikkelbuild), is nooit ouder of nieuwer.
func Newer(latest, current string) bool {
	l, lok := parseVersion(latest)
	c, cok := parseVersion(current)
	if !lok || !cok {
		return false
	}

	for i := range 3 {
		if l.parts[i] != c.parts[i] {
			return l.parts[i] > c.parts[i]
		}
	}

	// Gelijk: alleen een uitgebrachte versie is nieuwer dan een pre-release ervan.
	return l.pre == "" && c.pre != ""
}

type version struct {
	parts [3]int
	pre   string
}

func parseVersion(s string) (version, bool) {
	var v version

	core, pre, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(s), "v"), "-")
	fields := strings.Split(core, ".")
	if len(fields) != 3 {
		return v, false
	}
	for i, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil || n < 0 {
			return v, false
		}
		v.parts[i] = n
	}
	v.pre = pre

	return v, true
}

// Download haalt de installer van de release op in dir en controleert hem: eerst de handtekening
// van SHA256SUMS, dan de hash van de installer daarin. Het schrijft eerst naar een eigen tijdelijk
// bestand (twee gelijktijdige aanroepen delen dus nooit een bestand), hernoemt dat na de controle,
// en hasht het resultaat nog eens. Het geeft het pad van de installer; bij een fout staat er niets.
func (c *Client) Download(ctx context.Context, r Release, dir string) (string, error) {
	got, err := c.Fetch(ctx, r, dir)

	return got.Path, err
}

// Verified is een opgehaalde installer: het pad en de hex-sha256 uit de ondertekende SHA256SUMS.
// Wie hem start, controleert hem eerst opnieuw met VerifyFile.
type Verified struct {
	Path   string
	SHA256 string
}

// Fetch doet wat Download doet, en geeft ook de hash waartegen de installer gecontroleerd is.
func (c *Client) Fetch(ctx context.Context, r Release, dir string) (Verified, error) {
	path, want, err := c.download(ctx, r, dir)
	if err != nil {
		return Verified{}, err
	}

	return Verified{Path: path, SHA256: want}, nil
}

func (c *Client) download(ctx context.Context, r Release, dir string) (string, string, error) {
	if r.Installer.URL == "" || r.Checksums.URL == "" || r.Signature.URL == "" {
		return "", "", ErrNoInstaller
	}
	if len(c.PublicKey) != ed25519.PublicKeySize {
		return "", "", ErrSignature
	}

	sums, err := c.fetchAll(ctx, r.Checksums.URL, 64<<10)
	if err != nil {
		return "", "", err
	}
	sig, err := c.fetchAll(ctx, r.Signature.URL, 4<<10)
	if err != nil {
		return "", "", err
	}
	if err := verifySignature(c.PublicKey, sums, sig); err != nil {
		return "", "", err
	}

	// De tag uit de API is niet ondertekend; de versie in SHA256SUMS wel. Zonder deze controle kan
	// iemand met schrijfrechten een oude, wel ondertekende release onder een hoog tagnummer zetten.
	signed, ok := signedVersion(sums)
	if !ok || signed != r.Version || !Newer(signed, c.Current) {
		return "", "", ErrVersion
	}

	want, err := checksumFor(bytes.NewReader(sums), r.Installer.Name)
	if err != nil {
		return "", "", err
	}

	body, err := c.fetch(ctx, r.Installer.URL, maxInstaller)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = body.Close() }()

	if err := PrepareDir(dir); err != nil {
		return "", "", err
	}
	// Alleen de bestandsnaam: een naam uit de API mag niet buiten dir schrijven.
	name := filepath.Base(r.Installer.Name)

	file, err := os.CreateTemp(dir, name+".*.part")
	if err != nil {
		return "", "", err
	}
	partial := file.Name()
	defer func() { _ = os.Remove(partial) }() // na een geslaagde rename is er niets meer te verwijderen

	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(file, hash), body)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", "", err
	}
	if hex.EncodeToString(hash.Sum(nil)) != want {
		return "", "", ErrChecksum
	}

	path := filepath.Join(dir, name)
	if err := os.Rename(partial, path); err != nil {
		return "", "", err
	}

	// Nog eens hashen: dit is het bestand dat gestart wordt, en een ander proces kon eraan zitten.
	if err := verifyFile(path, want); err != nil {
		_ = os.Remove(path)

		return "", "", err
	}

	return path, want, nil
}

// versionPrefix begint de regel in SHA256SUMS met de ondertekende versie. Het is een commentaarregel
// voor sha256sum, dat hem overslaat.
const versionPrefix = "# version "

// signedVersion geeft de versie uit de regel "# version 0.21.0". Geen regel, of er zijn er meer dan
// één (dubbelzinnig), geeft ok false.
func signedVersion(sums []byte) (string, bool) {
	var found string
	count := 0

	scanner := bufio.NewScanner(bytes.NewReader(sums))
	for scanner.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), versionPrefix); ok {
			found = strings.TrimSpace(v)
			count++
		}
	}

	return found, count == 1 && found != "" && scanner.Err() == nil
}

// verifySignature controleert de base64-handtekening sig over sums.
func verifySignature(key ed25519.PublicKey, sums, sig []byte) error {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(raw) != ed25519.SignatureSize || !ed25519.Verify(key, sums, raw) {
		return ErrSignature
	}

	return nil
}

// VerifyFile hasht het bestand op path en vergelijkt met want (hex). Roep het vlak voor het starten
// aan: het verkleint de tijd waarin een ander proces het bestand kan vervangen.
func VerifyFile(path, want string) error {
	return verifyFile(path, want)
}

// verifyFile hasht het bestand op path en vergelijkt met want (hex).
func verifyFile(path, want string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != want {
		return ErrChecksum
	}

	return nil
}

// fetchAll haalt een klein bestand van de release helemaal op.
func (c *Client) fetchAll(ctx context.Context, raw string, limit int64) ([]byte, error) {
	body, err := c.fetch(ctx, raw, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()

	return io.ReadAll(body)
}

// fetch haalt een bestand van de release op, alleen van dezelfde server als de API, en leest
// hoogstens limit bytes.
func (c *Client) fetch(ctx context.Context, raw string, limit int64) (io.ReadCloser, error) {
	target, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(c.api())
	if err != nil {
		return nil, err
	}
	if target.Scheme != base.Scheme || target.Host != base.Host {
		return nil, fmt.Errorf("update: %s is not on %s", raw, base.Host)
	}

	req, err := c.newRequest(ctx, raw)
	if err != nil {
		return nil, err
	}

	hc, err := c.http()
	if err != nil {
		return nil, err
	}

	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("update: %s: %s", raw, resp.Status)
	}

	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(resp.Body, limit), resp.Body}, nil
}

// checksumFor zoekt de hash van name in de uitvoer van sha256sum ("hash  naam" per regel, met
// een * voor de naam in binaire modus).
func checksumFor(sums io.Reader, name string) (string, error) {
	scanner := bufio.NewScanner(sums)
	for scanner.Scan() {
		hash, file, ok := strings.Cut(strings.TrimSpace(scanner.Text()), " ")
		if !ok {
			continue
		}
		if strings.TrimPrefix(strings.TrimSpace(file), "*") == name && len(hash) == sha256.Size*2 {
			return strings.ToLower(hash), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}

	return "", ErrNoInstaller
}
