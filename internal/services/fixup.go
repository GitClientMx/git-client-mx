package services

import (
	"context"
	"slices"
	"time"

	"git-client-mx/internal/git"
)

// Fixup: de gestagede wijzigingen horen bij een eerdere commit, zoals een typfout in een commit van
// drie stappen terug. De app maakt er een `fixup!`-commit van en laat een autosquash-rebase hem in
// de bedoelde commit opnemen. Blame zegt welke commit de geraakte regels het laatst veranderde.

// maxFixupCandidates is hoeveel recente commits de lijst toont.
const maxFixupCandidates = 30

// FixupCandidate is een commit waar de gestagede wijzigingen in kunnen opgaan.
type FixupCandidate struct {
	Hash    string    `json:"hash"`
	Subject string    `json:"subject"`
	Author  string    `json:"author"`
	Date    time.Time `json:"date"`
	// Pushed betekent dat de commit al op een remote branch staat: opnemen herschrijft hem.
	Pushed bool `json:"pushed"`
	// Lines is hoeveel van de geraakte regels deze commit het laatst veranderde (uit blame).
	Lines int `json:"lines"`
}

// FixupPlan is wat de gebruiker te kiezen heeft.
type FixupPlan struct {
	// Head hoort terug te komen in Fixup: is de branch intussen verschoven, dan weigert de app.
	Head string `json:"head"`
	// Candidates zijn de laatste commits, de nieuwste eerst, tot de eerste merge-commit.
	Candidates []FixupCandidate `json:"candidates"`
	// Suggested is de commit die de meeste geraakte regels het laatst veranderde; leeg als geen
	// van de kandidaten dat deed (bijvoorbeeld bij alleen nieuwe bestanden).
	Suggested string `json:"suggested"`
}

// FixupPlan geeft de commits waar de gestagede wijzigingen in kunnen opgaan, met bovenaan de
// suggestie. Er moet iets gestaged zijn.
func (s *OperationService) FixupPlan(ctx context.Context, root string) (FixupPlan, error) {
	if err := s.workspace.require(root); err != nil {
		return FixupPlan{}, err
	}

	runner := s.workspace.git
	head, err := s.currentBranch(ctx, root)
	if err != nil {
		return FixupPlan{}, err
	}
	if staged, err := runner.HasStagedChanges(ctx, root); err != nil {
		return FixupPlan{}, toError(err)
	} else if !staged {
		return FixupPlan{}, &Error{Code: CodeNothingToCommit}
	}

	tail, err := runner.LinearTail(ctx, root, maxFixupCandidates)
	if err != nil {
		return FixupPlan{}, toError(err)
	}
	plan := FixupPlan{Head: head.Commit, Candidates: []FixupCandidate{}}
	if len(tail) == 0 {
		return plan, nil
	}

	// De oudste van de staart als begin van het bereik geeft de berichten en de gepushte commits.
	rng, err := runner.RebaseRange(ctx, root, tail[len(tail)-1], maxFixupCandidates)
	if err != nil {
		return FixupPlan{}, rebaseError(err)
	}
	hits := s.blameHits(ctx, root, head.Commit)
	for _, c := range slices.Backward(rng.Commits) {
		plan.Candidates = append(plan.Candidates, FixupCandidate{
			Hash:    c.Hash,
			Subject: c.Subject,
			Author:  c.AuthorName,
			Date:    c.AuthorTime,
			Pushed:  c.Pushed,
			Lines:   hits[c.Hash],
		})
	}

	// De suggestie: de meeste regels, bij gelijkspel de nieuwste (die staat eerst).
	best := 0
	for _, c := range plan.Candidates {
		if c.Lines > best {
			best, plan.Suggested = c.Lines, c.Hash
		}
	}

	return plan, nil
}

// blameHits telt, met blame op de commit head, per commit hoeveel van de regels die de gestagede wijzigingen raken hij het laatst
// veranderde. Lukt blame voor een bestand niet, dan telt dat bestand niet mee: de suggestie is een
// hulp, de gebruiker kiest zelf.
func (s *OperationService) blameHits(ctx context.Context, root, head string) map[string]int {
	hits := map[string]int{}

	runner := s.workspace.git
	touches, err := runner.StagedTouches(ctx, root)
	if err != nil {
		return hits
	}

	for path, numbers := range touches {
		lines, _, err := runner.Blame(ctx, root, path, head)
		if err != nil {
			continue
		}
		for _, number := range numbers {
			if number >= 1 && number <= len(lines) {
				hits[lines[number-1].Commit]++
			}
		}
	}

	return hits
}

// Fixup maakt van de gestagede wijzigingen een `fixup!`-commit voor target en voegt hem met een
// autosquash-rebase samen met die commit. head is Head uit FixupPlan. Zijn er gepushte commits
// tussen target en HEAD, dan herschrijft dit ze, en dat mag alleen met allowPushed.
//
// Wat niet gestaged was, blijft staan. Stopt git voor conflicten, dan is de fout conflict en loopt
// de rebase nog; is hij af, dan kan het geheel terug met Undo: de wijzigingen staan dan weer gestaged.
func (s *OperationService) Fixup(ctx context.Context, root, target, head string, allowPushed bool) error {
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
	if before.Commit != head {
		return &Error{Code: CodeRebaseStale}
	}

	runner := s.workspace.git
	staged, err := runner.HasStagedChanges(ctx, root)
	if err != nil {
		return toError(err)
	}
	if !staged {
		return &Error{Code: CodeNothingToCommit}
	}

	// Dezelfde controles als bij een interactieve rebase: in de geschiedenis, geen merge ertussen,
	// en een gepushte commit alleen met toestemming. Pas daarna verandert er iets.
	rng, err := runner.RebaseRange(ctx, root, target, maxRebaseCommits)
	if err != nil {
		return rebaseError(err)
	}
	if !allowPushed && slices.ContainsFunc(rng.Commits, func(c git.RebaseCommit) bool { return c.Pushed }) {
		return &Error{Code: CodePushedCommits}
	}

	// Het vangnet: gestaged en niet-gestaged werk staat erin, ook als de rebase misgaat.
	s.workspace.safetySnapshot(ctx, root, SnapshotRebase)

	if err := runner.CommitFixup(ctx, root, rng.Commits[0].Hash); err != nil {
		return toError(err)
	}

	err = s.workspace.conflictOr(ctx, root, runner.Autosquash(ctx, root, rng.Base))

	title := "Fixed up \"" + subject(rng.Commits[0].Subject) + "\""
	if op, opErr := s.workspace.operation(ctx, root); opErr == nil && op.Kind == git.OperationRebase {
		// Gestopt voor een conflict: Undo pas als hij af is.
		s.workspace.startPending(root, undoRecord{Kind: UndoFixup, Title: title, Branch: before.Branch, Before: before.Commit})

		return err
	}
	s.workspace.afterOperation(ctx, root, UndoFixup, title, before, err)

	return err
}
