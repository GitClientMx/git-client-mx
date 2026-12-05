package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/rebaseedit"
)

// Interactieve rebase vanuit Historie: de frontend vraagt het plan op (de commits van een commit
// tot HEAD), de gebruiker kiest per commit wat er gebeurt en in welke volgorde, en de app geeft
// git die todo-lijst en de nieuwe berichten via zichzelf als editor (zie package rebaseedit).
// Stopt git voor een conflict of een edit, dan neemt de operatiebalk het over; daarna kan het
// geheel terug met Undo.

// maxRebaseCommits is hoeveel commits een interactieve rebase hoogstens herschrijft: meer is in
// een lijst niet meer met de hand te ordenen.
const maxRebaseCommits = 500

// maxRebaseMessage is hoe lang een nieuw commitbericht hoogstens mag zijn.
const maxRebaseMessage = 64 << 10

// Foutcodes van de interactieve rebase.
const (
	// CodeNotInHistory: de commit staat niet in de geschiedenis van de huidige branch.
	CodeNotInHistory = "not_in_history"
	// CodeRebaseMerge: er zit een merge-commit in het bereik; de app bouwt geen merges opnieuw op.
	CodeRebaseMerge = "rebase_merge"
	// CodeRebaseTooLong: het bereik heeft meer dan maxRebaseCommits commits.
	CodeRebaseTooLong = "rebase_too_long"
	// CodeRebaseStale: de branch is verschoven sinds het plan.
	CodeRebaseStale = "rebase_stale"
	// CodePushedCommits: het plan herschrijft gepushte commits, en de gebruiker heeft niet
	// bevestigd dat hij daarna geforceerd pusht.
	CodePushedCommits = "pushed_commits"
)

// RebaseAction is wat een interactieve rebase met een commit doet.
type RebaseAction string

// De stappen, zoals in de todo-lijst van git.
const (
	// RebasePick houdt de commit zoals hij is.
	RebasePick RebaseAction = "pick"
	// RebaseReword houdt de commit met een nieuw bericht.
	RebaseReword RebaseAction = "reword"
	// RebaseEdit stopt na de commit, om hem aan te passen.
	RebaseEdit RebaseAction = "edit"
	// RebaseSquash voegt de commit samen met de vorige, met een nieuw bericht voor het geheel.
	RebaseSquash RebaseAction = "squash"
	// RebaseFixup voegt de commit samen met de vorige en houdt het bericht van de vorige.
	RebaseFixup RebaseAction = "fixup"
	// RebaseDrop laat de commit weg.
	RebaseDrop RebaseAction = "drop"
)

// RebaseCommit is een commit in het plan van een interactieve rebase.
type RebaseCommit struct {
	Hash    string    `json:"hash"`
	Subject string    `json:"subject"`
	Message string    `json:"message"`
	Author  string    `json:"author"`
	Date    time.Time `json:"date"`
	// Pushed betekent dat de commit al op een remote branch staat.
	Pushed bool `json:"pushed"`
	// Branches zijn andere lokale branches die op deze commit staan en mee kunnen verschuiven.
	Branches []string `json:"branches"`
	// Held zijn branches op deze commit die in een worktree uitgecheckt staan en dus blijven.
	Held []string `json:"held"`
}

// RebasePlan is wat een interactieve rebase vanaf een commit zou herschrijven.
type RebasePlan struct {
	// Branch is de huidige branch.
	Branch string `json:"branch"`
	// Head is HEAD; die hoort terug te komen in RebaseRequest.
	Head string `json:"head"`
	// Base is de commit waarop opnieuw wordt opgebouwd; leeg als de oudste commit de eerste van
	// de repository is.
	Base string `json:"base"`
	// Upstream is de upstream van de branch, zoals "origin/main"; leeg als die er niet is.
	Upstream string `json:"upstream"`
	// Commits van de oudste (de gekozen commit) tot HEAD.
	Commits []RebaseCommit `json:"commits"`
}

// RebaseStep is één regel van de todo-lijst.
type RebaseStep struct {
	Hash   string       `json:"hash"`
	Action RebaseAction `json:"action"`
	// Message is bij reword het nieuwe bericht, en bij de laatste stap van een groep met een
	// squash het bericht van de samengevoegde commit. Bij andere stappen telt het niet.
	Message string `json:"message"`
}

