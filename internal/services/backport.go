package services

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// Backports naar release-takken (roadmap 86), de eerste stap: één doeltak tegelijk, zonder tests.
//
// Een backport cherry-pickt commits van de gebruiker op een nieuwe branch `backport/<doel>/<naam>` die
// op de doeltak begint. Dat gebeurt in een wegwerp-worktree onder de map met proef-worktrees (dezelfde
// als die van de merge-wachtrij, dus een rest van een gecrashte app wordt bij de start opgeruimd). De
// doeltak zelf en de werkmap van de gebruiker worden nooit aangeraakt: er komt alleen een branch bij, en
// die haalt Ongedaan maken weer weg. Daarom is er geen snapshot nodig: er is niets om terug te zetten.
//
// Drie uitkomsten:
//   - clean: de branch staat klaar om te bekijken.
//   - conflict: de poging wordt afgebroken en opgeruimd; de uitkomst noemt de bestanden. Het conflict
//     in de merge-editor oplossen kan hier niet: die werkt op een geopende repository, en de worktree
//     is weg. Wie het conflict wil oplossen, doet de cherry-pick zelf op de doeltak.
//   - already: de wijziging staat al in de doeltak (85: voorouder of dezelfde patch-id); dan gebeurt er niets.

// BackportStatus is de uitkomst van een backport.
type BackportStatus string

// De uitkomsten van een backport.
const (
	BackportClean    BackportStatus = "clean"
	BackportConflict BackportStatus = "conflict"
	BackportAlready  BackportStatus = "already"
)

const (
	// backportPrefix gaat voor de naam van elke backport-branch.
	backportPrefix = "backport/"
	// maxBackportRefs is hoeveel branches per commit genoemd worden als "hier zit hij al in".
	maxBackportRefs = 6
	// maxBackportCommits begrenst een reeks: meer is geen backport meer.
	maxBackportCommits = 50
)

// backportName is een geldige korte naam voor in de branchnaam.
var backportName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// releaseLike herkent branches die op een release-tak lijken: release/1.4, maint-2, stable, v1.2, 1.4.
var releaseLike = regexp.MustCompile(`(?i)(^|/)(release|releases|rel|maint|maintenance|stable|hotfix|v?\d+(\.\d+)*)([-/._]|$)`)

// BackportTarget is een tak waar een backport naartoe kan.
type BackportTarget struct {
	// Name is de korte naam, "release/1.4" of "origin/release/1.4".
	Name   string `json:"name"`
	Remote bool   `json:"remote"`
	// Release is waar als de naam op een release-tak lijkt; die staan bovenaan.
	Release bool `json:"release"`
}

// BackportRequest is wat de gebruiker kiest.
type BackportRequest struct {
	// Target is de korte naam van de doeltak (zie BackportTarget.Name).
	Target string `json:"target"`
	// Commits zijn volledige hashes, de oudste eerst. Geen merge-commits.
	Commits []string `json:"commits"`
	// Name is het deel na de doeltak in de branchnaam; leeg geeft de korte hash van de eerste commit.
	Name string `json:"name"`
}

// BackportCommit is één commit van een backport, met of de doeltak de wijziging al heeft.
type BackportCommit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	// AlreadyThere is waar als de commit een voorouder van de doeltak is of een commit met dezelfde
	// patch-id heeft in de doeltak.
	AlreadyThere bool `json:"alreadyThere"`
	// Refs zijn de eerste branches die de commit zelf bevatten.
	Refs []string `json:"refs"`
}

// BackportCheck is wat vooraf te zeggen is over een backport naar een doeltak.
type BackportCheck struct {
	Target  string           `json:"target"`
	Commits []BackportCommit `json:"commits"`
}

// BackportResult is de uitkomst van Run.
type BackportResult struct {
	Status BackportStatus `json:"status"`
	Target string         `json:"target"`
	// Branch is de nieuwe branch, alleen bij clean.
	Branch string `json:"branch"`
	// Picked zijn de commits die op de branch staan (hashes uit de bron).
	Picked []string `json:"picked"`
	// Skipped zijn de commits die al in de doeltak zaten en daarom overgeslagen zijn.
	Skipped []string `json:"skipped"`
	// FailedCommit en Files horen bij conflict: de commit waarbij git stopte en de bestanden in conflict.
	FailedCommit string   `json:"failedCommit"`
	Files        []string `json:"files"`
}

