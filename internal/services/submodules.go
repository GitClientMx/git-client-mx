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

// Submodule is één submodule op het eerste niveau.
type Submodule struct {
	Name string `json:"name"`
	// Path is relatief aan de root, met / als scheidingsteken.
	Path string `json:"path"`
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
	// Nested: de submodule heeft zelf submodules; die toont de app als je hem als tab opent.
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

// List geeft de submodules van root op het eerste niveau, op pad: met de vastgelegde en de echte
// commit en de toestand. Zonder .gitmodules is de lijst leeg (en draait git niet).
func (s *SubmoduleService) List(ctx context.Context, root string) ([]Submodule, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	modules, err := s.workspace.git.Submodules(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	list := make([]Submodule, 0, len(modules))
	for _, m := range modules {
		module := Submodule{
			Name:          m.Name,
			Path:          m.Path,
			Root:          filepath.Join(root, filepath.FromSlash(m.Path)),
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
// en zet ze op de vastgelegde commit (`git submodule update --init`). Een submodule met eigen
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

	modules, err := s.workspace.git.Submodules(ctx, root)
	if err != nil {
		return toError(err)
	}

	targets := modules
	if len(paths) > 0 {
		targets = nil
		for _, p := range paths {
			i := slices.IndexFunc(modules, func(m git.Submodule) bool { return m.Path == p })
			if i < 0 {
				return &Error{Code: CodeNotFound, Detail: p + " is not a submodule"}
			}
			targets = append(targets, modules[i])
		}
	}
	for _, m := range targets {
		if err := git.CheckSubmoduleURL(m.URL); err != nil {
			return &Error{Code: CodeUnsafeURL, Detail: m.Path + ": " + unsafeReason(err)}
		}
	}

	return toError(s.workspace.git.UpdateSubmodules(ctx, root, paths, s.progress(root)))
}

// Sync zet het adres van de submodules op paths (allemaal als paths leeg is) uit .gitmodules in de
// config en in de remote van de submodule (`git submodule sync`), voor als iemand het adres in
// .gitmodules wijzigde. Het gaat niet over het netwerk en haalt niets op: daarna werkt Update met
// het nieuwe adres. Dat adres gaat door dezelfde controle als bij Update: met ext:: of een ander
// gevaarlijk protocol is de fout unsafe_url en draait git niet.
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

	modules, err := s.workspace.git.Submodules(ctx, root)
	if err != nil {
		return toError(err)
	}

	for _, p := range paths {
		if !slices.ContainsFunc(modules, func(m git.Submodule) bool { return m.Path == p }) {
			return &Error{Code: CodeNotFound, Detail: p + " is not a submodule"}
		}
	}
	for _, m := range modules {
		if len(paths) > 0 && !slices.Contains(paths, m.Path) {
			continue
		}
		// Sync neemt het adres uit .gitmodules over, ook als dat gevaarlijk is.
		if err := git.CheckSubmoduleURL(cmp.Or(m.GitmodulesURL, m.URL)); err != nil {
			return &Error{Code: CodeUnsafeURL, Detail: m.Path + ": " + unsafeReason(err)}
		}
	}

	return toError(s.workspace.git.SyncSubmodules(ctx, root, paths))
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

	modules, err := s.workspace.git.Submodules(ctx, root)
	if err != nil {
		return SubmoduleRange{}, toError(err)
	}
	if !slices.ContainsFunc(modules, func(m git.Submodule) bool { return m.Path == path }) {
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