// RebaseRequest is wat de gebruiker in de editor koos.
type RebaseRequest struct {
	// From is de oudste commit, zoals bij InteractiveRebasePlan.
	From string `json:"from"`
	// Head is Head uit het plan: is de branch sindsdien verschoven, dan weigert de app.
	Head string `json:"head"`
	// Steps zijn alle commits uit het plan, elk één keer, in de nieuwe volgorde (de oudste boven).
	Steps []RebaseStep `json:"steps"`
	// AllowPushed betekent dat de gebruiker weet dat gepushte commits herschreven worden en dat
	// de branch daarna geforceerd gepusht moet worden.
	AllowPushed bool `json:"allowPushed"`
	// MoveBranches zijn de branches uit het plan die met hun commit mee moeten verschuiven
	// (--update-refs); leeg laat elke andere branch staan.
	MoveBranches []string `json:"moveBranches"`
}

// InteractiveRebasePlan geeft de commits van from tot HEAD, de oudste eerst, om in de editor te
// ordenen. from moet op de huidige branch staan, en er mag geen merge-commit tussen zitten.
func (s *OperationService) InteractiveRebasePlan(ctx context.Context, root, from string) (RebasePlan, error) {
	if err := s.workspace.require(root); err != nil {
		return RebasePlan{}, err
	}

	runner := s.workspace.git
	head, err := s.currentBranch(ctx, root)
	if err != nil {
		return RebasePlan{}, err
	}

	rng, err := runner.RebaseRange(ctx, root, from, maxRebaseCommits)
	if err != nil {
		return RebasePlan{}, rebaseError(err)
	}

	branches, err := s.rangeBranches(ctx, root, rng)
	if err != nil {
		return RebasePlan{}, err
	}

	plan := RebasePlan{Branch: head.Branch, Head: rng.Head, Base: rng.Base, Commits: make([]RebaseCommit, 0, len(rng.Commits))}
	// Zonder upstream waarschuwt de editor algemener ("een remote").
	plan.Upstream, _, _ = runner.Upstream(ctx, root)
	for _, c := range rng.Commits {
		commit := RebaseCommit{
			Branches: []string{},
			Held:     []string{},
			Hash:     c.Hash,
			Subject:  c.Subject,
			Message:  c.Message,
			Author:   c.AuthorName,
			Date:     c.AuthorTime,
			Pushed:   c.Pushed,
		}
		for _, b := range branches {
			switch {
			case b.Commit != c.Hash:
			case b.CheckedOut:
				commit.Held = append(commit.Held, b.Name)
			default:
				commit.Branches = append(commit.Branches, b.Name)
			}
		}
		plan.Commits = append(plan.Commits, commit)
	}

	return plan, nil
}

