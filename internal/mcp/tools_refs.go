package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

// Tags maken, branches hernoemen en verwijderen, en de huidige branch rebasen.
//
// Besluiten:
//   - Een eigen groep, standaard uit: verwijderen hoort niet stilzwijgend bij "wisselen en maken", dat al aan kan staan.
//   - delete_branch forceert nooit. Een branch met commits die nergens anders staan, verwijdert alleen de gebruiker.
//   - rebase hoort bij de groep van fixup en absorb en volgt dezelfde regel: een commit die op een remote branch staat,
//     herschrijft de MCP niet.

const groupRefs = "refs"

// refTools zijn er alleen met een BranchService.
func (t *Tools) refTools() []tool {
	if t.services.Branches == nil {
		return nil
	}

	branch := stringProperty("Name of a local branch")
	list := []tool{
		{
			Tool: Tool{
				Name: "create_tag",
				Description: "Create a tag on HEAD or another commit: lightweight, or annotated when you give a message. Tags are never signed or moved, " +
					"and stay local until the user pushes them." + confirmNote2,
				InputSchema: schema(map[string]any{
					"name":    stringProperty("Name of the new tag"),
					"target":  stringProperty("A branch, tag or commit hash; HEAD if left out"),
					"message": stringProperty("Makes an annotated tag with this message"),
				}, "name"),
			},
			group: groupRefs,
			run:   t.createTag,
		},
		{
			Tool: Tool{
				Name:        "rename_branch",
				Description: "Rename a local branch. A branch on a remote keeps its old name there." + confirmNote2,
				InputSchema: schema(map[string]any{"name": branch, "new_name": stringProperty("The new name")}, "name", "new_name"),
			},
			group: groupRefs,
			run:   t.renameBranch,
		},
		{
			Tool: Tool{
				Name: "delete_branch",
				Description: "Delete a local branch whose commits are also in HEAD or on its upstream. It never forces: a branch with commits that are " +
					"nowhere else is refused, and only the user deletes that, from the app. Remote branches are left alone. The user can undo it." + confirmNote2,
				InputSchema: schema(map[string]any{"name": branch}, "name"),
				Destructive: true,
			},
			group: groupRefs,
			run:   t.deleteBranch,
		},
	}

	if t.services.Operations != nil && t.services.Changes != nil {
		list = append(list, tool{
			Tool: Tool{
				Name: "rebase",
				Description: "Replay the commits of the current branch on top of another branch or tag, without interaction. It needs a clean working tree and " +
					"never rewrites a commit that is on a remote branch. Merge commits in the range are left out. On conflicts the rebase stays in progress: " +
					"resolve the files, stage_files them and use continue_operation." + confirmNote2,
				InputSchema: schema(map[string]any{"onto": stringProperty("The branch or tag to rebase onto")}, "onto"),
				Destructive: true,
			},
			group: groupRebase,
			run:   t.rebaseCurrent,
		})
	}

	return list
}

