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
	// Safe betekent dat er niets alleen op deze branch staat: weghalen verliest geen commits. Alleen
	// die staan vooraf aangevinkt.
	Safe bool `json:"safe"`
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
		plan.Branches = append(plan.Branches, CleanupBranch{
			Name:       b.Name,
			Commit:     b.Commit,
			Subject:    b.Subject,
			CommitTime: b.CommitTime,
			Upstream:   b.Upstream,
			Reasons:    reasons,
			Unique:     unique,
			Safe:       unique == 0,
		})
	}

	slices.SortStableFunc(plan.Branches, func(a, b CleanupBranch) int { return a.CommitTime.Compare(b.CommitTime) })
	plan.Branches = plan.Branches[:min(len(plan.Branches), maxCleanupBranches)]

	return plan, nil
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
