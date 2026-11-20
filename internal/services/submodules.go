package services

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// CodeUnsafeURL betekent: een submodule heeft een adres met een protocol dat de app niet toestaat,
// zoals ext::. Detail noemt de submodule en waarom.
const CodeUnsafeURL = "unsafe_url"

// SubmoduleState is hoe een submodule erbij staat; zie git.SubmoduleState.
type SubmoduleState string

// De toestanden van een submodule.
const (
	SubmoduleUninitialized SubmoduleState = "uninitialized"
	SubmoduleClean         SubmoduleState = "clean"
	SubmoduleDifferent     SubmoduleState = "different"
	SubmoduleModified      SubmoduleState = "modified"
	SubmoduleConflict      SubmoduleState = "conflict"
	SubmoduleMissing       SubmoduleState = "missing"
)

// Submodule is één submodule, op het eerste niveau of dieper.
type Submodule struct {
	Name string `json:"name"`
	// Path is relatief aan de root van de geopende repository, met / als scheidingsteken; bij een
	// geneste submodule met het pad van zijn bovenliggende submodule ervoor ("libs/a/inner").
	Path string `json:"path"`
	// Parent is het pad van de submodule waar deze in zit; leeg op het eerste niveau. Depth is hoe
	// diep: 0 op het eerste niveau.
	Parent string `json:"parent"`
	Depth  int    `json:"depth"`
	// Root is het volledige pad van de submodule, om hem als eigen repository te openen.
	Root string `json:"root"`
	// URL is het adres zonder wachtwoord of token.
	URL string `json:"url"`
	// GitmodulesURL is het adres in .gitmodules als dat afwijkt van URL (dat uit de config): sync
	// zet het over. Zonder wachtwoord of token; leeg als er geen verschil is.
	GitmodulesURL string `json:"gitmodulesUrl"`
	Branch        string `json:"branch"`
	// Recorded is de commit die de repository vastlegt (in de index); Current die er staat.
	Recorded string         `json:"recorded"`
	Current  string         `json:"current"`
	State    SubmoduleState `json:"state"`
	// Modified: eigen wijzigingen in gevolgde bestanden; Untracked: nieuwe bestanden.
	Modified  bool `json:"modified"`
	Untracked bool `json:"untracked"`
	// Nested: de submodule heeft zelf submodules (een eigen .gitmodules). Is hij uitgecheckt, dan
	// staan ze erna in de lijst, tot MaxSubmoduleDepth niveaus diep.
	Nested bool `json:"nested"`
	// UnsafeURL zegt waarom de app dit adres niet ophaalt (zoals ext::); leeg als het goed is.
	UnsafeURL string `json:"unsafeUrl"`
}

// SubmoduleService toont de submodules van een repository en haalt ze op.
type SubmoduleService struct {
	workspace *Workspace
	notifier  Notifier
}

// NewSubmoduleService maakt een SubmoduleService. notifier mag nil zijn; dan is er geen voortgang.
func NewSubmoduleService(workspace *Workspace, notifier Notifier) *SubmoduleService {
	return &SubmoduleService{workspace: workspace, notifier: notifier}
}

const (
	// MaxSubmoduleDepth is hoeveel niveaus diep de app submodules in submodules toont.
	MaxSubmoduleDepth = 4
	// MaxSubmodules is het grootste aantal submodules dat List geeft; daarboven houdt de app op met
	// zoeken, zodat een repository vol submodules de lijst niet eindeloos maakt.
	MaxSubmodules = 200
)

// submoduleEntry is een submodule in de boom, met waar hij in zit.
type submoduleEntry struct {
	git.Submodule
	// full is het pad vanaf de root van de geopende repository; Path (van git.Submodule) is dat
	// binnen de repository waar hij in staat.
	full string
	// parent is het pad van de submodule waar deze in zit; leeg op het eerste niveau.
	parent string
	depth  int
	// ownerDir is de map van de repository waar hij in staat (root, of een submodule).
	ownerDir string
}

