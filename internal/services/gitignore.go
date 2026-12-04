package services

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// .gitignore (roadmap 48): een bestand in Changes negeren, en uitleggen waarom iets genegeerd wordt. De app
// voegt een regel toe aan .gitignore in de root van de repository, met Ongedaan maken. Een bestand dat al
// gevolgd wordt, blijft gevolgd: dat zegt het resultaat, en StopTracking haalt het uit de index.

// IgnoreScope zegt wat een regel in .gitignore negeert.
type IgnoreScope string

// De mogelijkheden.
const (
	// IgnoreFile negeert dit ene bestand, op deze plek: "/map/bestand.txt".
	IgnoreFile IgnoreScope = "file"
	// IgnoreExtension negeert elk bestand met deze extensie, overal: "*.log".
	IgnoreExtension IgnoreScope = "extension"
	// IgnoreName negeert elk bestand met deze naam, overal: "bestand.txt".
	IgnoreName IgnoreScope = "name"
	// IgnoreFolder negeert de map waar het bestand in staat, met alles erin: "/map/".
	IgnoreFolder IgnoreScope = "folder"
)

// maxIgnoreTracked is hoeveel gevolgde bestanden het resultaat van Ignore noemt.
const maxIgnoreTracked = 200

// IgnoreResult is wat Ignore deed.
type IgnoreResult struct {
	// Pattern is de regel die in .gitignore staat of kwam.
	Pattern string `json:"pattern"`
	// Added is onwaar als de regel er al stond: dan is er niets veranderd.
	Added bool `json:"added"`
	// Tracked zijn bestanden die door de nieuwe regel genegeerd zouden worden maar al gevolgd worden. Git blijft
	// ze volgen; StopTracking haalt ze uit de index (ze blijven in de werkmap).
	Tracked []string `json:"tracked"`
}

// IgnorePattern geeft de regel voor path en scope, zonder iets te veranderen: voor een voorbeeld in de
// dialoog en voor Ignore zelf.
func (s *ChangesService) IgnorePattern(_ context.Context, path string, scope IgnoreScope) (string, error) {
	return ignorePattern(path, scope)
}

// ignorePattern maakt de regel voor het bestand op path (met "/", vanaf de root van de repository).
func ignorePattern(file string, scope IgnoreScope) (string, error) {
	if err := validPath(file); err != nil {
		return "", err
	}
	if strings.ContainsAny(file, "\r\n") {
		return "", invalidArgument("the path contains a line break")
	}

	switch scope {
	case IgnoreFile:
		return "/" + escapeIgnore(file), nil
	case IgnoreName:
		return escapeIgnore(path.Base(file)), nil
	case IgnoreExtension:
		ext := path.Ext(path.Base(file))
		if len(ext) < 2 {
			return "", invalidArgument("the file has no extension")
		}

		return "*" + escapeIgnore(ext), nil
	case IgnoreFolder:
		dir := path.Dir(file)
		if dir == "." || dir == "/" {
			return "", invalidArgument("the file is not in a folder")
		}

		return "/" + escapeIgnore(dir) + "/", nil
	default:
		return "", invalidArgument("unknown scope: " + string(scope))
	}
}

// escapeIgnore zet een backslash voor wat in .gitignore een eigen betekenis heeft: de tekens van een patroon, een
// # of ! vooraan, en een spatie aan het eind.
func escapeIgnore(name string) string {
	var b strings.Builder
	for i, r := range name {
		switch {
		case strings.ContainsRune(`\*?[]`, r), (i == 0 && (r == '#' || r == '!')):
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}

	escaped := b.String()
	if strings.HasSuffix(escaped, " ") {
		escaped = strings.TrimRight(escaped, " ") + strings.Repeat(`\ `, len(escaped)-len(strings.TrimRight(escaped, " ")))
	}

	return escaped
}

// Ignore zet een regel voor het bestand path in .gitignore in de root van de repository, onderaan. Staat de
// regel er al, dan verandert er niets. Het kan met Ongedaan maken terug.
func (s *ChangesService) Ignore(ctx context.Context, root, file string, scope IgnoreScope) (IgnoreResult, error) {
	pattern, err := ignorePattern(file, scope)
	if err != nil {
		return IgnoreResult{}, err
	}
	release, err := s.workspace.acquire(root)
	if err != nil {
		return IgnoreResult{}, err
	}
	defer release()

	runner := s.workspace.git
	full := filepath.Join(root, ".gitignore")

	content, err := readIgnoreFile(full)
	if err != nil {
		return IgnoreResult{}, err
	}
	newline := "\n"
	if strings.Contains(string(content), "\r\n") {
		newline = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	if slices.Contains(lines, pattern) {
		return IgnoreResult{Pattern: pattern, Tracked: []string{}}, nil
	}

	before, err := runner.IgnoredButTracked(ctx, root)
	if err != nil {
		return IgnoreResult{}, toError(err)
	}
	files, undoErr := s.workspace.snapshot(ctx, root, []string{".gitignore"})

	text := string(content)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += newline
	}
	text += pattern + newline
	if err := replaceFile(full, []byte(text)); err != nil {
		return IgnoreResult{}, toError(err)
	}

	if undoErr == nil {
		s.workspace.afterSnapshot(ctx, root, files)
		s.workspace.record(ctx, root, undoRecord{Kind: UndoRestoreSnapshot, Title: "Ignored \"" + pattern + "\"", Files: files})
	}

	after, err := runner.IgnoredButTracked(ctx, root)
	if err != nil {
		return IgnoreResult{}, toError(err)
	}
	tracked := []string{}
	for _, name := range after {
		if !slices.Contains(before, name) {
			tracked = append(tracked, name)
		}
	}

	return IgnoreResult{Pattern: pattern, Added: true, Tracked: tracked[:min(len(tracked), maxIgnoreTracked)]}, nil
}

// readIgnoreFile leest .gitignore, of niets als hij er niet is. Een link of ander niet-gewoon bestand wordt
// geweigerd: een niet-vertrouwde repository kan .gitignore als link naar een bestand buiten de repository
// aanleggen, en Ignore zou daar dan in schrijven.
func readIgnoreFile(full string) ([]byte, error) {
	info, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, toError(err)
	}
	if !info.Mode().IsRegular() {
		return nil, invalidArgument(".gitignore is not a regular file (a link or folder); it is left alone")
	}

	content, err := os.ReadFile(full)
	if err != nil {
		return nil, toError(err)
	}

	return content, nil
}

