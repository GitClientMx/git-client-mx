package services

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"git-client-mx/internal/git"
)

// DefaultInitialBranch is de eerste branch van een nieuwe repository als init.defaultBranch niet
// ingesteld is.
const DefaultInitialBranch = "main"

// removeTimeout is hoe lang de app blijft proberen op te ruimen na een mislukte of afgebroken
// clone. Afbreken stopt git zelf, maar niet meteen wat git startte (zoals index-pack); op Windows
// kan een bestand dat zo'n proces nog openhoudt niet weg.
const removeTimeout = 10 * time.Second

// forbiddenNameChars mogen niet in de naam van een nieuwe map: Windows staat ze niet toe. Ze gelden
// op elk platform, zodat een naam overal hetzelfde betekent.
const forbiddenNameChars = `/\:*?"<>|`

// CloneService maakt nieuwe repositories: een kloon van een remote, of een lege met git init. Hij
// werkt buiten de open repositories (Workspace), want de map is er nog niet; openen doet daarna
// RepositoryService.Open. De nieuwe map komt altijd direct in een bestaande map, en wat na een
// mislukte poging weg moet, is alleen wat de app zelf maakte.
type CloneService struct {
	git      *git.Runner
	notifier Notifier
	// versionOK zegt of deze git veilig submodules kloont (git.Version.SafeForSubmoduleClone); de tests met een oudere
	// git in WSL zetten hem.
	versionOK func(git.Version) bool

	mu sync.Mutex
	// busy zijn de mappen waarin nu een clone of init loopt.
	busy map[string]bool
}

// NewCloneService maakt een CloneService. notifier mag nil zijn; dan is er geen voortgang.
func NewCloneService(runner *git.Runner, notifier Notifier) *CloneService {
	return &CloneService{git: runner, notifier: notifierOrSilent(notifier), versionOK: git.Version.SafeForSubmoduleClone, busy: map[string]bool{}}
}

// Clone kloont url naar de nieuwe map name in parent en geeft het pad van die map. url mag elk
// adres zijn dat git kent: HTTPS, ssh://, git@host:pad of een lokaal pad. De voortgang komt als
// SyncProgress met operatie clone en de nieuwe map als Root; annuleren (via de context) stopt git.
// Aanmelden gaat zoals bij fetch, via de credential helpers en askpass. Met submodules haalt git
// ook de submodules op (--recurse-submodules), nooit met ext:: (zie git.Runner.Clone).
//
// Bestaat de map al en is hij niet leeg, dan is de fout destination_exists. Mislukt de clone of
// wordt hij afgebroken, dan haalt de app weg wat hij maakte: de map, of (als die er leeg al was)
// wat erin kwam.
func (s *CloneService) Clone(ctx context.Context, url, parent, name string, submodules bool) (string, error) {
	return s.CloneWith(ctx, url, parent, name, CloneOptions{Submodules: submodules})
}

// CloneOptions zijn de keuzes bij het klonen van een grote repository.
type CloneOptions struct {
	// Submodules haalt ook de submodules op.
	Submodules bool `json:"submodules"`
	// Blobless haalt de inhoud van bestanden pas op als git ze nodig heeft (een partial clone,
	// --filter=blob:none): sneller en kleiner, maar later heeft git de server nodig voor een uitcheck, een diff
	// of een blame.
	Blobless bool `json:"blobless"`
	// Depth haalt alleen de laatste Depth commits op, van één branch (een shallow clone); 0 is alles.
	Depth int `json:"depth"`
}

// CloneWith is Clone met de keuzes uit options: een partial clone, een shallow clone, of allebei. Een diepte
// buiten 0 tot en met git.MaxCloneDepth is een ongeldig argument.
func (s *CloneService) CloneWith(ctx context.Context, url, parent, name string, options CloneOptions) (string, error) {
	if options.Depth < 0 || options.Depth > git.MaxCloneDepth {
		return "", invalidArgument("give a depth from 1 to " + strconv.Itoa(git.MaxCloneDepth) + ", or 0 for the whole history")
	}

	url = strings.TrimSpace(url)
	if err := validCloneURL(url); err != nil {
		return "", err
	}
	dest, err := destination(parent, name)
	if err != nil {
		return "", err
	}

	release, err := s.claim(dest)
	if err != nil {
		return "", err
	}
	defer release()

	if options.Submodules {
		if err := s.requireSafeGit(ctx); err != nil {
			return "", err
		}
	}

	created, err := emptyDestination(dest)
	if err != nil {
		return "", err
	}

	opts := git.CloneOptions{Submodules: options.Submodules, Blobless: options.Blobless, Depth: options.Depth}
	if err := s.git.CloneWith(ctx, url, dest, opts, s.progress(dest)); err != nil {
		return "", withCleanup(toError(err), dest, func() error { return removeAttempt(dest, created) })
	}

	return dest, nil
}

