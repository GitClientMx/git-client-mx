package services

import (
	"context"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// Stash is een stel opgeborgen wijzigingen.
type Stash struct {
	// Index is n in stash@{n}: 0 is de nieuwste. Toepassen en weggooien geven hem mee, samen met
	// de hash: verschuift de lijst intussen, dan is de fout stale_stash.
	Index int       `json:"index"`
	Hash  string    `json:"hash"`
	Time  time.Time `json:"time"`
	// Branch is de branch waarop opgeborgen is; leeg als HEAD los stond.
	Branch string `json:"branch"`
	// Message is het eigen bericht, of bij een bericht van git de commit waarop het stond.
	Message string `json:"message"`
	// Auto zegt of git het bericht maakte.
	Auto bool `json:"auto"`
	// Untracked zegt of er niet-gevolgde bestanden in zitten.
	Untracked bool `json:"untracked"`
}

// StashFile is een bestand in een stash. Untracked: een niet-gevolgd bestand, dat nieuw terugkomt.
type StashFile struct {
	Path      string     `json:"path"`
	OrigPath  string     `json:"origPath"`
	Change    ChangeKind `json:"change"`
	Untracked bool       `json:"untracked"`
	// Lines zijn de regels erbij en eraf; nil bij een binair bestand, of als git ze niet kon tellen.
	Lines *LineCount `json:"lines"`
}

// maxStashMessage is de langste toegestane omschrijving van een stash.
const maxStashMessage = 500

// StashService bergt lokale wijzigingen op en zet ze terug (`git stash`).
type StashService struct {
	workspace *Workspace
}

// NewStashService maakt een StashService.
func NewStashService(workspace *Workspace) *StashService {
	return &StashService{workspace: workspace}
}

// List geeft de stashes, de nieuwste eerst.
func (s *StashService) List(ctx context.Context, root string) ([]Stash, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	stashes, err := s.workspace.git.Stashes(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	result := make([]Stash, 0, len(stashes))
	for _, st := range stashes {
		result = append(result, Stash{
			Index:     st.Index,
			Hash:      st.Hash,
			Time:      st.Time,
			Branch:    st.Branch,
			Message:   st.Message,
			Auto:      st.Auto,
			Untracked: st.Untracked,
		})
	}

	return result, nil
}

// Files geeft de bestanden in een stash: de wijzigingen ten opzichte van de commit waarop hij
// gemaakt is, en daarna de niet-gevolgde bestanden.
func (s *StashService) Files(ctx context.Context, root, hash string) ([]StashFile, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	runner := s.workspace.git
	head, untracked, err := runner.StashParents(ctx, root, hash)
	if err != nil {
		return nil, toError(err)
	}

	tracked, err := runner.CommitFiles(ctx, root, hash, []string{head})
	if err != nil {
		return nil, toError(err)
	}

	// Zonder telling (een fout van git) zijn er alleen geen staafjes.
	stats, _ := runner.CommitFileStats(ctx, root, hash, []string{head})

	files := make([]StashFile, 0, len(tracked))
	for _, f := range tracked {
		files = append(files, StashFile{Path: f.Path, OrigPath: f.OrigPath, Change: ChangeKind(f.Change), Lines: linesOf(stats, f.Path)})
	}

	if untracked != "" {
		extra, err := runner.CommitFiles(ctx, root, untracked, nil)
		if err != nil {
			return nil, toError(err)
		}
		extraStats, _ := runner.CommitFileStats(ctx, root, untracked, nil)
		for _, f := range extra {
			files = append(files, StashFile{Path: f.Path, Change: ChangeUntracked, Untracked: true, Lines: linesOf(extraStats, f.Path)})
		}
	}

	return files, nil
}

// Diff geeft de diff van één bestand in een stash; met untracked van een niet-gevolgd bestand, en
// met ignoreWhitespace zonder verschillen in witruimte.
func (s *StashService) Diff(ctx context.Context, root, hash, path, origPath string, untracked, ignoreWhitespace bool) (FileDiff, error) {
	if err := s.workspace.require(root); err != nil {
		return FileDiff{}, err
	}
	if err := validPath(path); err != nil {
		return FileDiff{}, err
	}
	if origPath != "" {
		if err := validPath(origPath); err != nil {
			return FileDiff{}, err
		}
	}

	runner := s.workspace.git
	head, untrackedCommit, err := runner.StashParents(ctx, root, hash)
	if err != nil {
		return FileDiff{}, toError(err)
	}

	var diff git.FileDiff
	if untracked {
		if untrackedCommit == "" {
			return FileDiff{}, &Error{Code: CodeNotFound, Detail: path}
		}
		diff, err = runner.CommitDiff(ctx, root, untrackedCommit, nil, path, "")
	} else {
		diff, err = runner.CommitDiffWith(ctx, root, hash, []string{head}, path, origPath, git.DiffOptions{IgnoreWhitespace: ignoreWhitespace})
	}
	if err != nil {
		return FileDiff{}, toError(err)
	}

	return toFileDiff(diff), nil
}

// Push bergt de lokale wijzigingen op (gestaged en niet gestaged), met untracked ook de
// niet-gevolgde bestanden, en geeft de nieuwe stash. Een leeg bericht laat git er een maken.
// Zonder wijzigingen is de fout nothing_to_stash.
func (s *StashService) Push(ctx context.Context, root, message string, untracked bool) (Stash, error) {
	message = strings.TrimSpace(message)
	if strings.ContainsRune(message, 0) || len(message) > maxStashMessage {
		return Stash{}, invalidArgument("invalid stash message")
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return Stash{}, err
	}
	defer release()

	hash, err := s.workspace.git.PushStash(ctx, root, message, untracked)
	if err != nil {
		return Stash{}, toError(err)
	}

	return s.pushed(ctx, root, hash)
}

// PushPaths bergt alleen de wijzigingen van paths op, gestaged en niet gestaged; een gekozen
// niet-gevolgd bestand gaat mee. De rest van de werkmap en de index blijft zoals hij is.
func (s *StashService) PushPaths(ctx context.Context, root, message string, paths []string) (Stash, error) {
	message = strings.TrimSpace(message)
	if strings.ContainsRune(message, 0) || len(message) > maxStashMessage {
		return Stash{}, invalidArgument("invalid stash message")
	}
	if err := validPaths(paths); err != nil {
		return Stash{}, err
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return Stash{}, err
	}
	defer release()

	hash, err := s.workspace.git.PushStashPaths(ctx, root, message, paths)
	if err != nil {
		return Stash{}, toError(err)
	}

	return s.pushed(ctx, root, hash)
}

// PushLines bergt alleen de gekozen ongestagede regels van path op; de index en de rest van de
// werkmap blijven staan. Bouwen de regels voort op gestagede wijzigingen, dan is de fout
// stash_needs_staged.
func (s *StashService) PushLines(ctx context.Context, root, message, path string, selection []LineSelection) (Stash, error) {
	message = strings.TrimSpace(message)
	if strings.ContainsRune(message, 0) || len(message) > maxStashMessage {
		return Stash{}, invalidArgument("invalid stash message")
	}
	if err := validPaths([]string{path}); err != nil {
		return Stash{}, err
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return Stash{}, err
	}
	defer release()

	status, err := s.workspace.git.Status(ctx, root)
	if err != nil {
		return Stash{}, toError(err)
	}
	at := slices.IndexFunc(status.Files, func(f git.FileStatus) bool { return f.Path == path && f.Unstaged != git.ChangeNone })
	if at < 0 {
		return Stash{}, invalidArgument("no unstaged changes: " + path)
	}
	// Van een nieuw bestand, een submodule of een conflict zijn geen losse regels op te bergen.
	if f := status.Files[at]; f.Unstaged != git.ChangeModified || f.Submodule || f.Conflict != git.ConflictNone {
		return Stash{}, &Error{Code: CodePartial}
	}

	hash, err := s.workspace.git.PushStashLines(ctx, root, message, path, toGitSelection(selection))
	if err != nil {
		return Stash{}, toError(err)
	}

	return s.pushed(ctx, root, hash)
}

// pushed is de nieuwe stash hash zoals hij in de lijst staat.
func (s *StashService) pushed(ctx context.Context, root, hash string) (Stash, error) {
	stashes, err := s.List(ctx, root)
	if err != nil {
		return Stash{}, err
	}
	for _, st := range stashes {
		if st.Hash == hash {
			return st, nil
		}
	}

	return Stash{Hash: hash}, nil
}

// Apply zet een stash terug in de werkmap; met pop wordt hij daarna weggegooid. Geeft het
// conflicten, dan is de fout conflict en blijft de stash bewaard.
func (s *StashService) Apply(ctx context.Context, root string, index int, hash string, pop bool) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	err = s.workspace.git.ApplyStash(ctx, root, index, hash, pop)
	if err == nil {
		return nil
	}
	if conflicted, statusErr := s.workspace.hasConflicts(ctx, root); statusErr == nil && conflicted {
		return &Error{Code: CodeConflict}
	}

	return toError(err)
}

// Drop gooit een stash weg.
func (s *StashService) Drop(ctx context.Context, root string, index int, hash string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	// Om ongedaan te kunnen maken: het onderwerp, zodat hij er na terugzetten hetzelfde uitziet.
	var dropped git.Stash
	if stashes, err := s.workspace.git.Stashes(ctx, root); err == nil && index >= 0 && index < len(stashes) {
		dropped = stashes[index]
	}

	if err := s.workspace.git.DropStash(ctx, root, index, hash); err != nil {
		return toError(err)
	}

	if dropped.Hash == hash {
		s.workspace.record(ctx, root, undoRecord{
			Kind:    UndoDropStash,
			Title:   "Dropped stash \"" + stashLabel(dropped) + "\"",
			Hash:    hash,
			Message: stashSubject(dropped),
		})
	}

	return nil
}

// stashLabel is de naam van een stash zoals de app hem toont.
func stashLabel(st git.Stash) string {
	if st.Auto {
		if st.Branch == "" {
			return "Changes on a detached HEAD"
		}

		return "Changes on " + st.Branch
	}

	return st.Message
}

// stashSubject is het onderwerp zoals git het in de lijst zet ("On main: bericht").
func stashSubject(st git.Stash) string {
	branch := st.Branch
	if branch == "" {
		branch = "(no branch)"
	}
	if st.Auto {
		return "WIP on " + branch + ": " + st.Message
	}

	return "On " + branch + ": " + st.Message
}
