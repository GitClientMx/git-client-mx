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
//   - conflict: de worktree en de branch blijven staan, met de cherry-pick halverwege. De gebruiker opent
//     de worktree als tab (RepositoryService.Open), lost het conflict op met de merge-editor en zet de
//     cherry-pick voort met Continue (OperationService); git doet dan ook de rest van de reeks. Daarna
//     rondt Finish de backport af (de worktree weg, de branch blijft), of Abort breekt hem af (de
//     worktree en de branch weg). Wat achterblijft, vindt Pending terug, ook na een herstart van de app;
//     de start ruimt het niet stilletjes op (zie backport_pending.go).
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
	// maxBackportTargets is naar hoeveel takken één verzoek tegelijk gaat.
	maxBackportTargets = 8
	// maxPresenceTargets is hoeveel takken Check per commit nakijkt voor "in welke takken zit hij al"; de
	// release-takken staan vooraan, dus die komen eerst. Elke combinatie van commit en tak is één git cherry.
	maxPresenceTargets = 12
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
	// SameChangeIn zijn de takken uit Targets die de wijziging wel hebben maar niet deze commit: onder een andere
	// hash, na een cherry-pick of rebase (85). Zo zie je in welke release-takken hij al zit. Leeg als dat nergens is.
	SameChangeIn []string `json:"sameChangeIn"`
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
	// Branch is de nieuwe branch, bij clean en bij conflict.
	Branch string `json:"branch"`
	// Picked zijn de commits die op de branch staan (hashes uit de bron).
	Picked []string `json:"picked"`
	// Skipped zijn de commits die al in de doeltak zaten en daarom overgeslagen zijn.
	Skipped []string `json:"skipped"`
	// FailedCommit, Files en Worktree horen bij conflict: de commit waarbij git stopte, de bestanden in
	// conflict en de wegwerp-worktree waar de cherry-pick halverwege staat.
	FailedCommit string   `json:"failedCommit"`
	Files        []string `json:"files"`
	Worktree     string   `json:"worktree"`
	// Tip is de commit waar de nieuwe branch op eindigt, bij clean.
	Tip string `json:"tip"`
	// Test is de uitslag van het testcommando op Tip, als RunMany erom vroeg en de backport schoon was; nil
	// zonder testcommando of zolang er niet getest is. TestError zegt waarom er niet getest kon worden (zoals
	// WSL die ontbreekt); dan is de backport wel gemaakt.
	Test      *QueueTest `json:"test"`
	TestError string     `json:"testError"`
	// Error is bij RunMany waarom deze tak mislukte; de andere takken gingen door. Leeg als het lukte.
	Error string `json:"error"`
}

// BackportManyRequest is een backport naar meerdere takken tegelijk (roadmap 86).
type BackportManyRequest struct {
	// Targets zijn de korte namen van de doeltakken (zie BackportTarget.Name); elk één keer.
	Targets []string `json:"targets"`
	// Commits en Name zijn die van BackportRequest. Name komt in elke branch `backport/<doel>/<naam>`.
	Commits []string `json:"commits"`
	Name    string   `json:"name"`
	// Test draait na elke schone backport het testcommando van de repository op de nieuwe branch.
	Test bool `json:"test"`
}

// commitTester draait het testcommando van een repository op een commit; de merge-wachtrij is dat.
type commitTester interface {
	// testCommit geeft nil als er geen testcommando is.
	testCommit(ctx context.Context, root, commit string) (*QueueTest, error)
}

// BackportService maakt backports. De worktrees komen onder trials.
type BackportService struct {
	workspace *Workspace
	trials    string
	// tests draait de testronde van RunMany; nil laat die weg.
	tests commitTester
}

// NewBackportService maakt een BackportService.
func NewBackportService(workspace *Workspace) *BackportService {
	return &BackportService{workspace: workspace, trials: defaultTrialRoot()}
}

