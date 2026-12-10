package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
	"git-client-mx/internal/textutil"
)

// De groep rebase: wijzigingen in een eerdere commit opnemen (fixup en absorb) en een agent-branch opnieuw afspelen op de basis
// (chain_rebase). Elk herschrijft commits, dus elk vraagt toestemming in de app en alleen als de gebruiker de groep aanzette.
//
// Twee besluiten gelden voor alle drie:
//   - Een commit die al op een remote branch staat, herschrijft de MCP nooit. De app heeft daar een eigen schakelaar voor
//     (allowPushed) die de gebruiker zelf omzet; een agent krijgt hem niet.
//   - Elke actie neemt de `head` van het plan mee. Is de branch intussen verschoven, dan weigert de service, en de gebruiker ziet de
//     vraag pas als het plan nog klopt.
//
// Conflicten blijven bij de gebruiker: de rebase blijft dan lopen en de app toont hem.

const (
	groupRebase = "rebase"

	// minTargetLength: een korte hash moet minstens zo lang zijn om als doel te gelden.
	minTargetLength = 4
)

const pushedNote = "That commit is already on a remote branch, so this would rewrite published history. Only the user does that, from the app."

// rebaseTools zijn de tools van de groep; elke helft is er alleen met zijn service.
func (t *Tools) rebaseTools() []tool {
	var list []tool

	if t.services.Operations != nil {
		list = append(list, t.fixupTools()...)
	}
	if t.services.Worktrees != nil {
		list = append(list, t.chainRebaseTools()...)
	}

	return list
}

func (t *Tools) fixupTools() []tool {
	const note = " Needs the user's approval in the app, and must be turned on in its settings. Never rewrites a commit that is on a remote branch. " +
		"On conflicts the rebase stays in progress and the user resolves it in the app."
	headProperty := stringProperty("The head from the plan; refused when the branch has moved since")

	return []tool{
		{
			Tool: Tool{
				Name: "get_fixup_plan",
				Description: "For the staged changes: the recent commits they could be folded into (newest first, with how many of the touched lines each one last changed, " +
					"and whether it is already pushed) and the commit git blame suggests. The head in the answer goes into fixup.",
				InputSchema: schema(nil),
				ReadOnly:    true,
			},
			run:    t.getFixupPlan,
			output: services.FixupPlan{},
		},
		{
			Tool: Tool{
				Name: "fixup",
				Description: "Fold all staged changes into one earlier commit: a fixup commit plus an autosquash rebase. Unstaged changes stay as they are. " +
					"Call get_fixup_plan first and pass its head." + note,
				InputSchema: schema(map[string]any{
					"target": stringProperty("The commit to fold the staged changes into, from get_fixup_plan (at least 4 characters)"),
					"head":   headProperty,
				}, "target", "head"),
				Destructive: true,
			},
			group: groupRebase,
			run:   t.fixup,
		},
		{
			Tool: Tool{
				Name: "get_absorb_plan",
				Description: "For the staged changes: per hunk the commit it belongs to (the one that last changed the lines it touches), or why it does not belong to one. " +
					"The head in the answer goes into absorb.",
				InputSchema: schema(nil),
				ReadOnly:    true,
			},
			run:    t.getAbsorbPlan,
			output: services.AbsorbPlan{},
		},
		{
			Tool: Tool{
				Name: "absorb",
				Description: "Fold every staged hunk that belongs to one commit into that commit, as get_absorb_plan shows. What is not clear stays staged. " +
					"Call get_absorb_plan first and pass its head." + note,
				InputSchema: schema(map[string]any{"head": headProperty}, "head"),
				Destructive: true,
			},
			group: groupRebase,
			run:   t.absorb,
		},
	}
}