// BackportService maakt backports. De worktrees komen onder trials.
type BackportService struct {
	workspace *Workspace
	trials    string
}

// NewBackportService maakt een BackportService.
func NewBackportService(workspace *Workspace) *BackportService {
	return &BackportService{workspace: workspace, trials: defaultTrialRoot()}
}

// Targets geeft de takken waar een backport naartoe kan: alle lokale branches, en de remote branches die
// op een release-tak lijken en nog geen lokale tegenhanger hebben. Release-takken staan vooraan.
// Backport-branches zelf zijn geen doel.
func (s *BackportService) Targets(ctx context.Context, root string) ([]BackportTarget, error) {
	branches, err := s.branches(ctx, root)
	if err != nil {
		return nil, err
	}

	local := map[string]bool{}
	for _, b := range branches {
		if !b.Remote {
			local[b.Name] = true
		}
	}

	var targets []BackportTarget
	for _, b := range branches {
		short := shortBranch(b)
		if strings.HasPrefix(short, backportPrefix) || strings.HasSuffix(b.Name, "/HEAD") {
			continue
		}

		release := releaseLike.MatchString(short)
		if b.Remote && (!release || local[short]) {
			continue
		}

		targets = append(targets, BackportTarget{Name: b.Name, Remote: b.Remote, Release: release})
	}

	slices.SortStableFunc(targets, func(a, b BackportTarget) int {
		switch {
		case a.Release && !b.Release:
			return -1
		case !a.Release && b.Release:
			return 1
		default:
			return strings.Compare(a.Name, b.Name)
		}
	})

	return targets, nil
}

// Check zegt per commit of de doeltak de wijziging al heeft en in welke branches de commit zelf zit. Het
// verandert niets.
func (s *BackportService) Check(ctx context.Context, root, target string, commits []string) (BackportCheck, error) {
	if err := s.workspace.require(root); err != nil {
		return BackportCheck{}, err
	}

	targetBranch, err := s.resolveTarget(ctx, root, target)
	if err != nil {
		return BackportCheck{}, err
	}
	if err := s.validateCommits(ctx, root, commits); err != nil {
		return BackportCheck{}, err
	}

	check := BackportCheck{Target: target, Commits: make([]BackportCommit, 0, len(commits))}
	for _, hash := range commits {
		already, err := s.alreadyThere(ctx, root, targetBranch.Commit, hash)
		if err != nil {
			return BackportCheck{}, toError(err)
		}

		refs, err := s.workspace.git.RefsContaining(ctx, root, hash)
		if err != nil {
			return BackportCheck{}, toError(err)
		}
		refs = slices.DeleteFunc(refs, func(ref string) bool { return strings.HasPrefix(ref, backportPrefix) })
		if len(refs) > maxBackportRefs {
			refs = refs[:maxBackportRefs]
		}

		check.Commits = append(check.Commits, BackportCommit{
			Hash:         hash,
			Subject:      subjectOf(ctx, s.workspace, root, hash),
			AlreadyThere: already,
			Refs:         nonNil(refs),
		})
	}

	return check, nil
}

