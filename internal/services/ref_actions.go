package services

import "context"

// CommitOf is de volledige hash van de commit die rev aanduidt: een (verkorte) hash, of de naam van
// een branch, remote branch of tag. Leeg is HEAD.
func (s *BranchService) CommitOf(ctx context.Context, root, rev string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	if rev == "" {
		head, err := s.workspace.git.Head(ctx, root)
		if err != nil {
			return "", toError(err)
		}
		if head.Commit == "" {
			return "", &Error{Code: CodeNotFound, Detail: "there is no commit yet"}
		}

		return head.Commit, nil
	}

	hash, err := s.workspace.git.ResolveCommit(ctx, root, rev)
	if err != nil {
		return "", &Error{Code: CodeNotFound, Detail: rev}
	}

	return hash, nil
}

// Merged zegt of de commits van lokale branch name ook elders staan (HEAD of zijn upstream), zodat
// Delete hem zonder force verwijdert.
func (s *BranchService) Merged(ctx context.Context, root, name string) (bool, error) {
	if err := s.requireLocal(ctx, root, name); err != nil {
		return false, err
	}

	merged, err := s.workspace.git.IsMergedSomewhere(ctx, root, name)

	return merged, toError(err)
}

// ReplayCommit is een commit die een rebase opnieuw zou toepassen.
type ReplayCommit struct {
	Hash      string `json:"hash"`
	Subject   string `json:"subject"`
	Merge     bool   `json:"merge"`
	Published bool   `json:"published"`
}

// ReplayPlan is wat een rebase van de huidige branch op een andere zou doen.
type ReplayPlan struct {
	// Head is de commit van de huidige branch, Onto die van het doel.
	Head string `json:"head"`
	Onto string `json:"onto"`
	// Commits zijn de eigen commits die niet in het doel zitten, de oudste eerst.
	Commits []ReplayCommit `json:"commits"`
	// Behind telt de commits van het doel die de huidige branch mist; 0 betekent niets te doen.
	Behind int `json:"behind"`
}

// ReplayPlan kijkt wat Rebase op onto zou doen, zonder iets te veranderen.
func (s *OperationService) ReplayPlan(ctx context.Context, root, onto string) (ReplayPlan, error) {
	if err := s.workspace.require(root); err != nil {
		return ReplayPlan{}, err
	}
	if err := s.requireRef(ctx, root, onto); err != nil {
		return ReplayPlan{}, err
	}

	runner := s.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil {
		return ReplayPlan{}, toError(err)
	}
	target, err := runner.ResolveCommit(ctx, root, onto)
	if err != nil {
		return ReplayPlan{}, toError(err)
	}
	commits, behind, err := runner.ReplayRange(ctx, root, head.Commit, target)
	if err != nil {
		return ReplayPlan{}, toError(err)
	}

	plan := ReplayPlan{Head: head.Commit, Onto: target, Behind: behind, Commits: make([]ReplayCommit, 0, len(commits))}
	for _, c := range commits {
		plan.Commits = append(plan.Commits, ReplayCommit(c))
	}

	return plan, nil
}