func (t *Tools) chainRebaseTools() []tool {
	path := stringProperty("Absolute path of the worktree of the agent branch, from list_worktrees")

	return []tool{
		{
			Tool: Tool{
				Name: "get_chain_rebase_plan",
				Description: "For an agent worktree that builds on another agent branch: what chain_rebase would replay (its own commits), onto which branch, " +
					"and what blocks it right now (uncommitted changes, a rebase in progress, a running agent). The head in the answer goes into chain_rebase.",
				InputSchema: schema(map[string]any{"path": path}, "path"),
				ReadOnly:    true,
			},
			output: services.ChainRebasePlan{},
			run:    t.getChainRebasePlan,
		},
		{
			Tool: Tool{
				Name: "chain_rebase",
				Description: "Replay the own commits of an agent branch onto the branch of the main worktree, after the branch it built on landed in a way that left its " +
					"commits out of the history (a squash or rebase merge). Afterwards the link with that branch is gone. Call get_chain_rebase_plan first and pass its head. " +
					"Needs the user's approval in the app, and must be turned on in its settings. Never rewrites a commit that is on a remote branch. " +
					"On conflicts the rebase stays in progress in that worktree and the user resolves it in the app.",
				InputSchema: schema(map[string]any{
					"path": path,
					"head": stringProperty("The head from the plan; refused when the branch has moved since"),
				}, "path", "head"),
				Destructive: true,
			},
			group: groupRebase,
			run:   t.chainRebase,
		},
	}
}

// --- Fixup ---

func (t *Tools) getFixupPlan(ctx context.Context, c call) (any, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return nil, err
	}

	return t.services.Operations.FixupPlan(ctx, c.root)
}