// Run cherry-pickt de commits van req op een nieuwe branch die op de doeltak begint. Zie de uitleg
// bovenaan dit bestand voor de uitkomsten. Bij een fout die geen conflict is, blijft er niets achter.
func (s *BackportService) Run(ctx context.Context, root string, req BackportRequest) (BackportResult, error) {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return BackportResult{}, err
	}
	defer release()

	targetBranch, err := s.resolveTarget(ctx, root, req.Target)
	if err != nil {
		return BackportResult{}, err
	}
	if err := s.validateCommits(ctx, root, req.Commits); err != nil {
		return BackportResult{}, err
	}

	result := BackportResult{Target: req.Target, Picked: []string{}, Skipped: []string{}, Files: []string{}}

	var todo []string
	for _, hash := range req.Commits {
		already, err := s.alreadyThere(ctx, root, targetBranch.Commit, hash)
		if err != nil {
			return BackportResult{}, toError(err)
		}
		if already {
			result.Skipped = append(result.Skipped, hash)
		} else {
			todo = append(todo, hash)
		}
	}
	if len(todo) == 0 {
		result.Status = BackportAlready

		return result, nil
	}

	branch, err := s.branchName(ctx, root, req, targetBranch, todo[0])
	if err != nil {
		return BackportResult{}, err
	}

	dir, err := trialPath(s.trials)
	if err != nil {
		return BackportResult{}, err
	}
	if err := s.workspace.git.AddWorktree(ctx, root, dir, branch, targetBranch.Commit); err != nil {
		_ = os.RemoveAll(dir) //nolint:errcheck // Wat blijft staan, ruimt de start van de app op.

		return BackportResult{}, toError(err)
	}

	picked, failed, err := s.pickAll(ctx, dir, todo)
	switch {
	case err != nil:
		s.discard(root, dir, branch)

		return BackportResult{}, err
	case failed != nil:
		s.discard(root, dir, branch)
		result.Status = BackportConflict
		result.FailedCommit = failed.hash
		result.Files = failed.files
		result.Picked = picked.hashes

		return result, nil
	case len(picked.hashes) == 0:
		// Alles bleek bij het toepassen al leeg te zijn: de wijziging stond er al, onder een andere vorm.
		s.discard(root, dir, branch)
		result.Skipped = append(result.Skipped, picked.skipped...)
		result.Status = BackportAlready

		return result, nil
	}

	tip, err := s.workspace.git.Head(ctx, dir)
	removeTrialWorktree(s.workspace.git, root, dir)
	if err != nil {
		s.deleteBranch(root, branch)

		return BackportResult{}, toError(err)
	}

	s.workspace.record(ctx, root, undoRecord{
		Kind:  UndoBackport,
		Title: "Backport to \"" + req.Target + "\" on \"" + branch + "\"",
		Name:  branch,
		Hash:  tip.Commit,
	})

	result.Status = BackportClean
	result.Branch = branch
	result.Picked = picked.hashes
	result.Skipped = append(result.Skipped, picked.skipped...)

	return result, nil
}

// pickResult zijn de uitkomsten van pickAll voor de commits die lukten.
type pickResult struct {
	hashes  []string
	skipped []string
}

// pickFailure is het conflict waar pickAll op stopte.
type pickFailure struct {
	hash  string
	files []string
}

// pickAll cherry-pickt de commits in volgorde in de worktree dir, met -x. Bij een conflict breekt het de
// cherry-pick af en meldt het welke commit en welke bestanden; een pick die door eerdere commits leeg
// werd, slaat het over.
func (s *BackportService) pickAll(ctx context.Context, dir string, commits []string) (pickResult, *pickFailure, error) {
	runner := s.workspace.git

	var result pickResult
	for _, hash := range commits {
		err := runner.CherryPickRecorded(ctx, dir, hash)
		if err == nil {
			result.hashes = append(result.hashes, hash)

			continue
		}

		files := s.conflictFiles(ctx, dir)
		op, opErr := runner.Operation(ctx, dir)
		switch {
		case len(files) > 0:
			_ = runner.AbortOperation(ctx, dir, git.OperationCherryPick) //nolint:errcheck // De worktree gaat toch weg.

			return pickResult{hashes: result.hashes}, &pickFailure{hash: hash, files: files}, nil
		case opErr == nil && op.Kind == git.OperationCherryPick:
			// Geen conflict en toch gestopt: de wijziging is leeg geworden. Sla hem over.
			if skipErr := runner.SkipOperation(ctx, dir, git.OperationCherryPick); skipErr != nil {
				return pickResult{}, nil, toError(skipErr)
			}
			result.skipped = append(result.skipped, hash)
		default:
			return pickResult{}, nil, toError(err)
		}
	}

	return result, nil, nil
}

// conflictFiles geeft de bestanden in conflict in de worktree dir.
func (s *BackportService) conflictFiles(ctx context.Context, dir string) []string {
	status, err := s.workspace.git.Status(ctx, dir)
	if err != nil {
		return nil
	}

	var files []string
	for _, file := range status.Files {
		if file.Conflict != git.ConflictNone {
			files = append(files, file.Path)
		}
	}

	return files
}