// NewBackportServiceWithTests is NewBackportService met een testronde: RunMany kan dan na elke schone backport het
// testcommando van de repository draaien, op dezelfde plek en op dezelfde manier als de merge-wachtrij.
func NewBackportServiceWithTests(workspace *Workspace, queue *MergeQueue) *BackportService {
	s := NewBackportService(workspace)
	s.tests = queue

	return s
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

	others, err := s.presenceTargets(ctx, root, targetBranch)
	if err != nil {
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

		sameChangeIn, err := s.sameChangeIn(ctx, root, others, hash, refs)
		if err != nil {
			return BackportCheck{}, toError(err)
		}
		if len(refs) > maxBackportRefs {
			refs = refs[:maxBackportRefs]
		}

		check.Commits = append(check.Commits, BackportCommit{
			Hash:         hash,
			Subject:      subjectOf(ctx, s.workspace, root, hash),
			AlreadyThere: already,
			Refs:         nonNil(refs),
			SameChangeIn: sameChangeIn,
		})
	}

	return check, nil
}

// presenceTargets zijn de takken waarin Check zoekt naar dezelfde wijziging onder een andere hash: de takken uit
// Targets, behalve de gekozen doeltak zelf (die zegt AlreadyThere al), hoogstens maxPresenceTargets.
func (s *BackportService) presenceTargets(ctx context.Context, root string, chosen git.Branch) ([]git.Branch, error) {
	targets, err := s.Targets(ctx, root)
	if err != nil {
		return nil, err
	}

	branches, err := s.branches(ctx, root)
	if err != nil {
		return nil, err
	}

	var found []git.Branch
	for _, target := range targets {
		if target.Name == chosen.Name {
			continue
		}
		if i := slices.IndexFunc(branches, func(b git.Branch) bool { return b.Name == target.Name }); i >= 0 {
			found = append(found, branches[i])
		}
		if len(found) == maxPresenceTargets {
			break
		}
	}

	return found, nil
}

// sameChangeIn geeft de namen van de takken in others die de wijziging van commit hebben onder een andere hash:
// de commit zelf zit er niet in (die staan al in Refs), maar git cherry vindt dezelfde patch-id.
func (s *BackportService) sameChangeIn(ctx context.Context, root string, others []git.Branch, commit string, refs []string) ([]string, error) {
	names := []string{}
	for _, other := range others {
		if slices.Contains(refs, other.Name) {
			continue
		}

		there, err := s.alreadyThere(ctx, root, other.Commit, commit)
		if err != nil {
			return nil, err
		}
		if there {
			names = append(names, other.Name)
		}
	}

	return names, nil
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

	dir, err := trialPathNamed(s.trials, backportDirPrefix)
	if err != nil {
		return BackportResult{}, err
	}
	if err := s.workspace.git.AddWorktree(ctx, root, dir, branch, targetBranch.Commit); err != nil {
		_ = os.RemoveAll(dir) //nolint:errcheck // Wat blijft staan, vindt Pending terug.

		return BackportResult{}, toError(err)
	}

	outcome, err := s.pickAll(ctx, dir, targetBranch.Commit, todo)
	if err != nil {
		s.discard(root, dir, branch)

		return BackportResult{}, err
	}

	result.Picked = nonNil(outcome.picked)
	result.Skipped = append(result.Skipped, outcome.skipped...)

	switch {
	case outcome.conflict != nil:
		// De worktree en de branch blijven: de cherry-pick staat halverwege, voor de merge-editor.
		result.Status = BackportConflict
		result.Branch = branch
		result.Worktree = dir
		result.FailedCommit = outcome.conflict.hash
		result.Files = outcome.conflict.files

		return result, nil
	case len(outcome.picked) == 0:
		// Alles bleek bij het toepassen al leeg te zijn: de wijziging stond er al, onder een andere vorm.
		s.discard(root, dir, branch)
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
	result.Tip = tip.Commit

	return result, nil
}

// RunMany doet dezelfde backport naar meerdere doeltakken, één voor één: per tak een eigen branch
// `backport/<doel>/<naam>` in een eigen wegwerp-worktree (zie Run). Een tak die mislukt, laat de rest doorgaan; de
// uitslag staat per tak in het antwoord, in de volgorde van req.Targets. Vraagt req.Test erom, dan draait na elke
// schone backport het testcommando van de repository op de nieuwe branch, in dezelfde omgeving als de merge-wachtrij
// (ook WSL); een backport die faalt of niet te testen is, blijft staan: de uitslag staat erbij. Een conflict laat de
// worktree en de branch staan, zoals bij Run; Pending vindt ze terug.
func (s *BackportService) RunMany(ctx context.Context, root string, req BackportManyRequest) ([]BackportResult, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}
	if len(req.Targets) == 0 {
		return nil, invalidArgument("no target branches")
	}
	if len(req.Targets) > maxBackportTargets {
		return nil, invalidArgument("too many target branches")
	}
	for i, target := range req.Targets {
		if slices.Contains(req.Targets[:i], target) {
			return nil, invalidArgument("the same target twice")
		}
	}

	results := make([]BackportResult, 0, len(req.Targets))
	for _, target := range req.Targets {
		result, err := s.Run(ctx, root, BackportRequest{Target: target, Commits: req.Commits, Name: req.Name})
		if err != nil {
			result = BackportResult{Target: target, Picked: []string{}, Skipped: []string{}, Files: []string{}, Error: err.Error()}
		} else if req.Test && result.Status == BackportClean {
			s.testRound(ctx, root, &result)
		}

		results = append(results, result)
	}

	return results, nil
}