// requireSafeGit weigert een kloon met submodules met een git die daar niet veilig voor is. Zonder submodules is er niets aan de hand.
func (s *CloneService) requireSafeGit(ctx context.Context) error {
	version, err := s.git.Version(ctx)
	if err != nil {
		return toError(err)
	}
	if !s.versionOK(version) {
		// Een distro-git (Ubuntu 24.04: 2.43.0) kan de fix hebben onder een ouder nummer; dat is aan `git version` niet te
		// zien. "Update git" alleen helpt daar niet, dus de melding noemt het en geeft de weg eromheen.
		return &Error{Code: CodeUnsupported, Detail: "going by its version number, git " + version.Raw + " is too old to clone submodules safely " +
			"(CVE-2024-32002, CVE-2025-48384). Update git. A git from a Linux distribution can have the fix under an older number, which the app " +
			"cannot see: then clone without submodules and run `git submodule update --init` after you checked .gitmodules"}
	}

	return nil
}

// Init maakt een repository in de map name in parent, met branch als eerste branch (leeg is
// DefaultBranch), en geeft het pad. Bestaat de map nog niet, dan maakt de app hem; een bestaande map
// mag, met de bestanden die erin staan, zolang het nog geen repository is (already_repository).
func (s *CloneService) Init(ctx context.Context, parent, name, branch string) (string, error) {
	return s.InitWith(ctx, parent, name, branch, StarterFiles{})
}

// InitWith is Init met een .gitignore en een licentie uit de sjablonen van de app (StarterTemplates).
// De bestanden worden gemaakt, niet gecommit; een bestand dat al in de map staat, blijft zoals het is.
func (s *CloneService) InitWith(ctx context.Context, parent, name, branch string, files StarterFiles) (string, error) {
	dest, err := destination(parent, name)
	if err != nil {
		return "", err
	}

	starter, err := starterOutput(files)
	if err != nil {
		return "", err
	}

	if branch == "" {
		if branch, err = s.DefaultBranch(ctx); err != nil {
			return "", err
		}
	}
	if _, err := s.git.CheckBranchName(ctx, filepath.Clean(parent), branch); err != nil {
		return "", toError(err)
	}

	release, err := s.claim(dest)
	if err != nil {
		return "", err
	}
	defer release()

	created, err := initDestination(dest)
	if err != nil {
		return "", err
	}

	if err := s.git.Init(ctx, dest, branch); err != nil {
		// In een bestaande map alleen de .git die git maakte; die was er nog niet.
		leftover := filepath.Join(dest, ".git")
		if created {
			leftover = dest
		}

		return "", withCleanup(toError(err), leftover, func() error { return removeWithRetry(func() error { return os.RemoveAll(leftover) }) })
	}
	if _, err := writeStarterFiles(dest, starter); err != nil {
		// De repository is er; alleen de sjablonen niet. Dat is een fout, geen reden om hem weg te halen.
		return dest, toError(err)
	}

	return dest, nil
}

// DefaultBranch geeft de eerste branch voor een nieuwe repository: init.defaultBranch uit de
// globale of systeemconfig, of anders main.
func (s *CloneService) DefaultBranch(ctx context.Context) (string, error) {
	branch, err := s.git.GlobalConfig(ctx, "init.defaultBranch")
	if err != nil {
		return "", toError(err)
	}
	if branch == "" {
		return DefaultInitialBranch, nil
	}

	return branch, nil
}

// claim zorgt dat er per map maar één clone of init tegelijk loopt. Release met de teruggegeven
// functie.
func (s *CloneService) claim(dest string) (func(), error) {
	key := dest
	// Op Windows (en macOS) is "Repo" dezelfde map als "repo".
	if runtime.GOOS != "linux" {
		key = strings.ToLower(key)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.busy[key] {
		return nil, &Error{Code: CodeBusy, Detail: dest}
	}
	s.busy[key] = true

	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.busy, key)
	}, nil
}

func (s *CloneService) progress(dest string) func(git.Progress) {
	return progressEvents(s.notifier, dest, SyncClone)
}

// validCloneURL weigert wat git als optie zou kunnen lezen, of wat geen adres kan zijn. Clone geeft
// de URL ook nog na "--" mee.
func validCloneURL(url string) error {
	switch {
	case url == "":
		return invalidArgument("no address to clone")
	case strings.HasPrefix(url, "-"):
		return invalidArgument(`an address cannot start with "-"`)
	case strings.IndexFunc(url, unicode.IsControl) >= 0:
		return invalidArgument("an address cannot contain control characters")
	case errors.Is(git.CheckSubmoduleURL(url), git.ErrDashHost):
		// git ≥ 2.17.1 weigert dit zelf; de app wacht daar niet op.
		return invalidArgument(`the host of an address cannot start with "-"`)
	}

	return nil
}

