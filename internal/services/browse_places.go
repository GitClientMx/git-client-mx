package services

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"git-client-mx/internal/desktop"
)

// Wat je met een bestand of map van de werkmap kunt doen in Browse files (het contextmenu): een nieuw bestand aanmaken,
// naar de prullenbak, tonen in Verkenner en een terminal openen. Alleen de werkmap: een bestand in een oudere commit
// bestaat niet op schijf.

// Places zijn de dingen die alleen de desktop-app kan; elk veld dat nil is, geeft "unsupported" (de servermodus).
type Places struct {
	// Trash zet paden in de prullenbak; zonder valt Delete terug op wissen.
	Trash func(paths []string) error
	// Explorer toont path in Verkenner; isDir zegt of het een map is.
	Explorer func(path string, isDir bool) error
	// Shell opent in dir een terminalvenster buiten de app.
	Shell func(dir string) error
	// Terminals opent een terminal in de app zelf.
	Terminals *TerminalService
}

// BrowseOption stelt een BrowseService in.
type BrowseOption func(*BrowseService)

// WithPlaces geeft de service de dingen die de desktop-app kan.
func WithPlaces(places Places) BrowseOption {
	return func(s *BrowseService) { s.places = places }
}

// DesktopPlaces zijn de Places van de desktop-app, met trash en terminals van de app zelf.
func DesktopPlaces(trash func(paths []string) error, terminals *TerminalService) Places {
	return Places{Trash: trash, Explorer: desktop.OpenInExplorer, Shell: desktop.OpenShellWindow, Terminals: terminals}
}