func (t *Tools) createTag(ctx context.Context, c call) (any, error) {
	var in struct {
		Name    string `json:"name"`
		Target  string `json:"target"`
		Message string `json:"message"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	// De tag komt op precies de commit die de vraag noemt, ook als de branch intussen verschuift.
	hash, err := t.services.Branches.CommitOf(ctx, c.root, strings.TrimSpace(in.Target))
	if err != nil {
		return nil, err
	}

	message := strings.TrimSpace(in.Message)
	request := ConfirmRequest{Title: fmt.Sprintf("Create tag %s on %s", in.Name, git.ShortHash(hash))}
	if message != "" {
		request.Details = strings.Split(message, "\n")
	}

	return t.act(ctx, c, groupRefs, "create_tag", request, func() (any, error) {
		if err := t.services.Branches.CreateTag(ctx, c.root, services.TagRequest{Name: in.Name, Hash: hash, Message: message}); err != nil {
			return nil, err
		}

		return fmt.Sprintf("Created tag %s on %s.", safeText(in.Name), git.ShortHash(hash)), nil
	})
}

// localBranch zoekt lokale branch name op.
func (t *Tools) localBranch(ctx context.Context, root, name string) (services.BranchInfo, error) {
	list, err := t.services.Branches.List(ctx, root)
	if err != nil {
		return services.BranchInfo{}, err
	}
	at := slices.IndexFunc(list.Branches, func(b services.BranchInfo) bool { return !b.Remote && b.Name == name })
	if at < 0 {
		return services.BranchInfo{}, toolError(fmt.Sprintf("There is no local branch %q; see list_branches.", name))
	}

	return list.Branches[at], nil
}

// sameTip weigert als de branch intussen verschoof of verdween.
func (t *Tools) sameTip(root, name, commit string) func(context.Context) error {
	return func(ctx context.Context) error {
		now, err := t.localBranch(ctx, root, name)
		if err != nil || now.Commit != commit {
			return errChangedDuringConfirm
		}

		return nil
	}
}

func (t *Tools) renameBranch(ctx context.Context, c call) (any, error) {
	var in struct {
		Name    string `json:"name"`
		NewName string `json:"new_name"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	branch, err := t.localBranch(ctx, c.root, in.Name)
	if err != nil {
		return nil, err
	}

	request := ConfirmRequest{Title: fmt.Sprintf("Rename branch %s to %s", in.Name, in.NewName)}
	if branch.Upstream != "" {
		request.Details = []string{branch.Upstream + " keeps its name."}
	}

	return t.actGuarded(ctx, c, groupRefs, "rename_branch", request, t.sameTip(c.root, in.Name, branch.Commit), func() (any, error) {
		if err := t.services.Branches.Rename(ctx, c.root, in.Name, in.NewName); err != nil {
			return nil, err
		}

		return fmt.Sprintf("Renamed %s to %s.", safeText(in.Name), safeText(in.NewName)), nil
	})
}

func (t *Tools) deleteBranch(ctx context.Context, c call) (any, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	branch, err := t.localBranch(ctx, c.root, in.Name)
	if err != nil {
		return nil, err
	}
	if branch.Current {
		return nil, toolError("That is the current branch; switch to another one first.")
	}
	// Vooraf, zodat de gebruiker niets hoeft goed te keuren dat toch geweigerd wordt.
	merged, err := t.services.Branches.Merged(ctx, c.root, in.Name)
	if err != nil {
		return nil, err
	}
	if !merged {
		return nil, toolError(fmt.Sprintf("%s has commits that are not in HEAD or on its upstream; only the user deletes it, from the app.", in.Name))
	}

	request := ConfirmRequest{
		Title:   "Delete branch " + in.Name,
		Details: []string{"It points at " + git.ShortHash(branch.Commit) + ": " + branch.Subject},
		Danger:  true,
	}
	if branch.Upstream != "" {
		request.Details = append(request.Details, branch.Upstream+" stays.")
	}

	return t.actGuarded(ctx, c, groupRefs, "delete_branch", request, t.sameTip(c.root, in.Name, branch.Commit), func() (any, error) {
		if err := t.services.Branches.Delete(ctx, c.root, in.Name, false); err != nil {
			return nil, err
		}

		return fmt.Sprintf("Deleted %s (it was at %s). The user can undo it with undo_action.", safeText(in.Name), git.ShortHash(branch.Commit)), nil
	})
}

func (t *Tools) rebaseCurrent(ctx context.Context, c call) (any, error) {
	var in struct {
		Onto string `json:"onto"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	status, err := t.services.Changes.Status(ctx, c.root)
	if err != nil {
		return nil, err
	}
	staged, unstaged, conflicted := split(status.Files)
	switch {
	case status.Operation.Kind != services.OperationNone:
		return nil, toolError(fmt.Sprintf("A %s is in progress; finish that first.", status.Operation.Kind))
	case status.Head.Branch == "":
		return nil, toolError("HEAD is detached; switch to the branch to rebase first.")
	case len(staged)+len(conflicted) > 0 || slices.ContainsFunc(unstaged, func(f fileChange) bool { return f.Change != string(services.ChangeUntracked) }):
		return nil, toolError("A rebase needs a clean working tree; commit or stash the changes first.")
	}

	plan, err := t.services.Operations.ReplayPlan(ctx, c.root, in.Onto)
	if err != nil {
		return nil, err
	}
	if plan.Behind == 0 {
		return nil, toolError(fmt.Sprintf("Nothing to do: %s already holds everything of %s.", status.Head.Branch, in.Onto))
	}
	if slices.ContainsFunc(plan.Commits, func(commit services.ReplayCommit) bool { return commit.Published }) {
		return nil, toolError("The rebase would rewrite commits that are already on a remote branch. Only the user does that, from the app.")
	}

	merges := 0
	var details []string
	for _, commit := range plan.Commits {
		if commit.Merge {
			merges++

			continue
		}
		details = append(details, git.ShortHash(commit.Hash)+" "+commit.Subject)
	}
	replayed := len(details)
	details = append([]string{fmt.Sprintf("Replays %d of your commits, which get new hashes:", replayed)}, details...)
	if merges > 0 {
		details = append(details, fmt.Sprintf("%d merge commits are left out.", merges))
	}

	request := ConfirmRequest{Title: fmt.Sprintf("Rebase %s onto %s", status.Head.Branch, in.Onto), Details: details, Danger: true}
	sameBranch := t.stateGuard(c.root, branchFingerprint, status)
	guard := func(ctx context.Context) error {
		if err := sameBranch(ctx); err != nil {
			return err
		}
		again, err := t.services.Operations.ReplayPlan(ctx, c.root, in.Onto)
		if err != nil {
			return err
		}
		if again.Head != plan.Head || again.Onto != plan.Onto {
			return errChangedDuringConfirm
		}

		return nil
	}

	return t.actGuarded(ctx, c, groupRebase, "rebase", request, guard, func() (any, error) {
		// De vraag zegt dat merges wegvallen, dus ook met rebase.rebaseMerges.
		if err := t.services.Operations.Rebase(git.WithLinearRebase(ctx), c.root, in.Onto); err != nil {
			return nil, err
		}

		return fmt.Sprintf("Done: rebased %s onto %s. The user can undo it with undo_action.", status.Head.Branch, safeText(in.Onto)), nil
	})
}
