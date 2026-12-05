package mcp

import (
	"context"
	"fmt"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

// Acties op stashes en op de geschiedenis (cherry-pick en revert), en ongedaan maken. Elk vraagt
// toestemming in de app en alleen als de gebruiker de groep aanzette, zoals de acties in tools.go.

const (
	groupStash   = "stash"
	groupHistory = "history"
	groupUndo    = "undo"

	// maxUndoListed: zoveel acties toont list_undo; de service bewaart er toch maar 30.
	maxUndoListed = 30

	confirmNote2 = " Needs the user's approval in the app, and must be turned on in its settings."
)

// stashActionTools zijn er alleen met een StashService.
func (t *Tools) stashActionTools() []tool {
	if t.services.Stashes == nil {
		return nil
	}
	hash := stringProperty("The hash of the stash, from list_stashes (at least 4 characters)")

	return []tool{
		{
			Tool: Tool{
				Name:        "stash_push",
				Description: "Put the staged and unstaged changes away in a new stash, which leaves the working tree clean. Untracked files stay unless untracked is true. With paths only those files go into the stash, untracked ones included, and everything else stays as it is." + confirmNote2,
				InputSchema: schema(map[string]any{
					"message":   stringProperty("A message for the stash; git makes one if left out"),
					"untracked": map[string]any{"type": "boolean", "description": "Put untracked files in the stash too; ignored with paths"},
					"paths":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Stash only these files, as get_status names them"},
				}),
			},
			group: groupStash,
			run:   t.stashPush,
		},
		{
			Tool: Tool{
				Name:        "stash_apply",
				Description: "Put a stash back in the working tree. With pop: true the stash is dropped afterwards. With conflicts the stash stays, and the user resolves them in the app." + confirmNote2,
				InputSchema: schema(map[string]any{
					"hash": hash,
					"pop":  map[string]any{"type": "boolean", "description": "Drop the stash after applying it"},
				}, "hash"),
			},
			group: groupStash,
			run:   t.stashApply,
		},
		{
			Tool: Tool{
				Name:        "stash_drop",
				Description: "Throw a stash away. The user can bring it back with Undo in the app (or undo_action)." + confirmNote2,
				InputSchema: schema(map[string]any{"hash": hash}, "hash"),
			},
			group: groupStash,
			run:   t.stashDrop,
		},
	}
}

// historyActionTools zijn er alleen met een OperationService.
func (t *Tools) historyActionTools() []tool {
	if t.services.Operations == nil {
		return nil
	}
	note := confirmNote2 + " On conflicts the operation stays in progress; resolve it in the app, or in the files followed by stage_files and continue_operation."
	hash := map[string]any{
		"hash":     stringProperty("The commit hash"),
		"mainline": map[string]any{"type": "integer", "minimum": 1, "description": "Only for a merge commit, and required there: the parent to compare with; 1 is the branch it was merged into"},
	}

	return []tool{
		{
			Tool: Tool{
				Name:        "cherry_pick",
				Description: "Apply the changes of one commit on top of the current branch, as a new commit." + note,
				InputSchema: schema(hash, "hash"),
			},
			group: groupHistory,
			run:   t.cherryPick,
		},
		{
			Tool: Tool{
				Name:        "revert",
				Description: "Make a new commit on the current branch that undoes one commit." + note,
				InputSchema: schema(hash, "hash"),
			},
			group: groupHistory,
			run:   t.revert,
		},
	}
}

// undoTools zijn er alleen met een UndoService.
func (t *Tools) undoTools() []tool {
	if t.services.Undo == nil {
		return nil
	}

	return []tool{
		{
			Tool: Tool{
				Name:        "list_undo",
				Description: "The actions of the open repository that can be undone (commits, merges, pulls, cherry-picks, dropped stashes, discarded files, deleted branches, resets), newest first, each with its id and whether it can still be undone.",
				InputSchema: schema(nil),
				ReadOnly:    true,
			},
			run: t.listUndo,
		},
		{
			Tool: Tool{
				Name:        "undo_action",
				Description: "Undo one action from list_undo. It refuses when that is no longer safe, for example when HEAD has moved since." + confirmNote2,
				InputSchema: schema(map[string]any{"id": stringProperty("The id of the action, from list_undo")}, "id"),
			},
			group: groupUndo,
			run:   t.undoAction,
		},
	}
}

// --- Stashes ---

func (t *Tools) stashPush(ctx context.Context, c call) (any, error) {
	var in struct {
		Message   string   `json:"message"`
		Untracked bool     `json:"untracked"`
		Paths     []string `json:"paths"`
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
	case len(conflicted) > 0:
		return nil, toolError("There are unresolved conflicts; the user resolves them in the app first.")
	case status.Operation.Kind != services.OperationNone:
		return nil, toolError(fmt.Sprintf("A %s is in progress; the user continues it in the app.", status.Operation.Kind))
	}

	selected := make(map[string]bool, len(in.Paths))
	for _, p := range in.Paths {
		selected[p] = true
	}
	untracked := in.Untracked || len(in.Paths) > 0

	var paths []string
	seen := map[string]bool{}
	for _, f := range append(staged, unstaged...) {
		if (f.Change == string(services.ChangeUntracked) && !untracked) || seen[f.Path] || (len(selected) > 0 && !selected[f.Path]) {
			continue
		}
		seen[f.Path] = true
		paths = append(paths, f.Path)
	}
	for _, p := range in.Paths {
		if !seen[p] {
			return nil, toolError(fmt.Sprintf("%q has no changes; see get_status.", p))
		}
	}
	if len(paths) == 0 {
		return nil, toolError("There is nothing to stash; see get_status.")
	}

	request := ConfirmRequest{Title: "Stash " + countFiles(len(paths)), Details: listPaths(paths)}
	if message := strings.TrimSpace(in.Message); message != "" {
		request.Details = append([]string{message, ""}, request.Details...)
	}

	return t.actGuarded(ctx, c, groupStash, "stash_push", request, t.stateGuard(c.root, stashFingerprint(untracked), status), func() (any, error) {
		push := func() (services.Stash, error) {
			if len(selected) > 0 {
				return t.services.Stashes.PushPaths(ctx, c.root, in.Message, paths)
			}

			return t.services.Stashes.Push(ctx, c.root, in.Message, in.Untracked)
		}
		stash, err := push()
		if err != nil {
			return nil, err
		}

		return map[string]any{"stashed": countFiles(len(paths)), "hash": stash.Hash, "message": stash.Message}, nil
	})
}

func stashName(stash services.Stash) string {
	if stash.Message != "" {
		return stash.Message
	}

	return git.ShortHash(stash.Hash)
}

func (t *Tools) stashApply(ctx context.Context, c call) (any, error) {
	var in struct {
		Hash string `json:"hash"`
		Pop  bool   `json:"pop"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	stash, err := t.findStash(ctx, c.root, in.Hash)
	if err != nil {
		return nil, err
	}
	files, err := t.services.Stashes.Files(ctx, c.root, stash.Hash)
	if err != nil {
		return nil, err
	}

	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}

	title := "Apply stash \"" + stashName(stash) + "\""
	if in.Pop {
		title += " and drop it"
	}
	request := ConfirmRequest{Title: title, Details: append([]string{countFiles(len(paths)) + ":"}, listPaths(paths)...)}

	return t.act(ctx, c, groupStash, "stash_apply", request, func() (any, error) {
		if err := t.services.Stashes.Apply(ctx, c.root, stash.Index, stash.Hash, in.Pop); err != nil {
			return nil, err
		}
		if in.Pop {
			return "Applied the stash and dropped it.", nil
		}

		return "Applied the stash; it is still in the list.", nil
	})
}

func (t *Tools) stashDrop(ctx context.Context, c call) (any, error) {
	var in struct {
		Hash string `json:"hash"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	stash, err := t.findStash(ctx, c.root, in.Hash)
	if err != nil {
		return nil, err
	}

	// Terug te halen met Undo, dus geen Danger.
	request := ConfirmRequest{Title: "Drop stash \"" + stashName(stash) + "\"", Details: []string{"Can be undone with Undo in the app."}}

	return t.act(ctx, c, groupStash, "stash_drop", request, func() (any, error) {
		if err := t.services.Stashes.Drop(ctx, c.root, stash.Index, stash.Hash); err != nil {
			return nil, err
		}

		return "Dropped the stash. list_undo shows how to bring it back.", nil
	})
}

// --- Geschiedenis ---

// historyAction is de gedeelde kant van cherry_pick en revert.
func (t *Tools) historyAction(
	ctx context.Context,
	c call,
	toolName, verb string,
	run func(ctx context.Context, root, hash string) error,
	runMerge func(ctx context.Context, root, hash string, mainline int) error,
) (any, error) {
	var in struct {
		Hash     string `json:"hash"`
		Mainline int    `json:"mainline"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	details, err := t.services.History.Commit(ctx, c.root, in.Hash)
	if err != nil {
		return nil, err
	}
	switch merge := len(details.Parents) > 1; {
	case merge && (in.Mainline < 1 || in.Mainline > len(details.Parents)):
		return nil, toolError(fmt.Sprintf("That is a merge commit: give mainline, 1 to %d, the parent to compare with (1 is the branch it was merged into).", len(details.Parents)))
	case !merge && in.Mainline != 0:
		return nil, toolError("mainline is only for a merge commit.")
	}

	status, err := t.services.Changes.Status(ctx, c.root)
	if err != nil {
		return nil, err
	}
	if status.Operation.Kind != services.OperationNone {
		return nil, toolError(fmt.Sprintf("A %s is in progress; the user continues it in the app.", status.Operation.Kind))
	}

	target := status.Head.Branch
	if target == "" {
		target = "HEAD"
	}
	paths := make([]string, 0, len(details.Files))
	for _, f := range details.Files {
		paths = append(paths, f.Path)
	}

	request := ConfirmRequest{
		Title:   fmt.Sprintf("%s %s on %s", verb, git.ShortHash(details.Hash), target),
		Details: append([]string{details.Subject, "", countFiles(len(paths)) + ":"}, listPaths(paths)...),
	}
	if in.Mainline > 0 {
		request.Title = fmt.Sprintf("%s merge %s on %s", verb, git.ShortHash(details.Hash), target)
		parent := fmt.Sprintf("Compared with parent %d, %s", in.Mainline, git.ShortHash(details.Parents[in.Mainline-1]))
		request.Details = append([]string{parent}, request.Details...)
	}

	return t.actGuarded(ctx, c, groupHistory, toolName, request, t.stateGuard(c.root, syncFingerprint(false), status), func() (any, error) {
		var err error
		if in.Mainline > 0 {
			err = runMerge(ctx, c.root, details.Hash, in.Mainline)
		} else {
			err = run(ctx, c.root, details.Hash)
		}
		if err != nil {
			return nil, err
		}

		return fmt.Sprintf("Done: %s %s on %s.", strings.ToLower(verb), git.ShortHash(details.Hash), target), nil
	})
}

func (t *Tools) cherryPick(ctx context.Context, c call) (any, error) {
	return t.historyAction(ctx, c, "cherry_pick", "Cherry-pick", t.services.Operations.CherryPick, t.services.Operations.CherryPickMerge)
}

func (t *Tools) revert(ctx context.Context, c call) (any, error) {
	return t.historyAction(ctx, c, "revert", "Revert", t.services.Operations.Revert, t.services.Operations.RevertMerge)
}

// --- Ongedaan maken ---

func (t *Tools) listUndo(ctx context.Context, c call) (any, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return nil, err
	}

	items, err := t.services.Undo.List(ctx, c.root)
	if err != nil {
		return nil, err
	}
	if len(items) > maxUndoListed {
		items = items[:maxUndoListed]
	}
	if items == nil {
		items = []services.UndoItem{}
	}

	return items, nil
}

func (t *Tools) undoAction(ctx context.Context, c call) (any, error) {
	var in struct {
		ID string `json:"id"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	items, err := t.services.Undo.List(ctx, c.root)
	if err != nil {
		return nil, err
	}

	var item *services.UndoItem
	for i := range items {
		if items[i].ID == in.ID {
			item = &items[i]
		}
	}
	switch {
	case item == nil:
		return nil, toolError("There is no such action; see list_undo.")
	case item.Blocked != "":
		return nil, toolError("This can no longer be undone safely (" + item.Blocked + "); the user can look at it in the app.")
	}

	request := ConfirmRequest{Title: "Undo: " + item.Title}

	return t.act(ctx, c, groupUndo, "undo_action", request, func() (any, error) {
		if err := t.services.Undo.Undo(ctx, c.root, in.ID); err != nil {
			return nil, err
		}

		return "Undone: " + item.Title + ".", nil
	})
}
