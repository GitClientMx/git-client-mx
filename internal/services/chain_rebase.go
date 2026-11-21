package services

import (
	"context"
	"errors"
	"strings"

	"git-client-mx/internal/git"
)

// Rebase onto voor een agent-keten (roadmap 44): agent B bouwt voort op agent A (zie agent_chains.go). Landt A op een manier
// waarbij zijn commits niet in de geschiedenis van de basis komen (een squash- of rebase-merge op de forge), dan blijft B voor
// altijd geblokkeerd met parent_not_merged. Rebase onto speelt alleen de eigen commits van B opnieuw af op de basis
// (`git rebase --onto <basis> <oude basis van B> B`, in de worktree van B) en wist daarna de koppeling met A.

// ChainRebaseCommit is een eigen commit van de agent die opnieuw wordt afgespeeld.
type ChainRebaseCommit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	// Pushed betekent dat de commit al op een remote branch staat: opnieuw afspelen herschrijft hem.
	Pushed bool `json:"pushed"`
}

// ChainRebasePlan is wat Rebase onto zal doen.
type ChainRebasePlan struct {
	// Branch is de agent-branch, Parent de branch waarop hij voortbouwde, en Base de branch waarop hij wordt afgespeeld: de
	// branch van de hoofdwerkmap van de repository.
	Branch string `json:"branch"`
	Parent string `json:"parent"`
	Base   string `json:"base"`
	// Head is de top van Branch; hoort terug te komen in ChainRebase: is de branch intussen verschoven, dan weigert de app.
	Head string `json:"head"`
	// Commits zijn de eigen commits van Branch die worden afgespeeld, de oudste eerst (niet die van Parent).
	Commits []ChainRebaseCommit `json:"commits"`
	// Blockers zijn de redenen waarom het nu niet kan, voor de gebruiker; leeg betekent dat het kan.
	Blockers []string `json:"blockers"`
}

// chainRebaseContext is wat plan en uitvoering delen.
type chainRebaseContext struct {
	worktree string
	// main is de hoofdwerkmap: de sleutel van AgentParents.
	main string
	// baseCommit is de top van de basis (HEAD van de hoofdwerkmap); oldBase het punt waar Branch van Parent afsplitste.
	baseCommit string
	oldBase    string
	plan       ChainRebasePlan
}

// ChainRebasePlan zegt wat Rebase onto voor de agent-worktree op path zou doen en of het nu kan. De worktree moet een branch
// hebben waarvan de app weet op welke agent-branch hij voortbouwt.
func (s *WorktreeService) ChainRebasePlan(ctx context.Context, root, path string) (ChainRebasePlan, error) {
	if err := s.workspace.require(root); err != nil {
		return ChainRebasePlan{}, err
	}

	found, err := s.chainRebasePlan(ctx, root, path)
	if err != nil {
		return ChainRebasePlan{}, err
	}

	return found.plan, nil
}

func (s *WorktreeService) chainRebasePlan(ctx context.Context, root, path string) (chainRebaseContext, error) {
	runner := s.workspace.git

	worktrees, err := runner.Worktrees(ctx, root)
	if err != nil {
		return chainRebaseContext{}, toError(err)
	}
	var found chainRebaseContext
	var branch string
	var locked bool
	for _, wt := range worktrees {
		if !wt.Bare && !wt.Prunable && samePath(wt.Path, path) {
			found.worktree, branch, locked = wt.Path, wt.Branch, wt.Locked
		}
	}
	if found.worktree == "" {
		return chainRebaseContext{}, invalidArgument("not a worktree of this repository: " + cutText(path, 200))
	}
	// Midden in een rebase staat HEAD los; de branch die hij opbouwt staat dan in de rebase zelf.
	op, opErr := s.workspace.operation(ctx, found.worktree)
	busy := opErr == nil && op.Kind != git.OperationNone
	if branch == "" && busy && op.Kind == git.OperationRebase {
		branch = op.HeadName
	}
	if branch == "" {
		return chainRebaseContext{}, &Error{Code: CodeDetached}
	}
	found.main = worktrees[0].Path

	parents, err := s.parents.AgentParents(found.main)
	if err != nil {
		return chainRebaseContext{}, toError(err)
	}
	parent := parents[branch]
	if parent == "" {
		return chainRebaseContext{}, &Error{Code: CodeNotFound, Detail: "no parent branch known for " + branch}
	}

	base, err := runner.Head(ctx, root)
	if err != nil {
		return chainRebaseContext{}, toError(err)
	}
	if base.Detached || base.Unborn || base.Branch == "" {
		return chainRebaseContext{}, &Error{Code: CodeDetached}
	}
	found.baseCommit = base.Commit

	head, err := runner.Head(ctx, found.worktree)
	if err != nil {
		return chainRebaseContext{}, toError(err)
	}
	if head.Detached {
		out, err := runner.Read(ctx, found.worktree, "rev-parse", "--verify", "refs/heads/"+branch)
		if err != nil {
			return chainRebaseContext{}, toError(err)
		}
		head.Commit = strings.TrimSpace(string(out))
	}

	plan := ChainRebasePlan{Branch: branch, Parent: parent, Base: base.Branch, Head: head.Commit, Commits: []ChainRebaseCommit{}, Blockers: []string{}}
	block := func(reason string) { plan.Blockers = append(plan.Blockers, reason) }

	branches, err := runner.Branches(ctx, root)
	if err != nil {
		return chainRebaseContext{}, toError(err)
	}
	parentCommit := ""
	for _, b := range branches {
		if !b.Remote && b.Name == parent {
			parentCommit = b.Commit
		}
	}

	switch {
	case parentCommit == "":
		block("The parent branch " + parent + " no longer exists, so there is no way to tell where " + branch + " starts")
	case !s.parentPending(ctx, root, base.Commit, parent, branch, branches):
		block("Nothing to rebase: " + parent + " is already in " + base.Branch)
	}

	if parentCommit != "" && !busy {
		s.planCommits(ctx, &found, &plan, parentCommit, block)
	}

	if status, err := runner.Status(ctx, found.worktree); err != nil {
		// Niet weten of er wijzigingen zijn, is geen reden om ze te riskeren.
		block("The state of the worktree could not be read")
	} else {
		for _, f := range status.Files {
			if f.Conflict != git.ConflictNone || f.Staged != "" || (f.Unstaged != "" && f.Unstaged != git.ChangeUntracked) {
				block("The worktree has uncommitted changes")

				break
			}
		}
	}
	if busy {
		block("A " + string(op.Kind) + " is already in progress in the worktree")
	}
	if locked || (s.terminals != nil && s.terminals.runsIn(found.worktree)) {
		block("An agent is running in the worktree: stop it first")
	}

	found.plan = plan

	return found, nil
}