// discard ruimt een mislukte poging op: de worktree en de branch.
func (s *BackportService) discard(root, dir, branch string) {
	removeTrialWorktree(s.workspace.git, root, dir)
	s.deleteBranch(root, branch)
}

func (s *BackportService) deleteBranch(root, branch string) {
	ctx := context.Background()

	_ = s.workspace.git.DeleteBranch(ctx, root, branch, true) //nolint:errcheck // Een rest ruimt de gebruiker op via Branches.
}

// alreadyThere zegt of de doeltak de wijziging van commit al heeft: hij is een voorouder (git cherry noemt
// hem dan niet), of git cherry vindt een commit met dezelfde patch-id (85).
func (s *BackportService) alreadyThere(ctx context.Context, root, targetCommit, commit string) (bool, error) {
	cherry, err := s.workspace.git.Cherry(ctx, root, targetCommit, commit)
	if err != nil {
		return false, err
	}

	for _, c := range cherry {
		if c.Hash == commit {
			return c.Equivalent, nil
		}
	}

	return true, nil
}

// validateCommits controleert de commits uit de frontend: een lijst van bestaande commits met
// hoogstens één ouder.
func (s *BackportService) validateCommits(ctx context.Context, root string, commits []string) error {
	if len(commits) == 0 {
		return invalidArgument("no commits to backport")
	}
	if len(commits) > maxBackportCommits {
		return invalidArgument("too many commits to backport")
	}

	for i, hash := range commits {
		if slices.Contains(commits[:i], hash) {
			return invalidArgument("the same commit twice")
		}
		if err := s.workspace.requireSingleParent(ctx, root, hash); err != nil {
			return err
		}
	}

	return nil
}

// resolveTarget geeft de commit waar de doeltak op staat. De naam moet een branch uit Targets zijn.
func (s *BackportService) resolveTarget(ctx context.Context, root, target string) (git.Branch, error) {
	branches, err := s.branches(ctx, root)
	if err != nil {
		return git.Branch{}, err
	}

	for _, b := range branches {
		if b.Name == target && !strings.HasSuffix(b.Name, "/HEAD") {
			return b, nil
		}
	}

	return git.Branch{}, &Error{Code: CodeNotFound, Detail: target}
}

func (s *BackportService) branches(ctx context.Context, root string) ([]git.Branch, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	branches, err := s.workspace.git.Branches(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	return branches, nil
}

// branchName is de naam van de nieuwe branch: backport/<doel>/<naam>. Bestaat hij al, dan is dat een fout:
// we overschrijven nooit iets.
func (s *BackportService) branchName(ctx context.Context, root string, req BackportRequest, target git.Branch, first string) (string, error) {
	name := req.Name
	if name == "" {
		name = shortHash(first)
	}
	if !backportName.MatchString(name) {
		return "", &Error{Code: CodeInvalidBranch, Detail: name}
	}

	branch := backportPrefix + shortBranch(target) + "/" + name

	if _, err := s.workspace.git.CheckBranchName(ctx, root, branch); err != nil {
		return "", toError(err)
	}

	branches, err := s.branches(ctx, root)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(branches, func(b git.Branch) bool { return !b.Remote && b.Name == branch }) {
		return "", &Error{Code: CodeInvalidBranch, Detail: branch + " exists"}
	}

	return branch, nil
}

// remoteOf is de remote waar een remote branch-naam mee begint: bij "origin/release/1.4" is dat "origin".
func remoteOf(name string) string {
	head, _, ok := strings.Cut(name, "/")
	if !ok {
		return ""
	}

	return head
}

// shortBranch is de naam van een branch zonder remote, voor de vraag of hij op een release lijkt.
func shortBranch(b git.Branch) string {
	if b.Remote {
		return strings.TrimPrefix(b.Name, remoteOf(b.Name)+"/")
	}

	return b.Name
}

// subjectOf is het onderwerp van commit hash, of leeg als dat niet te lezen is.
func subjectOf(ctx context.Context, w *Workspace, root, hash string) string {
	text, err := w.git.CommitSubject(ctx, root, hash)
	if err != nil {
		return ""
	}

	return text
}