// replaceFile schrijft full via een tempbestand ernaast en een rename, met behoud van de rechten. Een link die er
// ondanks een controle vooraf tussenin komt, wordt zo vervangen en niet gevolgd.
func replaceFile(full string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Lstat(full); err == nil && info.Mode().IsRegular() {
		mode = info.Mode().Perm()
	}

	temp, err := os.CreateTemp(filepath.Dir(full), "."+strings.TrimPrefix(filepath.Base(full), ".")+"-*.tmp")
	if err != nil {
		return err
	}
	name := temp.Name()
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(name, mode)
	}
	if err == nil {
		err = os.Rename(name, full)
	}
	if err != nil {
		_ = os.Remove(name)
	}

	return err
}

// StopTracking haalt de bestanden paths uit de index, zodat git ze niet meer volgt; ze blijven in de werkmap. Het
// is wat `git rm --cached` doet, voor bestanden die in .gitignore staan maar al gevolgd werden. In Changes staan
// ze daarna als verwijderd (gestaged); Unstage zet ze terug.
func (s *ChangesService) StopTracking(ctx context.Context, root string, paths []string) error {
	if err := validPaths(paths); err != nil {
		return err
	}
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	return toError(s.workspace.git.RemoveFromIndex(ctx, root, paths))
}

// IgnoreReason is waarom een bestand genegeerd wordt, of dat het niet zo is.
type IgnoreReason struct {
	// Ignored is waar als een regel het bestand negeert.
	Ignored bool `json:"ignored"`
	// Source is het bestand met de regel: ".gitignore", ".git/info/exclude" of het globale bestand; Line is de
	// regel daarin. Leeg en 0 als het bestand niet genegeerd wordt.
	Source  string `json:"source"`
	Line    int    `json:"line"`
	Pattern string `json:"pattern"`
	// Tracked: het bestand zit in de index. Git negeert een gevolgd bestand dan niet, ook al staat er een regel.
	Tracked bool `json:"tracked"`
}

// WhyIgnored zegt welke regel uit welk bestand het bestand path negeert (git check-ignore -v), en of het
// toch gevolgd wordt. Het bestand hoeft niet te bestaan.
func (s *ChangesService) WhyIgnored(ctx context.Context, root, file string) (IgnoreReason, error) {
	if err := s.workspace.require(root); err != nil {
		return IgnoreReason{}, err
	}
	if err := validPath(file); err != nil {
		return IgnoreReason{}, err
	}
	if !utf8.ValidString(file) || strings.ContainsAny(file, "\r\n") {
		return IgnoreReason{}, invalidArgument("the path is not valid text")
	}

	match, found, err := s.workspace.git.CheckIgnore(ctx, root, file)
	if err != nil {
		return IgnoreReason{}, toError(err)
	}
	tracked, err := s.workspace.git.IsTracked(ctx, root, file)
	if err != nil {
		return IgnoreReason{}, toError(err)
	}

	reason := IgnoreReason{Ignored: found, Tracked: tracked}
	if found {
		reason.Source, reason.Line, reason.Pattern = relativeSource(root, match.Source), match.Line, match.Pattern
	}

	return reason, nil
}

// relativeSource maakt van het pad van een bestand met regels een pad vanaf root, als het daarin ligt.
func relativeSource(root, source string) string {
	if !filepath.IsAbs(source) {
		return filepath.ToSlash(source)
	}
	if rel, err := filepath.Rel(root, source); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}

	return filepath.ToSlash(source)
}
