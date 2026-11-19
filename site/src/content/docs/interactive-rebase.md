---
title: Clean up your commits (interactive rebase)
description: Interactive rebase lets you reorder, reword, combine and drop recent commits before you share them.
---

## The problem

Your branch has the commits you actually made: *"wip"*, *"fix typo"*, *"fix typo again"*, *"actually
fix it"*. Nobody reviewing your work benefits from that trail. You want three commits that each tell
one clear story.

## The idea

**Rebase** rewrites a series of commits. **Interactive** means you decide what happens to each
one. In the terminal that means editing a text file full of `pick` lines. Here you do it by dragging.

For each commit after the starting point you choose:

| Action | What happens |
|---|---|
| **Pick** | Keep the commit as it is |
| **Reword** | Keep the changes, write a new message |
| **Squash** | Merge the commit into the one above it, and combine the messages |
| **Drop** | Remove the commit and its changes |

You can also change the order by dragging the commits up or down.

## How to use it

1. Open **History**, right-click the commit **below** the ones you want to change, and choose
   **Interactive rebase from here…**. That commit stays as it is; everything after it is up for
   editing.
2. Drag commits into the order you want and set an action on each. The list is oldest first. Commits
   that will be squashed are shown joined to the one they merge into, and dropped commits are struck
   through.
3. Confirm. The app does the rebase.
4. If git stops because of a conflict, the bar at the top takes over and you resolve it in the
   merge editor. Afterwards, **Undo** puts the branch back exactly as it was.

## Rules of thumb

- **Only rewrite commits you haven't shared.** Rebase gives commits new identities. If others have
  already pulled the old ones, their copies and yours no longer match, and you'd have to force-push.
- **Small steps.** Squash first, reword later. It is easier to follow what you did.

## Safety

Before an interactive rebase the app saves a [snapshot](../lost-and-found/) of your uncommitted work,
and the old state of the branch stays in the reflog. **Undo** (`Ctrl+Shift+Z`) restores the branch to
before the rebase.

## Under the hood

The app runs `git rebase -i`, but supplies the todo file itself through `GIT_SEQUENCE_EDITOR`
instead of opening an editor, and the new messages through `GIT_EDITOR`.

## Related

Cherry-pick, revert and reset change history in other ways, one commit at a time. Each is
explained in the [glossary](../glossary/).