// tree geeft de submodules van root en wat daaronder staat, platgeslagen met elke submodule vóór
// zijn eigen submodules. Alleen wat uitgecheckt is wordt doorzocht: wat daarin staat, weet git pas
// na Initialize. Hoogstens MaxSubmoduleDepth niveaus en MaxSubmodules submodules.
func (s *SubmoduleService) tree(ctx context.Context, root string) ([]submoduleEntry, error) {
	var entries []submoduleEntry

	var walk func(ownerDir, parent string, depth int) error
	walk = func(ownerDir, parent string, depth int) error {
		modules, err := s.workspace.git.Submodules(ctx, ownerDir)
		if err != nil {
			return err
		}

		for _, m := range modules {
			if len(entries) >= MaxSubmodules {
				return nil
			}

			full := m.Path
			if parent != "" {
				full = parent + "/" + m.Path
			}
			entries = append(entries, submoduleEntry{Submodule: m, full: full, parent: parent, depth: depth, ownerDir: ownerDir})

			if m.Nested && depth+1 < MaxSubmoduleDepth {
				if err := walk(filepath.Join(ownerDir, filepath.FromSlash(m.Path)), full, depth+1); err != nil {
					return err
				}
			}
		}

		return nil
	}

	if err := walk(root, "", 0); err != nil {
		return nil, err
	}

	return entries, nil
}

