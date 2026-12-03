package services

import (
	"context"
	"fmt"
	"slices"

	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
)

// Absorb: elke gestagede hunk gaat naar de commit die de regels het laatst veranderde. Voor elke
// zo'n commit maakt de app een `fixup!`-commit met alleen zijn hunks, en een autosquash-rebase voegt
// ze samen. Wat niet eenduidig is, blijft staan en wordt gemeld: een hunk die regels van meer dan één
// commit raakt, een nieuw, verwijderd of binair bestand, en regels van vóór de laatste commits.

// Redenen waarom een hunk niet opgaat (AbsorbHunk.Reason). Ze zijn voor de gebruiker bedoeld.
const (
	absorbReasonWholeFile = "a new, deleted, renamed or binary file cannot be matched to a commit"
	absorbReasonNoAnchor  = "nothing around the change shows which commit it belongs to"
	absorbReasonSeveral   = "it touches lines of more than one commit"
	absorbReasonOlder     = "the lines were last changed by an older commit or a merge"
	absorbReasonBlame     = "git blame could not read this file"
	absorbReasonNoCommits = "there are no recent commits to absorb into"
)

// AbsorbHunk is één stuk van de gestagede wijzigingen en waar het heen gaat.
type AbsorbHunk struct {
	Path string `json:"path"`
	// Header is de kop van de hunk ("@@ -1,3 +1,4 @@"); leeg bij een bestand als geheel.
	Header string `json:"header"`
	// Target is de commit waarin de hunk opgaat; leeg als dat niet eenduidig is, met Reason erbij.
	Target  string `json:"target"`
	Subject string `json:"subject"`
	// Pushed betekent dat die commit al op een remote branch staat: opnemen herschrijft hem.
	Pushed bool   `json:"pushed"`
	Reason string `json:"reason"`
}

// AbsorbPlan is wat Absorb zal doen.
type AbsorbPlan struct {
	// Head hoort terug te komen in Absorb: is de branch intussen verschoven, dan weigert de app.
	Head  string       `json:"head"`
	Hunks []AbsorbHunk `json:"hunks"`
}

// absorbWork is het plan met wat Absorb erbij nodig heeft om patches te bouwen.
type absorbWork struct {
	head  git.Head
	hunks []AbsorbHunk
	// diffs en indexes: per hunk het bestand (diff) en de plaats in diff.Hunks; -1 bij een geheel bestand.
	diffs   []git.FileDiff
	indexes []int
	// commits van de staart van HEAD, de oudste eerst.
	commits []git.RebaseCommit
}

// AbsorbPlan geeft per gestagede hunk de commit waarin hij opgaat, of waarom hij blijft staan. Er
// moet iets gestaged zijn.
func (s *OperationService) AbsorbPlan(ctx context.Context, root string) (AbsorbPlan, error) {
	if err := s.workspace.require(root); err != nil {
		return AbsorbPlan{}, err
	}

	work, err := s.absorbWork(ctx, root)
	if err != nil {
		return AbsorbPlan{}, err
	}

	return AbsorbPlan{Head: work.head.Commit, Hunks: work.hunks}, nil
}