func (t *Tools) fixup(ctx context.Context, c call) (any, error) {
	var in struct {
		Target string `json:"target"`
		Head   string `json:"head"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if in.Head == "" {
		return nil, toolError("Pass the head from get_fixup_plan.")
	}

	// Het plan van nu: de gebruiker krijgt de vraag pas als het klopt met wat het model zag.
	plan, err := t.services.Operations.FixupPlan(ctx, c.root)
	if err != nil {
		return nil, err
	}
	if plan.Head != in.Head {
		return nil, &services.Error{Code: services.CodeRebaseStale}
	}

	target, err := pickCandidate(plan.Candidates, in.Target)
	if err != nil {
		return nil, err
	}
	if target.Pushed {
		return nil, toolError(pushedNote)
	}

	status, err := t.services.Changes.Status(ctx, c.root)
	if err != nil {
		return nil, err
	}
	staged, _, _ := split(status.Files)
	paths := make([]string, 0, len(staged))
	for _, f := range staged {
		paths = append(paths, f.Path)
	}

	request := ConfirmRequest{
		Title:   fmt.Sprintf("Fold the staged changes into %s", git.ShortHash(target.Hash)),
		Details: append([]string{safeText(target.Subject), "", "The commits after it are rewritten.", "", countFiles(len(paths)) + " staged:"}, listPaths(paths)...),
		Danger:  true,
	}

	return t.act(ctx, c, groupRebase, "fixup", request, func() (any, error) {
		if err := t.services.Operations.Fixup(ctx, c.root, target.Hash, in.Head, false); err != nil {
			return nil, err
		}

		return fmt.Sprintf("Done: folded the staged changes into %s. The user can undo it with undo_action.", git.ShortHash(target.Hash)), nil
	})
}

// pickCandidate zoekt de commit van een (korte) hash in de lijst van het plan.
func pickCandidate(candidates []services.FixupCandidate, hash string) (services.FixupCandidate, error) {
	hash = strings.ToLower(strings.TrimSpace(hash))
	if len(hash) < minTargetLength {
		return services.FixupCandidate{}, toolError(fmt.Sprintf("Give at least %d characters of a commit hash from get_fixup_plan.", minTargetLength))
	}

	var found []services.FixupCandidate
	for _, candidate := range candidates {
		if strings.HasPrefix(candidate.Hash, hash) {
			found = append(found, candidate)
		}
	}

	switch len(found) {
	case 0:
		return services.FixupCandidate{}, toolError("That commit is not among the candidates of get_fixup_plan; call it again.")
	case 1:
		return found[0], nil
	default:
		return services.FixupCandidate{}, toolError("That hash matches more than one candidate; give more characters.")
	}
}

// --- Absorb ---

func (t *Tools) getAbsorbPlan(ctx context.Context, c call) (any, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return nil, err
	}

	return t.services.Operations.AbsorbPlan(ctx, c.root)
}

func (t *Tools) absorb(ctx context.Context, c call) (any, error) {
	var in struct {
		Head string `json:"head"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if in.Head == "" {
		return nil, toolError("Pass the head from get_absorb_plan.")
	}

	plan, err := t.services.Operations.AbsorbPlan(ctx, c.root)
	if err != nil {
		return nil, err
	}
	if plan.Head != in.Head {
		return nil, &services.Error{Code: services.CodeRebaseStale}
	}

	// Per commit het aantal hunks, in de volgorde van het plan; de rest blijft staan.
	var order []string
	subjects := map[string]string{}
	counts := map[string]int{}
	left := 0
	for _, hunk := range plan.Hunks {
		if hunk.Target == "" {
			left++

			continue
		}
		if hunk.Pushed {
			return nil, toolError(pushedNote + " " + git.ShortHash(hunk.Target) + " is one of them; unstage those hunks, or let the user do it.")
		}
		if !slices.Contains(order, hunk.Target) {
			order = append(order, hunk.Target)
			subjects[hunk.Target] = hunk.Subject
		}
		counts[hunk.Target]++
	}
	if len(order) == 0 {
		return nil, toolError("No staged hunk belongs to one commit, so there is nothing to absorb. get_absorb_plan says why per hunk.")
	}

	details := []string{"Every hunk goes into the commit that last changed its lines:", ""}
	for _, target := range order {
		details = append(details, fmt.Sprintf("%s %s (%s)", git.ShortHash(target), safeText(subjects[target]), countHunks(counts[target])))
	}
	if left > 0 {
		details = append(details, "", fmt.Sprintf("%s stay staged: they do not belong to one commit.", countHunks(left)))
	}
	details = append(details, "", "The commits after the oldest of these are rewritten.")

	request := ConfirmRequest{Title: fmt.Sprintf("Absorb the staged changes into %d %s", len(order), textutil.Plural(len(order), "commit", "commits")), Details: details, Danger: true}

	return t.act(ctx, c, groupRebase, "absorb", request, func() (any, error) {
		if err := t.services.Operations.Absorb(ctx, c.root, in.Head, false); err != nil {
			return nil, err
		}

		return fmt.Sprintf("Done: absorbed %s into %d %s. The user can undo it with undo_action.",
			countHunks(len(plan.Hunks)-left), len(order), textutil.Plural(len(order), "commit", "commits")), nil
	})
}

func countHunks(n int) string {
	if n == 1 {
		return "1 hunk"
	}

	return fmt.Sprintf("%d hunks", n)
}

// --- Rebase onto voor een agent-keten ---

func (t *Tools) getChainRebasePlan(ctx context.Context, c call) (any, error) {
	var in struct {
		Path string `json:"path"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	return t.services.Worktrees.ChainRebasePlan(ctx, c.root, in.Path)
}

func (t *Tools) chainRebase(ctx context.Context, c call) (any, error) {
	var in struct {
		Path string `json:"path"`
		Head string `json:"head"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if in.Head == "" {
		return nil, toolError("Pass the head from get_chain_rebase_plan.")
	}

	plan, err := t.services.Worktrees.ChainRebasePlan(ctx, c.root, in.Path)
	if err != nil {
		return nil, err
	}
	if len(plan.Blockers) > 0 {
		return nil, toolError("This cannot be done now: " + strings.Join(plan.Blockers, "; ") + ".")
	}
	if plan.Head != in.Head {
		return nil, &services.Error{Code: services.CodeRebaseStale}
	}
	for _, commit := range plan.Commits {
		if commit.Pushed {
			return nil, toolError(pushedNote + " " + git.ShortHash(commit.Hash) + " is one of them.")
		}
	}

	details := []string{fmt.Sprintf("%s was built on %s, which is not in %s. Its own commits are replayed:", plan.Branch, plan.Parent, plan.Base), ""}
	for _, commit := range plan.Commits {
		details = append(details, git.ShortHash(commit.Hash)+" "+safeText(commit.Subject))
	}
	details = append(details, "", "The link with "+plan.Parent+" is removed afterwards.")

	request := ConfirmRequest{Title: fmt.Sprintf("Replay %s onto %s", plan.Branch, plan.Base), Details: details, Danger: true}

	// De basis is de branch van de hoofdwerkmap; de service kijkt alleen of de agent-branch niet verschoof.
	guard := t.stateGuard(c.root, branchFingerprint, services.Status{Head: services.Head{Branch: plan.Base}})

	return t.actGuarded(ctx, c, groupRebase, "chain_rebase", request, guard, func() (any, error) {
		if err := t.services.Worktrees.ChainRebase(ctx, c.root, in.Path, in.Head, false); err != nil {
			return nil, err
		}

		return fmt.Sprintf("Done: %s now sits on %s. The old tip stays reachable through the reflog of that worktree.", plan.Branch, plan.Base), nil
	})
}