// List geeft de submodules van root, en wat daaronder staat, op pad: met de vastgelegde en de echte
// commit en de toestand. Een geneste submodule staat na zijn bovenliggende, met zijn pad vanaf root
// en Parent en Depth. Zonder .gitmodules is de lijst leeg (en draait git niet).
func (s *SubmoduleService) List(ctx context.Context, root string) ([]Submodule, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	entries, err := s.tree(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	list := make([]Submodule, 0, len(entries))
	for _, e := range entries {
		m := e.Submodule
		module := Submodule{
			Name:          m.Name,
			Path:          e.full,
			Parent:        e.parent,
			Depth:         e.depth,
			Root:          filepath.Join(root, filepath.FromSlash(e.full)),
			URL:           git.StripCredentials(m.URL),
			GitmodulesURL: git.StripCredentials(m.GitmodulesURL),
			Branch:        m.Branch,
			Recorded:      m.Recorded,
			Current:       m.Current,
			State:         SubmoduleState(m.State),
			Modified:      m.Modified,
			Untracked:     m.Untracked,
			Nested:        m.Nested,
		}
		if err := git.CheckSubmoduleURL(m.URL); err != nil {
			module.UnsafeURL = unsafeReason(err)
		}
		list = append(list, module)
	}

	return list, nil
}

// Update haalt de submodules op paths op (allemaal als paths leeg is), initialiseert ze zo nodig
// en zet ze op de vastgelegde commit (`git submodule update --init`). Een pad mag ook een geneste
// submodule zijn ("libs/a/inner"): die komt in de lijst als zijn bovenliggende uitgecheckt is, en
// wordt bijgewerkt vanuit de bovenliggende. Zonder paden gaat de app niveau voor niveau: eerst het
// eerste niveau, en wat er dan in staat, tot MaxSubmoduleDepth. Een submodule met eigen
// wijzigingen die in de weg zitten, laat git staan (local_changes). De voortgang komt als
// SyncProgress met operatie submodules; annuleren (via de context) stopt git, en aanmelden gaat
// zoals bij fetch.
//
// Vooraf controleert de app elk adres: met ext:: of een ander protocol dat een commando kan
// starten, is de fout unsafe_url en draait git niet.
func (s *SubmoduleService) Update(ctx context.Context, root string, paths []string) error {
	for _, p := range paths {
		if err := validPath(p); err != nil {
			return err
		}
	}
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if len(paths) > 0 {
		entries, err := s.tree(ctx, root)
		if err != nil {
			return toError(err)
		}
		targets, err := entriesAt(entries, paths)
		if err != nil {
			return err
		}

		return s.updateEntries(ctx, root, targets)
	}

	// Alles: niveau voor niveau, want wat in een submodule staat, weet git pas na zijn Initialize.
	for depth := 0; depth < MaxSubmoduleDepth; depth++ {
		entries, err := s.tree(ctx, root)
		if err != nil {
			return toError(err)
		}
		level := slices.DeleteFunc(slices.Clone(entries), func(e submoduleEntry) bool { return e.depth != depth })
		if len(level) == 0 {
			break
		}
		if err := s.updateEntries(ctx, root, level); err != nil {
			return err
		}
	}

	return nil
}

// entriesAt zoekt de submodules op paths in entries; een pad dat er niet in staat, is not_found.
func entriesAt(entries []submoduleEntry, paths []string) ([]submoduleEntry, error) {
	var targets []submoduleEntry
	for _, p := range paths {
		i := slices.IndexFunc(entries, func(e submoduleEntry) bool { return e.full == p })
		if i < 0 {
			return nil, &Error{Code: CodeNotFound, Detail: p + " is not a submodule"}
		}
		targets = append(targets, entries[i])
	}

	return targets, nil
}

// byOwner verdeelt de submodules over de repository waar ze in staan: git werkt ze vanuit die
// repository bij, met hun pad daarin. De volgorde is die van targets.
func byOwner(targets []submoduleEntry) (owners []string, paths map[string][]string) {
	paths = map[string][]string{}
	for _, e := range targets {
		if _, ok := paths[e.ownerDir]; !ok {
			owners = append(owners, e.ownerDir)
		}
		paths[e.ownerDir] = append(paths[e.ownerDir], e.Path)
	}

	return owners, paths
}

// updateEntries controleert de adressen van targets en werkt ze bij, per bovenliggende repository.
func (s *SubmoduleService) updateEntries(ctx context.Context, root string, targets []submoduleEntry) error {
	for _, e := range targets {
		if err := git.CheckSubmoduleURL(e.URL); err != nil {
			return &Error{Code: CodeUnsafeURL, Detail: e.full + ": " + unsafeReason(err)}
		}
	}

	owners, paths := byOwner(targets)
	for _, owner := range owners {
		if err := s.workspace.git.UpdateSubmodules(ctx, owner, paths[owner], s.progress(root)); err != nil {
			return toError(err)
		}
	}

	return nil
}

// Sync zet het adres van de submodules op paths (allemaal als paths leeg is, ook de geneste) uit
// .gitmodules in de config en in de remote van de submodule (`git submodule sync`), voor als iemand
// het adres in .gitmodules wijzigde. Het gaat niet over het netwerk en haalt niets op: daarna werkt
// Update met het nieuwe adres. Dat adres gaat door dezelfde controle als bij Update: met ext:: of
// een ander gevaarlijk protocol is de fout unsafe_url en draait git niet.
func (s *SubmoduleService) Sync(ctx context.Context, root string, paths []string) error {
	for _, p := range paths {
		if err := validPath(p); err != nil {
			return err
		}
	}
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	entries, err := s.tree(ctx, root)
	if err != nil {
		return toError(err)
	}
	targets := entries
	if len(paths) > 0 {
		if targets, err = entriesAt(entries, paths); err != nil {
			return err
		}
	}

	for _, e := range targets {
		// Sync neemt het adres uit .gitmodules over, ook als dat gevaarlijk is.
		if err := git.CheckSubmoduleURL(cmp.Or(e.GitmodulesURL, e.URL)); err != nil {
			return &Error{Code: CodeUnsafeURL, Detail: e.full + ": " + unsafeReason(err)}
		}
	}

	owners, ownerPaths := byOwner(targets)
	for _, owner := range owners {
		if err := s.workspace.git.SyncSubmodules(ctx, owner, ownerPaths[owner]); err != nil {
			return toError(err)
		}
	}

	return nil
}

// SubmoduleRangeLimit is het aantal commits dat Range per kant teruggeeft.
const SubmoduleRangeLimit = 50

// SubmoduleRange zijn de commits tussen twee commits van een submodule: wat de ene commit meer
// heeft dan de andere. Added zit in newCommit en niet in oldCommit, Removed andersom. Bij een
// gewone stap vooruit is Removed leeg, bij een stap terug Added, en bij uiteengelopen commits
// zijn ze allebei gevuld. AddedMore en RemovedMore: er zijn er meer dan SubmoduleRangeLimit.
// Missing: de submodule is niet uitgecheckt, of een van de commits is er niet (nog niet opgehaald).
type SubmoduleRange struct {
	Missing     bool       `json:"missing"`
	Added       []LogEntry `json:"added"`
	AddedMore   bool       `json:"addedMore"`
	Removed     []LogEntry `json:"removed"`
	RemovedMore bool       `json:"removedMore"`
}

// Range geeft de commits tussen oldCommit en newCommit in de submodule op path (`oldCommit..newCommit` en omgekeerd), de
// nieuwste eerst, voor de diff van een gewijzigde submodule. Het leest alleen: git draait in de
// werkmap van de submodule en haalt niets op. Is de submodule niet uitgecheckt, of kent hij een van
// de commits niet, dan is Missing gezet en zijn de lijsten leeg. Een pad dat geen submodule van root
// is, is not_found.
func (s *SubmoduleService) Range(ctx context.Context, root, path, oldCommit, newCommit string) (SubmoduleRange, error) {
	if err := s.workspace.require(root); err != nil {
		return SubmoduleRange{}, err
	}
	if err := validPath(path); err != nil {
		return SubmoduleRange{}, err
	}
	if !git.ValidHash(oldCommit) || !git.ValidHash(newCommit) {
		return SubmoduleRange{}, invalidArgument("old and new must be commit hashes")
	}

	entries, err := s.tree(ctx, root)
	if err != nil {
		return SubmoduleRange{}, toError(err)
	}
	if !slices.ContainsFunc(entries, func(e submoduleEntry) bool { return e.full == path }) {
		return SubmoduleRange{}, &Error{Code: CodeNotFound, Detail: path + " is not a submodule"}
	}

	result := SubmoduleRange{Added: []LogEntry{}, Removed: []LogEntry{}}
	dir := filepath.Join(root, filepath.FromSlash(path))
	if !git.Populated(dir) || !s.workspace.git.CommitExists(ctx, dir, oldCommit) || !s.workspace.git.CommitExists(ctx, dir, newCommit) {
		result.Missing = true

		return result, nil
	}

	if result.Added, result.AddedMore, err = s.rangeEntries(ctx, dir, oldCommit, newCommit); err != nil {
		return SubmoduleRange{}, err
	}
	if result.Removed, result.RemovedMore, err = s.rangeEntries(ctx, dir, newCommit, oldCommit); err != nil {
		return SubmoduleRange{}, err
	}

	return result, nil
}

// rangeEntries geeft de commits van from..to in dir, hoogstens SubmoduleRangeLimit, en of er meer waren.
func (s *SubmoduleService) rangeEntries(ctx context.Context, dir, from, to string) ([]LogEntry, bool, error) {
	// Eén extra, om te weten of er meer zijn.
	commits, err := s.workspace.git.RangeLog(ctx, dir, from, to, 0, SubmoduleRangeLimit+1)
	if err != nil {
		return nil, false, toError(err)
	}

	entries := make([]LogEntry, 0, min(len(commits), SubmoduleRangeLimit))
	for _, c := range commits[:min(len(commits), SubmoduleRangeLimit)] {
		entries = append(entries, toLogEntry(c))
	}

	return entries, len(commits) > SubmoduleRangeLimit, nil
}

func (s *SubmoduleService) progress(root string) func(git.Progress) {
	if s.notifier == nil {
		return nil
	}

	return func(p git.Progress) {
		s.notifier.Emit(EventSyncProgress, SyncProgress{Root: root, Operation: SyncSubmodules, Phase: p.Phase, Percent: p.Percent, Text: p.Text})
	}
}

// unsafeReason is de reden achter git.ErrUnsafeURL, zonder het voorvoegsel.
func unsafeReason(err error) string {
	if !errors.Is(err, git.ErrUnsafeURL) {
		return err.Error()
	}

	if reason, ok := strings.CutPrefix(err.Error(), git.ErrUnsafeURL.Error()+": "); ok {
		return "the address has " + reason
	}

	return err.Error()
}

// LFSStatus is of de repository Git LFS gebruikt, en of git-lfs er is.
type LFSStatus struct {
	// Used: een .gitattributes zet bestanden op filter=lfs.
	Used bool `json:"used"`
	// Installed: `git lfs version` werkt; Version is wat het zegt.
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
}

// LFSService zegt of een repository Git LFS gebruikt en of git-lfs geïnstalleerd is.
type LFSService struct {
	workspace *Workspace
}

// NewLFSService maakt een LFSService.
func NewLFSService(workspace *Workspace) *LFSService {
	return &LFSService{workspace: workspace}
}

// Status zegt of root Git LFS gebruikt en of git-lfs er is. Zonder git-lfs ziet de gebruiker in
// de werkmap de pointers in plaats van de bestanden; de diff toont ze wel als LFS-object.
func (s *LFSService) Status(ctx context.Context, root string) (LFSStatus, error) {
	if err := s.workspace.require(root); err != nil {
		return LFSStatus{}, err
	}

	return lfsStatus(ctx, s.workspace.git, root)
}

func lfsStatus(ctx context.Context, runner *git.Runner, root string) (LFSStatus, error) {
	used, err := runner.UsesLFS(ctx, root)
	if err != nil {
		return LFSStatus{}, toError(err)
	}
	version, err := runner.LFSVersion(ctx, root)
	if err != nil {
		return LFSStatus{}, toError(err)
	}

	return LFSStatus{Used: used, Installed: version != "", Version: version}, nil
}