func (s *OperationService) absorbWork(ctx context.Context, root string) (absorbWork, error) {
	runner := s.workspace.git

	head, err := s.currentBranch(ctx, root)
	if err != nil {
		return absorbWork{}, err
	}
	if staged, err := runner.HasStagedChanges(ctx, root); err != nil {
		return absorbWork{}, toError(err)
	} else if !staged {
		return absorbWork{}, &Error{Code: CodeNothingToCommit}
	}

	work := absorbWork{head: head, hunks: []AbsorbHunk{}}

	tail, err := runner.LinearTail(ctx, root, maxFixupCandidates)
	if err != nil {
		return absorbWork{}, toError(err)
	}
	byHash := map[string]git.RebaseCommit{}
	if len(tail) > 0 {
		rng, err := runner.RebaseRange(ctx, root, tail[len(tail)-1], maxFixupCandidates)
		if err != nil {
			return absorbWork{}, rebaseError(err)
		}
		work.commits = rng.Commits
		for _, c := range rng.Commits {
			byHash[c.Hash] = c
		}
	}

	modified, err := runner.StagedModified(ctx, root)
	if err != nil {
		return absorbWork{}, toError(err)
	}
	others, err := runner.StagedPaths(ctx, root, "ACDTUXB")
	if err != nil {
		return absorbWork{}, toError(err)
	}

	for _, path := range modified {
		diff, err := runner.DiffIndex(ctx, root, path, "")
		if err != nil {
			return absorbWork{}, toError(err)
		}
		if diff.Binary || diff.TooLarge || diff.Submodule != nil || diff.LFS != nil || len(diff.Hunks) == 0 {
			work.add(AbsorbHunk{Path: path, Reason: absorbReasonWholeFile}, diff, -1)

			continue
		}

		lines, _, blameErr := runner.Blame(ctx, root, path, head.Commit)
		for i, hunk := range diff.Hunks {
			entry := AbsorbHunk{Path: path, Header: hunk.Header}
			if blameErr != nil {
				entry.Reason = absorbReasonBlame
			} else {
				entry.fill(hunk, lines, byHash)
			}
			work.add(entry, diff, i)
		}
	}
	for _, path := range others {
		work.add(AbsorbHunk{Path: path, Reason: absorbReasonWholeFile}, git.FileDiff{}, -1)
	}

	return work, nil
}

func (w *absorbWork) add(hunk AbsorbHunk, diff git.FileDiff, index int) {
	w.hunks = append(w.hunks, hunk)
	w.diffs = append(w.diffs, diff)
	w.indexes = append(w.indexes, index)
}

// fill zoekt de commit van een hunk: de ene commit die de regels waarop hij steunt het laatst
// veranderde, als die in de staart zit.
func (h *AbsorbHunk) fill(hunk git.Hunk, lines []git.BlameLine, byHash map[string]git.RebaseCommit) {
	anchors := git.HunkAnchors(hunk)
	if len(anchors) == 0 {
		h.Reason = absorbReasonNoAnchor

		return
	}

	target := ""
	for _, number := range anchors {
		if number < 1 || number > len(lines) {
			h.Reason = absorbReasonNoAnchor

			return
		}
		commit := lines[number-1].Commit
		if target != "" && commit != target {
			h.Reason = absorbReasonSeveral

			return
		}
		target = commit
	}

	if len(byHash) == 0 {
		h.Reason = absorbReasonNoCommits

		return
	}
	found, ok := byHash[target]
	if !ok {
		h.Reason = absorbReasonOlder

		return
	}
	h.Target, h.Subject, h.Pushed = found.Hash, found.Subject, found.Pushed
}