// testRound draait het testcommando op de punt van een schone backport en zet de uitslag in result.
func (s *BackportService) testRound(ctx context.Context, root string, result *BackportResult) {
	if s.tests == nil {
		result.TestError = "Tests are not available here."

		return
	}

	test, err := s.tests.testCommit(ctx, root, result.Tip)
	if err != nil {
		result.TestError = err.Error()

		return
	}

	result.Test = test
}

// pickOutcome is wat pickAll bereikte.
type pickOutcome struct {
	// picked zijn de bronhashes die op de branch staan, in volgorde.
	picked []string
	// skipped zijn de commits die bij het toepassen leeg werden en dus overgeslagen zijn; alleen als
	// er geen conflict is, want bij een conflict is de reeks nog niet af.
	skipped []string
	// conflict is gezet als git bij een conflict stopte; de cherry-pick staat dan halverwege.
	conflict *pickFailure
}

// pickFailure is het conflict waar pickAll op stopte.
type pickFailure struct {
	hash  string
	files []string
}

// emptySkipSlack is de ruimte boven het aantal commits voor het overslaan van lege stappen.
const emptySkipSlack = 1

// pickAll cherry-pickt de commits in volgorde in de worktree dir, met -x, als één reeks van git. Een stap
// die door eerdere commits leeg werd, slaat het over. Bij een conflict laat het de cherry-pick staan en
// meldt het welke commit en welke bestanden. base is de commit waar de branch begon.
func (s *BackportService) pickAll(ctx context.Context, dir, base string, commits []string) (pickOutcome, error) {
	runner := s.workspace.git

	var conflict *pickFailure

	err := runner.CherryPickSequence(ctx, dir, commits)
	for attempt := 0; err != nil && attempt < len(commits)+emptySkipSlack; attempt++ {
		files := s.conflictFiles(ctx, dir)
		op, opErr := runner.Operation(ctx, dir)

		if len(files) > 0 {
			conflict = &pickFailure{hash: op.Incoming, files: files}
			err = nil

			break
		}
		if opErr != nil || op.Kind != git.OperationCherryPick {
			break
		}

		// Geen conflict en toch gestopt: de wijziging is leeg geworden. Sla hem over; git gaat dan door.
		err = runner.SkipOperation(ctx, dir, git.OperationCherryPick)
	}
	if err != nil {
		return pickOutcome{}, toError(err)
	}

	from, err := runner.CherryPickedFrom(ctx, dir, base)
	if err != nil {
		return pickOutcome{}, toError(err)
	}

	outcome := pickOutcome{conflict: conflict}
	for _, hash := range commits {
		if slices.Contains(from, hash) {
			outcome.picked = append(outcome.picked, hash)
		} else if conflict == nil {
			outcome.skipped = append(outcome.skipped, hash)
		}
	}

	return outcome, nil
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
		name = git.ShortHash(first)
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