// destination geeft de map name in parent. parent moet een bestaande map zijn met een absoluut pad
// (de frontend is geen vertrouwde partij), en name één geldige mapnaam: zo komt de nieuwe map altijd
// direct in parent, en kan opruimen nooit buiten die ene map komen.
func destination(parent, name string) (string, error) {
	if parent == "" || !filepath.IsAbs(parent) {
		return "", invalidArgument("the location must be an absolute path")
	}
	if err := validFolderName(name); err != nil {
		return "", err
	}

	parent = filepath.Clean(parent)
	info, err := os.Stat(parent)
	if err != nil {
		return "", toError(err)
	}
	if !info.IsDir() {
		return "", &Error{Code: CodeNotFound, Detail: parent + " is not a folder"}
	}

	return filepath.Join(parent, name), nil
}

// validFolderName controleert de naam van een nieuwe map: één deel van een pad, zonder tekens die
// Windows niet toestaat, en zonder spatie of punt aan het eind (die laat Windows stil weg).
func validFolderName(name string) error {
	if name == "" || name == "." || name == ".." ||
		strings.TrimSpace(name) != name || strings.HasSuffix(name, ".") ||
		strings.ContainsAny(name, forbiddenNameChars) ||
		strings.IndexFunc(name, unicode.IsControl) >= 0 ||
		// Op Windows ook apparaatnamen zoals NUL en CON.
		!filepath.IsLocal(name) {
		return &Error{Code: CodeInvalidFolderName, Detail: name}
	}

	return nil
}

// emptyDestination maakt dest klaar voor een clone: de app maakt de map, of hij bestaat al en is
// leeg. created zegt of de app hem maakte; alleen dan mag hij na een mislukte clone helemaal weg.
func emptyDestination(dest string) (created bool, err error) {
	created, err = makeDestination(dest)
	if created || err != nil {
		return created, err
	}

	empty, err := isEmptyDir(dest)
	if err != nil {
		return false, toError(err)
	}
	if !empty {
		return false, &Error{Code: CodeDestinationExists, Detail: dest}
	}

	return false, nil
}

// initDestination maakt dest klaar voor git init: de app maakt de map, of het is een bestaande map
// (met of zonder bestanden) die nog geen repository is.
func initDestination(dest string) (created bool, err error) {
	created, err = makeDestination(dest)
	if created || err != nil {
		return created, err
	}

	_, err = os.Lstat(filepath.Join(dest, ".git"))
	switch {
	case err == nil:
		return false, &Error{Code: CodeAlreadyRepository, Detail: dest}
	case !errors.Is(err, fs.ErrNotExist):
		return false, toError(err)
	}

	return false, nil
}

// makeDestination maakt de map dest; created is onwaar als hij er al was, als map. Mkdir vóór
// kijken: slaagt het, dan maakte de app hem echt zelf. Een bestand, of een link naar een map
// elders, is geen plek voor een nieuwe repository.
func makeDestination(dest string) (created bool, err error) {
	err = os.Mkdir(dest, 0o755)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return false, toError(err)
	}

	info, err := os.Lstat(dest)
	if err != nil {
		return false, toError(err)
	}
	if !info.IsDir() {
		return false, &Error{Code: CodeDestinationExists, Detail: dest}
	}

	return false, nil
}

func isEmptyDir(dir string) (bool, error) {
	f, err := os.Open(dir)
	if err != nil {
		return false, err
	}
	defer f.Close() //nolint:errcheck // Alleen gelezen.

	_, err = f.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return true, nil
	}

	return false, err
}

// removeAttempt haalt weg wat een mislukte of afgebroken clone achterliet: de hele map als de app
// hem maakte, en anders alleen wat erin kwam (hij was leeg).
func removeAttempt(dest string, created bool) error {
	return removeWithRetry(func() error {
		if created {
			return os.RemoveAll(dest)
		}

		entries, err := os.ReadDir(dest)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}

		var errs []error
		for _, entry := range entries {
			errs = append(errs, os.RemoveAll(filepath.Join(dest, entry.Name())))
		}

		return errors.Join(errs...)
	})
}

// removeWithRetry probeert remove opnieuw tot hij lukt of removeTimeout om is.
func removeWithRetry(remove func() error) error {
	deadline := time.Now().Add(removeTimeout)
	for {
		err := remove()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// withCleanup ruimt op na een mislukte clone of init. Lukt dat niet, dan zegt de fout welke map er
// nog staat; de oorspronkelijke code blijft.
func withCleanup(err error, path string, cleanup func() error) error {
	cleanupErr := cleanup()
	if cleanupErr == nil {
		return err
	}

	slog.Warn("clean up after clone or init", "path", path, "error", cleanupErr)
	var serviceErr *Error
	if errors.As(err, &serviceErr) {
		detail := strings.TrimSpace(serviceErr.Detail + "\n\nThe app could not remove " + path + ": " + cleanupErr.Error())

		return &Error{Code: serviceErr.Code, Detail: detail, Remote: serviceErr.Remote}
	}

	return err
}