// Absorb neemt de hunks uit AbsorbPlan op in hun commits. head is Head uit AbsorbPlan. Staat een
// van die commits al op een remote branch, dan herschrijft dit hem en alles erna, en dat mag alleen
// met allowPushed. Wat niet opgaat, blijft in de werkmap staan.
//
// De fixup-commits worden gebouwd uit bomen (zonder de index of de werkmap aan te raken); pas
// daarna schuift de branch op en volgt een autosquash-rebase, net als bij Fixup. Stopt git voor
// conflicten, dan is de fout conflict en loopt de rebase nog; is hij af, dan kan het geheel terug
// met Undo.
func (s *OperationService) Absorb(ctx context.Context, root, head string, allowPushed bool) error {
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
	if before.Branch == "" {
		return &Error{Code: CodeUnsupported, Detail: "absorb needs a branch, not a detached HEAD"}
	}

	work, err := s.absorbWork(ctx, root)
	if err != nil {
		return err
	}

	targets, changes := absorbTargets(work)
	if len(targets) == 0 {
		return &Error{Code: CodeUnsupported, Detail: "no staged change can be absorbed"}
	}

	// Dezelfde controles als bij Fixup: een gepushte commit alleen met toestemming, vóór er iets
	// verandert. De oudste doelcommit bepaalt het bereik.
	runner := s.workspace.git
	oldest := slices.IndexFunc(work.commits, func(c git.RebaseCommit) bool { return slices.Contains(targets, c.Hash) })
	rng, err := runner.RebaseRange(ctx, root, work.commits[oldest].Hash, maxRebaseCommits)
	if err != nil {
		return rebaseError(err)
	}
	if !allowPushed && containsPushed(rng.Commits) {
		return &Error{Code: CodePushedCommits}
	}

	baseTree, err := runner.TreeOf(ctx, root, before.Commit)
	if err != nil {
		return toError(err)
	}
	if baseTree == "" {
		return toError(git.ErrInvalidRevision)
	}

	// Het vangnet: gestaged en niet-gestaged werk staat erin, ook als de rebase misgaat.
	s.workspace.safetySnapshot(ctx, root, SnapshotRebase)

	// Elke fixup-boom is HEAD met de hunks van alle doelen tot en met dit doel; tegen HEAD kloppen de
	// regelnummers van de hunks, en de volgorde van de doelen doet er niet toe.
	parent := before.Commit
	for k, target := range targets {
		patches, err := absorbPatches(work, targets[:k+1])
		if err != nil {
			return err
		}
		tree, err := runner.TreeAfter(ctx, root, baseTree, baseTree, patches, nil)
		if err != nil {
			return toError(err)
		}
		if parent, err = runner.CommitTree(ctx, root, tree, parent, "fixup! "+target+"\n"); err != nil {
			return toError(err)
		}
	}

	title := fmt.Sprintf("Absorbed %d %s into %d %s", changes, textutil.Plural(changes, "change", "changes"),
		len(targets), textutil.Plural(len(targets), "commit", "commits"))
	if err := runner.MoveBranch(ctx, root, before.Branch, parent, before.Commit, "absorb: "+title); err != nil {
		return toError(err)
	}

	err = s.workspace.conflictOr(ctx, root, runner.Autosquash(ctx, root, rng.Base))

	if op, opErr := s.workspace.operation(ctx, root); opErr == nil && op.Kind == git.OperationRebase {
		// Gestopt voor een conflict: Undo pas als hij af is.
		s.workspace.startPending(root, undoRecord{Kind: UndoFixup, Title: title, Branch: before.Branch, Before: before.Commit})

		return err
	}
	s.workspace.afterOperation(ctx, root, UndoFixup, title, before, err)

	return err
}

// absorbTargets geeft de doelcommits in de volgorde waarin ze voor het eerst voorkomen, en hoeveel
// hunks erin opgaan.
func absorbTargets(work absorbWork) (targets []string, total int) {
	for _, hunk := range work.hunks {
		if hunk.Target == "" {
			continue
		}
		total++
		if !slices.Contains(targets, hunk.Target) {
			targets = append(targets, hunk.Target)
		}
	}

	return targets, total
}

// absorbPatches maakt per bestand één patch met de hunks die in een van de doelen opgaan.
func absorbPatches(work absorbWork, targets []string) ([][]byte, error) {
	chosen := map[string][]git.LineSelection{}
	diffs := map[string]git.FileDiff{}
	var order []string

	for i, hunk := range work.hunks {
		if hunk.Target == "" || !slices.Contains(targets, hunk.Target) {
			continue
		}
		if _, seen := diffs[hunk.Path]; !seen {
			diffs[hunk.Path] = work.diffs[i]
			order = append(order, hunk.Path)
		}

		index := work.indexes[i]
		diffHunk := work.diffs[i].Hunks[index]
		var lines []int
		for j, line := range diffHunk.Lines {
			if line.Kind != git.LineContext {
				lines = append(lines, j)
			}
		}
		chosen[hunk.Path] = append(chosen[hunk.Path], git.LineSelection{Hunk: index, Header: diffHunk.Header, Lines: lines})
	}

	patches := make([][]byte, 0, len(order))
	for _, path := range order {
		patch, err := git.BuildPatch(diffs[path], path, chosen[path], git.Forward)
		if err != nil {
			return nil, toError(err)
		}
		patches = append(patches, patch)
	}

	return patches, nil
}