// Delete verwijdert het bestand of de map path uit de werkmap van root, naar de prullenbak. Git ziet het daarna als
// wijziging (verwijderd) bij Changes; stagen en committen doet de gebruiker zelf. Een pad in .git, of de root zelf, is niet
// te verwijderen.
func (s *BrowseService) Delete(_ context.Context, root, path string) error {
	file, _, err := s.workItem(root, path)
	if err != nil {
		return err
	}

	if s.places.Trash != nil {
		if err := s.places.Trash([]string{file}); err != nil {
			return &Error{Code: CodeInternal, Detail: err.Error()}
		}

		return nil
	}

	if err := os.RemoveAll(file); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// CreateFile maakt een leeg bestand name in de map dir van de werkmap van root ("" is de root); name mag een relatief
// pad zijn, zoals "sub/x.txt". Het pad moet binnen de root blijven (ook na symlinks in de mappen erboven) en niet in
// .git liggen; een pad dat al bestaat wordt niet overschreven. Git ziet het daarna als nieuw bestand bij Changes;
// stagen en committen doet de gebruiker zelf.
func (s *BrowseService) CreateFile(_ context.Context, root, dir, name string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if dir != "" {
		if err := validPath(dir); err != nil {
			return err
		}
	}
	if err := validPath(name); err != nil {
		return err
	}

	rel := name
	if dir != "" {
		rel = dir + "/" + name
	}
	if err := plainWorkPath(rel, runtime.GOOS == "windows"); err != nil {
		return err
	}

	file := filepath.Join(root, filepath.FromSlash(rel))
	parent := filepath.Dir(file)
	info, err := os.Stat(parent)
	if errors.Is(err, os.ErrNotExist) {
		return &Error{Code: CodeNotFound, Detail: rel}
	}
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if !info.IsDir() {
		return &Error{Code: CodeNotFound, Detail: rel}
	}
	// De map erboven moet na het volgen van symlinks binnen de root liggen: anders schrijf je buiten het project.
	if !withinRoot(root, parent) {
		return invalidArgument("invalid path: " + rel)
	}
	if isGitDir(root, file) {
		return errGitFolder()
	}
	if _, err := os.Lstat(file); err == nil {
		return invalidArgument("already exists: " + rel)
	} else if !errors.Is(err, os.ErrNotExist) {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	created, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return created.Close()
}

// ShowInExplorer toont path ("" is de root) in Verkenner: een map wordt geopend, een bestand komt gemarkeerd in zijn map.
func (s *BrowseService) ShowInExplorer(_ context.Context, root, path string) error {
	if s.places.Explorer == nil {
		return &Error{Code: CodeUnsupported, Detail: "showing a file in the file manager is only possible in the desktop app"}
	}

	file, isDir, err := s.workPlace(root, path)
	if err != nil {
		return err
	}

	return unsupportedOr(s.places.Explorer(file, isDir))
}

// OpenTerminalWindow opent een terminalvenster buiten de app, in path ("" is de root): is dat een bestand, dan in zijn map.
func (s *BrowseService) OpenTerminalWindow(_ context.Context, root, path string) error {
	if s.places.Shell == nil {
		return &Error{Code: CodeUnsupported, Detail: "opening a terminal window is only possible in the desktop app"}
	}

	dir, err := s.workDir(root, path)
	if err != nil {
		return err
	}

	return unsupportedOr(s.places.Shell(dir))
}

// OpenTerminalInApp opent een gewone shell in path ("" is de root), in een terminal in de app zelf: is dat een bestand, dan
// in zijn map.
func (s *BrowseService) OpenTerminalInApp(_ context.Context, root, path string) (Terminal, error) {
	if s.places.Terminals == nil {
		return Terminal{}, &Error{Code: CodeUnsupported, Detail: "terminals are only possible in the desktop app"}
	}

	dir, err := s.workDir(root, path)
	if err != nil {
		return Terminal{}, err
	}

	return s.places.Terminals.startShell(dir, "Terminal")
}

// workDir is de map op schijf van path: path zelf als dat een map is, anders de map van het bestand.
func (s *BrowseService) workDir(root, path string) (string, error) {
	file, isDir, err := s.workPlace(root, path)
	if err != nil {
		return "", err
	}
	if isDir {
		return file, nil
	}

	return filepath.Dir(file), nil
}

// workPlace is het pad op schijf van path ("" is de root) en of het een map is; het moet bestaan.
func (s *BrowseService) workPlace(root, path string) (string, bool, error) {
	if path == "" {
		if err := s.workspace.require(root); err != nil {
			return "", false, err
		}

		return filepath.Clean(root), true, nil
	}

	return s.workItem(root, path)
}

// workItem is het pad op schijf van path in de werkmap van root, en of het een map is. Het moet bestaan, binnen de root
// liggen (ook na symlinks in de mappen erboven) en niet in .git.
func (s *BrowseService) workItem(root, path string) (string, bool, error) {
	if err := s.workspace.require(root); err != nil {
		return "", false, err
	}
	if err := validPath(path); err != nil {
		return "", false, err
	}
	if err := plainWorkPath(path, runtime.GOOS == "windows"); err != nil {
		return "", false, err
	}

	file := filepath.Join(root, filepath.FromSlash(path))
	// Lstat: een symlink is het item zelf, niet waar hij heen wijst.
	info, err := os.Lstat(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, &Error{Code: CodeNotFound, Detail: path}
	}
	if err != nil {
		return "", false, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	if !withinRoot(root, filepath.Dir(file)) {
		return "", false, invalidArgument("invalid path: " + path)
	}
	if isGitDir(root, file) {
		return "", false, errGitFolder()
	}

	return file, info.IsDir(), nil
}

func errGitFolder() error {
	return invalidArgument("the .git folder is not part of the working tree")
}

// plainWorkPath weigert omwegen: een pad met ".", ".." of een schuine streep te veel, een pad door een .git-map, en op
// Windows een naam die daar een andere naam is.
func plainWorkPath(file string, windows bool) error {
	slashed := filepath.ToSlash(file)
	if slashed == "." || path.Clean(slashed) != slashed {
		return invalidArgument("invalid path: " + file)
	}
	for _, name := range strings.Split(slashed, "/") {
		if strings.EqualFold(name, ".git") {
			return errGitFolder()
		}
		if windows && trimmedByWindows(name) {
			return invalidArgument("invalid path: " + file)
		}
	}

	return nil
}

// trimmedByWindows zegt of Windows van name een andere naam maakt: punten en spaties achteraan vallen weg.
func trimmedByWindows(name string) bool {
	return strings.TrimRight(name, ". ") != name
}

// isGitDir zegt of file de .git van root is of erin ligt, onder welke naam ook: Windows kent ook de korte naam GIT~1.
func isGitDir(root, file string) bool {
	gitDir, err := os.Lstat(filepath.Join(root, ".git"))
	if err != nil {
		return false
	}
	for current := file; current != filepath.Dir(current); current = filepath.Dir(current) {
		if info, err := os.Lstat(current); err == nil && os.SameFile(info, gitDir) {
			return true
		}
	}

	return false
}

// withinRoot zegt of dir, na het volgen van symlinks, binnen root ligt.
func withinRoot(root, dir string) bool {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}

	rel, err := filepath.Rel(realRoot, realDir)

	// IsLocal(".") is waar: de map is de root zelf.
	return err == nil && filepath.IsLocal(rel)
}

// unsupportedOr vertaalt een fout van de desktop naar een fout voor de frontend.
func unsupportedOr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errors.ErrUnsupported):
		return &Error{Code: CodeUnsupported, Detail: err.Error()}
	default:
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
}
