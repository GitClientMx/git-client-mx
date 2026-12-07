---
title: Get back what you lost (Lost & found)
description: Lost & found brings back commits that are on no branch anymore, and snapshots of uncommitted work, even after a hard reset.
---

## The problem

You ran a reset, deleted a branch, or finished a rebase and now a commit you needed has
disappeared. Or you discarded changes you hadn't committed yet. Git rarely deletes anything
straight away, but it also doesn't tell you where things went.

## Two safety nets

Open **Lost & found** from the **Look up** menu. It has two tabs: **Commits** and **Saved work**.

### 1. Commits that are on no branch

Git keeps a private diary of where `HEAD` and your branches pointed, called the **reflog**. Every
checkout, commit, reset and rebase adds a line. Lost & found shows the last 30 days of that diary
as a readable list, grouped per day.

A commit that no branch or tag leads to anymore is marked **Lost**, and the tab shows how many there are. Pick it and the page says: *"This commit is on no branch or tag.
Git cleans up such commits after a while; restore it to keep it."* The buttons are in the bar at the bottom. Choose **Restore as
branch…**, then give the branch a name. The commit is now safe, and you can look at it, merge it or
cherry-pick it.

![Lost & found with the reflog on the left, a commit marked Lost selected, and the buttons Restore as branch and Reset main to here](../../assets/screenshots/lost-found.png)

Too many lines? **Only lost commits** hides everything that is still on a branch.

The list also has the `HEAD` of your other worktrees, named like *worktree agent-1*. That is where you find commits made in another worktree on a detached `HEAD`, such as an agent that was left on a loose commit, and what that worktree did before. Choose it in the filter next to the list to see only that worktree.

### 2. Snapshots of uncommitted work

The reflog only knows about commits. Changes you hadn't committed never reach it, so a hard reset or
a discard would normally lose them for good. To close that gap the app takes a **snapshot** of your
uncommitted work:

- before a hard reset, a discard, a branch switch, an interactive rebase or removing a worktree,
- every ten minutes while a repository is open, for the repository and for its other worktrees too (also an agent's worktree that is not open as a tab),
- whenever you press **Take snapshot**.

Snapshots are kept for seven days, under the **Saved work** tab. Each one lists the files it holds
and when it was taken, and you can put its files back with **Restore these files**. Even a `reset --hard` or `clean` that you typed in
a terminal, outside the app, can be undone from here, as long as the repository was open when the
snapshot was taken.

You can change both numbers under **Settings > Sync and snapshots > Snapshots**: the interval (1 to 120 minutes,
default 10) and how long snapshots are kept (1 to 90 days, default 7). A change applies at once.
Worktrees whose folder is gone are skipped.

![The Saved work tab with one snapshot selected, listing the two files it holds and the changes in them, and a Restore these files button](../../assets/screenshots/snapshots.png)

To get rid of one snapshot, select it and press **Delete…**. The app asks first: a deleted snapshot
can't be restored, and Undo doesn't bring it back. Your working folder and your other snapshots are
not touched. Git removes the files themselves a little later, when it next cleans up.

## Get something back, on one page

Under [**Dossiers**](../dossiers/#get-something-back) → **Get something back** the same safety nets, Undo and the snapshots, are on one timeline per day. Above it:

- **Search** finds a moment by file name or by message. Every word you type must occur: in the title, in the names of the files a snapshot saved
  (the first ones it lists), in what the agent was asked then, or, for a lost commit, in its hash and message. Capitals do not matter.

Pick a moment, then a file in it. The diff shows what would come back. In the decision bar, next to the actions for the whole moment:

- **Copy old code** puts the text of that file, as it was then, on the clipboard. It changes nothing in your folder. For a binary or very large file there is no
  text to copy, and the app says so.
- **Restore `<file>`** puts only that file back. The current version is saved first, so **Undo** (`Ctrl+Shift+Z`) brings it back. It is off for a snapshot of
  another worktree: open that worktree as a tab to restore there.

The evidence column then also says whether an **agent edits the same file** (restoring replaces your copy, not the agent's) and which **tests stand next to
the file**, by name. That is a hint, not a list of everything that could break: run your tests after you restore.

## How it differs from Undo

`Ctrl+Shift+Z` undoes the **last action you took in the app**: a commit, a merge, a dropped stash.
Lost & found is for everything else: things you did in a terminal, things you did last week, and
things you only noticed were missing today.

Undo never writes over a file that git does not track, ignored files included. If putting things back would
do that, the entry is greyed out; move the file out of the way and try again.

### Redo

Changed your mind after an undo? Open the **Undo** menu in the top bar and pick the action under **Redo**,
or choose **Redo: *name of the action*** in the command palette. Redo works for actions that moved your branch:
commit, amend, fixup, split, merge, rebase, pull, cherry-pick, revert and reset. A hard reset that threw away
uncommitted changes has no Redo, and neither have the other kinds of action. An entry is greyed out, with the
reason, when you switched branches or moved on, when you changed what is staged (or, for a merge and the like,
any tracked file), or when a file that git does not track would be overwritten. Your next action that can be
undone empties the Redo list.

### Action timeline

**Action timeline…** at the bottom of the **Undo** menu (or **Show action timeline** in the command palette) lists
everything you can still undo or redo, in order, newest at the top. Actions above **Now** were undone and have a
**Redo** button; actions below it have an **Undo** button. A button that is off says why next to the action. An undone
action that has no Redo leaves the timeline.

## Under the hood

The commit list is `git reflog`, with a check per commit whether any branch or tag still reaches
it. **Restore as branch…** is `git branch <name> <hash>`. A snapshot is a commit that git creates
for the working tree without moving any branch, kept under its own reference, so your history stays
clean.

## When it goes wrong

- **The commit isn't in the list.** The reflog only covers this machine, and only the last 30 days.
  A clone made yesterday has no memory of what happened in another clone.
- **A snapshot is missing.** Snapshots are only taken for repositories that are open in the app, and
  only for the worktree open in that tab.