// planCommits vult de eigen commits van de agent-branch in: alles na het punt waar hij van parentCommit afsplitste.
func (s *WorktreeService) planCommits(ctx context.Context, found *chainRebaseContext, plan *ChainRebasePlan, parentCommit string, block func(string)) {
	runner := s.workspace.git

	oldBase, err := runner.MergeBase(ctx, found.worktree, parentCommit, plan.Head)
	if err != nil {
		block("The branch " + plan.Branch + " has no common history with " + plan.Parent)

		return
	}
	found.oldBase = oldBase

	out, err := runner.Read(ctx, found.worktree, "rev-list", "--reverse", "--topo-order", "^"+oldBase, plan.Head)
	if err != nil {
		block("The commits of " + plan.Branch + " could not be read")

		return
	}
	oldest := strings.Fields(string(out))
	if len(oldest) == 0 {
		block(plan.Branch + " has no commits of its own")

		return
	}

	rng, err := runner.RebaseRange(ctx, found.worktree, oldest[0], maxRebaseCommits)
	switch {
	case errors.Is(err, git.ErrMergeInRange):
		block("The commits contain a merge commit, which a rebase does not rebuild")

		return
	case errors.Is(err, git.ErrRangeTooLong):
		block("Too many commits to rebase")

		return
	case err != nil:
		block("The commits of " + plan.Branch + " could not be read")

		return
	}
	for _, c := range rng.Commits {
		plan.Commits = append(plan.Commits, ChainRebaseCommit{Hash: c.Hash, Subject: c.Subject, Pushed: c.Pushed})
	}
}

// ChainRebase speelt de eigen commits van de agent-branch in de worktree op path opnieuw af op de basis en wist de
// koppeling met de ouder. head is Head uit ChainRebasePlan. Zijn er gepushte commits bij, dan herschrijft dit ze, en dat mag
// alleen met allowPushed. Stopt git voor een conflict, dan is de fout conflict en loopt de rebase nog in de worktree van de
// agent; de koppeling blijft dan staan tot hij af is.
//
// Er is (nog) geen Undo-regel: de Undo-opslag is per geopende repository, en de worktree van de agent is dat meestal niet.
// De oude top van de branch blijft bereikbaar via de reflog, en het vangnet (een snapshot) bewaart het werk.
func (s *WorktreeService) ChainRebase(ctx context.Context, root, path, head string, allowPushed bool) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	found, err := s.chainRebasePlan(ctx, root, path)
	if err != nil {
		return err
	}
	plan := found.plan
	if len(plan.Blockers) > 0 {
		return &Error{Code: CodeUnsupported, Detail: plan.Blockers[0]}
	}
	if plan.Head != head {
		return &Error{Code: CodeRebaseStale}
	}
	if !allowPushed {
		for _, c := range plan.Commits {
			if c.Pushed {
				return &Error{Code: CodePushedCommits}
			}
		}
	}

	s.workspace.safetySnapshot(ctx, found.worktree, SnapshotRebase)

	runner := s.workspace.git
	if err := s.workspace.conflictOr(ctx, found.worktree, runner.RebaseOnto(ctx, found.worktree, found.baseCommit, found.oldBase, plan.Branch)); err != nil {
		return err
	}

	// Lukt het wissen niet, dan staat de koppeling er nog: de gebruiker ziet het en kan het opnieuw proberen.
	if err := s.parents.SetAgentParent(found.main, plan.Branch, ""); err != nil {
		return toError(err)
	}

	return nil
}
