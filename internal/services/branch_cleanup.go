package services

import (
	"context"
	"slices"
	"time"

	"git-client-mx/internal/git"
)

// Branches opruimen (roadmap 47): een repository met vijftig lokale branches, waarvan de meeste al
// gemerged zijn of waarvan de remote weg is. CleanupPlan groepeert ze met wat er verloren zou gaan;
// DeleteBranches haalt de gekozen weg, elk met zijn eigen Ongedaan maken (zie BranchService.Delete).

// De redenen waarom een branch in het plan staat.
const (
	// CleanupMerged: alle commits van de branch zitten al in de huidige branch.
	CleanupMerged = "merged"
	// CleanupGone: de remote branch die hij volgde, is verwijderd.
	CleanupGone = "gone"
	// CleanupSameChange: niet gemerged, maar elke commit van de branch heeft een commit met dezelfde
	// wijziging (patch-id) in de huidige branch, na een rebase of cherry-pick (roadmap 85).
	CleanupSameChange = "same-change"
)

// maxCleanupBranches is hoeveel branches het plan hoogstens noemt.
const maxCleanupBranches = 500

// CleanupBranch is een lokale branch die het opruimen voorstelt.
type CleanupBranch struct {
	Name       string    `json:"name"`
	Commit     string    `json:"commit"`
	Subject    string    `json:"subject"`
	CommitTime time.Time `json:"commitTime"`
	// Upstream is de remote branch die hij volgde; leeg als er geen was.
	Upstream string `json:"upstream"`
	// Reasons zijn CleanupMerged en CleanupGone; minstens één.
	Reasons []string `json:"reasons"`
	// Unique is hoeveel commits alleen op deze branch staan: niet in de huidige branch en niet op een
	// remote. Die gaan weg uit de branchlijst; ze blijven in de reflog en met Ongedaan maken komt de branch terug.
	Unique int `json:"unique"`
	// Safe betekent dat er niets alleen op deze branch staat: weghalen verliest geen commits, of elke
	// commit zit onder een andere hash al in de huidige branch (CleanupSameChange). Alleen die staan
	// vooraf aangevinkt.
	Safe bool `json:"safe"`
	// SameFiles is een aanwijzing, geen bewijs: de branch is niet gemerged en niet gelijkwaardig, maar
	// de bestanden die hij wijzigt zijn ook in de huidige branch gewijzigd. Dat past bij een squash-merge,
	// die één nieuwe patch-id maakt waar `git cherry` niets van vindt. Safe blijft dan onwaar.
	SameFiles bool `json:"sameFiles"`
}

// CleanupPlan zijn de branches die het opruimen voorstelt.
type CleanupPlan struct {
	// Base is de branch waarin ze gemerged zijn: de huidige van de tab; HEAD als die los staat.
	Base     string          `json:"base"`
	Branches []CleanupBranch `json:"branches"`
	// InWorktrees telt de branches die wel in aanmerking komen maar in een worktree uitgecheckt staan:
	// die kan git niet verwijderen, dus het plan laat ze weg.
	InWorktrees int `json:"inWorktrees"`
}

