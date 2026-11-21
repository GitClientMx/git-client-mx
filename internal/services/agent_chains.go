package services

import (
	"context"
	"log/slog"
	"maps"
	"strings"
	"sync"

	"git-client-mx/internal/git"
)

// Agent-ketens (roadmap 44): een agent die voortbouwt op het werk van een andere, voordat die in de
// basis zit. De nieuwe branch begint op de branch van de ander (agent/b op agent/a); de app onthoudt dat
// in zijn instellingen, toont de keten in de cockpit, en laat de merge van b pas toe als a erin zit:
// b bevat de commits van a, dus b mergen zou a ongezien en ongetest meenemen.

// AgentParents is waar de app onthoudt op welke branch een agent-branch begon: de instellingen.
type AgentParents interface {
	AgentParents(repository string) (map[string]string, error)
	SetAgentParent(repository, branch, parent string) error
}

// memoryParents bewaart de ketens alleen in het geheugen: zonder instellingen, zoals in tests.
type memoryParents struct {
	mu      sync.Mutex
	parents map[string]map[string]string
}

func (m *memoryParents) AgentParents(repository string) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return maps.Clone(m.parents[pathKey(repository)]), nil
}

func (m *memoryParents) SetAgentParent(repository, branch, parent string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := pathKey(repository)
	if m.parents == nil {
		m.parents = map[string]map[string]string{}
	}
	if m.parents[key] == nil {
		m.parents[key] = map[string]string{}
	}
	m.parents[key][branch] = parent

	return nil
}

// rememberParent onthoudt dat de nieuwe agent-branch begon op base, als dat een agent-branch is. Lukt het
// bewaren niet, dan werkt de agent toch; alleen toont de cockpit de keten dan niet.
func (s *WorktreeService) rememberParent(main, branch, base string) {
	if !strings.HasPrefix(base, agentBranchPrefix) || base == branch {
		return
	}

	if err := s.parents.SetAgentParent(main, branch, base); err != nil {
		slog.Warn("agent chain", "branch", branch, "parent", base, "error", err)
	}
}

// addChains vult bij de agent-worktrees in op welke branch ze begonnen, en of die nog niet in de basis zit.
func (s *WorktreeService) addChains(ctx context.Context, root, main, baseCommit string, branches []git.Branch, list *WorktreeList) {
	parents, err := s.parents.AgentParents(main)
	if err != nil || len(parents) == 0 {
		return
	}

	for i := range list.Worktrees {
		wt := &list.Worktrees[i]
		parent := parents[wt.Branch]
		if wt.Branch == "" || parent == "" {
			continue
		}

		wt.Parent, wt.ParentName = parent, parent
		for _, other := range list.Worktrees {
			if other.Branch == parent {
				wt.ParentName = other.Name
			}
		}
		wt.ParentPending = s.parentPending(ctx, root, baseCommit, parent, wt.Branch, branches)
	}
}

// parentPending zegt of de branch child nog commits van parent bevat die niet in de basis zitten. Daarvoor telt het punt waar
// child van parent afsplitste (hun merge-base), en niet de top van parent: landt parent als squash-merge, dan zit zijn top nooit
// in de basis, en bevat een agent die daarna met de hand of met Rebase onto op de basis is herbouwd, niets van parent meer.
// Bestaat parent niet meer, dan is hij opgeruimd nadat hij gemerged was, en houdt hij niets meer tegen.
func (s *WorktreeService) parentPending(ctx context.Context, root, baseCommit, parent, child string, branches []git.Branch) bool {
	if baseCommit == "" {
		return false
	}

	var parentTip, childTip string
	for _, b := range branches {
		switch {
		case b.Remote:
		case b.Name == parent:
			parentTip = b.Commit
		case b.Name == child:
			childTip = b.Commit
		}
	}
	if parentTip == "" {
		return false
	}

	// Het punt waar child afsplitste; kan dat niet bepaald worden, dan geldt de top van parent: dat houdt eerder tegen.
	point := parentTip
	if childTip != "" {
		if fork, err := s.workspace.git.MergeBase(ctx, root, parentTip, childTip); err == nil && fork != "" {
			point = fork
		}
	}
	merged, err := s.workspace.git.IsAncestor(ctx, root, point, baseCommit)

	return err == nil && !merged
}

// requireParentMerged weigert met CodeParentNotMerged als branch voortbouwt op een agent-branch die nog
// niet in HEAD van root zit. Een branch zonder ouder, of een andere dan een agent-branch, mag altijd.
func (s *WorktreeService) requireParentMerged(ctx context.Context, root, branch string) error {
	runner := s.workspace.git

	worktrees, err := runner.Worktrees(ctx, root)
	if err != nil || len(worktrees) == 0 {
		return toError(err)
	}
	parents, err := s.parents.AgentParents(worktrees[0].Path)
	if err != nil {
		return toError(err)
	}
	parent := parents[branch]
	if parent == "" {
		return nil
	}

	head, err := runner.Head(ctx, root)
	if err != nil {
		return toError(err)
	}
	branches, err := runner.Branches(ctx, root)
	if err != nil {
		return toError(err)
	}
	if s.parentPending(ctx, root, head.Commit, parent, branch, branches) {
		return &Error{Code: CodeParentNotMerged, Detail: parent}
	}

	return nil
}

// GuardMerges laat operations een merge van een agent-branch weigeren zolang de branch waarop hij voortbouwt
// nog niet gemerged is (zie requireParentMerged). Een functie en geen methode: Wails maakt van elke methode
// van een service een binding voor de frontend.
func GuardMerges(operations *OperationService, worktrees *WorktreeService) {
	operations.mergeGuard = worktrees.requireParentMerged
}