// InteractiveRebase herschrijft de commits van request.From tot HEAD volgens request.Steps, met
// `git rebase -i`. Stopt git voor conflicten, dan is de fout conflict en loopt de rebase nog;
// stopt hij bij een edit, dan is er geen fout en loopt hij ook nog. Is hij af, dan kan het
// geheel terug met Undo.
func (s *OperationService) InteractiveRebase(ctx context.Context, root string, request RebaseRequest) error {
	helper := s.workspace.helperPath()
	if helper == "" {
		return &Error{Code: CodeUnsupported, Detail: "interactive rebase needs the app as git's editor"}
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if err := s.requireIdle(ctx, root); err != nil {
		return err
	}
	before, err := s.currentBranch(ctx, root)
	if err != nil {
		return err
	}

	runner := s.workspace.git
	rng, err := runner.RebaseRange(ctx, root, request.From, maxRebaseCommits)
	if err != nil {
		return rebaseError(err)
	}
	if rng.Head != request.Head || before.Commit != request.Head {
		return &Error{Code: CodeRebaseStale}
	}

	plan, err := buildRebasePlan(rng, request)
	if err != nil {
		return err
	}

	var refs []undoRef
	if len(request.MoveBranches) > 0 {
		branches, err := s.rangeBranches(ctx, root, rng)
		if err != nil {
			return err
		}
		if refs, err = moveAlong(&plan, branches, request.MoveBranches); err != nil {
			return err
		}
	}

	// git weigert zelf ook, maar pas met een melding die de app moet raden; zo krijgt de
	// gebruiker meteen Opbergen en opnieuw proberen.
	if dirty, err := s.workspace.hasTrackedChanges(ctx, root); err != nil || dirty {
		if err != nil {
			return toError(err)
		}

		return &Error{Code: CodeLocalChanges, Detail: "commit or stash your changes first"}
	}
	// Gevolgde bestanden zijn hier al schoon; het vangnet bewaart de niet-gevolgde.
	s.workspace.safetySnapshot(ctx, root, SnapshotRebase)

	gitDir, err := s.workspace.gitDir(ctx, root)
	if err != nil {
		return toError(err)
	}
	planDir, err := os.MkdirTemp("", "git-client-mx-rebase-")
	if err != nil {
		return toError(err)
	}
	defer os.RemoveAll(planDir) //nolint:errcheck // Een tijdelijke map; de rebase is al gestart of mislukt.
	planPath := filepath.Join(planDir, "plan.json")
	if err := rebaseedit.WritePlan(planPath, plan); err != nil {
		return toError(err)
	}

	editor := git.Editor{
		Env:         rebaseedit.Env(helper, planPath, filepath.Join(gitDir, "rebase-merge")),
		CommentChar: plan.CommentChar,
		UpdateRefs:  len(refs) > 0,
	}
	err = s.workspace.conflictOr(ctx, root, runner.InteractiveRebase(ctx, root, rng.Base, editor))

	title := "Interactive rebase of " + headLabel(before)
	if op, opErr := s.workspace.operation(ctx, root); opErr == nil && op.Kind == git.OperationRebase {
		// Gestopt (conflict, edit, of een bericht dat niet lukte): Undo pas als hij af is.
		s.workspace.startPending(root, undoRecord{Kind: UndoRebase, Title: title, Branch: before.Branch, Before: before.Commit, Refs: refs})

		return err
	}
	if err == nil {
		head, headErr := s.workspace.git.Head(ctx, root)
		if headErr == nil && head.Commit != "" && head.Commit != before.Commit {
			s.workspace.record(ctx, root, undoRecord{Kind: UndoRebase, Title: title, Branch: before.Branch, Before: before.Commit, After: head.Commit,
				Refs: s.workspace.movedRefs(ctx, root, refs)})
		}
	}

	return err
}

// currentBranch geeft HEAD, als die op een branch met commits staat.
func (s *OperationService) currentBranch(ctx context.Context, root string) (git.Head, error) {
	head, err := s.workspace.git.Head(ctx, root)
	if err != nil {
		return git.Head{}, toError(err)
	}
	if head.Detached {
		return git.Head{}, &Error{Code: CodeDetached}
	}
	if head.Unborn || head.Commit == "" {
		return git.Head{}, &Error{Code: CodeNotInHistory}
	}

	return head, nil
}

// buildRebasePlan controleert request tegen het bereik en maakt er het plan voor de editor van.
func buildRebasePlan(rng git.RebaseRange, request RebaseRequest) (rebaseedit.Plan, error) {
	commits := map[string]git.RebaseCommit{}
	texts := make([]string, 0, 2*len(rng.Commits))
	for _, c := range rng.Commits {
		commits[c.Hash] = c
		texts = append(texts, c.Message)
	}
	if len(request.Steps) != len(rng.Commits) {
		return rebaseedit.Plan{}, invalidArgument("every commit in the range needs exactly one step")
	}

	steps := make([]rebaseedit.Step, 0, len(request.Steps))
	seen := map[string]bool{}
	kept := false
	for _, step := range request.Steps {
		if _, ok := commits[step.Hash]; !ok || seen[step.Hash] {
			return rebaseedit.Plan{}, invalidArgument("unknown or repeated commit: " + step.Hash)
		}
		seen[step.Hash] = true

		action := rebaseedit.Action(step.Action)
		if !action.Valid() {
			return rebaseedit.Plan{}, invalidArgument("unknown action: " + string(step.Action))
		}
		if (action == rebaseedit.Squash || action == rebaseedit.Fixup) && !kept {
			return rebaseedit.Plan{}, invalidArgument("the first commit cannot be squashed: there is no commit before it")
		}
		if action != rebaseedit.Drop {
			kept = true
		}

		steps = append(steps, rebaseedit.Step{Action: action, Commit: step.Hash, Message: cleanRebaseMessage(step.Message)})
	}
	if !kept {
		return rebaseedit.Plan{}, invalidArgument("keep at least one commit")
	}

	if err := assignRebaseMessages(steps); err != nil {
		return rebaseedit.Plan{}, err
	}
	for _, step := range steps {
		if step.Message != "" {
			texts = append(texts, step.Message)
		}
	}

	if rewritesPushed(rng.Commits, steps) && !request.AllowPushed {
		return rebaseedit.Plan{}, &Error{Code: CodePushedCommits}
	}

	commentChar, ok := rebaseedit.CommentChar(texts)
	if !ok {
		return rebaseedit.Plan{}, invalidArgument("the messages start lines with every possible comment character")
	}

	return rebaseedit.Plan{Steps: steps, CommentChar: commentChar}, nil
}

// assignRebaseMessages houdt alleen de berichten die git in de editor vraagt: bij een reword, en
// bij de laatste squash of fixup van een groep met een squash. Daar is een bericht verplicht.
func assignRebaseMessages(steps []rebaseedit.Step) error {
	// last is de laatste squash of fixup van de groep die nu loopt; squashed of daar een squash in zat.
	last, squashed := -1, false
	closeGroup := func() error {
		if squashed && steps[last].Message == "" {
			return invalidArgument("a squashed commit needs a message: " + steps[last].Commit)
		}
		if last >= 0 && !squashed {
			steps[last].Message = ""
		}
		last, squashed = -1, false

		return nil
	}

	for i := range steps {
		switch steps[i].Action {
		case rebaseedit.Drop:
			// Een drop telt niet mee: een squash erna hoort nog bij dezelfde groep (zoals in git).
			steps[i].Message = ""
		case rebaseedit.Squash, rebaseedit.Fixup:
			if last >= 0 {
				steps[last].Message = ""
			}
			last = i
			squashed = squashed || steps[i].Action == rebaseedit.Squash
		default:
			if err := closeGroup(); err != nil {
				return err
			}
			switch steps[i].Action {
			case rebaseedit.Reword:
				if steps[i].Message == "" {
					return invalidArgument("a reworded commit needs a message: " + steps[i].Commit)
				}
			default:
				steps[i].Message = ""
			}
		}
	}

	return closeGroup()
}

// rewritesPushed zegt of de stappen een gepushte commit herschrijven. Zolang de stappen aan het
// begin de commits ongewijzigd en op hun plaats houden, laat git die staan; alles daarna wordt
// een nieuwe commit (of valt weg).
func rewritesPushed(commits []git.RebaseCommit, steps []rebaseedit.Step) bool {
	unchanged := 0
	for unchanged < len(steps) && steps[unchanged].Action == rebaseedit.Pick && steps[unchanged].Commit == commits[unchanged].Hash {
		unchanged++
	}

	for _, c := range commits[unchanged:] {
		if c.Pushed {
			return true
		}
	}

	return false
}

// cleanRebaseMessage zet regeleinden om en haalt witruimte aan begin en eind weg; een bericht
// met een NUL-teken of dat te lang is, wordt leeg (en dus geweigerd waar het nodig is).
func cleanRebaseMessage(message string) string {
	message = strings.TrimSpace(strings.ReplaceAll(message, "\r\n", "\n"))
	if strings.ContainsRune(message, 0) || len(message) > maxRebaseMessage {
		return ""
	}

	return message
}

// rebaseError maakt van de fouten van RebaseRange een foutcode voor de frontend.
func rebaseError(err error) error {
	switch {
	case errors.Is(err, git.ErrNotInHistory):
		return &Error{Code: CodeNotInHistory}
	case errors.Is(err, git.ErrMergeInRange):
		return &Error{Code: CodeRebaseMerge}
	case errors.Is(err, git.ErrRangeTooLong):
		return &Error{Code: CodeRebaseTooLong}
	default:
		return toError(err)
	}
}

// continueOperation zet op voort. Een rebase die de app startte, krijgt de app weer als editor:
// er kunnen nog nieuwe berichten komen.
func (s *OperationService) continueOperation(ctx context.Context, root string, op git.Operation) error {
	if editor, ok := s.workspace.rebaseEditor(ctx, root, op); ok {
		return s.workspace.git.ContinueRebase(ctx, root, editor)
	}

	return s.workspace.git.ContinueOperation(ctx, root, op.Kind)
}

// skipOperation slaat de commit over waarbij op stopte, met de app als editor als hij de rebase
// startte.
func (s *OperationService) skipOperation(ctx context.Context, root string, op git.Operation) error {
	if editor, ok := s.workspace.rebaseEditor(ctx, root, op); ok {
		return s.workspace.git.SkipRebase(ctx, root, editor)
	}

	return s.workspace.git.SkipOperation(ctx, root, op.Kind)
}

// rebaseEditor geeft de editor voor een rebase die de app startte; ok is onwaar voor elke andere
// bewerking, en voor een rebase uit de terminal.
func (w *Workspace) rebaseEditor(ctx context.Context, root string, op git.Operation) (git.Editor, bool) {
	helper := w.helperPath()
	if op.Kind != git.OperationRebase || helper == "" {
		return git.Editor{}, false
	}

	gitDir, err := w.gitDir(ctx, root)
	if err != nil {
		return git.Editor{}, false
	}
	dir := filepath.Join(gitDir, "rebase-merge")
	commentChar, ok := rebaseedit.Started(dir)
	if !ok {
		return git.Editor{}, false
	}

	return git.Editor{Env: rebaseedit.ContinueEnv(helper, dir), CommentChar: commentChar}, true
}

func (w *Workspace) helperPath() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.helper
}