// CleanupPlan geeft de lokale branches die weg kunnen: de gemergede in de huidige branch en die waarvan de
// remote weg is, de oudste eerst. Niet de huidige branch, en niet wat in een worktree uitgecheckt staat.
func (s *BranchService) CleanupPlan(ctx context.Context, root string) (CleanupPlan, error) {
	if err := s.workspace.require(root); err != nil {
		return CleanupPlan{}, err
	}

	runner := s.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil {
		return CleanupPlan{}, toError(err)
	}
	branches, err := runner.Branches(ctx, root)
	if err != nil {
		return CleanupPlan{}, toError(err)
	}
	worktrees, err := runner.Worktrees(ctx, root)
	if err != nil {
		return CleanupPlan{}, toError(err)
	}

	plan := CleanupPlan{Base: head.Branch, Branches: []CleanupBranch{}}
	if plan.Base == "" {
		plan.Base = "HEAD"
	}
	if head.Commit == "" {
		return plan, nil
	}

	for _, b := range branches {
		if b.Remote || b.Current {
			continue
		}

		var reasons []string
		merged, err := runner.IsAncestor(ctx, root, b.Commit, head.Commit)
		if err != nil {
			return CleanupPlan{}, toError(err)
		}
		if merged {
			reasons = append(reasons, CleanupMerged)
		}
		sameChange := false
		if !merged {
			if sameChange, err = s.sameChange(ctx, root, head.Commit, b.Name); err != nil {
				return CleanupPlan{}, toError(err)
			}
		}
		if sameChange {
			reasons = append(reasons, CleanupSameChange)
		}
		if b.UpstreamGone {
			reasons = append(reasons, CleanupGone)
		}
		if len(reasons) == 0 {
			continue
		}

		if slices.ContainsFunc(worktrees, func(wt git.Worktree) bool { return wt.Branch == b.Name }) {
			plan.InWorktrees++

			continue
		}

		unique := 0
		if !merged {
			if unique, err = runner.UniqueCommits(ctx, root, b.Name); err != nil {
				return CleanupPlan{}, toError(err)
			}
		}
		sameFiles := false
		if !merged && !sameChange {
			if sameFiles, err = s.sameFiles(ctx, root, head.Commit, b.Name); err != nil {
				return CleanupPlan{}, toError(err)
			}
		}
		plan.Branches = append(plan.Branches, CleanupBranch{
			Name:       b.Name,
			Commit:     b.Commit,
			Subject:    b.Subject,
			CommitTime: b.CommitTime,
			Upstream:   b.Upstream,
			Reasons:    reasons,
			Unique:     unique,
			Safe:       unique == 0 || sameChange,
			SameFiles:  sameFiles,
		})
	}

	slices.SortStableFunc(plan.Branches, func(a, b CleanupBranch) int { return a.CommitTime.Compare(b.CommitTime) })
	plan.Branches = plan.Branches[:min(len(plan.Branches), maxCleanupBranches)]

	return plan, nil
}

// sameChange zegt of elke commit van branch al onder een andere hash in base zit: `git cherry` markeert ze
// allemaal als gelijkwaardig. Een branch zonder commits die base mist telt niet mee (dat is "merged"),
// en met een merge-commit in de branch zeggen we niets: cherry slaat die over, dus het bewijs is onvolledig.
func (s *BranchService) sameChange(ctx context.Context, root, base, branch string) (bool, error) {
	runner := s.workspace.git

	merges, err := runner.HasMerges(ctx, root, base, branch)
	if err != nil || merges {
		return false, err
	}
	commits, err := runner.Cherry(ctx, root, base, branch)
	if err != nil || len(commits) == 0 {
		return false, err
	}

	return !slices.ContainsFunc(commits, func(c git.CherryCommit) bool { return !c.Equivalent }), nil
}

// sameFiles zegt of de bestanden die branch wijzigt allemaal ook in base zijn gewijzigd sinds ze uiteengingen:
// de aanwijzing voor een squash-merge. Het bewijst niets; de UI zegt dat er geen exacte gelijke is.
func (s *BranchService) sameFiles(ctx context.Context, root, base, branch string) (bool, error) {
	runner := s.workspace.git

	mine, err := runner.ChangedFiles(ctx, root, base, branch)
	if err != nil || len(mine) == 0 {
		return false, err
	}
	theirs, err := runner.ChangedFiles(ctx, root, branch, base)
	if err != nil {
		return false, err
	}

	return !slices.ContainsFunc(mine, func(path string) bool { return !slices.Contains(theirs, path) }), nil
}

// CleanupFailure is een branch die DeleteBranches niet kon weghalen.
type CleanupFailure struct {
	Name string `json:"name"`
	// Error is wat git zei.
	Error string `json:"error"`
}

// CleanupResult is wat DeleteBranches deed.
type CleanupResult struct {
	Deleted []string         `json:"deleted"`
	Failed  []CleanupFailure `json:"failed"`
}

// DeleteBranches haalt de lokale branches names weg, elk met zijn eigen Ongedaan maken. Het controleert niets
// meer over wat erop staat: de gebruiker koos ze uit CleanupPlan en weet welke commits alleen daar stonden.
// Een branch die niet kon (uitgecheckt, of intussen weg), komt in Failed; de rest gaat door.
func (s *BranchService) DeleteBranches(ctx context.Context, root string, names []string) (CleanupResult, error) {
	if err := s.workspace.require(root); err != nil {
		return CleanupResult{}, err
	}

	result := CleanupResult{Deleted: []string{}, Failed: []CleanupFailure{}}
	for _, name := range names {
		if err := s.Delete(ctx, root, name, true); err != nil {
			result.Failed = append(result.Failed, CleanupFailure{Name: name, Error: err.Error()})

			continue
		}
		result.Deleted = append(result.Deleted, name)
	}

	return result, nil
}
